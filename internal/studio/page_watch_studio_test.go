//go:build studio

package studio

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/deinspanjer/agent-credentials-broker/internal/guide"
	"github.com/deinspanjer/agent-credentials-broker/testdata/captureprobes"
)

func TestALoadToAnotherSiteIsStillLoading(t *testing.T) {
	f := newPageFixture(t)
	f.open(t, reportRecipe(t, "form"))
	f.change(func(doc *scriptedDocument) {
		doc.address, doc.revision = "https://idp.test/sign-in", 0
		doc.seen = guide.Seen{Place: "loading"}
	})
	if got := f.view(t); got.State != "loading" || got.Line != pageLoading {
		t.Fatalf("a provisional address was treated as the active page: %+v", got)
	}
	f.change(func(doc *scriptedDocument) {
		doc.revision = 2
		doc.seen.Place = "outside"
	})
	if got := f.view(t); got.State != "outside" || got.Line != pageOutside {
		t.Fatalf("the active identity provider page was not reported: %+v", got)
	}
	f.change(func(doc *scriptedDocument) {
		doc.address, doc.revision = "", 0
		doc.seen = guide.Seen{Place: "noDocument"}
	})
	if got := f.view(t); got.Line != pageNotLoaded {
		t.Fatalf("a failed first load was not reported: %+v", got)
	}
}

func TestASignInAtTheOpeningAddress(t *testing.T) {
	r := reportRecipe(t, "form")
	p := newPlay()
	source := pageSource{pageDocument: pageDocument{address: r.Open, revision: 1}, recipe: r, play: p}
	p.observe(source, guide.Seen{Place: "page", Supported: true, Current: -1, UnseenOpening: true}, nil)
	found := 0
	view := p.view(r, r.Steps, &p.read, map[*guide.Step]playMarker{
		r.Steps[0]: {Found: &found},
	})
	if view.Expects != 1 || !view.UnseenOpening || view.Marker == nil {
		t.Fatalf("the same-address sign-in did not preserve the expected step and its advice: %+v", view)
	}
}

type scriptedDocument struct {
	pageDocument
	seen guide.Seen
}

type inspectionWindow struct {
	fakeWindow
	document atomic.Pointer[scriptedDocument]
}

func (w *inspectionWindow) Seen() guide.Seen         { return w.document.Load().seen }
func (w *inspectionWindow) Address() string          { return w.document.Load().address }
func (w *inspectionWindow) DocumentRevision() uint64 { return w.document.Load().revision }

type inspectionCall struct {
	request inspectRequest
	finish  func([]byte, bool)
}

type pageFixture struct {
	studio  library
	window  *inspectionWindow
	ticks   chan chan time.Time
	calls   chan inspectionCall
	changes chan struct{}
}

func newPageFixture(t *testing.T) *pageFixture {
	t.Helper()
	clone, store := makeClone(t), filepath.Join(t.TempDir(), "store")
	t.Setenv("GUIDE_STUDIO_STATE", store)
	f := &pageFixture{
		window: new(inspectionWindow), ticks: make(chan chan time.Time, 4),
		calls: make(chan inspectionCall, 10), changes: make(chan struct{}, 10),
	}
	f.window.document.Store(&scriptedDocument{pageDocument{address: "https://guide.test/tokens/new", revision: 1}, formSeen()})
	f.window.run = func(data []byte, finish func([]byte, bool)) {
		var request inspectRequest
		if err := json.Unmarshal(data, &request); err != nil {
			t.Error(err)
			finish(nil, false)
			return
		}
		f.calls <- inspectionCall{request, finish}
	}
	f.window.onPanelChange = func() { f.changes <- struct{}{} }
	f.studio = library{clone: clone, store: store, tools: &pageTools{next: map[string]int{}}, windows: &workWindows{
		open: func(Work, func()) Window { return f.window }, clone: clone, store: store,
		after: func(delay time.Duration) <-chan time.Time {
			if delay != 500*time.Millisecond {
				return time.After(delay)
			}
			tick := make(chan time.Time, 1)
			f.ticks <- tick
			return tick
		},
	}}
	t.Cleanup(func() {
		if _, err := f.studio.windows.closeSite(nil); err != nil {
			t.Error(err)
		}
	})
	return f
}

