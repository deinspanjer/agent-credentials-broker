package guidestudio

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/deinspanjer/agent-credentials-broker/internal/guide"
)

// Tests of the studio's round of fixes before the GitHub recipes:
// snapshots, page states before the first step, hand edits during unsaved
// work, scrub rules and a next action's condition, the repositories value,
// and presets whose value the field cannot show.

// pageWith answers the pick script as a page where every matcher finds one
// element, and whose fixture is html with report.
func pageWith(html, report string) func(map[string]any) (string, bool) {
	return pageAt("https://guide.test/settings/tokens/123?tab=SCRUBBED", html, report)
}

// pageAt is pageWith whose fixture has the scrubbed address address.
func pageAt(address, html, report string) func(map[string]any) (string, bool) {
	return func(input map[string]any) (string, bool) {
		if input["call"] == "fixture" {
			out, _ := json.Marshal(map[string]any{"page": "ok", "html": html, "address": address})
			return strings.Replace(string(out), `}`, `,"report":`+report+`}`, 1), true
		}
		return pageAnswers(input)
	}
}

// blankStudio opens a new recipe, without steps, whose page is at address.
func blankStudio(t *testing.T, address string, answer func(map[string]any) (string, bool)) *testStudio {
	t.Helper()
	ts := newTestStudio(t)
	ts.address, ts.answer = address, answer
	ts.must(t, "studio.new", map[string]string{"name": "example-token", "address": "https://guide.test/login"})
	ts.must(t, "studio.state", nil)
	return ts
}

// outside returns the files of tree outside the snapshot directory and
// the scratch clone's go.mod.
func outside(files map[string]string) []string {
	var out []string
	for file := range files {
		if file != "go.mod" && !strings.HasPrefix(file, SnapshotDir+"/") {
			out = append(out, file)
		}
	}
	slices.Sort(out)
	return out
}

// ---- Snapshots ----

func TestASnapshotNeedsNoStepAndIsWrittenOnlyToTheIgnoredDirectory(t *testing.T) {
	ts := blankStudio(t, "https://guide.test/settings/tokens/123", pageWith(
		"<!DOCTYPE html>\n<p>Signed in as login-placeholder</p>\n",
		`[{"kind":"session","placeholder":"SCRUBBED","count":1},{"kind":"login","session":0,"placeholder":"login-placeholder","count":2}]`))
	ts.must(t, "studio.personal", map[string]any{"values": []Personal{{Kind: "login", Value: "octo-dev"}}})
	result := ts.must(t, "studio.snapshot", map[string]string{}).(saveResult)
	if result.Snapshot == nil || result.Snapshot.File != ".studio-snapshots/example-token/settings-tokens-id.html" {
		t.Fatalf("result %+v", result)
	}
	// The report names the developer's value, from the session; the page sent its index.
	if report := string(ts.view(t).Snapshot.Report); !strings.Contains(report, `"value":"octo-dev"`) || !strings.Contains(report, `"kind":"session"`) {
		t.Fatalf("report %s", report)
	}
	if files := outside(tree(t, ts.root)); len(files) != 0 {
		t.Fatalf("a snapshot that waits for Write wrote %v", files)
	}
	ts.must(t, "studio.writeSnapshot", nil)
	files := tree(t, ts.root)
	if got := outside(files); len(got) != 0 {
		t.Fatalf("the snapshot wrote outside %s: %v", SnapshotDir, got)
	}
	if !strings.Contains(files[".studio-snapshots/example-token/settings-tokens-id.html"], "login-placeholder") || files[".studio-snapshots/.gitignore"] != "*\n" {
		t.Fatalf("files %v", files)
	}
	var m SnapshotManifest
	if err := json.Unmarshal([]byte(files[".studio-snapshots/example-token/manifest.json"]), &m); err != nil || len(m.Snapshots) != 1 ||
		m.Snapshots[0] != (SnapshotEntry{File: "settings-tokens-id.html", Service: "guide", Captured: "2026-12-01", Address: "https://guide.test/settings/tokens/123?tab=SCRUBBED"}) {
		t.Fatalf("manifest %+v, %v", m, err)
	}
	for file, content := range files {
		if strings.Contains(strings.ToLower(content), "octo-dev") {
			t.Errorf("%s holds the personal value", file)
		}
	}
	if view := ts.view(t); view.Snapshot != nil || !strings.Contains(view.Notice, "Git ignores it") {
		t.Fatalf("view %+v", view)
	}
}

