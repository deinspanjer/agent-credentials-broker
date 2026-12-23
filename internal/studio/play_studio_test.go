//go:build studio

package studio

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/deinspanjer/agent-credentials-broker/internal/guide"
	"github.com/deinspanjer/agent-credentials-broker/testdata/captureprobes"
)

func playRecipe(ids ...string) *guide.Recipe {
	r := &guide.Recipe{Origin: "https://guide.test"}
	for _, id := range ids {
		r.Steps = append(r.Steps, &guide.Step{ID: id, Label: id, Recognize: &guide.Matcher{Role: "heading", Text: id}})
	}
	return r
}

func playSeen(open, done []string) guide.Seen {
	seen := guide.Seen{Place: "page", Supported: true, Steps: map[string]guide.StepSeen{}}
	for _, id := range open {
		seen.Steps[id] = guide.StepSeen{}
	}
	for _, id := range done {
		seen.Steps[id] = guide.StepSeen{Done: true}
	}
	return seen
}

func checkPlay(t *testing.T, p *playState, r *guide.Recipe, expects int, marks ...string) {
	t.Helper()
	view := p.view(r, r.Steps, nil, nil)
	if view.Expects != expects || !slices.Equal(view.Steps, marks) {
		t.Fatalf("expected step and marks: got %d %v, want %d %v", view.Expects, view.Steps, expects, marks)
	}
}

func TestAPlayStartsAtTheFirstStep(t *testing.T) {
	r := playRecipe("name", "access", "copy")
	checkPlay(t, newPlay(), r, 1, "expected", "", "")
}

func TestAPageInBetween(t *testing.T) {
	r := playRecipe("name", "access")
	for _, place := range []string{"elsewhere", "page"} {
		t.Run(place, func(t *testing.T) {
			p := newPlay()
			seen := playSeen(nil, nil)
			seen.Place = place
			p.walk(r, seen)
			checkPlay(t, p, r, 1, "expected", "")
		})
	}
}

func TestAnInterruptionIsNoFailure(t *testing.T) {
	r := playRecipe("name", "access")
	seen := playSeen(nil, []string{"access"})
	seen.States = []string{"sign-in"}
	for _, unavailable := range []guide.Seen{
		seen,
		{Place: "page", Supported: false, Steps: seen.Steps},
		{Place: "page", Supported: true, Discarded: new(guide.Discard), Steps: seen.Steps},
	} {
		p := newPlay()
		p.walk(r, unavailable)
		checkPlay(t, p, r, 1, "expected", "")
	}
}

func TestAWizardMovesOn(t *testing.T) {
	r := playRecipe("name", "access")
	p := newPlay()
	p.walk(r, playSeen([]string{"name"}, nil))
	p.walk(r, playSeen([]string{"access"}, nil))
	checkPlay(t, p, r, 2, "passed", "expected")
}

func TestAStepWithoutDonePasses(t *testing.T) {
	r := playRecipe("name", "access")
	p := newPlay()
	p.walk(r, playSeen([]string{"name", "access"}, nil))
	checkPlay(t, p, r, 1, "expected", "")
	p.walk(r, playSeen([]string{"access"}, nil))
	checkPlay(t, p, r, 2, "passed", "expected")
}

func TestALaterStepOfAForm(t *testing.T) {
	r := playRecipe("name", "expiry", "access", "copy")
	p := newPlay()
	p.walk(r, playSeen([]string{"copy"}, []string{"name", "expiry"}))
	checkPlay(t, p, r, 4, "passed", "passed", "passedOver", "expected")
}

func TestAnEarlierStepShown(t *testing.T) {
	r := playRecipe("name", "access")
	p := newPlay()
	p.walk(r, playSeen(nil, []string{"name"}))
	p.walk(r, playSeen([]string{"name"}, nil))
	checkPlay(t, p, r, 2, "passed", "expected")
}

