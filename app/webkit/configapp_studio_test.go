//go:build studio

package webkit_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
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

func studioWindow(t *testing.T, g webkit.StudioGuide, recorder *webkit.Recorder) *webkit.GuideWindow {
	t.Helper()
	host := webkit.OpenStudioForTest(webkit.Studio{Title: "Guide studio", Page: "index.html",
		Files: fstest.MapFS{"index.html": {Data: []byte("<!doctype html><title>Fixture studio</title>")}}}, t)
	window := host.Open(g, recorder)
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
	s := studioWindow(t, webkit.StudioGuide{Guide: g}, webkit.NewRecorder())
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
	controls, err := studio.NewControls(clone, filepath.Join(t.TempDir(), "store"), false, time.After, func(work studio.Work, closed func()) studio.Window {
		g := app.GuideWindow(work.Recipe, work.Values, func(outcome guide.Outcome) {
			outcome.Token.Clear()
			closed()
		})
		window = studioWindow(t, webkit.StudioGuide{Guide: g}, webkit.NewRecorder())
		return window
	})
	if err != nil {
		t.Fatal(err)
	}
	router := app.NewRouter(controls.Actions)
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

func writeStudioGuide(t *testing.T, clone string, edit func(map[string]any)) {
	t.Helper()
	data, err := os.ReadFile("../../testdata/guide-pages/form.json")
	if err != nil {
		t.Fatal(err)
	}
	var recipe map[string]any
	if err := json.Unmarshal(data, &recipe); err != nil {
		t.Fatal(err)
	}
	edit(recipe)
	data, err = json.Marshal(recipe)
	if err != nil {
		t.Fatal(err)
	}
	guides := filepath.Join(clone, "guides")
	if err := os.MkdirAll(guides, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(guides, "test-form.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
}

type fileOnlyWindow struct{ studio.Window }

func openStudioGuideFile(t *testing.T, clone, store string, after func(time.Duration) <-chan time.Time) (*webkit.TestStudio, *webkit.GuideWindow) {
	t.Helper()
	t.Setenv("GUIDE_STUDIO_STATE", store)
	var host *webkit.TestStudio
	var window *webkit.GuideWindow
	opener := studio.GuideOpener(func(g webkit.StudioGuide) *webkit.GuideWindow {
		window = host.Open(g, webkit.NewRecorder())
		return window
	})
	controls, err := studio.NewControls(clone, store, false, after, func(work studio.Work, closed func()) studio.Window {
		return fileOnlyWindow{opener(work, closed)}
	})
	if err != nil {
		t.Fatal(err)
	}
	router := app.NewRouter(controls.Actions)
	host = webkit.OpenStudioForTest(webkit.Studio{Title: "Guide studio", Page: "index.html",
		Files:  fstest.MapFS{"index.html": {Data: []byte("<!doctype html><title>Fixture studio</title>")}},
		Handle: router.Handle, BackToHome: controls.BackToHome}, t)
	answer := router.Handle([]byte(`{"action":"studio.guide.open","body":{"name":"test-form"}}`))
	if string(answer) != `{"result":null}` || window == nil {
		t.Fatalf("open: %s", answer)
	}
	t.Cleanup(window.Close)
	return host, window
}

func TestAFailingRecipeShowsItsFirstStep(t *testing.T) {
	clone, store := studioClone(t), filepath.Join(t.TempDir(), "store")
	writeStudioGuide(t, clone, func(recipe map[string]any) {
		delete(recipe["steps"].([]any)[1].(map[string]any), "byHand")
		// Leave the first step to do on the token page rather than prefill it.
		recipe["open"] = "https://guide.test/tokens/new"
		delete(recipe["steps"].([]any)[0].(map[string]any), "preset")
		delete(recipe["steps"].([]any)[2].(map[string]any), "preset")
	})
	_, window := openStudioGuideFile(t, clone, store, time.After)
	waitForStrip(t, window, "1. Name and expiry|Fill this step")
	if got := window.Address(); got != "https://guide.test/tokens/new" {
		t.Fatalf("guide opened %q", got)
	}
}

func TestAGuideWithNoOriginLoadsNoProviderPage(t *testing.T) {
	clone, store := studioClone(t), filepath.Join(t.TempDir(), "store")
	writeStudioGuide(t, clone, func(recipe map[string]any) { delete(recipe, "origin") })
	host, window := openStudioGuideFile(t, clone, store, time.After)
	if right := host.Right(); !strings.HasPrefix(right, "0|Nothing is open|") || host.AddressBar() != "" || window.Address() != "" || window.DocumentRevision() != 0 {
		t.Errorf("right side: %q, address: %q, document: %d", right, window.Address(), window.DocumentRevision())
	}
	if _, err := os.Stat(store); !os.IsNotExist(err) {
		t.Errorf("opening made a store: %v", err)
	}
}

func TestAChangedLabelReachesTheStrip(t *testing.T) {
	clone, store := studioClone(t), filepath.Join(t.TempDir(), "store")
	write := func(label string) {
		writeStudioGuide(t, clone, func(recipe map[string]any) {
			recipe["open"] = "https://guide.test/tokens/new"
			steps := recipe["steps"].([]any)
			steps[0].(map[string]any)["label"] = label
			delete(steps[0].(map[string]any), "preset")
			delete(steps[2].(map[string]any), "preset")
		})
	}
	write("Name and expiry")
	ticks := make(chan time.Time, 1)
	host, window := openStudioGuideFile(t, clone, store, func(delay time.Duration) <-chan time.Time {
		if delay == 500*time.Millisecond {
			return ticks
		}
		return time.After(delay)
	})
	waitForStrip(t, window, "1. Name and expiry|Fill this step")
	address := window.Address()
	host.Left(`window.changes = 0; window.guidePanel = {changed() { window.changes++ }}; return 1`)
	webkit.EvalPage(window, `document.cookie = "studio_session=present; Path=/"; window.fixtureBeforeSave = true; return 1`)

	write("Set name and expiry")
	ticks <- time.Now()
	waitForStrip(t, window, "1. Set name and expiry|Fill this step")
	webkit.WaitFor(t, "the left column's change notification", func() bool { return host.Left(`return window.changes`) == "1" })
	if got := window.Address(); got != address {
		t.Errorf("reload addressed %q, want %q", got, address)
	}
	if got := webkit.EvalPage(window, `return document.cookie + "|" + window.fixtureBeforeSave`); got != "studio_session=present|true" {
		t.Errorf("the page's cookie or loaded document changed: %q", got)
	}
}

func TestATakenInStepReachesTheStrip(t *testing.T) {
	clone, store := studioClone(t), filepath.Join(t.TempDir(), "store")
	t.Setenv("GUIDE_STUDIO_STATE", store)
	var host *webkit.TestStudio
	var window *webkit.GuideWindow
	controls, err := studio.NewControls(clone, store, false, time.After, studio.GuideOpener(func(g webkit.StudioGuide) *webkit.GuideWindow {
		window = host.Open(g, webkit.NewRecorder())
		return window
	}))
	if err != nil {
		t.Fatal(err)
	}
	router := app.NewRouter(controls.Actions)
	host = webkit.OpenStudioForTest(webkit.Studio{Title: "Guide studio", Page: "index.html",
		Files:  fstest.MapFS{"index.html": {Data: []byte("<!doctype html><title>Fixture studio</title>")}},
		Handle: router.Handle, BackToHome: controls.BackToHome}, t)
	send := func(message string) string {
		t.Helper()
		reply := string(router.Handle([]byte(message)))
		if !strings.HasPrefix(reply, `{"result":`) {
			t.Fatalf("action failed: %s", reply)
		}
		return reply
	}
	send(`{"action":"studio.explore","body":{"address":"https://guide.test/tokens/new"}}`)
	webkit.WaitFor(t, "the token fixture", func() bool {
		return window.DocumentRevision() != 0 && window.Address() == "https://guide.test/tokens/new"
	})
	webkit.EvalPage(window, `document.cookie = "studio_handoff=present; Path=/"; window.fixtureBeforeTake = true; return 1`)
	send(`{"action":"studio.draft.start","body":{"name":"fixture-draft"}}`)
	reply := send(`{"action":"studio.handoff.write"}`)
	if !strings.Contains(reply, `.studio/handoff/guide.test/fixture-draft/recipe.json`) {
		t.Fatalf("write out reply: %s", reply)
	}
	path := filepath.Join(clone, ".studio", "handoff", "guide.test", "fixture-draft", "recipe.json")
	data := []byte(`{"name":"fixture-draft","origin":"https://guide.test","routes":["/tokens/new"],"languages":["en"],` +
		`"steps":[{"id":"name","label":"Choose a fixture name","recognize":{"role":"heading","text":"Name and expiry"},"byHand":"Choose a name on the page."}]}`)
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	send(`{"action":"studio.handoff.take"}`)
	waitForStrip(t, window, "1. Choose a fixture name|")
	if got := window.Address(); got != "https://guide.test/tokens/new" {
		t.Fatalf("take in changed the page to %q", got)
	}
	if got := webkit.EvalPage(window, `return document.cookie + "|" + window.fixtureBeforeTake`); got != "studio_handoff=present|true" {
		t.Fatalf("take in changed the document or session: %q", got)
	}
}

func pageReportDraft(t *testing.T, address, fixture string, after func(time.Duration) <-chan time.Time) (*webkit.GuideWindow, func(string) []byte, func(string), string) {
	t.Helper()
	window, send, takeIn, recipe := pageReportDraftWithResponse(t, address, fixture, after, nil)
	return *window, send, takeIn, recipe
}

func pageReportDraftWithResponse(t *testing.T, address, fixture string, after func(time.Duration) <-chan time.Time, respond func(http.ResponseWriter, *http.Request) bool) (**webkit.GuideWindow, func(string) []byte, func(string), string) {
	t.Helper()
	clone, store := studioClone(t), filepath.Join(t.TempDir(), "store")
	t.Setenv("GUIDE_STUDIO_STATE", store)
	var host *webkit.TestStudio
	var window *webkit.GuideWindow
	controls, err := studio.NewControls(clone, store, false, after, studio.GuideOpener(func(g webkit.StudioGuide) *webkit.GuideWindow {
		window = host.Open(g, webkit.NewRecorder())
		return window
	}))
	if err != nil {
		t.Fatal(err)
	}
	router := app.NewRouter(controls.Actions)
	send := func(message string) []byte {
		t.Helper()
		reply := router.Handle([]byte(message))
		if !strings.HasPrefix(string(reply), `{"result":`) {
			t.Fatalf("action failed: %s", reply)
		}
		return reply
	}
	host = webkit.OpenStudioWithResponse(webkit.Studio{Title: "Guide studio", Page: "index.html",
		Files:  fstest.MapFS{"index.html": {Data: []byte("<!doctype html><title>Fixture studio</title>")}},
		Handle: router.Handle, BackToHome: controls.BackToHome}, t, respond)
	send(`{"action":"studio.explore","body":{"address":"https://guide.test` + address + `"}}`)
	webkit.WaitFor(t, "the fixture page", func() bool {
		return window.DocumentRevision() != 0 && webkit.EvalPage(window, `return document.readyState`) == "complete"
	})
	send(`{"action":"studio.draft.start","body":{"name":"fixture-draft"}}`)
	send(`{"action":"studio.handoff.write"}`)
	path := filepath.Join(clone, ".studio", "handoff", "guide.test", "fixture-draft", "recipe.json")
	data, err := os.ReadFile("../../testdata/guide-pages/" + fixture + ".json")
	if err != nil {
		t.Fatal(err)
	}
	recipe := strings.Replace(string(data), `"name": "test-`+fixture+`"`, `"name": "fixture-draft"`, 1)
	takeIn := func(text string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
		reply := send(`{"action":"studio.handoff.take"}`)
		if !strings.Contains(string(reply), `"kind":"draft"`) {
			t.Fatalf("take-in did not apply: %s", reply)
		}
	}
	return &window, send, takeIn, recipe
}

func TestADraftOpensAtItsOpeningAddress(t *testing.T) {
	window, send, takeIn, recipe := pageReportDraftWithResponse(t, "/", "form", time.After, nil)
	takeIn(formBeforeFilling(recipe))
	send(`{"action":"studio.work.close"}`)
	send(`{"action":"studio.draft.open","body":{"site":"guide.test","name":"fixture-draft"}}`)
	webkit.WaitFor(t, "the first step at the draft's opening address", func() bool {
		win := *window
		seen := win.Seen()
		_, first := seen.Steps["name-expiry"]
		return strings.HasPrefix(win.Address(), "https://guide.test/tokens/new") && first && seen.Current == 0
	})
}

func formBeforeFilling(recipe string) string {
	return strings.Replace(recipe, "name={tokenName}&expires_in={expiryDays}", "name=unfinished&expires_in=90", 1)
}

func TestPlayAgainStartsOver(t *testing.T) {
	for _, from := range []string{"/tokens/new", "/settings", "/tokens/created"} {
		t.Run(from, func(t *testing.T) {
			var loads, otherRequests atomic.Int32
			window, send, takeIn, recipe := pageReportDraftWithResponse(t, "/tokens/new", "form", time.After, func(w http.ResponseWriter, r *http.Request) bool {
				w.Header().Set("Cache-Control", "no-store")
				if r.Method == "GET" && r.URL.Path == "/tokens/new" {
					loads.Add(1)
				} else if r.Method != "GET" || r.URL.Path != "/assets/form.js" {
					otherRequests.Add(1)
				}
				return false
			})
			win := *window
			takeIn(formBeforeFilling(recipe))
			webkit.EvalPage(win, `document.cookie = "play_session=present; Path=/"; return 1`)
			opened := func(previous uint64) bool {
				return win.DocumentRevision() != 0 && win.DocumentRevision() != previous &&
					webkit.EvalPage(win, `return location.pathname + "|" + document.readyState`) == "/tokens/new|complete"
			}
			revision := win.DocumentRevision()
			send(`{"action":"studio.play.start"}`)
			webkit.WaitFor(t, "the first Play's form", func() bool { return opened(revision) })
			webkit.EvalPage(win, fmt.Sprintf(`document.getElementById('name').value = %q;
				document.getElementById('expiry').value = '7'; return 1`, "guide-studio test "+time.Now().Format(time.DateOnly)))
			webkit.WaitFor(t, "step 1 to pass", func() bool {
				return bytes.Contains(send(`{"action":"studio.work"}`), []byte(`"steps":["passed",`))
			})
			if from != "/tokens/new" {
				webkit.EvalPage(win, fmt.Sprintf(`location.assign(%q); return 1`, from))
				webkit.WaitFor(t, from, func() bool {
					return webkit.EvalPage(win, `return location.pathname + "|" + document.readyState`) == from+"|complete"
				})
			}
			webkit.EvalPage(win, `for (const event of ['click', 'submit']) {
				document.addEventListener(event, () => sessionStorage.setItem('playEvent', event), true);
			} return 1`)

			before, other := loads.Load(), otherRequests.Load()
			revision = win.DocumentRevision()
			send(`{"action":"studio.play.start"}`)
			webkit.WaitFor(t, "Play again's new form", func() bool { return opened(revision) })
			webkit.WaitFor(t, "a fresh play at step 1", func() bool {
				result := send(`{"action":"studio.work"}`)
				return bytes.Contains(result, []byte(`"steps":["expected","","","",""]`))
			})
			if got, extra := loads.Load()-before, otherRequests.Load()-other; got != 1 || extra != 0 {
				t.Fatalf("Play again sent %d form requests and %d other requests", got, extra)
			}
			if got := webkit.EvalPage(win, `return [document.cookie, sessionStorage.getItem('playEvent'),
				window.clicks.join(",")].join("|")`); got != "play_session=present||" {
				t.Fatalf("Play again changed the session or sent page events: %q", got)
			}
		})
	}
}

func TestAPlayWhoseLoadFails(t *testing.T) {
	window, send, takeIn, recipe := pageReportDraftWithResponse(t, "/settings", "form", time.After, func(_ http.ResponseWriter, r *http.Request) bool {
		if r.URL.Path == "/tokens/new" {
			panic(http.ErrAbortHandler)
		}
		return false
	})
	win := *window
	takeIn(recipe)
	webkit.EvalPage(win, `window.beforePlay = 'retained'; return 1`)
	send(`{"action":"studio.play.start"}`)
	webkit.WaitFor(t, "the failed load in the strip", func() bool {
		return strings.Contains(win.Host().Strip().Status, "The token page didn't open.")
	})
	webkit.WaitFor(t, "a fresh play on the retained settings page", func() bool {
		reply := send(`{"action":"studio.work"}`)
		return bytes.Contains(reply, []byte(`"expects":1`)) && bytes.Contains(reply, []byte(`"state":"elsewhere"`))
	})
	if got := webkit.EvalPage(win, `return location.pathname + "|" + window.beforePlay`); got != "/settings|retained" {
		t.Fatalf("the failed load did not retain the settings document: %q", got)
	}
}

func TestASignInOnTheWayToTheForm(t *testing.T) {
	for _, next := range []string{"/tokens/new", "/"} {
		t.Run(next, func(t *testing.T) {
			window, send, takeIn, recipe := pageReportDraftWithResponse(t, "/settings", "form", time.After, func(w http.ResponseWriter, r *http.Request) bool {
				switch r.URL.Path {
				case "/tokens/new":
					if _, err := r.Cookie("fixture_signed_in"); err != nil {
						http.Redirect(w, r, "https://idp.test/fixture-sign-in", http.StatusFound)
						return true
					}
				case "/fixture-sign-in":
					fmt.Fprint(w, `<h1>Sign in</h1><a href="https://guide.test/fixture-return">Continue</a>`)
					return true
				case "/fixture-return":
					http.SetCookie(w, &http.Cookie{Name: "fixture_signed_in", Value: "yes", Path: "/"})
					http.Redirect(w, r, next, http.StatusFound)
					return true
				}
				return false
			})
			takeIn(formBeforeFilling(recipe))
			send(`{"action":"studio.work.close"}`)
			send(`{"action":"studio.draft.open","body":{"site":"guide.test","name":"fixture-draft"}}`)
			win := *window
			send(`{"action":"studio.play.start"}`)
			webkit.WaitFor(t, "the sign-in link in the strip", func() bool {
				return strings.HasPrefix(win.Address(), "https://idp.test/") && win.Host().Strip().OpenLink
			})
			webkit.EvalPage(win, `document.querySelector('a').click(); return 1`)
			if next == "/" {
				webkit.WaitFor(t, "the signed-in start page", func() bool {
					return win.Address() == "https://guide.test/" && win.Host().Strip().OpenLink
				})
				webkit.WaitFor(t, "the rendered link", func() bool {
					return webkit.EvalStrip(win, `const link = document.getElementById('open'); if (link.hidden) return "hidden"; link.click(); return "clicked"`) == "clicked"
				})
			}
			webkit.WaitFor(t, "the first step's parts after sign-in", func() bool {
				reply := string(send(`{"action":"studio.work"}`))
				return strings.Contains(reply, `"parts":[`) &&
					strings.Contains(reply, `"title":"Name and expiry"`) &&
					strings.HasPrefix(win.Address(), "https://guide.test/tokens/new")
			})
		})
	}
}

func TestThePanelAfterAFormWasSent(t *testing.T) {
	for _, openPermissions := range []bool{false, true} {
		name, expected := "generate", 4
		if openPermissions {
			name, expected = "permissions", 3
		}
		t.Run(name, func(t *testing.T) {
			window, send, takeIn, recipe := pageReportDraft(t, "/tokens/new", "form", time.After)
			broken := strings.Replace(formBeforeFilling(recipe), `"text": "Token created"`, `"text": "Here is your token"`, 1)
			takeIn(broken)
			revision := window.DocumentRevision()
			send(`{"action":"studio.play.start"}`)
			webkit.WaitFor(t, "Play's token form", func() bool {
				return window.DocumentRevision() != 0 && window.DocumentRevision() != revision &&
					webkit.EvalPage(window, `return document.readyState`) == "complete"
			})
			name, _ := json.Marshal("guide-studio test " + time.Now().Format(time.DateOnly))
			script := `document.getElementById('name').value = ` + string(name) + `;
				const expiry = document.getElementById('expiry');
				expiry.value = '7'; expiry.dispatchEvent(new Event('change'));
				document.querySelector('[value=selected]').checked = true;`
			permissions := "read"
			if openPermissions {
				permissions = "none"
			}
			script += fmt.Sprintf(`for (const field of document.querySelectorAll('[data-permission]')) field.value = %q;`, permissions)
			if got := webkit.EvalPage(window, script+` return 1`); got != "1" {
				t.Fatalf("the fixture form was not ready for field edits: %q", got)
			}
			type playReport struct {
				Expects   int
				AfterForm string
				Marker    *struct {
					Step  int
					Point string
				}
			}
			read := func() *playReport {
				var reply struct{ Result struct{ Play *playReport } }
				if err := json.Unmarshal(send(`{"action":"studio.work"}`), &reply); err != nil {
					t.Fatal(err)
				}
				return reply.Result.Play
			}
			webkit.WaitFor(t, "the form step to become expected", func() bool {
				play := read()
				return play != nil && play.Expects == expected
			})
			webkit.EvalPage(window, `document.getElementById("generate").click(); return 1`)
			var handle string
			webkit.WaitFor(t, "only the token step offered for selection", func() bool {
				play := read()
				if play == nil || play.Expects != expected || play.AfterForm != "Generate token" || play.Marker == nil || play.Marker.Step != 5 {
					return false
				}
				handle = play.Marker.Point
				return handle != ""
			})
			send(fmt.Sprintf(`{"action":"studio.point.start","body":{"point":%q}}`, handle))
			webkit.EvalPage(window, `document.querySelector('h1').click(); return 1`)
			repair := send(`{"action":"studio.point.result"}`)
			if !strings.Contains(string(repair), `"repair":`) {
				t.Fatalf("the selection did not repair the token step: %s", repair)
			}
			webkit.WaitFor(t, "the repaired token step to show", func() bool {
				return window.Seen().Current == 4
			})
		})
	}
}

func TestPointingRepairsAFieldThatNoLongerMatches(t *testing.T) {
	window, send, takeIn, recipe := pageReportDraft(t, "/tokens/new", "form", time.After)
	name, _ := json.Marshal("guide-studio test " + time.Now().Format(time.DateOnly))
	webkit.EvalPage(window, `document.getElementById("name").value = `+string(name)+`;
		document.querySelector('select').value = '30'; return 1`)
	takeIn(recipe)
	type row struct {
		Name, Read, Wants, Verdict, LookedFor, Point, PointAdvice string
		Found                                                     *int
		Roles                                                     []string
	}
	hasRow := func(matches func(row) bool) bool {
		var work struct {
			Result struct {
				Page struct{ Parts []row }
			}
		}
		if err := json.Unmarshal(send(`{"action":"studio.work"}`), &work); err != nil {
			t.Fatal(err)
		}
		for _, part := range work.Result.Page.Parts {
			if matches(part) {
				return true
			}
		}
		return false
	}
	webkit.WaitFor(t, "Token name found once and as wanted in studio.work", func() bool {
		return hasRow(func(part row) bool {
			return part.Name == "Name" && part.Found != nil && *part.Found == 1 &&
				part.Verdict == "ok" && strings.Contains(part.Read, "the value that the guide wants") && part.Wants != ""
		})
	})
	takeIn(strings.ReplaceAll(recipe, `"Token name"`, `"Token title"`))
	var handle string
	webkit.WaitFor(t, "pointing offered for the missing Token title in studio.work", func() bool {
		return hasRow(func(part row) bool {
			handle = part.Point
			return part.Found != nil && *part.Found == 0 && part.Verdict == "none" &&
				strings.Join(part.Roles, ",") == "Fills,Reads" &&
				part.LookedFor == "Found no field labelled “Token title”." && part.Point != ""
		})
	})
	revision, address := window.DocumentRevision(), window.Address()
	webkit.EvalPage(window, `document.getElementById("name").value = "";
		document.addEventListener('click', e => { if (e.target.id === 'name') window.clicks.push('name'); }, true); return 1`)
	start := send(fmt.Sprintf(`{"action":"studio.point.start","body":{"point":%q}}`, handle))
	if !strings.Contains(string(start), `"name":"Name"`) {
		t.Fatalf("pointing did not name the recipe part: %s", start)
	}
	webkit.EvalPage(window, `document.getElementById("name").click(); return 1`)
	repair := send(`{"action":"studio.point.result"}`)
	if !strings.Contains(string(repair), `"locator":"the field named “token_name” in the form that posts to “/settings/tokens”"`) {
		t.Fatalf("unexpected repair: %s", repair)
	}
	webkit.WaitFor(t, "Token name now found once in studio.work", func() bool {
		return hasRow(func(part row) bool {
			return part.Name == "Name" && part.Found != nil && *part.Found == 1 && part.LookedFor == "" && part.Point != ""
		})
	})
	webkit.PressStripForTest(window)
	webkit.WaitFor(t, "the repaired field to fill", func() bool {
		return webkit.EvalPage(window, `return document.getElementById("name").value`) == "guide-studio test "+time.Now().Format(time.DateOnly)
	})
	if window.DocumentRevision() != revision || window.Address() != address {
		t.Fatal("pointing navigated instead of repairing the loaded page")
	}
	if got := webkit.EvalPage(window, `return window.clicks.join(",")`); got != "" {
		t.Fatalf("the page received a click: %q", got)
	}
}

func TestAPlayFollowsAWizard(t *testing.T) {
	// Leave the panel's first poll pending until the guide has read page two.
	// The accepted read of page one must still count after navigation.
	hold := make(chan time.Time)
	var firstPoll atomic.Bool
	after := func(delay time.Duration) <-chan time.Time {
		if delay == 500*time.Millisecond && firstPoll.CompareAndSwap(false, true) {
			return hold
		}
		return time.After(delay)
	}
	window, send, takeIn, recipe := pageReportDraft(t, "/wizard/1", "wizard", after)
	takeIn(recipe)
	type work struct {
		Document uint64
		Play     *struct {
			Expects int
			Shown   bool
			Steps   []string
			Line    string
			Marker  *struct {
				LookedFor string
				Found     *int
			}
		}
		Page struct {
			Parts []struct {
				Name  string
				Found *int
			}
		}
	}
	readWork := func(reply []byte) work {
		t.Helper()
		var response struct{ Result work }
		if err := json.Unmarshal(reply, &response); err != nil {
			t.Fatal(err)
		}
		return response.Result
	}
	read := func() work { return readWork(send(`{"action":"studio.work"}`)) }
	start := readWork(send(`{"action":"studio.play.start"}`))
	if start.Play == nil || start.Play.Expects != 1 {
		t.Fatalf("Play did not start at step 1: %+v", start)
	}
	webkit.WaitFor(t, "the host to see the first step", func() bool {
		_, shown := window.Seen().Steps["name"]
		return shown
	})
	webkit.PressStripForTest(window)
	webkit.WaitFor(t, "Fill this step to set the token name", func() bool {
		return webkit.EvalPage(window, `return String(!!document.getElementById("name").value)`) == "true"
	})
	webkit.EvalPage(window, `document.querySelector('a[href="/wizard/2"]').click(); return 1`)
	webkit.WaitFor(t, "the host to see the second step", func() bool {
		_, shown := window.Seen().Steps["access"]
		return shown
	})
	close(hold)
	webkit.WaitFor(t, "the second step and its Access group", func() bool {
		result := read()
		if window.Address() != "https://guide.test/wizard/2" || result.Document != window.DocumentRevision() || result.Play == nil ||
			result.Play.Expects != 2 || !result.Play.Shown || result.Play.Steps[0] != "passed" {
			return false
		}
		for _, part := range result.Page.Parts {
			if part.Name == "Access" && part.Found != nil && *part.Found == 1 {
				return true
			}
		}
		return false
	})
	takeIn(strings.Replace(recipe, `"text": "Choose access"`, `"text": "Choose permissions"`, 1))
	webkit.WaitFor(t, "the missing expected marker on page two", func() bool {
		play := read().Play
		return play != nil && play.Expects == 2 && play.Steps[0] == "passed" && !play.Shown &&
			play.Marker != nil &&
			play.Marker.Found != nil && *play.Marker.Found == 0 &&
			play.Marker.LookedFor == "the heading “Choose permissions”"
	})
	if got := webkit.EvalPage(window, `return String(!!window.created)`); got != "false" {
		t.Fatalf("the Create button was clicked: %q", got)
	}

	labelOnly := strings.Replace(recipe, `"label": "Choose a name"`, `"label": "Name the token"`, 1)
	takeIn(labelOnly)
	if play := read().Play; play.Expects != 2 || play.Steps[0] != "passed" {
		t.Fatalf("a label-only edit reopened a passed step: %+v", play)
	}
	changed := strings.ReplaceAll(labelOnly, `"label": "Token name"`, `"label": "Renamed field"`)
	takeIn(changed)
	if play := read().Play; play.Expects != 1 || play.Steps[0] != "expected" {
		t.Fatalf("Take in did not reopen the edited step: %+v", play)
	}
	webkit.WaitFor(t, "the new report on the wizard's second page", func() bool {
		return len(read().Page.Parts) > 0
	})
	if play := read().Play; play.Expects != 1 || play.Steps[0] != "expected" {
		t.Fatalf("the later page passed over a step that needs re-checking: %+v", play)
	}
}

func TestTheWorkWindowRelaysNoClick(t *testing.T) {
	recorder := webkit.NewRecorder()
	window := studioWindow(t, webkit.StudioGuide{Guide: fixtureWindow(t, "form.json")}, recorder)
	waitForStrip(t, window, "2. Repository access|Fill this step")
	webkit.EvalStrip(window, `document.getElementById("button").click(); return 1`)
	waitForStrip(t, window, "4. Generate token|")
	if got := webkit.EvalStrip(window, `return document.getElementById("status").textContent`); got != "Press Generate token on the page. The studio leaves this click to you." {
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
	window := studioWindow(t, webkit.StudioGuide{Guide: g}, webkit.NewRecorder())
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

func TestTheStudioWindowLoadsItsInterface(t *testing.T) {
	clone := studioClone(t)
	ready := make(chan *webkit.TestStudio, 1)
	opened := make(chan *webkit.GuideWindow, 1)
	controls, err := studio.NewControls(clone, filepath.Join(t.TempDir(), "store"), false, time.After, func(work studio.Work, closed func()) studio.Window {
		g := app.GuideWindow(work.Recipe, work.Values, func(outcome guide.Outcome) {
			outcome.Token.Clear()
			closed()
		})
		window := (<-ready).Open(webkit.StudioGuide{Guide: g}, webkit.NewRecorder())
		opened <- window
		return window
	})
	if err != nil {
		t.Fatal(err)
	}
	host := webkit.OpenStudioForTest(webkit.Studio{Title: "Guide studio", Page: "index.html",
		Files: os.DirFS(filepath.Join("..", "..", "cmd", "guide-studio", "ui")), Handle: app.NewRouter(controls.Actions).Handle, BackToHome: controls.BackToHome}, t)
	ready <- host
	webkit.WaitFor(t, "the studio Home screen", func() bool { return host.Left(`return !!document.querySelector('#address')`) == "1" })
	host.Left(`document.querySelector('#address').value="HTTPS://GUIDE.TEST:443/settings"; document.querySelector('#address').form.requestSubmit(); return 1`)
	var window *webkit.GuideWindow
	select {
	case window = <-opened:
	case <-time.After(10 * time.Second):
		t.Fatal("exploring did not open a guide")
	}
	waitAddress := func(want string) {
		t.Helper()
		webkit.WaitFor(t, "the address bar to show "+want, func() bool {
			return window.Address() == want && host.AddressBar() == want+"||"
		})
	}
	waitAddress("https://guide.test/settings")
	webkit.WaitFor(t, "the strip to recognize the explored site", func() bool {
		return window.Host().Strip().Status == "No guide yet."
	})
	webkit.EvalPage(window, `location.assign("https://guide.test/login"); return 1`)
	waitAddress("https://guide.test/login")
	if got := host.Focus(); got != "page" {
		t.Fatalf("first responder with work screen shown: %s", got)
	}
	host.Left(`document.querySelector('header button').click(); return 1`)
	webkit.WaitFor(t, "Back to Home", func() bool { return host.Left(`return document.activeElement.id`) == "address" && window.Closed() })
	if got := host.Right(); !strings.HasPrefix(got, "0|Nothing is open|") || host.AddressBar() != "" {
		t.Fatalf("right side: %s", got)
	}
}

func TestCloseOutlastsTheOpeningDeadline(t *testing.T) {
	for _, action := range []string{"command-w", "studio.work.close"} {
		t.Run(action, func(t *testing.T) { checkClose(t, action) })
	}
}

func TestBackToHomeLeavesTheSite(t *testing.T) {
	checkClose(t, "")
}

func checkClose(t *testing.T, whileOpening string) {
	t.Helper()
	reserved := make(chan struct{})
	resume := make(chan *webkit.TestStudio)
	closed := make(chan struct{})
	deadline := make(chan time.Time)
	after := func(d time.Duration) <-chan time.Time {
		if d != 10*time.Second {
			t.Errorf("close deadline: %s", d)
		}
		return deadline
	}
	controls, err := studio.NewControls(studioClone(t), filepath.Join(t.TempDir(), "store"), false, after, func(work studio.Work, onClose func()) studio.Window {
		close(reserved)
		host := <-resume
		g := app.GuideWindow(work.Recipe, work.Values, func(outcome guide.Outcome) {
			outcome.Token.Clear()
			onClose()
			close(closed)
		})
		return host.Open(webkit.StudioGuide{Guide: g}, webkit.NewRecorder())
	})
	if err != nil {
		t.Fatal(err)
	}
	host := webkit.OpenStudioForTest(webkit.Studio{Title: "Guide studio", Page: "index.html",
		Files: os.DirFS(filepath.Join("..", "..", "cmd", "guide-studio", "ui")), Handle: app.NewRouter(controls.Actions).Handle, BackToHome: controls.BackToHome}, t)
	webkit.WaitFor(t, "Home", func() bool { return host.Left(`return !!document.querySelector('#address')`) == "1" })
	host.Left(`const field = document.querySelector('#address'); field.value = "https://guide.test/settings";
		field.dispatchEvent(new Event("input")); field.form.requestSubmit(); return 1`)
	select {
	case <-reserved:
	case <-time.After(10 * time.Second):
		t.Fatal("Explore did not reserve the site")
	}
	switch whileOpening {
	case "command-w":
		title := host.CommandW()
		right := host.Right()
		if title != "Back to Home" || !strings.HasPrefix(right, "0|Nothing is open|") {
			t.Errorf("⌘W during accepted open: %s; studio after press: %s", title, right)
		}
	case "studio.work.close":
		host.Left(`window.webkit.messageHandlers.broker.postMessage(JSON.stringify({action:"studio.work.close"}))
			.then(reply => { window.closeError = JSON.parse(reply).error }); return 1`)
	}
	if whileOpening != "" {
		// An unbuffered tick proves the waiter took the timeout branch while
		// the opener was still blocked. No wall-clock delay is needed.
		select {
		case deadline <- time.Unix(10, 0):
		case <-time.After(10 * time.Second):
			t.Fatal("close did not arm the deadline")
		}
		if whileOpening == "studio.work.close" {
			webkit.WaitFor(t, "close timeout reply", func() bool {
				return host.Left(`return window.closeError`) == "The page did not close."
			})
		}
	}
	resume <- host
	if whileOpening == "" {
		webkit.WaitFor(t, "work screen", func() bool {
			return host.Left(`return !!document.querySelector('#start-a-guide')`) == "1"
		})
		if title := host.CommandW(); title != "Back to Home" {
			t.Fatalf("⌘W with a site open: %s", title)
		}
	}
	select {
	case <-closed:
	case <-time.After(10 * time.Second):
		t.Fatalf("accepted guide did not close; right side: %s", host.Right())
	}
	if t.Failed() {
		return
	}
	webkit.WaitFor(t, "Home with the typed address and no Start a guide section", func() bool {
		return host.Left(`return !document.querySelector('#start-a-guide') && document.querySelector('#address')?.value`) == "https://guide.test/settings"
	})
	if got := host.Right(); !strings.HasPrefix(got, "0|Nothing is open|") {
		t.Fatalf("right side after ⌘W: %s", got)
	}
	if title := host.CommandW(); title != "Close" || host.Right() != "closed" {
		t.Fatalf("⌘W on Home: %s", title)
	}
}
