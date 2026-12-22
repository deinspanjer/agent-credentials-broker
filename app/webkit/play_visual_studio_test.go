//go:build studio

package webkit_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/deinspanjer/agent-credentials-broker/app"
	"github.com/deinspanjer/agent-credentials-broker/app/webkit"
	"github.com/deinspanjer/agent-credentials-broker/internal/guide"
	"github.com/deinspanjer/agent-credentials-broker/internal/studio"
)

// Run with STUDIO_WINDOW_SCREENSHOTS set to an absolute directory. Keep the
// native panel, guide, and provider page in the same image for review.
func TestStudioPlayVisualWalk(t *testing.T) {
	out := os.Getenv("STUDIO_WINDOW_SCREENSHOTS")
	if !filepath.IsAbs(out) {
		t.Skip("set STUDIO_WINDOW_SCREENSHOTS to render the fixture walk")
	}
	if err := os.MkdirAll(out, 0755); err != nil {
		t.Fatal(err)
	}
	clone := studioClone(t)
	var host *webkit.TestStudio
	var window *webkit.GuideWindow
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
	}, t, playVisualPage)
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
		if got := left(`const button = [...document.querySelectorAll('button')].find(b => !b.hidden && b.textContent === ` + string(labelJSON) + `); if (!button) return "missing"; button.click(); return "clicked"`); got != "clicked" {
			t.Fatalf("cannot click %s: %s", label, got)
		}
	}
	waitPanel := func(want string) {
		t.Helper()
		webkit.WaitFor(t, want, func() bool { return strings.Contains(left(`return document.body.innerText`), want) })
	}
	panel := func() string { return left(`return document.querySelector('#screen').innerText`) }
	shot := func(name, wantPanel, wantGuide string) {
		t.Helper()
		waitPanel(wantPanel)
		webkit.WaitFor(t, "the play controls to settle", func() bool {
			return left(`return String(!!document.querySelector('.play-header button:not([hidden]):enabled'))`) == "true"
		})
		webkit.WaitFor(t, wantGuide, func() bool {
			return strings.Contains(webkit.EvalStrip(window, `return document.body.innerText`), wantGuide)
		})
		data, err := host.Snapshot()
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(out, "play-window-"+name+".png"), data, 0644); err != nil {
			t.Fatal(err)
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
	send("studio.explore", `{"address":"https://guide.test/play/sign-in"}`)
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
		click("Take in")
		waitPanel("Draft updated from recipe.json.")
	}
	take()
	shot("signed-out", "This page is the interruption “Sign in to Orchard”.", "Sign in to Orchard")
	click("Play")
	waitPanel("The play expects step 1 “Token name”.")
	shot("interruption", "This page is the interruption “Sign in to Orchard”.", "Continue from the sign-in page.")
	goTo("https://idp.test/play/authorize")
	shot("other-origin", "This page is on another site.", "It continues when the page returns to guide.test")
	goTo("https://guide.test/play/settings")
	shot("between", "Go on to the page that shows it.", "The page shows no open step")
	if strings.Contains(panel(), "not found") {
		t.Fatal("the closed disclosure exposes a failure between steps")
	}
	left(`document.querySelector('.play-marker summary').click(); return 1`)
	shot("between-expanded", "Marker: the field named “token_name” · not found.", "The page shows no open step")
	goTo("/play/two-markers")
	shot("ambiguous-marker", "found 2", "The page shows no open step")
	if got := strings.Count(panel(), "the field named “token_name”"); got != 1 {
		t.Fatalf("the marker locator appeared %d times in its diagnosis", got)
	}
	marker := recipe.Steps[0].Recognize
	marker.Within = &guide.Matcher{CSS: "form"}
	webkit.EvalPage(window, `document.querySelectorAll('input')[1].name = 'other'; return 1`)
	take()
	shot("ambiguous-container", "2 matching containers", "The page shows no open step")
	marker.Within = nil
	take()
	goTo("/off-route")
	shot("off-route", "Check the guide's routes in the recipe file", "The guide fills nothing on this page.")
	goTo("/play/token")
	shot("form", "found once · not set yet", "0 of 1 set")
	webkit.PressStripForTest(window)
	shot("first-done", "Step 1 “Token name” is done on this page.", "The page shows no open step")
	if !strings.Contains(panel(), "Continue until the next step appears.") {
		t.Fatal("the play did not say what to do after the first step passed")
	}
	left(`document.querySelector('.play-mark').scrollIntoView({block: 'center'}); return 1`)
	shot("scrolled-progress", "passed earlier", "The page shows no open step")

	step := recipe.Steps[0]
	step.Read["name"].Control.Named = "missing_name"
	step.Fill[0].Control.Named = "missing_name"
	take()
	shot("take-in-result", "Found no field named “missing_name”", "0 of 1 set")
	if got := left(`return document.activeElement.id + '|' + document.querySelector('#screen').scrollTop`); got != "what-the-guide-sees-on-this-page|0" {
		t.Fatalf("Take in left the report out of view: %s", got)
	}
	if !strings.Contains(panel(), "Marker: Token name field · found once") || strings.Contains(panel(), "Token name *") {
		t.Fatalf("the marker was lost or the name was not cleaned: %s", panel())
	}
	if got := left(`const row = document.querySelector('#outline').closest('section').querySelector('ol > li'); row.scrollIntoView({block: 'center'}); return row.innerText`); got != "Token name expected" {
		t.Fatalf("the edited step's outline did not clear its pass: %s", got)
	}
	shot("take-in-outline", "Draft updated from recipe.json. 2 steps.", "0 of 1 set")
	left(`document.querySelector('#screen').scrollTop = 0; return 1`)
	step.Read["name"].Control.Named = "token_name"
	step.Fill[0].Control.Named = "token_name"
	take()
	waitPanel("Step 1 “Token name” is done on this page.")
	goTo("/play/both")
	shot("earlier-incomplete", "Step 1 no longer passes on this page.", "0 of 1 set")
	goTo("/play/access")
	shot("next-step", "Fills, Reads: Repository access menu", "2. Repository access")
	if strings.Contains(panel(), "Repository access Public repositories") || strings.Contains(panel(), "Fixture hidden label text") {
		t.Fatal("the select's name included its options or hidden text")
	}
	webkit.PressStripForTest(window)
	shot("complete", "The play has seen every step pass.", "The page shows no open step")
	click("Play again")
	shot("restarted", "Passed over step 1 “Token name”", "The page shows no open step")
	click("End play")
	webkit.WaitFor(t, "End play to restore the Play button and clear progress", func() bool {
		return left(`return String([...document.querySelectorAll('.play-header button')].some(b => b.textContent === 'Play' && !b.disabled) && !document.querySelector('.play-mark'))`) == "true"
	})
	shot("ended", "Step 2 “Repository access” is done on this page.", "The page shows no open step")

	recipe.Steps = append(recipe.Steps, &guide.Step{
		ID: "review", Label: "Review access",
		Recognize: &guide.Matcher{Role: "heading", Text: "Review access"},
		Next:      &guide.Next{Label: "Continue", Control: &guide.Matcher{Role: "button", Text: "Continue"}},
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
	shot("modal", "Next: Continue button", "3. Review access")
}

const playVisualRecipe = `{
  "name":"deploy-key", "title":"Create a deployment token", "service":"orchard", "version":1,
  "credential":"fine-grained-token", "origin":"https://guide.test", "routes":["/play/*"],
  "open":"https://guide.test/play/sign-in", "languages":["en"],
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
	const field = `<label>Token name * <input name="token_name" required></label>`
	const access = `<h2>Repository access</h2><label id="access-label">Repository access <select name="repository_access" aria-labelledby="access-label"><option value="public">Public repositories</option><option value="all">All repositories</option></select><span hidden>Fixture hidden label text</span></label>`
	const accessLink = `<p><a href="/play/access">Repository access</a></p>`
	pages := map[string]string{
		"/play/sign-in":     `<h1>Sign in to Orchard</h1><p>You are signed out.</p><a href="https://idp.test/play/authorize">Continue to sign in</a>`,
		"/play/authorize":   `<h1>Orchard sign-in</h1><a href="https://guide.test/play/settings">Continue to Orchard</a>`,
		"/play/settings":    `<h1>Settings</h1><a href="/play/two-markers">Developer settings</a>`,
		"/play/two-markers": `<h1>Developer settings</h1><form>` + field + `</form><form>` + field + `</form><p><a href="/off-route">Token settings</a></p>`,
		"/off-route":        `<h1>Token settings</h1>` + field + `<p><a href="/play/token">New fine-grained token</a></p>`,
		"/play/token":       `<h1>New fine-grained token</h1><form>` + field + `</form><p><a href="/play/both">Advanced settings</a></p>`,
		"/play/both":        `<h1>New fine-grained token</h1><form>` + field + access + `</form>` + accessLink,
		"/play/access":      `<h1>New fine-grained token</h1><form>` + access + `</form><p><a href="/play/confirm">Review access</a></p>`,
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
