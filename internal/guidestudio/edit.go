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
	// setDone.
	Done []*guide.Condition `json:"done"`
	// setPreset: a fill of the step and its query parameter; an empty
	// parameter removes the preset.
	Fill      string        `json:"fill"`
	Parameter string        `json:"parameter"`
	Answer    *Answer       `json:"answer"`
	Recipe    *RecipeFields `json:"recipe"`
}

// Answer says what a picked element is.
type Answer struct {
	// As is recognize, fill, read, next, or token.
	As string `json:"as"`
	// A fill: its field, label, how it is set, and the app value or fixed
	// option label that sets it.
	Field   string            `json:"field"`
	Label   string            `json:"label"`
	Set     string            `json:"set"`
	App     string            `json:"app"`
	Option  string            `json:"option"`
	Options map[string]string `json:"options"`
	// A reading: its name and kind; Options and App as the kind needs.
	Name string `json:"name"`
	Kind string `json:"kind"`
	// A next action: Label, and whether it submits.
	Submits bool `json:"submits"`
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
	errNoParameter Error = "The opening address has no such parameter."
	errNoFill      Error = "The step has no such field."
	errUnknownEdit Error = "The studio does not have this change."
	errAnswer      Error = "The studio does not know this answer."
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
		return removeControl(step, e.Path)
	case "setDone":
		step.Done = conditions(e.Done)
	case "setPreset":
		return setPreset(r, step, e.Fill, e.Parameter)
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

func removeControl(step *guide.Step, path string) error {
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
		step.Preset = slices.DeleteFunc(step.Preset, func(p *guide.Preset) bool { return p.Fill == name })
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

// openQuery returns the opening address's query, with each app value
// replaced by a stand-in.
func openQuery(open string) url.Values {
	u, err := url.Parse(regexp.MustCompile(`\{[^{}]*\}`).ReplaceAllString(open, "x"))
	if err != nil {
		return nil
	}
	return u.Query()
}

func setPreset(r *guide.Recipe, step *guide.Step, field, parameter string) error {
	if fillOf(step, field) == nil {
		return errNoFill
	}
	if parameter != "" && !openQuery(r.Open).Has(parameter) {
		return errNoParameter
	}
	step.Preset = slices.DeleteFunc(step.Preset, func(p *guide.Preset) bool { return p.Fill == field })
	if parameter == "" {
		return nil
	}
	step.Preset = append(step.Preset, &guide.Preset{Fill: field, Parameter: parameter})
	return nil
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
		next := &guide.Next{Label: label, Control: m, Submits: a.Submits}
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
	default:
		return errFillValue
	}
	if i := slices.IndexFunc(step.Fill, func(f *guide.Fill) bool { return f.Field == a.Field }); i >= 0 {
		step.Fill[i] = fill
	} else {
		step.Fill = append(step.Fill, fill)
	}
	if step.Read == nil {
		step.Read = map[string]*guide.Reading{}
	}
	step.Read[a.Field] = reading
	step.Done = slices.DeleteFunc(step.Done, func(c *guide.Condition) bool { return c.Reading == a.Field })
	step.Done = append(step.Done, done)
	return nil
}
