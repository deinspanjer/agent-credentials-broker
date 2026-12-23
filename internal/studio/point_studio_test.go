//go:build studio

package studio

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/deinspanjer/agent-credentials-broker/internal/guide"
	"github.com/deinspanjer/agent-credentials-broker/testdata/captureprobes"
)

type repairFixture struct {
	t       *testing.T
	studio  library
	window  *fakeWindow
	work    *workWindow
	draft   string
	guide   string
	copy    string
	run     []pointRequest
	collect []Personal
	click   func([]byte, bool)
}

const repairAddress = "https://guide.test/tokens/new"

func newRepairFixture(t *testing.T, kind, source string) *repairFixture {
	t.Helper()
	clone, store := makeClone(t), filepath.Join(t.TempDir(), "store")
	t.Setenv("GUIDE_STUDIO_STATE", store)
	f := &repairFixture{t: t, draft: filepath.Join(store, "drafts", "guide.test", "test-form", "recipe.json"),
		guide: filepath.Join(clone, "guides", "test-form.json"), copy: filepath.Join(clone, recipeHandoffPath("guide.test", "test-form"))}
	target := f.draft
	if kind == "guide" {
		target = f.guide
	}
	writeFixture(t, target, source)
	f.studio = library{clone: clone, store: store, tools: &pageTools{next: map[string]int{}},
		windows: &workWindows{clone: clone, store: store, after: func(delay time.Duration) <-chan time.Time {
			if delay == 500*time.Millisecond {
				return nil
			}
			return time.After(delay)
		}, open: func(Work, func()) Window {
			f.window = &fakeWindow{address: repairAddress}
			f.window.revision.Store(42)
			f.window.run = func(input []byte, done func([]byte, bool)) {
				var req pointRequest
				if err := json.Unmarshal(input, &req); err != nil {
					t.Error(err)
					done(nil, false)
					return
				}
				f.run = append(f.run, req)
				switch req.Call {
				case "point.scan":
					done([]byte(`{"page":"ok","choices":[{"kind":"field","candidates":[{"shape":"id","matcher":{"css":"#fixture-preflight-control"},"count":1,"ambiguous":false,"target":true}]}]}`), true)
				case "point", "point.next":
					f.click = done
				case "collect":
					buf, _ := json.Marshal(pageAnswer{Page: "ok", Collected: f.collect})
					done(buf, true)
				case "pick":
					done([]byte(`{"page":"ok","sources":[{"from":"text","value":"Fixture login"}]}`), true)
				default:
					done([]byte(`{"page":"ok"}`), true)
				}
			}
			return f.window
		}}}
	f.open(kind)
	t.Cleanup(func() { _, _ = f.studio.windows.closeSite(nil) })
	return f
}

func (f *repairFixture) open(kind string) {
	f.t.Helper()
	var err error
	if kind == "guide" {
		_, err = f.studio.openGuide(json.RawMessage(`{"name":"test-form"}`))
	} else {
		_, err = f.studio.openDraft(json.RawMessage(`{"site":"guide.test","name":"test-form"}`))
	}
	if err != nil {
		f.t.Fatal(err)
	}
	f.work, _ = f.studio.windows.currentSite(false)
}

func (f *repairFixture) show(step int, gone *guide.Matcher) *pageReport {
	f.t.Helper()
	w := f.work
	seen := formSeen()
	seen.Current = step
	sample := pageSource{pageDocument{w.window.Address(), w.window.DocumentRevision()}, w.recipe, w.play}
	personal := f.studio.tools.personal(w.view.Site)
	plan := planPage(w.recipe, seen, w.values, personal, nil)
	probes := probeReplies(plan.probes, func(p *pageProbe) int {
		if matcherKey(p.Matcher, false) == matcherKey(gone, false) {
			return 0
		}
		return 1
	})
	report := plan.report(probes, personal)
	f.studio.publishPage(w, sample, report, nil, nil)
	return report
}

func (f *repairFixture) handle() string {
	f.t.Helper()
	report := f.show(0, f.work.recipe.Steps[0].Fill[0].Control)
	part := reportPart(f.t, report, "Name")
	if part.Point == "" {
		f.t.Fatalf("missing point on the Name row: %+v", part)
	}
	return part.Point
}

