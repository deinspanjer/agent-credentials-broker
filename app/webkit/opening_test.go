package webkit

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/deinspanjer/agent-credentials-broker/internal/guide"
)

func (s *session) openingSnapshot(name string) {
	s.t.Helper()
	out := os.Getenv("GUIDE_OPENING_SCREENSHOTS")
	if out == "" {
		return
	}
	dark := filepath.Base(out) == "dark"
	setGuideTestAppearance(s.win, dark)
	waitFor(s.t, "the guide strip's appearance", func() bool {
		return s.stripEval(`return String(matchMedia('(prefers-color-scheme: dark)').matches)`) == fmt.Sprint(dark)
	})
	data, err := snapshotGuide(s.win)
	if err != nil {
		s.t.Fatal(err)
	}
	if err := os.MkdirAll(out, 0755); err != nil {
		s.t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(out, name+".png"), data, 0644); err != nil {
		s.t.Fatal(err)
	}
}

func (s *session) stripEval(js string) string {
	s.t.Helper()
	select {
	case result := <-evalStrip(s.win, js):
		return result
	case <-time.After(10 * time.Second):
		s.t.Fatal("strip eval timed out")
		return ""
	}
}

func (s *session) openFromStrip(id string) {
	s.t.Helper()
	waitFor(s.t, "the visible "+id+" action", func() bool {
		return s.stripEval(`const control = document.getElementById(`+quote(id)+`);
			if (!control || control.hidden || control.textContent !== "Open the token page") return "hidden";
			control.click(); return "clicked";`) == "clicked"
	})
}

func TestTheStripOpensTheTokenPage(t *testing.T) {
	for _, throughLink := range []bool{false, true} {
		id := "button"
		if throughLink {
			id = "open"
		}
		t.Run(id, func(t *testing.T) {
			var requests atomic.Int32
			body := strings.Replace(tokenFormHTML(t), "</body>",
				`<script>window.submits = []; document.addEventListener('submit', () => window.submits.push("submit"))</script></body>`, 1)
			s := navigationFixture(t, map[string]http.HandlerFunc{
				"/tokens/new": func(w http.ResponseWriter, r *http.Request) {
					requests.Add(1)
					w.Header().Set("Cache-Control", "no-store")
					if _, err := r.Cookie("fixture_signed_in"); throughLink && err != nil {
						http.Redirect(w, r, "/sign-in-redirect", http.StatusFound)
						return
					}
					fmt.Fprint(w, body)
				},
				"/sign-in-redirect": func(w http.ResponseWriter, _ *http.Request) {
					fmt.Fprint(w, "<h1>Confirm your sign-in</h1>")
				},
			})
			if throughLink {
				s.waitStrip("a link after the sign-in redirect", func(strip guide.Strip) bool { return strip.OpenLink })
			} else {
				s.waitStep(2, guide.ButtonFill)
			}
			s.eval(`document.cookie = "fixture_signed_in=present; Path=/"; return 1`)
			if !throughLink {
				s.visit("/settings")
				s.waitStrip("the token page button", func(strip guide.Strip) bool { return strip.Button == guide.ButtonOpenPage })
			}
			before := requests.Load()
			waitFor(t, "the rendered navigation offer", func() bool {
				return s.stripEval(`return document.getElementById(`+quote(id)+`).textContent`) == guide.ButtonOpenPage
			})
			s.openingSnapshot("app-return-" + id)
			s.openFromStrip(id)
			s.waitStep(2, guide.ButtonFill)
			if got := requests.Load(); got != before+1 {
				t.Errorf("opening page requests = %d, want %d", got, before+1)
			}
			if got := s.eval(`return document.cookie + "|" + JSON.stringify([window.clicks, window.submits])`); got != "fixture_signed_in=present|[[],[]]" {
				t.Errorf("the new form's session or events changed: %s", got)
			}
		})
	}
}

