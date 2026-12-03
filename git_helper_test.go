package main

import (
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	brokerconfig "github.com/deinspanjer/agent-credentials-broker/internal/config"
)

func fixtureSocket(t *testing.T, handler http.Handler) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "acbsock")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	l, err := net.Listen("unix", filepath.Join(dir, "broker.sock"))
	if err != nil {
		t.Fatal(err)
	}
	server := &http.Server{Handler: handler}
	done := make(chan struct{})
	go func() { _ = server.Serve(l); close(done) }()
	t.Cleanup(func() { _ = server.Close(); <-done })
	return dir
}

func TestPublicReadRequiresCurrentForkLease(t *testing.T) {
	now := time.Now()
	r := &brokerconfig.GitHubRoute{Login: "owner", Credential: "daily", GitCredentialRepositories: []string{"owner/repo"}}
	b := broker{now: func() time.Time { return now }, loadStores: fixtureStores(
		config{GitHubIdentities: map[string]*brokerconfig.GitHubRoute{"owner": r}}, map[string]string{"daily": "fixture-token"})}
	defer b.handle(t.Context(), request{Action: "lock"})
	check := func(route, target string, status int) {
		t.Helper()
		w := httptest.NewRecorder()
		b.ServeHTTP(w, httptest.NewRequest("POST", "/git-public-read?fork=owner/repo&target="+target+"&route="+route, nil))
		if w.Code != status || w.Body.Len() != 0 || status == 423 && w.Header().Get("X-Broker-Isle") != stubUnlock.Isle {
			t.Fatalf("unexpected public read decision: %d, isle %q, %d body bytes", w.Code, w.Header().Get("X-Broker-Isle"), w.Body.Len())
		}
	}
	const route = "githubIdentities.owner"
	check(route, "upstream/repo", 423)
	unlockFixture(t, &b, stubUnlock)
	check(route, "upstream/repo", 204)
	check("githubIdentities.other", "upstream/repo", 403)
	check(route, "owner/repo", 403)
	r.GitCredentialRepositories = append(r.GitCredentialRepositories, "upstream/repo")
	check(route, "upstream/repo", 403)
	r.GitCredentialRepositories = r.GitCredentialRepositories[:1]
	old := b.bindings["daily"]
	delete(b.bindings, "daily")
	check(route, "upstream/repo", 423)
	b.bindings["daily"] = old
	now = now.Add(48 * time.Hour)
	check(route, "upstream/repo", 423)
}

func TestPublicReadHelperRequiresExplicitAuthorization(t *testing.T) {
	if dir := os.Getenv("OC_PUBLIC_READ_TEST_DIR"); dir != "" {
		if len(os.Args) >= 8 && os.Args[len(os.Args)-5] == "--public-read" {
			args := os.Args[len(os.Args)-4:]
			os.Exit(runGitPublicRead(dir, args[0], args[1], args[2], args[3]))
		}
		os.Exit(runGitPublicRead(dir, "githubIdentities.owner", "owner/repo", "upstream/repo", "get"))
	}
	for _, tc := range []struct {
		name   string
		status int
		want   string
		stderr string
	}{
		{"missing daemon", 0, "quit=true\n\n", brokerNotRunning + "\n"},
		{"unexpected response", 200, "quit=true\n\n", "agent-credentials-broker: invalid broker response.\n"},
		{"no grant", 403, "quit=true\n\n", publicReadRefused + "\n"},
		{"lease authorization", 204, "username=\npassword=\n\n", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if tc.status != 0 {
				dir = fixtureSocket(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if r.URL.Path != "/git-public-read" || r.URL.Query().Get("target") != "upstream/repo" {
						t.Error("unexpected authorization request")
					}
					w.WriteHeader(tc.status)
				}))
			}
			cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestPublicReadHelperRequiresExplicitAuthorization$")
			cmd.Env = []string{"OC_PUBLIC_READ_TEST_DIR=" + dir, "GORACE=atexit_sleep_ms=0"}
			cmd.Stdin = strings.NewReader("protocol=https\nhost=github.com\npath=upstream/repo.git\n\n")
			var stderr bytes.Buffer
			cmd.Stderr = &stderr
			out, err := cmd.Output()
			if err != nil || string(out) != tc.want || stderr.String() != tc.stderr {
				t.Fatalf("helper stdout %q, stderr %q: %v", out, stderr.String(), err)
			}
		})
	}
}

