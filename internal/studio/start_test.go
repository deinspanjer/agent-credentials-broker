//go:build studio

package studio

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sync"
	"testing"

	"github.com/deinspanjer/agent-credentials-broker/app"
)

func TestExploreProposesFromTheSite(t *testing.T) {
	clone, store := makeClone(t), filepath.Join(t.TempDir(), "store")
	for _, tc := range []struct{ address, site, name string }{
		{"https://example.com/settings", "example.com", "example-"},
		{"https://api.github.com", "api.github.com", "github-"},
		{"https://localhost", "localhost", "localhost-"},
		{"https://example.com:8443/x", "example.com:8443", "example-"},
		{"https://API.My-Site.test", "api.my-site.test", "my-site-"},
	} {
		t.Run(tc.address, func(t *testing.T) {
			router := studioRouter(t, clone, store)
			got := result[proposal](t, callStudio(t, router, "studio.explore", map[string]string{"address": tc.address}))
			if got != (proposal{Site: tc.site, Name: tc.name}) {
				t.Errorf("proposal: %+v", got)
			}
		})
	}
}

func TestExploringAnAddressWithoutAScheme(t *testing.T) {
	router := studioRouter(t, makeClone(t), filepath.Join(t.TempDir(), "store"))
	reply := callStudio(t, router, "studio.explore", map[string]string{"address": "example.com/settings"})
	got := result[proposal](t, reply)
	if got != (proposal{Site: "example.com", Name: "example-"}) {
		t.Fatalf("proposal: %+v", got)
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
		{"ftp://example.com/", httpsText},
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
	if !reflect.DeepEqual(got.Drafts, []entry{{Name: "example-token", Site: "example.com:8443", FailureCount: 8}}) ||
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
		store: 0o700, filepath.Join(store, "drafts"): 0o700,
		filepath.Dir(draftDir): 0o700, draftDir: 0o700, path: 0o600,
	} {
		if info, err := os.Stat(loc); err != nil || info.Mode().Perm() != mode {
			t.Errorf("%s: got %v (%v), want mode %04o", loc, info, err, mode)
		}
	}
	info, err := os.Stat(parent)
	if err != nil {
		t.Fatal(err)
	}
	mode := info.Mode().Perm()
	if mode&^0o755 != 0 {
		t.Errorf("parent mode %04o is more permissive than 0755", mode)
	}
	if os.Getenv("STUDIO_TEST_PRIVATE_PARENT") == "1" && mode != 0o700 {
		t.Errorf("parent mode under umask 077: got %04o, want 0700", mode)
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

func TestStartRefusesWhenStoreLinkChangesAfterLock(t *testing.T) {
	clone, parent := makeClone(t), t.TempDir()
	original, replacement := filepath.Join(parent, "original"), filepath.Join(parent, "replacement")
	for _, path := range []string{original, replacement} {
		if err := os.Mkdir(path, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	alias := filepath.Join(parent, "store")
	if err := os.Symlink(original, alias); err != nil {
		t.Fatal(err)
	}
	lock, err := lockStore(alias, clone, true)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.close()
	newAlias := filepath.Join(parent, "replacement-link")
	if err := os.Symlink(replacement, newAlias); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(newAlias, alias); err != nil {
		t.Fatal(err)
	}

	s := library{clone: clone, store: alias}
	if err := s.startDraftLocked(lock, "example.com", "new-token", nil); !errors.Is(err, errStoreChanged) {
		t.Errorf("starting a draft after the store link changed: %v", err)
	}
	for _, path := range []string{original, replacement} {
		entries, err := os.ReadDir(path)
		if err != nil || len(entries) != 0 {
			t.Errorf("starting a draft touched %s: %v, %v", path, entries, err)
		}
	}
}

func TestMixedCaseDraftKeysAreUnreadableAndReserveTheirNames(t *testing.T) {
	clone, store := makeClone(t), filepath.Join(t.TempDir(), "store")
	writeFixture(t, filepath.Join(store, "drafts", "EXAMPLE.COM", "Existing-Token", "recipe.json"),
		`{"name":"existing-token","origin":"https://example.com","steps":[]}`)
	router := studioRouter(t, clone, store)
	got := result[state](t, callStudio(t, router, "studio.state", nil))
	want := []entry{{Name: "Existing-Token", Site: "EXAMPLE.COM", Problem: "This draft cannot be read."}}
	if !reflect.DeepEqual(got.Drafts, want) || len(got.Sites) != 0 {
		t.Errorf("mixed-case draft: got %+v, want %+v and no readable sites", got, want)
	}
	assertRefusal(t, callStudio(t, router, "studio.draft.open", map[string]string{
		"site": "example.com", "name": "existing-token",
	}), "This draft cannot be read.")
	assertRefusal(t, startAt(t, router, "https://other.test", "existing-token"),
		"A guide or a draft already has this name.")
	assertRefusal(t, startAt(t, router, "https://example.com", "different-token"),
		"This draft cannot be read.")
}

func TestInterruptedDraftIsUnlistedAndCanBeRetried(t *testing.T) {
	const crash = "STUDIO_TEST_INTERRUPTED_STORE"
	if store := os.Getenv(crash); store != "" {
		lock, err := lockStore(store, os.Getenv("STUDIO_TEST_INTERRUPTED_CLONE"), true)
		if err != nil {
			t.Fatal(err)
		}
		defer lock.close()
		site, err := draftSiteForWrite(lock.root, "example.com")
		if err != nil {
			t.Fatal(err)
		}
		defer site.Close()
		err = lock.writeDraft(store, site, "interrupted", exitDuringWrite{}, nil)
		t.Fatalf("did not reach draft write: %v", err)
	}

	clone, store := makeClone(t), filepath.Join(t.TempDir(), "store")
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestInterruptedDraftIsUnlistedAndCanBeRetried$")
	cmd.Env = []string{"HOME=" + t.TempDir(), crash + "=" + store, "STUDIO_TEST_INTERRUPTED_CLONE=" + clone}
	output, err := cmd.CombinedOutput()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 91 {
		t.Fatalf("child did not exit during draft write: %v\n%s", err, output)
	}

	router := studioRouter(t, clone, store)
	got := result[state](t, callStudio(t, router, "studio.state", nil))
	if len(got.Drafts) != 0 {
		t.Errorf("interrupted start left a listed draft: %+v", got.Drafts)
	}
	result[state](t, startAt(t, router, "https://example.com", "interrupted"))
	assertOpened(t, callStudio(t, router, "studio.draft.open", map[string]string{
		"site": "example.com", "name": "interrupted",
	}))
}

type exitDuringWrite struct{}

func (exitDuringWrite) Read([]byte) (int, error) {
	os.Exit(91)
	return 0, nil
}

func TestFirstDraftHonorsRestrictiveUmask(t *testing.T) {
	cmd := exec.CommandContext(t.Context(), "/bin/sh", "-c", `umask 077; exec "$@"`,
		"sh", os.Args[0], "-test.run=^TestFirstDraftKeepsOnlyItsOriginInThePrivateStore$")
	cmd.Env = []string{"HOME=" + t.TempDir(), "STUDIO_TEST_PRIVATE_PARENT=1"}
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("first draft with umask 077: %v\n%s", err, output)
	}
}

func startAt(t *testing.T, router *app.Router, address, name string) studioReply {
	t.Helper()
	explored := callStudio(t, router, "studio.explore", map[string]string{"address": address})
	if explored.Error != "" {
		return explored
	}
	reply := callStudio(t, router, "studio.draft.start", map[string]string{"name": name})
	assertOpened(t, callStudio(t, router, "studio.work.close", nil))
	if reply.Error != "" {
		return reply
	}
	assertOpened(t, reply)
	return callStudio(t, router, "studio.state", nil)
}
