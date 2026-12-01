package guidestudio

import (
	"encoding/json"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/deinspanjer/agent-credentials-broker/internal/guide"
)

// Edit is one change of the working copy, from the authoring controls.
type Edit struct {
	Op string `json:"op"`
	// Step is an index into the recipe's steps, or into its page states
	// when State is set. For addStep it is the step to add after, or -1.
	Step  int  `json:"step"`
	State bool `json:"state"`
	// By moves a step: -1 up, 1 down.
	By int `json:"by"`
	// Path names a control of the step: recognize, read.NAME, fill.FIELD,
	// next, or token.
	Path    string         `json:"path"`
	Matcher *guide.Matcher `json:"matcher"`
	// setStep.
	ID     string `json:"id"`
	Label  string `json:"label"`
	ByHand string `json:"byHand"`
	// setDone and setWhen: the step's Done condition, and when its next
	// action is offered.
	Done []*guide.Condition `json:"done"`
	When []*guide.Condition `json:"when"`
	// setCollect: the recipe's scrub rules, in place of the ones it has.
	Collect []*guide.Collect `json:"collect"`
	// setPreset: a fill of the step, the query parameter that sets it, and
	// what the parameter carries: the app value App, or the fixed text
	// Value, or, with neither, the fill's own app value. An empty parameter
	// removes the preset.
	Fill      string        `json:"fill"`
	Parameter string        `json:"parameter"`
	App       string        `json:"app"`
	Value     string        `json:"value"`
	Answer    *Answer       `json:"answer"`
	Recipe    *RecipeFields `json:"recipe"`
	// Page is the address of the page that the window shows, which the
	// studio sets; the opening address moves to that page with a preset.
	Page string `json:"-"`
}

// Answer says what a picked element is.
type Answer struct {
	// As is recognize, fill, read, next, token, or collect: a scrub rule
	// that names the element's text, or its attribute Attribute, as a
	// personal value of kind Kind on every page.
	As string `json:"as"`
	// A fill: its field, label, how it is set, and the app value or fixed
	// option label that sets it.
	Field   string            `json:"field"`
	Label   string            `json:"label"`
	Set     string            `json:"set"`
	App     string            `json:"app"`
	Option  string            `json:"option"`
	Options map[string]string `json:"options"`
	// Reading, when set, names a reading of the step whose Done condition
	// says whether the fill is needed, in place of a reading of its own:
	// such as Add permissions, which the guide needs only while the
	// permission's own level is not as the app wants.
	Reading string `json:"reading"`
	// A reading: its name and kind; Options and App as the kind needs.
	Name string `json:"name"`
	Kind string `json:"kind"`
	// A next action: Label, and whether it submits.
	Submits bool `json:"submits"`
	// A scrub rule: the attribute that holds the value, or none for the
	// element's text, and the pattern whose group takes the value out of
	// part of it, or none for all of it.
	Attribute string `json:"attribute"`
	Pattern   string `json:"pattern"`
	// A next action offered only after a fill on the page.
	AfterFill bool `json:"afterFill"`
}

// RecipeFields are the recipe's own fields that the studio edits.
type RecipeFields struct {
	Title      string   `json:"title"`
	Service    string   `json:"service"`
	Credential string   `json:"credential"`
	TokenForm  string   `json:"tokenForm"`
	Open       string   `json:"open"`
	Routes     []string `json:"routes"`
	Languages  []string `json:"languages"`
}

