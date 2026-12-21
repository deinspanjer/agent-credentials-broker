//go:build studio

package studio

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/deinspanjer/agent-credentials-broker/testdata/captureprobes"
)

func guideVersion(t *testing.T, version string) string {
	t.Helper()
	data := guideFixture(t)
	if version == "" {
		return strings.Replace(data, `,"version":1`, "", 1)
	}
	return strings.Replace(data, `"version":1`, `"version":`+version, 1)
}

func writtenHandoff(t *testing.T, version string) (*toolFixture, string, string) {
	t.Helper()
	f := newTools(t)
	assertOpened(t, f.call("work.close", nil))
	guidePath := filepath.Join(f.clone, "guides", "test-form.json")
	writeFixture(t, guidePath, guideVersion(t, version))
	openTestGuide(t, f.r)
	return f, guidePath, filepath.Join(f.clone, recipeHandoffPath("guide.test", "test-form"))
}

func readFixtureBytes(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func editedHandoff(t *testing.T, path string, edit func(map[string]any)) {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal(readFixtureBytes(t, path), &doc); err != nil {
		t.Fatal(err)
	}
	edit(doc)
	data, err := json.MarshalIndent(doc, " ", "   ")
	if err != nil {
		t.Fatal(err)
	}
	writeFixture(t, path, string(data)+"\n")
}

func addFixtureStep(doc map[string]any) {
	steps, _ := doc["steps"].([]any)
	doc["steps"] = append(steps, map[string]any{
		"id": "choose", "label": "Choose a name", "recognize": map[string]any{"css": "#name"},
		"byHand": "Choose a name on the page.",
	})
}

func handoffFixture(t *testing.T) (*toolFixture, string) {
	t.Helper()
	f := newTools(t)
	result[any](t, f.call("draft.start", map[string]string{"name": "example-token"}))
	return f, filepath.Join(f.clone, ".studio", "handoff", "example.org", "example-token", "recipe.json")
}

func TestWriteOutWritesTheRecipe(t *testing.T) {
	f, path := handoffFixture(t)
	reply := result[struct{ Path string }](t, f.call("handoff.write", nil))
	if reply.Path == "" {
		t.Fatal("no path was returned")
	}
	actual, err := os.ReadFile(path)
	draft, draftErr := os.ReadFile(filepath.Join(f.store, "drafts", "example.org", "example-token", "recipe.json"))
	if err != nil || draftErr != nil || string(actual) != string(draft) {
		t.Fatalf("export must preserve the stored recipe: %v, %v", err, draftErr)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(path), "base.json")); !os.IsNotExist(err) {
		t.Fatalf("a new draft has no base: %v", err)
	}
	written, guidePath, exported := writtenHandoff(t, "7")
	result[any](t, written.call("handoff.write", nil))
	guide := readFixtureBytes(t, guidePath)
	base, ok := readBase(readFixtureBytes(t, filepath.Join(filepath.Dir(exported), "base.json")))
	if string(readFixtureBytes(t, exported)) != string(guide) || !ok || base.Version == nil ||
		*base.Version != 7 || base.Digest != recipeDigest(guide) {
		t.Fatal("the export and base must describe the same exact guide bytes")
	}
}

func TestTheWorkAreaIsIgnored(t *testing.T) {
	for _, withProjectRule := range []bool{false, true} {
		f, _ := handoffFixture(t)
		git := func(args ...string) string {
			t.Helper()
			cmd := exec.CommandContext(t.Context(), "/usr/bin/git", args...)
			cmd.Dir, cmd.Env = f.clone, []string{"HOME=" + t.TempDir(), "PATH=/usr/bin:/bin", "GIT_CONFIG_NOSYSTEM=1"}
			data, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("git %v: %v: %s", args, err, data)
			}
			return string(data)
		}
		git("init", "--template=")
		if withProjectRule {
			writeFixture(t, filepath.Join(f.clone, ".gitignore"), "/.studio/\n")
		}
		before := git("status", "--porcelain")
		ignore := filepath.Join(f.clone, ".studio", ".gitignore")
		writeFixture(t, ignore, "other\n")
		result[any](t, f.call("handoff.write", nil))
		result[any](t, f.call("captures.write", nil))
		if string(readFixtureBytes(t, ignore)) != "*\n" || git("status", "--porcelain") != before ||
			!strings.Contains(git("status", "--porcelain", "--ignored"), "!! .studio/\n") {
			t.Fatal("Git did not ignore the entire work area")
		}
	}
}

