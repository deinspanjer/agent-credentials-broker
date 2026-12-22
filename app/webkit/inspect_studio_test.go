//go:build studio

package webkit_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"testing/fstest"
	"time"

	"github.com/deinspanjer/agent-credentials-broker/app/webkit"
	"github.com/deinspanjer/agent-credentials-broker/internal/guide"
	"github.com/deinspanjer/agent-credentials-broker/internal/studio"
	"github.com/deinspanjer/agent-credentials-broker/testdata/captureprobes"
)

type inspectProbe struct {
	ID             string        `json:"id"`
	Matcher        guide.Matcher `json:"matcher"`
	Words          bool          `json:"words"`
	Whole          bool          `json:"whole,omitempty"`
	PrivateSources []string      `json:"privateSources,omitempty"`
}

type probeResult struct {
	Count     int
	Ambiguous bool
	Words     []struct {
		Role, Name string
		Hidden     []string
	}
}

func inspectPage(t *testing.T, w *webkit.GuideWindow, probes []inspectProbe, outline ...string) (map[string]probeResult, string) {
	t.Helper()
	reply := runPage(t, w, "inspect", map[string]any{
		"probes": probes, "outline": outline,
		"personal": []studio.Personal{{Kind: "login", Value: "fixture-marked-login", Placeholder: "login-placeholder"}},
		"collect":  []guide.Collect{{Kind: "name", Control: &guide.Matcher{CSS: "#not-collected"}}},
	})
	select {
	case data := <-reply:
		var result struct {
			Page   string
			Probes map[string]probeResult
		}
		if err := json.Unmarshal(data, &result); err != nil || result.Page != "ok" {
			t.Fatalf("inspect did not succeed: %s (%v)", data, err)
		}
		if len(result.Probes) != len(probes) {
			t.Fatalf("got %d probes, want %d", len(result.Probes), len(probes))
		}
		return result.Probes, string(data)
	case <-time.After(10 * time.Second):
		t.Fatal("no inspect reply")
		return nil, ""
	}
}

func matcherFixture(t *testing.T, path string, locator *guide.Matcher) *webkit.GuideWindow {
	t.Helper()
	g := webkit.StudioGuide{Guide: fixtureWindow(t, "form.json"), StartScripts: []string{studio.StartScript()}}
	g.Recipe.Open = "https://guide.test" + path
	g.Recipe.Steps = []*guide.Step{{ID: "probe", Label: "Probe", Recognize: locator}}
	for _, phase := range []string{"ready", "outlined"} {
		g.Recipe.Steps = append(g.Recipe.Steps, &guide.Step{ID: "fixture-" + phase, Label: phase,
			Recognize: &guide.Matcher{CSS: `[data-fixture-phase="` + phase + `"]`}})
	}
	w := studioWindow(t, g, webkit.NewRecorder())
	webkit.WaitFor(t, "loaded matcher fixture", func() bool {
		return webkit.EvalPage(w, `return location.href+"|"+document.readyState`) == g.Recipe.Open+"|complete"
	})
	return w
}

// A read can complete while HTML is still arriving, or already be in flight
// when setup changes the DOM. Wait for a snapshot that saw the phase marker,
// without waiting for the outcome of the matcher under test.
func readMatcherFixture(t *testing.T, w *webkit.GuideWindow, phase, setup string) guide.Seen {
	t.Helper()
	phaseJSON, _ := json.Marshal(phase)
	if got := webkit.EvalPage(w, setup+`
		(document.querySelector('dialog:modal') || document.body).setAttribute('data-fixture-phase', `+string(phaseJSON)+`);
		return 'marked';`); got != "marked" {
		t.Fatalf("could not mark the matcher fixture %s: %q", phase, got)
	}
	var seen guide.Seen
	webkit.WaitFor(t, "guide read of the "+phase+" matcher fixture", func() bool {
		seen = w.Seen()
		if _, marked := seen.Steps["fixture-"+phase]; marked {
			return true
		}
		webkit.ReadGuideForTest(w)
		return false
	})
	return seen
}