// The fixed texts of a refused edit.
const (
	errNoStep      Error = "The recipe has no such step."
	errNoControl   Error = "The step has no such control."
	errState       Error = "A page state has only a Recognize marker and a By hand sentence."
	errTokenStep   Error = "Only the recipe's last step can have the token field."
	errNoMatcher   Error = "Pick an element or enter a matcher first."
	errAppValue    Error = "The app does not provide this value."
	errFillValue   Error = "A fill sets an app value or a fixed option label."
	errFieldName   Error = "A field or reading name has lowercase letters, digits, and hyphens."
	errParameter   Error = "A query parameter has letters, digits, and _ . - [ ]."
	errPresetValue Error = "A preset sets an app value with text, or fixed text."
	errNoFill      Error = "The step has no such field."
	errUnknownEdit Error = "The studio does not have this change."
	errAnswer      Error = "The studio does not know this answer."
	errFillReading Error = "The step has no such reading."
	errAddedLabel  Error = "Say what the page adds, as the strip shows it, such as Metadata: Read-only, added by GitHub."
	errCollect     Error = "A scrub rule has a kind of lowercase letters, a matcher, an attribute name or none for the element's text, and a pattern with one group or none."
)

var fieldPattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// Apply makes one change to r.
func Apply(r *guide.Recipe, e Edit) error {
	switch e.Op {
	case "addStep":
		if e.Step < -1 || e.Step >= len(r.Steps) {
			return errNoStep
		}
		id := freeID(r, "step")
		step := &guide.Step{ID: id, Label: "Step " + strings.TrimPrefix(id, "step-"), Read: map[string]*guide.Reading{}}
		r.Steps = slices.Insert(r.Steps, e.Step+1, step)
		return nil
	case "addState":
		r.States = append(r.States, &guide.State{ID: freeID(r, "state"), Label: "Page state"})
		return nil
	case "setRecipe":
		if e.Recipe == nil {
			return errUnknownEdit
		}
		f := e.Recipe
		r.Title, r.Service, r.Credential, r.TokenForm, r.Open = f.Title, f.Service, f.Credential, f.TokenForm, f.Open
		r.Routes, r.Languages = slices.Clone(f.Routes), slices.Clone(f.Languages)
		return nil
	case "setCollect":
		return setCollect(r, e.Collect)
	case "addSiteRules":
		return addSiteRules(r)
	}
	// A scrub rule belongs to the recipe, whichever step or page state the
	// pick was for.
	if e.Op == "answer" && e.Answer != nil && e.Answer.As == "collect" {
		if e.Matcher == nil {
			return errNoMatcher
		}
		rules := []*guide.Collect{}
		if r.Scrub != nil {
			rules = slices.Clone(r.Scrub.Collect)
		}
		return setCollect(r, append(rules, &guide.Collect{Kind: e.Answer.Kind, Control: e.Matcher, Attribute: e.Answer.Attribute, Pattern: e.Answer.Pattern}))
	}
	if e.State {
		return applyState(r, e)
	}
	if e.Step < 0 || e.Step >= len(r.Steps) {
		return errNoStep
	}
	step := r.Steps[e.Step]
	switch e.Op {
	case "removeStep":
		r.Steps = slices.Delete(r.Steps, e.Step, e.Step+1)
		for _, preset := range step.Preset {
			dropParameter(r, preset.Parameter)
		}
	case "moveStep":
		to := e.Step + e.By
		if e.By != -1 && e.By != 1 || to < 0 || to >= len(r.Steps) {
			return errNoStep
		}
		r.Steps[e.Step], r.Steps[to] = r.Steps[to], r.Steps[e.Step]
	case "setStep":
		step.ID, step.Label, step.ByHand = e.ID, e.Label, e.ByHand
	case "setMatcher":
		if e.Matcher == nil {
			return errNoMatcher
		}
		return setMatcher(step, e.Path, e.Matcher)
	case "removeControl":
		return removeControl(r, step, e.Path)
	case "setDone":
		step.Done = conditions(e.Done)
	case "setWhen":
		if step.Next == nil {
			return errNoControl
		}
		step.Next.When = conditions(e.When)
		if len(step.Next.When) == 0 {
			step.Next.When = nil
		}
	case "setPreset":
		return setPreset(r, step, e)
	case "answer":
		if e.Answer == nil {
			return errAnswer
		}
		if e.Matcher == nil {
			return errNoMatcher
		}
		return answer(r, e.Step, *e.Answer, e.Matcher)
	default:
		return errUnknownEdit
	}
	return nil
}