func TestASnapshotThatStillHoldsATokenOrAPersonalValueIsRefusedAndWritesNothing(t *testing.T) {
	for name, html := range map[string]string{
		"a token":          "<p>\n<input value=\"" + testToken + "\">",
		"a personal value": "<p>\nOcto-Dev</p>",
		"an email address": "<p>\nsomeone@example.org</p>",
	} {
		t.Run(name, func(t *testing.T) {
			ts := blankStudio(t, "https://guide.test/settings", pageWith(html, `[]`))
			ts.must(t, "studio.personal", map[string]any{"values": []Personal{{Kind: "login", Value: "octo-dev"}}})
			result := ts.must(t, "studio.snapshot", map[string]string{"name": "settings"}).(saveResult)
			if len(result.Leaks) != 1 || result.Leaks[0].Where != "snapshot" || result.Leaks[0].Line != 2 {
				t.Fatalf("result %+v", result)
			}
			if _, err := ts.do(t, "studio.writeSnapshot", nil); err != errNothing {
				t.Fatalf("write after a refusal: %v", err)
			}
			if files := tree(t, ts.root); len(files) != 1 {
				t.Fatalf("a refused snapshot wrote %v", files)
			}
		})
	}
}

func TestAValueMarkedAfterTheSnapshotStopsItsWrite(t *testing.T) {
	ts := blankStudio(t, "https://guide.test/settings", func(input map[string]any) (string, bool) {
		if input["call"] == "personal" {
			return `{"page":"ok","value":"late-login"}`, true
		}
		return pageWith("<!DOCTYPE html>\n<p>late-login</p>\n", `[]`)(input)
	})
	ts.must(t, "studio.snapshot", map[string]string{})
	ts.must(t, "studio.markPersonal", map[string]any{"kind": "login", "matcher": guide.Matcher{CSS: "#user"}})
	result := ts.must(t, "studio.writeSnapshot", nil).(saveResult)
	if len(result.Leaks) != 1 || result.Leaks[0].Kind != "personal value (login)" {
		t.Fatalf("result %+v", result)
	}
	if files := tree(t, ts.root); len(files) != 1 {
		t.Fatalf("the write went ahead: %v", files)
	}
}

func TestASnapshotNameIsCheckedAndTheWindowMustShowTheOrigin(t *testing.T) {
	ts := blankStudio(t, "https://guide.test/settings", pageWith("<p>x</p>", `[]`))
	for _, name := range []string{"../guides/x", "Sign In", "testdata/guides"} {
		if _, err := ts.do(t, "studio.snapshot", map[string]string{"name": name}); err != errSnapshotName {
			t.Errorf("%q: %v", name, err)
		}
	}
	ts.window(t).mu.Lock()
	ts.window(t).address = "https://idp.test/sso"
	ts.window(t).mu.Unlock()
	if _, err := ts.do(t, "studio.snapshot", map[string]string{}); err != errElsewhere {
		t.Fatalf("another origin: %v", err)
	}
	if err := ts.store.WriteSnapshot("example-token", []byte("<p>x</p>"), SnapshotEntry{File: "../x.html"}, nil, false); err != errSnapshotName {
		t.Fatalf("a bad file: %v", err)
	}
}

func TestASnapshotsNameAndManifestHoldNoPersonalValue(t *testing.T) {
	// The page's path holds the login; the default name comes from the
	// scrubbed address.
	ts := blankStudio(t, "https://guide.test/users/octo-dev/settings", pageAt("https://guide.test/users/login-placeholder/settings", "<p>page</p>", `[]`))
	ts.must(t, "studio.personal", map[string]any{"values": []Personal{{Kind: "login", Value: "octo-dev"}}})
	if result := ts.must(t, "studio.snapshot", map[string]string{}).(saveResult); result.Snapshot == nil || result.Snapshot.File != ".studio-snapshots/example-token/users-login-placeholder-settings.html" {
		t.Fatalf("result %+v", result)
	}
	// A name that the developer types with the login is refused.
	result := ts.must(t, "studio.snapshot", map[string]string{"name": "octo-dev"}).(saveResult)
	if len(result.Leaks) != 1 || result.Leaks[0].Where != "manifest" || result.Snapshot != nil {
		t.Fatalf("result %+v", result)
	}
	if err := ts.store.WriteSnapshot("example-token", []byte("<p>x</p>"), SnapshotEntry{File: "x.html", Service: "octo-dev"}, []Personal{{Kind: "login", Value: "octo-dev"}}, false); !errors.As(err, new(*Refusal)) {
		t.Fatalf("a service with the login: %v", err)
	}
	if files := tree(t, ts.root); len(files) != 1 {
		t.Fatalf("files %v", files)
	}
}

