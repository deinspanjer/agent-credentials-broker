package guidestudio

import (
	"testing"
	"time"

	"github.com/deinspanjer/agent-credentials-broker/internal/guide"
)

var testNow = time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)

// presetStep is a working copy whose first step has a typed name and a
// fixed access option, started at the provider's home page.
func presetStep(t *testing.T) *guide.Recipe {
	t.Helper()
	r := newWorkingCopy()
	r.Open, r.Routes = "https://guide.test/?tab=start", []string{"/", "/tokens/new", "/tokens/created"}
	mustApply(t, r, `{"op":"addStep","step":-1}`,
		`{"op":"answer","step":0,`+heading+`,"answer":{"as":"recognize"}}`,
		`{"op":"answer","step":0,"matcher":{"label":"Token name"},"answer":{"as":"fill","field":"name","set":"text","app":"tokenName"}}`,
		`{"op":"answer","step":0,"matcher":{"label":"Contents"},"answer":{"as":"fill","field":"contents","set":"option","app":"contentsAccess","options":{"write":"Read and write"}}}`,
		`{"op":"setStep","step":0,"id":"form","label":"Form","byHand":"Fill in the form."}`)
	return r
}

func presetOn(t *testing.T, r *guide.Recipe, page, edit string) {
	t.Helper()
	var e Edit
	if err := decode([]byte(edit), &e); err != nil {
		t.Fatal(err)
	}
	e.Page = page
	if err := Apply(r, e); err != nil {
		t.Fatalf("%s: %v", edit, err)
	}
}

func TestMarkingAPresetBuildsTheOpeningAddressOnThePageThatShowsTheField(t *testing.T) {
	r := presetStep(t)
	const form = "https://guide.test/tokens/new?name=old"
	// The page moves the opening address and drops the starting query.
	presetOn(t, r, form, `{"op":"setPreset","step":0,"fill":"name","parameter":"name"}`)
	if want := "https://guide.test/tokens/new?name={tokenName}"; r.Open != want {
		t.Fatalf("open %s, want %s", r.Open, want)
	}
	presetOn(t, r, form, `{"op":"setPreset","step":0,"fill":"contents","parameter":"contents","value":"write"}`)
	presetOn(t, r, form, `{"op":"setPreset","step":0,"fill":"name","parameter":"name","value":"Agent broker"}`)
	if want := "https://guide.test/tokens/new?name=Agent%20broker&contents=write"; r.Open != want {
		t.Fatalf("open %s, want %s", r.Open, want)
	}
	presetOn(t, r, form, `{"op":"setPreset","step":0,"fill":"name","parameter":"title","app":"tokenName"}`)
	if want := "https://guide.test/tokens/new?contents=write&title={tokenName}"; r.Open != want {
		t.Fatalf("a renamed parameter: open %s, want %s", r.Open, want)
	}
	checks(t, r)
	// The guide opens it with the app's values.
	values := DefaultValues(testNow)
	if got, want := guide.NewHost(r, values).OpenAddress(), "https://guide.test/tokens/new?contents=write&title=agent-credentials-broker%202026-12-01"; got != want {
		t.Fatalf("the guide opens %s, want %s", got, want)
	}
	// A page of another origin leaves the opening address's page.
	presetOn(t, r, "https://elsewhere.test/x", `{"op":"setPreset","step":0,"fill":"contents","parameter":"contents","app":"contentsAccess"}`)
	if want := "https://guide.test/tokens/new?contents={contentsAccess}&title={tokenName}"; r.Open != want {
		t.Fatalf("open %s, want %s", r.Open, want)
	}
	// Removing a preset, or its field, removes its parameter.
	presetOn(t, r, form, `{"op":"setPreset","step":0,"fill":"contents","parameter":""}`)
	mustApply(t, r, `{"op":"removeControl","step":0,"path":"fill.name"}`)
	if want := "https://guide.test/tokens/new"; r.Open != want || len(r.Steps[0].Preset) != 0 {
		t.Fatalf("open %s, presets %v", r.Open, r.Steps[0].Preset)
	}
	checks(t, r)
}

func TestAStartingAddressWithAFragmentGivesAPresetAQuery(t *testing.T) {
	r := presetStep(t)
	r.Open = "https://guide.test/tokens/new?tab=general#section"
	presetOn(t, r, "https://guide.test/tokens/new?tab=general#section", `{"op":"setPreset","step":0,"fill":"name","parameter":"name"}`)
	if want := "https://guide.test/tokens/new?tab=general&name={tokenName}"; r.Open != want {
		t.Fatalf("open %s, want %s", r.Open, want)
	}
	checks(t, r)
}

func TestOpenWithPresetsLoadsTheOpeningAddressWithTheAppValues(t *testing.T) {
	ts := newTestStudio(t)
	ts.address = "https://guide.test/tokens/new"
	ts.answer = pageAnswers
	ts.putRecipe(t, "test-form", parse(t, readTestRecipe(t, "form.json")))
	ts.must(t, "studio.values", valuesView{TokenName: "my token", ExpiryDays: 30, Contents: "read", Issues: "write", PullRequests: "write"})
	ts.must(t, "studio.open", map[string]string{"name": "test-form"})
	view := ts.must(t, "studio.state", nil).(recipeView)
	want := "https://guide.test/tokens/new?name=my%20token&expires_in=30&contents=write&issues=write&pull_requests=write"
	if view.OpenAddress != want {
		t.Fatalf("shown %s, want %s", view.OpenAddress, want)
	}
	ts.must(t, "studio.openPresets", nil)
	w := ts.window(t)
	w.mu.Lock()
	last := w.calls[len(w.calls)-1]
	w.mu.Unlock()
	if last["call"] != "visit" || last["address"] != want || last["origin"] != "https://guide.test" {
		t.Fatalf("call %v", last)
	}
	// On a page of another origin, such as a sign-in, it loads nothing.
	w.mu.Lock()
	w.address, w.calls = "https://idp.test/sso", nil
	w.mu.Unlock()
	if _, err := ts.do(t, "studio.openPresets", nil); err != errElsewhere {
		t.Fatalf("err %v", err)
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if len(w.calls) != 0 {
		t.Fatalf("calls %v", w.calls)
	}
}

func TestANewRecipesServiceIsItsSitesLabel(t *testing.T) {
	for host, want := range map[string]string{
		"github.com": "github", "api.github.com": "github", "bitbucket.org": "bitbucket", "id.atlassian.com": "atlassian",
		"www.example.co.uk": "example", "guide.test": "guide", "localhost": "service", "192.0.2.1": "service",
	} {
		if got := serviceOf(host); got != want {
			t.Errorf("%s: %s, want %s", host, got, want)
		}
	}
}

func TestANewRecipesOpeningAddressDropsTheStartingFragment(t *testing.T) {
	ts := newTestStudio(t)
	ts.must(t, "studio.new", map[string]string{"name": "example-token", "address": "https://guide.test/settings?tab=general#section"})
	if open := ts.must(t, "studio.state", nil).(recipeView).Recipe.Open; open != "https://guide.test/settings?tab=general" {
		t.Fatalf("open %s", open)
	}
}
