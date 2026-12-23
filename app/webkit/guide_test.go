package webkit

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/deinspanjer/agent-credentials-broker/internal/guide"
)

func testRecipe(t *testing.T, name string) *guide.Recipe {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "testdata", "guide-pages", name))
	if err != nil {
		t.Fatal(err)
	}
	recipe, failures := guide.Parse(data)
	if failures != nil {
		t.Fatal(failures)
	}
	return recipe
}

func testValues() guide.Values {
	return guide.Values{
		TokenName: "agent-credentials-broker 2026-12-01", ExpiryDays: 90, Today: time.Now(),
		Contents: guide.AccessWrite, Issues: guide.AccessWrite, PullRequests: guide.AccessWrite,
		AllRepositories: true, Repositories: []string{"octo/one", "octo/two"},
	}
}

// session is one guide window on the test network.
type session struct {
	t        *testing.T
	net      *testNetwork
	rec      *recorder
	win      *GuideWindow
	outcomes chan guide.Outcome
}

func open(t *testing.T, recipe *guide.Recipe, scripts ...string) *session {
	t.Helper()
	return openOnNetwork(t, newTestNetwork(t), recipe, scripts...)
}

func openOnNetwork(t *testing.T, network *testNetwork, recipe *guide.Recipe, scripts ...string) *session {
	t.Helper()
	if len(scripts) == 0 {
		scripts = []string{guide.PageScript()}
	}
	s := &session{t: t, net: network, rec: &recorder{}, outcomes: make(chan guide.Outcome, 1)}
	s.win = OpenGuide(Guide{
		Recipe: recipe, Values: testValues(), Scripts: scripts,
		OnClose: func(o guide.Outcome) { s.outcomes <- o },
		hidden:  true, anchor: s.net.certificate, proxy: s.net.proxyPort, observe: s.rec.observe,
	})
	t.Cleanup(func() {
		s.win.Close()
		if refused := s.net.refusedRequests(); len(refused) > 0 {
			t.Errorf("the fixture proxy refused requests: %v", refused)
		}
	})
	return s
}

func (s *session) strip() guide.Strip { return s.win.Host().Strip() }

// waitStrip waits until the strip shows a step with a button, or a status.
func (s *session) waitStrip(what string, ok func(guide.Strip) bool) guide.Strip {
	s.t.Helper()
	waitFor(s.t, what, func() bool { return ok(s.strip()) })
	return s.strip()
}

func (s *session) waitStep(number int, button string) guide.Strip {
	s.t.Helper()
	return s.waitStrip("step "+button, func(strip guide.Strip) bool { return strip.Number == number && strip.Button == button })
}

// The host can change its strip before WebKit records the corresponding
// reply. Compare the reply with the strip published after it.
func (s *session) replyAtStrip(mark int, what string, matches func(guide.Strip) bool) (guide.Strip, string) {
	s.t.Helper()
	var strip guide.Strip
	var reply string
	waitFor(s.t, what, func() bool {
		s.rec.mu.Lock()
		defer s.rec.mu.Unlock()
		reply = ""
		for _, e := range s.rec.events[mark:] {
			switch e.kind {
			case "result":
				reply = e.data
			case "strip":
				strip = guide.Strip{}
				if reply != "" && json.Unmarshal([]byte(e.data), &strip) == nil && matches(strip) {
					return true
				}
			}
		}
		return false
	})
	return strip, reply
}

func (s *session) eval(js string) string {
	s.t.Helper()
	select {
	case out := <-evalPage(s.win, js):
		return out
	case <-time.After(10 * time.Second):
		s.t.Fatal("page eval timed out")
		return ""
	}
}

// visit makes the page go to a path of guide.test, as a link would.
func (s *session) visit(path string) {
	s.t.Helper()
	s.eval(`location.assign(` + quote("https://guide.test"+path) + `); return 1;`)
	waitFor(s.t, "the page "+path, func() bool {
		return s.eval(`return location.pathname + location.search + "|" + document.readyState`) == strings.SplitN(path, "#", 2)[0]+"|complete"
	})
}

func (s *session) press() {
	s.t.Helper()
	s.win.apply(s.win.host.Press())
}

