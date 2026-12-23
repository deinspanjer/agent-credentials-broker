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
	"github.com/deinspanjer/agent-credentials-broker/internal/studio"
)

const (
	barHome        = "https://guide.test/settings"
	barRefusal     = "The studio opens only HTTPS addresses, such as https://example.com/settings."
	barFailed      = "The address didn't open. The page below is the one from before."
	barFirstFailed = "The address didn't open. Press Return to try again."
)

func addressBarFixture(t *testing.T, address string, response func(http.ResponseWriter, *http.Request) bool) (*webkit.TestStudio, *webkit.GuideWindow) {
	t.Helper()
	var host *webkit.TestStudio
	opened := make(chan *webkit.GuideWindow, 1)
	store := filepath.Join(t.TempDir(), "store")
	t.Setenv("GUIDE_STUDIO_STATE", store)
	controls, err := studio.NewControls(studioClone(t), store, false, time.After,
		studio.GuideOpener(func(g webkit.StudioGuide) *webkit.GuideWindow {
			window := host.Open(g, webkit.NewRecorder())
			opened <- window
			return window
		}))
	if err != nil {
		t.Fatal(err)
	}
	host = webkit.OpenStudioWithResponse(webkit.Studio{
		Title: "Guide studio", Page: "index.html", Files: os.DirFS("../../cmd/guide-studio/ui"),
		Handle: app.NewRouter(controls.Actions).Handle, BackToHome: controls.BackToHome, TypedAddress: studio.TypedAddress,
	}, t, response)
	if got := host.AddressBar(); got != "" {
		t.Fatalf("the address bar is visible on Home: %q", got)
	}
	text, _ := json.Marshal(address)
	webkit.WaitFor(t, "the fixture studio's Explore form", func() bool {
		return host.Left(`const f = document.querySelector('#address');
			if (!f) return ''; f.value = `+string(text)+`; f.form.requestSubmit(); return 'sent'`) == "sent"
	})
	select {
	case window := <-opened:
		return host, window
	case <-time.After(10 * time.Second):
		t.Fatal("Explore did not open the address fixture")
		return nil, nil
	}
}

func waitBar(t *testing.T, host *webkit.TestStudio, address, status, message string) {
	t.Helper()
	want := strings.Join([]string{address, status, message}, "|")
	var got string
	defer func() {
		if t.Failed() {
			t.Logf("address bar: %q", got)
		}
	}()
	webkit.WaitFor(t, "address bar "+want, func() bool {
		got = host.AddressBar()
		return got == want
	})
}

func typeBar(t *testing.T, host *webkit.TestStudio, text string) {
	t.Helper()
	if got := host.TypeAddress(text); got != "sent" {
		t.Fatalf("typing in the address bar: %s", got)
	}
}

func barKey(t *testing.T, host *webkit.TestStudio, characters string, code uint16) {
	t.Helper()
	if got := host.AddressKey(characters, code); got != "sent" {
		t.Fatalf("address bar key: %s", got)
	}
}

func goFromBar(t *testing.T, host *webkit.TestStudio, text string) {
	t.Helper()
	typeBar(t, host, text)
	barKey(t, host, "\r", 36)
}

func TestATypedAddressLoads(t *testing.T) {
	host, window := addressBarFixture(t, barHome, nil)
	waitBar(t, host, barHome, "", "")
	for _, address := range []struct{ text, want string }{
		{"https://guide.test/login", "https://guide.test/login"},
		{"https://idp.test/", "https://idp.test/"},
		{"guide.test/settings", barHome},
	} {
		goFromBar(t, host, address.text)
		waitBar(t, host, address.want, "", "")
		if window.Address() != address.want || host.Focus() != "page" {
			t.Fatalf("typed %q: document %q, focus %q", address.text, window.Address(), host.Focus())
		}
	}
}

func TestTextThatIsNotAnHTTPSAddressLoadsNothing(t *testing.T) {
	var requests atomic.Int32
	host, window := addressBarFixture(t, barHome, func(http.ResponseWriter, *http.Request) bool {
		requests.Add(1)
		return false
	})
	waitBar(t, host, barHome, "", "")
	revision, before := window.DocumentRevision(), requests.Load()
	for _, text := range []string{"http://guide.test/login", "javascript:void(0)", ""} {
		goFromBar(t, host, text)
		waitBar(t, host, text, "", barRefusal)
		if window.DocumentRevision() != revision || window.Address() != barHome || requests.Load() != before {
			t.Fatalf("submitting %q changed the document or sent a request", text)
		}
	}
	typeBar(t, host, "token name")
	waitBar(t, host, "token name", "", "")
}