func TestSnapshotNames(t *testing.T) {
	for path, want := range map[string]string{
		"/settings/personal-access-tokens/new": "settings-personal-access-tokens-new",
		"/settings/personal-access-tokens/987": "settings-personal-access-tokens-id",
		"/":                                    "home",
		"/sessions/two-factor/app":             "sessions-two-factor-app",
		"/a%20b/C_d":                           "a-20b-c-d",
	} {
		if got := SnapshotName(path); got != want {
			t.Errorf("%s: %s, want %s", path, got, want)
		}
	}
}

// git runs git in dir without the user's or the system's configuration.
func git(t *testing.T, dir string, args ...string) (string, error) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + dir, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null"}
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func TestGitIgnoresSnapshots(t *testing.T) {
	// The project's own rule.
	if out, err := git(t, filepath.Join("..", ".."), "check-ignore", "--no-index", "-v", SnapshotDir+"/github-new-token/settings.html"); err != nil {
		t.Fatalf("the project does not ignore snapshots: %s %v", out, err)
	}
	// The directory's own rule, in a clone without the project's.
	ts := blankStudio(t, "https://guide.test/settings", pageWith("<!DOCTYPE html>\n<p>page</p>\n", `[]`))
	if out, err := git(t, ts.root, "init", "-q"); err != nil {
		t.Fatalf("git init: %s %v", out, err)
	}
	ts.must(t, "studio.snapshot", map[string]string{})
	ts.must(t, "studio.writeSnapshot", nil)
	out, err := git(t, ts.root, "status", "--porcelain", "--untracked-files=all")
	if err != nil || strings.TrimSpace(out) != "?? go.mod" {
		t.Fatalf("git sees %q, %v", out, err)
	}
}

// ---- Page states before the first step ----

// signIn adds the page state sign-in to a blank recipe.
func signIn(t *testing.T, ts *testStudio) {
	t.Helper()
	ts.must(t, "studio.edit", Edit{Op: "addState"})
	ts.must(t, "studio.edit", Edit{Op: "answer", State: true, Step: 0, Matcher: &guide.Matcher{Role: "heading", Text: "Sign in"}, Answer: &Answer{As: "recognize"}})
	ts.must(t, "studio.edit", Edit{Op: "setStep", State: true, Step: 0, ID: "sign-in", Label: "Sign in", ByHand: "Sign in on the page."})
	ts.must(t, "studio.state", nil) // The count.
}

// firstStep adds a complete first step.
func firstStep(t *testing.T, ts *testStudio) {
	t.Helper()
	create := &guide.Matcher{Role: "button", Text: "Create"}
	ts.must(t, "studio.edit", Edit{Op: "addStep", Step: -1})
	ts.must(t, "studio.edit", Edit{Op: "answer", Step: 0, Matcher: &guide.Matcher{Role: "heading", Text: "Access"}, Answer: &Answer{As: "recognize"}})
	ts.must(t, "studio.edit", Edit{Op: "answer", Step: 0, Matcher: create, Answer: &Answer{As: "read", Name: "create", Kind: "count"}})
	ts.must(t, "studio.edit", Edit{Op: "setDone", Step: 0, Done: []*guide.Condition{{Reading: "create", Op: "equals", Value: 0}}})
	ts.must(t, "studio.edit", Edit{Op: "setStep", Step: 0, ID: "access", Label: "Access", ByHand: "Choose the access."})
	ts.must(t, "studio.state", nil)
}