func TestARecipeChangeKeepsThePlace(t *testing.T) {
	p := newPlay()
	r := playRecipe("name", "access", "copy")
	p.walk(r, playSeen(nil, []string{"name"}))
	renamed := playRecipe("name", "access", "copy")
	renamed.Steps[0].Label = "New name label"
	p.keep(renamed.Steps)
	checkPlay(t, p, renamed, 2, "passed", "expected", "")
	removed := playRecipe("access", "copy")
	p.keep(removed.Steps)
	checkPlay(t, p, removed, 1, "expected", "")
	p.keep(renamed.Steps)
	checkPlay(t, p, renamed, 1, "expected", "", "")
}

func TestAPlayRechecksChangesToStepBehavior(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func(*guide.Step)
	}{
		{"marker", func(s *guide.Step) { s.Recognize.Text = "New heading" }},
		{"fill", func(s *guide.Step) { s.Fill[0].Control.Label = "New field" }},
		{"reading", func(s *guide.Step) { s.Read["name"].Control.Label = "New field" }},
		{"Done", func(s *guide.Step) { s.Done[0].Not = true }},
		{"next", func(s *guide.Step) { s.Next.Control.Text = "Continue" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := newPlay()
			before, after := reportRecipe(t, "wizard"), reportRecipe(t, "wizard")
			p.walk(before, playSeen(nil, []string{"name"}))
			tc.edit(after.Steps[0])
			p.recheckEdited(before.Steps, after.Steps)
			checkPlay(t, p, after, 1, "expected", "")
			p.walk(after, playSeen([]string{"access"}, nil))
			checkPlay(t, p, after, 1, "expected", "")
			p.walk(after, playSeen(nil, []string{"name"}))
			checkPlay(t, p, after, 2, "passed", "expected")
		})
	}
}

func TestEveryStepPassed(t *testing.T) {
	r := playRecipe("name", "access")
	p := newPlay()
	p.walk(r, playSeen(nil, []string{"name", "access"}))
	checkPlay(t, p, r, 0, "passed", "passed")
}

func TestPlayNeedsASteppingRecipe(t *testing.T) {
	f := newPageFixture(t)
	if result, err := f.studio.startPlay(nil); result != nil || err != errOpenRecipe {
		t.Fatalf("Play with no recipe: %v, %v", result, err)
	}
	f.open(t, playRecipe())
	if result, err := f.studio.startPlay(nil); result != nil || err == nil || err.Error() != "No step of this guide runs yet." {
		t.Fatalf("Play with no runnable steps: %v, %v", result, err)
	}
	if w, _ := f.studio.windows.currentSite(false); w.play != nil {
		t.Fatal("a refusal started a play")
	}
}

func currentPlay(t *testing.T, f *pageFixture) *playView {
	t.Helper()
	result, err := f.studio.windows.describe(nil)
	if err != nil {
		t.Fatal(err)
	}
	if result == nil {
		return nil
	}
	return result.(workView).Play
}

func TestThePlayEnds(t *testing.T) {
	f := newPageFixture(t)
	r := playRecipe("name", "access")
	f.change(func(d *scriptedDocument) { d.seen = playSeen(nil, []string{"name"}) })
	f.open(t, r)
	first, _ := f.studio.windows.currentSite(false)
	start := func() {
		t.Helper()
		if _, err := f.studio.startPlay(nil); err != nil {
			t.Fatal(err)
		}
		if got := currentPlay(t, f); got == nil || got.Expects != 1 || got.Steps[0] != "expected" {
			t.Fatalf("start did not clear earlier progress: %+v", got)
		}
	}
	start()
	f.studio.samplePage(first, f.window)
	if got := currentPlay(t, f); got.Expects != 2 || got.Steps[0] != "passed" {
		t.Fatalf("first step did not pass: %+v", got)
	}
	for _, address := range []string{"https://guide.test/settings", "https://idp.test/sso", "https://guide.test/wizard/2"} {
		f.change(func(d *scriptedDocument) {
			d.address, d.seen = address, guide.Seen{Place: "elsewhere"}
			d.revision++
		})
		f.studio.samplePage(first, f.window)
		if got := currentPlay(t, f); got == nil || got.Expects != 2 || got.Steps[0] != "passed" {
			t.Fatalf("navigation cleared the play: %+v", got)
		}
	}
	start()
	if _, err := f.studio.endPlay(nil); err != nil {
		t.Fatal(err)
	}
	if got := currentPlay(t, f); got != nil {
		t.Fatalf("End play left progress: %+v", got)
	}
	start()
	if _, err := f.studio.windows.closeSite(nil); err != nil {
		t.Fatal(err)
	}
	f.window.closed.Store(false)
	f.open(t, r)
	if got := currentPlay(t, f); got != nil {
		t.Fatalf("the new site picked up the old play: %+v", got)
	}
}