func awaitPage[T any](t *testing.T, ch <-chan T, what string) T {
	t.Helper()
	select {
	case value := <-ch:
		return value
	case <-time.After(3 * time.Second):
		t.Fatalf("waiting for %s", what)
		var zero T
		return zero
	}
}

func (f *pageFixture) open(t *testing.T, r *guide.Recipe) {
	t.Helper()
	if err := f.studio.show(Work{Kind: "draft", Site: "guide.test", Name: r.Name, Recipe: r, Values: testValues()}, &outline{Name: r.Name}, nil); err != nil {
		t.Fatal(err)
	}
}

func (f *pageFixture) poll(t *testing.T) {
	t.Helper()
	awaitPage(t, f.ticks, "page watch clock") <- time.Now()
}

func (f *pageFixture) change(change func(*scriptedDocument)) {
	next := *f.window.document.Load()
	change(&next)
	f.window.document.Store(&next)
}

func (f *pageFixture) view(t *testing.T) *pageReport {
	t.Helper()
	result, err := f.studio.describe(nil)
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	var work pageView
	if err := json.Unmarshal(data, &work); err != nil {
		t.Fatal(err)
	}
	return work.Page
}

func (c inspectionCall) reply(t *testing.T, total int) {
	t.Helper()
	data, err := json.Marshal(struct {
		Page   string                `json:"page"`
		Probes map[string]probeReply `json:"probes"`
	}{"ok", probeReplies(c.request.Probes, func(*pageProbe) int { return total })})
	if err != nil {
		t.Fatal(err)
	}
	c.finish(data, true)
}

func TestANewReadInspectsOnce(t *testing.T) {
	f := newPageFixture(t)
	f.open(t, reportRecipe(t, "form"))
	f.poll(t)
	first := awaitPage(t, f.calls, "initial inspect")
	if first.request.Call != "inspect" {
		t.Fatalf("page call: %s", first.request.Call)
	}
	first.reply(t, 1)
	awaitPage(t, f.changes, "first panel change")
	reportPart(t, f.view(t), "Name")
	f.change(func(d *scriptedDocument) { d.seen.Reads++ })
	f.poll(t)
	awaitPage(t, f.calls, "inspect of new read").reply(t, 1)
	f.change(func(d *scriptedDocument) { d.seen.Reads++ })
	f.poll(t)
	awaitPage(t, f.calls, "inspect after unchanged report")
	if len(f.changes) != 0 {
		t.Fatal("an unchanged report notified the panel")
	}
}

func TestARepairableFillStopFollowsTheNamedFieldAndClearsOnRetry(t *testing.T) {
	f := newPageFixture(t)
	recipe := reportRecipe(t, "form")
	step := recipe.Steps[0]
	f.change(func(d *scriptedDocument) {
		d.seen.FillStop = &guide.FillStop{Step: step.ID, Field: step.Fill[1].Field, Reason: guide.FillStopOption, Option: "7 days"}
	})
	f.open(t, recipe)
	f.poll(t)
	awaitPage(t, f.calls, "inspect after the fill stopped").reply(t, 1)
	awaitPage(t, f.changes, "fill stop in the panel")
	report := f.view(t)
	if reportPart(t, report, "Expiry").Point == "" || reportPart(t, report, "Name").Point != "" {
		t.Fatal("the fill stop did not offer selection for Expiry alone")
	}

	// Starting a retry can clear the stop before the guide reads the page again.
	f.change(func(d *scriptedDocument) { d.seen.FillStop = nil })
	f.poll(t)
	awaitPage(t, f.calls, "inspect after the stop cleared").reply(t, 1)
	awaitPage(t, f.changes, "the panel cleared the fill stop")
	if reportPart(t, f.view(t), "Expiry").Point != "" {
		t.Fatal("a cleared stop still offers to repair Expiry")
	}
}