func (s *session) statuses() string {
	var out []string
	for _, step := range s.win.Host().Steps() {
		out = append(out, step.Status)
	}
	return strings.Join(out, " ")
}

func quote(s string) string {
	data, _ := json.Marshal(s)
	return string(data)
}

const prefilled = "/tokens/new?name=agent-credentials-broker%202026-12-01&expires_in=90&contents=write&issues=write&pull_requests=write"

func TestGuideReadsTheInitialDocumentAfterATickDuringNavigation(t *testing.T) {
	requested, release := make(chan struct{}), make(chan struct{})
	var requests atomic.Int32
	releaseResponse := sync.OnceFunc(func() { close(release) })
	network := newTestNetworkWithResponse(t, func(_ http.ResponseWriter, r *http.Request) bool {
		if r.URL.Path == "/tokens/new" {
			if requests.Add(1) == 1 {
				close(requested)
			}
			<-release
		}
		return false
	})
	defer releaseResponse()
	s := openOnNetwork(t, network, testRecipe(t, "form.json"))
	waitFor(t, "the initial request and its announced address", func() bool {
		select {
		case <-requested:
			return s.win.Address() == "https://guide.test"+prefilled
		default:
			return false
		}
	})
	ticks := len(s.rec.all("tick"))
	// A second tick gives the first tick's asynchronous page call time to
	// return while the response is still held.
	waitFor(t, "two ticks before the document arrives", func() bool {
		return len(s.rec.all("tick")) >= ticks+2
	})
	if strip := s.strip(); strip.Status != "Reading the page…" || strip.Button != "" {
		t.Errorf("the guide reported a page before its document arrived: %+v", strip)
	}
	releaseResponse()
	s.waitStep(2, guide.ButtonFill)
	if got := requests.Load(); got != 1 {
		t.Errorf("initial document requests: got %d, want 1", got)
	}
}

func TestFormOpensPrefilledWithVerifyStepsDone(t *testing.T) {
	s := open(t, testRecipe(t, "form.json"))
	strip := s.waitStep(2, guide.ButtonFill)
	if strip.Title != "Repository access" {
		t.Fatalf("strip: %+v", strip)
	}
	if got := s.statuses(); got != "done current done open open" {
		t.Fatalf("steps: %s", got)
	}
	s.press()
	s.waitStep(4, "Generate token")
	if got := s.rec.fills(0); !slices.Equal(got, []string{"access"}) {
		t.Fatalf("fills %v, want only the repository access", got)
	}
	if s.eval(`return document.querySelector('input[value=all]').checked`) != "1" {
		t.Fatal("All repositories is not chosen")
	}
	if s.eval(`return document.querySelector('input[value=selected]').checked`) != "0" {
		t.Fatal("a repository choice was picked")
	}
	if got := s.eval(`return window.clicks.join(",")`); got != "" {
		t.Fatalf("the fill pressed %s", got)
	}
}

func TestAClosedGuideReleasesItsPage(t *testing.T) {
	s := open(t, testRecipe(t, "form.json"))
	s.waitStep(2, guide.ButtonFill)
	if got := <-closeAndCheckPage(s.win); got != "released" {
		t.Fatalf("page view: %s", got)
	}
}

func TestGuideReportsItsClose(t *testing.T) {
	s := open(t, testRecipe(t, "form.json"))
	if s.win.Closed() {
		t.Fatal("open guide reports closed")
	}
	s.win.Close()
	select {
	case <-s.outcomes:
	case <-time.After(10 * time.Second):
		t.Fatal("no close callback")
	}
	if !s.win.Closed() {
		t.Fatal("guide reports open after its close callback")
	}
}

func TestTheStripViewShowsTheHostAndSendsItsButton(t *testing.T) {
	s := open(t, testRecipe(t, "form.json"))
	s.waitStep(2, guide.ButtonFill)
	waitFor(t, "the strip view", func() bool {
		return <-evalStrip(s.win, `return document.querySelector('h1').textContent + "|" + document.getElementById('button').textContent`) ==
			"2. Repository access|Fill this step"
	})
	// A command that the strip does not have changes nothing.
	<-evalStrip(s.win, `window.webkit.messageHandlers.guide.postMessage(JSON.stringify({command: 'open', url: 'https://idp.test/'})); return 1`)
	<-evalStrip(s.win, `window.webkit.messageHandlers.guide.postMessage('{"command":"press","extra":1}'); return 1`)
	time.Sleep(300 * time.Millisecond)
	if got := s.rec.fills(0); len(got) > 0 || s.eval(`return location.host`) != "guide.test" {
		t.Fatalf("an unknown command acted: %v", got)
	}
	<-evalStrip(s.win, `document.getElementById('button').click(); return 1`)
	s.waitStep(4, "Generate token")
}