func applyState(r *guide.Recipe, e Edit) error {
	if e.Step < 0 || e.Step >= len(r.States) {
		return errNoStep
	}
	state := r.States[e.Step]
	switch e.Op {
	case "removeStep":
		r.States = slices.Delete(r.States, e.Step, e.Step+1)
	case "setStep":
		state.ID, state.Label, state.ByHand = e.ID, e.Label, e.ByHand
	case "setMatcher", "answer":
		if e.Matcher == nil {
			return errNoMatcher
		}
		if e.Op == "setMatcher" && e.Path != "recognize" || e.Op == "answer" && (e.Answer == nil || e.Answer.As != "recognize") {
			return errState
		}
		state.Recognize = e.Matcher
	case "removeControl":
		if e.Path != "recognize" {
			return errState
		}
		state.Recognize = nil
	default:
		return errState
	}
	return nil
}

// attributePattern is an HTML attribute's name.
var attributePattern = regexp.MustCompile(`^[A-Za-z_:][-A-Za-z0-9_:.]*$`)

// setCollect replaces the recipe's scrub rules; none removes its scrub.
func setCollect(r *guide.Recipe, rules []*guide.Collect) error {
	out := []*guide.Collect{}
	for _, rule := range rules {
		if rule == nil || !kindPattern.MatchString(rule.Kind) || rule.Control == nil ||
			rule.Attribute != "" && !attributePattern.MatchString(rule.Attribute) || rule.Pattern != "" && !guide.ValidPattern(rule.Pattern) {
			return errCollect
		}
		copied := *rule
		out = append(out, &copied)
	}
	if len(out) == 0 {
		r.Scrub = nil
	} else {
		r.Scrub = &guide.Scrub{Collect: out}
	}
	return nil
}

// freeID returns PREFIX-N for the lowest N from 1 that no step or state
// uses.
func freeID(r *guide.Recipe, prefix string) string {
	for n := 1; ; n++ {
		id := prefix + "-" + strconv.Itoa(n)
		if !slices.Contains(ids(r), id) {
			return id
		}
	}
}

func setMatcher(step *guide.Step, path string, m *guide.Matcher) error {
	kind, name, _ := strings.Cut(path, ".")
	switch kind {
	case "recognize":
		step.Recognize = m
	case "next":
		if step.Next == nil {
			return errNoControl
		}
		step.Next.Control = m
	case "token":
		if step.Token == nil {
			return errNoControl
		}
		step.Token = m
	case "read":
		reading := step.Read[name]
		if reading == nil {
			return errNoControl
		}
		reading.Control = m
	case "fill":
		fill := fillOf(step, name)
		if fill == nil {
			return errNoControl
		}
		// The fill's own reading follows its control.
		if reading := step.Read[fill.Reading]; reading != nil && sameMatcher(reading.Control, fill.Control) {
			reading.Control = m
		}
		fill.Control = m
	default:
		return errNoControl
	}
	return nil
}

func sameMatcher(a, b *guide.Matcher) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}

func fillOf(step *guide.Step, field string) *guide.Fill {
	for _, fill := range step.Fill {
		if fill.Field == field {
			return fill
		}
	}
	return nil
}

func removeControl(r *guide.Recipe, step *guide.Step, path string) error {
	kind, name, _ := strings.Cut(path, ".")
	switch kind {
	case "recognize":
		step.Recognize = nil
	case "next":
		step.Next = nil
	case "token":
		step.Token = nil
	case "read":
		if step.Read[name] == nil {
			return errNoControl
		}
		delete(step.Read, name)
	case "fill":
		if fillOf(step, name) == nil {
			return errNoControl
		}
		step.Fill = slices.DeleteFunc(step.Fill, func(f *guide.Fill) bool { return f.Field == name })
		removePreset(r, step, name)
	default:
		return errNoControl
	}
	return nil
}