func TestLeavingTheBarShowsThePagesAddress(t *testing.T) {
	host, window := addressBarFixture(t, barHome, nil)
	waitBar(t, host, barHome, "", "")
	typeBar(t, host, "token name")
	webkit.EvalPage(window, `history.pushState(null, '', '/settings?part=next'); return 1`)
	const next = barHome + "?part=next"
	webkit.WaitFor(t, "the same document's updated address", func() bool { return window.Address() == next })
	waitBar(t, host, "token name", "", "")
	barKey(t, host, "\x1b", 53)
	waitBar(t, host, next, "", "")
	typeBar(t, host, "half an address")
	host.FocusPage()
	waitBar(t, host, next, "", "")
	typeBar(t, host, "another address")
	barKey(t, host, "\t", 48)
	waitBar(t, host, next, "", "")
	goFromBar(t, host, "http://guide.test/login")
	waitBar(t, host, "http://guide.test/login", "", barRefusal)
	host.FocusPage()
	waitBar(t, host, next, "", "")
}

func TestTheAddressBarIsThereOnlyWithAPage(t *testing.T) {
	host, win := addressBarFixture(t, barHome, nil)
	waitBar(t, host, barHome, "", "")
	if _, err := host.SnapshotSize(1160, 480); err != nil {
		t.Fatal(err)
	}
	checkFrames := func(height int) {
		t.Helper()
		var barY, barHeight, stripY, stripHeight, pageY, pageHeight, rightHeight int
		frames := host.AddressFrames()
		if _, err := fmt.Sscan(frames, &barY, &barHeight, &stripY, &stripHeight, &pageY, &pageHeight, &rightHeight); err != nil ||
			barHeight != height || stripHeight != 150 || pageY != 0 || pageHeight != stripY ||
			stripY+stripHeight != barY || barY+barHeight != rightHeight || rightHeight != 480 {
			t.Fatalf("address, strip, and page frames: %s", frames)
		}
	}
	checkFrames(44)
	goFromBar(t, host, "http://guide.test/login")
	waitBar(t, host, "http://guide.test/login", "", barRefusal)
	checkFrames(68)
	win.Close()
	webkit.WaitFor(t, "Home without an address bar", func() bool { return host.AddressBar() == "" })
}

func TestThePageFindsNothingOfTheBar(t *testing.T) {
	_, win := addressBarFixture(t, barHome, nil)
	webkit.WaitFor(t, "the fixture document", func() bool {
		return webkit.EvalPage(win, `return document.readyState`) == "complete" && win.Address() == barHome
	})
	if got := webkit.EvalPage(win, `return JSON.stringify([
		!!document.querySelector('[aria-label="Page address"]'),
		Object.getOwnPropertyNames(window).filter(name => /StudioAddressBar|TypedAddress/.test(name)),
		Object.keys(window.webkit?.messageHandlers || {}),
		['broker','guide','address'].some(name => window.webkit?.messageHandlers?.[name] !== undefined)
	])`); got != `[false,[],[],false]` {
		t.Fatalf("the page can see part of the studio: %s", got)
	}
}

