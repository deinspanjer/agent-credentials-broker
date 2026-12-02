//go:build studio

package webkit_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/deinspanjer/agent-credentials-broker/app"
	"github.com/deinspanjer/agent-credentials-broker/app/webkit"
	"github.com/deinspanjer/agent-credentials-broker/internal/guide"
	"github.com/deinspanjer/agent-credentials-broker/internal/studio"
)

func fixtureWindow(t *testing.T, name string) webkit.Guide {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "testdata", "guide-pages", name))
	if err != nil {
		t.Fatal(err)
	}
	recipe, failures := guide.Parse(data)
	if len(failures) != 0 {
		t.Fatal(failures)
	}
	values := guide.Values{
		TokenName: "guide-studio test 2026-12-01", ExpiryDays: 90, AllRepositories: true,
		Contents: guide.AccessWrite, Issues: guide.AccessWrite, PullRequests: guide.AccessWrite,
	}
	return app.GuideWindow(recipe, values, nil)
}

func studioWindow(t *testing.T, g webkit.Guide, panel webkit.Panel, recorder *webkit.Recorder) *webkit.GuideWindow {
	t.Helper()
	g.NoRelay = true
	if panel.Files == nil {
		panel = webkit.Panel{
			Page:  "panel.html",
			Files: fstest.MapFS{"panel.html": {Data: []byte("<!doctype html><title>Fixture panel</title>")}},
		}
	}
	window := webkit.OpenPanelForTest(g, panel, t, recorder)
	t.Cleanup(window.Close)
	return window
}

func waitForStrip(t *testing.T, w *webkit.GuideWindow, want string) {
	t.Helper()
	const read = `return document.querySelector('h1').textContent + "|" +
		(document.getElementById("button").hidden ? "" : document.getElementById("button").textContent)`
	webkit.WaitFor(t, "strip showing "+want, func() bool { return webkit.EvalStrip(w, read) == want })
}

func TestTheStudioShowsTheSameStepAsTheApp(t *testing.T) {
	g := fixtureWindow(t, "form.json")
	a := webkit.OpenForTest(g, webkit.NewTestNetwork(t), webkit.NewRecorder())
	t.Cleanup(a.Close)
	s := studioWindow(t, g, webkit.Panel{}, webkit.NewRecorder())
	for _, window := range []*webkit.GuideWindow{a, s} {
		waitForStrip(t, window, "2. Repository access|Fill this step")
		if got := window.Address(); got != a.Address() {
			t.Fatalf("window opened %s, want %s", got, a.Address())
		}
		webkit.EvalStrip(window, `document.getElementById("button").click(); return 1`)
		webkit.WaitFor(t, "the repository choice filled in the page", func() bool {
			return webkit.EvalPage(window, `return document.querySelector('input[value=all]').checked`) == "1"
		})
	}
}