func TestOneInspectAtATime(t *testing.T) {
	f := newPageFixture(t)
	f.open(t, reportRecipe(t, "form"))
	f.poll(t)
	first := awaitPage(t, f.calls, "initial inspect")
	f.change(func(d *scriptedDocument) { d.seen.Reads++ })
	f.poll(t)
	f.poll(t)
	if len(f.calls) != 0 {
		t.Fatal("a new inspect started while the first reply was outstanding")
	}
	first.reply(t, 1)
	awaitPage(t, f.calls, "inspect of queued read")
}

func TestALostInspectIsForgotten(t *testing.T) {
	for _, change := range []struct {
		name  string
		apply func(*scriptedDocument)
	}{
		{"same address, new revision", func(d *scriptedDocument) { d.revision++ }},
		{"new address", func(d *scriptedDocument) { d.address += "?new=1" }},
	} {
		t.Run(change.name, func(t *testing.T) {
			f := newPageFixture(t)
			f.open(t, reportRecipe(t, "form"))
			f.poll(t)
			first := awaitPage(t, f.calls, "initial inspect")
			f.change(change.apply)
			f.poll(t)
			second := awaitPage(t, f.calls, "inspect after navigation without the first reply")
			first.reply(t, 0)
			second.reply(t, 1)
			awaitPage(t, f.changes, "new page report")
			part := reportPart(t, f.view(t), "Name")
			if *part.Found != 1 || len(f.changes) != 0 {
				t.Fatalf("old counts reached the new page: %+v", part)
			}
		})
	}
}

func TestNoInspectWithoutSteps(t *testing.T) {
	t.Run("no runnable step", func(t *testing.T) {
		f := newPageFixture(t)
		r := reportRecipe(t, "form")
		r.Steps = nil
		f.open(t, r)
		if f.view(t) != nil || len(f.calls) != 0 {
			t.Fatal("empty recipe inspected the page")
		}
	})
	t.Run("outside origin", func(t *testing.T) {
		f := newPageFixture(t)
		f.change(func(d *scriptedDocument) { d.address = "https://login.example.test/" })
		f.open(t, reportRecipe(t, "form"))
		f.poll(t)
		clock := awaitPage(t, f.ticks, "watch repeating after outside page")
		clock <- time.Now()
		if len(f.calls) != 0 || f.view(t).Line != pageOutside {
			t.Fatal("a page outside the origin was inspected")
		}
	})
}

func TestThePageWatchEndsWithTheWork(t *testing.T) {
	f := newPageFixture(t)
	f.open(t, reportRecipe(t, "form"))
	f.poll(t)
	lost := awaitPage(t, f.calls, "outstanding inspect")
	clock := awaitPage(t, f.ticks, "next clock tick")
	work, _ := f.studio.windows.currentSite(false)
	if _, err := f.studio.windows.closeSite(nil); err != nil {
		t.Fatal(err)
	}
	select {
	case <-work.watchDone:
	default:
		t.Fatal("page watch survived closure")
	}
	clock <- time.Now()
	lost.reply(t, 1)
	if len(f.calls) != 0 || len(f.changes) != 0 {
		t.Fatal("closed work received an inspect or panel update")
	}
}

func TestANavigationReleasesAnUnansweredCollect(t *testing.T) {
	f := newPageFixture(t)
	f.open(t, reportRecipe(t, "form"))
	ended := make(chan error, 1)
	go func() {
		_, err := f.studio.collect(nil)
		ended <- err
	}()
	collect := awaitPage(t, f.calls, "collect request that never answers")
	if collect.request.Call != "collect" {
		t.Fatalf("expected collect, got %s", collect.request.Call)
	}
	defer collect.finish(nil, false)
	f.change(func(doc *scriptedDocument) {
		doc.address += "?later=1"
		doc.revision++
		doc.seen.Reads++
	})
	if err := awaitPage(t, ended, "collect to finish after navigation"); err != nil {
		t.Fatal(err)
	}
	f.poll(t)
	call := awaitPage(t, f.calls, "inspect after the dropped collection")
	if call.request.Call != "inspect" || !strings.HasSuffix(call.request.Address, "?later=1") {
		t.Fatalf("inspect did not follow navigation: %+v", call.request)
	}
}

