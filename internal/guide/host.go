package guide

import (
	"encoding/json"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// The strip's button labels that the host sets itself. A step's next
// action uses its recipe's label.
const (
	ButtonFill  = "Fill this step"
	ButtonStop  = "Stop"
	ButtonRetry = "Retry"
	ButtonToken = "Use this token"
	ButtonClose = "Close window"
)

// Where the loaded page is.
const (
	placeLoading   = "loading"
	placeOutside   = "outside"   // another origin, or not HTTPS
	placeElsewhere = "elsewhere" // the recipe's origin, off its routes
	placePage      = "page"
)

// Call is one call of the page script that the window runs in the page:
// the page script with Input, as JSON, as its input. The window returns the
// script's output to Result with the same Seq.
type Call struct {
	Seq   uint64
	Input []byte
}

// Effect is what the window does after an event: run a call in the page,
// or close.
type Effect struct {
	Call  *Call
	Close bool
}

// Host runs one guide: it decides which calls of the page script to make,
// checks every reply against the recipe, decides the current step from the
// page, and holds a read token. The window reports each navigation and the
// strip's commands, and runs the calls it returns. All methods are safe for
// concurrent use.
type Host struct {
	mu     sync.Mutex
	recipe *Recipe
	values Values
	tables json.RawMessage

	seq     uint64
	pending *pending
	place   string
	snap    *snapshot
	// mismatch is set when the last reply was discarded.
	mismatch bool
	run      *fillRun
	stopped  string // the id of the step that stopped
	// relayed is the id of the step whose next action was relayed. Its
	// button stays away until the page navigates, so one press is one click.
	relayed string
	// filled is set when a fill set a field since the page last loaded, for
	// a next action that the guide offers only after a fill.
	filled bool
	steps  []StepView

	held        *Token
	tokenFailed bool
	byHand      bool

	// address is the page's last address, so that a reload can place it.
	address string
	// noRelay is the guide studio's mode: no next action is relayed and
	// no token is read.
	noRelay bool
}

type pending struct {
	seq   uint64
	call  string
	step  string
	field string
}

type fillRun struct {
	step     string
	total    int
	set      int
	tried    map[string]bool
	now      *Fill
	stopping bool
}

// NewHost returns the host for a parsed recipe and the app's values.
func NewHost(recipe *Recipe, values Values) *Host {
	h := &Host{values: values, place: placeLoading}
	h.setRecipe(recipe)
	return h
}

func (h *Host) setRecipe(recipe *Recipe) {
	h.recipe = recipe
	h.tables = h.buildTables()
	h.steps = make([]StepView, len(recipe.Steps))
	for i, step := range recipe.Steps {
		h.steps[i] = StepView{Label: step.Label, Status: StatusOpen, Values: h.stepValues(step)}
	}
}

// NoRelay puts the host in the guide studio's mode: the strip relays no
// next action and reads no token. Where the guide would offer either, the
// strip tells the developer to act on the page. The configuration app never
// calls it.
func (h *Host) NoRelay() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.noRelay = true
}

// Reload runs another version of the recipe, with the app's values, on the
// page that is loaded, for the guide studio's live reload. The host
// forgets what it read and what was in flight, and reads the page again;
// the page does not navigate.
func (h *Host) Reload(recipe *Recipe, values Values) Effect {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.values = values
	h.setRecipe(recipe)
	h.pending, h.run, h.snap = nil, nil, nil
	h.stopped, h.relayed, h.mismatch, h.tokenFailed = "", "", false, false
	if h.address != "" {
		h.place = h.placeOf(h.address)
	}
	if h.place != placePage || h.held != nil {
		return Effect{}
	}
	return Effect{Call: h.call("read", nil, nil)}
}

// NextAction returns the index of the current step when the guide would
// offer its next action now, or -1.
func (h *Host) NextAction() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, offer := h.guideStrip(); offer == offerNext {
		return h.current()
	}
	return -1
}

// OpenAddress returns the recipe's opening address with each app value
// in place, query-encoded with %20 for a space.
func (h *Host) OpenAddress() string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return placeholder.ReplaceAllStringFunc(h.recipe.Open, func(match string) string {
		value, _ := h.values.text(match[1 : len(match)-1])
		return strings.ReplaceAll(url.QueryEscape(value), "+", "%20")
	})
}

// Allowed reports whether the guide may run its page script on an address:
// HTTPS, the recipe's exact origin, and one of its routes.
func (h *Host) Allowed(address string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.placeOf(address) == placePage
}

