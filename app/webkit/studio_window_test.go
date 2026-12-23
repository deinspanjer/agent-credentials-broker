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

const studioURL = "broker-panel://panel/home.html"
const handlerNames = `return ["guide", "broker"].filter(name =>
	typeof window.webkit?.messageHandlers?.[name]?.postMessage === "function").join(",")`

type studioFixture struct {
	t   *testing.T
	id  uintptr
	net *testNetwork
}

func newStudioFixture(t *testing.T, handle func([]byte) []byte) *studioFixture {
	t.Helper()
	f := &studioFixture{t: t, net: newTestNetwork(t)}
	f.id = openTestStudio(Studio{Title: "Guide studio", Page: "home.html", Handle: handle, Files: fstest.MapFS{
		"home.html": {Data: []byte(`<!doctype html><title>Studio fixture</title><iframe src="frame.html"></iframe>`)},
		"frame.html": {Data: []byte(`<script>onmessage = async () => {
			try { parent.postMessage(await webkit.messageHandlers.broker.postMessage("child"), "*") }
			catch (error) { parent.postMessage(error.message, "*") }
		}</script>`)},
	}}, f.net.proxyPort)
	t.Cleanup(func() {
		f.action("dispose")
		if got := f.net.refusedRequests(); len(got) != 0 {
			t.Errorf("unexpected fixture requests: %v", got)
		}
	})
	waitFor(t, "the left view's first file", func() bool {
		return f.left(`return location.href + "|" + document.readyState`) == studioURL+"|complete"
	})
	return f
}

func studioResult(t *testing.T, result <-chan string) string {
	t.Helper()
	select {
	case got := <-result:
		return got
	case <-time.After(10 * time.Second):
		t.Fatal("no result from the guide window")
		return ""
	}
}

func (f *studioFixture) left(js string) string {
	return studioResult(f.t, evalStudioLeft(f.id, js))
}

func (f *studioFixture) action(action string) string {
	return studioResult(f.t, testStudioAction(f.id, action))
}

func (f *studioFixture) start() *session {
	s := &session{t: f.t, net: f.net, rec: &recorder{}, outcomes: make(chan guide.Outcome, 2)}
	s.win = openTestStudioGuide(f.id, StudioGuide{Guide: Guide{
		Recipe: testRecipe(f.t, "form.json"), Values: testValues(), Scripts: []string{guide.PageScript()},
		hidden: true, anchor: f.net.certificate, proxy: f.net.proxyPort, observe: s.rec.observe,
		OnClose: func(o guide.Outcome) { s.outcomes <- o },
	}})
	return s
}

func (f *studioFixture) open() *session {
	f.t.Helper()
	s := f.start()
	s.waitStep(2, guide.ButtonFill)
	return s
}

func TestTheLeftViewFindsOnlyItsHandler(t *testing.T) {
	if got := newStudioFixture(t, nil).left(handlerNames); got != "broker" {
		t.Fatalf("left handlers: %q", got)
	}
}

func TestTheLeftViewsFilesReachOnlyIt(t *testing.T) {
	f := newStudioFixture(t, nil)
	if got := f.left(`return document.title`); got != "Studio fixture" {
		t.Fatalf("first file: %s", got)
	}
	if got := f.action("schemes"); got != "none|none|panel" {
		t.Fatalf("scheme in page, strip, left: %s", got)
	}
	if got := f.action("navigate-left"); got != "cancelled|"+studioURL {
		t.Fatalf("left navigation to HTTPS: %s", got)
	}
}

func TestTheLeftViewAnswersOnlyItsMainFrame(t *testing.T) {
	rec := &recorder{}
	f := newStudioFixture(t, func(message []byte) []byte {
		rec.observe("message", message)
		return append([]byte("reply:"), message...)
	})
	if got := f.left(`return await webkit.messageHandlers.broker.postMessage("main")`); got != "reply:main" {
		t.Fatalf("main frame reply: %q", got)
	}
	for _, script := range []string{
		`return await new Promise(resolve => {
			addEventListener("message", e => resolve(e.data), {once: true});
			document.querySelector("iframe").contentWindow.postMessage("go", "*");
		})`,
		`try { await webkit.messageHandlers.broker.postMessage({}); return "accepted" }
		catch (error) { return error.message }`,
	} {
		if got := f.left(script); !strings.Contains(got, "refused this message") {
			t.Fatalf("invalid message reply: %q", got)
		}
	}
	if got := rec.all("message"); !slices.Equal(got, []string{"main"}) {
		t.Fatalf("messages at router: %q", got)
	}
}

