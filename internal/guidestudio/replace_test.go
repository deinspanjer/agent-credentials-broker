package guidestudio

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/deinspanjer/agent-credentials-broker/internal/guide"
)

// No studio write replaces or removes a file that the developer was not
// shown: two snapshots of one page, a typed snapshot name, a step's
// fixture saved again, a further fixture's state name, a held page state,
// and a save that removes a step's fixtures.

func snapshotFiles(t *testing.T, root string) []string {
	t.Helper()
	var m SnapshotManifest
	data, err := os.ReadFile(filepath.Join(root, SnapshotDir, "example-token", "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, entry := range m.Snapshots {
		out = append(out, entry.File)
	}
	return out
}

func TestTwoSnapshotsOfOnePageKeepBoth(t *testing.T) {
	ts := blankStudio(t, "https://guide.test/settings/tokens/new", pageAt("https://guide.test/settings/tokens/new", "<p>unprefilled</p>", `[]`))
	ts.must(t, "studio.snapshot", map[string]string{})
	ts.must(t, "studio.writeSnapshot", nil)
	ts.answer = pageAt("https://guide.test/settings/tokens/new", "<p>menu open</p>", `[]`)
	ts.window(t).mu.Lock()
	ts.window(t).answer = ts.answer
	ts.window(t).mu.Unlock()
	result := ts.must(t, "studio.snapshot", map[string]string{}).(saveResult)
	if result.Snapshot == nil || result.Snapshot.File != ".studio-snapshots/example-token/settings-tokens-new-2.html" || result.Snapshot.Replaces {
		t.Fatalf("second snapshot %+v", result.Snapshot)
	}
	ts.must(t, "studio.writeSnapshot", nil)
	files := tree(t, ts.root)
	if !strings.Contains(files[".studio-snapshots/example-token/settings-tokens-new.html"], "unprefilled") ||
		!strings.Contains(files[".studio-snapshots/example-token/settings-tokens-new-2.html"], "menu open") {
		t.Fatalf("files %v", files)
	}
	if got := snapshotFiles(t, ts.root); !slices.Equal(got, []string{"settings-tokens-new.html", "settings-tokens-new-2.html"}) {
		t.Fatalf("manifest %v", got)
	}
}

func TestATypedSnapshotNameInUseIsReplacedOnlyOnReplace(t *testing.T) {
	ts := blankStudio(t, "https://guide.test/settings", pageWith("<p>first</p>", `[]`))
	ts.must(t, "studio.snapshot", map[string]string{"name": "form"})
	ts.must(t, "studio.writeSnapshot", nil)
	ts.window(t).mu.Lock()
	ts.window(t).answer = pageWith("<p>second</p>", `[]`)
	ts.window(t).mu.Unlock()
	if result := ts.must(t, "studio.snapshot", map[string]string{"name": "form"}).(saveResult); !result.Snapshot.Replaces {
		t.Fatalf("the panel does not say it replaces: %+v", result.Snapshot)
	}
	if _, err := ts.do(t, "studio.writeSnapshot", map[string]bool{}); err != errSnapshotExists {
		t.Fatalf("Write without Replace: %v", err)
	}
	if got := tree(t, ts.root)[".studio-snapshots/example-token/form.html"]; !strings.Contains(got, "first") {
		t.Fatalf("the snapshot was replaced: %s", got)
	}
	ts.must(t, "studio.writeSnapshot", map[string]bool{"replace": true})
	if got := tree(t, ts.root)[".studio-snapshots/example-token/form.html"]; !strings.Contains(got, "second") {
		t.Fatalf("Replace did not replace: %s", got)
	}
}

func TestASnapshotThatAppearsBeforeTheWriteIsNotReplaced(t *testing.T) {
	ts := blankStudio(t, "https://guide.test/settings", pageAt("https://guide.test/settings", "<p>mine</p>", `[]`))
	if result := ts.must(t, "studio.snapshot", map[string]string{}).(saveResult); result.Snapshot.Replaces {
		t.Fatalf("snapshot %+v", result.Snapshot)
	}
	dir := filepath.Join(ts.root, SnapshotDir, "example-token")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "settings.html"), []byte("<p>theirs</p>"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ts.do(t, "studio.writeSnapshot", nil); err != errSnapshotChanged {
		t.Fatalf("write: %v", err)
	}
	if got := tree(t, ts.root)[".studio-snapshots/example-token/settings.html"]; got != "<p>theirs</p>" {
		t.Fatalf("the other snapshot was replaced: %s", got)
	}
	if view := ts.view(t); view.Snapshot == nil || !view.Snapshot.Replaces {
		t.Fatalf("the panel does not say it replaces now: %+v", view.Snapshot)
	}
	// The store refuses too, whoever calls it.
	if err := ts.store.WriteSnapshot("example-token", []byte("<p>x</p>"), SnapshotEntry{File: "settings.html", Address: "https://guide.test/settings"}, nil, false); err != errSnapshotExists {
		t.Fatalf("store: %v", err)
	}
}

func TestSavingAStepAgainNamesTheFixtureItReplaces(t *testing.T) {
	ts := countedStudio(t, "https://guide.test/tokens/new")
	result := ts.must(t, "studio.save", map[string]any{"fixture": true, "step": 1}).(saveResult)
	if result.Pending == nil || !slices.Equal(result.Pending.Replaces, []string{"repository-access.html"}) || len(result.Pending.Removes) != 0 {
		t.Fatalf("pending %+v", result.Pending)
	}
	before := tree(t, ts.root)["testdata/guides/test-form/repository-access.html"]
	if _, err := ts.do(t, "studio.write", nil); err != errReplace {
		t.Fatalf("Write without Replace: %v", err)
	}
	if got := tree(t, ts.root)["testdata/guides/test-form/repository-access.html"]; got != before {
		t.Fatal("the fixture was replaced without Replace")
	}
	// A further fixture of a new state name replaces nothing.
	result = ts.must(t, "studio.save", map[string]any{"fixture": true, "step": 1, "as": "unprefilled"}).(saveResult)
	if len(result.Pending.Replaces) != 0 {
		t.Fatalf("pending %+v", result.Pending)
	}
	ts.must(t, "studio.write", nil)
	// The same state name again names it.
	result = ts.must(t, "studio.save", map[string]any{"fixture": true, "step": 1, "as": "unprefilled"}).(saveResult)
	if !slices.Equal(result.Pending.Replaces, []string{"repository-access--unprefilled.html"}) {
		t.Fatalf("pending %+v", result.Pending)
	}
}

func TestAFixtureThatAppearsAfterTheSaveStopsTheWrite(t *testing.T) {
	ts := countedStudio(t, "https://guide.test/tokens/new")
	result := ts.must(t, "studio.save", map[string]any{"fixture": true, "step": 1, "as": "menu-open"}).(saveResult)
	if len(result.Pending.Replaces) != 0 {
		t.Fatalf("pending %+v", result.Pending)
	}
	// Another program puts a file of that name in the directory before Write.
	if err := os.WriteFile(filepath.Join(ts.root, "testdata", "guides", "test-form", "repository-access--menu-open.html"), []byte("<p>theirs</p>"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ts.do(t, "studio.write", map[string]bool{"replace": true}); err != errReplaced {
		t.Fatalf("write: %v", err)
	}
	if got := ts.view(t).Pending; got == nil || !slices.Equal(got.Replaces, []string{"repository-access--menu-open.html"}) {
		t.Fatalf("the panel lists %+v", got)
	}
}

func TestHoldingAPageStateAgainNamesTheHeldFixture(t *testing.T) {
	ts := blankStudio(t, "https://guide.test/login", pageWith("<p>sign in</p>", `[]`))
	ts.must(t, "studio.edit", Edit{Op: "addState"})
	ts.must(t, "studio.edit", Edit{Op: "setStep", Step: 0, State: true, ID: "sign-in", Label: "Sign in", ByHand: "Sign in on the page."})
	ts.must(t, "studio.edit", Edit{Op: "setMatcher", Step: 0, State: true, Path: "recognize", Matcher: &guide.Matcher{Role: "heading", Text: "Sign in"}})
	ts.must(t, "studio.state", nil)
	ts.must(t, "studio.save", map[string]any{"fixture": true, "step": 0, "state": true})
	ts.must(t, "studio.write", nil)
	result := ts.must(t, "studio.save", map[string]any{"fixture": true, "step": 0, "state": true}).(saveResult)
	if result.Pending == nil || !slices.Equal(result.Pending.Replaces, []string{"sign-in.html" + heldSuffix}) {
		t.Fatalf("pending %+v", result.Pending)
	}
	if _, err := ts.do(t, "studio.write", nil); err != errReplace {
		t.Fatalf("Write without Replace: %v", err)
	}
	ts.must(t, "studio.write", map[string]bool{"replace": true})
}

// A proposed snapshot name counts up past -2 and never lands on a
// snapshot: the newest snapshot of a page always has the highest number,
// whatever files, gaps, manifest entries, or cases the directory holds.
func TestAProposedSnapshotNameIsAboveEveryTakenOne(t *testing.T) {
	for name, c := range map[string]struct {
		files, manifest []string
		want            string
	}{
		"none":                          {nil, nil, "page"},
		"the base":                      {[]string{"page"}, nil, "page-2"},
		"base to -10":                   {[]string{"page", "page-2", "page-3", "page-4", "page-5", "page-6", "page-7", "page-8", "page-9", "page-10"}, nil, "page-11"},
		"-2 without the base":           {[]string{"page-2"}, nil, "page-3"},
		"a gap":                         {[]string{"page", "page-3"}, nil, "page-4"},
		"another case":                  {[]string{"PAGE"}, nil, "page-2"},
		"only a manifest entry":         {nil, []string{"page-4.html"}, "page-5"},
		"a name that only starts alike": {[]string{"page-two", "pages-9", "page-2-2"}, nil, "page"},
		"a number with a leading zero":  {[]string{"page", "page-07"}, nil, "page-2"},
	} {
		t.Run(name, func(t *testing.T) {
			store := Store{Root: t.TempDir()}
			dir := store.snapshotDir("example-token")
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			for _, file := range c.files {
				if err := os.WriteFile(filepath.Join(dir, file+".html"), []byte("<p>x</p>"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if c.manifest != nil {
				var m SnapshotManifest
				for _, file := range c.manifest {
					m.Snapshots = append(m.Snapshots, SnapshotEntry{File: file})
				}
				data, _ := json.Marshal(m)
				os.WriteFile(filepath.Join(dir, "manifest.json"), data, 0o644)
			}
			if got := store.freeSnapshotName("example-token", "page"); got != c.want {
				t.Fatalf("got %s, want %s", got, c.want)
			}
		})
	}
}

// Twelve snapshots of one page with the name left empty: twelve files,
// none replaced, listed in the manifest by number.
func TestTwelveSnapshotsOfOnePageCountUpAndListInOrder(t *testing.T) {
	ts := blankStudio(t, "https://guide.test/settings/tokens/new", pageAt("https://guide.test/settings/tokens/new", "<p>0</p>", `[]`))
	for i := range 12 {
		ts.window(t).mu.Lock()
		ts.window(t).answer = pageAt("https://guide.test/settings/tokens/new", "<p>snapshot "+strconv.Itoa(i)+"</p>", `[]`)
		ts.window(t).mu.Unlock()
		ts.must(t, "studio.snapshot", map[string]string{})
		ts.must(t, "studio.writeSnapshot", nil)
	}
	files := tree(t, ts.root)
	want := []string{"settings-tokens-new.html"}
	for n := 2; n <= 12; n++ {
		want = append(want, "settings-tokens-new-"+strconv.Itoa(n)+".html")
	}
	for i, file := range want {
		if got := files[".studio-snapshots/example-token/"+file]; got != "<p>snapshot "+strconv.Itoa(i)+"</p>" {
			t.Fatalf("%s holds %q", file, got)
		}
	}
	if got := snapshotFiles(t, ts.root); !slices.Equal(got, want) {
		t.Fatalf("manifest %v", got)
	}
}

// A snapshot whose proposed suffix another program takes before the write
// is not replaced, and the next proposal is above it.
func TestASuffixedSnapshotNameTakenBeforeTheWriteIsNotReplaced(t *testing.T) {
	ts := blankStudio(t, "https://guide.test/settings", pageAt("https://guide.test/settings", "<p>mine</p>", `[]`))
	ts.must(t, "studio.snapshot", map[string]string{})
	ts.must(t, "studio.writeSnapshot", nil)
	if result := ts.must(t, "studio.snapshot", map[string]string{}).(saveResult); result.Snapshot.File != ".studio-snapshots/example-token/settings-2.html" {
		t.Fatalf("snapshot %+v", result.Snapshot)
	}
	dir := filepath.Join(ts.root, SnapshotDir, "example-token")
	if err := os.WriteFile(filepath.Join(dir, "settings-2.html"), []byte("<p>theirs</p>"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ts.do(t, "studio.writeSnapshot", nil); err != errSnapshotChanged {
		t.Fatalf("write: %v", err)
	}
	if got := tree(t, ts.root)[".studio-snapshots/example-token/settings-2.html"]; got != "<p>theirs</p>" {
		t.Fatalf("replaced: %q", got)
	}
	if result := ts.must(t, "studio.snapshot", map[string]string{}).(saveResult); result.Snapshot.File != ".studio-snapshots/example-token/settings-3.html" {
		t.Fatalf("the next proposal %+v", result.Snapshot)
	}
}

// A snapshot file whose name differs only in case, extension included,
// counts as taken.
func TestASnapshotFileInAnotherCaseCountsAsTaken(t *testing.T) {
	store := Store{Root: t.TempDir()}
	dir := store.snapshotDir("example-token")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "PAGE.HTML"), []byte("<p>x</p>"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := store.freeSnapshotName("example-token", "page"); got != "page-2" {
		t.Fatalf("got %s", got)
	}
}
