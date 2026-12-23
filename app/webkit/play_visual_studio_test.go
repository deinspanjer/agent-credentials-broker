//go:build studio

package webkit_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/deinspanjer/agent-credentials-broker/app"
	"github.com/deinspanjer/agent-credentials-broker/app/webkit"
	"github.com/deinspanjer/agent-credentials-broker/internal/guide"
	"github.com/deinspanjer/agent-credentials-broker/internal/studio"
)

// Set STUDIO_WINDOW_SCREENSHOTS to an absolute directory to also render the
// native panel, guide, and provider page together for review.
func TestStudioPlayVisualWalk(t *testing.T) {
	out := os.Getenv("STUDIO_WINDOW_SCREENSHOTS")
	if out == "" {
		studioPlayVisualWalk(t, "", "")
		return
	}
	if !filepath.IsAbs(out) {
		t.Fatal("STUDIO_WINDOW_SCREENSHOTS must be absolute")
	}
	for _, mode := range []string{"light", "dark"} {
		t.Run(mode, func(t *testing.T) {
			studioPlayVisualWalk(t, filepath.Join(out, mode), mode)
		})
	}
}

func studioPlayVisualWalk(t *testing.T, out, mode string) {
	if out != "" {
		if err := os.MkdirAll(out, 0755); err != nil {
			t.Fatal(err)
		}
	}
	clone := studioClone(t)
	t.Setenv("GUIDE_STUDIO_STATE", filepath.Join(t.TempDir(), "store"))
	var host *webkit.TestStudio
	var window *webkit.GuideWindow
	var openingResponse atomic.Int32
	failPlay := make(chan struct{})
	controls, err := studio.NewControls(clone, filepath.Join(t.TempDir(), "store"), false, time.After, studio.GuideOpener(func(g webkit.StudioGuide) *webkit.GuideWindow {
		window = host.Open(g, webkit.NewRecorder())
		return window
	}))
	if err != nil {
		t.Fatal(err)
	}
	router := app.NewRouter(controls.Actions)
	host = webkit.OpenStudioWithResponse(webkit.Studio{
		Title: "Guide studio", Page: "index.html", Files: os.DirFS("../../cmd/guide-studio/ui"),
		Handle: router.Handle, BackToHome: controls.BackToHome,
	}, t, func(w http.ResponseWriter, r *http.Request) bool {
		if r.URL.Path == "/play/token" {
			switch openingResponse.Load() {
			case 1:
				fmt.Fprint(w, `<!doctype html><html lang="en"><h1>Confirm your sign-in</h1>`)
				return true
			case 2:
				panic(http.ErrAbortHandler)
			case 3:
				select {
				case <-failPlay:
				case <-r.Context().Done():
				}
				panic(http.ErrAbortHandler)
			}
		}
		return playVisualPage(w, r)
	})
	if mode != "" {
		host.Appearance(mode)
	}
	send := func(action, body string) {
		t.Helper()
		reply := router.Handle([]byte(`{"action":"` + action + `","body":` + body + `}`))
		if !strings.HasPrefix(string(reply), `{"result":`) {
			t.Fatalf("%s: %s", action, reply)
		}
	}
	left := func(js string) string { return host.Left(js) }
	click := func(label string) {
		t.Helper()
		labelJSON, _ := json.Marshal(label)
		webkit.WaitFor(t, "enabled "+label, func() bool {
			return left(`const button = [...document.querySelectorAll('button:enabled')].find(b => b.getClientRects().length && b.textContent === `+string(labelJSON)+`); if (!button) return "missing"; button.click(); return "clicked"`) == "clicked"
		})
	}
	waitPanel := func(want string) {
		t.Helper()
		webkit.WaitFor(t, want, func() bool { return strings.Contains(left(`return document.body.innerText`), want) })
	}
	panel := func() string { return left(`return document.querySelector('#screen').innerText`) }
	shot := func(name, wantPanel, wantGuide string) {
		t.Helper()
		var previous string
		webkit.WaitFor(t, wantPanel, func() bool {
			text := left(`document.body.getBoundingClientRect(); return document.body.innerText`)
			stable := text == previous
			previous = text
			return stable && strings.Contains(text, wantPanel)
		})
		webkit.WaitFor(t, wantGuide, func() bool {
			return strings.Contains(webkit.EvalStrip(window, `return document.body.innerText`), wantGuide)
		})
		if out == "" {
			return
		}
		data, err := host.NativeSnapshot()
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(out, "play-window-"+name+".png"), data, 0644); err != nil {
			t.Fatal(err)
		}
	}
	checkWalk := func(name string) {
		t.Helper()
		if text := panel(); strings.Contains(text, "not found") ||
			strings.Contains(text, "recipe file, then press Take in") || strings.Contains(text, "Select on page") {
			t.Fatalf("%s reads as a failure during the walk:\n%s", name, text)
		}
		if got := left(`const screen = document.querySelector('#screen');
			const probe = document.createElement('span');
			probe.style.color = 'var(--warn)';
			screen.append(probe);
			const warning = getComputedStyle(probe).color;
			probe.remove();
			return String(document.querySelector('.walk-details')?.open === true ||
				[...screen.querySelectorAll('p, span, li')].some(e =>
					e.checkVisibility() && getComputedStyle(e).color === warning));`); got != "false" {
			t.Fatalf("%s opens diagnostics or shows a warning during the walk: %s", name, got)
		}
	}
	goTo := func(path string) {
		t.Helper()
		link, _ := json.Marshal(path)
		if got := webkit.EvalPage(window, `document.querySelector('a[href=' + CSS.escape(`+string(link)+`) + ']').click(); return 1`); got != "1" {
			t.Fatalf("fixture link %s: %s", path, got)
		}
	}

	waitPanel("Explore a site")
	send("studio.explore", `{"address":"https://guide.test/play/token"}`)
	waitPanel("Start a guide")
	send("studio.draft.start", `{"name":"deploy-key"}`)
	waitPanel("Recipe file")
	click("Write out")
	waitPanel("Wrote the recipe")
	recipe, failures := guide.Parse([]byte(playVisualRecipe))
	if len(failures) != 0 {
		t.Fatal(failures)
	}
	path := filepath.Join(clone, ".studio", "handoff", "guide.test", "deploy-key", "recipe.json")
	take := func() {
		t.Helper()
		file, err := guide.Format(recipe)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, file, 0600); err != nil {
			t.Fatal(err)
		}
		studioVisualTab(t, host, "Recipe")
		click("Take in")
		waitPanel("Draft updated from recipe.json.")
		studioVisualTab(t, host, "This page")
	}
	take()
	const playIntro = "Press Play to load the page where the guide starts and test the steps."
	shot("signed-out", playIntro, "Sign in to Orchard")
	checkWalk("signed out before play")
	click("Play")
	waitPanel("Playing · step 1 of 2")
	shot("interruption", "“Sign in to Orchard”", "Continue from the sign-in page.")
	checkWalk("sign-in interruption")
	goTo("https://idp.test/play/authorize")
	shot("other-origin", "This page is on another site.", "The guide does nothing on this site.")
	checkWalk("another origin")
	const between = "This step is on another page."
	for _, page := range []struct{ name, href string }{
		{"home", "https://guide.test/play/signed-in"},
		{"settings", "/settings"},
		{"developer-settings", "/settings/developer"},
		{"token-list", "/settings/tokens"},
	} {
		goTo(page.href)
		waitPanel("Already on the step’s page?")
		checkWalk(page.name)
		shot(page.name, between, "open it here:")
	}
	left(`document.querySelector('.walk-details summary').click(); return 1`)
	shot("token-list-expanded", "add this page to the routes in the recipe file", "open it here:")
	if got := left(`return String(!!document.querySelector('.walk-details .point-at-part'))`); got != "false" {
		t.Fatal("the off-route disclosure offers pointing")
	}
	click("End play")
	shot("token-list-without-play", playIntro, "open it here:")
	checkWalk("off the routes without play")
	click("Play")
	shot("form", "Token name · ready", "0 of 1 set")
	goTo("/settings")
	shot("return-from-settings", between, "Next is step 1, “Token name”, on the token page.")
	openFromStrip := func() {
		webkit.WaitFor(t, "the strip's return button", func() bool {
			return webkit.EvalStrip(window, `const b = document.getElementById('button');
				if (b.hidden || b.textContent !== "Open the token page") return "hidden";
				b.click(); return "clicked";`) == "clicked"
		})
	}
	openingResponse.Store(2)
	openFromStrip()
	shot("return-failed", between, "The token page didn't open. Check your connection, then try again.")
	openingResponse.Store(0)
	openFromStrip()
	shot("form-reopened", "Token name · ready", "0 of 1 set")
	if out != "" {
		goTo("/settings")
		shot("before-play-again", between, "Next is step 1, “Token name”")
		openingResponse.Store(3)
		click("Play again")
		func() {
			defer close(failPlay)
			shot("play-loading", "Reading the page…", "Reading the page…")
		}()
		shot("play-failed", between, "The token page didn't open.")
		openingResponse.Store(0)
		click("Play again")
		shot("play-retried", "Token name · ready", "0 of 1 set")
	}
	webkit.EvalPage(window, `const form = document.querySelector('form'); form.after(form.cloneNode(true)); return 1`)
	const noStep = "The guide can't find step 1, “Token name”, on this page. Repair it in the panel."
	shot("ambiguous-marker", "2 places match this step.", noStep)
	left(`document.querySelector('.technical-details').open = true; return 1`)
	if got := strings.Count(panel(), "the field named “token_name”"); got != 1 {
		t.Fatalf("the marker locator appeared %d times in its diagnosis", got)
	}
	marker := recipe.Steps[0].Recognize
	marker.Within = &guide.Matcher{CSS: "form"}
	webkit.EvalPage(window, `document.querySelectorAll('input')[1].name = 'other'; return 1`)
	take()
	shot("ambiguous-container", "can't tell which part of the page to look in.", noStep)
	marker.Within = nil
	take()
	webkit.EvalPage(window, `document.querySelectorAll('form')[1].remove(); return 1`)
	waitPanel("Token name · ready")
	webkit.EvalPage(window, `const field = document.querySelector('input'); field.name = 'other'; return 1`)
	shot("missing-step", "The guide can't find “Token name” on this page.", noStep)
	if out != "" {
		click("End play")
		shot("missing-step-without-repair", playIntro,
			"The guide can't find step 1, “Token name”, on this page. Type the token name on the page.")
		click("Play")
		waitPanel("Token name · ready")
	}
	webkit.EvalPage(window, `document.querySelector('input').name = 'token_name'; return 1`)
	waitPanel("Token name · ready")
	webkit.PressStripForTest(window)
	const nextStep = "Step 1 is done. Next is step 2, “Repository access”. Continue on the page."
	shot("first-done", "Step 1 is done. Continue on the page until this step appears.", nextStep)
	if got := left(`return document.querySelector('.step-advice').innerText`); got != "Step 1 is done. Continue on the page until this step appears." ||
		!strings.Contains(panel(), `The guide can't find “Repository access” on this page.`) {
		t.Fatal("the panel did not prioritize continuing over the optional repair")
	}
	studioVisualTab(t, host, "Recipe")
	left(`document.querySelector('.play-mark').scrollIntoView({block: 'center'}); return 1`)
	shot("scrolled-progress", "passed earlier", nextStep)

	step := recipe.Steps[0]
	step.Read["name"].Control.Named = "missing_name"
	step.Fill[0].Control.Named = "missing_name"
	take()
	shot("take-in-result", "The guide can't find it on this page.", "0 of 1 set")
	if strings.Contains(panel(), "Token name *") || strings.Contains(panel(), "Marker:") {
		t.Fatalf("the step or field lost its recipe name: %s", panel())
	}
	studioVisualTab(t, host, "Recipe")
	if got := left(`const row = document.querySelector('#steps').closest('section').querySelector('ol > li'); row.scrollIntoView({block: 'center'}); return row.innerText`); got != "Token name expected" {
		t.Fatalf("the edited step's outline did not clear its pass: %s", got)
	}
	shot("take-in-outline", "Draft updated from recipe.json. 2 steps.", "0 of 1 set")
	studioVisualTab(t, host, "This page")
	if out != "" {
		webkit.PressStripForTest(window)
		shot("fill-stop-repair", "The guide can't find it on this page.",
			"The guide couldn't find Token name. Repair it in the panel.")
		if got := webkit.EvalStrip(window, `const b=document.querySelector('#button');
			return b.textContent + "|" + getComputedStyle(b).backgroundColor`); got != "Retry|rgba(0, 0, 0, 0)" {
			t.Fatalf("studio recovery button: %s", got)
		}
	}
	step.Read["name"].Control.Named = "token_name"
	step.Fill[0].Control.Named = "token_name"
	take()
	waitPanel("Step 1 is done. Continue on the page until this step appears.")
	goTo("/play/both")
	shot("earlier-incomplete", "Step 1 no longer passes on this page.", "0 of 1 set")
	goTo("/play/access")
	shot("next-step", "Repository access · ready", "2. Repository access")
	if strings.Contains(panel(), "Repository access Public repositories") || strings.Contains(panel(), "Fixture hidden label text") {
		t.Fatal("the select's name included its options or hidden text")
	}
	goTo("/settings")
	shot("unknown-step-page", between, "Go on to the page that has Repository access.")
	webkit.EvalPage(window, `history.back(); return 1`)
	shot("next-step-returned", "Repository access · ready", "2. Repository access")
	webkit.PressStripForTest(window)
	shot("complete", "Every step has passed in this play.", "The guide's last step is done.")
	click("Play again")
	waitPanel("Playing · step 1 of 2")
	shot("restarted", "Token name · ready", "1. Token name")
	click("End play")
	webkit.WaitFor(t, "End play to restore the Play button and clear progress", func() bool {
		return left(`return String([...document.querySelectorAll('.play-header button')].some(b => b.textContent === 'Play' && !b.disabled) && !document.querySelector('.play-mark'))`) == "true"
	})
	shot("ended", "Token name · ready", "1. Token name")
	goTo("/play/both")
	webkit.WaitFor(t, "the advanced form with the access link", func() bool {
		return webkit.EvalPage(window, `return String(!!document.querySelector('a[href="/play/access"]'))`) == "true"
	})
	shot("before-completion", "Token name · ready", "1. Token name")
	if out != "" {
		webkit.PressStripForTest(window)
		shot("before-last-fill", "Repository access · ready", "2. Repository access")
		webkit.PressStripForTest(window)
		shot("every-step-done", "The field is set correctly.", "Every step of this guide is done.")
	}
	goTo("/play/access")
	waitPanel("Repository access · ready")

	continueButton := &guide.Matcher{Role: "button", Text: "Continue"}
	recipe.Steps = append(recipe.Steps, &guide.Step{
		ID: "review", Label: "Review access",
		Recognize: &guide.Matcher{Role: "heading", Text: "Review access"},
		Next:      &guide.Next{Label: "Continue", Control: continueButton},
		Read:      map[string]*guide.Reading{"continue": {Kind: guide.ReadCount, Control: continueButton}},
		Done:      []*guide.Condition{{Reading: "continue", Op: guide.OpEquals, Value: 0}},
		ByHand:    "Press Continue on the page.",
	})
	take()
	goTo("/play/confirm")
	webkit.WaitFor(t, "the fixture's review button", func() bool {
		return webkit.EvalPage(window, `return String(!!document.querySelector('#open-review'))`) == "true"
	})
	webkit.EvalPage(window, `
		document.querySelector('#open-review').click();
		if (document.activeElement.matches('dialog button[autofocus]')) {
			document.activeElement.setAttribute('data-fixture-focus', '');
		}
		return 1`)
	webkit.WaitFor(t, "the studio outline beside the focused Cancel button", func() bool {
		return webkit.EvalPage(window, `return String(document.activeElement.textContent === 'Cancel' &&
			!!document.querySelector('dialog:modal > [data-guide-studio="play"]'))`) == "true"
	})
	shot("modal", "Press this on the page.", "3. Review access")
	if strings.Contains(panel(), "Set this on the page yourself.") {
		t.Fatalf("the next action's completion check appeared as a second action: %s", panel())
	}
	if out != "" {
		click("Play")
		waitPanel("Playing · step 1 of 3")
		goTo("/play/both")
		shot("new-form", "Token name · ready", "1. Token name")
		webkit.EvalPage(window, `location.assign('/play/result'); return 1`)
		shot("after-form", "If this is the page for “Review access”, select that step on this page.", "stay on it.")
		if !strings.Contains(panel(), "The form may have been sent. The last step on it was “Repository access”.") {
			t.Fatalf("the panel did not name the last step on the form:\n%s", panel())
		}
		const draft = `{"site":"guide.test","name":"deploy-key"}`
		send("studio.work.close", `null`)
		openingResponse.Store(1)
		send("studio.draft.open", draft)
		click("Play")
		shot("sign-in-at-opening-address", "If you've signed in and this is the right page, select the step on it.", "do that first.")
		send("studio.work.close", `null`)
		openingResponse.Store(2)
		send("studio.draft.open", draft)
		shot("nothing-loaded", "No page has loaded yet.", "The token page didn't open.")
	}
}

