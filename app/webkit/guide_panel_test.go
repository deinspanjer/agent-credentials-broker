//go:build studio

package webkit

import (
	"fmt"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/deinspanjer/agent-credentials-broker/internal/guide"
)

const panelURL = "broker-panel://panel/panel.html"

func openPanel(t *testing.T, handle func([]byte) []byte) *session {
	t.Helper()
	recipe := testRecipe(t, "form.json")
	s := &session{t: t, net: newTestNetwork(t), rec: &recorder{}, outcomes: make(chan guide.Outcome, 1)}
	s.win = OpenGuideWithPanel(Guide{
		Recipe: recipe, Values: testValues(), Scripts: []string{guide.PageScript()},
		OnClose: func(o guide.Outcome) { s.outcomes <- o },
		hidden:  true, anchor: s.net.certificate, proxy: s.net.proxyPort, observe: s.rec.observe,
	}, Panel{
		Page: "panel.html", Handle: handle,
		Files: fstest.MapFS{
			"panel.html": {Data: []byte(`<!doctype html><title>Test panel</title><iframe src="frame.html"></iframe>`)},
			"frame.html": {Data: []byte(`<!doctype html><title>Test panel frame</title><script>
				window.addEventListener("message", async ({data}) => {
					let result;
					try {
						result = await window.webkit.messageHandlers.broker.postMessage(data);
					} catch (error) {
						result = error.message;
					}
					window.parent.postMessage(result, "*");
				});
				</script>`)},
		},
	})
	t.Cleanup(func() {
		s.win.Close()
		if refused := s.net.refusedRequests(); len(refused) > 0 {
			t.Errorf("the fixture proxy refused requests: %v", refused)
		}
	})
	s.waitStep(2, guide.ButtonFill)
	waitFor(t, "the panel file", func() bool {
		return panelResult(t, evalPanel(s.win, `return location.href + "|" + document.readyState`)) == panelURL+"|complete"
	})
	return s
}

func panelResult(t *testing.T, result <-chan string) string {
	t.Helper()
	select {
	case got := <-result:
		return got
	case <-time.After(10 * time.Second):
		t.Fatal("no result from the guide window")
		return ""
	}
}

func TestTheStageThreePageFindsNoHandlerOfTheStudio(t *testing.T) {
	s := openPanel(t, nil)
	if got := s.eval(`return typeof window.webkit`); got != "undefined" {
		t.Fatalf("the page sees window.webkit: %s", got)
	}
	// WebKit exposes named handlers without listing them as own properties.
	const names = `return ["guide", "broker"].filter(name =>
		typeof window.webkit?.messageHandlers?.[name]?.postMessage === "function").join(",")`
	if got := panelResult(t, evalStrip(s.win, names)); got != "guide" {
		t.Fatalf("the strip sees handlers %q, want guide", got)
	}
	if got := panelResult(t, evalPanel(s.win, names)); got != "broker" {
		t.Fatalf("the panel sees handlers %q, want broker", got)
	}
}

func TestThePanelsFilesReachOnlyThePanel(t *testing.T) {
	s := openPanel(t, nil)
	if got := panelResult(t, evalPanel(s.win, `return document.title`)); got != "Test panel" {
		t.Fatalf("the panel did not load its first file: %s", got)
	}
	if got := panelResult(t, evalStrip(s.win, `try {
		await fetch("broker-panel://panel/panel.html", {mode: "no-cors"});
		return "loaded";
	} catch { return "unavailable"; }`)); got != "unavailable" {
		t.Fatalf("the strip's fetch result: %s", got)
	}
	if got := panelResult(t, panelSchemeRegistrations(s.win)); got != "none|none|panel" {
		t.Fatalf("panel scheme handlers in page, strip, panel: %s", got)
	}
	pageURL := s.eval(`return location.href`)
	if got := panelResult(t, testNavigation(s.win, panelURL, false)); got != "cancelled|"+pageURL {
		t.Fatalf("page navigation to the panel: %s", got)
	}
	if got := panelResult(t, testNavigation(s.win, "https://guide.test/", true)); got != "cancelled|"+panelURL {
		t.Fatalf("panel navigation to the provider: %s", got)
	}
}