func TestAPageStateSavedBeforeTheFirstStepIsHeldAndWrittenWithIt(t *testing.T) {
	ts := blankStudio(t, "https://guide.test/login", pageWith("<!DOCTYPE html>\n<h1>Sign in</h1>\n", `[]`))
	signIn(t, ts)
	result := ts.must(t, "studio.save", map[string]any{"fixture": true, "step": 0, "state": true}).(saveResult)
	if result.Pending == nil || !result.Pending.Hold || result.Pending.File != "sign-in.html" || len(result.Failures) > 0 {
		t.Fatalf("result %+v", result)
	}
	if result := ts.must(t, "studio.write", nil).(saveResult); !result.Held {
		t.Fatalf("result %+v", result)
	}
	if files := tree(t, ts.root); len(files) != 1 {
		t.Fatalf("a held state wrote %v", files)
	}
	if view := ts.view(t); !slices.Equal(view.Held, []heldView{{"sign-in", "sign-in.html"}}) || view.Pending != nil {
		t.Fatalf("held %+v, pending %+v", view.Held, view.Pending)
	}

	// The first step's save writes the held state with it.
	ts.mu.Lock()
	ts.address = "https://guide.test/login"
	ts.mu.Unlock()
	firstStep(t, ts)
	result = ts.must(t, "studio.save", map[string]any{"fixture": true, "step": 0}).(saveResult)
	if result.Pending == nil || !slices.Equal(result.Pending.Held, []string{"sign-in.html"}) {
		t.Fatalf("result %+v", result)
	}
	ts.must(t, "studio.write", nil)
	recipe, _, failures := ts.store.Load("example-token")
	if failures != nil || len(recipe.States) != 1 || recipe.States[0].ID != "sign-in" || recipe.Version != 1 {
		t.Fatalf("recipe %+v, failures %v", recipe, failures)
	}
	m, _ := ts.store.manifest("example-token")
	var got []string
	for _, e := range m.Fixtures {
		got = append(got, e.File+"@"+e.Step)
		if e.Version != 1 {
			t.Errorf("entry %+v", e)
		}
	}
	if !slices.Equal(got, []string{"access.html@access", "sign-in.html@sign-in"}) {
		t.Fatalf("manifest %v", got)
	}
	if problems := ts.store.CheckRepository(); len(problems) != 0 {
		t.Fatalf("problems %v", problems)
	}
	if view := ts.view(t); len(view.Held) != 0 {
		t.Fatalf("held after the write: %+v", view.Held)
	}
}

func TestAHeldStateChangedAfterItsSaveWaitsForItsOwnSave(t *testing.T) {
	ts := blankStudio(t, "https://guide.test/login", pageWith("<!DOCTYPE html>\n<h1>Sign in</h1>\n", `[]`))
	signIn(t, ts)
	ts.must(t, "studio.save", map[string]any{"fixture": true, "step": 0, "state": true})
	ts.must(t, "studio.write", nil)
	ts.must(t, "studio.edit", Edit{Op: "setStep", State: true, Step: 0, ID: "sign-in", Label: "Sign in again", ByHand: "Sign in on the page."})
	firstStep(t, ts)
	if got := failuresOf(t, ts.must(t, "studio.save", map[string]any{"fixture": true, "step": 0})); !slices.Equal(got, []guide.Failure{{Path: "states.0", Text: textUnsavedStep}}) {
		t.Fatalf("failures %v", got)
	}
	// A removed state is dropped from the first write.
	ts.must(t, "studio.edit", Edit{Op: "removeStep", State: true, Step: 0})
	ts.must(t, "studio.state", nil)
	result := ts.must(t, "studio.save", map[string]any{"fixture": true, "step": 0}).(saveResult)
	if result.Pending == nil || len(result.Pending.Held) != 0 {
		t.Fatalf("result %+v", result)
	}
}