func (h *Host) placeOf(address string) string {
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Scheme+"://"+u.Host != h.recipe.Origin {
		return placeOutside
	}
	if !routeMatches(h.recipe.Routes, u.EscapedPath()) {
		return placeElsewhere
	}
	return placePage
}

// Navigated reports that the page's address changed. It cancels any call in
// flight: its result is discarded and a fill stops.
func (h *Host) Navigated(address string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.pending = nil
	if h.run != nil {
		h.stopped = h.run.step
		h.run = nil
	}
	h.relayed, h.filled = "", false
	h.address = address
	h.place = h.placeOf(address)
	h.snap = nil
	h.mismatch = false
	h.tokenFailed = false
}

// Loaded reports that the page finished loading. On the guide's pages the
// host reads the page.
func (h *Host) Loaded() Effect {
	return h.Tick()
}

// Tick reads the page again when nothing is in flight, so that a field the
// user set by hand counts.
func (h *Host) Tick() Effect {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.place != placePage || h.pending != nil || h.held != nil {
		return Effect{}
	}
	return Effect{Call: h.call("read", nil, nil)}
}

func (h *Host) call(name string, step *Step, fill *Fill) *Call {
	h.seq++
	p := &pending{seq: h.seq, call: name}
	input := map[string]any{"call": name, "tables": h.tables}
	if step != nil {
		p.step = step.ID
		input["step"] = step.ID
	}
	if fill != nil {
		p.field = fill.Field
		input["field"] = fill.Field
		input["value"], _ = h.fillValue(fill)
	}
	data, err := json.Marshal(input)
	if err != nil {
		panic(err) // Tables and values are plain data.
	}
	h.pending = p
	return &Call{Seq: p.seq, Input: data}
}

// Result takes the output of a call. ok is false when the call failed in
// the page. A result for a call that is no longer in flight is discarded.
func (h *Host) Result(seq uint64, output []byte, ok bool) Effect {
	h.mu.Lock()
	defer h.mu.Unlock()
	p := h.pending
	if p == nil || p.seq != seq {
		return Effect{}
	}
	h.pending = nil
	switch p.call {
	case "read":
		snap, valid := h.parseRead(output)
		if !ok || !valid {
			h.snap, h.mismatch = nil, true
			h.stop()
			return Effect{}
		}
		if snap.outside {
			h.place, h.snap = placeElsewhere, nil
			h.stop()
			return Effect{}
		}
		h.snap, h.mismatch = snap, false
		current := h.current()
		if h.stopped != "" && (current < 0 || h.recipe.Steps[current].ID != h.stopped) {
			h.stopped = ""
		}
		h.updateSteps(current)
		return Effect{Call: h.continueRun(current)}
	case "fill":
		var reply struct {
			OK      bool   `json:"ok"`
			Stopped string `json:"stopped"`
		}
		if h.run == nil || !ok || !strict(output, &reply) || !reply.OK {
			h.stop()
		} else {
			h.run.set++
			h.filled = true
		}
		return Effect{Call: h.call("read", nil, nil)}
	case "relay":
		var reply struct {
			OK      bool   `json:"ok"`
			Stopped string `json:"stopped"`
		}
		if !ok || !strict(output, &reply) || !reply.OK {
			// The click did not happen: the step stops with its by-hand
			// sentence, and Retry starts again from what the page shows.
			h.relayed, h.stopped = "", p.step
		}
		return Effect{Call: h.call("read", nil, nil)}
	case "token":
		var reply struct {
			Token   *string `json:"token"`
			Stopped string  `json:"stopped"`
		}
		if ok && strict(output, &reply) && reply.Token != nil {
			if token, held := Hold(*reply.Token, h.recipe.TokenForm); held {
				h.held = token
				h.tokenFailed = false
				return Effect{}
			}
		}
		h.tokenFailed = true
	}
	return Effect{}
}

// stop ends a fill run and marks its step stopped.
func (h *Host) stop() {
	if h.run != nil {
		h.stopped = h.run.step
		h.run = nil
	}
}

