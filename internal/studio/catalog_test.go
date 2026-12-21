//go:build studio

package studio

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/deinspanjer/agent-credentials-broker/app"
)

func TestStateListsGuidesDraftsAndSites(t *testing.T) {
	clone := makeClone(t)
	store := filepath.Join(t.TempDir(), "missing", "store")
	router := studioRouter(t, clone, store)
	empty := result[state](t, callStudio(t, router, "studio.state", nil))
	if empty.Clone != clone || !reflect.DeepEqual(empty.Guides, []entry{}) ||
		!reflect.DeepEqual(empty.Drafts, []entry{}) || !reflect.DeepEqual(empty.Sites, []string{}) {
		t.Fatalf("empty state: %+v", empty)
	}
	if _, err := os.Stat(store); !os.IsNotExist(err) {
		t.Fatalf("listing made a store: %v", err)
	}

	fixture := guideFixture(t)
	writeFixture(t, filepath.Join(clone, "guides", "test-form.json"), fixture)
	writeFixture(t, filepath.Join(clone, "guides", "wrong-name.json"), fixture)
	writeFixture(t, filepath.Join(clone, "guides", "broken.json"), "{")
	writeFixture(t, filepath.Join(clone, "guides", "sites", "profile.json"), "{}")
	writeFixture(t, filepath.Join(store, "drafts", "example.com", "empty", "recipe.json"),
		`{"name":"empty","origin":"https://example.com","steps":[]}`)
	writeFixture(t, filepath.Join(store, "drafts", "guide.test", "with-step", "recipe.json"),
		`{"name":"with-step","origin":"https://guide.test","steps":[{"label":"Name","id":"name"}],"version":9}`)
	writeFixture(t, filepath.Join(store, "drafts", "unreadable.test", "bad-origin", "recipe.json"),
		`{"name":"bad-origin","origin":"https://other.test","steps":[]}`)
	writeFixture(t, filepath.Join(store, "drafts", "unreadable.test", "broken", "recipe.json"), "{")
	writeFixture(t, filepath.Join(store, "drafts", "bad_site", "example", "recipe.json"), "{}")
	writeFixture(t, filepath.Join(store, "drafts", "example.com", "bad--name", "recipe.json"), "{}")

	got := result[state](t, callStudio(t, router, "studio.state", nil))
	wantGuides := []entry{
		{Name: "broken", Problem: "This file is not a recipe."},
		{Name: "test-form", Site: "guide.test", Title: "Test token guide", Service: "guide-test", Version: 1, StepCount: 3},
		{Name: "wrong-name", Problem: "This file is not a recipe."},
	}
	wantDrafts := []entry{
		{Name: "empty", Site: "example.com", FailureCount: 8},
		{Name: "with-step", Site: "guide.test", Version: 9, StepCount: 1, FailureCount: 8},
		{Name: "bad-origin", Site: "unreadable.test", Problem: "This draft cannot be read."},
		{Name: "broken", Site: "unreadable.test", Problem: "This draft cannot be read."},
	}
	if !reflect.DeepEqual(got.Guides, wantGuides) {
		t.Errorf("guides: %+v, want %+v", got.Guides, wantGuides)
	}
	if !reflect.DeepEqual(got.Drafts, wantDrafts) {
		t.Errorf("drafts: %+v, want %+v", got.Drafts, wantDrafts)
	}
	if want := []string{"example.com", "guide.test"}; !reflect.DeepEqual(got.Sites, want) {
		t.Errorf("sites: %v, want %v", got.Sites, want)
	}
}

func TestDraftOpensAfterRestart(t *testing.T) {
	clone, store := makeClone(t), filepath.Join(t.TempDir(), "store")
	router := studioRouter(t, clone, store)
	result[state](t, startAt(t, router, "https://example.com/x", "example-token"))

	router = routerWithOpener(t, clone, store, new(workRecorder).open)
	got := result[state](t, callStudio(t, router, "studio.state", nil))
	if want := []entry{{Name: "example-token", Site: "example.com", FailureCount: 8}}; !reflect.DeepEqual(got.Drafts, want) {
		t.Errorf("drafts after restart: %+v, want %+v", got.Drafts, want)
	}
	openTestDraft(t, router)
	opened := result[workReply](t, callStudio(t, router, "studio.work", nil))
	if want := (workReply{Kind: "draft", Site: "example.com", outline: outline{Name: "example-token", Steps: []string{}}, Failures: emptyDraftFailures()}); !reflect.DeepEqual(opened, want) {
		t.Errorf("draft after restart: %+v, want %+v", opened, want)
	}
}

func TestAFileThatIsNotARecipeDoesNotOpen(t *testing.T) {
	clone, store := makeClone(t), filepath.Join(t.TempDir(), "store")
	writeFixture(t, filepath.Join(clone, "guides", "broken.json"), "{")
	writeFixture(t, filepath.Join(clone, "guides", "test-form.json"), guideFixture(t))
	rec := new(workRecorder)
	home := routerWithOpener(t, clone, store, rec.open)
	list := result[state](t, callStudio(t, home, "studio.state", nil))
	if got := list.Guides[0]; got != (entry{Name: "broken", Problem: "This file is not a recipe."}) {
		t.Fatalf("catalog row: %+v", got)
	}
	assertRefusal(t, callStudio(t, home, "studio.guide.open", map[string]string{"name": "broken"}), "This file is not a recipe.")
	assertOpened(t, callStudio(t, home, "studio.work", nil))
	if rec.count != 0 {
		t.Fatal("the invalid guide opened a window")
	}
	openTestGuide(t, home)
}

