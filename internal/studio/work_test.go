//go:build studio

package studio

import (
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/deinspanjer/agent-credentials-broker/app"
	"github.com/deinspanjer/agent-credentials-broker/internal/guide"
)

type fakeWindow struct {
	reloaded      *guide.Recipe
	reloadValues  guide.Values
	address       string
	closed        atomic.Bool
	revision      atomic.Uint64
	reloadCount   atomic.Int32
	onRevision    func()
	onPanelChange func()
	onOpening     func() bool
	run           func([]byte, func([]byte, bool))
}

func (w *fakeWindow) Address() string { return w.address }
func (w *fakeWindow) Closed() bool    { return w.closed.Load() }
func (w *fakeWindow) Close()          { w.closed.Store(true) }
func (w *fakeWindow) DocumentRevision() uint64 {
	if w.onRevision != nil {
		w.onRevision()
	}
	return w.revision.Load()
}
func (w *fakeWindow) Run(_ string, input []byte, done func([]byte, bool)) {
	if w.run != nil {
		w.run(input, done)
	} else {
		done(nil, false)
	}
}
func (w *fakeWindow) Reload(r *guide.Recipe, v guide.Values) {
	w.reloaded, w.reloadValues = r, v
	w.reloadCount.Add(1)
}
func (w *fakeWindow) PanelChanged() {
	if w.onPanelChange != nil {
		w.onPanelChange()
	}
}

func (w *fakeWindow) LoadOpening() bool {
	if w.onOpening != nil {
		return w.onOpening()
	}
	return !w.Closed()
}

type workRecorder struct {
	work   Work
	window *fakeWindow
	closed func()
	count  int
}

type delayedWindow struct {
	fakeWindow
	requested chan struct{}
}

func (w *delayedWindow) Close() { close(w.requested) }

func TestClosingWaitsForThePage(t *testing.T) {
	for _, timeout := range []bool{false, true} {
		t.Run(map[bool]string{false: "closed", true: "timeout"}[timeout], func(t *testing.T) {
			opening, release := make(chan struct{}), make(chan struct{})
			waiting, deadline := make(chan time.Duration, 1), make(chan time.Time, 1)
			page := &delayedWindow{requested: make(chan struct{})}
			w := workWindows{
				open: func(Work, func()) Window {
					close(opening)
					<-release
					return page
				},
				after: func(d time.Duration) <-chan time.Time { waiting <- d; return deadline },
			}
			go w.show(Work{}, nil, nil)
			<-opening
			if err := w.show(Work{}, nil, nil); err != errWorkOpen {
				t.Fatalf("second open before first returns: %v", err)
			}
			done := make(chan error, 2)
			for range 2 {
				go func() { _, err := w.closeSite(nil); done <- err }()
				if d := <-waiting; d != 10*time.Second {
					t.Fatalf("close deadline: %s", d)
				}
			}
			close(release)
			<-page.requested
			select {
			case <-done:
				t.Fatal("returned before native teardown")
			default:
			}
			var want error
			if timeout {
				close(deadline)
				want = errCloseTimeout
			} else {
				page.closed.Store(true)
			}
			for range 2 {
				if err := <-done; err != want {
					t.Fatalf("close returned %v, want %v", err, want)
				}
			}
			if !timeout {
				if result, err := w.closeSite(nil); result != nil || err != nil {
					t.Fatalf("close when empty: %v %v", result, err)
				}
			}
		})
	}
}

func (r *workRecorder) open(work Work, closed func()) Window {
	r.count++
	r.work, r.closed = work, closed
	r.window = &fakeWindow{}
	return r.window
}

type workReply struct {
	Kind, Site, Address string
	outline
	Failures []workFailure
	Runs     bool
}

func emptyDraftFailures() []workFailure {
	var result []workFailure
	for _, place := range []string{"title", "version", "service", "credential", "routes", "languages", "opening address", "steps"} {
		result = append(result, workFailure{"The recipe", place, "a required value is missing", 0})
	}
	return result
}

func openTestDraft(t *testing.T, home *app.Router) {
	t.Helper()
	assertOpened(t, callStudio(t, home, "studio.draft.open", map[string]string{"site": "example.com", "name": "example-token"}))
}