func TestInspectCountsAsTheGuideFinds(t *testing.T) {
	for _, tc := range []struct {
		path, setup string
		matcher     guide.Matcher
		count       int
		ambiguous   bool
	}{
		{"/tokens/new", "", guide.Matcher{Label: "Token name"}, 1, false},
		{"/cases/two", "", guide.Matcher{Label: "Token name"}, 2, false},
		{"/cases/shared", "", guide.Matcher{Label: "Access", Within: &guide.Matcher{CSS: "#repository-heading + p"}}, 1, false},
		{"/cases/shared", "", guide.Matcher{Label: "Access", Within: &guide.Matcher{CSS: "section"}}, 2, true},
		{"/cases/menus", `document.getElementById("confirm").showModal();`, guide.Matcher{Role: "button", Text: "Generate token"}, 1, false},
	} {
		t.Run(tc.path, func(t *testing.T) {
			w := matcherFixture(t, tc.path, &tc.matcher)
			seen := readMatcherFixture(t, w, "ready", tc.setup)
			results, _ := inspectPage(t, w, []inspectProbe{{ID: "marker", Matcher: tc.matcher, Words: true}})
			got := results["marker"]
			_, recognized := seen.Steps["probe"]
			if got.Count != tc.count || got.Ambiguous != tc.ambiguous || recognized != (got.Count == 1 && !got.Ambiguous) {
				t.Fatalf("inspect %+v; guide recognizes marker: %t", got, recognized)
			}
		})
	}
}

func TestInspectKeepsValuesInThePage(t *testing.T) {
	w := pageWindow(t, "/tokens/new")
	webkit.EvalPage(w, `document.querySelector("#name").value = "fixture-private-form-value";
		document.body.insertAdjacentHTML("beforeend",'<button id="not-collected">fixture-marked-login</button>'); return 1`)
	values, raw := inspectPage(t, w, []inspectProbe{
		{ID: "name", Matcher: guide.Matcher{Label: "Token name"}, Words: true},
		{ID: "marked", Matcher: guide.Matcher{CSS: "#not-collected"}, Words: true},
	})
	captureprobes.AssertFixtureAbsent(t, "inspect/wire", raw)
	if words := values["name"].Words; len(words) != 1 || words[0].Name != "Token name" || words[0].Role != "textbox" {
		t.Fatalf("field name: %+v", words)
	}
	if words := values["marked"].Words; len(words) != 1 || words[0].Name != "login-placeholder" || len(words[0].Hidden) != 1 || words[0].Hidden[0] != "login" {
		t.Fatalf("marked name: %+v", words)
	}
	w = pageWindow(t, "/tokens/created")
	values, raw = inspectPage(t, w, []inspectProbe{
		{ID: "token", Matcher: guide.Matcher{Label: "New token"}},
		{ID: "also-token", Matcher: guide.Matcher{CSS: "#token"}, Words: true},
	})
	captureprobes.AssertFixtureAbsent(t, "inspect/token-wire", raw)
	if got := values["token"]; got.Count != 1 || len(got.Words) != 0 || len(values["also-token"].Words) != 0 {
		t.Fatalf("token probe: %+v, alias: %+v", got, values["also-token"])
	}
}

func TestInspectOutlines(t *testing.T) {
	w := pageWindow(t, "/cases/two")
	probes := []inspectProbe{
		{ID: "two", Matcher: guide.Matcher{Label: "Token name"}, Words: true},
		{ID: "one", Matcher: guide.Matcher{CSS: "#generate"}, Words: true},
	}
	const boxes = `return document.querySelectorAll('[data-guide-studio="play"]').length`
	inspectPage(t, w, probes, "two")
	if got := webkit.EvalPage(w, boxes); got != "2" {
		t.Fatalf("want two outlines, got %s", got)
	}
	inspectPage(t, w, probes, "one")
	if got := webkit.EvalPage(w, boxes); got != "1" {
		t.Fatalf("want one replacement outline, got %s", got)
	}
	capture, _ := pageResult(t, runPage(t, w, "capture", nil))
	if capture.HTML == "" {
		t.Fatal("no capture")
	}
	captureprobes.AssertFixtureAbsent(t, "inspect/captured-html", capture.HTML)
	inspectPage(t, w, probes)
	if got := webkit.EvalPage(w, boxes); got != "0" {
		t.Fatalf("outline remained: %s", got)
	}
}

