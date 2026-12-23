//go:build studio

package studio

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/deinspanjer/agent-credentials-broker/internal/guide"
)

func markerFixture(t *testing.T, kind string, edit func(*guide.Recipe)) *repairFixture {
	t.Helper()
	recipe := reportRecipe(t, "form")
	if edit != nil {
		edit(recipe)
	}
	data, err := guide.Format(recipe)
	if err != nil {
		t.Fatal(err)
	}
	f := newRepairFixture(t, kind, string(data))
	if _, err := f.studio.startPlay(nil); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *repairFixture) playPage(current int, open, done []string, counts ...int) *playView {
	f.t.Helper()
	w := f.work
	doc := pageDocument{w.window.Address(), w.window.DocumentRevision()}
	source := pageSource{doc, w.recipe, w.play}
	seen := playSeen(open, done)
	seen.Reads, seen.Document, seen.Current = w.play.read.reads+1, doc.revision, current
	if doc.address == "https://guide.test/off-route" {
		seen.Place = "elsewhere"
	}
	w.play.observe(source, seen, nil)
	plan := planPage(w.recipe, seen, w.values, nil, nil)
	probes := probeReplies(plan.probes, func(probe *pageProbe) int {
		i := slices.IndexFunc(w.recipe.Steps, func(step *guide.Step) bool {
			return matcherKey(probe.Matcher, false) == matcherKey(step.Recognize, false)
		})
		if i >= 0 && i < len(counts) {
			return counts[i]
		}
		return 1
	})
	f.studio.publishPage(w, source, plan.report(probes, nil), plan.playMarkers(w.recipe, probes, nil, w.values), nil)
	view, err := f.studio.windows.describe(nil)
	if err != nil {
		f.t.Fatal(err)
	}
	return view.(workView).Play
}

func markerPoint(t *testing.T, marker *playMarker) string {
	t.Helper()
	if marker == nil {
		return ""
	}
	return marker.Point
}

func (f *repairFixture) takeEdit(edit func(*guide.Recipe)) {
	f.t.Helper()
	recipe, failures := guide.Parse(readFixtureBytes(f.t, f.draft))
	if len(failures) != 0 {
		f.t.Fatal(failures)
	}
	edit(recipe)
	data, err := guide.Format(recipe)
	if err != nil {
		f.t.Fatal(err)
	}
	writeFixture(f.t, f.copy, string(data))
	if _, err := f.studio.takeRecipeIn(nil); err != nil {
		f.t.Fatal(err)
	}
}

func TestTheExpectedMarkerOffersPointing(t *testing.T) {
	for _, tc := range []struct {
		name    string
		current int
		done    []string
		count   int
		want    bool
	}{
		{"between", -1, nil, 0, true},
		{"ambiguous", -1, nil, 2, true},
		{"after a finished step", -1, []string{"name-expiry"}, 0, true},
		{"not while an earlier step is unfinished", 0, nil, 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := markerFixture(t, "draft", nil)
			var open []string
			if tc.current == 0 {
				f.playPage(-1, nil, []string{"name-expiry"}, 1, 0)
				open = []string{"name-expiry"}
			}
			counts := []int{tc.count, tc.count}
			if len(tc.done) > 0 || tc.current == 0 {
				counts[0] = 1
			}
			view := f.playPage(tc.current, open, tc.done, counts...)
			if got := markerPoint(t, view.Marker) != ""; got != tc.want {
				t.Fatalf("pointing offered: %t, want %t; view %+v", got, tc.want, view)
			}
			if len(tc.done) > 0 && !strings.Contains(view.Line, "Continue until the next step appears.") {
				t.Fatalf("missing continuation: %s", view.Line)
			}
		})
	}
	t.Run("Take in broke a passed step now earlier than the shown step", func(t *testing.T) {
		f := markerFixture(t, "draft", nil)
		f.playPage(1, []string{"repository-access"}, []string{"name-expiry"}, 1, 1)
		f.takeEdit(func(recipe *guide.Recipe) { recipe.Steps[0].Recognize.Text = "Different heading" })
		view := f.playPage(1, []string{"repository-access"}, nil, 0, 1)
		if view.Expects != 1 || view.Shown || markerPoint(t, view.Marker) == "" {
			t.Fatalf("the edited step is not offered: %+v", view)
		}
	})
}

func TestNoMarkerPointingOffTheRoutes(t *testing.T) {
	f := markerFixture(t, "draft", nil)
	handle := markerPoint(t, f.playPage(-1, nil, nil, 0).Marker)
	f.window.address = "https://guide.test/off-route"
	f.window.revision.Add(1)
	view := f.playPage(-1, nil, nil, 1)
	if view.Marker == nil || !view.Marker.OffRoute || markerPoint(t, view.Marker) != "" ||
		!strings.HasPrefix(view.Marker.Advice, "If you expected this step here, check the guide's routes") {
		t.Fatalf("off-route marker: %+v", view.Marker)
	}
	if _, err := f.studio.startPoint(pointBody(handle)); err == nil {
		t.Fatal("the earlier handle started a pick off the routes")
	}
}

