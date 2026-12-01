package guidestudio

import (
	"encoding/json"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/deinspanjer/agent-credentials-broker/internal/guide"
)

func personalOf(t *testing.T, ts *testStudio) []Personal {
	t.Helper()
	switch view := ts.must(t, "studio.state", nil).(type) {
	case recipeView:
		return view.Personal
	case homeView:
		return view.Personal
	}
	t.Fatal("no view")
	return nil
}

func TestAMarkedPersonalValueIsScrubbedFromTheNextFixtureAndNeverWritten(t *testing.T) {
	var mu sync.Mutex
	scrubbed := false
	var sent []any
	ts := countedStudioWith(t, "https://guide.test/tokens/new", func(input map[string]any) (string, bool) {
		mu.Lock()
		defer mu.Unlock()
		switch input["call"] {
		case "personal":
			return `{"page":"ok","value":"  octo-dev\n"}`, true
		case "fixture":
			sent = input["personal"].([]any)
			if !scrubbed {
				// A page scrub that missed the value.
				return `{"page":"ok","html":"<!DOCTYPE html>\n<p>Signed in as\nOcto-Dev</p>\n","address":"https://guide.test/tokens/new","report":[]}`, true
			}
			return `{"page":"ok","html":"<!DOCTYPE html>\n<p>Signed in as login-placeholder</p>\n","address":"https://guide.test/tokens/new",` +
				`"report":[{"kind":"login","session":0,"placeholder":"login-placeholder","count":1}]}`, true
		}
		return pageAnswers(input)
	})
	ts.must(t, "studio.markPersonal", map[string]any{"kind": "login", "matcher": guide.Matcher{CSS: "#user"}})
	if got := personalOf(t, ts); !slices.Equal(got, []Personal{{Kind: "login", Value: "octo-dev"}}) {
		t.Fatalf("personal values %+v", got)
	}
	before := tree(t, ts.root)

	// The value reaches the page's scrub, and the Go side refuses a fixture
	// that still holds it.
	result := ts.must(t, "studio.save", map[string]any{"fixture": true, "step": 0}).(saveResult)
	if len(result.Leaks) != 1 || result.Leaks[0].Kind != "personal value (login)" || result.Leaks[0].Line != 3 {
		t.Fatalf("leaks %+v", result.Leaks)
	}
	if _, err := ts.do(t, "studio.write", nil); err != errNothing {
		t.Fatalf("write after a refusal: %v", err)
	}
	mu.Lock()
	if want := []any{map[string]any{"kind": "login", "value": "octo-dev"}}; !slices.EqualFunc(sent, want, func(a, b any) bool {
		x, _ := json.Marshal(a)
		y, _ := json.Marshal(b)
		return string(x) == string(y)
	}) {
		t.Fatalf("the page's scrub got %v", sent)
	}
	scrubbed = true
	mu.Unlock()
	if after := tree(t, ts.root); len(after) != len(before) {
		t.Fatalf("a refused save wrote: %v", after)
	}

	// The scrubbed fixture is written, and no file holds the value.
	ts.must(t, "studio.save", map[string]any{"fixture": true, "step": 0})
	view := ts.must(t, "studio.state", nil).(recipeView)
	if view.Pending == nil || !strings.Contains(string(view.Pending.Report), `"value":"octo-dev"`) {
		t.Fatalf("pending %+v", view.Pending)
	}
	ts.must(t, "studio.write", map[string]bool{"replace": true})
	files := tree(t, ts.root)
	if !strings.Contains(files["testdata/guides/test-form/name-expiry.html"], "login-placeholder") {
		t.Fatalf("fixture %q", files["testdata/guides/test-form/name-expiry.html"])
	}
	for file, content := range files {
		if strings.Contains(strings.ToLower(content), "octo-dev") {
			t.Errorf("%s holds the marked value", file)
		}
	}
}

