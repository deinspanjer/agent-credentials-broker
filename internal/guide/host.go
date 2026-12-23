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

// Effect is what the window does after an event.
type Effect struct {
	Call  *Call
	Close bool
	Open  bool
}

// Host runs one guide: it decides which calls of the page script to make,
// checks every reply against the recipe, decides the current step from the
// page, and holds a read token. The window reports each navigation and the
// strip's commands, and runs the calls it returns. All methods are safe for
// concurrent use.
type Host struct {
	studioMode

	mu     sync.Mutex
	recipe *Recipe
	origin string
	values Values
	tables json.RawMessage

	seq     uint64
	pending *pending
	place   string
	snap    *snapshot
	// mismatch is set when the last reply was discarded.
	mismatch    bool
	run         *fillRun
	stopped     *stoppedFill
	failedRelay string
	// observedDone excludes steps the step list only inferred were passed.
	observedDone []bool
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

	// address is the last address reported for CanCall and for a reload.
	address    string
	document   uint64
	opening    openingPage
	form       lastForm
	loadFailed bool
}

type pending struct {
	seq  uint64
	call string
	step string
}

// NewHost returns the host for a parsed recipe and the app's values.
func NewHost(recipe *Recipe, values Values) *Host {
	h := &Host{values: values, place: placeLoading}
	h.setRecipe(recipe)
	return h
}

func (h *Host) setRecipe(recipe *Recipe) {
	h.keepOpeningSteps(recipe)
	h.recipe = recipe
	origin, _ := url.Parse(recipe.Origin)
	h.origin = HTTPSOrigin(origin)
	h.tables = h.buildTables()
	h.steps = make([]StepView, len(recipe.Steps))
	h.observedDone = make([]bool, len(recipe.Steps))
	for i, step := range recipe.Steps {
		h.steps[i] = StepView{Label: step.Label, Status: StatusOpen, Values: h.stepValues(step)}
	}
}

// OpenAddress returns the address the window loads on open.
func (h *Host) OpenAddress() string {
	h.mu.Lock()
	defer h.mu.Unlock()
	if address, literal := h.studioOpenAddress(); literal {
		return address
	}
	return h.recipeOpenAddress()
}

func (h *Host) recipeOpenAddress() string {
	return placeholder.ReplaceAllStringFunc(h.recipe.Open, func(match string) string {
		value, _ := h.values.text(match[1 : len(match)-1])
		return strings.ReplaceAll(url.QueryEscape(value), "+", "%20")
	})
}

func (h *Host) placeOf(address string) string {
	u, err := url.Parse(address)
	if origin := HTTPSOrigin(u); err != nil || origin == "" || origin != h.origin {
		return placeOutside
	}
	if !routeMatches(h.recipe.Routes, u.EscapedPath()) {
		return placeElsewhere
	}
	return placePage
}

// Navigated reports the active document's address. An empty address means
// there is no active document. The document ID stays stable across changes
// of address within the same document.
func (h *Host) Navigated(address string, document uint64) {
	h.navigated(address, document, false, false, false)
}

// Loading suspends reads while a navigation has yet to commit.
func (h *Host) Loading() {
	h.navigated("", 0, true, false, false)
}

// OpeningArrived reports a document from a load of the opening address,
// including a redirect from that address.
func (h *Host) OpeningArrived(address string, document uint64) {
	h.navigated(address, document, false, true, false)
}

// OpeningFailed reports the retained document after the opening address
// did not load, or an empty address if there is no document.
func (h *Host) OpeningFailed(address string, document uint64) {
	h.navigated(address, document, false, false, true)
}

// Both navigation events discard any call in flight and stop a fill.
func (h *Host) navigated(address string, document uint64, loading, opened, failed bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if !loading {
		h.document = document
	}
	h.clearStudioStepRepair()
	if opened {
		h.opening.reached = false
		h.form = lastForm{}
	}
	h.loadFailed = failed
	h.pending = nil
	h.finishFill(FillStopNavigated)
	h.failedRelay = ""
	h.relayed, h.filled = "", false
	h.address = address
	h.place = placeLoading
	if !loading {
		h.place = h.placeOf(address)
	}
	h.snap = nil
	h.mismatch = false
	h.tokenFailed = false
}