func TestTheAddressBarFollowsThePage(t *testing.T) {
	for _, mode := range []string{"light", "dark"} {
		t.Run(mode, func(t *testing.T) {
			hold := make(chan struct{})
			var slow atomic.Bool
			host, window := addressBarFixture(t, barHome, func(w http.ResponseWriter, r *http.Request) bool {
				if slow.Load() && (r.URL.Path == "/hold" || r.URL.Path == "/second") {
					select {
					case <-hold:
					case <-r.Context().Done():
						return true
					}
				}
				switch r.URL.Path {
				case "/redirect":
					http.Redirect(w, r, "/settings", http.StatusFound)
				case "/settings", "/hold", "/second":
					w.Header().Set("Cache-Control", "no-store")
					fmt.Fprint(w, `<!doctype html><html lang="en"><h1>Fixture settings</h1>
						<a href="/hold">Slow page</a> <a href="#section">Section</a>`)
				case "/download":
					w.Header().Set("Content-Type", "application/octet-stream")
					w.Header().Set("Content-Disposition", `attachment; filename="fixture.bin"`)
					fmt.Fprint(w, "fixture")
				default:
					return false
				}
				return true
			})
			host.Appearance(mode)
			waitBar(t, host, barHome, "", "")
			shot := func(name string) {
				t.Helper()
				snapshotAddressBar(t, host, mode, name)
			}
			shot("page")
			slow.Store(true)
			webkit.EvalPage(window, `document.querySelector('a').click(); return 1`)
			waitBar(t, host, barHome, "Loading…", "")
			shot("page-loading")
			typeBar(t, host, "unfinished address")
			barKey(t, host, "\x1b", 53)
			waitBar(t, host, barHome, "Loading…", "")
			goFromBar(t, host, "idp.test/second")
			waitBar(t, host, "https://idp.test/second", "Loading…", "")
			shot("typed-loading")
			close(hold)
			waitBar(t, host, "https://idp.test/second", "", "")
			goFromBar(t, host, "https://guide.test/redirect")
			waitBar(t, host, barHome, "", "")
			webkit.EvalPage(window, `history.pushState(null, '', '/settings?changed'); return 1`)
			waitBar(t, host, barHome+"?changed", "", "")
			webkit.EvalPage(window, `document.querySelector('[href="#section"]').click(); return 1`)
			want := barHome + "?changed#section"
			waitBar(t, host, want, "", "")
			goFromBar(t, host, "http://guide.test/settings")
			waitBar(t, host, "http://guide.test/settings", "", barRefusal)
			shot("refused")
			host.FocusPage()
			waitBar(t, host, want, "", "")
			shot("refusal-cleared")
			goFromBar(t, host, "unknown.test/not-available")
			waitBar(t, host, want, "", barFailed)
			shot("failed")
			goFromBar(t, host, "guide.test/download")
			waitBar(t, host, want, "", barFailed)
			goFromBar(t, host, "https://fixture-user:fixture-password@guide.test/settings")
			waitBar(t, host, barHome, "", "")
			long := barHome + "?" + strings.Repeat("long-address-", 14)
			goFromBar(t, host, long)
			waitBar(t, host, long, "", "")
			shot("long")
			window.Close()
			webkit.WaitFor(t, "address bar gone on Home", func() bool { return host.AddressBar() == "" })
		})
		t.Run(mode+" first load", func(t *testing.T) {
			release := make(chan struct{})
			host, window := addressBarFixture(t, barHome, func(_ http.ResponseWriter, r *http.Request) bool {
				select {
				case <-release:
				case <-r.Context().Done():
					return true
				}
				panic(http.ErrAbortHandler)
			})
			host.Appearance(mode)
			waitBar(t, host, barHome, "Loading…", "")
			webkit.WaitFor(t, "the strip's first-loading text", func() bool {
				return strings.Contains(webkit.EvalStrip(window, `return document.body.innerText`), "Reading the page…")
			})
			snapshotAddressBar(t, host, mode, "first-loading")
			close(release)
			waitBar(t, host, barHome, "", barFirstFailed)
			if window.DocumentRevision() != 0 || host.Focus() != "address" {
				t.Fatalf("first failure: document %d, focus %s", window.DocumentRevision(), host.Focus())
			}
			snapshotAddressBar(t, host, mode, "first-failed")
		})
	}
}

func snapshotAddressBar(t *testing.T, host *webkit.TestStudio, mode, state string) {
	t.Helper()
	out := os.Getenv("STUDIO_WINDOW_SCREENSHOTS")
	if out == "" {
		return
	}
	webkit.WaitFor(t, "the Explore panel beside the address bar", func() bool {
		return strings.Contains(host.Left(`return document.body.innerText`), "Start a guide")
	})
	dir := filepath.Join(out, mode)
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	image, err := host.SnapshotSize(1160, 480)
	if err != nil || len(image) == 0 {
		t.Fatalf("address bar snapshot: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "address-bar-"+state+".png"), image, 0644); err != nil {
		t.Fatal(err)
	}
}