func pointBody(handle string) json.RawMessage {
	data, _ := json.Marshal(map[string]string{"point": handle})
	return data
}

func (f *repairFixture) start(handle string) string {
	f.t.Helper()
	reply, err := f.studio.startPoint(pointBody(handle))
	if err != nil {
		f.t.Fatal(err)
	}
	return reply.(map[string]string)["name"]
}

func (f *repairFixture) answer(locator string) {
	f.t.Helper()
	if f.click == nil {
		f.t.Fatal("the fixture did not receive the point call")
	}
	reply := `{"page":"ok","element":{"kind":"text","role":"textbox","name":"Token name","hidden":[]},"candidates":[{"shape":"field","matcher":{"named":` +
		strconvQuote(locator) + `},"count":1,"ambiguous":false,"target":true}]}`
	f.click([]byte(reply), true)
}

func strconvQuote(s string) string {
	raw, _ := json.Marshal(s)
	return string(raw)
}

func (f *repairFixture) repair() {
	f.t.Helper()
	f.start(f.handle())
	f.answer("token_name")
	reply, err := f.studio.pointResult(nil)
	if err != nil || reply == nil {
		f.t.Fatalf("point result: %v %v", reply, err)
	}
	if data, _ := json.Marshal(reply); !bytes.Contains(data, []byte(`"repair":`)) {
		f.t.Fatalf("no repair in reply: %s", data)
	}
}

func TestAPointAndAMarkCancelEachOther(t *testing.T) {
	f := newRepairFixture(t, "draft", guideFixture(t))
	if _, err := f.studio.startMark(nil); err != nil {
		t.Fatal(err)
	}
	handle := f.handle()
	f.start(handle)
	if reply, _ := f.studio.markResult(nil); !reflect.DeepEqual(reply, map[string]any{"cancelled": true}) {
		t.Fatalf("mark was not cancelled: %+v", reply)
	}
	if _, err := f.studio.startMark(nil); err != nil {
		t.Fatal(err)
	}
	if reply, _ := f.studio.pointResult(nil); !reflect.DeepEqual(reply, map[string]bool{"cancelled": true}) {
		t.Fatalf("point was not cancelled: %+v", reply)
	}
	var calls []string
	for _, r := range f.run {
		calls = append(calls, r.Call)
	}
	if !slices.Equal(calls, []string{"collect", "pick", "cancel", "collect", "point.scan", "point", "cancel", "collect", "pick"}) {
		t.Fatalf("pick dispatches: %v", calls)
	}
}

func TestEndingAPlayDiscardsAnUnfinishedSelection(t *testing.T) {
	f := newRepairFixture(t, "draft", guideFixture(t))
	if _, err := f.studio.startPlay(nil); err != nil {
		t.Fatal(err)
	}
	f.start(f.handle())
	if _, err := f.studio.endPlay(nil); err != nil {
		t.Fatal(err)
	}
	f.answer("token_name")
	reply, err := f.studio.pointResult(nil)
	if err != nil || !reflect.DeepEqual(reply, map[string]bool{"cancelled": true}) {
		t.Fatalf("late selection after End play: %v, %v", reply, err)
	}
}

func TestAPointCollectsFirst(t *testing.T) {
	f := newRepairFixture(t, "draft", guideFixture(t))
	f.collect = []Personal{{Kind: "login", Value: "fixture-marked-login", Placeholder: "login-placeholder"}}
	f.start(f.handle())
	if len(f.run) != 3 || f.run[0].Call != "collect" || f.run[1].Call != "point.scan" || f.run[2].Call != "point" ||
		len(f.run[1].Personal) != 1 || f.run[1].Personal[0].Value != f.collect[0].Value {
		t.Fatal("the page did not get the collected login before picking")
	}
}

