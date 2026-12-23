//go:build studio

package guide

import (
	"reflect"
	"strings"
	"testing"
)

func TestTheStripNamesThePlaysStep(t *testing.T) {
	h := testHost(t, "form.json")
	h.NoRelay()
	reply(t, h, "https://guide.test/tokens/new", formRead)
	h.TrackPlay(true)
	h.Expect("permissions")
	h.Navigated("https://guide.test/settings", 2)
	if got := h.Strip(); got.Button != ButtonOpenPage || !strings.Contains(got.Status, "step 3, “Permissions”") {
		t.Fatalf("strip did not follow the play ahead of the page: %+v", got)
	}
	changed := *h.recipe
	changed.Steps = append([]*Step(nil), changed.Steps...)
	step := *changed.Steps[1]
	step.Recognize = &Matcher{Role: "heading", Text: "Repository scope"}
	changed.Steps[1] = &step
	h.Reload(&changed, h.values)
	h.Expect("repository-access")
	if got := h.Strip(); got.Button != "" || got.OpenLink || !strings.Contains(got.Status, "step 2, “Repository access”") {
		t.Fatalf("strip kept the old step's address after an edit: %+v", got)
	}
}

func TestPostFormEvidenceDoesNotCoverThePagesOwnState(t *testing.T) {
	for name, data := range map[string]string{
		"named interruption": `{"page":"ok","lang":"en","states":["sign-in"],"steps":{}}`,
		"discarded reading":  `{"unexpected":true}`,
		"unsupported page":   `{"page":"ok","lang":"de","states":[],"steps":{}}`,
	} {
		t.Run(name, func(t *testing.T) {
			h := testHost(t, "form.json")
			reply(t, h, "https://guide.test/tokens/new", generateRead)
			reply(t, h, "https://guide.test/login", data)
			if got := h.Seen().AfterForm; len(got) != 0 {
				t.Errorf("post-form advice covered %s: %v", name, got)
			}
		})
	}
}

func TestARecipeWithoutStepsSaysSo(t *testing.T) {
	for _, tc := range []struct{ name, title, status string }{
		{"draft", "draft", "This guide has no steps yet."},
		{"", "guide.test", "No guide yet."},
	} {
		t.Run(tc.title, func(t *testing.T) {
			h := NewHost(&Recipe{Name: tc.name, Title: tc.title, Origin: "https://guide.test"}, testValues())
			h.NoRelay()
			for _, page := range []struct{ address, status string }{
				{"https://guide.test/settings", tc.status},
				{"https://idp.test/sign-in", "The guide does nothing on this site. It goes on when you are back on guide.test."},
			} {
				h.Navigated(page.address, 1)
				if h.Tick().Call != nil || h.Press().Call != nil {
					t.Fatalf("a recipe without routes ran a script on %s", page.address)
				}
				want := Strip{Title: tc.title, Status: page.status}
				if got := h.Strip(); !reflect.DeepEqual(got, want) {
					t.Errorf("strip %+v, want %+v", got, want)
				}
			}
		})
	}
}

func TestAnInterruptionStillRunsWithoutCompleteSteps(t *testing.T) {
	r, failures := Parse(readRecipe(t, "form.json"))
	if len(failures) != 0 {
		t.Fatal(failures)
	}
	r.Steps = nil
	h := NewHost(r, testValues())
	h.NoRelay()
	reply(t, h, "https://guide.test/login", `{"page":"ok","lang":"en","states":["sign-in"],"steps":{}}`)
	if strip := h.Strip(); strip.Title != "Sign in" || strip.Status != r.States[0].ByHand || strip.Button != "" {
		t.Fatalf("the strip did not show the complete interruption: %+v", strip)
	}
}

func TestAnExploredAddressDoesNotExpandTemplates(t *testing.T) {
	const address = "https://guide.test/settings?filter={tokenName}"
	h := NewHost(&Recipe{Origin: "https://guide.test", Open: address}, testValues())
	h.NoRelay()
	if got := h.OpenAddress(); got != address {
		t.Fatalf("exploring opened %q, want the typed address %q", got, address)
	}
}