func TestValuesThatTheRecipesRulesFindJoinThePersonalValuesAsCollected(t *testing.T) {
	ts := newTestStudio(t)
	var mu sync.Mutex
	var collect []any
	ts.address = "https://guide.test/tokens/new"
	ts.answer = func(input map[string]any) (string, bool) {
		if input["call"] != "count" {
			return pageAnswers(input)
		}
		mu.Lock()
		collect, _ = input["collect"].([]any)
		mu.Unlock()
		out, _ := json.Marshal(map[string]any{"page": "ok", "counts": map[string]Count{}, "collected": []Personal{
			{Kind: "login", Value: "octo-dev"}, {Kind: "login", Value: "OCTO-DEV"}, {Kind: "login", Value: testToken}, {Kind: "Login", Value: "x-y"},
		}})
		return string(out), true
	}
	r := parse(t, readTestRecipe(t, "form.json"))
	r.Scrub = &guide.Scrub{Collect: []*guide.Collect{{Kind: "login", Control: &guide.Matcher{CSS: "meta[name=user-login]"}, Attribute: "content"}}}
	ts.putRecipe(t, "test-form", r)
	ts.must(t, "studio.open", map[string]string{"name": "test-form"})
	ts.must(t, "studio.state", nil) // The page's first read.
	want := []Personal{{Kind: "login", Value: "octo-dev", Collected: true}}
	if got := personalOf(t, ts); !slices.Equal(got, want) {
		t.Fatalf("personal values %+v", got)
	}
	mu.Lock()
	if len(collect) != 1 {
		t.Fatalf("the count ran the rules %v", collect)
	}
	mu.Unlock()
	// Values that the developer types replace the typed ones only.
	ts.must(t, "studio.personal", map[string]any{"values": []Personal{{Kind: "name", Value: "Ada Lovelace", Collected: true}}})
	want = []Personal{{Kind: "name", Value: "Ada Lovelace"}, {Kind: "login", Value: "octo-dev", Collected: true}}
	if got := personalOf(t, ts); !slices.Equal(got, want) {
		t.Fatalf("personal values %+v", got)
	}
}

func TestAPickThatShowsNoUsableValueAddsNothing(t *testing.T) {
	for name, value := range map[string]string{"a token": testToken, "one character": "x", "nothing": ""} {
		t.Run(name, func(t *testing.T) {
			ts := countedStudioWith(t, "https://guide.test/tokens/new", func(input map[string]any) (string, bool) {
				if input["call"] == "personal" {
					out, _ := json.Marshal(map[string]string{"page": "ok", "value": value})
					return string(out), true
				}
				return pageAnswers(input)
			})
			if _, err := ts.do(t, "studio.markPersonal", map[string]any{"kind": "login", "matcher": guide.Matcher{CSS: "#x"}}); err != errPersonalPick {
				t.Fatalf("err %v", err)
			}
			if got := personalOf(t, ts); len(got) != 0 {
				t.Fatalf("personal values %+v", got)
			}
		})
	}
}

func TestAValueMarkedAfterTheSaveStillStopsTheWrite(t *testing.T) {
	ts := countedStudioWith(t, "https://guide.test/tokens/new", func(input map[string]any) (string, bool) {
		switch input["call"] {
		case "personal":
			return `{"page":"ok","value":"late-login"}`, true
		case "fixture":
			return `{"page":"ok","html":"<!DOCTYPE html>\n<p>late-login</p>\n","address":"https://guide.test/tokens/new","report":[]}`, true
		}
		return pageAnswers(input)
	})
	ts.must(t, "studio.save", map[string]any{"fixture": true, "step": 0})
	if view := ts.must(t, "studio.state", nil).(recipeView); view.Pending == nil {
		t.Fatal("not pending")
	}
	before := tree(t, ts.root)
	ts.must(t, "studio.markPersonal", map[string]any{"kind": "login", "matcher": guide.Matcher{CSS: "#user"}})
	result := ts.must(t, "studio.write", map[string]bool{"replace": true}).(saveResult)
	if len(result.Leaks) != 1 || result.Leaks[0].Kind != "personal value (login)" {
		t.Fatalf("result %+v", result)
	}
	if after := tree(t, ts.root); len(after) != len(before) || after["testdata/guides/test-form/name-expiry.html"] != before["testdata/guides/test-form/name-expiry.html"] {
		t.Fatal("the write went ahead")
	}
}

func TestATypedValueKeepsItsInnerSpacing(t *testing.T) {
	ts := newTestStudio(t)
	ts.must(t, "studio.personal", map[string]any{"values": []Personal{{Kind: "name", Value: " Ada  Lovelace "}}})
	if got := personalOf(t, ts); !slices.Equal(got, []Personal{{Kind: "name", Value: "Ada  Lovelace"}}) {
		t.Fatalf("personal values %+v", got)
	}
}