func openTestGuide(t *testing.T, home *app.Router) {
	t.Helper()
	assertOpened(t, callStudio(t, home, "studio.guide.open", map[string]string{"name": "test-form"}))
}

func exploreTestSite(t *testing.T, home *app.Router, address string) proposal {
	t.Helper()
	return result[proposal](t, callStudio(t, home, "studio.explore", map[string]string{"address": address}))
}

func assertOpened(t *testing.T, reply studioReply) {
	t.Helper()
	if reply.Error != "" || string(reply.Result) != "null" {
		t.Fatalf("open returned %+v, want success with no result", reply)
	}
}

func TestADraftOpensOnTheRootOfItsSite(t *testing.T) {
	rec := new(workRecorder)
	home := routerWithOpener(t, makeClone(t), filepath.Join(t.TempDir(), "store"), rec.open)
	result[state](t, startAt(t, home, "https://example.com/private?value=fixture", "example-token"))
	openTestDraft(t, home)
	want := Work{Kind: "draft", Site: "example.com", Name: "example-token", Recipe: &guide.Recipe{
		Name: "example-token", Title: "example-token", Origin: "https://example.com",
	}}
	want.failures = emptyDraftFailures()
	got := rec.work
	got.recipeDigest = ""
	got.guideHasDraft = false
	got.Values = guide.Values{}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("draft work: %+v, recipe %+v", rec.work, rec.work.Recipe)
	}
	host := guide.NewHost(rec.work.Recipe, rec.work.Values)
	host.NoRelay()
	if got := host.OpenAddress(); got != "https://example.com/" {
		t.Fatalf("draft opens at %q, want its site root", got)
	}
}

func TestAGuideOpensOnItsOpeningAddress(t *testing.T) {
	clone := makeClone(t)
	data, err := os.ReadFile("../../testdata/guide-pages/form.json")
	if err != nil {
		t.Fatal(err)
	}
	writeFixture(t, filepath.Join(clone, "guides", "test-form.json"), string(data))
	rec := new(workRecorder)
	home := routerWithOpener(t, clone, filepath.Join(t.TempDir(), "store"), rec.open)
	before := time.Now().Format(time.DateOnly)
	openTestGuide(t, home)
	after := time.Now().Format(time.DateOnly)
	recipe, failures := guide.Parse(data)
	work := rec.work
	if len(failures) != 0 || !reflect.DeepEqual(work.Recipe, recipe) || work.Kind != "guide" || work.Site != "guide.test" || work.Name != "test-form" {
		t.Fatalf("guide work: %+v, recipe check: %v", work, failures)
	}
	values := work.Values
	date := values.Today.In(time.Local).Format(time.DateOnly)
	if date != before && date != after {
		t.Fatalf("test date %q is not the local date", date)
	}
	if values.ExpiryDays != 7 || values.Contents != guide.AccessRead || values.Issues != guide.AccessRead ||
		values.PullRequests != guide.AccessRead || values.AllRepositories || len(values.Repositories) != 0 {
		t.Fatalf("incorrect test values: %+v", values)
	}
	address, err := url.Parse(guide.NewHost(work.Recipe, values).OpenAddress())
	if err != nil {
		t.Fatal(err)
	}
	wantQuery := url.Values{
		"name": {"guide-studio test " + date}, "expires_in": {"7"},
		// These parameters are literals in the fixture recipe's opening URL.
		"contents": {"write"}, "issues": {"write"}, "pull_requests": {"write"},
	}
	if address.Scheme != "https" || address.Host != "guide.test" || address.Path != "/tokens/new" || !reflect.DeepEqual(address.Query(), wantQuery) {
		t.Errorf("opening address: %s, want https://guide.test/tokens/new with %v", address, wantQuery)
	}
}

func TestExploringOpensTheAddressAndProposesAName(t *testing.T) {
	rec := new(workRecorder)
	home := routerWithOpener(t, makeClone(t), filepath.Join(t.TempDir(), "store"), rec.open)
	assertRefusal(t, callStudio(t, home, "studio.explore", map[string]string{"address": "http://example.com/tokens"}), "The address must be an HTTPS address.")
	if rec.count != 0 {
		t.Fatal("an HTTP address opened a work window")
	}
	const address = "https://example.com:443/settings"
	if got := exploreTestSite(t, home, address); got != (proposal{Site: "example.com", Name: "example-"}) {
		t.Fatalf("proposal: %+v", got)
	}
	want := Work{Kind: "site", Site: "example.com", Recipe: &guide.Recipe{
		Title: "example.com", Origin: "https://example.com", Open: address,
	}}
	if !reflect.DeepEqual(rec.work, want) {
		t.Fatalf("site work: %+v, recipe %+v", rec.work, rec.work.Recipe)
	}
}