func TestAFormThatBecameReservedCannotBeSelectedByTestID(t *testing.T) {
	f := markerFixture(t, "draft", func(recipe *guide.Recipe) {
		recipe.Steps[1].Recognize = &guide.Matcher{CSS: `form[action="/settings/reserved"]`}
	})
	original := string(readFixtureBytes(t, f.draft))
	f.start(markerPoint(t, f.playPage(-1, nil, nil, 0).Marker))
	f.click([]byte(`{"page":"ok","element":{"kind":"other","role":"form","name":"","hidden":[]},"candidates":[
		{"shape":"form","matcher":{"css":"form[action=\"/settings/reserved\"]"},"count":1,"ambiguous":false,"target":true},
		{"shape":"testId","matcher":{"css":"[data-testid=\"form-target\"]"},"count":1,"ambiguous":false,"target":true}]}`), true)
	reply, err := f.studio.pointResult(nil)
	retry, _ := reply.(map[string]any)
	if err != nil || retry["pending"] != true || string(readFixtureBytes(t, f.draft)) != original {
		t.Fatalf("a reserved form was not refused without ending selection: %v %v", reply, err)
	}
}

func TestNoMarkerPointingOnAGuideWithADraft(t *testing.T) {
	f := markerFixture(t, "guide", nil)
	f.work.guideHasDraft = true
	views := []*playView{
		f.playPage(-1, nil, nil, 0),
		f.playPage(1, []string{"repository-access"}, nil, 0, 1),
	}
	if views[0].Marker == nil || len(views[1].PassedOver) != 1 {
		t.Fatal("missing the marker diagnostics")
	}
	for _, marker := range []*playMarker{views[0].Marker, &views[1].PassedOver[0]} {
		if markerPoint(t, marker) != "" || !strings.Contains(marker.Advice, "open the draft") {
			t.Fatalf("guide with a draft: %+v", marker)
		}
	}
}

func TestAStepPassedOverOffersPointing(t *testing.T) {
	f := markerFixture(t, "draft", nil)
	view := f.playPage(2, []string{"permissions"}, nil, 0, 0, 1)
	if len(view.PassedOver) != 2 || markerPoint(t, &view.PassedOver[0]) == "" ||
		markerPoint(t, &view.PassedOver[1]) == "" {
		t.Fatalf("could not point at both markers: %+v", view.PassedOver)
	}
}

func TestAnIncompletePartStillReservesItsMarker(t *testing.T) {
	for _, state := range []bool{false, true} {
		name, reason := "step", "Step 2 “Repository access” already uses this selector."
		if state {
			name, reason = "interruption", "The interruption “Sign in” uses it."
		}
		t.Run(name, func(t *testing.T) {
			field := &guide.Matcher{Named: "reserved_name"}
			f := markerFixture(t, "draft", func(recipe *guide.Recipe) {
				recipe.Steps[0].Recognize = recipe.Steps[0].Fill[0].Control
				if state {
					recipe.States[0].Recognize, recipe.States[0].ByHand = field, ""
				} else {
					recipe.Steps[1].Recognize, recipe.Steps[1].ByHand = field, ""
				}
			})
			view := f.playPage(-1, nil, nil, 0)
			f.start(markerPoint(t, view.Marker))
			f.click([]byte(`{"page":"ok","element":{"kind":"text","role":"textbox","name":"Token name","hidden":[]},"candidates":[
				{"shape":"field","matcher":{"named":"reserved_name"},"count":1,"ambiguous":false,"target":true},
				{"shape":"field","matcher":{"named":"token_name"},"count":1,"ambiguous":false,"target":true}]}`), true)
			reply, err := f.studio.pointResult(nil)
			if err != nil {
				t.Fatal(err)
			}
			wire, _ := json.Marshal(reply)
			file, ok := parseRecipeFile(readFixtureBytes(t, f.draft))
			if !ok || file.recipe.Steps[0].Recognize.Named != "token_name" || !strings.Contains(string(wire), reason) {
				t.Fatalf("the incomplete %s did not reserve its marker: %s", name, wire)
			}
		})
	}
}