func TestTheStripKeepsAPageAfterAForm(t *testing.T) {
	for _, tc := range []struct{ name, prepare, action, after string }{
		{"relayed", `document.querySelector('[value=all]').checked = true;
			document.getElementById('generate').addEventListener('click', () => location.assign('/tokens/created'));`, "", "/tokens/created"},
		{"submitted with a field open", `const form = document.querySelector("form");
			form.action = "/result"; form.onsubmit = null;
			form.insertAdjacentHTML("beforeend", '<button id="testSubmit" type="submit">Create</button>');`, `document.getElementById("testSubmit").click()`, "/result"},
		{"submitted to a new window", `const form = document.querySelector("form");
			form.action = "/result"; form.onsubmit = null; form.target = "_blank";
			form.insertAdjacentHTML("beforeend", '<button id="testSubmit" type="submit">Create</button>');`, `document.getElementById("testSubmit").click()`, "/result"},
		{"scripted with a field open", "", `location.assign('/tokens/created')`, "/tokens/created"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result := func(w http.ResponseWriter, _ *http.Request) {
				fmt.Fprint(w, `<!doctype html><html lang="en"><h1>Your new token</h1>`)
			}
			var requests atomic.Int32
			body := tokenFormHTML(t)
			s := navigationFixture(t, map[string]http.HandlerFunc{
				"/tokens/new": func(w http.ResponseWriter, _ *http.Request) {
					requests.Add(1)
					fmt.Fprint(w, body)
				},
				"/result": result, "/tokens/created": result,
			})
			s.waitStep(2, guide.ButtonFill)
			s.eval(tc.prepare + "; return 1")
			if tc.action == "" {
				s.waitStep(4, "Generate token")
				waitFor(t, "the rendered Generate token button", func() bool {
					return s.stripEval(`const button = document.getElementById("button");
						if (button.hidden || button.textContent !== "Generate token") return "hidden";
						button.click(); return "clicked"`) == "clicked"
				})
			} else {
				s.eval(tc.action + "; return 1")
			}
			s.waitStrip("the link below the warning to stay", func(strip guide.Strip) bool {
				return strip.OpenLink && strip.Button == "" && strings.Contains(strip.Status, "stay on it")
			})
			waitFor(t, "the strip's formerly occupied button to disappear", func() bool {
				return s.stripEval(`return String(document.getElementById('button').hidden && !document.getElementById('open').hidden)`) == "true"
			})
			s.openingSnapshot("app-after-" + strings.ReplaceAll(tc.name, " ", "-"))
			address := s.win.Address()
			if !strings.HasPrefix(address, "https://guide.test"+tc.after) {
				t.Fatalf("expected the intervening page, got %s", address)
			}
			s.stripEval(`const near = document.elementFromPoint(innerWidth - 106, 24); near.click(); return 1`)
			if requests.Load() != 1 || s.win.Address() != address {
				t.Fatal("a second click in the same place left the result page")
			}
		})
	}
}

func TestALoadFromTheStripThatFails(t *testing.T) {
	for _, id := range []string{"button", "open"} {
		t.Run(id, func(t *testing.T) {
			body := tokenFormHTML(t)
			var requests atomic.Int32
			s := navigationFixture(t, map[string]http.HandlerFunc{
				"/tokens/new": func(w http.ResponseWriter, r *http.Request) {
					n := requests.Add(1)
					w.Header().Set("Cache-Control", "no-store")
					if n != 1 {
						panic(http.ErrAbortHandler)
					}
					if id == "open" {
						http.Redirect(w, r, "/settings", http.StatusFound)
						return
					}
					fmt.Fprint(w, body)
				},
			})
			if id == "button" {
				s.waitStep(2, guide.ButtonFill)
				s.visit("/settings")
			}
			waitFor(t, "the retained settings document", func() bool { return s.eval(`return location.pathname`) == "/settings" })
			s.eval(`window.keptForFixture = true; return 1`)
			s.openFromStrip(id)
			s.waitStrip("the failed opening load", func(strip guide.Strip) bool {
				return strings.HasPrefix(strip.Status, "The token page didn't open.") &&
					strip.OpenLink == (id == "open") && strip.OpenButton == (id == "button")
			})
			waitFor(t, "the rendered failed opening load", func() bool {
				return strings.HasPrefix(s.stripEval(`return document.getElementById('status').textContent`), "The token page didn't open.")
			})
			s.openingSnapshot("app-failed-" + id)
			if got := s.eval(`return String(window.keptForFixture)`); got != "true" {
				t.Fatalf("the failure replaced the page: %s", got)
			}
			s.visit("/settings/developer")
			s.waitStrip("the next page clears the failure", func(strip guide.Strip) bool {
				return !strings.Contains(strip.Status, "didn't open.") &&
					(strip.OpenLink || strip.OpenButton)
			})
		})
	}
}

func TestThePageCannotPressTheStrip(t *testing.T) {
	s := open(t, testRecipe(t, "form.json"))
	s.waitStep(2, guide.ButtonFill)
	s.visit("/settings")
	s.waitStrip("the token page button", func(strip guide.Strip) bool { return strip.OpenButton })
	if got := s.eval(`return String(typeof window.webkit?.messageHandlers?.guide !== "undefined")`); got != "false" {
		t.Fatal("the provider page can send messages to the strip")
	}
}