// continueRun issues the next fill of a run after a read, or ends the run.
func (h *Host) continueRun(current int) *Call {
	run := h.run
	if run == nil {
		return nil
	}
	if run.stopping {
		h.stop()
		return nil
	}
	if current < 0 || h.recipe.Steps[current].ID != run.step {
		h.run = nil // The step is done, or the page moved on.
		return nil
	}
	step := h.recipe.Steps[current]
	if h.unsupported() {
		h.stop()
		return nil
	}
	for _, fill := range h.pendingFills(step) {
		if run.tried[fill.Field] {
			continue
		}
		if _, ok := h.fillValue(fill); !ok {
			h.stop()
			return nil
		}
		if run.total == 0 {
			run.total = len(h.pendingFills(step))
		}
		run.tried[fill.Field] = true
		run.now = fill
		return h.call("fill", step, fill)
	}
	h.run = nil
	return nil
}

// Press is the strip's one button.
func (h *Host) Press() Effect {
	h.mu.Lock()
	defer h.mu.Unlock()
	strip := h.strip()
	current := h.current()
	if h.pending != nil && h.pending.call != "read" && strip.Button != ButtonStop {
		return Effect{} // An action is in flight.
	}
	switch strip.Button {
	case "":
		return Effect{}
	case ButtonClose:
		return Effect{Close: true}
	case ButtonStop:
		h.run.stopping = true
		return Effect{}
	case ButtonFill, ButtonRetry:
		h.stopped = ""
		h.run = &fillRun{step: h.recipe.Steps[current].ID, tried: map[string]bool{}}
		if h.pending != nil {
			return Effect{} // The read in flight continues the run.
		}
		return Effect{Call: h.call("read", nil, nil)}
	case ButtonToken:
		h.tokenFailed = false
		return Effect{Call: h.call("token", h.recipe.Steps[current], nil)}
	default:
		h.relayed = h.recipe.Steps[current].ID
		return Effect{Call: h.call("relay", h.recipe.Steps[current], nil)}
	}
}

// Copied is the strip's I copied it myself: the user copied the token on
// the page and enters it in the app. The window closes.
func (h *Host) Copied() Effect {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.byHand = true
	return Effect{Close: true}
}

// Outcome is how a guide ended: with a held token, with the user entering
// the token by hand, or with neither.
type Outcome struct {
	Token  *Token
	ByHand bool
}

// End ends the guide when its window closes: no call is made after it, and
// the outcome takes the held token.
func (h *Host) End() Outcome {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.pending, h.run, h.place = nil, nil, placeLoading
	token := h.held
	h.held = nil
	return Outcome{Token: token, ByHand: h.byHand && token == nil}
}

// Held reports whether the host holds a token.
func (h *Host) Held() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.held != nil
}

// Discard clears a held token.
func (h *Host) Discard() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.held.Clear()
	h.held = nil
}

// current returns the index of the current step: the first recognized step
// whose Done is false. It is -1 when there is none.
func (h *Host) current() int {
	if h.place != placePage || h.snap == nil || len(h.snap.states) > 0 {
		return -1
	}
	for i, step := range h.recipe.Steps {
		readings, recognized := h.snap.steps[step.ID]
		if recognized && !h.done(step, readings) {
			return i
		}
	}
	return -1
}

// done reports whether a recognized step is done. A step without a Done
// condition stays open while the page shows it.
func (h *Host) done(step *Step, readings map[string]reading) bool {
	return len(step.Done) > 0 && h.allHold(step, step.Done, readings)
}

func (h *Host) unsupported() bool {
	return h.snap != nil && !slices.Contains(h.recipe.Languages, h.snap.lang)
}

// pendingFills returns the step's fills whose reading fails a Done
// condition, in recipe order.
func (h *Host) pendingFills(step *Step) []*Fill {
	readings := h.snap.steps[step.ID]
	var out []*Fill
	for _, fill := range step.Fill {
		for _, c := range step.Done {
			if c.Reading == fill.Reading && !h.holds(step, c, readings) {
				out = append(out, fill)
				break
			}
		}
	}
	return out
}

// fillValue returns the value that a fill sets: text, an option label, or
// nil for a check. ok is false when an option has no label for the app's
// value.
func (h *Host) fillValue(fill *Fill) (any, bool) {
	switch fill.Set {
	case SetText:
		text, ok := h.values.text(fill.App)
		return text, ok
	case SetOption:
		if fill.Option != "" {
			return fill.Option, true
		}
		key, _ := h.values.text(fill.App)
		label, ok := fill.Options[key]
		return label, ok
	case SetDate:
		date, ok := h.values.text(fill.App)
		return date, ok
	}
	return nil, true
}

