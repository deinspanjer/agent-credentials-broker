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
	"github.com/deinspanjer/agent-credentials-broker/internal/studio"
)

func TestStudioCombinedDemo(t *testing.T) {
	const form = "/settings/personal-access-tokens/new"
	const site = "https://guide.test"
	const field = `[name="user_programmatic_access[name]"]`
	recipe, err := os.ReadFile("../../testdata/studio-demo/demo-repair.json")
	if err != nil {
		t.Fatal(err)
	}
	store := filepath.Join(t.TempDir(), "store")
	t.Setenv("GUIDE_STUDIO_STATE", store)
	draft := filepath.Join(store, "drafts", "guide.test", "demo-repair")
	if err := os.MkdirAll(draft, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(draft, "recipe.json"),
		[]byte(strings.ReplaceAll(string(recipe), "https://github.com", site)), 0600); err != nil {
		t.Fatal(err)
	}

	var host *webkit.TestStudio
	opened := make(chan *webkit.GuideWindow, 1)
	controls, err := studio.NewControls(studioClone(t), store, false, time.After,
		studio.GuideOpener(func(g webkit.StudioGuide) *webkit.GuideWindow {
			win := host.Open(g, webkit.NewRecorder())
			opened <- win
			return win
		}))
	if err != nil {
		t.Fatal(err)
	}
	host = webkit.OpenStudioWithResponse(webkit.Studio{
		Title: "Guide studio", Page: "index.html", Files: os.DirFS("../../cmd/guide-studio/ui"),
		Handle: app.NewRouter(controls.Actions).Handle, BackToHome: controls.BackToHome, TypedAddress: studio.TypedAddress,
	}, t, func(w http.ResponseWriter, r *http.Request) bool {
		if r.Method != "GET" {
			t.Error("the demo submitted a request")
			w.WriteHeader(http.StatusMethodNotAllowed)
			return true
		}
		w.Header().Set("Cache-Control", "no-store")
		switch r.URL.Path {
		case form:
			if _, err := r.Cookie("demo"); err != nil {
				http.Redirect(w, r, "/login", http.StatusFound)
				return true
			}
			fmt.Fprint(w, `<!doctype html><html lang="en"><h1>New fine-grained personal access token</h1>
				<form action="/settings/tokens" method="post">
				<label for="token-name">Token name</label>
				<input id="token-name" name="user_programmatic_access[name]">
				<h2>Expiration</h2><select id="token-expiration" aria-label="Expiration"><option>30 days</option></select>
				<h2>Repository access</h2><p>Public repositories</p>
				<button>Generate token</button></form><a href="/settings">Settings</a>`)
		case "/login":
			fmt.Fprint(w, `<!doctype html><html lang="en"><h1>Sign in to GitHub</h1>
				<a href="https://idp.test/demo-sign-in">Continue to sign in</a>`)
		case "/demo-sign-in":
			fmt.Fprint(w, `<!doctype html><html lang="en"><h1>Fixture identity provider</h1>
				<a href="https://guide.test/demo-return">Return to the form</a>`)
		case "/demo-return":
			http.SetCookie(w, &http.Cookie{Name: "demo", Value: "signed-in", Path: "/", Secure: true})
			http.Redirect(w, r, form, http.StatusFound)
		case "/settings":
			fmt.Fprint(w, `<!doctype html><html lang="en"><h1>Settings</h1>`)
		default:
			return false
		}
		return true
	})
	click := func(label string) {
		t.Helper()
		text, _ := json.Marshal(label)
		webkit.WaitFor(t, "the button "+label, func() bool {
			return host.Left(`const button = [...document.querySelectorAll('button:enabled')]
				.find(b => b.getClientRects().length && (b.getAttribute('aria-label') === `+string(text)+`
					|| b.textContent === `+string(text)+`)); if (!button) return ''; button.click(); return 'clicked'`) == "clicked"
		})
	}
	waitPanel := func(text string) {
		t.Helper()
		webkit.WaitFor(t, text, func() bool {
			return strings.Contains(host.Left(`return document.body.innerText`), text)
		})
	}
	click("Open Repair the fine-grained token form")
	var window *webkit.GuideWindow
	select {
	case window = <-opened:
	case <-time.After(10 * time.Second):
		t.Fatal("the isolated draft did not open")
	}
	waitBar(t, host, site+"/login", "", "")
	loginRevision := window.DocumentRevision()
	click("Play")
	webkit.WaitFor(t, "Play's redirect back to sign-in", func() bool {
		return window.DocumentRevision() != 0 && window.DocumentRevision() != loginRevision && window.Address() == site+"/login"
	})
	webkit.EvalPage(window, `document.links[0].click(); return 1`)
	waitBar(t, host, "https://idp.test/demo-sign-in", "", "")
	webkit.EvalPage(window, `document.links[0].click(); return 1`)
	waitBar(t, host, site+form, "", "")
	waitPanel("1 field needs repair.")

	webkit.EvalPage(window, `document.links[0].click(); return 1`)
	waitBar(t, host, site+"/settings", "", "")
	webkit.WaitFor(t, "the strip's return to the form", func() bool {
		return webkit.EvalStrip(window, `const button = document.querySelector('#button');
			if (button.hidden || button.textContent !== 'Open the token page') return '';
			button.click(); return 'clicked'`) == "clicked"
	})
	waitBar(t, host, site+form, "", "")
	goFromBar(t, host, "guide.test/settings")
	waitBar(t, host, site+"/settings", "", "")
	click("Play again")
	waitBar(t, host, site+form, "", "")
	waitPanel("1 field needs repair.")
	if got := webkit.EvalPage(window, `return document.cookie`); got != "demo=signed-in" {
		t.Fatalf("Play again lost the fixture sign-in: %q", got)
	}

	click("Select on page")
	waitPanel("Click the Token name")
	webkit.EvalPage(window, `const label = document.querySelector('label[for="token-name"]');
		const r = label.getBoundingClientRect();
		label.dispatchEvent(new MouseEvent('click', { bubbles:true, cancelable:true, clientX:r.x+4, clientY:r.y+4 })); return 1`)
	waitPanel("Token name · repaired")
	webkit.PressStripForTest(window)
	webkit.WaitFor(t, "the repaired name to fill", func() bool {
		return strings.HasPrefix(webkit.EvalPage(window, `return document.querySelector('`+field+`').value`), "guide-studio test ")
	})
	waitPanel("The guide skipped step 2 “Expiration”")
	click("Select on page")
	waitPanel("Click anywhere in the form for “Expiration”.")
	webkit.EvalPage(window, `document.querySelector('#token-expiration').click(); return 1`)
	waitPanel("The guide now recognizes “Expiration”.")
	if window.Address() != site+form {
		t.Fatalf("repair left the unsubmitted form: %s", window.Address())
	}
	// A typed load during an active play is navigation, not a restart.
	click("Select again")
	waitPanel("Click anywhere in the form for “Expiration”.")
	goFromBar(t, host, "guide.test/settings")
	waitBar(t, host, site+"/settings", "", "")
	webkit.WaitFor(t, "the new document without the old page's selection", func() bool {
		return !strings.Contains(host.Left(`return document.body.innerText`), "Click anywhere in the form")
	})
	reply := app.NewRouter(controls.Actions).Handle([]byte(`{"action":"studio.work"}`))
	var work struct {
		Result struct {
			Play struct {
				Expects int
				Steps   []string
			}
		}
	}
	if err := json.Unmarshal(reply, &work); err != nil {
		t.Fatal(err)
	}
	if play := work.Result.Play; play.Expects != 2 || len(play.Steps) != 3 || play.Steps[0] != "passed" {
		t.Fatalf("typed navigation changed the play: %+v", play)
	}
}