func TestTheExpectedMarkerIsProbedEverywhere(t *testing.T) {
	f := newPageFixture(t)
	r := reportRecipe(t, "wizard")
	f.change(func(d *scriptedDocument) {
		d.address = "https://guide.test/settings"
		d.seen = guide.Seen{Place: "elsewhere"}
	})
	f.open(t, r)
	if _, err := f.studio.startPlay(nil); err != nil {
		t.Fatal(err)
	}
	f.poll(t)
	call := awaitPage(t, f.calls, "inspect of the off-route page")
	seenMarker, seenFill := false, false
	for _, probe := range call.request.Probes {
		seenMarker = seenMarker || probe.Matcher.Text == "Choose a name"
		seenFill = seenFill || probe.Matcher.Label == "Token name"
	}
	if !seenMarker || !seenFill || len(call.request.Outline) != 0 {
		t.Fatalf("expected step was not inspected without outlines: %+v", call.request)
	}
	call.reply(t, 1)
	awaitPage(t, f.changes, "play and page report")
	play := currentPlay(t, f)
	if play == nil || play.Expects != 1 || play.Shown || play.Marker == nil || !play.Marker.OffRoute ||
		play.Marker.Found == nil || *play.Marker.Found != 1 {
		t.Fatalf("off-route marker: %+v", play)
	}
}

