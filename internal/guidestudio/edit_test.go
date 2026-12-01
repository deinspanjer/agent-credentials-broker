package guidestudio

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/deinspanjer/agent-credentials-broker/internal/guide"
)

// apply decodes an edit as the interface sends it and applies it.
func apply(t *testing.T, r *guide.Recipe, edit string) error {
	t.Helper()
	var e Edit
	if err := decode(json.RawMessage(edit), &e); err != nil {
		t.Fatalf("%s: %v", edit, err)
	}
	return Apply(r, e)
}

func mustApply(t *testing.T, r *guide.Recipe, edits ...string) {
	t.Helper()
	for _, edit := range edits {
		if err := apply(t, r, edit); err != nil {
			t.Fatalf("%s: %v", edit, err)
		}
	}
}

func newWorkingCopy() *guide.Recipe {
	return &guide.Recipe{
		Name: "built", Title: "Built", Version: 1, Service: "guide-test", Credential: "token", TokenForm: "github_pat_",
		Origin: "https://guide.test", Routes: []string{"/tokens/new", "/tokens/created"}, Languages: []string{"en"},
		Open: "https://guide.test/tokens/new?name={tokenName}&expires_in={expiryDays}", Steps: []*guide.Step{},
	}
}

func checks(t *testing.T, r *guide.Recipe) {
	t.Helper()
	data, err := guide.Format(r)
	if err != nil {
		t.Fatal(err)
	}
	if failures := guide.Check(data); failures != nil {
		t.Fatalf("the recipe fails the check: %v\n%s", failures, data)
	}
}

const heading = `"matcher":{"role":"heading","text":"Step"}`

func TestARecipeBuiltFromEachAnswerPassesTheCheck(t *testing.T) {
	r := newWorkingCopy()
	mustApply(t, r,
		// A verify step: a typed text, an option from an app value, both preset.
		`{"op":"addStep","step":-1}`,
		`{"op":"answer","step":0,`+heading+`,"answer":{"as":"recognize"}}`,
		`{"op":"answer","step":0,"matcher":{"label":"Token name"},"answer":{"as":"fill","field":"name","label":"Name","set":"text","app":"tokenName"}}`,
		`{"op":"answer","step":0,"matcher":{"label":"Expiration"},"answer":{"as":"fill","field":"expiry","set":"option","app":"expiryDays","options":{"30":"30 days","90":"90 days"}}}`,
		`{"op":"setPreset","step":0,"fill":"name","parameter":"name"}`,
		`{"op":"setPreset","step":0,"fill":"expiry","parameter":"expires_in"}`,
		`{"op":"setStep","step":0,"id":"name-expiry","label":"Name and expiry","byHand":"Type the name and choose the expiry."}`,
		// A fixed option label and a checked box.
		`{"op":"addStep","step":0}`,
		`{"op":"answer","step":1,`+heading+`,"answer":{"as":"recognize"}}`,
		`{"op":"answer","step":1,"matcher":{"role":"group","text":"Repository access"},"answer":{"as":"fill","field":"access","set":"option","option":"All repositories"}}`,
		`{"op":"answer","step":1,"matcher":{"named":"agree"},"answer":{"as":"fill","field":"agree","set":"check"}}`,
		`{"op":"setStep","step":1,"id":"access","label":"Access","byHand":"Choose All repositories."}`,
		// Readings, a Done condition with a whole number, and a next action.
		`{"op":"addStep","step":1}`,
		`{"op":"answer","step":2,`+heading+`,"answer":{"as":"recognize"}}`,
		`{"op":"answer","step":2,"matcher":{"role":"button","text":"Generate token"},"answer":{"as":"read","name":"button","kind":"count"}}`,
		`{"op":"answer","step":2,"matcher":{"css":"#expires-on"},"answer":{"as":"read","name":"expires","kind":"date"}}`,
		`{"op":"answer","step":2,"matcher":{"label":"Contents"},"answer":{"as":"read","name":"contents","kind":"selection","options":{"write":"Read and write"}}}`,
		`{"op":"answer","step":2,"matcher":{"label":"Token name"},"answer":{"as":"read","name":"same-name","kind":"match","app":"tokenName"}}`,
		`{"op":"answer","step":2,"matcher":{"named":"flag"},"answer":{"as":"read","name":"flag","kind":"set"}}`,
		`{"op":"setDone","step":2,"done":[{"reading":"button","op":"equals","value":0},{"reading":"expires","op":"before","app":"expiryDays"},
			{"reading":"contents","op":"equals","value":"write"},{"reading":"same-name","op":"equals"},{"reading":"flag","op":"set","not":true}]}`,
		`{"op":"answer","step":2,"matcher":{"role":"button","text":"Generate token"},"answer":{"as":"next","label":"Generate token","submits":true}}`,
		`{"op":"setStep","step":2,"id":"generate","label":"Generate token","byHand":"Press Generate token."}`,
		// The token field, on the last step.
		`{"op":"addStep","step":2}`,
		`{"op":"answer","step":3,`+heading+`,"answer":{"as":"recognize"}}`,
		`{"op":"answer","step":3,"matcher":{"role":"heading","text":"Token created"},"answer":{"as":"read","name":"shown","kind":"count"}}`,
		`{"op":"setDone","step":3,"done":[{"reading":"shown","op":"equals","value":0}]}`,
		`{"op":"answer","step":3,"matcher":{"label":"New token"},"answer":{"as":"token"}}`,
		`{"op":"setStep","step":3,"id":"use-token","label":"Use the token","byHand":"Copy the token."}`,
		// A page state.
		`{"op":"addState"}`,
		`{"op":"answer","step":0,"state":true,"matcher":{"role":"heading","text":"Sign in"},"answer":{"as":"recognize"}}`,
		`{"op":"setStep","step":0,"state":true,"id":"sign-in","label":"Sign in","byHand":"Sign in on the page."}`,
	)
	checks(t, r)
	if done := r.Steps[2].Done[0]; done.Value != 0 {
		t.Fatalf("a whole number arrives as %T", done.Value)
	}
	if fill := r.Steps[0].Fill[0]; r.Steps[0].Read[fill.Reading].App != "tokenName" {
		t.Fatal("a typed fill does not read its field against its app value")
	}
}