// CanCall reports whether a call queued by the window is still pending on
// the active document when the window is ready to run it.
func (h *Host) CanCall(seq uint64, address string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.pending != nil && h.pending.seq == seq && h.address == address && h.place == placePage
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
		var snap *snapshot
		discard := readDiscard{Reason: discardFailed}
		if ok {
			snap, discard = h.parseRead(output)
		}
		if discard.Reason != 0 {
			h.snap, h.mismatch = nil, true
			h.noteRead(discard)
			h.finishFill(FillStopUnread)
			return Effect{}
		}
		if snap.outside {
			h.place, h.snap = placeElsewhere, nil
			h.noteRead(discard)
			h.finishFill(FillStopNavigated)
			return Effect{}
		}
		h.snap, h.mismatch = snap, false
		h.noteRead(discard)
		current := h.current()
		h.noteCompletion()
		call := h.continueRun(current)
		h.refreshStop(current)
		h.updateSteps(current)
		h.noteStepPage()
		return Effect{Call: call}
	case "fill":
		if reason := fillResult(output, ok); reason != "" {
			h.run.failure = reason
		} else {
			h.run.applied[h.run.now] = true
		}
		return Effect{Call: h.call("read", nil, nil)}
	case "relay":
		var reply struct {
			OK      bool   `json:"ok"`
			Stopped string `json:"stopped"`
		}
		if !ok || !strict(output, &reply) || !reply.OK {
			h.relayed, h.failedRelay = "", p.step
			h.form.relayed = false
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

// Press is the strip's one button.
func (h *Host) Press() Effect {
	h.mu.Lock()
	defer h.mu.Unlock()
	strip := h.strip()
	current := h.current()
	if h.pending != nil && h.pending.call != "read" && strip.Button != ButtonStop {
		return Effect{} // An action is in flight.
	}
	if strip.OpenButton {
		return Effect{Open: true}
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
		h.stopped, h.failedRelay = nil, ""
		h.run = &fillRun{step: h.recipe.Steps[current], applied: map[*Fill]bool{}}
		if h.pending != nil {
			return Effect{} // The read in flight continues the run.
		}
		return Effect{Call: h.call("read", nil, nil)}
	case ButtonToken:
		h.tokenFailed = false
		return Effect{Call: h.call("token", h.recipe.Steps[current], nil)}
	default:
		h.relayed = h.recipe.Steps[current].ID
		h.form.relayed = true
		return Effect{Call: h.call("relay", h.recipe.Steps[current], nil)}
	}
}

// OpenTokenPage is the strip's link below its advice.
func (h *Host) OpenTokenPage() Effect {
	h.mu.Lock()
	defer h.mu.Unlock()
	return Effect{Open: h.strip().OpenLink}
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
	h.pending, h.run, h.stopped, h.place = nil, nil, nil, placeLoading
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

func (h *Host) noteCompletion() {
	if h.unsupported() || len(h.snap.states) > 0 {
		return
	}
	for i, step := range h.recipe.Steps {
		if readings, shown := h.snap.steps[step.ID]; shown {
			h.observedDone[i] = h.done(step, readings)
		}
	}
}

// completion is used only when the page has no current step.
func (h *Host) completion() string {
	if len(h.snap.steps) == 0 {
		return textNoStep
	}
	if !slices.Contains(h.observedDone, false) {
		return "Every step of this guide is done."
	}
	for i := len(h.recipe.Steps) - 1; i >= 0; i-- {
		if _, shown := h.snap.steps[h.recipe.Steps[i].ID]; !shown {
			continue
		}
		if i == len(h.recipe.Steps)-1 {
			return "The guide's last step is done."
		}
		for next := i + 1; next < len(h.recipe.Steps); next++ {
			if !h.observedDone[next] {
				return "Step " + strconv.Itoa(i+1) + " is done. Next is step " + strconv.Itoa(next+1) +
					", “" + h.recipe.Steps[next].Label + "”. Continue on the page."
			}
		}
		return "The guide's last step is done."
	}
	return textNoStep
}

func (h *Host) unsupported() bool {
	return h.snap != nil && !slices.Contains(h.recipe.Languages, h.snap.lang)
}

// pendingFills returns the step's fills whose reading fails a Done
// condition, in recipe order.
func (h *Host) pendingFills(step *Step) []*Fill {
	var out []*Fill
	for _, fill := range step.Fill {
		if h.fillIsOpen(step, fill) {
			out = append(out, fill)
		}
	}
	return out
}

func (h *Host) fillIsOpen(step *Step, fill *Fill) bool {
	readings := h.snap.steps[step.ID]
	return slices.ContainsFunc(step.Done, func(c *Condition) bool {
		return c.Reading == fill.Reading && !h.holds(step, c, readings)
	})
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
	if h.place != placePage || h.snap == nil || len(h.snap.steps) == 0 || len(h.snap.states) > 0 || h.unsupported() {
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
		case i == current && (h.stopped != nil || h.failedRelay == step.ID):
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
	Items      []Item `json:"items,omitempty"`
	Button     string `json:"button,omitempty"`
	OpenButton bool   `json:"-"`
	OpenLink   bool   `json:"openLink,omitempty"`
	Quiet      bool   `json:"quiet,omitempty"`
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
	textMismatch     = "The page does not match the guide."
	textNoStep       = "The guide can't find its next step on this page."
	textPageLanguage = "The guide cannot fill this page in this language"
	textStopping     = "Stopping…"
	textDiffers      = "The page differs from the values the guide opened it with."
	textByHand       = "Finish this step on the page."
	textTokenFailed  = "The token could not be read. Press Copy on the page, then I copied it myself."
	textHeld         = "The app holds the token. Close the window to save it."
	textHeldTitle    = "Token held"
	textCompare      = "Check the values before you press the button."
	textRelayed      = "Waiting for the page…"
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
	if s, ok := h.studioEmptyStrip(); ok {
		return s
	}
	return h.studioRelayStrip(h.guideStrip())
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
	case placeOutside, placeElsewhere:
		h.offerOpeningPage(&s)
		return s, offerNone
	}
	if h.mismatch {
		s.Status = textMismatch
		if h.stopped != nil && h.stopped.cause != nil && h.stopped.cause.Reason == FillStopUnread {
			s.Status = h.stopped.explanation("The guide")
		}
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
		if len(h.snap.steps) == 0 && len(h.recipe.Steps) > 0 {
			h.offerOpeningPage(&s)
			return s, offer
		}
		s.Status = h.completion()
		return s, offer
	}
	step := h.recipe.Steps[current]
	s.Number, s.Title = current+1, step.Label
	pendingFills := h.pendingFills(step)
	s.Items = h.items(step, pendingFills)
	switch {
	case h.run != nil:
		s.Busy, s.Done, s.Total = true, h.run.set, len(h.run.open)
		if h.run.stopping {
			s.Status = textStopping
			return s, offer
		}
		if h.run.now != nil {
			s.Status = "Setting " + h.run.now.Label
			if value := h.display(h.run.now); value != "" {
				s.Status += " to " + value
			}
			if n := h.run.attempt; n <= s.Total {
				s.Status += " · " + strconv.Itoa(n) + " of " + strconv.Itoa(s.Total)
			}
		} else {
			s.Status = textLoading
		}
		s.Button = ButtonStop
	case h.stopped != nil && len(pendingFills) > 0:
		s.Quiet = h.studioRepairsFill(h.stopped.cause)
		s.Status, s.Button = h.stopped.message(len(pendingFills), s.Quiet), ButtonRetry
	case h.failedRelay == step.ID:
		s.Status = "The guide couldn't press " + step.Next.Label + "."
		s.ByHand, s.Button = step.ByHand, ButtonRetry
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
	}{Origin: h.origin, Routes: append([]string{}, h.recipe.Routes...), States: []tableState{}, Steps: []tableStep{}}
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