func TestAnOutlineInAModalDialog(t *testing.T) {
	w := pageWindow(t, "/cases/menus")
	webkit.EvalPage(w, `document.getElementById("confirm").showModal(); return 1`)
	inspectPage(t, w, []inspectProbe{{ID: "next", Matcher: guide.Matcher{Role: "button", Text: "Generate token"}, Words: true}}, "next")
	if got := webkit.EvalPage(w, `return String(!!document.querySelector('dialog:modal > [data-guide-studio="play"]'))`); got != "true" {
		t.Fatal("outline is outside the top layer")
	}
	if got := webkit.EvalPage(w, `return window.clicks.join(",")`); got != "" {
		t.Fatal("inspect clicked the page")
	}
	if got := webkit.EvalPage(w, `const r = document.querySelector("dialog button[type=submit]").getBoundingClientRect();
		document.elementFromPoint(r.x + r.width/2, r.y + r.height/2).click(); return window.clicks.join(",")`); got != "Generate token" {
		t.Fatalf("hit test sent the click to %q", got)
	}
}

func TestAnOutlineDoesNotChangeTheGuidesStructuralMatchers(t *testing.T) {
	locator := guide.Matcher{CSS: "dialog > button:last-child"}
	w := matcherFixture(t, "/cases/menus", &locator)
	if seen := readMatcherFixture(t, w, "ready", `document.getElementById("confirm").showModal();`); seen.Current != 0 {
		t.Fatalf("the guide did not see the last button before the outline: %+v", seen)
	}
	inspectPage(t, w, []inspectProbe{{ID: "last", Matcher: locator, Words: true}}, "last")
	if seen := readMatcherFixture(t, w, "outlined", ""); seen.Current != 0 {
		t.Fatalf("the outline changed which step the guide saw: %+v", seen)
	}
}

func TestCaptureKeepsScrubSelectorsWhenAnOutlineIsPresent(t *testing.T) {
	w := pageWindow(t, "/cases/menus")
	webkit.EvalPage(w, `const dialog = document.getElementById("confirm");
		dialog.showModal();
		dialog.querySelector('button[type=submit]').textContent = "Fixture Dialog Person";
		return 1`)
	locator := guide.Matcher{CSS: "dialog > button:last-child"}
	inspectPage(t, w, []inspectProbe{{ID: "last", Matcher: locator, Words: true}}, "last")
	capture, _ := pageResult(t, runPage(t, w, "capture", map[string]any{
		"collect": []guide.Collect{{Kind: "name", Control: &locator}},
	}))
	captureprobes.AssertFixtureAbsent(t, "inspect/capture-structural", capture.HTML)
	if len(capture.Collected) != 1 || capture.Collected[0].Placeholder != "name-placeholder" {
		t.Fatalf("capture lost the last button's scrub rule")
	}
}

func TestAWholeProbeFindsUnrenderedElements(t *testing.T) {
	w := pageWindow(t, "/tokens/new")
	webkit.EvalPage(w, `document.head.insertAdjacentHTML("beforeend",'<meta name="fixture">'); return 1`)
	matcher := guide.Matcher{CSS: "meta[name=fixture]"}
	got, _ := inspectPage(t, w, []inspectProbe{
		{ID: "visible", Matcher: matcher, Words: true},
		{ID: "whole", Matcher: matcher, Words: true, Whole: true},
	})
	if got["visible"].Count != 0 || got["whole"].Count != 1 {
		t.Fatalf("unexpected counts: %+v", got)
	}
}

func TestInspectOmitsNamesOfProtectedOptionsAndScrubControls(t *testing.T) {
	w := pageWindow(t, "/tokens/new")
	webkit.EvalPage(w, `document.body.insertAdjacentHTML("beforeend",
		'<select name="sid" size="2"><option id="protected" value="fixture-session-choice">fixture-session-choice</option></select>'+
		'<a id="late-owner" href="/settings">fixture-late-owner</a>'+
		'<button id="owner-button" aria-labelledby="late-owner">Settings</button>'); return 1`)
	results, raw := inspectPage(t, w, []inspectProbe{
		{ID: "option", Matcher: guide.Matcher{CSS: "#protected"}, Words: true},
		{ID: "rule", Matcher: guide.Matcher{CSS: "#late-owner"}, Whole: true},
		{ID: "same-element", Matcher: guide.Matcher{CSS: "a#late-owner"}, Words: true},
		{ID: "labelled-by", Matcher: guide.Matcher{CSS: "#owner-button"}, Words: true},
	})
	if results["option"].Count != 1 || results["rule"].Count != 1 || results["labelled-by"].Count != 1 {
		t.Fatalf("protected names changed the counts: %+v", results)
	}
	captureprobes.AssertFixtureAbsent(t, "inspect/protected-names", raw)
}

