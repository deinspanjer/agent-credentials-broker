package studio

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"testing"

	"github.com/deinspanjer/agent-credentials-broker/app"
)

func TestExploreProposesFromTheSite(t *testing.T) {
	router := studioRouter(t, makeClone(t), filepath.Join(t.TempDir(), "store"))
	for _, tc := range []struct{ address, site, name string }{
		{"https://example.com/settings", "example.com", "example-"},
		{"https://api.github.com", "api.github.com", "github-"},
		{"https://localhost", "localhost", "localhost-"},
		{"https://example.com:8443/x", "example.com:8443", "example-"},
		{"https://API.My-Site.test", "api.my-site.test", "my-site-"},
	} {
		t.Run(tc.address, func(t *testing.T) {
			got := result[proposal](t, callStudio(t, router, "studio.explore", map[string]string{"address": tc.address}))
			if got != (proposal{Site: tc.site, Name: tc.name}) {
				t.Errorf("proposal: %+v", got)
			}
		})
	}
}

func TestStartRefusesBadAddressesAndNamesWithoutMakingAStore(t *testing.T) {
	clone, store := makeClone(t), filepath.Join(t.TempDir(), "missing", "store")
	writeFixture(t, filepath.Join(clone, "guides", "written.json"), "{")
	router := studioRouter(t, clone, store)
	const (
		httpsText = "The address must be an HTTPS address."
		siteText  = "The address does not name a site that the studio can keep."
		nameText  = "A guide's name has lowercase letters and digits, in parts joined by single hyphens."
	)
	for _, tc := range []struct{ address, errorText string }{
		{"http://example.com/tokens", httpsText},
		{"https://[::1]/", siteText},
		{"example.com", httpsText},
	} {
		t.Run(tc.address, func(t *testing.T) {
			assertRefusal(t, callStudio(t, router, "studio.explore", map[string]string{"address": tc.address}), tc.errorText)
			assertRefusal(t, startAt(t, router, tc.address, "valid-name"), tc.errorText)
		})
	}
	for _, name := range []string{"example-", "Example-Token", "a--b"} {
		assertRefusal(t, startAt(t, router, "https://example.com/x", name), nameText)
	}
	assertRefusal(t, startAt(t, router, "https://example.com/x", "written"), "A guide or a draft already has this name.")
	if _, err := os.Stat(filepath.Dir(store)); !os.IsNotExist(err) {
		t.Fatalf("a refusal touched the disk: %v", err)
	}
}

func TestFirstDraftKeepsOnlyItsOriginInThePrivateStore(t *testing.T) {
	parent := filepath.Join(t.TempDir(), "state")
	store := filepath.Join(parent, "store")
	router := studioRouter(t, makeClone(t), store)
	reply := startAt(t, router, "https://Example.com:8443/fixture-login?name=fixture-user#private", "example-token")
	got := result[state](t, reply)
	if !reflect.DeepEqual(got.Drafts, []entry{{Name: "example-token", Site: "example.com:8443"}}) ||
		!reflect.DeepEqual(got.Sites, []string{"example.com:8443"}) {
		t.Errorf("state after creating a draft: %+v", got)
	}

	draftDir := filepath.Join(store, "drafts", "example.com:8443", "example-token")
	path := filepath.Join(draftDir, "recipe.json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var recipe map[string]any
	if err := json.Unmarshal(data, &recipe); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"name": "example-token", "origin": "https://example.com:8443", "steps": []any{}}
	if !reflect.DeepEqual(recipe, want) {
		t.Errorf("saved draft: %s", data)
	}
	for loc, mode := range map[string]os.FileMode{
		parent: 0o755, store: 0o700, filepath.Join(store, "drafts"): 0o700,
		filepath.Dir(draftDir): 0o700, draftDir: 0o700, path: 0o600,
	} {
		if info, err := os.Stat(loc); err != nil || info.Mode().Perm() != mode {
			t.Errorf("%s: got %v (%v), want mode %04o", loc, info, err, mode)
		}
	}
}

func TestDraftNamesAreSharedBetweenSitesAndHandlers(t *testing.T) {
	clone, store := makeClone(t), filepath.Join(t.TempDir(), "store")
	first := studioRouter(t, clone, store)
	second := studioRouter(t, clone, store)
	ready := make(chan struct{})
	replies := make(chan studioReply, 2)
	var writers sync.WaitGroup
	for address, router := range map[string]*app.Router{"https://example.com": first, "https://example.org": second} {
		writers.Add(1)
		go func() {
			defer writers.Done()
			<-ready
			replies <- startAt(t, router, address, "same-name")
		}()
	}
	close(ready)
	writers.Wait()
	close(replies)
	var successes, refusals int
	for reply := range replies {
		if reply.Error == "" {
			successes++
		} else {
			assertRefusal(t, reply, "A guide or a draft already has this name.")
			refusals++
		}
	}
	if successes != 1 || refusals != 1 {
		t.Fatalf("starts: %d succeeded, %d refused", successes, refusals)
	}
	got := result[state](t, callStudio(t, first, "studio.state", nil))
	if len(got.Drafts) != 1 {
		t.Errorf("drafts: %+v", got.Drafts)
	}
	for _, address := range []string{"https://example.com", "https://example.org"} {
		assertRefusal(t, startAt(t, first, address, "same-name"), "A guide or a draft already has this name.")
	}
}

func TestStartRechecksStorePermissions(t *testing.T) {
	store := filepath.Join(t.TempDir(), "store")
	if err := os.Mkdir(store, 0o700); err != nil {
		t.Fatal(err)
	}
	router := studioRouter(t, makeClone(t), store)
	if err := os.Chmod(store, 0o755); err != nil {
		t.Fatal(err)
	}
	assertRefusal(t, startAt(t, router, "https://example.com", "new-token"),
		"The studio's store can be read by other users. Make its directory readable by you alone.")
	entries, err := os.ReadDir(store)
	if err != nil || len(entries) != 0 {
		t.Fatalf("a refusal wrote to the store: %v, %v", entries, err)
	}
}

func startAt(t *testing.T, router *app.Router, address, name string) studioReply {
	t.Helper()
	return callStudio(t, router, "studio.draft.start", map[string]string{"address": address, "name": name})
}