func TestAHeldStateIsCheckedForItsOwnFieldsAndPersonalValues(t *testing.T) {
	ts := blankStudio(t, "https://guide.test/login", pageWith("<!DOCTYPE html>\n<h1>Sign in</h1>\n", `[]`))
	ts.must(t, "studio.personal", map[string]any{"values": []Personal{{Kind: "login", Value: "octo-dev"}}})
	ts.must(t, "studio.edit", Edit{Op: "addStep", Step: -1}) // An unfinished step does not hold the state back.
	signIn(t, ts)
	ts.must(t, "studio.edit", Edit{Op: "setStep", State: true, Step: 0, ID: "sign-in", Label: "Sign in", ByHand: ""})
	ts.must(t, "studio.state", nil)
	if got := failuresOf(t, ts.must(t, "studio.save", map[string]any{"fixture": true, "step": 0, "state": true})); !slices.Equal(got, []guide.Failure{{Path: "states.0.byHand", Text: "a required value is missing"}}) {
		t.Fatalf("failures %v", got)
	}
	ts.must(t, "studio.edit", Edit{Op: "setStep", State: true, Step: 0, ID: "sign-in", Label: "Sign in", ByHand: "Sign in as octo-dev."})
	ts.must(t, "studio.state", nil)
	if result := ts.must(t, "studio.save", map[string]any{"fixture": true, "step": 0, "state": true}).(saveResult); len(result.Leaks) != 1 || result.Leaks[0].Where != "recipe" {
		t.Fatalf("result %+v", result)
	}
}

func TestAHeldStateKeepsTheRouteItsSaveAdded(t *testing.T) {
	ts := blankStudio(t, "https://guide.test/sessions/two-factor", pageWith("<!DOCTYPE html>\n<h1>Two-factor</h1>\n", `[]`))
	signIn(t, ts)
	result := ts.must(t, "studio.save", map[string]any{"fixture": true, "step": 0, "state": true}).(saveResult)
	if result.NeedRoute != "/sessions/two-factor" {
		t.Fatalf("result %+v", result)
	}
	ts.must(t, "studio.save", map[string]any{"fixture": true, "step": 0, "state": true, "route": "/sessions/two-factor"})
	ts.must(t, "studio.write", nil)
	if routes := ts.view(t).Recipe.Routes; !slices.Equal(routes, []string{"/login", "/sessions/two-factor"}) {
		t.Fatalf("routes %v", routes)
	}
	if got := ts.window(t).lastReload(); got == nil || !slices.Contains(got.Routes, "/sessions/two-factor") {
		t.Fatal("the window does not run the new route")
	}
}

// ---- Hand edits during unsaved work ----

func diskEdit(t *testing.T, ts *testStudio, change func(*guide.Recipe)) {
	t.Helper()
	recipe, _, failures := ts.store.Load("test-form")
	if failures != nil {
		t.Fatal(failures)
	}
	change(recipe)
	ts.putRecipe(t, "test-form", recipe)
}

func TestAHandEditDuringUnsavedWorkKeepsTheWorkingCopyUntilTheDeveloperChooses(t *testing.T) {
	ts := countedStudio(t, "https://guide.test/tokens/new")
	before := len(ts.window(t).reloads)
	ts.must(t, "studio.edit", Edit{Op: "setStep", Step: 1, ID: "repository-access", Label: "Mine", ByHand: "Choose All repositories under Repository access on the page."})
	diskEdit(t, ts, func(r *guide.Recipe) { r.Steps[0].Label = "Theirs" })
	waitUntil(t, "the disk change", func() bool { return ts.view(t).Disk })
	view := ts.view(t)
	if view.Recipe.Steps[1].Label != "Mine" || view.Recipe.Steps[0].Label == "Theirs" || len(ts.window(t).reloads) != before+1 {
		t.Fatalf("the working copy changed: %+v", view.Recipe.Steps[:2])
	}
	if _, err := ts.do(t, "studio.save", map[string]any{"fixture": true, "step": 1}); err != errDiskChanged {
		t.Fatalf("save: %v", err)
	}
	if _, err := ts.do(t, "studio.write", nil); err != errDiskChanged && err != errNothing {
		t.Fatalf("write: %v", err)
	}
	ts.must(t, "studio.reloadDisk", nil)
	view = ts.view(t)
	if view.Disk || view.Recipe.Steps[0].Label != "Theirs" || view.Recipe.Steps[1].Label == "Mine" {
		t.Fatalf("after reload: %+v", view.Recipe.Steps[:2])
	}
	if got := ts.window(t).lastReload(); got.Steps[0].Label != "Theirs" {
		t.Fatal("the window does not run the file's version")
	}
}

