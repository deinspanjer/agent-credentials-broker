package guidestudio

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/deinspanjer/agent-credentials-broker/internal/guide"
)

func (ts *testStudio) view(t *testing.T) recipeView {
	t.Helper()
	view, ok := ts.must(t, "studio.state", nil).(recipeView)
	if !ok {
		t.Fatal("no recipe is open")
	}
	return view
}

func (ts *testStudio) rewrite(t *testing.T, name string, change func(*guide.Recipe)) {
	t.Helper()
	recipe := parse(t, readTestRecipe(t, "form.json"))
	change(recipe)
	ts.putRecipe(t, name, recipe)
}

func TestAChangedLabelReachesTheRunningRecipeWithoutANavigation(t *testing.T) {
	ts := newTestStudio(t)
	ts.rewrite(t, "test-form", func(*guide.Recipe) {})
	ts.must(t, "studio.open", map[string]string{"name": "test-form"})
	w := ts.window(t)

	ts.rewrite(t, "test-form", func(r *guide.Recipe) { r.Steps[1].Label = "Which repositories" })
	waitUntil(t, "the reload", func() bool { return w.lastReload() != nil })
	if got := w.lastReload().Steps[1].Label; got != "Which repositories" {
		t.Fatalf("the window runs %q", got)
	}
	if got := ts.view(t).Recipe.Steps[1].Label; got != "Which repositories" {
		t.Fatalf("the working copy has %q", got)
	}
	if len(ts.opened) != 1 {
		t.Fatalf("the reload opened %d windows", len(ts.opened))
	}
}

func TestABrokenFileKeepsThePreviousVersionAndNamesThePath(t *testing.T) {
	ts := newTestStudio(t)
	ts.rewrite(t, "test-form", func(*guide.Recipe) {})
	ts.must(t, "studio.open", map[string]string{"name": "test-form"})
	w := ts.window(t)

	ts.rewrite(t, "test-form", func(r *guide.Recipe) { r.Steps[0].ByHand = "" })
	waitUntil(t, "the failure", func() bool { return len(ts.view(t).Failures) > 0 })
	view := ts.view(t)
	if !slices.Contains(view.Failures, guide.Failure{Path: "steps.0.byHand", Text: "a required value is missing"}) {
		t.Fatalf("failures: %v", view.Failures)
	}
	if view.Recipe.Steps[0].ByHand == "" || w.lastReload() != nil {
		t.Fatal("the broken version runs")
	}
}

func TestANewRecipeRefusesANameInUseAndAnAddressThatIsNotHTTPS(t *testing.T) {
	ts := newTestStudio(t)
	ts.rewrite(t, "taken", func(*guide.Recipe) {})
	for _, c := range []struct {
		name, address string
		want          error
	}{
		{"taken", "https://example.com/settings/tokens/new", errNameInUse},
		{"fresh", "http://example.com/tokens", errHTTPS},
		{"Not A Name", "https://example.com/tokens", errName},
	} {
		if _, err := ts.do(t, "studio.new", map[string]string{"name": c.name, "address": c.address}); !errors.Is(err, c.want) {
			t.Errorf("%s %s: %v", c.name, c.address, err)
		}
	}
	if len(ts.opened) != 0 {
		t.Fatal("a refused recipe opened a page")
	}
}

func TestANewRecipeOpensItsAddressAndWritesNothing(t *testing.T) {
	ts := newTestStudio(t)
	ts.must(t, "studio.new", map[string]string{"name": "example-token", "address": "https://Example.com/settings/tokens/new?x=1"})
	if len(ts.opened) != 1 {
		t.Fatal("no page opened")
	}
	r := ts.opened[0]
	if r.Open != "https://Example.com/settings/tokens/new?x=1" || r.Origin != "https://example.com" ||
		!slices.Equal(r.Routes, []string{"/settings/tokens/new"}) || r.Service != "example" {
		t.Fatalf("recipe: %+v", r)
	}
	ts.must(t, "studio.edit", Edit{Op: "addStep", Step: -1})
	ts.must(t, "studio.edit", Edit{Op: "answer", Step: 0, Matcher: &guide.Matcher{Role: "heading", Text: "New token"}, Answer: &Answer{As: "recognize"}})
	if got := ts.window(t).lastReload(); got == nil || got.Steps[0].Recognize == nil {
		t.Fatal("the window does not run the working copy")
	}
	if _, err := os.Stat(filepath.Join(ts.root, "guides")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("guides/ exists: %v", err)
	}
}

func TestHomeListsEachRecipeWithItsOldestCaptureDate(t *testing.T) {
	ts := newTestStudio(t)
	ts.rewrite(t, "alpha", func(*guide.Recipe) {})
	ts.rewrite(t, "beta", func(r *guide.Recipe) { r.Version = 4 })
	dir := filepath.Join(ts.root, "testdata", "guides", "beta")
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "manifest.json"), []byte(`{"fixtures":[
		{"file":"a.html","step":"name-expiry","service":"guide-test","version":4,"captured":"2026-11-20","address":"https://guide.test/"},
		{"file":"b.html","step":"permissions","service":"guide-test","version":4,"captured":"2026-10-02","address":"https://guide.test/"},
		{"file":"c.html","step":"generate","service":"guide-test","version":4,"captured":"2026-11-28","address":"https://guide.test/"}]}`), 0o644)
	home := ts.must(t, "studio.state", nil).(homeView)
	type row struct {
		name, service  string
		version, steps int
		captured       string
	}
	var got []row
	for _, r := range home.Recipes {
		got = append(got, row{r.Name, r.Service, r.Version, r.Steps, r.Captured})
	}
	want := []row{{"alpha", "guide-test", 1, 5, ""}, {"beta", "guide-test", 4, 5, "2026-10-02"}}
	if !slices.Equal(got, want) {
		t.Fatalf("home: %+v", got)
	}
}