func TestAHandleHoldsNoLocator(t *testing.T) {
	source := strings.ReplaceAll(guideFixture(t), "Token name", "fixture-marked-login")
	f := newRepairFixture(t, "draft", source)
	f.studio.tools.values = []Personal{{Kind: "login", Value: "fixture-marked-login", Placeholder: "login-placeholder"}}
	handle := f.handle()
	captureprobes.AssertFixtureAbsent(t, "point/handle", handle)
	if f.handle() != handle {
		t.Fatal("the same part received a new handle")
	}
	f.repair()
	if _, err := f.studio.startPoint(pointBody(handle)); err != errPointRecipeChanged {
		t.Fatalf("handle after repair: %v", err)
	}
	if _, err := f.studio.windows.closeSite(nil); err != nil {
		t.Fatal(err)
	}
	f.open("draft")
	if now := f.handle(); now == handle {
		t.Fatal("a reopened draft reused an old handle")
	}
	if _, err := f.studio.startPoint(pointBody(handle)); err != errPointRecipeChanged {
		t.Fatalf("handle after reopening: %v", err)
	}
}

func TestARepairAppliesLive(t *testing.T) {
	f := newRepairFixture(t, "draft", guideFixture(t))
	f.repair()
	if f.window.reloadCount.Load() != 1 || f.window.address != repairAddress || f.window.revision.Load() != 42 ||
		f.window.reloaded.Steps[0].Fill[0].Control.Named != "token_name" {
		t.Fatal("repair did not reload the running recipe on the same document")
	}
	data := readFixtureBytes(t, f.draft)
	got, failures := guide.Parse(data)
	if got == nil || got.Steps[0].Fill[0].Control.Named != "token_name" {
		t.Fatalf("the saved draft did not get the new name: %v", failures)
	}
}

func TestARepairReplacesEachPlaceInItsStep(t *testing.T) {
	recipe := reportRecipe(t, "form")
	step := recipe.Steps[0]
	step.Read["number"] = &guide.Reading{Kind: guide.ReadCount, Control: step.Fill[0].Control}
	recipe.Steps[1].Read["other-name"] = &guide.Reading{Kind: guide.ReadSet, Control: step.Fill[0].Control}
	source, _ := guide.Format(recipe)
	f := newRepairFixture(t, "draft", string(source))
	f.start(f.handle())
	f.answer("token_name")
	reply, err := f.studio.pointResult(nil)
	if err != nil {
		t.Fatal(err)
	}
	wire, _ := json.Marshal(reply)
	for _, job := range []string{"the Name fill", "the name check", "the named check", "the number count"} {
		if !bytes.Contains(wire, []byte(job)) {
			t.Fatalf("result omitted %s", job)
		}
	}
	got := f.window.reloaded.Steps
	for _, key := range []string{"name", "named", "number"} {
		if got[0].Read[key].Control.Named != "token_name" {
			t.Errorf("check %s kept its old locator", key)
		}
	}
	if got[1].Read["other-name"].Control.Label != "Token name" {
		t.Fatal("repair reached another step")
	}
}

func TestARepairReopensOnlyItsStep(t *testing.T) {
	source := string(readFixtureBytes(t, "../../testdata/guide-pages/form.json"))
	for _, token := range []bool{false, true} {
		f := newRepairFixture(t, "draft", source)
		f.work.play = newPlay()
		first, second := f.work.recipe.Steps[0].ID, f.work.recipe.Steps[1].ID
		f.work.play.progress[first], f.work.play.progress[second] = playPassed, playPassed
		repaired, unchanged := first, second
		var handle string
		if token {
			last := len(f.work.recipe.Steps) - 1
			step := f.work.recipe.Steps[last]
			repaired, unchanged = step.ID, first
			f.work.play.progress[step.ID] = playPassed
			handle = reportPart(t, f.show(last, step.Token), "Token field").Point
		} else {
			handle = f.handle()
		}
		f.start(handle)
		f.answer("token_name")
		if _, err := f.studio.pointResult(nil); err != nil {
			t.Fatal(err)
		}
		if f.work.play.progress[repaired] != playRecheck || f.work.play.progress[unchanged] != playPassed {
			t.Fatalf("repair changed play progress: %v", f.work.play.progress)
		}
	}
}