func TestARenamedStepShowsItsNewLabel(t *testing.T) {
	recipe := testRecipe(t, "form.json")
	recipe.Steps[1].Label = "Which repositories"
	s := open(t, recipe)
	strip := s.waitStep(2, guide.ButtonFill)
	if strip.Title != "Which repositories" || s.win.Host().Steps()[1].Label != "Which repositories" {
		t.Fatalf("strip %q, step list %q", strip.Title, s.win.Host().Steps()[1].Label)
	}
	waitFor(t, "the strip view", func() bool {
		return <-evalStrip(s.win, `return document.querySelector('h1').textContent`) == "2. Which repositories"
	})
}

func TestVerifyStepFillsOnlyTheDifferingField(t *testing.T) {
	s := open(t, testRecipe(t, "form.json"))
	s.waitStep(2, guide.ButtonFill)
	s.visit(strings.Replace(prefilled, "&issues=write", "", 1))
	s.eval(`document.querySelector('input[value=all]').click(); return 1`)
	strip := s.waitStep(3, guide.ButtonFill)
	var differs []string
	for _, item := range strip.Items {
		if !item.Same {
			differs = append(differs, item.Label)
		}
	}
	if !slices.Equal(differs, []string{"Issues"}) {
		t.Fatalf("differences %v", differs)
	}
	mark := s.rec.mark()
	s.press()
	strip = s.waitStep(4, "Generate token")
	if got := s.rec.fills(mark); !slices.Equal(got, []string{"issues"}) {
		t.Fatalf("fills %v", got)
	}
	// Before a submitting click, the strip compares every field.
	if len(strip.Items) != 6 || slices.ContainsFunc(strip.Items, func(i guide.Item) bool { return !i.Same }) {
		t.Fatalf("comparison: %+v", strip.Items)
	}
}

func TestStepsDoneByHandNeedNoFill(t *testing.T) {
	s := open(t, testRecipe(t, "form.json"))
	s.waitStep(2, guide.ButtonFill)
	s.visit("/tokens/new")
	s.waitStep(1, guide.ButtonFill)
	mark := s.rec.mark()
	s.eval(`const name = document.getElementById('name');
		name.value = 'agent-credentials-broker 2026-12-01';
		const expiry = document.getElementById('expiry');
		expiry.value = '90'; expiry.dispatchEvent(new Event('change'));
		return 1`)
	s.waitStep(2, guide.ButtonFill)
	if got := s.rec.fills(mark); len(got) > 0 {
		t.Fatalf("fills %v", got)
	}
}

func TestReadingsHoldNoFieldText(t *testing.T) {
	s := open(t, testRecipe(t, "form.json"))
	s.replyAtStrip(0, "the prefilled name", func(strip guide.Strip) bool {
		return strip.Number == 2 && strip.Button == guide.ButtonFill
	})
	mark := s.rec.mark()
	s.eval(`document.getElementById('name').value = 'wrong-name-in-the-field'; return 1`)
	_, read := s.replyAtStrip(mark, "a read of the wrong name", func(strip guide.Strip) bool {
		return strip.Number == 1 && strip.Button == guide.ButtonFill
	})
	for _, result := range s.rec.all("result") {
		if strings.Contains(result, "wrong-name") {
			t.Fatalf("a reading holds the field's text: %s", result)
		}
	}
	var reply struct {
		Steps map[string]map[string]json.RawMessage `json:"steps"`
	}
	if err := json.Unmarshal([]byte(read), &reply); err != nil {
		t.Fatal(err)
	}
	if name := string(reply.Steps["name-expiry"]["name"]); name != `{"equal":false}` {
		t.Fatalf("the name reading is %s", name)
	}
	if expires := string(reply.Steps["name-expiry"]["expires"]); len(expires) != len(`"2026-01-01"`) {
		t.Fatalf("the expiry reading is %s", expires)
	}
	for _, state := range s.rec.all("strip") {
		if strings.Contains(state, "wrong-name") {
			t.Fatalf("the strip received the field's text: %s", state)
		}
	}
}