func TestTheStripNamesAMissingOrAmbiguousStepAtTheOpeningAddress(t *testing.T) {
	for _, tc := range []struct{ name, edit string }{
		{"missing", `document.getElementById('name-heading').remove()`},
		{"ambiguous", `const heading = document.getElementById('name-heading'); heading.after(heading.cloneNode(true))`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := testRecipe(t, "form.json")
			r.Open = "https://guide.test/tokens/new"
			r.Steps = r.Steps[:1]
			s := open(t, r)
			s.waitStep(1, guide.ButtonFill)
			s.eval(tc.edit + `; return 1`)
			want := "The guide can't find step 1, “Name and expiry”, on this page. " + r.Steps[0].ByHand
			s.waitStrip("the named step and by-hand advice", func(s guide.Strip) bool {
				return s.Status == want && !s.OpenLink && s.Button == ""
			})
			waitFor(t, "the rendered by-hand advice", func() bool {
				return s.stripEval(`return document.getElementById("status").textContent`) == want
			})
			s.openingSnapshot("app-opening-" + tc.name + "-step")
		})
	}
}

func TestOpeningOffersAtTheGuideWindowsMinimumSize(t *testing.T) {
	if os.Getenv("GUIDE_OPENING_SCREENSHOTS") == "" {
		t.Skip("set GUIDE_OPENING_SCREENSHOTS to render the guide window")
	}
	for _, tc := range []struct {
		name    string
		recipe  string
		path    string
		prepare string
		reply   http.HandlerFunc
		want    string
	}{
		{
			name: "unknown-step", recipe: "wizard.json", path: "/wizard/2",
			prepare: "2. Choose access", want: "Go on to the page that has Access.",
		},
		{
			name: "unsupported-language", recipe: "form.json", path: "/cases/de",
			want: "The guide cannot fill this page in this language",
		},
		{
			name: "another-site", recipe: "form.json",
			path: "https://idp.test/sso", want: "The guide does nothing on this site.",
		},
		{
			name: "discarded-reply", recipe: "form.json", path: "/cases/two",
			want: "The page does not match the guide.",
		},
		{
			name: "at-opening-address", recipe: "form.json", path: "/tokens/new",
			reply: func(w http.ResponseWriter, _ *http.Request) {
				fmt.Fprint(w, `<!doctype html><html lang="en"><h1>Confirm your sign-in</h1>`)
			},
			want: "The guide sees none of its steps on this page.",
		},
		{
			name: "failed-first-load", recipe: "form.json", path: "/tokens/new",
			reply: func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) },
			want:  "The token page didn't open.",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			network := newTestNetworkWithResponse(t, func(w http.ResponseWriter, r *http.Request) bool {
				if tc.reply != nil && r.URL.Path == tc.path {
					tc.reply(w, r)
					return true
				}
				return false
			})
			r := testRecipe(t, tc.recipe)
			scripts := []string{guide.PageScript()}
			if tc.name == "discarded-reply" {
				scripts = append(scripts, `const read = guidePage;
					guidePage = input => location.pathname === '/cases/two' ? {unexpected: true} : read(input);`)
			}
			s := openOnNetwork(t, network, r, scripts...)
			if tc.reply == nil {
				waitFor(t, "the opening document", func() bool { return s.eval(`return document.readyState`) == "complete" })
				if strings.HasPrefix(tc.path, "https://") {
					s.eval(`location.assign(` + quote(tc.path) + `); return 1`)
				} else {
					s.visit(tc.path)
				}
			}
			if tc.prepare != "" {
				s.waitStep(2, guide.ButtonFill)
				s.visit("/settings")
			}
			waitFor(t, "the rendered "+tc.name+" message", func() bool {
				return strings.Contains(s.stripEval(`return document.getElementById('status').textContent`), tc.want)
			})
			s.openingSnapshot("app-" + tc.name)
		})
	}
	t.Run("every-step-done", func(t *testing.T) {
		r := testRecipe(t, "form.json")
		r.Steps = r.Steps[:1]
		s := open(t, r)
		waitFor(t, "the rendered completion message", func() bool {
			return s.stripEval(`return document.getElementById('status').textContent`) == "Every step of this guide is done."
		})
		s.openingSnapshot("app-every-step-done")
	})
}