func TestALinkInTheWorkAreaIsRefused(t *testing.T) {
	for _, at := range []string{".studio", ".studio/handoff", ".studio/handoff/example.org", ".studio/handoff/example.org/example-token"} {
		t.Run(at, func(t *testing.T) {
			f, _ := handoffFixture(t)
			target, link := filepath.Join(f.clone, "guides"), filepath.Join(f.clone, at)
			writeFixture(t, filepath.Join(target, "untouched"), "original")
			if err := os.MkdirAll(filepath.Dir(link), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(target, link); err != nil {
				t.Fatal(err)
			}
			assertRefusal(t, f.call("handoff.write", nil), string(errWorkArea))
			if files, _ := os.ReadDir(target); len(files) != 1 || files[0].Name() != "untouched" {
				t.Fatal("export wrote through a link")
			}
			if _, err := os.Stat(filepath.Join(f.clone, ".studio", ".gitignore")); !os.IsNotExist(err) {
				t.Fatalf("a refused export wrote .gitignore: %v", err)
			}
		})
	}
}

func TestWriteOutChecksTheExactFile(t *testing.T) {
	f, original, path := writtenHandoff(t, "7")
	result[any](t, f.call("handoff.write", nil))
	before, base := readFixtureBytes(t, path), readFixtureBytes(t, filepath.Join(filepath.Dir(path), "base.json"))
	for _, changed := range []string{"{", strings.Replace(guideVersion(t, "8"), `"name":"test-form"`, `"name":"other"`, 1),
		strings.ReplaceAll(guideVersion(t, "8"), "https://guide.test", "https://other.test")} {
		writeFixture(t, original, changed)
		reply := f.call("handoff.write", map[string]bool{"replace": true})
		if reply.Error != string(errHandoffName) && !strings.Contains(string(reply.Result), "failures") {
			t.Fatalf("bad export reply: %+v", reply)
		}
		if !reflect.DeepEqual(before, readFixtureBytes(t, path)) ||
			!reflect.DeepEqual(base, readFixtureBytes(t, filepath.Join(filepath.Dir(path), "base.json"))) {
			t.Fatal("a refused export changed the prior handoff")
		}
	}
}

func TestWriteOutKeepsAChangedFile(t *testing.T) {
	f, path := handoffFixture(t)
	result[any](t, f.call("handoff.write", nil))
	writeFixture(t, path, "agent's edit")
	got := result[struct{ Differs bool }](t, f.call("handoff.write", nil))
	if !got.Differs || string(readFixtureBytes(t, path)) != "agent's edit" {
		t.Fatal("write out replaced a changed file without permission")
	}
	result[any](t, f.call("handoff.write", map[string]bool{"replace": true}))
	if string(readFixtureBytes(t, path)) == "agent's edit" {
		t.Fatal("replace did not publish the recipe")
	}
}

func TestWriteOutChecksTheRecipe(t *testing.T) {
	f, path := handoffFixture(t)
	draft := filepath.Join(f.store, "drafts", "example.org", "example-token", "recipe.json")
	writeFixture(t, draft, "{\n\"name\":\"example-token\",\"origin\":\"https://example.org\",\n\"title\":\"fixturelogin\",\"steps\":[]}\n")
	result[listed](t, f.take("fixturelogin", "login"))
	got := result[struct{ Findings []Finding }](t, f.call("handoff.write", nil))
	if len(got.Findings) != 1 || got.Findings[0].Line != 3 {
		t.Fatalf("wrong findings for the learned value: %+v", got)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("the now-private draft went out: %v", err)
	}
}

func TestAMarkedNameCannotBeHandedOff(t *testing.T) {
	f := newTools(t)
	const name = "example-private-name-review"
	guide := filepath.Join(f.clone, "guides", name+".json")
	writeFixture(t, guide, `{"name":"`+name+`","origin":"https://example.org","steps":[]}`)
	assertOpened(t, f.call("work.close", nil))
	assertOpened(t, f.call("guide.open", map[string]string{"name": name}))
	f.attach("example.org")
	result[any](t, f.call("handoff.write", nil))
	result[listed](t, f.take("private-name", "login"))
	for _, action := range []string{"handoff.write", "handoff.take"} {
		got := result[struct{ Findings []Finding }](t, f.call(action, nil))
		if len(got.Findings) == 0 || got.Findings[0].Line != 1 {
			t.Errorf("%s did not flag the recipe name: %+v", action, got)
		}
	}
	if _, err := os.Stat(filepath.Join(f.store, "drafts")); !os.IsNotExist(err) {
		t.Fatalf("a private guide name reached the draft store: %v", err)
	}
}

func TestAGuideWithAnUnsupportedSiteKeyOpensForInspection(t *testing.T) {
	f := newTools(t)
	assertOpened(t, f.call("work.close", nil))
	writeFixture(t, filepath.Join(f.clone, "guides", "test-form.json"),
		strings.ReplaceAll(guideVersion(t, "7"), "guide.test", "guide.test."))
	openTestGuide(t, f.r)
	view := result[struct {
		workReply
		Handoff string
	}](t, f.call("work", nil))
	if view.Site != "" || view.Handoff != "" || len(view.Failures) == 0 || view.Failures[0].Place != "origin" {
		t.Fatalf("an origin that cannot be used as a store key was offered for handoff: %+v", view)
	}
	if _, err := os.Stat(f.store); !os.IsNotExist(err) {
		t.Fatalf("inspection created the store: %v", err)
	}
}

func TestTheRecipeCheckRefusesEachKind(t *testing.T) {
	for _, field := range []string{
		`"title":"ghp_fixtureSuffix"`,
		`"steps":[{"byHand":"fixture-address@example.org"}]`,
		`"open":"https://example.org/?access_token=fixture-query-value"`,
		`"steps":[{"recognize":{"text":"fixturelogin"}}]`,
		`"steps":[{"read":{"selection":{"options":{"token":"fixture-opaque-label"}}}}]`,
	} {
		t.Run(field, func(t *testing.T) {
			f, path := handoffFixture(t)
			result[any](t, f.call("handoff.write", nil))
			draft := filepath.Join(f.store, "drafts", "example.org", "example-token", "recipe.json")
			original := readFixtureBytes(t, draft)
			result[listed](t, f.take("fixturelogin", "login"))
			data := `{"name":"example-token","origin":"https://example.org",` + field + "}\n"
			writeFixture(t, path, data)
			got := result[struct{ Findings []Finding }](t, f.call("handoff.take", nil))
			if len(got.Findings) == 0 || string(readFixtureBytes(t, draft)) != string(original) {
				t.Fatal("unsafe bytes entered the store")
			}
			writeFixture(t, draft, data)
			writeFixture(t, path, string(original))
			got = result[struct{ Findings []Finding }](t, f.call("handoff.write", map[string]bool{"replace": true}))
			if len(got.Findings) == 0 || string(readFixtureBytes(t, path)) != string(original) {
				t.Fatal("unsafe bytes left the store")
			}
		})
	}
}

func TestWriteOutChangesNoStore(t *testing.T) {
	f, _ := handoffFixture(t)
	second := otherStudio(t, f.store)
	assertOpened(t, second.call("work.close", nil))
	assertOpened(t, second.call("draft.open", map[string]string{"name": "example-token", "site": "example.org"}))
	before := cloneContents(t, f.store)
	result[any](t, f.call("handoff.write", nil))
	result[any](t, second.call("handoff.write", nil))
	if !reflect.DeepEqual(before, cloneContents(t, f.store)) {
		t.Fatal("write out changed the store")
	}
}

func TestARoundTripChangesNothing(t *testing.T) {
	f, _ := handoffFixture(t)
	result[any](t, f.call("handoff.write", nil))
	if reply := result[struct{ Unchanged bool }](t, f.call("handoff.take", nil)); !reply.Unchanged {
		t.Fatal("the exact draft bytes should be unchanged")
	}
}

func TestTakeInMakesTheFileTheDraft(t *testing.T) {
	f, path := handoffFixture(t)
	result[any](t, f.call("handoff.write", nil))
	editedHandoff(t, path, addFixtureStep)
	reply := result[workReply](t, f.call("handoff.take", nil))
	draft := filepath.Join(f.store, "drafts", "example.org", "example-token", "recipe.json")
	r := f.rec.window.reloaded
	if !reflect.DeepEqual(reply.Steps, []string{"Choose a name"}) || r == nil ||
		string(readFixtureBytes(t, draft)) != string(readFixtureBytes(t, path)) {
		t.Fatal("the imported recipe was not stored and applied")
	}
}

func TestTakeInRefusesAndKeepsTheDraft(t *testing.T) {
	f, path := handoffFixture(t)
	result[any](t, f.call("handoff.write", nil))
	const base = `{"name":"example-token","origin":"https://example.org","steps":[]}`
	result[listed](t, f.take("fixturelogin", "login"))
	before := cloneContents(t, f.store)
	for _, tc := range []struct{ data, refusal string }{
		{strings.Replace(base, `"steps":[]`, `"title":"Use fixturelogin","steps":[]`, 1), "findings"},
		{strings.Replace(base, `"steps":[]`, `"title":"help@example.org","steps":[]`, 1), "findings"},
		{"{", "failures"},
		{strings.Replace(base, "example-token", "other-token", 1), string(errHandoffName)},
		{strings.Replace(base, "https://example.org", "https://other.org", 1), string(errHandoffName)},
		{strings.Repeat(" ", maxRecipeSize+1), string(errHandoffSize)},
	} {
		writeFixture(t, path, tc.data)
		answer := f.call("handoff.take", nil)
		if answer.Error != tc.refusal && !strings.Contains(string(answer.Result), `"`+tc.refusal+`"`) {
			t.Fatalf("take in: expected %q in %+v", tc.refusal, answer)
		}
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	assertRefusal(t, f.call("handoff.take", nil), string(errHandoffMissing))
	target := filepath.Join(f.clone, "go.mod")
	if err := os.Symlink(target, path); err != nil {
		t.Fatal(err)
	}
	assertRefusal(t, f.call("handoff.take", nil), string(errWorkArea))
	if !reflect.DeepEqual(before, cloneContents(t, f.store)) {
		t.Fatal("a refused take changed the draft")
	}
}

func TestTakingInAGuideStartsItsDraft(t *testing.T) {
	f, guidePath, exported := writtenHandoff(t, "7")
	written := readFixtureBytes(t, guidePath)
	result[any](t, f.call("handoff.write", nil))
	editedHandoff(t, exported, addFixtureStep)
	reply := result[workReply](t, f.call("handoff.take", nil))
	dir := filepath.Join(f.store, "drafts", "guide.test", "test-form")
	base, ok := readBase(readFixtureBytes(t, filepath.Join(dir, "base.json")))
	if reply.Kind != "draft" || len(reply.Steps) != 4 || !ok || base.Version == nil || *base.Version != 7 ||
		string(written) != string(readFixtureBytes(t, guidePath)) ||
		string(readFixtureBytes(t, filepath.Join(dir, "recipe.json"))) != string(readFixtureBytes(t, exported)) {
		t.Fatal("taking in did not publish the draft and keep the written guide")
	}
	assertOpened(t, f.call("work.close", nil))
	openTestGuide(t, f.r)
	assertRefusal(t, f.call("handoff.take", nil), string(errGuideHasDraft))
}

func workBase(t *testing.T, reply studioReply) *baseView {
	t.Helper()
	return result[struct{ Base *baseView }](t, reply).Base
}

func TestTheBaseIsWhatWentOut(t *testing.T) {
	for _, version := range []string{"7", ""} {
		t.Run("version="+version, func(t *testing.T) {
			f, guide, _ := writtenHandoff(t, version)
			digest := recipeDigest(readFixtureBytes(t, guide))
			result[any](t, f.call("handoff.write", nil))
			writeFixture(t, guide, guideVersion(t, "8"))
			view := workBase(t, f.call("handoff.take", nil))
			base, ok := readBase(readFixtureBytes(t, filepath.Join(f.store, "drafts", "guide.test", "test-form", "base.json")))
			if !ok || base.Digest != digest || (base.Version == nil) != (version == "") || view == nil ||
				view.Same || view.Checkout == nil || *view.Checkout != 8 ||
				(view.Started == nil) != (version == "") || (version == "7" && *view.Started != 7) {
				t.Fatalf("base %v, notice %+v", base, view)
			}
		})
	}
}

func TestTheBaseIsTheCheckoutsFile(t *testing.T) {
	f, _, _ := writtenHandoff(t, "7")
	result[any](t, f.call("handoff.write", nil))
	if base := workBase(t, f.call("handoff.take", nil)); base == nil || !base.Same {
		t.Fatalf("base notice for same bytes: %+v", base)
	}
}

func TestTheBaseNamesAnotherVersion(t *testing.T) {
	f := newWatchFixture(t)
	result[any](t, callStudio(t, f.router, "studio.handoff.write", nil))
	result[any](t, callStudio(t, f.router, "studio.handoff.take", nil))
	reloads := len(f.window.reloads)
	for _, data := range []string{guideVersion(t, "6"), "{"} {
		writeFixture(t, f.path, data)
		f.poll()
		view := workBase(t, callStudio(t, f.router, "studio.work", nil))
		if view == nil || view.Same || view.Gone ||
			(data == "{" && view.Checkout != nil) || (data != "{" && (view.Checkout == nil || *view.Checkout != 6)) {
			t.Fatalf("wrong changed base: %+v", view)
		}
	}
	if len(f.window.reloads) != reloads {
		t.Fatal("the base poll changed the running draft")
	}
}

func TestTheBaseNoticeClearsWhenTheCheckoutReturnsBeforeThePoll(t *testing.T) {
	f := newWatchFixture(t)
	result[any](t, callStudio(t, f.router, "studio.handoff.write", nil))
	writeFixture(t, f.path, guideVersion(t, "8"))
	if view := workBase(t, callStudio(t, f.router, "studio.handoff.take", nil)); view == nil || view.Same {
		t.Fatalf("take in did not notice the edited checkout: %+v", view)
	}
	writeFixture(t, f.path, f.data)
	f.poll()
	if view := workBase(t, callStudio(t, f.router, "studio.work", nil)); view == nil || !view.Same {
		t.Fatalf("the notice kept describing a checkout that no longer exists: %+v", view)
	}
}

func TestTheBaseNamesAMissingFile(t *testing.T) {
	f, guide, _ := writtenHandoff(t, "7")
	result[any](t, f.call("handoff.write", nil))
	result[any](t, f.call("handoff.take", nil))
	assertOpened(t, f.call("work.close", nil))
	if err := os.Remove(guide); err != nil {
		t.Fatal(err)
	}
	assertOpened(t, f.call("draft.open", map[string]string{"name": "test-form", "site": "guide.test"}))
	if base := workBase(t, f.call("work", nil)); base == nil || !base.Gone {
		t.Fatalf("no missing base notice: %+v", base)
	}
}

func TestADraftOutlivesItsCheckout(t *testing.T) {
	f, _, exported := writtenHandoff(t, "7")
	result[any](t, f.call("handoff.write", nil))
	editedHandoff(t, exported, addFixtureStep)
	result[any](t, f.call("handoff.take", nil))
	assertOpened(t, f.call("work.close", nil))
	if err := os.RemoveAll(f.clone); err != nil {
		t.Fatal(err)
	}
	second := otherStudio(t, f.store)
	assertOpened(t, second.call("work.close", nil))
	assertOpened(t, second.call("draft.open", map[string]string{"name": "test-form", "site": "guide.test"}))
	reply := second.call("work", nil)
	if r := result[workReply](t, reply); len(r.Steps) != 4 || r.Steps[3] != "Choose a name" {
		t.Fatalf("draft lost its steps: %+v", r)
	}
	if base := workBase(t, reply); base == nil || !base.Gone || base.Started == nil || *base.Started != 7 {
		t.Fatalf("draft lost its base: %+v", base)
	}
}

func TestAGuideTakeInNeedsItsBase(t *testing.T) {
	f, _, exported := writtenHandoff(t, "7")
	result[any](t, f.call("handoff.write", nil))
	path := filepath.Join(filepath.Dir(exported), "base.json")
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	assertRefusal(t, f.call("handoff.take", nil), string(errHandoffBase))
	writeFixture(t, path, `{"version":null,"digest":"not a digest"}`)
	assertRefusal(t, f.call("handoff.take", nil), string(errHandoffBase))
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(exported, path); err != nil {
		t.Fatal(err)
	}
	assertRefusal(t, f.call("handoff.take", nil), string(errHandoffBase))
}

func TestTakingInABaseKeepsOnlyItsMetadata(t *testing.T) {
	f, _, exported := writtenHandoff(t, "7")
	result[any](t, f.call("handoff.write", nil))
	editedHandoff(t, filepath.Join(filepath.Dir(exported), "base.json"), func(base map[string]any) {
		base["notes"] = "fixture-base-private"
	})
	result[any](t, f.call("handoff.take", nil))
	path := filepath.Join(f.store, "drafts", "guide.test", "test-form", "base.json")
	data := readFixtureBytes(t, path)
	captureprobes.AssertFixtureAbsent(t, "handoff/base", string(data))
}

func TestAGuideDraftNameIsUnique(t *testing.T) {
	f, _, _ := writtenHandoff(t, "7")
	result[any](t, f.call("handoff.write", nil))
	writeFixture(t, filepath.Join(f.store, "drafts", "example.org", "test-form", "recipe.json"),
		`{"name":"test-form","origin":"https://example.org","steps":[]}`)
	assertRefusal(t, f.call("handoff.take", nil), string(errNameInUse))
}

func TestTakeInNeedsTheSiteLock(t *testing.T) {
	f, _ := handoffFixture(t)
	second := otherStudio(t, f.store)
	assertOpened(t, second.call("work.close", nil))
	assertOpened(t, second.call("draft.open", map[string]string{"name": "example-token", "site": "example.org"}))
	result[any](t, second.call("handoff.write", nil))
	before := cloneContents(t, f.store)
	assertRefusal(t, second.call("handoff.take", nil), string(errOpenElsewhere))
	if !reflect.DeepEqual(before, cloneContents(t, f.store)) {
		t.Fatal("take in without the lock changed the store")
	}
}

func TestTakingInUnchangedBytesRefreshesAStaleDraft(t *testing.T) {
	first, original := handoffFixture(t)
	second := otherStudio(t, first.store)
	assertOpened(t, second.call("work.close", nil))
	assertOpened(t, second.call("draft.open", map[string]string{"name": "example-token", "site": "example.org"}))

	result[any](t, first.call("handoff.write", nil))
	editedHandoff(t, original, func(doc map[string]any) {
		addFixtureStep(doc)
		doc["routes"] = []string{"/settings"}
		doc["languages"] = []string{"en"}
	})
	result[any](t, first.call("handoff.take", nil))
	assertOpened(t, first.call("work.close", nil))

	result[any](t, second.call("handoff.write", nil))
	reply := result[struct{ Unchanged bool }](t, second.call("handoff.take", nil))
	view := result[workReply](t, second.call("work", nil))
	if !reply.Unchanged || !reflect.DeepEqual(view.Steps, []string{"Choose a name"}) ||
		second.rec.window.reloaded == nil || len(second.rec.window.reloaded.Steps) != 1 {
		t.Fatalf("take in left the old draft running: %+v, %+v", reply, view)
	}
}

func TestCapturesGoOutChecked(t *testing.T) {
	f := newTools(t)
	result[any](t, f.call("page.capture", nil))
	f.p.HTML = "<p>Second page</p>"
	result[any](t, f.call("page.capture", nil))
	reply := result[capturesOut](t, f.call("captures.write", nil))
	if reply.Written != 2 || len(reply.Refused) != 0 {
		t.Fatalf("expected two captures out: %+v", reply)
	}
	path := filepath.Join(f.clone, reply.Path)
	files, err := os.ReadDir(path)
	if err != nil || len(files) != 3 {
		t.Fatalf("captures and index: %v, %v", files, err)
	}
	source := filepath.Join(f.store, "sites", "example.org")
	var written, saved flow
	if err := json.Unmarshal(readFixtureBytes(t, filepath.Join(path, "captures.json")), &written); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(readFixtureBytes(t, filepath.Join(source, "captures.json")), &saved); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(written, saved) {
		t.Fatal("the export changed the entries or their order")
	}
	for _, item := range saved.Captures {
		if string(readFixtureBytes(t, filepath.Join(path, item.File))) != string(readFixtureBytes(t, filepath.Join(source, item.File))) {
			t.Fatalf("the export changed %s", item.File)
		}
	}
}

func TestACaptureMarkedSinceStaysIn(t *testing.T) {
	f := newTools(t)
	f.p.HTML = "<p>fixturelogin</p>"
	result[any](t, f.call("page.capture", nil))
	f.p.HTML = "<p>other content</p>"
	result[any](t, f.call("page.capture", nil))
	first := result[capturesOut](t, f.call("captures.write", nil))
	if first.Written != 2 {
		t.Fatalf("expected two captures: %+v", first)
	}
	result[listed](t, f.take("fixturelogin", "login"))
	second := result[capturesOut](t, f.call("captures.write", nil))
	if second.Written != 1 || len(second.Refused) != 1 || len(second.Refused[0].Findings) == 0 ||
		second.Refused[0].Findings[0].Line != 1 {
		t.Fatalf("expected one capture and one refusal: %+v", second)
	}
	if _, err := os.Stat(filepath.Join(f.clone, second.Path, second.Refused[0].File)); !os.IsNotExist(err) {
		t.Fatalf("the earlier copy survived: %v", err)
	}
}

func TestCapturesOutClearsAnInterruptedReplacement(t *testing.T) {
	f := newTools(t)
	f.p.HTML = "<p>fixturelogin</p>"
	result[any](t, f.call("page.capture", nil))
	first := result[capturesOut](t, f.call("captures.write", nil))
	parent := filepath.Dir(filepath.Join(f.clone, first.Path))
	// The old copy sits at the staging name if the studio exits after the swap.
	if err := os.Rename(filepath.Join(f.clone, first.Path), filepath.Join(parent, ".pending-captures")); err != nil {
		t.Fatal(err)
	}
	result[listed](t, f.take("fixturelogin", "login"))
	reply := result[capturesOut](t, f.call("captures.write", nil))
	if reply.Written != 0 || len(reply.Refused) != 1 {
		t.Fatalf("the earlier capture was not refused: %+v", reply)
	}
	entries, err := os.ReadDir(parent)
	if err != nil || len(entries) != 1 || entries[0].Name() != "_captures" {
		t.Fatalf("the old export survived outside the published directory: %v, %v", entries, err)
	}
}

func TestCapturesOutKeepsAHandoffNamedCaptures(t *testing.T) {
	f := newTools(t)
	result[any](t, f.call("draft.start", map[string]string{"name": "captures"}))
	result[any](t, f.call("handoff.write", nil))
	path := filepath.Join(f.clone, recipeHandoffPath("example.org", "captures"))
	before := readFixtureBytes(t, path)
	result[any](t, f.call("page.capture", nil))
	result[any](t, f.call("captures.write", nil))
	result[any](t, f.call("captures.write", nil))
	if string(before) != string(readFixtureBytes(t, path)) {
		t.Fatal("capture export replaced the recipe handoff")
	}
}

func TestCapturesOutChangeNoStore(t *testing.T) {
	f := newTools(t)
	result[any](t, f.call("page.capture", nil))
	before := cloneContents(t, f.store)
	result[any](t, f.call("captures.write", nil))
	if !reflect.DeepEqual(before, cloneContents(t, f.store)) {
		t.Fatal("captures export changed the store")
	}
}

func TestNothingReadsTheCopies(t *testing.T) {
	f, _ := handoffFixture(t)
	result[any](t, f.call("page.capture", nil))
	out := result[capturesOut](t, f.call("captures.write", nil))
	writeFixture(t, filepath.Join(f.clone, out.Path, "captures.json"), "{not a flow")
	result[any](t, f.call("work", nil))
	result[any](t, f.call("page.capture", nil))
	result[any](t, f.call("handoff.write", nil))
	reply := result[struct{ Unchanged bool }](t, f.call("handoff.take", nil))
	if !reply.Unchanged {
		t.Fatal("captures-out copy interfered with the recipe")
	}
}
