package main

import (
	"context"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	brokerconfig "github.com/deinspanjer/agent-credentials-broker/internal/config"
)

func TestRemoteHeadUsesOnlyEnabledDailyRoute(t *testing.T) {
	const daily = "fixture-daily"
	fields := map[string]string{"daily": daily, "upstream": "fixture-broader"}
	route := brokerconfig.GitHubRoute{Credential: "daily", Login: "fixture-user", GitRepositories: []string{"fixture-user/fork"}, UpstreamCredential: "upstream"}
	attempts := 0
	b := broker{now: time.Now, loadStores: fixtureStores(config{GitHubIdentities: map[string]*brokerconfig.GitHubRoute{"fixture-user": &route}}, fields), remoteHead: func(_ context.Context, token, repo string) (string, error) {
		attempts++
		if token != daily || repo != "fixture-user/fork" {
			t.Fatal("unexpected credential or target")
		}
		return "", errors.New("fixture denied")
	}}
	cmd := func(repo string) reply {
		return b.handle(t.Context(), request{Action: "remote-head", Repository: repo})
	}
	if cmd("fixture-user/fork").Code != 75 {
		t.Fatal("locked broker accepted Git")
	}
	b.handle(t.Context(), stubUnlock)
	defer b.handle(t.Context(), request{Action: "lock"})
	for _, repo := range []string{"other/project", "fixture-user/not-enabled", "fixture-user/fork/other"} {
		if cmd(repo).Code != 77 {
			t.Fatal("repository outside route accepted")
		}
	}
	if attempts != 0 || cmd("fixture-user/fork").Code != 69 || attempts != 1 {
		t.Fatal("denial must stop after one daily call")
	}
}

func TestGitHelperGrantIsSeparateFromReadOnlyRoute(t *testing.T) {
	r := &brokerconfig.GitHubRoute{Login: "owner", Credential: "daily", GitRepositories: []string{"owner/read-only"}, GitCredentialRepositories: []string{"owner/opt-in"}, UpstreamCredential: "upstream"}
	b := broker{now: time.Now, loadStores: fixtureStores(config{GitHubIdentities: map[string]*brokerconfig.GitHubRoute{"owner": r}}, map[string]string{"daily": "fixture-daily", "upstream": "fixture-classic"})}
	get := func(host, path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", "/git-credential", strings.NewReader("protocol=https\nhost="+host+"\npath="+path+"\n\n"))
		w := httptest.NewRecorder()
		b.ServeHTTP(w, req)
		return w
	}
	b.handle(t.Context(), stubUnlock)
	for _, path := range []string{"owner/read-only.git", "other/opt-in.git", "other/opt-in.git/info/lfs", "owner/opt-in.git/info/lfs/extra", "owner%2Fopt-in.git", "owner/opt%2Din.git"} {
		if res := get("github.com", path); res.Code != 403 || res.Body.Len() != 0 {
			t.Fatalf("%s received a credential", path)
		}
	}
	for _, path := range []string{"owner/opt-in.git", "OwNeR/OPT-IN.git///", "owner/opt-in.git/info/lfs", "owner/opt-in/info/lfs/"} {
		if res := get("github.com", path); res.Code != 200 || res.Body.String() != "username=x-access-token\npassword=fixture-daily\n\n" {
			t.Errorf("Git did not receive its configured daily credential for %s (HTTP %d)", path, res.Code)
		}
	}
	if res := get("GITHUB.COM:443", "owner/opt-in.git"); res.Code != 200 {
		t.Errorf("Git rejected the provider host spelling (HTTP %d)", res.Code)
	}
	b.handle(t.Context(), request{Action: "lock"})
	if res := get("github.com", "owner/opt-in.git/info/lfs"); res.Code != 423 || res.Body.Len() != 0 {
		t.Fatal("locked broker returned a credential")
	}
}

func TestRemoteHeadUsesTheNamedGrant(t *testing.T) {
	b := newWorkFixtureBroker(t, workConfigPath, map[string]string{
		"work.github": "work-token", "work.bitbucket": "bitbucket-token", "work.signing": "work-pass",
		"github.daily": "personal-token", "git.signing": "personal-pass",
	})
	const repo = "example-org/Private"
	const head = "0123456789012345678901234567890123456789"
	calls := 0
	b.remoteHead = func(_ context.Context, token, target string) (string, error) {
		calls++
		if token != "work-token" || target != repo {
			t.Fatal("wrong credential or repository reached the provider")
		}
		return head, nil
	}
	read := func(repo string) reply {
		return b.handle(t.Context(), request{Action: "remote-head", Repository: repo})
	}
	unlockFixture(t, b, personalUnlock)
	if got := read(repo); got.Code != 75 {
		t.Fatal(got)
	}
	if got := read("OTHER-ORG/Private"); got.Code != 77 {
		t.Fatal(got)
	}
	unlockFixture(t, b, workUnlock)
	if got := read(repo); got.Head != head || calls != 1 {
		t.Fatal(got, calls)
	}
}