func TestPublicReadUsesTheAppsLeaseWhenItsGrantOverridesAnIdentity(t *testing.T) {
	c := fixtureAppConfig(t)
	c.GitHubIdentities = map[string]*brokerconfig.GitHubRoute{"work": {
		Login: "work", Credential: "daily", GitCredentialRepositories: []string{"EXAMPLE-ORG/*"},
	}}
	key := fixturePEM(fixtureRSA(t, 2048))
	b := appFixtureBroker(t, &c, &key, appNow)
	check := func(route string, status int) {
		t.Helper()
		w := httptest.NewRecorder()
		b.ServeHTTP(w, httptest.NewRequest("POST", "/git-public-read?fork="+appFixtureRepo+"&target=other/project&route="+route, nil))
		if w.Code != status || w.Body.Len() != 0 {
			t.Fatalf("route %s: status %d, %d body bytes", route, w.Code, w.Body.Len())
		}
	}
	check("githubApps.bot", 423)
	unlockFixture(t, b, appUnlock())
	check("githubIdentities.work", 403)
	check("githubApps.bot", 204)
}

func TestUpstreamGistGrantRequiresRenewingTheUpstreamIsle(t *testing.T) {
	const personal, upstream = "fixture/personal", "fixture/upstream"
	enabled := false
	b := broker{
		now: time.Now,
		loadStores: func() (storeConfig, error) {
			gist := enabled
			return fixtureIsles(config{GitHubIdentities: map[string]*brokerconfig.GitHubRoute{"owner": {
				Login: "owner", Credential: "daily", UpstreamCredential: "classic", GistGitCredential: gist,
			}}}, map[string]stubStore{
				personal: localStub(map[string]string{"daily": "fixture-daily"}),
				upstream: localStub(map[string]string{"classic": "ghp_fixture-upstream"}),
			}), nil
		},
		upstream: upstreamWithClient(&http.Client{Transport: githubTransport(func(*http.Request) (*http.Response, error) {
			t.Fatal("gist verification used an upstream lease that predates the grant")
			return nil, nil
		})}),
	}
	defer b.handle(t.Context(), request{Action: "lock"})
	unlockFixture(t, &b, selectUnlock(upstream, "local", ""))
	enabled = true
	unlockFixture(t, &b, selectUnlock(personal, "local", ""))
	out := httptest.NewRecorder()
	b.ServeHTTP(out, httptest.NewRequest("POST", "/git-credential", strings.NewReader("protocol=https\nhost=gist.github.com\n\n")))
	if out.Code != http.StatusLocked || out.Header().Get("X-Broker-Isle") != upstream || out.Body.Len() != 0 {
		t.Fatal("renewing a different isle exposed an existing upstream lease")
	}
}