func TestARepairAfterTheRecipeChangedIsRefused(t *testing.T) {
	f := newRepairFixture(t, "draft", guideFixture(t))
	f.start(f.handle())
	modified := strings.Replace(guideFixture(t), "Test token guide", "Updated guide", 1)
	writeFixture(t, f.copy, modified)
	if _, err := f.studio.takeRecipeIn(nil); err != nil {
		t.Fatal(err)
	}
	if _, err := f.studio.pointResult(nil); err != errPointRecipeChanged {
		t.Fatalf("stale pick after Take in: %v", err)
	}
	if string(readFixtureBytes(t, f.draft)) != modified {
		t.Fatal("the stale pick overwrote the taken-in file")
	}
}

func TestAPickFromAReplacedDocumentCannotRepair(t *testing.T) {
	original := guideFixture(t)
	f := newRepairFixture(t, "draft", original)
	f.start(f.handle())
	f.window.revision.Add(1)
	f.answer("token_name")
	reply, err := f.studio.pointResult(nil)
	if err != nil || !reflect.DeepEqual(reply, map[string]bool{"cancelled": true}) ||
		string(readFixtureBytes(t, f.draft)) != original || f.window.reloadCount.Load() != 0 {
		t.Fatalf("old document applied a repair: %v %v", reply, err)
	}
}

func TestARepairThatLeaksIsRefused(t *testing.T) {
	login := Personal{Kind: "login", Value: "fixture-marked-login", Placeholder: "login-placeholder"}
	t.Run("unrelated value retains its old line", func(t *testing.T) {
		original := strings.Replace(string(readFixtureBytes(t, "../../testdata/guide-pages/form.json")),
			"Type the token name and choose the expiry on the page.", login.Value, 1)
		f := newRepairFixture(t, "draft", original)
		f.studio.tools.values = []Personal{login}
		f.start(f.handle())
		f.answer("token_name")
		reply, err := f.studio.pointResult(nil)
		if err != nil {
			t.Fatal(err)
		}
		got := reply.(map[string]any)["findings"].([]Finding)
		line := 1 + strings.Count(strings.Split(original, login.Value)[0], "\n")
		if len(got) != 1 || got[0].Line != line || string(readFixtureBytes(t, f.draft)) != original {
			t.Fatalf("refusal with remapped line: %v, want line %d", got, line)
		}
	})
	t.Run("value learned after pointing", func(t *testing.T) {
		original := guideFixture(t)
		f := newRepairFixture(t, "draft", original)
		f.start(f.handle())
		f.answer(login.Value)
		f.studio.tools.values = []Personal{login}
		reply, err := f.studio.pointResult(nil)
		if err != nil || reply.(map[string]any)["pending"] != true || string(readFixtureBytes(t, f.draft)) != original {
			t.Fatalf("a newly learned value did not refuse the repair and keep selection active: %v %v", reply, err)
		}
	})
}

func TestARepairThatCannotBeSaved(t *testing.T) {
	original := guideFixture(t)
	f := newRepairFixture(t, "draft", original)
	f.start(f.handle())
	f.answer("token_name")
	dir := filepath.Dir(f.draft)
	if err := os.Chmod(dir, 0500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0700) })
	if _, err := f.studio.pointResult(nil); err != errRepairSave ||
		string(readFixtureBytes(t, f.draft)) != original || f.window.reloadCount.Load() != 0 {
		t.Fatalf("failed save changed the draft or running guide: %v", err)
	}
}

func TestAPointNamesItsPart(t *testing.T) {
	f := newRepairFixture(t, "draft", string(readFixtureBytes(t, "../../testdata/guide-pages/form.json")))
	for _, tc := range []struct {
		index     int
		row, name string
		matcher   *guide.Matcher
	}{
		{0, "Name", "Name", f.work.recipe.Steps[0].Fill[0].Control},
		{0, "the element with ID “expires-on”", "the step's check", f.work.recipe.Steps[0].Read["expires"].Control},
		{4, "Token field", "the token field", f.work.recipe.Steps[4].Token},
	} {
		row := reportPart(t, f.show(tc.index, tc.matcher), tc.row)
		if name := f.start(row.Point); name != tc.name {
			t.Errorf("part %s: %q, want %q", tc.row, name, tc.name)
		}
	}
}

