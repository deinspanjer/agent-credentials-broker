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
<label>Token name <input name="token_name"></label></form><p><a href="/play/access">Repository access</a></p>`))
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
	shot := func(name, panelWords string) {
		t.Helper()
		waitPanel(panelWords)
		waitForStrip(t, window, "1. Token name|Fill this step")
		data, err := host.Snapshot()
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(out, "repair-window-"+name+".png"), data, 0644); err != nil {
			t.Fatal(err)
		}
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
	waitPanel("This page is the interruption “Sign in to Orchard”.")
	click("Play")
	follow("https://idp.test/play/authorize")
	follow("https://guide.test/play/settings")
	follow("/play/two-markers")
	follow("/off-route")
	follow("/play/token")
	shot("missing-part", "Found no field named “missing_name”.")

	click("Point at it")
	waitPanel("Click the element on the page")
	webkit.EvalPage(window, `document.querySelector('[name=token_name]').dispatchEvent(new MouseEvent('mousemove',{bubbles:true,cancelable:true})); return 1`)
	webkit.WaitFor(t, "solid outline around the fixture field", func() bool {
		return webkit.EvalPage(window, `return String(!!document.querySelector('[data-guide-studio="pick"]'))`) == "true"
	})
	shot("picking", "To stop, press Escape or choose Cancel.")
	webkit.EvalPage(window, `document.querySelector('h1').click(); return 1`)
	shot("refused", "The guide cannot type into this element.")

	click("Point at it")
	waitPanel("Click the element on the page")
	webkit.EvalPage(window, `document.querySelector('[name=token_name]').click(); return 1`)
	shot("repaired", "Fills, Reads: Token name field · found once")
	waitPanel("Repaired step 1 “Token name”")
	host.Left(`document.querySelector('#work-message details > summary').click(); return 1`)
	shot("locator-choice", "Previous locator: the field named “missing_name”.")
	host.Left(`document.querySelector('#work-message details > summary').click(); return 1`)

	click("Take in")
	waitPanel("Fills, Reads: Token name field · found once")
	shot("take-unchanged", "Nothing new in recipe.json: it matches the saved draft.")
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
	shot("take-edited", "Draft updated from recipe.json. 2 steps.")
}

const recipeHandoffPathForVisual = ".studio/handoff/guide.test/deploy-key/recipe.json"