func TestGitHelperStopsWithoutFallbackAndExplainsWhy(t *testing.T) {
	if dir := os.Getenv("OC_HELPER_TEST_DIR"); dir != "" {
		os.Exit(runGitHelper(dir, "get"))
	}
	stub := fixtureSocket(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/git-credential" {
			w.WriteHeader(400)
			return
		}
		body, _ := io.ReadAll(io.LimitReader(r.Body, 4096))
		if strings.Contains(string(body), "ws/allowed") {
			w.Header().Set("X-Broker-Isle", "keeper/work")
			w.WriteHeader(423)
		} else {
			w.WriteHeader(403)
		}
		_, _ = w.Write([]byte("fixture-credential-value"))
	}))
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ dir, repo, message string }{
		{stub, "ws/allowed", "agent-credentials-broker: keeper/work is locked. Unlock it in Work Status or the configuration app, then run the command again."},
		{stub, "ws/not-granted", "agent-credentials-broker: config.json grants no credential for this repository."},
		{filepath.Join(t.TempDir(), "absent"), "ws/allowed", "agent-credentials-broker: the broker is not running."},
	} {
		marker := filepath.Join(t.TempDir(), "fallback")
		env := []string{"PATH=/usr/bin:/bin", "HOME=" + t.TempDir(), "GIT_CONFIG_NOSYSTEM=1",
			"GIT_CONFIG_GLOBAL=/dev/null", "OC_HELPER_TEST_DIR=" + tc.dir, "OC_HELPER_TEST_EXE=" + exe,
			"OC_HELPER_MARKER=" + marker, "GORACE=atexit_sleep_ms=0"}
		input := "protocol=https\nhost=bitbucket.org\npath=" + tc.repo + ".git\n\n"
		cmd := exec.CommandContext(t.Context(), exe, "-test.run=^TestGitHelperStopsWithoutFallbackAndExplainsWhy$")
		cmd.Env, cmd.Stdin = env, strings.NewReader(input)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		if out, err := cmd.Output(); err != nil || string(out) != "quit=true\n\n" || stderr.String() != tc.message+"\n" {
			t.Fatalf("credential helper did not stop cleanly: %v %q %q", err, out, stderr.String())
		}
		cmd = exec.CommandContext(t.Context(), "/usr/bin/git",
			"-c", "credential.useHttpPath=true",
			"-c", `credential.helper=!"$OC_HELPER_TEST_EXE" -test.run=^TestGitHelperStopsWithoutFallbackAndExplainsWhy$ --`,
			"-c", `credential.helper=!f() { touch "$OC_HELPER_MARKER"; }; f`, "credential", "fill")
		cmd.Dir, cmd.Env, cmd.Stdin = t.TempDir(), env, strings.NewReader(input)
		if out, err := cmd.CombinedOutput(); err == nil || !bytes.Contains(out, []byte(tc.message)) ||
			!bytes.Contains(out, []byte("told us to quit")) || bytes.Contains(out, []byte("fixture-credential-value")) {
			t.Fatalf("Git did not stop on credential denial: %v %q", err, out)
		}
		if _, err := os.Stat(marker); !os.IsNotExist(err) {
			t.Fatal("Git asked the fallback helper")
		}
	}
}

// Exercise the Git/helper pipe contract, including Git's interpretation of
// quit=true. Use only the fixture socket, never installed helpers or a remote.
func TestGitCredentialFill(t *testing.T) {
	if dir := os.Getenv("OC_HELPER_TEST_DIR"); dir != "" {
		os.Exit(runGitHelper(dir, os.Args[len(os.Args)-1]))
	}
	dir, err := os.MkdirTemp("", "ocgit")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	l, err := net.Listen("unix", filepath.Join(dir, "broker.sock"))
	if err != nil {
		t.Fatal(err)
	}
	r := &brokerconfig.GitHubRoute{Login: "owner", Credential: "daily", GitCredentialRepositories: []string{"owner/fork"}}
	b := broker{now: time.Now, loadStores: fixtureStores(config{GitHubIdentities: map[string]*brokerconfig.GitHubRoute{"owner": r}}, map[string]string{"daily": "fixture-only"})}
	server := &http.Server{Handler: &b}
	defer server.Close()
	go server.Serve(l)
	b.handle(t.Context(), stubUnlock)
	defer b.handle(t.Context(), request{Action: "lock"})
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	fill := func(path string) ([]byte, error) {
		cmd := exec.CommandContext(t.Context(), "/usr/bin/git",
			"-c", "credential.useHttpPath=true", "-c", "credential.helper=",
			"-c", `credential.helper=!"$OC_HELPER_TEST_EXE" -test.run=^TestGitCredentialFill$ --`,
			"-c", `credential.helper=!f() { printf 'username=other\npassword=fixture-fallback\n'; }; f`,
			"credential", "fill")
		cmd.Dir = dir
		cmd.Env = []string{"PATH=/usr/bin:/bin", "HOME=" + dir, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null",
			"GIT_TERMINAL_PROMPT=0", "OC_HELPER_TEST_DIR=" + dir, "OC_HELPER_TEST_EXE=" + exe}
		cmd.Stdin = strings.NewReader("protocol=https\nhost=github.com\npath=" + path + "\n\n")
		return cmd.Output()
	}
	if out, err := fill("owner/fork.git"); err != nil || !bytes.Contains(out, []byte("\npassword=fixture-only\n")) {
		t.Fatal("Git did not receive the broker fixture credential", err)
	}
	if _, err := fill("work/other.git"); err == nil {
		t.Fatal("Git used another credential for an unapproved target")
	}
	b.handle(t.Context(), request{Action: "lock"})
	if _, err := fill("owner/fork.git"); err == nil {
		t.Fatal("Git used another credential after lock")
	}
}