func TestPlayUsesTheCanonicalOriginOfAWrittenGuide(t *testing.T) {
	f := newPageFixture(t)
	recipe := reportRecipe(t, "wizard")
	recipe.Origin = "https://guide.test:443"
	raw, err := guide.Format(recipe)
	if err != nil {
		t.Fatal(err)
	}
	file, ok := parseRecipeFile(raw)
	if !ok || len(file.failures) != 0 {
		t.Fatalf("explicit HTTPS port rejected: %+v", file.failures)
	}
	work, outline := file.work("guide", recipe.Name)
	f.change(func(d *scriptedDocument) {
		d.address = "https://guide.test/wizard/1"
		d.seen = playSeen([]string{"name"}, nil)
	})
	if err := f.studio.show(work, outline, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := f.studio.startPlay(nil); err != nil {
		t.Fatal(err)
	}
	f.poll(t)
	inspect := awaitPage(t, f.calls, "a read on the canonical origin")
	if inspect.request.Origin != "https://guide.test" {
		t.Fatalf("inspect used origin %q", inspect.request.Origin)
	}
	inspect.reply(t, 1)
	awaitPage(t, f.changes, "play to observe the wizard page")
	if got := currentPlay(t, f); got == nil || !got.Shown {
		t.Fatalf("play missed the recognized step: %+v", got)
	}
}

func TestAnEarlierIncompleteStepKeepsItsPageReport(t *testing.T) {
	r := playRecipe("Name", "Access")
	p := newPlay()
	source := pageSource{pageDocument{"https://guide.test/form", 1}, r, p}
	ready := playSeen([]string{"Access"}, []string{"Name"})
	ready.Reads, ready.Current = 1, 1
	p.observe(source, ready, nil)
	earlier := playSeen([]string{"Name", "Access"}, nil)
	earlier.Reads, earlier.Current = 2, 0
	p.observe(source, earlier, nil)
	view := p.view(r, r.Steps, &p.read, nil)
	if view.Expects != 2 || view.Shown || view.Line != "The play expects step 2 “Access”. Finish the earlier step on this page first." {
		t.Fatalf("play lost the distinction between expected and current: %+v", view)
	}
	plan := planPage(r, earlier, testValues(), nil, r.Steps[1])
	if got := plan.report(nil, nil); len(got.Parts) != 1 || got.Parts[0].Name != "Name" {
		t.Fatalf("the earlier step's parts are missing: %+v", got)
	}
}

func TestALateInspectDoesNotMixStepsOfTheSamePage(t *testing.T) {
	f := newPageFixture(t)
	r := playRecipe("Name", "Access")
	f.change(func(d *scriptedDocument) {
		d.seen = playSeen([]string{"Name"}, nil)
		d.seen.Reads = 1
	})
	f.open(t, r)
	if _, err := f.studio.startPlay(nil); err != nil {
		t.Fatal(err)
	}
	f.poll(t)
	first := awaitPage(t, f.calls, "inspect of Name")
	f.change(func(d *scriptedDocument) {
		d.seen = playSeen([]string{"Access"}, []string{"Name"})
		d.seen.Reads, d.seen.Current = 2, 1
	})
	first.reply(t, 1)
	next := awaitPage(t, f.calls, "inspect of Access")
	if got := f.view(t); len(got.Parts) != 0 {
		t.Fatalf("old parts are visible alongside the new play step: %+v", got)
	}
	next.reply(t, 1)
	awaitPage(t, f.changes, "report for Access")
	reportPart(t, f.view(t), "Access")
}

func TestPlayNotifiesThePanelOfAnInterruptionWithoutNavigation(t *testing.T) {
	f := newPageFixture(t)
	r := playRecipe("Name")
	r.States = []*guide.State{{ID: "sign-in", Label: "Sign in", Recognize: &guide.Matcher{CSS: "#login"}}}
	f.change(func(d *scriptedDocument) {
		d.seen = guide.Seen{Reads: 1, Place: "page", Current: -1, Supported: true}
	})
	f.open(t, r)
	if _, err := f.studio.startPlay(nil); err != nil {
		t.Fatal(err)
	}
	f.poll(t)
	awaitPage(t, f.calls, "inspect before sign-in").reply(t, 0)
	awaitPage(t, f.changes, "the initial page view")
	f.change(func(d *scriptedDocument) {
		d.seen.Reads++
		d.seen.States = []string{"sign-in"}
	})
	f.poll(t)
	awaitPage(t, f.calls, "inspect of the interruption").reply(t, 2)
	awaitPage(t, f.changes, "the interruption notification")
	if got := f.view(t).Line; got != "This page shows “Sign in”." {
		t.Fatalf("interruption line: %q", got)
	}
	if got := currentPlay(t, f); got == nil || got.Marker != nil {
		t.Fatalf("the play diagnosed a step marker during sign-in: %+v", got)
	}
}

type queuedPlayWindow struct {
	*inspectionWindow
	reads []guide.PlayRead
	track func(bool)
}

func (w *queuedPlayWindow) TrackPlay(playing bool) {
	w.reads = nil
	if w.track != nil {
		w.track(playing)
	}
}
func (w *queuedPlayWindow) Expect(string)                        {}
func (w *queuedPlayWindow) OfferStepRepair(uint64, string, bool) {}

func (w *queuedPlayWindow) TakePlayReads(uint64) []guide.PlayRead {
	reads := w.reads
	w.reads = nil
	return reads
}

func TestPlayLoadsBeforeItStarts(t *testing.T) {
	f := newPageFixture(t)
	window := &queuedPlayWindow{inspectionWindow: f.window}
	f.studio.windows.open = func(Work, func()) Window { return window }
	loads, tracks := 0, 0
	f.window.onOpening = func() bool {
		loads++
		if !f.studio.windows.mu.TryLock() {
			t.Fatal("Play held the work lock while asking the window to load")
		}
		f.studio.windows.mu.Unlock()
		if !f.studio.tools.mu.TryLock() {
			t.Fatal("Play held the tools lock while asking the window to load")
		}
		f.studio.tools.mu.Unlock()
		f.change(func(doc *scriptedDocument) {
			doc.revision = 0
			doc.seen = guide.Seen{Place: "loading"}
		})
		return true
	}
	window.track = func(playing bool) {
		if playing {
			tracks++
			if window.DocumentRevision() != 0 || window.Seen().Place != "loading" {
				t.Error("the play started with a reading from the old document")
			}
		}
	}
	f.open(t, reportRecipe(t, "form"))
	if _, err := f.studio.startPlay(nil); err != nil {
		t.Fatal(err)
	}
	if loads != 1 || tracks != 1 {
		t.Fatalf("Play loaded %d times and started %d times; want one of each", loads, tracks)
	}
	if play := currentPlay(t, f); play.Expects != 1 || play.Steps[0] != playExpected {
		t.Fatalf("the new play didn't expect the first step: %+v", play)
	}
}

func TestPlayAfterTheSiteClosedIsRefused(t *testing.T) {
	f := newPageFixture(t)
	f.open(t, reportRecipe(t, "form"))
	f.window.onOpening = func() bool {
		if _, err := f.studio.windows.closeSite(nil); err != nil {
			t.Fatal(err)
		}
		return true
	}
	if _, err := f.studio.startPlay(nil); err != errPageChanged {
		t.Fatalf("Play after the site closed returned %v, want %v", err, errPageChanged)
	}
}

func TestAnObsoleteReadCannotRestoreARemovedStepsPass(t *testing.T) {
	f := newPageFixture(t)
	window := &queuedPlayWindow{inspectionWindow: f.window}
	f.studio.windows.open = func(Work, func()) Window { return window }
	original := playRecipe("name", "access")
	f.open(t, original)
	if _, err := f.studio.startPlay(nil); err != nil {
		t.Fatal(err)
	}
	current, _ := f.studio.windows.currentSite(false)
	replace := func(recipe *guide.Recipe) {
		f.studio.windows.mu.Lock()
		defer f.studio.windows.mu.Unlock()
		current.replaceRecipe(Work{Recipe: recipe}, &outline{recipeSteps: recipe.Steps}, true)
	}
	replace(playRecipe("access"))
	// The original recipe was still in the host when it accepted this
	// reply, after the studio had already removed the step.
	window.reads = []guide.PlayRead{{Recipe: original, Done: map[string]bool{"name": true}}}
	restored := playRecipe("name", "access")
	restored.Steps[0].Recognize.Text = "Different heading"
	replace(restored)
	if got := currentPlay(t, f); got.Expects != 1 || got.Steps[0] != "expected" {
		t.Fatalf("old read restored progress after removing a step: %+v", got)
	}
}

func TestPlayLines(t *testing.T) {
	r := playRecipe("Name", "Access")
	none, two := 0, 2
	for _, tc := range []struct {
		name, line string
		read       playObservation
		seen       guide.Seen
		found      *int
	}{
		{"between", "The play expects step 1 “Name”.", playObservation{place: "page", between: true}, guide.Seen{}, &none},
		{"ambiguous", "The play expects step 1 “Name”.", playObservation{place: "page", between: true}, guide.Seen{}, &two},
		{"done with no next marker", "The play expects step 2 “Access”. Continue until the next step appears.", playObservation{place: "page", doneHere: true}, playSeen(nil, []string{"Name"}), &none},
		{"done with ambiguous next marker", "The play expects step 2 “Access”.", playObservation{place: "page", doneHere: true}, playSeen(nil, []string{"Name"}), &two},
		{"done with unavailable next marker count", "The play expects step 2 “Access”.", playObservation{place: "page", doneHere: true}, playSeen(nil, []string{"Name"}), nil},
		{"shown", "The play expects step 1 “Name”. This page shows it.", playObservation{place: "page", shown: true}, guide.Seen{}, nil},
		{"complete", "The play has seen every step pass.", playObservation{}, playSeen(nil, []string{"Name", "Access"}), nil},
		{"complete with a skip", "The play reached the end of the guide.", playObservation{}, playSeen(nil, []string{"Access"}), nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := newPlay()
			p.walk(r, tc.seen)
			markers := map[*guide.Step]playMarker{}
			if expected := p.expected(r); expected >= 0 {
				markers[r.Steps[expected]] = playMarker{Found: tc.found}
			}
			if got := p.view(r, r.Steps, &tc.read, markers).Line; got != tc.line {
				t.Fatalf("got %q, want %q", got, tc.line)
			}
		})
	}
}