func TestExplicitDefaultPortDraftsUseOneSite(t *testing.T) {
	clone, store := makeClone(t), filepath.Join(t.TempDir(), "store")
	legacy := filepath.Join(store, "drafts", "example.com:443", "legacy-token", "recipe.json")
	const legacyRecipe = `{"name":"legacy-token","origin":"https://example.com:443","steps":[]}`
	writeFixture(t, legacy, legacyRecipe)
	rec := new(workRecorder)
	home := routerWithOpener(t, clone, store, rec.open)

	assertRefusal(t, startAt(t, home, "https://example.com/", "legacy-token"), "A guide or a draft already has this name.")
	got := result[state](t, startAt(t, home, "https://Example.com:443/settings", "example-token"))
	wantDrafts := []entry{{Name: "example-token", Site: "example.com", FailureCount: 8}, {Name: "legacy-token", Site: "example.com", FailureCount: 8}}
	if !reflect.DeepEqual(got.Drafts, wantDrafts) || !reflect.DeepEqual(got.Sites, []string{"example.com"}) {
		t.Fatalf("drafts = %+v, sites = %v", got.Drafts, got.Sites)
	}
	created := filepath.Join(store, "drafts", "example.com", "example-token", "recipe.json")
	if data, err := os.ReadFile(created); err != nil || !strings.Contains(string(data), `"origin": "https://example.com"`) {
		t.Fatalf("new draft: %s (%v)", data, err)
	}
	for _, row := range got.Drafts {
		assertOpened(t, callStudio(t, home, "studio.draft.open", map[string]string{"site": row.Site, "name": row.Name}))
		if rec.work.Recipe.Open != "" || rec.work.Recipe.Origin != "https://example.com" || rec.work.Name != row.Name {
			t.Fatalf("opening %s: %+v", row.Name, rec.work.Recipe)
		}
		rec.closed()
	}
	if data, err := os.ReadFile(legacy); err != nil || string(data) != legacyRecipe {
		t.Fatalf("legacy draft changed: %s (%v)", data, err)
	}
}

func TestOneOpenAtATime(t *testing.T) {
	clone := makeClone(t)
	writeFixture(t, filepath.Join(clone, "guides", "test-form.json"), guideFixture(t))
	rec := new(workRecorder)
	home := routerWithOpener(t, clone, filepath.Join(t.TempDir(), "store"), rec.open)
	result[state](t, startAt(t, home, "https://example.com", "example-token"))
	exploreTestSite(t, home, "https://example.net/settings")
	for action, body := range map[string]map[string]string{
		"studio.draft.open": {"site": "example.com", "name": "example-token"},
		"studio.guide.open": {"name": "test-form"},
		"studio.explore":    {"address": "https://other.test/"},
	} {
		assertRefusal(t, callStudio(t, home, action, body), "A site is open. Go back to Home before you open another.")
	}
	if got := result[workReply](t, callStudio(t, home, "studio.work", nil)); rec.count != 2 || got.Kind != "site" || got.Site != "example.net" {
		t.Fatalf("%d opens, panel: %+v", rec.count, got)
	}
	lateCallback := rec.closed
	rec.window.Close()
	openTestDraft(t, home)
	lateCallback()
	if got := result[workReply](t, callStudio(t, home, "studio.work", nil)); got.Kind != "draft" {
		t.Fatalf("old close callback cleared new draft: %+v", got)
	}
	if rec.count != 3 || rec.work.Kind != "draft" {
		t.Fatalf("the next open did not open the draft: %d opens, %+v", rec.count, rec.work)
	}
}