func TestAListMatchReturnsOnlyTheHostsMissingItems(t *testing.T) {
	recipe := testRecipe(t, "review.json")
	s := open(t, recipe)
	s.replyAtStrip(0, "the populated list", func(strip guide.Strip) bool {
		return strip.Number == 0 && strip.Status != "" && s.statuses() == "done done"
	})
	mark := s.rec.mark()
	s.eval(`document.querySelector("#repositories li:last-child").textContent = "someone/else"; return 1`)
	strip, reply := s.replyAtStrip(mark, "the repositories step", func(strip guide.Strip) bool { return strip.Number == 1 })
	if strip.ByHand == "" {
		t.Fatalf("strip: %+v", strip)
	}
	if !strings.Contains(reply, `"listed":{"missing":["octo/two"]}`) || strings.Contains(reply, "someone") || strings.Contains(reply, "octo/one") {
		t.Fatalf("result: %s", reply)
	}
}

func TestExpiringTokenOffersRegenerate(t *testing.T) {
	s := open(t, testRecipe(t, "review.json"))
	s.waitStrip("the review page", func(guide.Strip) bool { return s.statuses() == "done done" })
	soon := time.Now().AddDate(0, 0, 3).Format(time.DateOnly)
	s.visit("/review/1?expires=" + soon)
	s.waitStep(2, "Regenerate")
	s.press()
	waitFor(t, "the relayed click", func() bool { return s.eval(`return String(window.regenerated)`) == "true" })
}

func TestWizardPagesShowTheirOwnSteps(t *testing.T) {
	s := open(t, testRecipe(t, "wizard.json"))
	s.waitStep(1, guide.ButtonFill)
	s.press()
	s.waitStep(1, "Next")
	s.press()
	s.waitStep(2, guide.ButtonFill)
	if got := s.statuses(); got != "done current" {
		t.Fatalf("steps on page 2: %s", got)
	}
	s.eval(`history.back(); return 1`)
	// The page comes back with the name it had, so its step shows Next.
	s.waitStep(1, "Next")
	if got := s.statuses(); got != "current open" {
		t.Fatalf("steps after going back: %s", got)
	}
}

func TestSignInAndOtherPagesOfferNoFill(t *testing.T) {
	s := open(t, testRecipe(t, "form.json"))
	s.waitStep(2, guide.ButtonFill)
	s.visit("/login")
	strip := s.waitStrip("the sign-in state", func(strip guide.Strip) bool { return strip.Title == "Sign in" })
	if strip.Button != "" || !strings.HasPrefix(strip.Status, "Sign in on the page") {
		t.Fatalf("sign-in strip: %+v", strip)
	}
	s.visit("/settings")
	strip = s.waitStrip("the elsewhere strip", func(strip guide.Strip) bool {
		return strip.Button == guide.ButtonOpenPage
	})
	if strip.OpenLink {
		t.Fatalf("elsewhere strip: %+v", strip)
	}
	waitFor(t, "the rendered elsewhere strip", func() bool {
		select {
		case got := <-evalStrip(s.win, `return document.getElementById("status").textContent`):
			return got == strip.Status
		case <-time.After(10 * time.Second):
			t.Fatal("strip eval timed out")
			return false
		}
	})
}

func TestAPageInAnotherLanguageIsGuidedByHand(t *testing.T) {
	s := open(t, testRecipe(t, "form.json"))
	s.waitStep(2, guide.ButtonFill)
	s.visit("/cases/de")
	strip := s.waitStrip("the language strip", func(strip guide.Strip) bool { return strings.Contains(strip.Status, "language") })
	if strip.Button != "" || !strings.HasSuffix(strip.Status, ": de.") || strip.ByHand == "" {
		t.Fatalf("strip: %+v", strip)
	}
}