func TestPassedOverNamesTheMarker(t *testing.T) {
	r := playRecipe("Name", "Access", "Copy")
	const marked = "fixture-private-marker"
	r.Steps[1].Recognize.Text = marked
	personal := []Personal{{Kind: "login", Value: marked, Placeholder: "login-placeholder"}}
	seen := playSeen([]string{"Copy"}, []string{"Name"})
	seen.Current, seen.Document = 2, 1
	p := newPlay()
	p.observe(pageSource{pageDocument{revision: 1}, r, p}, seen, nil)
	plan := planPage(r, seen, testValues(), personal, r.Steps[2])
	probes := probeReplies(plan.probes, func(p *pageProbe) int {
		if p.Matcher.Text == marked {
			return 0
		}
		return 1
	})
	view := p.view(r, r.Steps, &p.read, plan.playMarkers(r, probes, personal, testValues()))
	if len(view.PassedOver) != 1 || view.PassedOver[0].Step != 2 || view.PassedOver[0].Label != "Access" ||
		view.PassedOver[0].LookedFor != "(hidden)" || view.PassedOver[0].Found == nil || *view.PassedOver[0].Found != 0 {
		t.Fatalf("passed-over marker: %+v", view.PassedOver)
	}
	data, err := json.Marshal(view)
	if err != nil {
		t.Fatal(err)
	}
	captureprobes.AssertFixtureAbsent(t, "inspect/play-marker", string(data))
}