// conditions takes conditions decoded from JSON, where a whole number
// arrives as a float64, as the recipe holds them.
func conditions(in []*guide.Condition) []*guide.Condition {
	out := make([]*guide.Condition, 0, len(in))
	for _, c := range in {
		if c == nil {
			continue
		}
		copied := *c
		if number, ok := c.Value.(float64); ok && number == float64(int(number)) {
			copied.Value = int(number)
		}
		out = append(out, &copied)
	}
	return out
}

// The opening address is the studio's to compose: a page of the recipe's
// origin and, in its query, one parameter per preset, which carries an
// app value as {NAME} or fixed text. The developer marks a fill as preset
// on the page that shows it, and the studio sets the parameter.

var parameterPattern = regexp.MustCompile(`^[A-Za-z0-9_.\[\]-]+$`)

type pair struct{ key, value string }

// openParts splits an opening address into its page and its query's
// parameters, as written.
func openParts(open string) (string, []pair) {
	open, _, _ = strings.Cut(open, "#")
	page, query, _ := strings.Cut(open, "?")
	var pairs []pair
	for _, part := range strings.Split(query, "&") {
		if part != "" {
			key, value, _ := strings.Cut(part, "=")
			pairs = append(pairs, pair{key, value})
		}
	}
	return page, pairs
}

func joinOpen(page string, pairs []pair) string {
	if len(pairs) == 0 {
		return page
	}
	parts := make([]string, len(pairs))
	for i, p := range pairs {
		parts[i] = p.key + "=" + p.value
	}
	return page + "?" + strings.Join(parts, "&")
}

func presetParameters(r *guide.Recipe) map[string]bool {
	used := map[string]bool{}
	for _, step := range r.Steps {
		for _, preset := range step.Preset {
			used[preset.Parameter] = true
		}
	}
	return used
}

// pageOf returns the page of an address, without its query, when it is on
// the recipe's origin; otherwise "".
func pageOf(r *guide.Recipe, address string) string {
	u, err := url.Parse(address)
	if err != nil || u.User != nil || u.Scheme+"://"+u.Host != r.Origin {
		return ""
	}
	p := u.EscapedPath()
	if p == "" {
		p = "/"
	}
	return r.Origin + p
}

// dropParameter removes a parameter from the opening address unless a
// preset still names it.
func dropParameter(r *guide.Recipe, parameter string) {
	if presetParameters(r)[parameter] {
		return
	}
	page, pairs := openParts(r.Open)
	r.Open = joinOpen(page, slices.DeleteFunc(pairs, func(p pair) bool { return p.key == parameter }))
}

// removePreset removes a fill's preset and, with it, its parameter.
func removePreset(r *guide.Recipe, step *guide.Step, field string) {
	var gone []string
	step.Preset = slices.DeleteFunc(step.Preset, func(p *guide.Preset) bool {
		if p.Fill == field {
			gone = append(gone, p.Parameter)
		}
		return p.Fill == field
	})
	for _, parameter := range gone {
		dropParameter(r, parameter)
	}
}

// setPreset marks a fill as preset by a query parameter and sets the
// parameter in the opening address. When the window shows another page of
// the recipe's origin, the opening address moves to that page, keeping
// only the presets' parameters.
func setPreset(r *guide.Recipe, step *guide.Step, e Edit) error {
	fill := fillOf(step, e.Fill)
	if fill == nil {
		return errNoFill
	}
	if e.Parameter == "" {
		removePreset(r, step, e.Fill)
		return nil
	}
	if !parameterPattern.MatchString(e.Parameter) {
		return errParameter
	}
	var value string
	switch {
	case e.App != "" && e.Value != "":
		return errPresetValue
	case e.Value != "":
		if strings.ContainsAny(e.Value, "{}") {
			return errPresetValue
		}
		value = strings.ReplaceAll(url.QueryEscape(e.Value), "+", "%20")
	default:
		name := e.App
		if name == "" {
			name = fill.App
		}
		if v, ok := appValue(name); !ok || v.Kind == "list" {
			return errPresetValue
		}
		value = "{" + name + "}"
	}
	var old []string
	step.Preset = slices.DeleteFunc(step.Preset, func(p *guide.Preset) bool {
		if p.Fill == e.Fill && p.Parameter != e.Parameter {
			old = append(old, p.Parameter)
		}
		return p.Fill == e.Fill
	})
	step.Preset = append(step.Preset, &guide.Preset{Fill: e.Fill, Parameter: e.Parameter})
	page, pairs := openParts(r.Open)
	if moved := pageOf(r, e.Page); moved != "" && moved != page {
		used := presetParameters(r)
		page, pairs = moved, slices.DeleteFunc(pairs, func(p pair) bool { return !used[p.key] })
	}
	if i := slices.IndexFunc(pairs, func(p pair) bool { return p.key == e.Parameter }); i >= 0 {
		pairs[i].value = value
	} else {
		pairs = append(pairs, pair{e.Parameter, value})
	}
	r.Open = joinOpen(page, pairs)
	for _, parameter := range old {
		dropParameter(r, parameter)
	}
	return nil
}