func TestAnAnswerThatTheRecipeCannotHoldIsRefusedAndChangesNothing(t *testing.T) {
	r := newWorkingCopy()
	mustApply(t, r, `{"op":"addStep","step":-1}`, `{"op":"addStep","step":0}`, `{"op":"addState"}`,
		`{"op":"answer","step":0,"matcher":{"label":"Token name"},"answer":{"as":"fill","field":"name","set":"text","app":"tokenName"}}`)
	before, _ := guide.Format(r)
	for edit, want := range map[string]error{
		`{"op":"answer","step":0,"matcher":{"label":"New token"},"answer":{"as":"token"}}`:                                                errTokenStep,
		`{"op":"answer","step":1,"matcher":{"label":"X"},"answer":{"as":"fill","field":"x","set":"text","app":"password"}}`:               errAppValue,
		`{"op":"answer","step":1,"matcher":{"label":"X"},"answer":{"as":"fill","field":"x","set":"text"}}`:                                errFillValue,
		`{"op":"answer","step":1,"matcher":{"label":"X"},"answer":{"as":"fill","field":"x","set":"check","option":"Yes"}}`:                errFillValue,
		`{"op":"answer","step":0,"state":true,"matcher":{"label":"X"},"answer":{"as":"fill","field":"x","set":"text","app":"tokenName"}}`: errState,
		`{"op":"setPreset","step":0,"fill":"name","parameter":"a b"}`:                                                                     errParameter,
		`{"op":"setPreset","step":0,"fill":"name","parameter":"repos","app":"repositories"}`:                                              errPresetValue,
		`{"op":"setPreset","step":0,"fill":"name","parameter":"name","app":"tokenName","value":"x"}`:                                      errPresetValue,
		`{"op":"setPreset","step":0,"fill":"name","parameter":"name","value":"{tokenName}"}`:                                              errPresetValue,
		`{"op":"setPreset","step":0,"fill":"title","parameter":"title"}`:                                                                  errNoFill,
	} {
		if err := apply(t, r, edit); !errors.Is(err, want) {
			t.Errorf("%s: %v", edit, err)
		}
	}
	if after, _ := guide.Format(r); string(after) != string(before) {
		t.Fatal("a refused edit changed the recipe")
	}
}