func TestAPassedOverStepStaysVisibleOnItsPage(t *testing.T) {
	r := playRecipe("Name", "Access")
	p := newPlay()
	source := pageSource{pageDocument{"https://guide.test/access", 1}, r, p}
	seen := playSeen([]string{"Access"}, nil)
	seen.Reads, seen.Current, seen.Document = 2, 1, 1
	p.observe(source, seen, []guide.PlayRead{
		{Number: 1, Document: 1, Recipe: r, Done: map[string]bool{"Access": false}},
		{Number: 2, Document: 1, Recipe: r, Done: map[string]bool{"Access": false}},
	})
	seen.Reads++
	hidden := playSeen(nil, nil)
	hidden.Reads, hidden.Current, hidden.Document = seen.Reads, -1, seen.Document
	p.observe(source, hidden, nil)
	if view := p.view(r, r.Steps, &p.read, nil); len(view.PassedOver) != 1 {
		t.Fatalf("hiding every marker cleared the explanation on the same document: %+v", view)
	}
	seen.Reads++
	p.observe(source, seen, nil)
	if view := p.view(r, r.Steps, &p.read, nil); len(view.PassedOver) != 1 || view.PassedOver[0].Step != 1 {
		t.Fatalf("a second read hid the passed-over step from the report: %+v", view)
	}
	source.revision++
	seen.Reads++
	seen.Document++
	p.observe(source, seen, nil)
	if view := p.view(r, r.Steps, &p.read, nil); len(view.PassedOver) != 0 || view.Steps[0] != playSkipped {
		t.Fatalf("navigation should keep the outline mark without carrying over the diagnosis: %+v", view)
	}
}

func TestAPassedOverReadSurvivesLoadingOnARetainedDocument(t *testing.T) {
	r := reportRecipe(t, "wizard")
	p := newPlay()
	host := guide.NewHost(r, testValues())
	const documentID = 4
	const address = "https://guide.test/wizard/2"
	host.Navigated(address, documentID)
	host.Loading()
	source := pageSource{pageDocument{address: address}, r, p}
	p.observe(source, host.Seen(), []guide.PlayRead{
		{Number: 1, Document: documentID, Recipe: r, Done: map[string]bool{"access": false}},
	})
	host.Navigated(address, documentID)
	source.revision = 5
	seen := playSeen([]string{"access"}, nil)
	seen.Reads, seen.Current, seen.Document = 2, 1, host.Seen().Document
	p.observe(source, seen, nil)
	view := p.view(r, r.Steps, &p.read, nil)
	if len(view.PassedOver) != 1 || view.PassedOver[0].Step != 1 {
		t.Fatalf("an accepted read during loading lost its marker diagnosis: %+v", view)
	}
}