func TestTheStudioOpensAGuideWithAnExplicitDefaultPort(t *testing.T) {
	clone := studioClone(t)
	data, err := os.ReadFile(filepath.Join("..", "..", "testdata", "guide-pages", "form.json"))
	if err != nil {
		t.Fatal(err)
	}
	// Keep the opening URL portless. The studio must parse the on-disk
	// recipe, treating both spellings as the same origin.
	var recipe map[string]json.RawMessage
	if err := json.Unmarshal(data, &recipe); err != nil {
		t.Fatal(err)
	}
	recipe["origin"] = json.RawMessage(`"https://guide.test:443"`)
	if !bytes.HasPrefix(recipe["open"], []byte(`"https://guide.test/tokens/new?`)) {
		t.Fatal("the fixture must open without an explicit port")
	}
	data, err = json.Marshal(recipe)
	if err != nil {
		t.Fatal(err)
	}
	guides := filepath.Join(clone, "guides")
	if err := os.Mkdir(guides, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(guides, "test-form.json"), data, 0600); err != nil {
		t.Fatal(err)
	}

	var window *webkit.GuideWindow
	home, _, err := studio.Handlers(clone, filepath.Join(t.TempDir(), "store"), false, func(work studio.Work, closed func()) studio.Window {
		g := app.GuideWindow(work.Recipe, work.Values, func(outcome guide.Outcome) {
			outcome.Token.Clear()
			closed()
		})
		window = studioWindow(t, g, webkit.Panel{}, webkit.NewRecorder())
		return window
	})
	if err != nil {
		t.Fatal(err)
	}
	router := app.NewRouter(home)
	var state struct {
		Result struct {
			Guides []struct{ Name, Site, Problem string }
		}
	}
	list := router.Handle([]byte(`{"action":"studio.state"}`))
	if err := json.Unmarshal(list, &state); err != nil {
		t.Fatal(err)
	}
	rows := state.Result.Guides
	if len(rows) != 1 || rows[0].Name != "test-form" || rows[0].Site != "guide.test" || rows[0].Problem != "" {
		t.Errorf("the studio did not list test-form as readable on guide.test: %s", list)
	}
	reply := router.Handle([]byte(`{"action":"studio.guide.open","body":{"name":"test-form"}}`))
	if string(reply) != `{"result":null}` || window == nil {
		t.Fatalf("the studio did not open test-form: %s", reply)
	}
	waitForStrip(t, window, "2. Repository access|Fill this step")
	if got := window.Address(); !strings.HasPrefix(got, "https://guide.test/tokens/new?") {
		t.Fatalf("the guide opened %q", got)
	}
	done := make(chan string, 1)
	window.Run(`return location.pathname`, nil, func(output []byte, ok bool) {
		if !ok {
			done <- ""
			return
		}
		done <- string(output)
	})
	select {
	case got := <-done:
		if got != "/tokens/new" {
			t.Fatalf("Studio evaluation at the default-port origin returned %q", got)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Studio evaluation did not return")
	}
}

func TestTheWorkWindowRelaysNoClick(t *testing.T) {
	recorder := webkit.NewRecorder()
	window := studioWindow(t, fixtureWindow(t, "form.json"), webkit.Panel{}, recorder)
	waitForStrip(t, window, "2. Repository access|Fill this step")
	webkit.EvalStrip(window, `document.getElementById("button").click(); return 1`)
	waitForStrip(t, window, "4. Generate token|")
	if got := webkit.EvalStrip(window, `return document.getElementById("status").textContent`); got != "Press Generate token on the page. The studio relays no click." {
		t.Fatalf("next action: %q", got)
	}
	webkit.PressStripForTest(window)
	for _, call := range recorder.Calls() {
		input := call[strings.LastIndex(call, "\n")+1:]
		if strings.HasPrefix(input, `{"call":"relay"`) {
			t.Fatal("pressing the studio strip relayed the next action")
		}
	}
	if got := webkit.EvalPage(window, `return window.clicks.join(",")`); got != "" {
		t.Fatalf("the page recorded clicks: %q", got)
	}
}

func TestTheStudioFillUsesOnlyNonSubmittingMenus(t *testing.T) {
	g := fixtureWindow(t, "menus.json")
	now := time.Now()
	g.Values = guide.Values{
		ExpiryDays: 7, Today: now,
		Contents: guide.AccessRead, Issues: guide.AccessRead, PullRequests: guide.AccessRead,
	}
	window := studioWindow(t, g, webkit.Panel{}, webkit.NewRecorder())
	waitForStrip(t, window, "2. Permissions|Fill this step")
	const levels = `return ["Contents", "Issues"].map(name => document.querySelector('[data-permission="' + name + '"] .level').textContent).join("|")`
	if got := webkit.EvalPage(window, levels); got != "Read and write|Read and write" {
		t.Fatalf("the fixture's literal presets did not apply on load: %q", got)
	}
	webkit.EvalStrip(window, `document.getElementById("button").click(); return 1`)
	waitForStrip(t, window, "3. Generate token|")
	if got := webkit.EvalPage(window, levels); got != "Read-only|Read-only" {
		t.Fatalf("the fill left the permissions at %q", got)
	}
	const menuClicks = "Add permissions,Add permissions,Access:Read and write,Read-only Read access."
	if got := webkit.EvalPage(window, `return window.clicks.join(",") + "|" + window.submits.length`); got != menuClicks+","+menuClicks+"|0" {
		t.Fatalf("expected only menu clicks and no submission; got %q", got)
	}
}

func studioClone(t *testing.T) string {
	t.Helper()
	clone := t.TempDir()
	if err := os.WriteFile(filepath.Join(clone, "go.mod"), []byte("module github.com/deinspanjer/agent-credentials-broker\n"), 0600); err != nil {
		t.Fatal(err)
	}
	return clone
}

func TestTheWorkPanelLoadsItsInterface(t *testing.T) {
	clone := studioClone(t)
	var panelRouter *app.Router
	var window *webkit.GuideWindow
	home, panel, err := studio.Handlers(clone, filepath.Join(t.TempDir(), "store"), false, func(work studio.Work, closed func()) studio.Window {
		g := app.GuideWindow(work.Recipe, work.Values, func(outcome guide.Outcome) {
			outcome.Token.Clear()
			closed()
		})
		window = studioWindow(t, g, webkit.Panel{
			Page:  "panel.html",
			Files: os.DirFS(filepath.Join("..", "..", "cmd", "guide-studio", "ui")),
			Handle: func(message []byte) []byte {
				return panelRouter.Handle(message)
			},
		}, webkit.NewRecorder())
		return window
	})
	if err != nil {
		t.Fatal(err)
	}
	panelRouter = app.NewRouter(panel)
	got := string(app.NewRouter(home).Handle([]byte(`{"action":"studio.explore","body":{"address":"HTTPS://GUIDE.TEST:443/settings"}}`)))
	if window == nil {
		t.Fatalf("exploring did not open a work window: %s", got)
	}
	waitAddress := func(want string) {
		t.Helper()
		webkit.WaitFor(t, "the panel interface to show "+want, func() bool {
			return window.Address() == want &&
				webkit.EvalPanel(window, `return document.getElementById("page-address")?.textContent`) == want
		})
	}
	waitAddress("https://guide.test/settings")
	if got := window.Host().Strip(); got.Status != "No guide yet." {
		t.Fatalf("the strip treated the default port as another site: %+v", got)
	}
	webkit.EvalPage(window, `location.assign("https://guide.test/login"); return 1`)
	waitAddress("https://guide.test/login")
}