// display is how the strip and the step list show a fill's value.
func (h *Host) display(fill *Fill) string {
	value, ok := h.fillValue(fill)
	if text, isText := value.(string); ok && isText {
		return text
	}
	if fill.Set == SetOption {
		text, _ := h.values.text(fill.App)
		return text
	}
	return ""
}

func (h *Host) stepValues(step *Step) []string {
	var out []string
	for _, fill := range step.Fill {
		if value := h.display(fill); value != "" {
			out = append(out, fill.Label+": "+value)
		} else {
			out = append(out, fill.Label)
		}
	}
	return out
}

// Step statuses in the app's step list.
const (
	StatusDone    = "done"
	StatusCurrent = "current"
	StatusOpen    = "open"
	StatusStopped = "stopped"
)

// StepView is one step in the app's step list.
type StepView struct {
	Label  string   `json:"label"`
	Status string   `json:"status"`
	Values []string `json:"values,omitempty"`
	// Left names the fields still open on a stopped step.
	Left []string `json:"left,omitempty"`
}

// Steps returns the app's step list as the page last showed it.
func (h *Host) Steps() []StepView {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.updateSteps(h.current())
	return slices.Clone(h.steps)
}

// updateSteps recomputes the step list from an accepted reading of the
// guide's pages. On any other page the list keeps what it last showed.
func (h *Host) updateSteps(current int) {
	if h.place != placePage || h.snap == nil || len(h.snap.states) > 0 {
		return
	}
	// A step that the page does not show counts as passed when it comes
	// before the current step, or before the last recognized step.
	pivot := current
	if pivot < 0 {
		for i, step := range h.recipe.Steps {
			if _, ok := h.snap.steps[step.ID]; ok {
				pivot = i
			}
		}
	}
	for i, step := range h.recipe.Steps {
		view := StepView{Label: step.Label, Values: h.stepValues(step)}
		readings, recognized := h.snap.steps[step.ID]
		switch {
		case i == current && h.stopped == step.ID:
			view.Status = StatusStopped
			for _, fill := range h.pendingFills(step) {
				view.Left = append(view.Left, fill.Label)
			}
		case i == current:
			view.Status = StatusCurrent
		case recognized && h.done(step, readings), !recognized && i < pivot:
			view.Status = StatusDone
		default:
			view.Status = StatusOpen
		}
		h.steps[i] = view
	}
}

// Strip is what the strip shows. It never holds a field's text or the
// token: only that a token is held.
type Strip struct {
	// Number is the current step's number from 1, or 0.
	Number int    `json:"number"`
	Title  string `json:"title"`
	Status string `json:"status"`
	ByHand string `json:"byHand,omitempty"`
	// Items compare the page with the app's values, field by field.
	Items  []Item `json:"items,omitempty"`
	Button string `json:"button,omitempty"`
	// Busy is set while a fill runs; Done of Total fields are set.
	Busy  bool `json:"busy,omitempty"`
	Done  int  `json:"done,omitempty"`
	Total int  `json:"total,omitempty"`
	// Copied offers I copied it myself.
	Copied bool `json:"copied,omitempty"`
	Held   bool `json:"held,omitempty"`
}

// Item is one field: its label, the app's value, and whether the page
// shows it.
type Item struct {
	Label string `json:"label"`
	Value string `json:"value,omitempty"`
	Same  bool   `json:"same"`
	// Added is set on what the page set by itself, which is no difference.
	Added bool `json:"added,omitempty"`
}

// The strip's fixed texts.
const (
	textLoading      = "Reading the page…"
	textOutside      = "The guide runs nothing on this page. It continues when the page returns to "
	textElsewhere    = "Go back to the token page. The guide fills nothing on this page."
	textMismatch     = "The page does not match the guide."
	textNoStep       = "The page shows no open step of the guide."
	textPageLanguage = "The guide cannot fill this page in this language"
	textStopped      = "The page does not match this step."
	textStopping     = "Stopping…"
	textDiffers      = "The page differs from the values the guide opened it with."
	textByHand       = "Finish this step on the page."
	textTokenFailed  = "The token could not be read. Press Copy on the page, then I copied it myself."
	textHeld         = "The app holds the token. Close the window to save it."
	textHeldTitle    = "Token held"
	textCompare      = "Check the values before you press the button."
	textRelayed      = "Waiting for the page…"
	textNoRelay      = "The studio relays no click."
	textNoToken      = "The studio reads no token. Delete the token at the provider when the recipe is saved."
	textNoStepYet    = "The recipe has no step yet. In the Guide studio window, press Add the first step, then Pick on the step to mark this page's heading as its Recognize marker."
	textStudioNoStep = "No step of the recipe matches this page. In the Guide studio window, add a step or press Pick on a step to mark this page's heading as its Recognize marker."
	textStudioDone   = "The page shows this step. In the Guide studio window, pick what the step fills, reads, or presses on this page."
)