func TestTwoMatchingControlsStopTheFill(t *testing.T) {
	s := open(t, testRecipe(t, "form.json"))
	s.waitStep(2, guide.ButtonFill)
	s.visit("/cases/two")
	s.waitStep(1, guide.ButtonFill)
	s.press()
	strip := s.waitStep(1, guide.ButtonRetry)
	if strip.Status != "The guide found more than one Name. Set the open fields on the page, or press Retry." || strip.ByHand != "" {
		t.Fatalf("strip: %+v", strip)
	}
	if got := s.eval(`return [...document.querySelectorAll('input[type=text]')].map(i => i.value).join("|")`); got != "|" {
		t.Fatalf("a matching control was set: %q", got)
	}
}

func TestTwoMatchingOptionsAreDistinguishedFromTwoControls(t *testing.T) {
	s := open(t, testRecipe(t, "form.json"))
	s.waitStep(2, guide.ButtonFill)
	s.eval(`const expiry = document.getElementById('expiry'); expiry.value = '7';
		expiry.append(new Option('90 days', 'different')); return 1`)
	s.waitStep(1, guide.ButtonFill)
	s.press()
	if strip := s.waitStep(1, guide.ButtonRetry); strip.Status !=
		"The guide found more than one “90 days” in Expiry. Set it on the page, or press Retry." {
		t.Fatalf("strip: %+v", strip)
	}
}

func TestFillStopsWhenThePageDoesNotKeepTheValue(t *testing.T) {
	s := open(t, testRecipe(t, "form.json"))
	s.waitStep(2, guide.ButtonFill)
	s.eval(`const expiry = document.getElementById('expiry'); expiry.value = '7';
		expiry.addEventListener('change', () => { expiry.value = '7'; }); return 1`)
	s.waitStep(1, guide.ButtonFill)
	s.press()
	if strip := s.waitStep(1, guide.ButtonRetry); strip.Status !=
		"The guide set Expiry, but the page doesn't show the value. Set it on the page, or press Retry." {
		t.Fatalf("strip: %+v", strip)
	}
}

func TestADisabledControlStopsAndRetrySetsOnlyWhatIsLeft(t *testing.T) {
	s := open(t, testRecipe(t, "form.json"))
	s.waitStep(2, guide.ButtonFill)
	s.visit("/cases/disabled?name=agent-credentials-broker%202026-12-01&expires_in=90")
	s.eval(`document.querySelector('input[value=all]').click(); return 1`)
	s.waitStep(3, guide.ButtonFill)
	mark := s.rec.mark()
	s.press()
	strip := s.waitStep(3, guide.ButtonRetry)
	if strip.Status != "The guide set 1 of 3 fields. The page doesn't allow a change to Issues now. Set the open fields on the page, or press Retry." ||
		strip.ByHand != "" {
		t.Fatalf("strip: %+v", strip)
	}
	if got := s.rec.fills(mark); !slices.Equal(got, []string{"contents", "issues"}) {
		t.Fatalf("fills %v", got)
	}
	permissions := s.win.Host().Steps()[2]
	if permissions.Status != guide.StatusStopped || !slices.Equal(permissions.Left, []string{"Issues", "Pull requests"}) {
		t.Fatalf("step list: %+v", permissions)
	}
	// The user sets Issues by hand; Retry sets only Pull requests.
	s.eval(`const issues = document.getElementById('issues'); issues.disabled = false; issues.value = 'write'; return 1`)
	waitFor(t, "the read of Issues", func() bool {
		left := s.win.Host().Steps()[2].Left
		return slices.Equal(left, []string{"Pull requests"})
	})
	mark = s.rec.mark()
	s.press()
	s.waitStep(4, "Generate token")
	if got := s.rec.fills(mark); !slices.Equal(got, []string{"pull-requests"}) {
		t.Fatalf("retry fills %v", got)
	}
}