func TestKeepMineWritesTheWorkingCopyOverTheFileWithAHigherVersion(t *testing.T) {
	ts := countedStudio(t, "https://guide.test/tokens/new")
	ts.must(t, "studio.edit", Edit{Op: "setStep", Step: 1, ID: "repository-access", Label: "Mine", ByHand: "Choose All repositories under Repository access on the page."})
	ts.must(t, "studio.state", nil)
	ts.must(t, "studio.save", map[string]any{"fixture": true, "step": 1})
	if ts.view(t).Pending == nil {
		t.Fatal("not pending")
	}
	diskEdit(t, ts, func(r *guide.Recipe) { r.Steps[0].Label = "Theirs"; r.Version = 7 })
	waitUntil(t, "the disk change", func() bool { return ts.view(t).Disk })
	if ts.view(t).Pending == nil {
		t.Fatal("the disk change dropped the fixture that waits for Write")
	}
	ts.must(t, "studio.keepMine", nil)
	if view := ts.view(t); view.Disk || view.Pending == nil || !strings.Contains(view.Notice, "writes over") {
		t.Fatalf("view %+v", view)
	}
	ts.must(t, "studio.write", map[string]bool{"replace": true})
	recipe, _, _ := ts.store.Load("test-form")
	if recipe.Version != 8 || recipe.Steps[1].Label != "Mine" || recipe.Steps[0].Label == "Theirs" {
		t.Fatalf("written version %d, labels %q %q", recipe.Version, recipe.Steps[0].Label, recipe.Steps[1].Label)
	}
	m, _ := ts.store.manifest("test-form")
	if i := slices.IndexFunc(m.Fixtures, func(e Entry) bool { return e.Step == "repository-access" }); m.Fixtures[i].Version != 8 {
		t.Fatalf("manifest %+v", m.Fixtures)
	}
}

// slowWatch opens test-form, with a fixture per step, with a watcher that
// does not poll during the test.
func slowWatch(t *testing.T) *testStudio {
	t.Helper()
	ts := newTestStudio(t)
	ts.every = time.Hour
	ts.address, ts.answer = "https://guide.test/tokens/new", pageAnswers
	for _, step := range []string{"name-expiry", "repository-access", "permissions", "generate", "use-token"} {
		if err := ts.store.Write("test-form", formRecipe(t, "test-form", 1), []*Fixture{fixture(step, "<p>"+step+"</p>", 1)}, nil); err != nil {
			t.Fatal(err)
		}
	}
	ts.must(t, "studio.open", map[string]string{"name": "test-form"})
	ts.must(t, "studio.state", nil)
	return ts
}

func TestAWriteLooksAtTheFileBeforeTheWatcherDoes(t *testing.T) {
	ts := slowWatch(t)
	ts.must(t, "studio.save", map[string]any{"fixture": true, "step": 1})
	diskEdit(t, ts, func(r *guide.Recipe) { r.Steps[0].Label = "Theirs" })
	edited, _ := os.ReadFile(ts.store.recipePath("test-form"))
	if _, err := ts.do(t, "studio.write", map[string]bool{"replace": true}); err != errDiskChanged {
		t.Fatalf("write: %v", err)
	}
	if after, _ := os.ReadFile(ts.store.recipePath("test-form")); string(after) != string(edited) {
		t.Fatal("the write replaced the edited file")
	}
	if view := ts.view(t); !view.Disk || view.DiskFails || view.Pending == nil {
		t.Fatalf("view %+v", view)
	}
}

func TestAFileThatFailsTheCheckWaitsForKeepMine(t *testing.T) {
	ts := countedStudio(t, "https://guide.test/tokens/new")
	ts.must(t, "studio.save", map[string]any{"fixture": true, "step": 1})
	os.WriteFile(ts.store.recipePath("test-form"), []byte(`{"name": "test-form", "half`), 0o644)
	waitUntil(t, "the failing file", func() bool { return ts.view(t).DiskFails })
	if _, err := ts.do(t, "studio.write", nil); err != errDiskChanged {
		t.Fatalf("write: %v", err)
	}
	if _, err := ts.do(t, "studio.reloadDisk", nil); err != errNoDisk {
		t.Fatalf("reload: %v", err)
	}
	ts.must(t, "studio.keepMine", nil)
	ts.must(t, "studio.write", map[string]bool{"replace": true})
	if recipe, _, failures := ts.store.Load("test-form"); failures != nil || recipe.Version != 1 {
		t.Fatalf("recipe %+v, failures %v", recipe, failures)
	}
}

