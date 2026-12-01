package guidestudio

import (
	"encoding/json"
	"os"
	"slices"
	"testing"

	"github.com/deinspanjer/agent-credentials-broker/internal/guide"
)

// pageAnswers answers the pick script as a page where every matcher finds
// exactly one element, and whose fixture is a clean page.
func pageAnswers(input map[string]any) (string, bool) {
	switch input["call"] {
	case "count":
		counts := map[string]Count{}
		for key := range input["matchers"].(map[string]any) {
			counts[key] = Count{Count: 1, One: true}
		}
		out, _ := json.Marshal(map[string]any{"page": "ok", "counts": counts})
		return string(out), true
	case "fixture":
		return `{"page":"ok","html":"<!DOCTYPE html>\n<p>page</p>\n","address":"https://guide.test/x","report":[]}`, true
	}
	return `{"page":"ok"}`, true
}

// countedStudio opens test-form, with a fixture per step, on a page at
// address where every matcher finds one element.
func countedStudio(t *testing.T, address string) *testStudio {
	t.Helper()
	return countedStudioWith(t, address, pageAnswers)
}

// countedStudioWith is countedStudio on a page that answers with answer.
func countedStudioWith(t *testing.T, address string, answer func(map[string]any) (string, bool)) *testStudio {
	t.Helper()
	ts := newTestStudio(t)
	ts.address, ts.answer = address, answer
	for _, step := range []string{"name-expiry", "repository-access", "permissions", "generate", "use-token"} {
		if err := ts.store.Write("test-form", formRecipe(t, "test-form", 1), []*Fixture{fixture(step, "<p>"+step+"</p>", 1)}, nil); err != nil {
			t.Fatal(err)
		}
	}
	ts.must(t, "studio.open", map[string]string{"name": "test-form"})
	ts.must(t, "studio.state", nil) // The first count.
	return ts
}

func failuresOf(t *testing.T, result any) []guide.Failure {
	t.Helper()
	r, ok := result.(saveResult)
	if !ok {
		t.Fatalf("result %T", result)
	}
	return r.Failures
}

func TestASaveRefusesToWriteAnotherStepsUnsavedChange(t *testing.T) {
	ts := countedStudio(t, "https://guide.test/tokens/new")
	before, _ := os.ReadFile(ts.store.recipePath("test-form"))
	ts.must(t, "studio.edit", Edit{Op: "setMatcher", Step: 0, Path: "recognize", Matcher: &guide.Matcher{Role: "heading", Text: "Name"}})
	ts.must(t, "studio.state", nil)
	want := []guide.Failure{{Path: "steps.0", Text: textUnsavedStep}}
	for _, body := range []map[string]any{{"fixture": false}, {"fixture": true, "step": 1}} {
		if got := failuresOf(t, ts.must(t, "studio.save", body)); !slices.Equal(got, want) {
			t.Fatalf("%v: failures %v", body, got)
		}
	}
	if after, _ := os.ReadFile(ts.store.recipePath("test-form")); string(after) != string(before) {
		t.Fatal("a refused save wrote the recipe")
	}
	// The step's own Save step writes it.
	ts.must(t, "studio.save", map[string]any{"fixture": true, "step": 0})
	ts.must(t, "studio.write", map[string]bool{"replace": true})
	if recipe, _, _ := ts.store.Load("test-form"); recipe.Version != 2 || recipe.Steps[0].Recognize.Text != "Name" {
		t.Fatalf("version %d, recognize %+v", recipe.Version, recipe.Steps[0].Recognize)
	}
}

func TestARouteAddedByASaveRaisesTheVersion(t *testing.T) {
	ts := countedStudio(t, "https://guide.test/tokens/12345/edit")
	var asked saveResult
	asked, _ = ts.must(t, "studio.save", map[string]any{"fixture": true, "step": 0}).(saveResult)
	if asked.NeedRoute != "/tokens/*/edit" {
		t.Fatalf("proposed route %q", asked.NeedRoute)
	}
	ts.must(t, "studio.save", map[string]any{"fixture": true, "step": 0, "route": asked.NeedRoute})
	ts.must(t, "studio.write", map[string]bool{"replace": true})
	recipe, _, _ := ts.store.Load("test-form")
	if recipe.Version != 2 || !slices.Contains(recipe.Routes, "/tokens/*/edit") {
		t.Fatalf("version %d, routes %v", recipe.Version, recipe.Routes)
	}
	m, _ := ts.store.manifest("test-form")
	if i := slices.IndexFunc(m.Fixtures, func(e Entry) bool { return e.Step == "name-expiry" }); m.Fixtures[i].Version != 2 {
		t.Fatalf("manifest: %+v", m.Fixtures)
	}
}
