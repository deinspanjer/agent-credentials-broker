package guidestudio

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/deinspanjer/agent-credentials-broker/internal/guide"
)

// A token of the GitHub fine-grained form, built so that no file holds one.
var testToken = "github" + "_pat_" + "11TESTSTORE000000000AB_" + strings.Repeat("Q", 59)

func formRecipe(t *testing.T, name string, version int) []byte {
	t.Helper()
	r := parse(t, readTestRecipe(t, "form.json"))
	r.Name, r.Version = name, version
	data, err := guide.Format(r)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func fixture(step, html string, version int) *Fixture {
	return &Fixture{HTML: []byte(html), Entry: Entry{
		File: FixtureFile(step, ""), Step: step, Service: "guide-test", Version: version,
		Captured: "2026-12-01", Address: "https://guide.test/tokens/new",
	}}
}

// tree returns every file under root with its content.
func tree(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	filepath.WalkDir(root, func(file string, entry fs.DirEntry, err error) error {
		if err == nil && !entry.IsDir() {
			data, _ := os.ReadFile(file)
			rel, _ := filepath.Rel(root, file)
			out[rel] = string(data)
		}
		return nil
	})
	return out
}

func TestAFixtureOrRecipeThatHoldsASecretOrPersonalValueWritesNothing(t *testing.T) {
	personal := []Personal{{Kind: "login", Value: "octo-dev"}}
	for name, c := range map[string]struct {
		html, byHand, where, kind string
	}{
		"a token in an attribute":   {html: "<p>\n<input value=\"" + testToken + "\">", where: "fixture", kind: "github_pat_ value"},
		"an email address":          {html: "<a href=\"mailto:someone%40example.org\">", where: "fixture", kind: emailKind},
		"a login in another case":   {html: "<span>\n\nOcto-Dev</span>", where: "fixture", kind: "personal value (login)"},
		"a login in a By hand text": {html: "<p>clean</p>", byHand: "Sign in as octo-dev on the page.", where: "recipe", kind: "personal value (login)"},
	} {
		t.Run(name, func(t *testing.T) {
			ts := newTestStudio(t)
			r := parse(t, readTestRecipe(t, "form.json"))
			r.Name = "test-form"
			if c.byHand != "" {
				r.Steps[0].ByHand = c.byHand
			}
			data, _ := guide.Format(r)
			err := ts.store.Write("test-form", data, []*Fixture{fixture("name-expiry", c.html, 1)}, personal)
			var refusal *Refusal
			if !errors.As(err, &refusal) || len(refusal.Leaks) == 0 {
				t.Fatalf("not refused: %v", err)
			}
			leak := refusal.Leaks[0]
			if leak.Where != c.where || leak.Kind != c.kind || leak.Line < 1 {
				t.Fatalf("leak: %+v", refusal.Leaks)
			}
			if files := tree(t, ts.root); len(files) != 1 {
				t.Fatalf("written: %v", files)
			}
		})
	}
}

func TestAFailedSwapLeavesThePreviousFixturesAndRecipe(t *testing.T) {
	ts := newTestStudio(t)
	store := ts.store
	if err := store.Write("test-form", formRecipe(t, "test-form", 1), []*Fixture{fixture("name-expiry", "<p>first</p>", 1)}, nil); err != nil {
		t.Fatal(err)
	}
	before := tree(t, ts.root)
	store.rename = func(from, to string) error {
		if to == store.fixtureDir("test-form") && strings.Contains(from, ".stage-") {
			return errors.New("injected")
		}
		return os.Rename(from, to)
	}
	err := store.Write("test-form", formRecipe(t, "test-form", 2), []*Fixture{fixture("permissions", "<p>second</p>", 2)}, nil)
	if err == nil || errors.Is(err, ErrRecipeNotWritten) {
		t.Fatalf("the save reported %v", err)
	}
	if after := tree(t, ts.root); len(after) != len(before) {
		t.Fatalf("files changed: %v", after)
	} else {
		for file, content := range before {
			if after[file] != content {
				t.Fatalf("%s changed", file)
			}
		}
	}
}

func TestARecipeThatFailsToRenameAfterTheFixturesIsReportedAndFailsTheRepositoryCheck(t *testing.T) {
	ts := newTestStudio(t)
	store := ts.store
	if err := store.Write("test-form", formRecipe(t, "test-form", 1), []*Fixture{fixture("name-expiry", "<p>x</p>", 1)}, nil); err != nil {
		t.Fatal(err)
	}
	store.rename = func(from, to string) error {
		if to == store.recipePath("test-form") {
			return errors.New("injected")
		}
		return os.Rename(from, to)
	}
	if err := store.Write("test-form", formRecipe(t, "test-form", 2), []*Fixture{fixture("permissions", "<p>y</p>", 2)}, nil); !errors.Is(err, ErrRecipeNotWritten) {
		t.Fatalf("the save reported %v", err)
	}
	found := false
	for _, p := range store.CheckRepository() {
		found = found || p.Text == textNewerEntry && strings.HasSuffix(p.File, "permissions.html")
	}
	if !found {
		t.Fatalf("the repository check passes: %v", store.CheckRepository())
	}
}

func TestAWrittenManifestHasEachField(t *testing.T) {
	ts := newTestStudio(t)
	add := fixture("name-expiry", "<p>x</p>", 1)
	add.Entry.File = FixtureFile("name-expiry", "unprefilled")
	if err := ts.store.Write("test-form", formRecipe(t, "test-form", 1), []*Fixture{add}, nil); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(ts.root, "testdata", "guides", "test-form", "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		Fixtures []map[string]any `json:"fixtures"`
	}
	json.Unmarshal(data, &m)
	want := map[string]any{"file": "name-expiry--unprefilled.html", "step": "name-expiry", "service": "guide-test",
		"version": float64(1), "captured": "2026-12-01", "address": "https://guide.test/tokens/new"}
	if len(m.Fixtures) != 1 || len(m.Fixtures[0]) != len(want) {
		t.Fatalf("manifest: %s", data)
	}
	for key, value := range want {
		if m.Fixtures[0][key] != value {
			t.Fatalf("%s: %v", key, m.Fixtures[0][key])
		}
	}
}

// saveStudio opens test-form in a studio whose fixtures already hold a
// page for each step.
func saveStudio(t *testing.T) *testStudio {
	t.Helper()
	ts := newTestStudio(t)
	for i, step := range []string{"name-expiry", "repository-access", "permissions", "generate", "use-token"} {
		if err := ts.store.Write("test-form", formRecipe(t, "test-form", 1), []*Fixture{fixture(step, "<p>"+step+"</p>", 1)}, nil); err != nil {
			t.Fatal(i, err)
		}
	}
	ts.must(t, "studio.open", map[string]string{"name": "test-form"})
	return ts
}

func TestAReorderedRecipeIsWrittenInItsNewOrderWithTheNextVersion(t *testing.T) {
	ts := saveStudio(t)
	ts.must(t, "studio.edit", Edit{Op: "moveStep", Step: 2, By: -1})
	ts.must(t, "studio.save", map[string]bool{"fixture": false})
	recipe, _, failures := ts.store.Load("test-form")
	if failures != nil {
		t.Fatal(failures)
	}
	var order []string
	for _, step := range recipe.Steps {
		order = append(order, step.ID)
	}
	if !slices.Equal(order, []string{"name-expiry", "permissions", "repository-access", "generate", "use-token"}) || recipe.Version != 2 {
		t.Fatalf("version %d, steps %v", recipe.Version, order)
	}
	ts.must(t, "studio.save", map[string]bool{"fixture": false})
	if recipe, _, _ := ts.store.Load("test-form"); recipe.Version != 2 {
		t.Fatalf("a save without a change raised the version to %d", recipe.Version)
	}
}

func TestARemovedStepLeavesNoFixtureBehind(t *testing.T) {
	ts := saveStudio(t)
	ts.must(t, "studio.edit", Edit{Op: "removeStep", Step: 1})
	dir := filepath.Join(ts.root, "testdata", "guides", "test-form")
	// The save names the fixture that it removes and waits for Write.
	result := ts.must(t, "studio.save", map[string]bool{"fixture": false}).(saveResult)
	if result.Pending == nil || !slices.Equal(result.Pending.Removes, []string{"repository-access.html"}) {
		t.Fatalf("result %+v", result.Pending)
	}
	if _, err := ts.do(t, "studio.write", nil); err != errReplace {
		t.Fatalf("Write without Replace: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "repository-access.html")); err != nil {
		t.Fatalf("the fixture went before Write: %v", err)
	}
	ts.must(t, "studio.write", map[string]bool{"replace": true})
	if _, err := os.Stat(filepath.Join(dir, "repository-access.html")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the fixture is left: %v", err)
	}
	m, _ := ts.store.manifest("test-form")
	if len(m.Fixtures) != 4 || slices.ContainsFunc(m.Fixtures, func(e Entry) bool { return e.Step == "repository-access" }) {
		t.Fatalf("manifest: %+v", m.Fixtures)
	}
	if problems := ts.store.CheckRepository(); problems != nil {
		t.Fatalf("the repository check: %v", problems)
	}
}