func TestAFileCreatedForANewRecipeBeforeItsFirstWriteIsNotWrittenOver(t *testing.T) {
	ts := newTestStudio(t)
	ts.every = time.Hour
	ts.address, ts.answer = "https://guide.test/login", pageWith("<!DOCTYPE html>\n<h1>Access</h1>\n", `[]`)
	ts.must(t, "studio.new", map[string]string{"name": "example-token", "address": "https://guide.test/login"})
	firstStep(t, ts)
	ts.must(t, "studio.save", map[string]any{"fixture": true, "step": 0})
	theirs := parse(t, readTestRecipe(t, "form.json"))
	theirs.Version = 3
	ts.putRecipe(t, "example-token", theirs)
	if _, err := ts.do(t, "studio.write", nil); err != errDiskChanged {
		t.Fatalf("write: %v", err)
	}
	if recipe, _, _ := ts.store.Load("example-token"); recipe.Steps[0].ID != "name-expiry" {
		t.Fatal("the write replaced the other program's file")
	}
	ts.must(t, "studio.keepMine", nil)
	ts.must(t, "studio.write", nil)
	if recipe, _, _ := ts.store.Load("example-token"); recipe.Steps[0].ID != "access" || recipe.Version != 4 {
		t.Fatalf("recipe version %d, step %s", recipe.Version, recipe.Steps[0].ID)
	}
}

func TestAHandEditWithoutUnsavedWorkStillAppliesAtOnce(t *testing.T) {
	ts := countedStudio(t, "https://guide.test/tokens/new")
	diskEdit(t, ts, func(r *guide.Recipe) { r.Steps[0].Label = "Theirs" })
	waitUntil(t, "the reload", func() bool { return ts.view(t).Recipe.Steps[0].Label == "Theirs" })
	if ts.view(t).Disk {
		t.Fatal("a choice without unsaved work")
	}
	if _, err := ts.do(t, "studio.keepMine", nil); err != errNoDisk {
		t.Fatalf("keepMine: %v", err)
	}
}

// ---- Scrub rules and a next action's condition ----

func TestScrubRulesAreAddedFromAPickAndEditedInTheStudio(t *testing.T) {
	r := newWorkingCopy()
	mustApply(t, r,
		`{"op":"addStep","step":-1}`,
		`{"op":"answer","step":0,"matcher":{"css":"#user"},"answer":{"as":"collect","kind":"login"}}`,
		`{"op":"addState"}`,
		`{"op":"answer","state":true,"step":0,"matcher":{"css":"img.avatar"},"answer":{"as":"collect","kind":"login","attribute":"alt"}}`,
	)
	want := []*guide.Collect{{Kind: "login", Control: &guide.Matcher{CSS: "#user"}}, {Kind: "login", Control: &guide.Matcher{CSS: "img.avatar"}, Attribute: "alt"}}
	if r.Scrub == nil || !slices.EqualFunc(r.Scrub.Collect, want, func(a, b *guide.Collect) bool { return encode(a) == encode(b) }) {
		t.Fatalf("scrub %s", encode(r.Scrub))
	}
	mustApply(t, r, `{"op":"setCollect","collect":[{"kind":"org","control":{"css":"meta[name=octolytics-dimension-user_login]"},"attribute":"content"}]}`)
	if len(r.Scrub.Collect) != 1 || r.Scrub.Collect[0].Kind != "org" {
		t.Fatalf("scrub %s", encode(r.Scrub))
	}
	for _, bad := range []string{
		`{"op":"setCollect","collect":[{"kind":"Login","control":{"css":"#x"}}]}`,
		`{"op":"setCollect","collect":[{"kind":"login"}]}`,
		`{"op":"setCollect","collect":[{"kind":"login","control":{"css":"#x"},"attribute":"a b"}]}`,
		`{"op":"answer","step":0,"matcher":{"css":"#x"},"answer":{"as":"collect","kind":"Login"}}`,
	} {
		if err := apply(t, r, bad); err != errCollect {
			t.Errorf("%s: %v", bad, err)
		}
	}
	mustApply(t, r, `{"op":"setCollect","collect":[]}`)
	if r.Scrub != nil {
		t.Fatalf("scrub %s", encode(r.Scrub))
	}
}

