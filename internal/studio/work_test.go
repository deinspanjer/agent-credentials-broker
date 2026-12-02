package studio

import (
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/deinspanjer/agent-credentials-broker/app"
	"github.com/deinspanjer/agent-credentials-broker/internal/guide"
)

type fakeWindow struct{ address string }

func (w *fakeWindow) Address() string { return w.address }

type workRecorder struct {
	work   Work
	window *fakeWindow
	closed func()
	count  int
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
	home, _ := studioRouters(t, makeClone(t), filepath.Join(t.TempDir(), "store"), rec.open)
	result[state](t, startAt(t, home, "https://example.com/private?value=fixture", "example-token"))
	openTestDraft(t, home)
	want := Work{Kind: "draft", Site: "example.com", Name: "example-token", Recipe: &guide.Recipe{
		Name: "example-token", Title: "example-token", Origin: "https://example.com", Open: "https://example.com/",
	}}
	if !reflect.DeepEqual(rec.work, want) {
		t.Fatalf("draft work: %+v, recipe %+v", rec.work, rec.work.Recipe)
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
	home, _ := studioRouters(t, clone, filepath.Join(t.TempDir(), "store"), rec.open)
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
	home, _ := studioRouters(t, makeClone(t), filepath.Join(t.TempDir(), "store"), rec.open)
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
	home, _ := studioRouters(t, clone, store, rec.open)

	assertRefusal(t, startAt(t, home, "https://example.com/", "legacy-token"), "A guide or a draft already has this name.")
	got := result[state](t, startAt(t, home, "https://Example.com:443/settings", "example-token"))
	wantDrafts := []entry{{Name: "example-token", Site: "example.com"}, {Name: "legacy-token", Site: "example.com"}}
	if !reflect.DeepEqual(got.Drafts, wantDrafts) || !reflect.DeepEqual(got.Sites, []string{"example.com"}) {
		t.Fatalf("drafts = %+v, sites = %v", got.Drafts, got.Sites)
	}
	created := filepath.Join(store, "drafts", "example.com", "example-token", "recipe.json")
	if data, err := os.ReadFile(created); err != nil || !strings.Contains(string(data), `"origin": "https://example.com"`) {
		t.Fatalf("new draft: %s (%v)", data, err)
	}
	for _, row := range got.Drafts {
		assertOpened(t, callStudio(t, home, "studio.draft.open", map[string]string{"site": row.Site, "name": row.Name}))
		if rec.work.Recipe.Open != "https://example.com/" || rec.work.Recipe.Origin != "https://example.com" || rec.work.Name != row.Name {
			t.Fatalf("opening %s: %+v", row.Name, rec.work.Recipe)
		}
		rec.closed()
	}
	if data, err := os.ReadFile(legacy); err != nil || string(data) != legacyRecipe {
		t.Fatalf("legacy draft changed: %s (%v)", data, err)
	}
}

func TestOneWorkWindowAtATime(t *testing.T) {
	clone := makeClone(t)
	writeFixture(t, filepath.Join(clone, "guides", "test-form.json"), guideFixture(t))
	rec := new(workRecorder)
	home, panel := studioRouters(t, clone, filepath.Join(t.TempDir(), "store"), rec.open)
	result[state](t, startAt(t, home, "https://example.com", "example-token"))
	exploreTestSite(t, home, "https://example.net/settings")
	for action, body := range map[string]map[string]string{
		"studio.draft.open": {"site": "example.com", "name": "example-token"},
		"studio.guide.open": {"name": "test-form"},
		"studio.explore":    {"address": "https://other.test/"},
	} {
		assertRefusal(t, callStudio(t, home, action, body), "A work window is open. Close it before you open another.")
	}
	if got := result[workReply](t, callStudio(t, panel, "studio.work", nil)); rec.count != 1 || got.Kind != "site" || got.Site != "example.net" {
		t.Fatalf("%d opens, panel: %+v", rec.count, got)
	}
	rec.closed()
	openTestDraft(t, home)
	if rec.count != 2 || rec.work.Kind != "draft" {
		t.Fatalf("the next open did not open the draft: %d opens, %+v", rec.count, rec.work)
	}
}

func TestThePanelAnswersWhatIsOpen(t *testing.T) {
	clone, store := makeClone(t), filepath.Join(t.TempDir(), "store")
	writeFixture(t, filepath.Join(clone, "guides", "test-form.json"), guideFixture(t))
	writeFixture(t, filepath.Join(store, "drafts", "example.com", "example-token", "recipe.json"),
		`{"name":"example-token","origin":"https://example.com","steps":[{"label":"A saved label"}]}`)
	rec := new(workRecorder)
	home, panel := studioRouters(t, clone, store, rec.open)
	assertRefusal(t, callStudio(t, panel, "studio.work", nil), "No work window is open.")
	assertRefusal(t, callStudio(t, home, "studio.work", nil), "The app asked for an action that it does not have.")
	for _, tc := range []struct {
		open func()
		want workReply
	}{
		{func() { exploreTestSite(t, home, "https://example.com/settings") }, workReply{Kind: "site", Site: "example.com"}},
		{func() { openTestDraft(t, home) }, workReply{Kind: "draft", Site: "example.com", outline: outline{Name: "example-token", Steps: []string{"A saved label"}}}},
		{func() { openTestGuide(t, home) }, workReply{Kind: "guide", Site: "guide.test", outline: outline{
			Name: "test-form", Title: "Test token guide", Service: "guide-test", Version: 1,
			Interruptions: []string{"Sign in"}, Steps: []string{"Name and expiry", "Repository access", "Permissions"},
		}}},
	} {
		tc.open()
		tc.want.Address = "https://" + tc.want.Site + "/current?fixture=one"
		rec.window.address = tc.want.Address
		if got := result[workReply](t, callStudio(t, panel, "studio.work", nil)); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("panel: %+v, want %+v", got, tc.want)
		}
		rec.closed()
		assertRefusal(t, callStudio(t, panel, "studio.work", nil), "No work window is open.")
	}
}