// Strip returns what the strip shows now.
func (h *Host) Strip() Strip {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.strip()
}

// What the strip's button offers besides a fill.
const (
	offerNone = iota
	offerNext
	offerToken
)

func (h *Host) strip() Strip {
	s, offer := h.guideStrip()
	if h.noRelay && s.Status == textNoStep {
		// The studio names its next action, in its own window.
		s.Status = textStudioNoStep
		if len(h.recipe.Steps) == 0 {
			s.Status = textNoStepYet
		}
		for i, step := range h.recipe.Steps {
			if _, recognized := h.snap.steps[step.ID]; recognized {
				s.Number, s.Title, s.Status = i+1, step.Label, textStudioDone
				break
			}
		}
	}
	if current := h.current(); h.noRelay && current >= 0 && s.Status == textByHand {
		// A step that has only its Recognize marker yet says what to add.
		if step := h.recipe.Steps[current]; len(step.Fill) == 0 && step.Next == nil && step.Token == nil && step.ByHand == "" {
			s.Status = textStudioDone
		}
	}
	if h.noRelay && offer != offerNone {
		// The studio leaves the click, or the copy, to the developer.
		if offer == offerNext {
			s.Status = "Press " + s.Button + " on the page. " + textNoRelay
		} else {
			s.Status = textNoToken
		}
		s.Button, s.Copied = "", false
	}
	return s
}

// guideStrip returns the strip as the guide shows it, and what its button
// offers.
func (h *Host) guideStrip() (Strip, int) {
	if h.held != nil {
		return Strip{Title: textHeldTitle, Status: textHeld, Button: ButtonClose, Held: true}, offerNone
	}
	s := Strip{Title: h.recipe.Title}
	switch h.place {
	case placeLoading:
		s.Status = textLoading
		return s, offerNone
	case placeOutside:
		s.Status = textOutside + strings.TrimPrefix(h.recipe.Origin, "https://") + "."
		return s, offerNone
	case placeElsewhere:
		s.Status = textElsewhere
		return s, offerNone
	}
	if h.mismatch {
		s.Status = textMismatch
		return s, offerNone
	}
	if h.snap == nil {
		s.Status = textLoading
		return s, offerNone
	}
	offer := offerNone
	current := h.current()
	if h.unsupported() && len(h.recipe.Steps) > 0 {
		// The matchers' texts do not fit the page: name the step that is
		// open and say how to do it by hand.
		open := current
		for i := 0; open < 0 && i < len(h.steps); i++ {
			if h.steps[i].Status != StatusDone {
				open = i
			}
		}
		if open < 0 {
			open = 0
		}
		step := h.recipe.Steps[open]
		s.Number, s.Title = open+1, step.Label
		s.Status, s.ByHand = textPageLanguage+".", step.ByHand
		if h.snap.lang != "" {
			s.Status = textPageLanguage + ": " + h.snap.lang + "."
		}
		return s, offer
	}
	for _, state := range h.recipe.States {
		if slices.Contains(h.snap.states, state.ID) {
			s.Title, s.Status = state.Label, state.ByHand
			return s, offer
		}
	}
	if current < 0 {
		s.Status = textNoStep
		return s, offer
	}
	step := h.recipe.Steps[current]
	s.Number, s.Title = current+1, step.Label
	pendingFills := h.pendingFills(step)
	s.Items = h.items(step, pendingFills)
	switch {
	case h.run != nil:
		s.Busy, s.Done, s.Total = true, h.run.set, h.run.total
		if h.run.stopping {
			s.Status = textStopping
			return s, offer
		}
		if h.run.now != nil {
			s.Status = "Setting " + h.run.now.Label
			if value := h.display(h.run.now); value != "" {
				s.Status += " to " + value
			}
			s.Status += " · " + strconv.Itoa(h.run.set+1) + " of " + strconv.Itoa(h.run.total)
		} else {
			s.Status = textLoading
		}
		s.Button = ButtonStop
	case h.stopped == step.ID:
		s.Status, s.ByHand, s.Button = textStopped, step.ByHand, ButtonRetry
	case len(pendingFills) > 0:
		s.Button = ButtonFill
		s.Status = strconv.Itoa(len(step.Fill)-len(pendingFills)) + " of " + strconv.Itoa(len(step.Fill)) + " set"
		if len(step.Preset) > 0 {
			s.Status = textDiffers + " " + s.Status
		}
	case step.Token != nil:
		s.Button, s.Copied, offer = ButtonToken, true, offerToken
		if h.tokenFailed {
			s.Status = textTokenFailed
		}
	case h.relayed == step.ID:
		s.Status = textRelayed
	case step.Next != nil && h.allHold(step, step.Next.When, h.snap.steps[step.ID]) && (!step.Next.AfterFill || h.filled):
		s.Button, offer = step.Next.Label, offerNext
		if step.Next.Submits {
			s.Status = textCompare
			s.Items = nil
			for _, earlier := range h.recipe.Steps[:current+1] {
				s.Items = append(s.Items, h.items(earlier, h.pendingFills(earlier))...)
			}
		}
	default:
		s.Status, s.ByHand = textByHand, step.ByHand
	}
	return s, offer
}