func TestEarlyCloseCallbackDoesNotFreeAPendingOpen(t *testing.T) {
	called, release := make(chan struct{}), make(chan struct{})
	page := &fakeWindow{}
	w := workWindows{open: func(work Work, closed func()) Window {
		if work.Name == "second" {
			return &fakeWindow{}
		}
		page.Close()
		closed()
		close(called)
		<-release
		return page
	}}
	done := make(chan error, 1)
	go func() { done <- w.show(Work{}, nil, nil) }()
	<-called
	second := w.show(Work{Name: "second"}, nil, nil)
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if second != errWorkOpen {
		t.Fatalf("second open while the first opener was still running: %v", second)
	}
	if view, err := w.describe(nil); view != nil || err != nil {
		t.Fatalf("already closed site: %v (%v)", view, err)
	}
}

func TestTheLeftColumnAsksWhatIsOpen(t *testing.T) {
	clone, store := makeClone(t), filepath.Join(t.TempDir(), "store")
	writeFixture(t, filepath.Join(clone, "guides", "test-form.json"), guideFixture(t))
	writeFixture(t, filepath.Join(store, "drafts", "example.com", "example-token", "recipe.json"),
		`{"name":"example-token","origin":"https://example.com","steps":[{"label":"A saved label"}]}`)
	rec := new(workRecorder)
	home := routerWithOpener(t, clone, store, rec.open)
	assertOpened(t, callStudio(t, home, "studio.work", nil))
	for _, tc := range []struct {
		open func()
		want workReply
	}{
		{func() { exploreTestSite(t, home, "https://example.com/settings") }, workReply{Kind: "site", Site: "example.com"}},
		{func() { openTestDraft(t, home) }, workReply{Kind: "draft", Site: "example.com", outline: outline{Name: "example-token", Steps: []string{"A saved label"}},
			Failures: append(emptyDraftFailures()[:7], workFailure{"Step 1 “A saved label”", "id", "a required value is missing", 1},
				workFailure{"Step 1 “A saved label”", "page element selector", "a required value is missing", 1}, workFailure{"Step 1 “A saved label”", "by-hand sentence", "a required value is missing", 1})}},
		{func() { openTestGuide(t, home) }, workReply{Kind: "guide", Site: "guide.test", Failures: []workFailure{}, Runs: true, outline: outline{
			Name: "test-form", Title: "Test token guide", Service: "guide-test", Version: 1,
			Interruptions: []string{"Sign in"}, Steps: []string{"Name and expiry", "Repository access", "Permissions"},
		}}},
	} {
		tc.open()
		tc.want.Address = "https://" + tc.want.Site + "/current?fixture=one"
		rec.window.address = tc.want.Address
		if got := result[workReply](t, callStudio(t, home, "studio.work", nil)); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("panel: %+v, want %+v", got, tc.want)
		}
		rec.window.Close()
		assertOpened(t, callStudio(t, home, "studio.work", nil))
		rec.closed()
	}
}

// Signal when draft.start first checks the explored window, so the menu
// check competes with a start whose store lock is held by another writer.
type observedSite struct {
	fakeWindow
	checked chan struct{}
	once    sync.Once
}

func (w *observedSite) Closed() bool {
	w.once.Do(func() { close(w.checked) })
	return w.fakeWindow.Closed()
}
func TestContendedDraftStartLeavesTheWindowMenuAvailable(t *testing.T) {
	clone, store := makeClone(t), filepath.Join(t.TempDir(), "store")
	blocker, err := lockStore(store, clone, true)
	if err != nil {
		t.Fatal(err)
	}
	release := sync.OnceFunc(blocker.close)
	defer release()
	window := &observedSite{checked: make(chan struct{})}
	controls, err := NewControls(clone, store, false, time.After, func(Work, func()) Window { return window })
	if err != nil {
		t.Fatal(err)
	}
	router := app.NewRouter(controls.Actions)
	exploreTestSite(t, router, "https://example.com/")
	started := make(chan studioReply, 1)
	go func() { started <- callStudio(t, router, "studio.draft.start", map[string]string{"name": "new-guide"}) }()
	<-window.checked
	menu := make(chan bool, 1)
	go func() { menu <- controls.BackToHome(true) }()
	select {
	case wasOpen := <-menu:
		if !wasOpen {
			t.Fatal("menu lost the open site")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Window menu waited for the store lock")
	}
	release()
	assertRefusal(t, <-started, string(errExploreFirst))
	if _, err := os.Stat(filepath.Join(store, "drafts")); !os.IsNotExist(err) {
		t.Fatal("stale start published a draft", err)
	}
}