func TestARepairsResultShowsNoSessionValue(t *testing.T) {
	f := newRepairFixture(t, "draft", strings.ReplaceAll(guideFixture(t), "Token name", "account-fixture-marked-login"))
	f.studio.tools.values = []Personal{{Kind: "login", Value: "fixture-marked-login", Placeholder: "login-placeholder"}}
	f.start(f.handle())
	f.answer("token_name")
	reply, err := f.studio.pointResult(nil)
	if err != nil {
		t.Fatal(err)
	}
	wire, _ := json.Marshal(reply)
	captureprobes.AssertFixtureAbsent(t, "point/repair-result", string(wire))
	if !bytes.Contains(wire, []byte(`"previous":"(hidden)"`)) {
		t.Fatalf("old locator was not hidden: %s", wire)
	}
}

func TestAPointableRowHidesACompoundValueInItsCondition(t *testing.T) {
	f := newRepairFixture(t, "draft", string(readFixtureBytes(t, "../../testdata/guide-pages/form.json")))
	f.studio.tools.values = []Personal{{Kind: "login", Value: "fixture-marked-login", Placeholder: "login-placeholder"}}
	step := f.work.recipe.Steps[3]
	step.Read["owner"] = &guide.Reading{Kind: guide.ReadSet, Control: &guide.Matcher{CSS: "#owner-fixture-marked-login"}}
	step.Next.When = []*guide.Condition{{Reading: "owner", Op: guide.OpSet}}
	report := f.show(3, step.Next.Control)
	wire, _ := json.Marshal(report)
	captureprobes.AssertFixtureAbsent(t, "point/condition-note", string(wire))
	if !bytes.Contains(wire, []byte("only if (hidden) meets this check")) {
		t.Fatalf("condition did not explain that its locator is hidden: %s", wire)
	}
}

func TestARepairOfAWrittenGuideStartsItsDraft(t *testing.T) {
	source := guideVersion(t, "7")
	f := newRepairFixture(t, "guide", source)
	f.repair()
	base, ok := readBase(readFixtureBytes(t, filepath.Join(filepath.Dir(f.draft), "base.json")))
	if !ok || base.Version == nil || *base.Version != 7 || base.Digest != recipeDigest([]byte(source)) ||
		f.work.view.Kind != "draft" || string(readFixtureBytes(t, f.guide)) != source {
		t.Fatal("the written guide did not become a draft with the original guide as its base")
	}
}

func TestAGuideWithADraftOffersNoPointing(t *testing.T) {
	source := guideFixture(t)
	f := newRepairFixture(t, "guide", source)
	writeFixture(t, f.draft, source)
	if _, err := f.studio.windows.closeSite(nil); err != nil {
		t.Fatal(err)
	}
	f.open("guide")
	row := reportPart(t, f.show(0, f.work.recipe.Steps[0].Fill[0].Control), "Name")
	if row.Point != "" || row.PointAdvice != string(errPointHasDraft) {
		t.Fatalf("written guide offers repair with a draft: %+v", row)
	}
	if _, err := f.studio.startPoint(pointBody("1.2")); err != errPointHasDraft {
		t.Fatalf("written guide with a draft accepted pointing: %v", err)
	}
}

func TestARepairRefusesANameInUse(t *testing.T) {
	original := guideFixture(t)
	f := newRepairFixture(t, "guide", original)
	other := filepath.Join(f.studio.store, "drafts", "other.test", "test-form", "recipe.json")
	writeFixture(t, other, strings.ReplaceAll(original, "guide.test", "other.test"))
	f.start(f.handle())
	f.answer("token_name")
	if _, err := f.studio.pointResult(nil); err != errNameInUse || string(readFixtureBytes(t, f.guide)) != original {
		t.Fatalf("repair with a conflicting name: %v", err)
	}
	if _, err := os.Stat(f.draft); !os.IsNotExist(err) {
		t.Fatal("a conflicting draft was created")
	}
}

