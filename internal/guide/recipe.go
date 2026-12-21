// Package guide holds the token guide's recipes and its host: the recipe
// types and their check, the fixed list of app values that a recipe can
// name, the engine that reads the current step from the page, and the host
// that checks every reply of the page script and holds a read token.
//
// A recipe is data. The configuration app runs only recipes embedded at
// build time; the guide studio reads and writes recipe files. Both parse
// them with Parse, which runs the same check.
package guide

import (
	"bytes"
	"encoding/json"
)

// Recipe is one guide: an ordered list of steps for one provider and one
// kind of credential.
type Recipe struct {
	// Name is the recipe's file name without .json.
	Name string `json:"name"`
	// Title names the guide in its window's title.
	Title string `json:"title"`
	// Version rises with each change of the recipe.
	Version    int    `json:"version"`
	Service    string `json:"service"`
	Credential string `json:"credential"`
	// Origin is the exact HTTPS origin of the guide's pages.
	Origin string `json:"origin"`
	// Routes are the paths of the guide's pages; "*" stands for one segment.
	Routes []string `json:"routes"`
	// Languages are the page languages the matchers' texts are written in,
	// as primary language subtags, English first.
	Languages []string `json:"languages"`
	// Open is the opening address. "{NAME}" stands for an app value.
	Open string `json:"open"`
	// TokenForm is the prefix that a read token must have.
	TokenForm string   `json:"tokenForm,omitempty"`
	States    []*State `json:"states,omitempty"`
	Steps     []*Step  `json:"steps"`
	// Scrub names personal values on pages the guide studio captures; the
	// configuration app ignores it.
	Scrub *Scrub `json:"scrub,omitempty"`
}

// State is a page state such as a sign-in: a page with no fill.
type State struct {
	ID        string   `json:"id"`
	Label     string   `json:"label"`
	Recognize *Matcher `json:"recognize"`
	ByHand    string   `json:"byHand"`
}

// Step is one step of the guide.
type Step struct {
	ID        string              `json:"id"`
	Label     string              `json:"label"`
	Recognize *Matcher            `json:"recognize"`
	Read      map[string]*Reading `json:"read,omitempty"`
	Fill      []*Fill             `json:"fill,omitempty"`
	// Preset names the fills that the opening address already sets, which
	// make the step a verify step.
	Preset []*Preset `json:"preset,omitempty"`
	// Done may be empty only on a step without a fill, such as one whose
	// next action or by-hand sentence moves the page on: such a step stays
	// open while the page shows it.
	Done []*Condition `json:"done,omitempty"`
	Next *Next        `json:"next,omitempty"`
	// Added lists what the page sets by itself, such as the Metadata
	// permission that GitHub adds; the strip lists each as added, never as
	// a difference.
	Added []*Added `json:"added,omitempty"`
	// Token is the field that shows the new token. Only the last step has one.
	Token  *Matcher `json:"token,omitempty"`
	ByHand string   `json:"byHand"`
}

// Matcher finds elements on the page by exactly one of: the text of a form
// control's label, an accessible role and name, a name attribute, or a CSS
// selector. Within scopes it to the one element that another matcher finds.
type Matcher struct {
	Label  string   `json:"label,omitempty"`
	Role   string   `json:"role,omitempty"`
	Text   string   `json:"text,omitempty"`
	Named  string   `json:"named,omitempty"`
	CSS    string   `json:"css,omitempty"`
	Within *Matcher `json:"within,omitempty"`
}

// Reading kinds.
const (
	ReadSet       = "set"
	ReadCount     = "count"
	ReadDate      = "date"
	ReadSelection = "selection"
	ReadMatch     = "match"
)

// Reading is one state that the page script may return for a step. No
// kind returns a field's text.
type Reading struct {
	Kind    string   `json:"kind"`
	Control *Matcher `json:"control"`
	// Options maps each value a selection can report to its label on the
	// page.
	Options map[string]string `json:"options,omitempty"`
	// App is the app value that a match compares with.
	App string `json:"app,omitempty"`
}