func checkEmptyRight(t *testing.T, f *studioFixture) {
	t.Helper()
	if got := f.action("right"); got != "0|Nothing is open|Open a guide or a draft, or explore a site. Its page loads here in a new session, signed out." {
		t.Fatalf("web views and visible note on right: %s", got)
	}
	if got := f.action("title"); got != "Guide studio" {
		t.Fatalf("empty window title: %s", got)
	}
}

func TestTheEmptyRightSide(t *testing.T) {
	checkEmptyRight(t, newStudioFixture(t, nil))
}

func TestTheLeftColumnKeepsItsWidth(t *testing.T) {
	for _, opened := range []bool{false, true} {
		t.Run(fmt.Sprintf("guide=%t", opened), func(t *testing.T) {
			f := newStudioFixture(t, nil)
			var screenWidth, screenHeight, width, height, minWidth, minHeight int
			if _, err := fmt.Sscan(f.action("sizes"), &screenWidth, &screenHeight, &width, &height, &minWidth, &minHeight); err != nil {
				t.Fatal(err)
			}
			if width != min(screenWidth, 1500) || height != min(screenHeight, 820) || minWidth != min(screenWidth, 1160) || minHeight != 480 {
				t.Fatalf("initial sizes: %s", f.action("sizes"))
			}
			if opened {
				f.open()
			}
			for _, target := range []int{1500, 1700, 1400} {
				var leftX, left, rightX, right, page, strip int
				got := studioResult(t, resizeStudio(f.id, target))
				if _, err := fmt.Sscan(got, &leftX, &left, &rightX, &right, &page, &strip); err != nil {
					t.Fatal(err)
				}
				if leftX != 0 || left != 400 || rightX != left+1 || rightX+right != target || (opened && (page != right || strip != right)) {
					t.Fatalf("at %d points: %s", target, got)
				}
			}
		})
	}
}

func TestThePageFindsNoHandlerOfTheStudio(t *testing.T) {
	f := newStudioFixture(t, nil)
	s := f.open()
	if got := s.eval(`return typeof window.webkit`); got != "undefined" {
		t.Fatalf("page sees window.webkit: %s", got)
	}
	if got := studioResult(t, evalStrip(s.win, handlerNames)); got != "guide" {
		t.Fatalf("strip handlers: %q", got)
	}
	if got := f.left(handlerNames); got != "broker" {
		t.Fatalf("left handlers: %q", got)
	}
}

func TestTheStudiosFilesReachNeitherThePageNorTheStrip(t *testing.T) {
	f := newStudioFixture(t, nil)
	s := f.open()
	if got := f.action("schemes"); got != "none|none|panel" {
		t.Fatalf("scheme in page, strip, left: %s", got)
	}
	if got := studioResult(t, evalStrip(s.win, `try { await fetch("broker-panel://panel/home.html",{mode:"no-cors"}); return "loaded" } catch { return "unavailable" }`)); got != "unavailable" {
		t.Fatalf("strip fetch: %s", got)
	}
	if got := f.action("navigate-page"); got != "cancelled|https://guide.test"+prefilled {
		t.Fatalf("page navigation: %s", got)
	}
}

func TestTheLeftColumnFollowsThePagesAddress(t *testing.T) {
	var w atomic.Pointer[GuideWindow]
	rec := &recorder{}
	f := newStudioFixture(t, func([]byte) []byte {
		rec.observe("address", []byte(w.Load().Address()))
		return nil
	})
	s := f.open()
	w.Store(s.win)
	f.left(`window.guidePanel = {navigated() { webkit.messageHandlers.broker.postMessage("address") }}`)
	s.visit("/settings")
	waitFor(t, "address notification", func() bool { return slices.Contains(rec.all("address"), "https://guide.test/settings") })
	if got := f.action("title"); got != "Guide studio · Test token guide · guide.test" {
		t.Fatalf("window title: %s", got)
	}
}

