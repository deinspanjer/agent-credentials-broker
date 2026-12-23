//go:build studio

package webkit_test

import (
	"encoding/json"
	"fmt"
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

func TestStudioSelectionVisualWalk(t *testing.T) {
	out := os.Getenv("STUDIO_WINDOW_SCREENSHOTS")
	if !filepath.IsAbs(out) {
		t.Skip("set STUDIO_WINDOW_SCREENSHOTS to render the selection walk")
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
	host = webkit.OpenStudioForTest(webkit.Studio{
		Title: "Guide studio", Page: "index.html", Files: os.DirFS("../../cmd/guide-studio/ui"),
		Handle: router.Handle, BackToHome: controls.BackToHome,
	}, t)
	waitPanel := func(words string) {
		t.Helper()
		var previous string
		webkit.WaitFor(t, words, func() bool {
			text := host.Left(`document.body.getBoundingClientRect(); return document.body.innerText`)
			settled := text == previous
			previous = text
			return settled && strings.Contains(text, words)
		})
	}
	click := func(words string) {
		t.Helper()
		label, _ := json.Marshal(words)
		webkit.WaitFor(t, words+" button", func() bool {
			return host.Left(`const button = [...document.querySelectorAll('button:enabled')].find(b => b.getClientRects().length && b.textContent === `+string(label)+`);
				if (!button) return ""; button.click(); return "clicked"`) == "clicked"
		})
	}
	event := func(selector, event string, inset float64) {
		t.Helper()
		if result := webkit.EvalPage(window, fmt.Sprintf(`
			const el = document.querySelector(%q);
			const rect = el.getBoundingClientRect();
			const x = rect.left + rect.width * %f, y = rect.top + rect.height / 2;
			document.elementFromPoint(x, y).dispatchEvent(new MouseEvent(%q, {bubbles:true,cancelable:true,clientX:x,clientY:y}));
			return "sent";`, selector, inset, event)); result != "sent" {
			t.Fatalf("%s on %s: %s", event, selector, result)
		}
	}
	shot := func(name, words string) {
		t.Helper()
		waitPanel(words)
		data, err := host.Snapshot()
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(out, "selection-window-"+name+".png"), data, 0644); err != nil {
			t.Fatal(err)
		}
	}

	waitPanel("Explore a site")
	for _, message := range []string{
		`{"action":"studio.explore","body":{"address":"https://guide.test/cases/selection"}}`,
		`{"action":"studio.draft.start","body":{"name":"deploy-key"}}`,
	} {
		if reply := router.Handle([]byte(message)); !strings.HasPrefix(string(reply), `{"result":`) {
			t.Fatalf("fixture action failed: %s", reply)
		}
	}
	waitPanel("Recipe file")
	click("Write out")
	waitPanel("Wrote the recipe")
	recipe, failures := guide.Parse([]byte(playVisualRecipe))
	if len(failures) != 0 {
		t.Fatal(failures)
	}
	recipe.Open, recipe.Routes, recipe.Steps = "https://guide.test/cases/selection", []string{"/cases/selection"}, recipe.Steps[:1]
	recipe.States = nil
	step := recipe.Steps[0]
	step.Label = "Fine-grained token form"
	step.Recognize = &guide.Matcher{Role: "heading", Text: "New fine-grained token"}
	expiry := &guide.Matcher{CSS: "#missing-expiry"}
	step.Fill = append(step.Fill, &guide.Fill{Field: "expiry", Label: "Expiration", Control: expiry, Set: guide.SetOption, Option: "7 days", Reading: "expiry"})
	step.Read["expiry"] = &guide.Reading{Kind: guide.ReadSelection, Control: expiry, Options: map[string]string{"seven": "7 days"}}
	step.Done = append(step.Done, &guide.Condition{Reading: "expiry", Op: guide.OpEquals, Value: "seven"})
	write := func() {
		t.Helper()
		data, err := guide.Format(recipe)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(clone, recipeHandoffPathForVisual), data, 0600); err != nil {
			t.Fatal(err)
		}
		click("Take in")
		waitPanel("Draft updated from recipe.json.")
	}
	write()
	studioVisualTab(t, host, "This page")
	click("Play")
	waitPanel("Fine-grained token form")
	click("Select on page")
	shot("marked", "The page marks 2 controls")
	event("#token-expiry .inside", "mousemove", .8)
	shot("hover-wrapper", "Click Expiration on the page")
	event("#settings", "mousemove", .95)
	shot("shared-space", "Click Expiration on the page")
	event("h1", "mousemove", .2)
	event("h1", "click", .2)
	shot("wrong-control", "That is not a menu or a group of choices.")
	event("#menu-17", "mousemove", .5)
	event("#menu-17", "click", .5)
	shot("unusable-menu", "If that is Expiration, edit the recipe file; otherwise select Expiration.")
	event("#expiry-label", "click", .5)
	shot("repaired", "Expiration · repaired")
	click("Play again")
	click("Select again")
	shot("select-again", "Click Expiration on the page")
	click("Cancel")
	webkit.EvalPage(window, `window.originalExpiry = document.querySelector('#token-expiry');
		originalExpiry.insertAdjacentHTML('afterend', '<select id="token-expiry"><option>30 days</option></select>');
		originalExpiry.remove(); return 1`)
	webkit.PressStripForTest(window)
	shot("fill-option-stop", "This menu has no “7 days”.")
	webkit.EvalPage(window, `const menu = document.querySelector('#token-expiry');
		menu.add(new Option('7 days')); menu.value = '7 days'; return 1`)
	shot("fill-option-stop-cleared", "Expiration · set correctly")
	webkit.EvalPage(window, `const menu = document.querySelector('#token-expiry');
		menu.replaceWith(originalExpiry); return 1`)
	// The remaining shots show the restored menu, not the completed fill.
	webkit.WaitFor(t, "the strip to read the restored menu", func() bool {
		return strings.Contains(webkit.EvalStrip(window, `return document.body.innerText`), "1 of 2 set")
	})
	waitPanel("Expiration · repaired")

	webkit.EvalPage(window, `const more = document.createElement('div');
		for (let i=0;i<13;i++) { const el = document.createElement('button'); el.type='button'; el.id='menu-'+String.fromCharCode(97+i);
		  el.setAttribute('aria-haspopup','true'); el.textContent='More'; more.append(el); }
		document.body.append(more); return 1`)
	click("Select again")
	shot("many-controls", "Move the pointer over the page")
	click("Cancel")
	webkit.EvalPage(window, `for (const menu of document.querySelectorAll('[aria-haspopup]')) if(!menu.closest('#token-expiry')) menu.remove();
		const owner = document.querySelector('#token-expiry button');
		owner.style.marginTop='1200px'; return 1`)
	click("Select again")
	shot("one-more-below", "The page marks 1 control")
	click("Cancel")
	webkit.EvalPage(window, `const menu = document.querySelector('#token-expiry button'); menu.style.marginTop = '';
		document.body.insertAdjacentHTML('beforeend', '<h2 style="margin-top:1000px">More token settings</h2>');
		window.scrollTo(0,document.body.scrollHeight); return 1`)
	click("Select again")
	shot("one-more-above", "The page marks 1 control")
	click("Cancel")
	webkit.EvalPage(window, `window.scrollTo(0,0); return 1`)
	webkit.EvalPage(window, `for (const menu of document.querySelectorAll('[aria-haspopup]')) menu.remove(); return 1`)
	click("Select again")
	shot("no-controls", "This page does not show a menu or a group of choices.")
	webkit.EvalPage(window, `document.querySelector('form > p').insertAdjacentHTML('beforeend',
		'<button id="menu-17" type="button" aria-haspopup="true">Custom</button>'); return 1`)
	click("Select again")
	shot("no-reliable-selector", "The guide can’t reliably find a menu or a group of choices on this page.")
	host.Left(`document.querySelector('#screen').scrollTop = 0; return 1`)
	studioVisualTab(t, host, "Captures")
	click("Mark a personal value")
	host.Left(`document.querySelector('#picker').scrollIntoView({block:'center'}); return 1`)
	event("h1", "mousemove", .2)
	shot("mark-personal-value", "Click the value on the page.")
	click("Cancel")
}