func TestStopSendsNoFurtherAction(t *testing.T) {
	s := open(t, testRecipe(t, "form.json"))
	s.waitStep(2, guide.ButtonFill)
	s.visit("/tokens/new?name=agent-credentials-broker%202026-12-01&expires_in=90")
	s.eval(`document.querySelector('input[value=all]').click(); return 1`)
	s.waitStep(3, guide.ButtonFill)
	mark := s.rec.mark()
	s.press()
	waitFor(t, "the second fill", func() bool { return len(s.rec.fills(mark)) == 2 })
	s.press() // Stop
	s.waitStep(3, guide.ButtonRetry)
	time.Sleep(300 * time.Millisecond)
	if got := s.rec.fills(mark); !slices.Equal(got, []string{"contents", "issues"}) {
		t.Fatalf("fills %v", got)
	}
	if got := s.eval(`return document.getElementById('pull-requests').value`); got != "none" {
		t.Fatalf("the third permission was touched: %s", got)
	}
}

func TestAFillNeverPressesAButton(t *testing.T) {
	recipe := testRecipe(t, "form.json")
	// A recipe whose fill names a button: the fill must stop, not press it.
	recipe.Steps[1].Fill[0].Control = &guide.Matcher{Role: "button", Text: "Generate token"}
	recipe.Steps[1].Fill[0].Set = guide.SetCheck
	recipe.Steps[1].Fill[0].Option = ""
	s := open(t, recipe)
	s.waitStep(2, guide.ButtonFill)
	s.press()
	s.waitStep(2, guide.ButtonRetry)
	if got := s.eval(`return window.clicks.join(",")`); got != "" {
		t.Fatalf("pressed %s", got)
	}
	for _, label := range []string{"Generate token", "Copy", "Delete", "Regenerate", "Update"} {
		if !strings.Contains(s.eval(`return document.body.innerText`), label) {
			t.Fatalf("the page lacks the button %s", label)
		}
	}
}

func TestRelayClicksThePageButtonOnce(t *testing.T) {
	s := open(t, testRecipe(t, "form.json"))
	s.waitStep(2, guide.ButtonFill)
	s.press()
	s.waitStep(4, "Generate token")
	s.press()
	s.press() // A second press before the page moves on sends nothing.
	strip := s.waitStep(5, guide.ButtonToken)
	if relays := strings.Count(strings.Join(s.rec.all("call"), "\n"), `{"call":"relay"`); relays != 1 {
		t.Fatalf("%d relayed clicks", relays)
	}
	if !strip.Copied {
		t.Fatalf("strip: %+v", strip)
	}
}

func TestAScopeThatMatchesTwiceStopsTheFill(t *testing.T) {
	recipe := testRecipe(t, "form.json")
	// The label is inside one paragraph, but the scope finds every paragraph.
	scoped := &guide.Matcher{Label: "Token name", Within: &guide.Matcher{CSS: "p"}}
	recipe.Steps[0].Read["name"].Control = scoped
	recipe.Steps[0].Fill[0].Control = scoped
	s := open(t, recipe)
	s.waitStep(1, guide.ButtonFill)
	mark := s.rec.mark()
	s.press()
	s.replyAtStrip(mark, "the ambiguous scope to stop the fill", func(strip guide.Strip) bool {
		return strip.Number == 1 && strip.Button == guide.ButtonRetry
	})
	if got := s.rec.fills(0); !slices.Equal(got, []string{"name"}) {
		t.Fatalf("fills %v", got)
	}
	if got := s.eval(`return document.getElementById('name').value`); got != "agent-credentials-broker 2026-12-01" {
		// The prefill set it; the stopped fill must not have changed it.
		t.Fatalf("the name is %q", got)
	}
	results := s.rec.all("result")
	if !slices.ContainsFunc(results, func(r string) bool { return strings.Contains(r, `"stopped":"many"`) }) {
		t.Fatalf("no fill stopped on the ambiguous scope: %v", results)
	}
}

func TestANavigationDuringAFillDiscardsItsResult(t *testing.T) {
	s := open(t, testRecipe(t, "form.json"))
	s.waitStep(2, guide.ButtonFill)
	s.visit("/cases/navigate")
	s.waitStep(1, guide.ButtonFill)
	mark := s.rec.mark()
	s.press()
	s.waitStrip("the page elsewhere", func(strip guide.Strip) bool {
		return strings.Contains(strip.Status, "token page") && strip.Number == 0
	})
	time.Sleep(500 * time.Millisecond)
	if got := s.rec.fills(mark); !slices.Equal(got, []string{"name"}) {
		t.Fatalf("fills %v", got)
	}
	if strip := s.strip(); strip.Button != "" && strip.Button != guide.ButtonOpenPage {
		t.Fatalf("strip: %+v", strip)
	}
}