func TestARepairRespectsTheSiteLock(t *testing.T) {
	f := newRepairFixture(t, "draft", guideFixture(t))
	end, err := f.studio.windows.beginWrite(f.work)
	if err != nil {
		t.Fatal(err)
	}
	lock, err := f.studio.windows.storeForWrite(f.work)
	end()
	if err != nil {
		t.Fatal(err)
	}
	lock.close()
	other := &workWindows{clone: f.studio.clone, store: f.studio.store}
	held, owner, err := other.lockSite("guide.test", false)
	if held != nil || owner == nil || err != nil {
		t.Fatalf("fixture did not hold the site: %v %v", owner, err)
	}
	first := f.work
	f.studio.windows = &workWindows{clone: f.studio.clone, store: f.studio.store,
		open: f.studio.windows.open, after: f.studio.windows.after}
	t.Cleanup(first.releaseSite)
	f.open("draft")
	if _, err := f.studio.startPoint(pointBody(f.handle())); err != errOpenElsewhere {
		t.Fatalf("pointing bypassed another studio's site lock: %v", err)
	}
}

func TestARepairUpdatesAnUntouchedCopy(t *testing.T) {
	f := newRepairFixture(t, "draft", guideFixture(t))
	if _, err := f.studio.writeRecipeOut(nil); err != nil {
		t.Fatal(err)
	}
	f.repair()
	reply, err := f.studio.takeRecipeIn(nil)
	if err != nil || !reflect.DeepEqual(reply, map[string]bool{"unchanged": true}) ||
		!bytes.Equal(readFixtureBytes(t, f.copy), readFixtureBytes(t, f.draft)) {
		t.Fatalf("Take in no longer agrees with the saved repair: %v %v", reply, err)
	}
}

func TestARepairLeavesAChangedCopy(t *testing.T) {
	source := guideFixture(t)
	f := newRepairFixture(t, "draft", source)
	edited := strings.Replace(source, "Test token guide", "Edited by another program", 1)
	writeFixture(t, f.copy, edited)
	f.repair()
	if !f.work.view.HandoffDiffers || string(readFixtureBytes(t, f.copy)) != edited {
		t.Fatal("the repair overwrote another program's copy or omitted the notice")
	}
}

func TestARepairPutsBackAChangeDuringTheSwap(t *testing.T) {
	clone := t.TempDir()
	path := filepath.Join(clone, "recipe.json")
	writeFixture(t, path, "old")
	dir, err := os.Open(clone)
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	differs := swapRepairCopy(dir, []byte("old"), []byte("repaired"), func(fd int, staged string) error {
		writeFixture(t, filepath.Join(clone, "editor-save"), "another program's change")
		if err := os.Rename(filepath.Join(clone, "editor-save"), path); err != nil {
			return err
		}
		return renameRecipeSwap(fd, staged)
	})
	if !differs || string(readFixtureBytes(t, path)) != "another program's change" {
		t.Fatal("the swap did not restore the intervening edit")
	}
}

func TestARepairKeepsTheLatestSaveDuringRollback(t *testing.T) {
	for _, rename := range []bool{true, false} {
		t.Run(map[bool]string{true: "save by rename", false: "save in place"}[rename], func(t *testing.T) {
			assertLatestRollbackSave(t, rename)
		})
	}
}

func assertLatestRollbackSave(t *testing.T, rename bool) {
	t.Helper()
	clone := t.TempDir()
	path := filepath.Join(clone, "recipe.json")
	writeFixture(t, path, "old")
	dir, err := os.Open(clone)
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	saves := []string{"first editor save", "second editor save"}
	swap := func(fd int, stage string) error {
		if len(saves) != 0 {
			if rename || len(saves) == 2 {
				writeFixture(t, filepath.Join(clone, "editor-save"), saves[0])
				if err := os.Rename(filepath.Join(clone, "editor-save"), path); err != nil {
					return err
				}
			} else {
				writeFixture(t, path, saves[0])
			}
			saves = saves[1:]
		}
		return renameRecipeSwap(fd, stage)
	}
	if !swapRepairCopy(dir, []byte("old"), []byte("repaired"), swap) || len(saves) != 0 ||
		string(readFixtureBytes(t, path)) != "second editor save" {
		t.Fatal("the rollback did not keep the latest editor save")
	}
}
func TestARepairWritesNoNewCopy(t *testing.T) {
	f := newRepairFixture(t, "draft", guideFixture(t))
	git := func(args ...string) []byte {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), "/usr/bin/git", args...)
		cmd.Dir, cmd.Env = f.studio.clone, []string{"HOME=" + t.TempDir(), "PATH=/usr/bin:/bin", "GIT_CONFIG_NOSYSTEM=1"}
		data, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v: %s", args, err, data)
		}
		return data
	}
	git("init", "--template=")
	before := git("status", "--porcelain", "--ignored")
	f.repair()
	if !bytes.Equal(before, git("status", "--porcelain", "--ignored")) || f.work.view.HandoffDiffers {
		t.Fatal("repair wrote into a clone with no work area")
	}
}