// presetNotes returns each preset of a field set by choosing an option
// whose parameter, in the opening address as the guide opens it, carries a
// value that none of the field's options names: such as expires_in=1 for
// an expiry menu of 7, 30, 60, and 90 days. The page then shows a value
// that Fill this step cannot choose and Done cannot confirm.
func presetNotes(r *guide.Recipe, address string) []presetNote {
	out := []presetNote{}
	u, err := url.Parse(address)
	if err != nil {
		return out
	}
	query := u.Query()
	for i, step := range r.Steps {
		for _, preset := range step.Preset {
			fill := fillOf(step, preset.Fill)
			if fill == nil || fill.Set != guide.SetOption || len(fill.Options) == 0 || !query.Has(preset.Parameter) {
				continue
			}
			value := query.Get(preset.Parameter)
			if _, ok := fill.Options[value]; ok {
				continue
			}
			options := make([]string, 0, len(fill.Options))
			for key := range fill.Options {
				options = append(options, key)
			}
			slices.SortFunc(options, func(a, b string) int {
				x, errA := strconv.Atoi(a)
				y, errB := strconv.Atoi(b)
				if errA == nil && errB == nil {
					return x - y
				}
				return strings.Compare(a, b)
			})
			out = append(out, presetNote{Step: i, Fill: fill.Field, Parameter: preset.Parameter, Value: value, Options: options})
		}
	}
	return out
}

func appValue(name string) (guide.AppValue, bool) {
	for _, value := range guide.AppValues() {
		if value.Name == name {
			return value, true
		}
	}
	return guide.AppValue{}, false
}

// answer applies what a picked element is to step i. A fill also gets the
// reading and the Done condition that tell whether it is set, as the
// recipe check requires.
func answer(r *guide.Recipe, i int, a Answer, m *guide.Matcher) error {
	step := r.Steps[i]
	switch a.As {
	case "recognize":
		step.Recognize = m
	case "next":
		label := a.Label
		next := &guide.Next{Label: label, Control: m, Submits: a.Submits, AfterFill: a.AfterFill}
		if step.Next != nil {
			next.When = step.Next.When
		}
		step.Next = next
	case "token":
		if i != len(r.Steps)-1 {
			return errTokenStep
		}
		step.Token = m
	case "read":
		if !fieldPattern.MatchString(a.Name) {
			return errFieldName
		}
		reading := &guide.Reading{Kind: a.Kind, Control: m}
		switch a.Kind {
		case guide.ReadSelection:
			reading.Options = cloneOptions(a.Options)
		case guide.ReadMatch:
			if _, ok := appValue(a.App); !ok {
				return errAppValue
			}
			reading.App = a.App
		}
		if step.Read == nil {
			step.Read = map[string]*guide.Reading{}
		}
		step.Read[a.Name] = reading
	case "fill":
		return answerFill(step, a, m)
	case "added":
		// Something that the page adds by itself: a count of it, and the
		// line the strip shows while the page shows it.
		if !fieldPattern.MatchString(a.Name) {
			return errFieldName
		}
		if strings.TrimSpace(a.Label) == "" {
			return errAddedLabel
		}
		if step.Read == nil {
			step.Read = map[string]*guide.Reading{}
		}
		step.Read[a.Name] = &guide.Reading{Kind: guide.ReadCount, Control: m}
		step.Added = slices.DeleteFunc(step.Added, func(added *guide.Added) bool { return added.Reading == a.Name })
		step.Added = append(step.Added, &guide.Added{Label: strings.TrimSpace(a.Label), Reading: a.Name})
	default:
		return errAnswer
	}
	return nil
}