func TestAReplyForTheWrongStepIsDiscarded(t *testing.T) {
	// A page script that adds a reading of another step to each reply.
	tamper := `const realGuidePage = guidePage;
guidePage = async input => {
  const reply = await realGuidePage(input);
  if (reply.steps && reply.steps['repository-access']) reply.steps['repository-access'].contents = 'write';
  return reply;
};`
	s := open(t, testRecipe(t, "form.json"), guide.PageScript(), tamper)
	strip := s.waitStrip("the mismatch", func(strip guide.Strip) bool { return strip.Status == "The page does not match the guide." })
	if strip.Button != "" {
		t.Fatalf("strip: %+v", strip)
	}
	if got := s.rec.fills(0); len(got) > 0 {
		t.Fatalf("fills %v", got)
	}
}

func TestAFederatedSignInRunsNoScript(t *testing.T) {
	s := open(t, testRecipe(t, "form.json"))
	s.waitStep(2, guide.ButtonFill)
	s.visit("/login")
	s.waitStrip("the sign-in state", func(strip guide.Strip) bool { return strip.Title == "Sign in" })
	s.eval(`document.getElementById('sso').click(); return 1`)
	strip := s.waitStrip("the identity provider", func(strip guide.Strip) bool {
		return strings.HasPrefix(strip.Status, "The guide does nothing on this site.")
	})
	if strip.Button != "" {
		t.Fatalf("strip: %+v", strip)
	}
	waitFor(t, "the identity provider's page", func() bool { return s.eval(`return location.host`) == "idp.test" })
	time.Sleep(1500 * time.Millisecond) // Ticks come each second.
	for _, address := range s.rec.all("call-at") {
		if strings.Contains(address, "idp.test") {
			t.Fatalf("a call on %s", address)
		}
	}
	if got := <-pageConfiguration(s.win); !strings.Contains(got, "title=Test token guide · idp.test") {
		t.Fatalf("window: %s", got)
	}
}

func TestTheGuideLoadsOnlyHTTPS(t *testing.T) {
	s := open(t, testRecipe(t, "form.json"))
	s.waitStep(2, guide.ButtonFill)
	s.visit("/login")
	s.eval(`document.getElementById('plain').click(); return 1`)
	time.Sleep(1500 * time.Millisecond)
	if got := s.eval(`return location.href`); got != "https://guide.test/login" {
		t.Fatalf("the page went to %s", got)
	}
	// WebKit may open a connection for a navigation before its policy
	// decision; no request may travel over it.
	if got := s.net.plainRequests(); len(got) > 0 {
		t.Fatalf("HTTP requests left the view: %v", got)
	}
}

func TestUseThisTokenHoldsItAndTellsTheStripOnlyThatItIsHeld(t *testing.T) {
	s := open(t, testRecipe(t, "form.json"))
	s.waitStep(2, guide.ButtonFill)
	s.visit("/tokens/created")
	s.waitStep(5, guide.ButtonToken)
	value := s.eval(`return document.getElementById('token').value`)
	if !strings.HasPrefix(value, "github_pat_") {
		t.Fatalf("the page shows %q", value)
	}
	pasteboard := pasteboardChanges()
	s.press()
	strip := s.waitStrip("a held token", func(strip guide.Strip) bool { return strip.Held })
	if strip.Button != guide.ButtonClose {
		t.Fatalf("strip: %+v", strip)
	}
	if pasteboardChanges() != pasteboard {
		t.Fatal("the pasteboard changed")
	}
	for _, kind := range []string{"strip", "result", "call", "navigated"} {
		for _, data := range s.rec.all(kind) {
			if strings.Contains(data, value) || strings.Contains(data, "ZZZZZZZZZZ") {
				t.Fatalf("a %s message holds the token", kind)
			}
		}
	}
	s.press() // Close window
	outcome := <-s.outcomes
	var saved string
	if err := outcome.Token.Use(func(b []byte) error { saved = string(b); return nil }); err != nil || saved != value {
		t.Fatal("the outcome does not hold the page's token")
	}
	outcome.Token.Clear()
}