func TestInspectKeepsPublicNamesNearAnAttributeScrubRule(t *testing.T) {
	w := pageWindow(t, "/cases/tokens")
	probes := []inspectProbe{
		{ID: "form", Matcher: guide.Matcher{CSS: `form[action*='/settings/personal-access-tokens/']`}, Whole: true, PrivateSources: []string{"action"}},
		{ID: "row", Matcher: guide.Matcher{CSS: `[id^='access-token-']`}, Whole: true, PrivateSources: []string{"id"}},
		{ID: "delete", Matcher: guide.Matcher{Role: "button", Text: "Delete"}, Words: true},
		{ID: "update", Matcher: guide.Matcher{Role: "button", Text: "Update"}, Words: true},
	}
	results, _ := inspectPage(t, w, probes)
	for id, name := range map[string]string{"delete": "Delete", "update": "Update"} {
		found := results[id]
		if found.Count != 1 || len(found.Words) != 1 || found.Words[0].Name != name {
			t.Errorf("%s: %+v", name, found)
		}
	}
}

func TestAReloadInvalidatesAnInspectWaitingForTheDocument(t *testing.T) {
	release := make(chan struct{})
	defer close(release)
	bodyReady := make(chan struct{}, 1)
	host := webkit.OpenStudioWithResponse(webkit.Studio{Page: "index.html", Files: fstest.MapFS{"index.html": {Data: []byte("<title>Left</title>")}}}, t, func(w http.ResponseWriter, r *http.Request) bool {
		if r.URL.Path != "/held-inspect" {
			return false
		}
		fmt.Fprint(w, `<html lang="en"><body><button id="next">Fixture action</button>`)
		w.(http.Flusher).Flush()
		select {
		case <-bodyReady:
		case <-release:
		}
		fmt.Fprint(w, `</body></html>`)
		return true
	})
	g := webkit.StudioGuide{Guide: fixtureWindow(t, "form.json"), StartScripts: []string{studio.StartScript()}}
	g.Recipe.Open = "https://guide.test/held-inspect"
	w := host.Open(g, webkit.NewRecorder())
	t.Cleanup(w.Close)
	webkit.WaitFor(t, "committed incomplete page", func() bool {
		return w.DocumentRevision() != 0 && webkit.EvalPage(w, `return document.readyState`) == "loading"
	})
	done := make(chan string, 1)
	w.Run("globalThis.inspectEntered = true;\n"+studio.CallBody(),
		[]byte(`{"call":"inspect","origin":"https://guide.test","probes":[{"id":"next","matcher":{"css":"#next"},"words":true}],"outline":["next"]}`),
		func(data []byte, _ bool) { done <- string(data) })
	webkit.WaitFor(t, "inspection waiting for document completion", func() bool {
		entered := make(chan string, 1)
		w.Run(`return String(!!globalThis.inspectEntered)`, nil, func(data []byte, _ bool) { entered <- string(data) })
		return <-entered == "true"
	})
	reloaded := *g.Recipe
	reloaded.Steps = nil
	w.Reload(&reloaded, g.Values)
	native := make(chan struct{}, 1)
	w.Run(`return "";`, nil, func([]byte, bool) { native <- struct{}{} })
	select {
	case <-native:
	case <-time.After(10 * time.Second):
		t.Fatal("reload never reached the page")
	}
	bodyReady <- struct{}{}
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("inspection never completed")
	}
	if got := webkit.EvalPage(w, `return document.querySelectorAll('[data-guide-studio="play"]').length`); got != "0" {
		t.Fatalf("superseded inspection drew %s outlines", got)
	}
}