func TestARuleAddedInTheStudioCollectsAtTheNextCount(t *testing.T) {
	var mu sync.Mutex
	var collect []any
	ts := countedStudioWith(t, "https://guide.test/tokens/new", func(input map[string]any) (string, bool) {
		if input["call"] == "count" {
			mu.Lock()
			collect, _ = input["collect"].([]any)
			mu.Unlock()
		}
		return pageAnswers(input)
	})
	ts.must(t, "studio.edit", map[string]any{"op": "setCollect", "collect": []map[string]any{{"kind": "login", "control": map[string]string{"css": "meta[name=user-login]"}, "attribute": "content"}}})
	mu.Lock()
	defer mu.Unlock()
	if len(collect) != 1 || encode(collect[0]) != `{"attribute":"content","control":{"css":"meta[name=user-login]"},"kind":"login"}` {
		t.Fatalf("the count ran %v", collect)
	}
}

func TestANextActionsWhenConditionIsSetAndRemovedInTheStudio(t *testing.T) {
	r := parse(t, readTestRecipe(t, "review.json"))
	r.Steps[1].Next.When = nil
	mustApply(t, r, `{"op":"setWhen","step":1,"when":[{"reading":"expires","op":"before","days":7}]}`)
	checks(t, r)
	if encode(r.Steps[1].Next.When) != `[{"reading":"expires","op":"before","days":7}]` {
		t.Fatalf("when %s", encode(r.Steps[1].Next.When))
	}
	mustApply(t, r, `{"op":"setWhen","step":1,"when":[]}`)
	if r.Steps[1].Next.When != nil {
		t.Fatalf("when %s", encode(r.Steps[1].Next.When))
	}
	if err := apply(t, r, `{"op":"setWhen","step":0,"when":[]}`); err != errNoControl {
		t.Fatalf("a step without a next action: %v", err)
	}
	// Answering the next action again keeps its condition.
	mustApply(t, r, `{"op":"setWhen","step":1,"when":[{"reading":"expires","op":"before","days":7}]}`,
		`{"op":"answer","step":1,"matcher":{"role":"button","text":"Regenerate"},"answer":{"as":"next","label":"Regenerate"}}`)
	if r.Steps[1].Next.When == nil {
		t.Fatal("the answer dropped the condition")
	}
}

// ---- The values the app fills in ----

func TestTheRepositoriesValueReachesTheOpenPageAtOnce(t *testing.T) {
	ts := countedStudio(t, "https://guide.test/tokens/new")
	before := len(ts.window(t).reloads)
	values := map[string]any{"tokenName": "x", "expiryDays": 30, "contents": "write", "issues": "write", "pullRequests": "write",
		"allRepositories": false, "repositories": []string{" octo/one ", "octo/two", "octo/one"}}
	ts.must(t, "studio.values", values)
	if got := ts.Studio.values.Repositories; !slices.Equal(got, []string{"octo/one", "octo/two"}) {
		t.Fatalf("repositories %v", got)
	}
	if len(ts.window(t).reloads) != before+1 {
		t.Fatal("the open page does not run the new values")
	}
	for _, bad := range []string{"octo", "octo/one/two", "octo one/x", ""} {
		values["repositories"] = []string{bad}
		if _, err := ts.do(t, "studio.values", values); err != errRepositories {
			t.Errorf("%q: %v", bad, err)
		}
	}
}

// ---- Presets whose value the field cannot show ----

func TestAPresetWhoseValueNoOptionNamesIsNamed(t *testing.T) {
	ts := countedStudio(t, "https://guide.test/tokens/new")
	values := map[string]any{"tokenName": "x", "expiryDays": 1, "contents": "write", "issues": "write", "pullRequests": "write",
		"allRepositories": true, "repositories": []string{}}
	ts.must(t, "studio.values", values)
	notes := ts.view(t).PresetNotes
	want := []presetNote{{Step: 0, Fill: "expiry", Parameter: "expires_in", Value: "1", Options: []string{"7", "30", "90", "366"}}}
	if encode(notes) != encode(want) {
		t.Fatalf("notes %s", encode(notes))
	}
	values["expiryDays"] = 30
	ts.must(t, "studio.values", values)
	if notes := ts.view(t).PresetNotes; len(notes) != 0 {
		t.Fatalf("notes %s", encode(notes))
	}
}