func TestAnAmbiguousExpectedMarkerIsReportedBesideALaterStep(t *testing.T) {
	r := reportRecipe(t, "wizard")
	r.Steps[0].Recognize.Within = &guide.Matcher{CSS: "form"}
	p := newPlay()
	p.progress["name"] = playRecheck
	source := pageSource{pageDocument{"https://guide.test/wizard/2", 1}, r, p}
	seen := playSeen([]string{"access"}, nil)
	seen.Reads, seen.Current = 1, 1
	p.observe(source, seen, nil)
	plan := planPage(r, seen, testValues(), nil, r.Steps[0])
	probe := plan.byLocator[matcherKey(r.Steps[0].Recognize, false)]
	counts := probeReplies(plan.probes, func(probe *pageProbe) int {
		if probe.Matcher.CSS == "form" {
			return 2
		}
		return 1
	})
	match := counts[probe.ID]
	*match.Ambiguous = true
	view := p.view(r, r.Steps, &p.read, plan.playMarkers(r, counts, nil, testValues()))
	if view.Expects != 1 || view.Marker == nil || !view.Marker.Ambiguous ||
		view.Marker.Scope == nil || *view.Marker.Scope != 2 || !strings.Contains(view.Marker.Advice, "the selector's container") {
		t.Fatalf("the later page hid why the expected marker was ambiguous: %+v", view)
	}
}

func TestAnAmbiguousOuterContainerDoesNotSendTheAuthorOn(t *testing.T) {
	r := reportRecipe(t, "wizard")
	step := r.Steps[0]
	step.Recognize.Within = &guide.Matcher{CSS: "fieldset", Within: &guide.Matcher{CSS: "form"}}
	seen := playSeen(nil, nil)
	seen.Current = -1
	p := newPlay()
	p.observe(pageSource{pageDocument{"https://guide.test/wizard/1", 1}, r, p}, seen, nil)
	plan := planPage(r, seen, testValues(), nil, step)
	counts := probeReplies(plan.probes, func(probe *pageProbe) int {
		if probe.Matcher.CSS == "form" {
			return 2
		}
		return 0
	})
	view := p.view(r, r.Steps, &p.read, plan.playMarkers(r, counts, nil, testValues()))
	if strings.Contains(view.Line, "Go on") || view.Marker == nil || !view.Marker.Ambiguous ||
		view.Marker.Found == nil || *view.Marker.Found != 0 || !strings.Contains(view.Marker.Advice, "narrow its container") {
		t.Fatalf("ambiguous outer container was treated as a page between steps: %+v", view)
	}
}

func TestThePlayUsesTheGuidesStepNumbersInAPartialDraft(t *testing.T) {
	r := reportRecipe(t, "wizard")
	outline := append(playRecipe("unfinished").Steps, r.Steps...)
	p := newPlay()
	p.walk(r, playSeen(nil, []string{"name"}))
	seen := playSeen([]string{"name"}, nil)
	seen.Reads, seen.Current = 1, 0
	p.observe(pageSource{pageDocument{"https://guide.test/wizard/1", 1}, r, p}, seen, nil)
	view := p.view(r, outline, &p.read, nil)
	if !strings.Contains(view.Line, "expects step 3 “Choose access”") ||
		view.Earlier != "Step 2 no longer passes on this page." || view.Steps[2] != playExpected {
		t.Fatalf("page copy did not use the recipe's step numbers: %+v", view)
	}
	p = newPlay()
	seen = playSeen([]string{"access"}, nil)
	seen.Reads, seen.Document, seen.Current = 1, 1, 1
	p.observe(pageSource{pageDocument{"https://guide.test/wizard/2", 1}, r, p}, seen, nil)
	view = p.view(r, outline, &p.read, nil)
	if len(view.PassedOver) != 1 || view.PassedOver[0].Step != 2 || view.Steps[1] != playSkipped {
		t.Fatalf("skipped step does not match the outline: %+v", view)
	}
}