// items lists a recognized step's fills and whether the page shows each.
func (h *Host) items(step *Step, pendingFills []*Fill) []Item {
	if _, recognized := h.snap.steps[step.ID]; !recognized {
		return nil
	}
	var out []Item
	for _, fill := range step.Fill {
		out = append(out, Item{Label: fill.Label, Value: h.display(fill), Same: !slices.Contains(pendingFills, fill)})
	}
	readings := h.snap.steps[step.ID]
	for _, added := range step.Added {
		if h.holds(step, &Condition{Reading: added.Reading, Op: OpSet}, readings) {
			out = append(out, Item{Label: added.Label, Same: true, Added: true})
		}
	}
	return out
}

// The page script's tables: the recipe's matchers and the host's values
// for matches, as data.
type tableState struct {
	ID        string   `json:"id"`
	Recognize *Matcher `json:"recognize"`
}

type tableReading struct {
	Kind    string            `json:"kind"`
	Control *Matcher          `json:"control"`
	Options map[string]string `json:"options,omitempty"`
	Value   any               `json:"value,omitempty"`
	List    bool              `json:"list,omitempty"`
}

type tableFill struct {
	Control *Matcher `json:"control"`
	Set     string   `json:"set"`
	// Option is the option that shows a date field.
	Option string `json:"option,omitempty"`
}

type tableStep struct {
	ID        string                  `json:"id"`
	Recognize *Matcher                `json:"recognize"`
	Read      map[string]tableReading `json:"read"`
	Fill      map[string]tableFill    `json:"fill"`
	Next      *Matcher                `json:"next,omitempty"`
	Token     *Matcher                `json:"token,omitempty"`
}

func (h *Host) buildTables() json.RawMessage {
	t := struct {
		Origin string       `json:"origin"`
		Routes []string     `json:"routes"`
		States []tableState `json:"states"`
		Steps  []tableStep  `json:"steps"`
	}{Origin: h.recipe.Origin, Routes: append([]string{}, h.recipe.Routes...), States: []tableState{}, Steps: []tableStep{}}
	for _, state := range h.recipe.States {
		t.States = append(t.States, tableState{state.ID, state.Recognize})
	}
	for _, step := range h.recipe.Steps {
		ts := tableStep{ID: step.ID, Recognize: step.Recognize, Read: map[string]tableReading{}, Fill: map[string]tableFill{}, Token: step.Token}
		for name, r := range step.Read {
			tr := tableReading{Kind: r.Kind, Control: r.Control, Options: r.Options}
			if r.Kind == ReadMatch {
				if list, ok := h.values.list(r.App); ok {
					tr.Value, tr.List = list, true
					if list == nil {
						tr.Value = []string{}
					}
				} else {
					tr.Value, _ = h.values.text(r.App)
				}
			}
			ts.Read[name] = tr
		}
		for _, fill := range step.Fill {
			tf := tableFill{Control: fill.Control, Set: fill.Set}
			if fill.Set == SetDate {
				tf.Option = fill.Option
			}
			ts.Fill[fill.Field] = tf
		}
		if step.Next != nil {
			ts.Next = step.Next.Control
		}
		t.Steps = append(t.Steps, ts)
	}
	data, err := json.Marshal(t)
	if err != nil {
		panic(err)
	}
	return data
}