func studioVisualTab(t *testing.T, host *webkit.TestStudio, label string) {
	t.Helper()
	name, _ := json.Marshal(label)
	webkit.WaitFor(t, label+" tab", func() bool {
		return host.Left(`const tab = [...document.querySelectorAll('[role=tab]:enabled')]
			.find(b => b.textContent.split(' · ')[0] === `+string(name)+`);
			if (!tab) return ''; if (tab.getAttribute('aria-selected') !== 'true') tab.click(); return 'open';`) == "open"
	})
}

const playVisualRecipe = `{
  "name":"deploy-key", "title":"Create a deployment token", "service":"orchard", "version":1,
  "credential":"fine-grained-token", "origin":"https://guide.test",
  "routes":["/play/sign-in","/play/token","/play/two-markers","/play/both","/play/access","/play/confirm","/play/result"],
  "open":"https://guide.test/play/token", "languages":["en"],
  "states":[{"id":"sign-in","label":"Sign in to Orchard","recognize":{"role":"heading","text":"Sign in to Orchard"},"byHand":"Continue from the sign-in page."}],
  "steps":[
    {"id":"name","label":"Token name","recognize":{"named":"token_name"},
     "read":{"name":{"kind":"match","control":{"named":"token_name"},"app":"tokenName"}},
     "fill":[{"field":"name","label":"Token name","control":{"named":"token_name"},"set":"text","app":"tokenName","reading":"name"}],
     "done":[{"reading":"name","op":"equals"}],"byHand":"Type the token name on the page."},
    {"id":"access","label":"Repository access","recognize":{"role":"heading","text":"Repository access"},
     "read":{"scope":{"kind":"selection","control":{"named":"repository_access"},"options":{"public":"Public repositories","all":"All repositories"}}},
     "fill":[{"field":"scope","label":"Repository access","control":{"named":"repository_access"},"set":"option","option":"All repositories","reading":"scope"}],
     "done":[{"reading":"scope","op":"equals","value":"all"}],"byHand":"Choose All repositories."}
  ]}`