func TestOpenRefusesMissingUnreadableAndInvalidPaths(t *testing.T) {
	clone, store := makeClone(t), filepath.Join(t.TempDir(), "store")
	writeFixture(t, filepath.Join(clone, "guides", "broken.json"), "{")
	writeFixture(t, filepath.Join(store, "drafts", "example.com", "broken", "recipe.json"), "{")
	writeFixture(t, filepath.Join(store, "drafts", "example.com", "wrong-name", "recipe.json"), `{"name":"other","origin":"https://example.com"}`)
	writeFixture(t, filepath.Join(store, "drafts", "example.com", "wrong-origin", "recipe.json"), `{"name":"wrong-origin","origin":"https://other.test"}`)
	outside := filepath.Join(t.TempDir(), "test-form.json")
	writeFixture(t, outside, guideFixture(t))
	if err := os.Symlink(outside, filepath.Join(clone, "guides", "test-form.json")); err != nil {
		t.Fatal(err)
	}
	router := studioRouter(t, clone, store)
	for _, tc := range []struct {
		action, site, name, errorText string
	}{
		{"guide", "", "../x", "A guide's name has lowercase letters and digits, in parts joined by single hyphens."},
		{"guide", "", "absent", "No guide or draft has this name."},
		{"guide", "", "broken", "This file is not a recipe."},
		{"guide", "", "test-form", "This file is not a recipe."},
		{"draft", "example.com", "broken", "This draft cannot be read."},
		{"draft", "example.com", "wrong-name", "This draft cannot be read."},
		{"draft", "example.com", "wrong-origin", "This draft cannot be read."},
		{"draft", "example.com", "absent", "No guide or draft has this name."},
		{"draft", "example.com/../..", "example-token", "The address does not name a site that the studio can keep."},
		{"draft", "example.com", "../x", "A guide's name has lowercase letters and digits, in parts joined by single hyphens."},
	} {
		t.Run(tc.action+"/"+tc.site+"/"+tc.name, func(t *testing.T) {
			reply := callStudio(t, router, "studio."+tc.action+".open", map[string]string{"site": tc.site, "name": tc.name})
			assertRefusal(t, reply, tc.errorText)
		})
	}
}

func guideFixture(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile("../../testdata/guide-pages/form.json")
	if err != nil {
		t.Fatal(err)
	}
	var recipe map[string]json.RawMessage
	if err := json.Unmarshal(data, &recipe); err != nil {
		t.Fatal(err)
	}
	var steps []json.RawMessage
	if err := json.Unmarshal(recipe["steps"], &steps); err != nil {
		t.Fatal(err)
	}
	recipe["steps"], err = json.Marshal(steps[:3])
	if err != nil {
		t.Fatal(err)
	}
	data, err = json.Marshal(recipe)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

type studioReply struct {
	Result json.RawMessage
	Error  string
}

func studioRouter(t *testing.T, clone, store string) *app.Router {
	t.Helper()
	home := routerWithOpener(t, clone, store, new(workRecorder).open)
	return home
}

func routerWithOpener(t *testing.T, clone, store string, open Opener) *app.Router {
	t.Helper()
	t.Setenv("GUIDE_STUDIO_STATE", store)
	controls, err := NewControls(clone, store, false, time.After, open)
	if err != nil {
		t.Fatal(err)
	}
	router := app.NewRouter(controls.Actions)
	t.Cleanup(func() { callStudio(t, router, "studio.work.close", nil) })
	return router
}

func callStudio(t *testing.T, router *app.Router, action string, body any) studioReply {
	t.Helper()
	message, err := json.Marshal(map[string]any{"action": action, "body": body})
	if err != nil {
		t.Fatal(err)
	}
	var reply studioReply
	if err := json.Unmarshal(router.Handle(message), &reply); err != nil {
		t.Fatal(err)
	}
	return reply
}

func result[T any](t *testing.T, reply studioReply) T {
	t.Helper()
	if reply.Error != "" {
		t.Fatalf("action refused: %s", reply.Error)
	}
	var value T
	if err := json.Unmarshal(reply.Result, &value); err != nil {
		t.Fatalf("invalid result %s: %v", reply.Result, err)
	}
	return value
}

func assertRefusal(t *testing.T, reply studioReply, want string) {
	t.Helper()
	if reply.Error != want || reply.Result != nil {
		t.Fatalf("got error %q, result %s; want error %q and no result", reply.Error, reply.Result, want)
	}
}

func TestCapturesOutliveTheClone(t *testing.T) {
	s := captureLibrary(t)
	c1 := saveClean(t, s, cleanPage())
	c2 := saveClean(t, s, cleanPage())
	if err := os.RemoveAll(s.clone); err != nil {
		t.Fatal(err)
	}
	r := studioRouter(t, makeClone(t), s.store)
	exploreTestSite(t, r, "https://example.org/")
	got := result[struct{ Captures []capture }](t, callStudio(t, r, "studio.work", nil))
	if !reflect.DeepEqual(got.Captures, []capture{c1, c2}) {
		t.Fatal(got)
	}
}

func TestTheHomeScreenCountsCaptures(t *testing.T) {
	s := captureLibrary(t)
	saveClean(t, s, cleanPage())
	saveClean(t, s, cleanPage())
	r := studioRouter(t, s.clone, s.store)
	result[state](t, startAt(t, r, "https://another.test", "another-guide"))
	got := result[struct {
		Sites         []string
		CaptureCounts map[string]int
	}](t, callStudio(t, r, "studio.state", nil))
	if !reflect.DeepEqual(got.Sites, []string{"another.test", "example.org"}) || got.CaptureCounts["example.org"] != 2 {
		t.Fatal(got)
	}
}