// Fill kinds.
const (
	SetText   = "text"
	SetOption = "option"
	SetCheck  = "check"
	// SetDate types a date, YYYY-MM-DD, into a date field. When the field
	// shows only after an option is chosen, such as GitHub's Custom
	// expiry, Option names that option.
	SetDate = "date"
)

// Fill is one field that Fill this step sets.
type Fill struct {
	Field   string   `json:"field"`
	Label   string   `json:"label"`
	Control *Matcher `json:"control"`
	Set     string   `json:"set"`
	// App is the app value to set. Option, a fixed option label, is the
	// alternative for an option; for a date, it is the option that shows
	// the date field.
	App    string `json:"app,omitempty"`
	Option string `json:"option,omitempty"`
	// Options maps each app value to its option label on the page.
	Options map[string]string `json:"options,omitempty"`
	// Reading names the step's reading whose Done conditions say whether
	// this field is already set.
	Reading string `json:"reading"`
}

// Preset is a fill that the opening address sets with its query parameter.
type Preset struct {
	Fill      string `json:"fill"`
	Parameter string `json:"parameter"`
}

// Condition operators.
const (
	OpSet         = "set"
	OpEquals      = "equals"
	OpIncludesAll = "includesAll"
	OpAtLeast     = "atLeast"
	OpBefore      = "before"
)

// Condition compares one reading of its step with an app value or a fixed
// value.
type Condition struct {
	Reading string `json:"reading"`
	Op      string `json:"op"`
	App     string `json:"app,omitempty"`
	// Value is a fixed string or whole number.
	Value any `json:"value,omitempty"`
	// Days is the number of days ahead for before, when App is not set.
	Days *int `json:"days,omitempty"`
	Not  bool `json:"not,omitempty"`
}

// Next is the page button that moves the page on.
type Next struct {
	Label   string       `json:"label"`
	Control *Matcher     `json:"control"`
	Submits bool         `json:"submits,omitempty"`
	When    []*Condition `json:"when,omitempty"`
	// AfterFill offers the action only after the guide filled a field on
	// the page since it last loaded, such as Update on a page that edits in
	// place, which looks the same before and after its save.
	AfterFill bool `json:"afterFill,omitempty"`
}

// Added is one thing that the page sets by itself: the strip lists Label,
// as added, while the step's Reading shows it.
type Added struct {
	Label   string `json:"label"`
	Reading string `json:"reading"`
}

// Scrub names personal values on pages the guide studio captures; the
// configuration app ignores it.
type Scrub struct {
	Collect []*Collect `json:"collect"`
}

// Collect is one element whose text, or one attribute, is personal.
type Collect struct {
	Kind      string   `json:"kind"`
	Control   *Matcher `json:"control"`
	Attribute string   `json:"attribute,omitempty"`
	// Pattern, a regular expression with one group, takes the value out of
	// part of the text or the attribute, such as a token's ID in a link.
	Pattern string `json:"pattern,omitempty"`
}

// Parse decodes and checks a recipe. It returns the recipe only when the
// check finds no failure.
func Parse(data []byte) (*Recipe, []Failure) {
	recipe, failures := decode(data)
	if len(failures) > 0 {
		return nil, failures
	}
	if failures := check(recipe); len(failures) > 0 {
		return nil, failures
	}
	return recipe, nil
}

// Check returns every failure of a recipe file; none for a recipe that the
// app would run.
func Check(data []byte) []Failure {
	_, failures := Parse(data)
	return failures
}

// Format encodes a recipe as the recipe file holds it. It does not check
// the recipe.
func Format(recipe *Recipe) ([]byte, error) {
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(recipe); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// Step returns the step with the given id, or nil.
func (r *Recipe) Step(id string) *Step {
	for _, step := range r.Steps {
		if step.ID == id {
			return step
		}
	}
	return nil
}

func (s *Step) fill(field string) *Fill {
	for _, fill := range s.Fill {
		if fill.Field == field {
			return fill
		}
	}
	return nil
}