func cloneOptions(in map[string]string) map[string]string {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]string, len(in))
	for key, value := range in {
		out[key] = value
	}
	return out
}

// The option key of a reading for a fill with a fixed option label.
const chosen = "chosen"

// putFill puts fill in the step in place of the fill of its field, or last.
func putFill(step *guide.Step, fill *guide.Fill) {
	if i := slices.IndexFunc(step.Fill, func(f *guide.Fill) bool { return f.Field == fill.Field }); i >= 0 {
		step.Fill[i] = fill
	} else {
		step.Fill = append(step.Fill, fill)
	}
}

func answerFill(step *guide.Step, a Answer, m *guide.Matcher) error {
	if !fieldPattern.MatchString(a.Field) {
		return errFieldName
	}
	if a.App != "" {
		if _, ok := appValue(a.App); !ok {
			return errAppValue
		}
	}
	label := a.Label
	if label == "" {
		label = a.Field
	}
	fill := &guide.Fill{Field: a.Field, Label: label, Control: m, Set: a.Set, Reading: a.Field}
	reading := &guide.Reading{Control: m}
	done := &guide.Condition{Reading: a.Field}
	switch {
	case a.Set == guide.SetText && a.App != "" && a.Option == "":
		fill.App = a.App
		reading.Kind, reading.App = guide.ReadMatch, a.App
		done.Op = guide.OpEquals
	case a.Set == guide.SetOption && a.App != "" && a.Option == "":
		fill.App, fill.Options = a.App, cloneOptions(a.Options)
		reading.Kind, reading.Options = guide.ReadSelection, cloneOptions(a.Options)
		done.Op, done.App = guide.OpEquals, a.App
	case a.Set == guide.SetOption && a.App == "" && a.Option != "":
		fill.Option = a.Option
		reading.Kind, reading.Options = guide.ReadSelection, map[string]string{chosen: a.Option}
		done.Op = guide.OpSet
	case a.Set == guide.SetCheck && a.App == "" && a.Option == "":
		reading.Kind = guide.ReadSet
		done.Op = guide.OpSet
	case a.Set == guide.SetDate && a.App != "":
		// A date, typed into the date field that the control shows, after
		// choosing Option when it shows none yet.
		if v, _ := appValue(a.App); v.Kind != "date" {
			return errFillValue
		}
		fill.App, fill.Option = a.App, a.Option
		reading.Kind = guide.ReadDate
		done.Op, done.App = guide.OpEquals, a.App
	default:
		return errFillValue
	}
	if a.Reading != "" && a.Reading != a.Field {
		// The fill follows a reading that the step has, and its Done
		// condition, which the step keeps as it is.
		if step.Read[a.Reading] == nil {
			return errFillReading
		}
		fill.Reading = a.Reading
		// It prepares the fill whose reading it shares, so it comes first.
		step.Fill = slices.DeleteFunc(step.Fill, func(f *guide.Fill) bool { return f.Field == fill.Field })
		at := slices.IndexFunc(step.Fill, func(f *guide.Fill) bool { return f.Reading == a.Reading })
		if at < 0 {
			at = len(step.Fill)
		}
		step.Fill = slices.Insert(step.Fill, at, fill)
		return nil
	}
	putFill(step, fill)
	if step.Read == nil {
		step.Read = map[string]*guide.Reading{}
	}
	step.Read[a.Field] = reading
	step.Done = slices.DeleteFunc(step.Done, func(c *guide.Condition) bool { return c.Reading == a.Field })
	step.Done = append(step.Done, done)
	return nil
}