func TestThePanelAnswersOnlyItsMainFrame(t *testing.T) {
	rec := &recorder{}
	s := openPanel(t, func(message []byte) []byte {
		rec.observe("message", message)
		return append([]byte("reply:"), message...)
	})
	if got := panelResult(t, evalPanel(s.win, `return await window.webkit.messageHandlers.broker.postMessage("main")`)); got != "reply:main" {
		t.Fatalf("the main frame received %q", got)
	}
	for _, js := range []string{
		`return await new Promise(resolve => {
			window.addEventListener("message", event => resolve(event.data), { once: true });
			document.querySelector("iframe").contentWindow.postMessage("child", "*");
		})`,
		`try {
			await window.webkit.messageHandlers.broker.postMessage({ not: "a string" });
			return "accepted";
		} catch (error) { return error.message; }`,
	} {
		if got := panelResult(t, evalPanel(s.win, js)); !strings.Contains(got, "The panel refused this message.") {
			t.Fatalf("the invalid message received %q", got)
		}
	}
	if got := rec.all("message"); !slices.Equal(got, []string{"main"}) {
		t.Fatalf("the caller received messages %v, want only main", got)
	}
}

func TestThePanelFollowsThePagesAddress(t *testing.T) {
	// The panel asks its caller for the address when notified, as the
	// studio's interface will.
	addresses := &recorder{}
	var window atomic.Pointer[GuideWindow]
	s := openPanel(t, func(message []byte) []byte {
		if string(message) == "navigated" {
			addresses.observe("address", []byte(window.Load().Address()))
		}
		return nil
	})
	window.Store(s.win)
	if got := panelResult(t, evalPanel(s.win, `window.guidePanel = { navigated() {
		window.webkit.messageHandlers.broker.postMessage("navigated");
	} }; return "ready"`)); got != "ready" {
		t.Fatalf("the panel's address callback was not set: %s", got)
	}
	s.visit("/settings")
	waitFor(t, "the notification with the new page address", func() bool {
		return slices.Contains(addresses.all("address"), "https://guide.test/settings")
	})
	if got := s.win.Address(); got != "https://guide.test/settings" {
		t.Fatalf("the window reports address %q", got)
	}
}

func TestThePanelKeepsItsWidth(t *testing.T) {
	s := openPanel(t, nil)
	for _, width := range []int{1500, 1700, 1400} {
		got := panelResult(t, resizePanelWindow(s.win, width))
		var page, strip, panel, panelLeft, panelRight, panelHeight, height float64
		if _, err := fmt.Sscan(got, &page, &strip, &panel, &panelLeft, &panelRight, &panelHeight, &height); err != nil {
			t.Fatalf("reading the view frames: %s: %v", got, err)
		}
		if panel != 400 || page != strip || panelLeft != page || panelRight != page+400 || panelHeight != height {
			t.Fatalf("the panel is not 400 points wide on the right at full height: %s", got)
		}
		if page+panel != float64(width) {
			t.Fatalf("the page is %g points wide, want %d", page, width-400)
		}
	}
}

func TestEachPanelWindowHasItsOwnSession(t *testing.T) {
	first := openPanel(t, nil)
	if got := first.eval(`document.cookie = "session=one; secure"; return document.cookie`); got != "session=one" {
		t.Fatalf("the first window's cookie was not set: %q", got)
	}
	first.win.Close()
	select {
	case <-first.outcomes:
	case <-time.After(10 * time.Second):
		t.Fatal("the first window did not close")
	}
	if got := openPanel(t, nil).eval(`return document.cookie`); got != "" {
		t.Fatalf("the second window sees %q", got)
	}
}
