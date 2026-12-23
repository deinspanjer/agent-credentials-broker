//go:build studio

package webkit_test

import (
	"encoding/json"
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

func TestStudioRepairVisualWalk(t *testing.T) {
	out := os.Getenv("STUDIO_WINDOW_SCREENSHOTS")
	if !filepath.IsAbs(out) {
		t.Skip("set STUDIO_WINDOW_SCREENSHOTS to render the fixture walk")
	}
	if err := os.MkdirAll(out, 0755); err != nil {
		t.Fatal(err)
	}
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
	host = webkit.OpenStudioWithResponse(webkit.Studio{
		Title: "Guide studio", Page: "index.html", Files: os.DirFS("../../cmd/guide-studio/ui"),
		Handle: router.Handle, BackToHome: controls.BackToHome,
	}, t, func(w http.ResponseWriter, r *http.Request) bool {
		if r.URL.Path != "/play/token" {
			return playVisualPage(w, r)
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><html lang="en"><title>Orchard</title>
<style>body{font:16px system-ui;padding:32px}form>label{display:block;margin:12px 0}input{font:inherit}</style>
<h1>New fine-grained token</h1><form action="/settings/tokens" onsubmit="return false">
<label>Token name <input name="token_name"></label></form>
<section id="access"><h2>Repository access</h2><label>Access <select name="repository_access">
<option>Public repositories</option><option>All repositories</option></select></label></section>`))
		return true
	})
	action := func(message string) {
		t.Helper()
		if reply := router.Handle([]byte(message)); !strings.HasPrefix(string(reply), `{"result":`) {
			t.Fatalf("fixture action failed: %s", reply)
		}
	}
	waitPanel := func(text string) {
		t.Helper()
		webkit.WaitFor(t, text, func() bool { return strings.Contains(host.Left(`return document.body.innerText`), text) })
	}
	click := func(label string) {
		t.Helper()
		value, _ := json.Marshal(label)
		webkit.WaitFor(t, "enabled "+label, func() bool {
			return host.Left(`const b=[...document.querySelectorAll('button:not([hidden]):enabled')].find(b=>b.textContent===`+string(value)+`); if (!b) return 'missing'; b.click(); return 'clicked'`) == "clicked"
		})
	}
	shot := func(name, panelWords, stripWords string) {
		t.Helper()
		webkit.WaitFor(t, "strip showing "+stripWords, func() bool {
			text := webkit.EvalStrip(window, `return document.body.innerText`)
			for _, words := range strings.Split(stripWords, "|") {
				if !strings.Contains(text, words) {
					return false
				}
			}
			return true
		})
		// The navigation and work refresh can redraw the panel in succession.
		// Hidden WebKit views do not deliver animation frames, so wait for
		// successive laid-out reads of the actual text before taking the image.
		var previous string
		webkit.WaitFor(t, panelWords+" in the settled panel", func() bool {
			text := host.Left(`document.body.getBoundingClientRect(); return document.body.innerText`)
			stable := text == previous
			previous = text
			return stable && strings.Contains(text, panelWords)
		})
		data, err := host.Snapshot()
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(out, "repair-window-"+name+".png"), data, 0644); err != nil {
			t.Fatal(err)
		}
	}
	openMarker := func() {
		t.Helper()
		webkit.WaitFor(t, "marker disclosure", func() bool {
			return host.Left(`const d=document.querySelector('details.play-marker'); if (!d) return '';
				d.open = true; return 'open'`) == "open"
		})
	}
	outline := func(selector string) {
		t.Helper()
		value, _ := json.Marshal(selector)
		webkit.EvalPage(window, `document.querySelector(`+string(value)+`).dispatchEvent(
			new MouseEvent('mousemove',{bubbles:true,cancelable:true})); return 1`)
		webkit.WaitFor(t, "solid outline around the fixture element", func() bool {
			return webkit.EvalPage(window, `return String(!!document.querySelector('[data-guide-studio="pick"]'))`) == "true"
		})
	}
	follow := func(target string) {
		t.Helper()
		href, _ := json.Marshal(target)
		webkit.WaitFor(t, "fixture link "+target, func() bool {
			return webkit.EvalPage(window, `const link=[...document.links].find(a=>a.getAttribute('href')===`+string(href)+`); if (!link) return ""; link.click(); return "clicked"`) == "clicked"
		})
	}

	waitPanel("Explore a site")
	action(`{"action":"studio.explore","body":{"address":"https://guide.test/play/sign-in"}}`)
	waitPanel("Start a guide")
	action(`{"action":"studio.draft.start","body":{"name":"deploy-key"}}`)
	waitPanel("Recipe file")
	click("Write out")
	waitPanel("Wrote the recipe")
	recipe, failures := guide.Parse([]byte(playVisualRecipe))
	if len(failures) != 0 {
		t.Fatal(failures)
	}
	step := recipe.Steps[0]
	step.Recognize = &guide.Matcher{Role: "heading", Text: "New fine-grained token"}
	step.Read["name"].Control = &guide.Matcher{Named: "missing_name"}
	step.Fill[0].Control = step.Read["name"].Control
	recipe.Steps[1].Recognize.Text = "Choose repository access"
	path := filepath.Join(clone, recipeHandoffPathForVisual)
	write := func() {
		t.Helper()
		data, err := guide.Format(recipe)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	write()
	click("Take in")
	waitPanel("Draft updated from recipe.json.")
	waitPanel("This page shows “Sign in to Orchard”.")
	click("Play")
	shot("signed-out", "This page shows “Sign in to Orchard”.", "Sign in to Orchard")
	follow("https://idp.test/play/authorize")
	follow("https://guide.test/")
	follow("/settings")
	follow("/settings/developer")
	follow("/settings/tokens")
	shot("off-routes", "Go on to the page that shows it.", "Open the token page.")
	follow("/play/token")
	const noOpenStep = "The guide can't find its next step on this page."
	const tokenStep = "1. Token name|Fill this step"
	const accessStep = "2. Repository access|Fill this step"
	shot("missing-part", "Found no field named “missing_name”.", tokenStep)

	click("Select on page")
	waitPanel("Click the Token name field")
	outline("[name=token_name]")
	shot("picking", "Cancel", tokenStep)
	webkit.EvalPage(window, `const h = document.querySelector('h1');
		const box = h.getBoundingClientRect();
		for (const type of ['mousemove','click']) h.dispatchEvent(new MouseEvent(type, {bubbles:true,cancelable:true,clientX:box.left+45,clientY:box.top+12})); return 1`)
	shot("refused", "That is not a text field.", tokenStep)

	webkit.EvalPage(window, `document.querySelector('[name=token_name]').click(); return 1`)
	waitPanel("Token name is now located by the field named")
	shot("repaired", "Fills, Reads: Token name field · found once · not set yet", tokenStep)
	host.Left(`document.querySelector('#work-message details > summary').click(); return 1`)
	shot("locator-choice", "Previous locator: the field named “missing_name”.", tokenStep)
	host.Left(`document.querySelector('#work-message details > summary').click(); return 1`)

	click("Take in")
	waitPanel("Fills, Reads: Token name field · found once")
	waitPanel("This page shows it.")
	shot("take-unchanged", "Nothing new in recipe.json: it matches the saved draft.", tokenStep)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	recipe, failures = guide.Parse(data)
	if len(failures) != 0 {
		t.Fatal(failures)
	}
	recipe.Steps[1].ByHand = "Choose All repositories on the page."
	write()
	click("Take in")
	waitPanel("Draft updated from recipe.json. 2 steps.")
	waitPanel("Fills, Reads: Token name field · found once")
	waitPanel("This page shows it.")
	shot("take-edited", "Draft updated from recipe.json. 2 steps.", tokenStep)
	host.Left(`document.querySelector('#outline').scrollIntoView({block:'start'}); return 1`)
	shot("take-edited-outline", "Token name expected", tokenStep)
	host.Left(`document.querySelector('#screen').scrollTop = 0; return 1`)

	recipe.Steps[0].Recognize = &guide.Matcher{Role: "heading", Text: "Create a token"}
	write()
	click("Take in")
	waitPanel("Go on to the page that shows it.")
	openMarker()
	shot("marker-between", "Marker: the heading “Create a token” · not found.", noOpenStep)
	click("Select on page")
	waitPanel("Click anywhere in the form")
	outline("[name=token_name]")
	shot("marker-picking", "Click anywhere in the form", noOpenStep)
	webkit.EvalPage(window, `document.querySelector('[name=token_name]').click(); return 1`)
	waitPanel("This page shows it.")
	shot("marker-between-repaired", "the step's marker is now located by the form that posts", tokenStep)

	webkit.PressStripForTest(window)
	waitPanel("Continue until the next step appears.")
	const nextStep = "Step 1 is done. Next is step 2, “Repository access”. Continue on the page."
	shot("marker-finished-closed", "Step 1 “Token name” is done on this page.", nextStep)
	openMarker()
	shot("marker-finished", "Marker: the heading “Choose repository access” · not found.", nextStep)
	click("Select on page")
	waitPanel("Click something that only this step’s page has")
	webkit.EvalPage(window, `const field = document.querySelector('[name=token_name]');
		const box = field.getBoundingClientRect();
		for (const type of ['mousemove','click']) field.dispatchEvent(new MouseEvent(type, {bubbles:true,cancelable:true,clientX:box.right-5,clientY:box.top+8})); return 1`)
	shot("marker-reserved-form", "already uses this form", nextStep)
	webkit.EvalPage(window, `document.querySelector('#access h2').click(); return 1`)
	waitPanel("The play expects step 2 “Repository access”. This page shows it.")
	shot("marker-finished-repaired", "Repaired step 2 “Repository access”", accessStep)

	data, err = os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	recipe, failures = guide.Parse(data)
	if len(failures) != 0 {
		t.Fatal(failures)
	}
	recipe.Steps[0].Recognize = &guide.Matcher{Role: "heading", Text: "Choose your token name"}
	write()
	click("Take in")
	waitPanel("Draft updated from recipe.json. 2 steps.")
	openMarker()
	waitPanel("Marker: the heading “Choose your token name”")
	click("Play again")
	shot("marker-passed-over", "Passed over step 1 “Token name”: its marker was not found.", accessStep)
	click("Select on page")
	waitPanel("Click")
	// Leave the input unfilled so the repaired first step becomes current.
	webkit.EvalPage(window, `document.querySelector('[name=token_name]').value=''; document.querySelector('h1').click(); return 1`)
	waitPanel("The play expects step 1 “Token name”. This page shows it.")
	shot("marker-passed-over-repaired", "Repaired step 1 “Token name”", tokenStep)
}

const recipeHandoffPathForVisual = ".studio/handoff/guide.test/deploy-key/recipe.json"