func TestANoRelayHostRelaysNoClickAndReadsNoToken(t *testing.T) {
	h := testHost(t, "form.json")
	h.NoRelay()
	reply(t, h, "https://guide.test/tokens/new", generateRead)
	if got := h.NextAction(); got != 3 {
		t.Fatalf("next action of step %d", got)
	}
	if strip := h.Strip(); strip.Button != "" || strip.Status != "Press Generate token on the page. "+textNoRelay {
		t.Fatalf("strip: %+v", strip)
	}
	if effect := h.Press(); effect.Call != nil {
		t.Fatal("a press made a call")
	}
	reply(t, h, "https://guide.test/tokens/created", `{"page":"ok","lang":"en","states":[],"steps":{"use-token":{"shown":1}}}`)
	if strip := h.Strip(); strip.Button != "" || strip.Copied || strip.Status != textNoToken {
		t.Fatalf("token strip: %+v", strip)
	}
	if effect := h.Press(); effect.Call != nil {
		t.Fatal("a press on the token step made a call")
	}
}

func TestTheStudiosStripShowsTheGuidesTexts(t *testing.T) {
	studioStatuses := map[string]string{
		"form submit": "Press Generate token on the page. The studio leaves this click to you.",
		"form token":  textNoToken,
		"wizard next": "Press Next on the page. The studio leaves this click to you.",
	}
	for _, tc := range stripFixtures {
		t.Run(tc.name, func(t *testing.T) {
			app, studio := testHost(t, tc.recipe), testHost(t, tc.recipe)
			studio.NoRelay()
			for _, h := range []*Host{app, studio} {
				reply(t, h, "https://guide.test"+tc.path, tc.reading)
			}
			want := app.Strip()
			if status := studioStatuses[tc.name]; status != "" {
				want.Status, want.Button, want.Copied = status, "", false
			}
			if got := studio.Strip(); !reflect.DeepEqual(got, want) {
				t.Fatalf("studio strip %+v, want %+v", got, want)
			}
		})
	}
}

func TestReloadReadsTheSamePageWithTheNewRecipe(t *testing.T) {
	h := testHost(t, "form.json")
	reply(t, h, "https://guide.test/tokens/new", formRead)
	recipe, failures := Parse(edit(t, "form.json", func(doc map[string]any) {
		step(doc, 1)["label"] = "Which repositories"
	}))
	if failures != nil {
		t.Fatal(failures)
	}
	read := h.Reload(recipe, h.values).Call
	if read == nil || !strings.Contains(string(read.Input), `"call":"read"`) {
		t.Fatal("a reload did not read the page")
	}
	h.Result(read.Seq, []byte(formRead), true)
	if got := h.Strip().Title; got != "Which repositories" {
		t.Fatalf("strip title %q", got)
	}
}

func TestOnOrigin(t *testing.T) {
	const origin = "https://guide.test"
	for _, tc := range []struct {
		name, recipeOrigin, address string
		want                        bool
	}{
		{"same origin outside routes", origin, origin + "/settings", true},
		{"default port in address", origin, "https://guide.test:443/settings", true},
		{"default port in recipe", origin + ":443", origin + "/settings", true},
		{"other host", origin, "https://other.test/settings", false},
		{"http", origin, "http://guide.test/settings", false},
		{"user info", origin, "https://user@guide.test/settings", false},
		{"unparsable address", origin, "https://%/settings", false},
		{"unparsable recipe origin", "https://%", origin + "/settings", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := NewHost(&Recipe{Origin: tc.recipeOrigin}, testValues())
			if got := h.OnOrigin(tc.address); got != tc.want {
				t.Errorf("OnOrigin(%q) with recipe origin %q = %t, want %t", tc.address, tc.recipeOrigin, got, tc.want)
			}
		})
	}
	t.Run("after reload", func(t *testing.T) {
		const next = "https://other.test"
		h := NewHost(&Recipe{Origin: origin}, testValues())
		h.Reload(&Recipe{Origin: next}, testValues())
		if h.OnOrigin(origin) || !h.OnOrigin(next) {
			t.Fatal("the origin check did not follow the reloaded recipe")
		}
	})
}