func TestATokenThatCannotBeReadIsNotHeld(t *testing.T) {
	for _, page := range []string{"/tokens/created?value=bad", "/tokens/created?fields=2", "/tokens/created?fields=0"} {
		t.Run(page, func(t *testing.T) {
			s := open(t, testRecipe(t, "form.json"))
			s.waitStep(2, guide.ButtonFill)
			s.visit(page)
			s.waitStep(5, guide.ButtonToken)
			s.press()
			strip := s.waitStrip("the failure", func(strip guide.Strip) bool { return strings.HasPrefix(strip.Status, "The token could not be read") })
			if strip.Held || !strip.Copied || s.win.Host().Held() {
				t.Fatalf("strip: %+v", strip)
			}
			<-evalStrip(s.win, `document.getElementById('copied').click(); return 1`)
			if outcome := <-s.outcomes; outcome.Token != nil || !outcome.ByHand {
				t.Fatalf("outcome: %+v", outcome)
			}
		})
	}
}

func TestCloseDuringAFillSendsNothingMore(t *testing.T) {
	s := open(t, testRecipe(t, "form.json"))
	s.waitStep(2, guide.ButtonFill)
	s.visit("/tokens/new")
	s.waitStep(1, guide.ButtonFill)
	mark := s.rec.mark()
	s.press()
	waitFor(t, "the first fill", func() bool { return len(s.rec.fills(mark)) == 1 })
	s.win.Close()
	outcome := <-s.outcomes
	calls := len(s.rec.all("call"))
	time.Sleep(1500 * time.Millisecond)
	if len(s.rec.all("call")) != calls || outcome.Token != nil || outcome.ByHand {
		t.Fatalf("calls after close, or an outcome: %+v", outcome)
	}
}

func TestTwoGuideWindowsShareNoCookie(t *testing.T) {
	recipe := testRecipe(t, "form.json")
	a, b := open(t, recipe), open(t, recipe)
	a.waitStep(2, guide.ButtonFill)
	b.waitStep(2, guide.ButtonFill)
	if got := a.eval(`document.cookie = 'session=one; max-age=3600; secure'; localStorage.setItem('kept', 'one'); return document.cookie`); got != "session=one" {
		t.Fatalf("window a: %q", got)
	}
	if got := b.eval(`return document.cookie + "|" + localStorage.getItem('kept')`); got != "|<null>" && got != "|null" {
		t.Fatalf("window b sees %q", got)
	}
}

func TestClosingAWindowLeavesNoWebsiteDataOnDisk(t *testing.T) {
	before := websiteData(t)
	s := open(t, testRecipe(t, "form.json"))
	s.waitStep(2, guide.ButtonFill)
	if got := <-pageConfiguration(s.win); !strings.HasPrefix(got, "persistent=0 ") {
		t.Fatalf("page view: %s", got)
	}
	s.eval(`document.cookie = 'session=kept; max-age=86400; secure';
		localStorage.setItem('kept', 'yes');
		await new Promise(resolve => { const open = indexedDB.open('kept'); open.onsuccess = open.onerror = resolve; });
		return 1`)
	s.win.Close()
	<-s.outcomes
	time.Sleep(time.Second)
	after := websiteData(t)
	for file, stamp := range after {
		if before[file] != stamp {
			t.Errorf("website data written: %s", file)
		}
	}
}

// websiteData lists the files where WebKit keeps a process's website data,
// with their size and time.
func websiteData(t *testing.T) map[string]string {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	name := filepath.Base(os.Args[0])
	out := map[string]string{}
	for _, dir := range []string{"WebKit", "Caches", "HTTPStorages", "Cookies", "Application Support", "Saved Application State"} {
		matches, _ := filepath.Glob(filepath.Join(home, "Library", dir, name+"*"))
		for _, match := range matches {
			filepath.Walk(match, func(file string, info os.FileInfo, err error) error {
				if err == nil && !info.IsDir() {
					out[file] = info.ModTime().String() + " " + strconv.FormatInt(info.Size(), 10)
				}
				return nil
			})
		}
	}
	return out
}