func TestAMarkerThatIsAFieldIsRepairedAsAField(t *testing.T) {
	for _, passedOver := range []bool{false, true} {
		name := "expected"
		if passedOver {
			name = "passed over"
		}
		t.Run(name, func(t *testing.T) {
			f := markerFixture(t, "draft", func(recipe *guide.Recipe) {
				recipe.Steps[0].Recognize = recipe.Steps[0].Fill[0].Control
			})
			view := f.playPage(-1, nil, nil, 0)
			marker := view.Marker
			if passedOver {
				view = f.playPage(1, []string{"repository-access"}, nil, 0, 1)
				marker = &view.PassedOver[0]
			}
			handle := markerPoint(t, marker)
			if handle == "" || !strings.Contains(marker.Advice, "select Name") {
				t.Fatalf("the shared marker is not offered as a field: %+v", marker)
			}
			f.start(handle)
			var jobs []string
			for _, job := range f.run[len(f.run)-1].Jobs {
				jobs = append(jobs, string(job))
			}
			if !slices.Equal(jobs, []string{"text", "set", "read", "marker"}) {
				t.Fatalf("the pick did not carry all jobs: %v", jobs)
			}
			f.click([]byte(`{"page":"ok","refused":"text"}`), true)
			reply, err := f.studio.pointResult(nil)
			if err != nil || reply.(map[string]any)["pending"] != true || reply.(map[string]any)["unusable"] != "That is not a text field." {
				t.Fatalf("a heading was not refused: %v, %v", reply, err)
			}
			f.answer("token_name")
			if _, err := f.studio.pointResult(nil); err != nil {
				t.Fatal(err)
			}
			recipe, _ := guide.Parse(readFixtureBytes(t, f.draft))
			step := recipe.Steps[0]
			if step.Recognize.Named != "token_name" || step.Fill[0].Control.Named != "token_name" ||
				step.Read["name"].Control.Named != "token_name" || step.Read["named"].Control.Named != "token_name" {
				t.Fatal("the marker, fill and readings did not all move to the field")
			}
		})
	}
}

func TestARepairedMarkerIsExpectedAgain(t *testing.T) {
	f := markerFixture(t, "draft", nil)
	view := f.playPage(3, []string{"generate"}, []string{"permissions"}, 0, 0, 1, 1)
	f.start(markerPoint(t, &view.PassedOver[0]))
	f.answer("token_name")
	if _, err := f.studio.pointResult(nil); err != nil {
		t.Fatal(err)
	}
	view = f.playPage(0, []string{"name-expiry", "generate"}, []string{"permissions"}, 1, 0, 1, 1)
	if !view.Shown || view.Expects != 1 || view.Steps[2] != "passed" || len(view.PassedOver) != 1 ||
		view.PassedOver[0].Step != 2 || markerPoint(t, &view.PassedOver[0]) == "" {
		t.Fatalf("repair did not retain progress or the other marker: %+v", view)
	}
	stale := markerPoint(t, &view.PassedOver[0])
	f.window.revision.Add(1)
	view = f.playPage(0, []string{"name-expiry", "generate"}, []string{"permissions"}, 1, 0, 1, 1)
	if len(view.PassedOver) != 0 {
		t.Fatalf("new document kept old markers: %+v", view.PassedOver)
	}
	if _, err := f.studio.startPoint(pointBody(stale)); err == nil {
		t.Fatal("the old document's passed-over marker could still start a pick")
	}
}

func TestATakeInKeepsTheStepsPassedOver(t *testing.T) {
	for _, tc := range []struct {
		name       string
		edit       func(*guide.Recipe)
		recognized bool
		want       bool
	}{
		{"other step edited", func(r *guide.Recipe) { r.Steps[1].Label = "Access" }, false, true},
		{"marker still broken", func(r *guide.Recipe) { r.Steps[0].Recognize.Text = "Still missing" }, false, true},
		{"step removed", func(r *guide.Recipe) { r.Steps = r.Steps[1:] }, false, false},
		{"marker found", func(r *guide.Recipe) { r.Steps[0].Recognize = &guide.Matcher{Named: "token_name"} }, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := markerFixture(t, "draft", nil)
			f.playPage(1, []string{"repository-access"}, nil, 0, 1)
			f.takeEdit(tc.edit)
			index := slices.IndexFunc(f.work.recipe.Steps, func(step *guide.Step) bool { return step.ID == "repository-access" })
			open, counts := []string{"repository-access"}, []int{0, 1}
			if tc.recognized {
				open, counts = append(open, "name-expiry"), []int{1, 1}
				index = 0
			}
			view := f.playPage(index, open, nil, counts...)
			if got := len(view.PassedOver) != 0; got != tc.want {
				t.Fatalf("passed-over marker visible: %t, want %t (%+v)", got, tc.want, view)
			}
			if tc.want && markerPoint(t, &view.PassedOver[0]) == "" {
				t.Fatalf("could not point at the carried marker: %+v", view.PassedOver[0])
			}
		})
	}
}

func TestMarkerDemoRecipePassesTheCheck(t *testing.T) {
	data := readFixtureBytes(t, "../../testdata/studio-demo/demo-repair.json")
	view := workView{Site: "github.com", Kind: "draft", outline: &outline{Name: "demo-repair"}}
	file, refusal, err := checkHandoffRecipe(view, data, nil, locatorField)
	if err != nil || refusal != nil {
		t.Fatalf("Take in rejected the demo recipe: %v, %v", refusal, err)
	}
	work, _ := file.work("draft", "demo-repair")
	if len(work.failures) != 0 || len(work.Recipe.Steps) != 3 || len(work.Recipe.States) != 1 ||
		work.Recipe.Open != "https://github.com/settings/personal-access-tokens/new" {
		t.Fatalf("the form and sign-in state must run without recipe failures: %+v", work.failures)
	}
	for _, step := range work.Recipe.Steps {
		if step.Next != nil || step.Token != nil {
			t.Fatal("the demo recipe must stop at the unsubmitted form")
		}
	}
}