func TestATakenInRecipeInspectsAgain(t *testing.T) {
	f := newPageFixture(t)
	f.open(t, reportRecipe(t, "form"))
	f.poll(t)
	awaitPage(t, f.calls, "inspect before take-in").reply(t, 1)
	awaitPage(t, f.changes, "initial panel change")
	r := reportRecipe(t, "form")
	data, err := guide.Format(r)
	if err != nil {
		t.Fatal(err)
	}
	draftDir := filepath.Join(f.studio.store, "drafts", "guide.test", r.Name)
	if err := os.MkdirAll(draftDir, 0700); err != nil {
		t.Fatal(err)
	}
	writeFixture(t, filepath.Join(draftDir, "recipe.json"), string(data))
	handoff := filepath.Join(f.studio.clone, recipeHandoffPath("guide.test", r.Name))
	if err := os.MkdirAll(filepath.Dir(handoff), 0700); err != nil {
		t.Fatal(err)
	}
	writeFixture(t, handoff, strings.ReplaceAll(string(data), `"Token name"`, `"Token title"`))
	if result, err := f.studio.takeRecipeIn(nil); err != nil {
		t.Fatal(err)
	} else if _, ok := result.(workView); !ok {
		t.Fatalf("take-in returned %+v", result)
	}
	f.poll(t)
	got := awaitPage(t, f.calls, "inspect after taking in").request
	for _, probe := range got.Probes {
		if probe.Matcher.Label == "Token title" {
			return
		}
	}
	t.Fatal("the new locator did not reach inspect")
}

func TestAnUnknownReadingKeyDoesNotReachThePanel(t *testing.T) {
	f := newPageFixture(t)
	const marked = "fixture-marked-login"
	f.studio.tools.values = []Personal{{Kind: "login", Value: marked, Placeholder: "login-placeholder"}}
	r := reportRecipe(t, "form")
	host := guide.NewHost(r, testValues())
	host.Navigated("https://guide.test/tokens/new", 1)
	read := host.Tick().Call
	host.Result(read.Seq, []byte(`{"page":"ok","lang":"en","states":[],"steps":{"name-expiry":{"`+marked+`":true}}}`), true)
	f.change(func(d *scriptedDocument) { d.seen = host.Seen() })
	f.open(t, r)
	f.poll(t)
	awaitPage(t, f.calls, "inspect of discarded read").reply(t, 0)
	awaitPage(t, f.changes, "discarded page report")
	result := f.view(t)
	if !result.Discarded || !strings.HasSuffix(result.Line, "The page reported a check that step 1 does not define.") {
		t.Fatalf("discarded page report: %+v", result)
	}
	data, _ := json.Marshal(result)
	captureprobes.AssertFixtureAbsent(t, "inspect/panel-discard", string(data))
}

func TestAnInvalidInspectLeavesPartsWithoutCounts(t *testing.T) {
	f := newPageFixture(t)
	f.open(t, reportRecipe(t, "form"))
	f.poll(t)
	call := awaitPage(t, f.calls, "inspect to reject")
	call.finish([]byte(`{"page":"ok","probes":{},"extra":true}`), true)
	awaitPage(t, f.changes, "unreadable page notice")
	got := f.view(t)
	part := reportPart(t, got, "Name")
	if got.Notice != pageUnread || got.Discarded || part.Found != nil || part.Verdict != "ok" ||
		!strings.Contains(part.Read, "the value that the guide wants") {
		t.Fatalf("an invalid inspect affected a guide verdict: %+v", got)
	}
}