func TestWorkGitCredentialHelpers(t *testing.T) {
	if dir := os.Getenv("OC_WORK_HELPER_TEST_DIR"); dir != "" {
		os.Exit(runGitHelper(dir, "get"))
	}
	dir, err := os.MkdirTemp("", "ocworkgit")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	l, err := net.Listen("unix", filepath.Join(dir, "broker.sock"))
	if err != nil {
		t.Fatal(err)
	}
	path := writeWorkConfig(t, func(cfg map[string]any) {
		cfg["githubIdentities"].(map[string]any)["exact"] = map[string]any{
			"credential": "work.github", "login": "work-user", "gitCredentialRepositories": []string{"EXACT-ORG/repo"},
		}
		cfg["bitbucketGit"].(map[string]any)["repositories"] = []string{"EXACT-WS/repo", "WORKSPACE/*"}
	})
	fields := map[string]string{
		"work.github": "work-token", "work.bitbucket": "d29ya0BleGFtcGxlLm9yZzpmaXh0dXJlOnBhc3M=",
		"work.signing": "work-pass", "github.daily": "personal-token", "git.signing": "personal-pass",
	}
	b := newWorkFixtureBroker(t, path, fields)
	server := &http.Server{Handler: b}
	t.Cleanup(func() { _ = server.Close() })
	go server.Serve(l)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	get := func(host, path, user, wantUser, wantValue string) {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), exe, "-test.run=^TestWorkGitCredentialHelpers$")
		cmd.Env = []string{"OC_WORK_HELPER_TEST_DIR=" + dir, "GORACE=atexit_sleep_ms=0"}
		cmd.Stdin = strings.NewReader("protocol=https\nhost=" + host + "\npath=" + path + "\nusername=" + user + "\n\n")
		out, err := cmd.Output()
		want := "quit=true\n\n"
		if wantUser != "" {
			want = "username=" + wantUser + "\npassword=" + wantValue + "\n\n"
		}
		if err != nil || string(out) != want {
			t.Fatalf("unexpected fixture helper result on %s/%s: %q, %v", host, path, out, err)
		}
	}
	const gh, bb = "github.com", "bitbucket.org"
	unlockFixture(t, b, personalUnlock)
	get(gh, "EXAMPLE-ORG/repo.git", "", "", "")
	get(bb, "WORKSPACE/repo.git", "", "", "")
	unlockFixture(t, b, workUnlock)
	get(gh, "EXACT-ORG/repo.git", "work-user", "x-access-token", "work-token")
	get(gh, "EXAMPLE-ORG/another.git", "", "x-access-token", "work-token")
	get(gh, "owner/repo.git", "owner", "x-access-token", "personal-token")
	get(gh, "EXACT-ORG/other.git", "", "", "")
	get(gh, "EXAMPLE-ORG/another.git", "USER", "x-access-token", "work-token")
	get(bb, "EXACT-WS/repo.git", "", "x-bitbucket-api-token-auth", "fixture:pass")
	get(bb, "WORKSPACE/other", "x-bitbucket-api-token-auth", "x-bitbucket-api-token-auth", "fixture:pass")
	get(bb, "OTHER-WS/repo.git", "", "", "")
	get(bb, "WORKSPACE/other", "USER", "x-bitbucket-api-token-auth", "fixture:pass")
	// Git replaces the URL's account name with the one the helper returns.
	for _, tc := range []struct{ url, user, value string }{
		{"https://USER@bitbucket.org/WORKSPACE/repo.git", "x-bitbucket-api-token-auth", "fixture:pass"},
		{"https://USER@github.com/EXAMPLE-ORG/another.git", "x-access-token", "work-token"},
	} {
		cmd := exec.CommandContext(t.Context(), "/usr/bin/git", "-c", "credential.helper=", "-c", "credential.useHttpPath=true",
			"-c", `credential.helper=!"$OC_WORK_HELPER_TEST_EXE" -test.run=^TestWorkGitCredentialHelpers$ --`, "credential", "fill")
		cmd.Dir = dir
		cmd.Env = []string{"PATH=/usr/bin:/bin", "HOME=" + dir, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null",
			"GIT_TERMINAL_PROMPT=0", "OC_WORK_HELPER_TEST_DIR=" + dir, "OC_WORK_HELPER_TEST_EXE=" + exe, "GORACE=atexit_sleep_ms=0"}
		cmd.Stdin = strings.NewReader("url=" + tc.url + "\n\n")
		out, err := cmd.Output()
		if err != nil || !strings.Contains(string(out), "\nusername="+tc.user+"\npassword="+tc.value+"\n") {
			t.Fatalf("git credential fill for %s: %q, %v", tc.url, out, err)
		}
	}
	// Standard input need not be a pipe.
	input := filepath.Join(t.TempDir(), "request")
	if err := os.WriteFile(input, []byte("protocol=https\nhost=github.com\npath=owner/repo.git\n\n"), 0600); err != nil {
		t.Fatal(err)
	}
	file, err := os.Open(input)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	fromFile := exec.CommandContext(t.Context(), exe, "-test.run=^TestWorkGitCredentialHelpers$")
	fromFile.Env, fromFile.Stdin = []string{"OC_WORK_HELPER_TEST_DIR=" + dir, "GORACE=atexit_sleep_ms=0"}, file
	if out, err := fromFile.Output(); err != nil || string(out) != "username=x-access-token\npassword=personal-token\n\n" {
		t.Fatalf("helper with a file on standard input: %q, %v", out, err)
	}
	fields["work.bitbucket"] = "b3RoZXJAZXhhbXBsZS5vcmc6Zml4dHVyZQ==" // other@example.org:fixture
	unlockFixture(t, b, workUnlock)
	get(bb, "WORKSPACE/other.git", "", "", "")

	apiPath := writeWorkConfig(t, func(cfg map[string]any) {
		route := cfg["bitbucketGit"].(map[string]any)
		delete(route, "format")
		route["repositories"] = []string{"EXACT-WS/repo", "WORKSPACE/*"}
	})
	b.loadStores = keeperFixture(apiPath, func(_ context.Context, in keeperInput) (map[string]string, error) {
		return map[string]string{"work.github": "work-token", "work.bitbucket": "api-token", "work.signing": "work-pass"}, nil
	})
	unlockFixture(t, b, workUnlock)
	get(bb, "EXACT-WS/repo.git", "", "x-bitbucket-api-token-auth", "api-token")
	get(bb, "WORKSPACE/other.git", "", "x-bitbucket-api-token-auth", "api-token")
	b.handle(t.Context(), request{Action: "lock", Isle: workUnlock.Isle})
	get(bb, "EXACT-WS/repo.git", "", "", "")
	get(gh, "EXACT-ORG/repo.git", "", "", "")
	get(gh, "owner/repo.git", "", "x-access-token", "personal-token")
}