func TestWhichRowsOfferPointing(t *testing.T) {
	f := newRepairFixture(t, "draft", string(readFixtureBytes(t, "../../testdata/guide-pages/form.json")))
	recipe := f.work.recipe
	step := recipe.Steps[0]
	personal := []Personal{{Kind: "login", Value: "fixture-missing-login", Placeholder: "login-placeholder"}}
	for _, tc := range []struct {
		name    string
		locator *guide.Matcher
		count   int
		point   bool
	}{
		{"missing", &guide.Matcher{Label: "Name"}, 0, true},
		{"several", &guide.Matcher{Label: "Name"}, 2, true},
		{"found", &guide.Matcher{Label: "Name"}, 1, false},
		{"numbered", &guide.Matcher{CSS: "#account-9876"}, 1, true},
		{"personal", &guide.Matcher{CSS: "#fixture-missing-login"}, 1, true},
		{"shared marker", step.Recognize, 0, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			step.Fill[0].Control = tc.locator
			plan := planPage(recipe, formSeen(), f.work.values, personal, nil)
			report := plan.report(probeReplies(plan.probes, func(p *pageProbe) int {
				if p.Matcher == tc.locator {
					return tc.count
				}
				return 1
			}), personal)
			f.work.offerPoints(report)
			picked := slices.ContainsFunc(report.Parts, func(row pagePart) bool { return row.locator == tc.locator && row.Point != "" })
			if picked != tc.point {
				t.Errorf("offers pointing: %t, want %t", picked, tc.point)
			}
		})
	}
	step.Read["count-only"] = &guide.Reading{Kind: guide.ReadCount, Control: &guide.Matcher{CSS: "#not-found"}}
	step.Read["list-only"] = &guide.Reading{Kind: guide.ReadMatch, App: "repositories", Control: &guide.Matcher{CSS: "#not-found"}}
	recipe.Scrub = &guide.Scrub{Collect: []*guide.Collect{{Kind: "login", Control: &guide.Matcher{CSS: "#not-found"}}}}
	plan := planPage(recipe, formSeen(), f.work.values, personal, nil)
	report := plan.report(probeReplies(plan.probes, func(*pageProbe) int { return 0 }), personal)
	f.work.offerPoints(report)
	for _, row := range report.Parts {
		if row.Name == "the element with ID “not-found”" || row.Name == "Scrub rule 1" {
			if row.Point != "" {
				t.Errorf("offers pointing on %s", row.Name)
			}
		}
	}

	finished := guide.Seen{Place: "page", Supported: true, Current: -1, Steps: map[string]guide.StepSeen{"generate": {Done: true}}}
	plan = planPage(recipe, finished, f.work.values, personal, nil)
	report = plan.report(probeReplies(plan.probes, func(*pageProbe) int { return 0 }), personal)
	f.work.offerPoints(report)
	row := reportPart(t, report, "Generate token")
	if !slices.ContainsFunc(report.Parts, func(p pagePart) bool {
		return slices.Contains(p.Roles, "Next") && p.Point != "" && p.PointAdvice == pointCountAdvice
	}) {
		t.Fatalf("missing advice for the next action counted by its completed step: %+v", row)
	}
}

func TestAPendingPickHidesThePlaysOutlines(t *testing.T) {
	f := newPageFixture(t)
	f.open(t, reportRecipe(t, "form"))
	w, _ := f.studio.windows.currentSite(false)
	f.studio.tools.mu.Lock()
	f.studio.tools.pick = newPick(w, "point")
	f.studio.tools.mu.Unlock()
	f.poll(t)
	call := awaitPage(t, f.calls, "inspect during the pick")
	if call.request.Outline == nil || len(call.request.Outline) != 0 {
		t.Fatalf("inspect would draw outlines during the pick: %+v", call.request.Outline)
	}
}