func playVisualPage(w http.ResponseWriter, r *http.Request) bool {
	if r.URL.Path == "/play/token" {
		if _, err := r.Cookie("orchard_session"); err != nil {
			http.Redirect(w, r, "/play/sign-in", http.StatusFound)
			return true
		}
	}
	if r.URL.Path == "/play/signed-in" {
		http.SetCookie(w, &http.Cookie{Name: "orchard_session", Value: "signed_in", Path: "/", Secure: true})
		http.Redirect(w, r, "/", http.StatusFound)
		return true
	}
	const field = `<label>Token name * <input name="token_name" required></label>`
	const access = `<h2>Repository access</h2><label id="access-label">Repository access <select name="repository_access" aria-labelledby="access-label"><option value="public">Public repositories</option><option value="all">All repositories</option></select><span hidden>Fixture hidden label text</span></label>`
	const accessLink = `<p><a href="/play/access">Repository access</a></p>`
	pages := map[string]string{
		"/play/sign-in":       `<h1>Sign in to Orchard</h1><p>You are signed out.</p><a href="https://idp.test/play/authorize">Continue to sign in</a>`,
		"/play/authorize":     `<h1>Orchard sign-in</h1><a href="https://guide.test/play/signed-in">Continue to Orchard</a>`,
		"/":                   `<h1>Orchard</h1><a href="/settings">Settings</a>`,
		"/settings":           `<h1>Settings</h1><a href="/settings/developer">Developer settings</a>`,
		"/settings/developer": `<h1>Developer settings</h1><a href="/settings/tokens">Fine-grained tokens</a>`,
		"/settings/tokens":    `<h1>Fine-grained tokens</h1><a href="/play/token">New fine-grained token</a>`,
		"/play/two-markers":   `<h1>New fine-grained token</h1><form>` + field + `</form><form>` + field + `</form><p><a href="/play/token">Back to the token form</a></p>`,
		"/play/token":         `<h1>New fine-grained token</h1><form>` + field + `</form><p><a href="/settings">Settings</a></p><p><a href="/play/both">Advanced settings</a></p><p><a href="/play/two-markers">A second token form</a></p>`,
		"/play/both":          `<h1>New fine-grained token</h1><form>` + field + access + `</form>` + accessLink,
		"/play/access":        `<h1>New fine-grained token</h1><form>` + access + `</form><p><a href="/play/confirm">Review access</a></p><p><a href="/settings">Settings</a></p>`,
		"/play/result":        `<h1>Check the result</h1><p>Review what was sent before you continue.</p>`,
		// The hidden WKWebView snapshot does not paint the system focus ring.
		// Paint its focused control in the fixture so both outlines are visible.
		"/play/confirm": `<h1>Confirm token settings</h1><button id="open-review" onclick="document.querySelector('dialog').showModal()">Review</button>
			<dialog><style>dialog [data-fixture-focus] { outline: 2px solid #1468cc; outline-offset: 2px; }</style>
			<h2>Review access</h2><p>Review the access you selected.</p><div style="display:flex;gap:12px">
			<button autofocus onclick="this.closest('dialog').close()">Cancel</button><button>Continue</button></div></dialog>`,
	}
	body, ok := pages[r.URL.Path]
	if !ok {
		return false
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprint(w, `<!doctype html><html lang="en"><title>Orchard</title><style>body{font:16px system-ui;padding:32px;} form > label {display:block;margin-block:12px} input,select{font:inherit}</style>`+body)
	return true
}