func TestTheStudioTitleDoesNotRepeatTheHost(t *testing.T) {
	f := newStudioFixture(t, nil)
	recipe := testRecipe(t, "form.json")
	recipe.Title = "guide.test"
	window := openTestStudioGuide(f.id, StudioGuide{Guide: Guide{
		Recipe: recipe, Values: testValues(), Scripts: []string{guide.PageScript()},
		hidden: true, anchor: f.net.certificate, proxy: f.net.proxyPort,
	}})
	waitFor(t, "the fixture document", func() bool { return window.DocumentRevision() != 0 })
	if got := f.action("title"); got != "Guide studio · guide.test" {
		t.Fatalf("window title: %q", got)
	}
}

func TestPanelChangedReachesTheLeftColumnOnly(t *testing.T) {
	t.Setenv("GUIDE_STUDIO_STATE", t.TempDir())
	f := newStudioFixture(t, nil)
	s := f.open()
	f.left(`window.changes = 0; window.guidePanel = {changed() { window.changes++ }}; return 1`)
	s.win.PanelChanged()
	if got := f.left(`return window.changes`); got != "1" {
		t.Errorf("left column notifications: %q", got)
	}
	if got := s.eval(`return typeof window.guidePanel`); got != "undefined" {
		t.Errorf("provider page has guidePanel: %q", got)
	}
	if got := studioResult(t, evalStrip(s.win, `return typeof window.guidePanel`)); got != "undefined" {
		t.Errorf("guide strip has guidePanel: %q", got)
	}
}

func awaitGuideClose(t *testing.T, s *session) {
	t.Helper()
	select {
	case <-s.outcomes:
	case <-time.After(10 * time.Second):
		t.Fatal("no close callback")
	}
	if !s.win.Closed() {
		t.Fatal("guide reports open after callback")
	}
}

func checkGuideClose(t *testing.T, closeGuide func(*studioFixture, *session)) {
	f := newStudioFixture(t, nil)
	s := f.open()
	f.left(`window.closes=0; window.guidePanel={closed(){window.closes++}}`)
	closeGuide(f, s)
	awaitGuideClose(t, s)
	s.win.Close()
	checkEmptyRight(t, f)
	waitFor(t, "closed notification", func() bool { return f.left(`return window.closes`) == "1" })
	if got := f.action("focus"); got != "left" {
		t.Fatalf("focus after close: %s", got)
	}
	select {
	case <-s.outcomes:
		t.Fatal("second close callback")
	default:
	}
}

func TestClosingClearsTheRightSide(t *testing.T) {
	checkGuideClose(t, func(_ *studioFixture, s *session) { s.win.Close() })
}

func TestAGuideThatClosesItselfClearsTheRightSide(t *testing.T) {
	checkGuideClose(t, func(f *studioFixture, s *session) {
		waitFor(t, "the guide address bar", func() bool { return f.action("address") != "" })
		studioResult(t, evalStrip(s.win, `window.webkit.messageHandlers.guide.postMessage('{"command":"copied"}'); return 1`))
		waitFor(t, "the address bar to close", func() bool { return f.action("address") == "" })
	})
}

func TestTheCloseButtonQuitsWithASiteOpen(t *testing.T) {
	f := newStudioFixture(t, nil)
	s := f.open()
	f.action("close")
	awaitGuideClose(t, s)
	if got := f.action("title"); got != "closed" {
		t.Fatalf("window after performClose: %s", got)
	}
	// An opener queued behind the native close must still get its callback,
	// without creating an orphan page or starting a provider request.
	late := f.start()
	awaitGuideClose(t, late)
	if late.win.Address() != "" {
		t.Fatalf("late request opened %q", late.win.Address())
	}
}

func TestOpeningFocusesThePage(t *testing.T) {
	f := newStudioFixture(t, nil)
	f.open()
	if got := f.action("focus"); got != "page" {
		t.Fatalf("focus after open: %s", got)
	}
}

func TestEachOpenHasItsOwnSession(t *testing.T) {
	f := newStudioFixture(t, nil)
	s := f.open()
	if got := s.eval(`document.cookie="session=one; secure"; return document.cookie`); got != "session=one" {
		t.Fatalf("first cookie: %q", got)
	}
	s.win.Close()
	awaitGuideClose(t, s)
	if got := f.open().eval(`return document.cookie`); got != "" {
		t.Fatalf("second open kept cookie: %q", got)
	}
}
