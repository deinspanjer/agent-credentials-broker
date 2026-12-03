package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

func appTestCommand(t *testing.T, dir, cwd string, args ...string) *exec.Cmd {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), fixtureGitGuard(t), args...)
	cmd.Dir = cwd
	cmd.Env = []string{"HOME=" + cwd, "PATH=/usr/bin:/bin", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null",
		"GORACE=atexit_sleep_ms=0", "OC_FIXTURE_APP_SOCKET=" + dir}
	return cmd
}

func fixtureGitGuard(t *testing.T) string {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	bin := filepath.Join(root, "broker-fixture")
	if err := os.Link(exe, bin); err != nil {
		t.Fatal(err)
	}
	return bin
}

func expectAppExit(t *testing.T, cmd *exec.Cmd, code int, expected string) string {
	t.Helper()
	out, err := cmd.CombinedOutput()
	got := 0
	if e, ok := err.(*exec.ExitError); ok {
		got = e.ExitCode()
	} else if err != nil {
		t.Fatal(err)
	}
	if got != code || !strings.Contains(string(out), expected) {
		t.Fatalf("got exit %d and %q, want %d and %q", got, out, code, expected)
	}
	return string(out)
}

func TestGitHubAppRunGitPinsURLIdentityAndHelper(t *testing.T) {
	now := appNow()
	c := fixtureAppConfig(t)
	key := fixturePEM(fixtureRSA(t, 2048))
	b := appFixtureBroker(t, &c, &key, appNow)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "DELETE" {
			w.WriteHeader(204)
			return
		}
		writeAppAnswer(w, now, "default-fixture-token", nil)
	}))
	t.Cleanup(server.Close)
	t.Cleanup(func() { b.handle(t.Context(), request{Action: "lock"}); b.appWork.Wait() })
	b.appAPI.base = server.URL
	unlockFixture(t, b, appUnlock())
	dir := fixtureSocket(t, b)
	cwd := t.TempDir()
	git := func(args ...string) *exec.Cmd {
		cmd := exec.CommandContext(t.Context(), "/usr/bin/git", args...)
		cmd.Dir, cmd.Env = cwd, []string{"HOME=" + cwd, "PATH=/usr/bin:/bin", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1"}
		return cmd
	}
	run := func(args ...string) *exec.Cmd {
		return appTestCommand(t, dir, cwd, append([]string{"github-app", "run", "bot", "default", "--", "git"}, args...)...)
	}
	expectAppExit(t, git("init", "-qb", "main"), 0, "")
	expectAppExit(t, git("remote", "add", "origin", "git@github.com:"+appFixtureRepo+".git"), 0, "")
	expectAppExit(t, git("config", "commit.gpgSign", "true"), 0, "")
	expectAppExit(t, git("config", "user.name", "Fixture Owner"), 0, "")
	expectAppExit(t, git("config", "user.email", "owner@example.org"), 0, "")
	expectAppExit(t, git("config", "credential.https://github.com.helper", "!echo owner-helper-ran >&2"), 0, "")
	expectAppExit(t, run("remote", "get-url", "origin"), 0, "https://github.com/"+appFixtureRepo+".git")
	expectAppExit(t, run("config", "protocol.ssh.allow"), 0, "never")
	expectAppExit(t, run("ls-remote", "ssh://git@invalid.example/owner/repo"), 128, "transport 'ssh' not allowed")
	expectAppExit(t, run("commit", "--allow-empty", "-m", "unsigned bot"), 0, "unsigned bot")
	want := c.GitHubApps["bot"].Commit
	expectAppExit(t, git("log", "-1", "--format=%an <%ae>|%cn <%ce>|%G?"), 0,
		want.Name+" <"+want.Email+">|"+want.Name+" <"+want.Email+">|N")

	for _, tc := range []struct {
		protocol, host, repo string
		allowed              bool
	}{
		{"https", "github.com", appFixtureRepo + ".git", true},
		{"https", "github.com", "EXAMPLE-ORG/OTHER", false},
		{"http", "github.com", appFixtureRepo, false},
		{"https", "another.example", appFixtureRepo, false},
	} {
		in := fmt.Sprintf("protocol=%s\nhost=%s\npath=%s\n\n", tc.protocol, tc.host, tc.repo)
		helper := appTestCommand(t, dir, cwd, "credential", "--github-app", "bot", "default", "get")
		helper.Stdin = strings.NewReader(in)
		out, err := helper.Output()
		want := "quit=true\n\n"
		if tc.allowed {
			want = "username=x-access-token\npassword=default-fixture-token\n\n"
		}
		if err != nil || string(out) != want {
			t.Fatal("helper sent an unexpected credential reply")
		}
		cmd := run("credential", "fill")
		cmd.Stdin = strings.NewReader(in)
		code, msg := 128, "told us to quit"
		if tc.allowed {
			code, msg = 0, "password=default-fixture-token"
		}
		if got := expectAppExit(t, cmd, code, msg); strings.Contains(got, "owner-helper-ran") {
			t.Fatal("the owner's helper ran")
		}
	}
}

func TestGitHubAppRunRefusesGitWithoutProactiveAuth(t *testing.T) {
	root := t.TempDir()
	dir := fixtureSocket(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("unsupported Git requested an App token")
		w.WriteHeader(http.StatusBadRequest)
	}))
	git := filepath.Join(root, "git")
	if err := os.WriteFile(git, []byte("#!/bin/sh\n[ \"$1/$2\" = help/--config ] && printf 'http.extraHeader\\n'\n"), 0700); err != nil {
		t.Fatal(err)
	}
	cmd := appTestCommand(t, dir, root, "github-app", "run", "bot", "default", "--", "git", "fetch")
	cmd.Env = append(cmd.Env, "PATH="+root+":/usr/bin:/bin")
	expectAppExit(t, cmd, 64, "GitHub App Git commands require Git with http.proactiveAuth support.")
}

func TestGitHubAppRunScopesTokenToConnection(t *testing.T) {
	c := fixtureAppConfig(t)
	key := fixturePEM(fixtureRSA(t, 2048))
	root := t.TempDir()
	bin := filepath.Join(root, "programs")
	if err := os.Mkdir(bin, 0700); err != nil {
		t.Fatal(err)
	}
	gh := filepath.Join(bin, "gh")
	git := filepath.Join(bin, "git")
	for path, script := range map[string]string{
		gh: `#!/bin/sh
test -z "${GITHUB_TOKEN-}${GH_ENTERPRISE_TOKEN-}${GITHUB_ENTERPRISE_TOKEN-}" || exit 96
trap 'exit 3' TERM
printf '%s|%s\n' "$GH_TOKEN" "$GH_REPO" > "$MARKER"
if [ "${HOLD-}" = yes ]; then
  while [ ! -e "$MARKER.release" ]; do /bin/sleep .02; done
fi
exit "$EXIT_CODE"
`,
		git: `#!/bin/sh
if [ "$1/$2" = help/--config ]; then exec /usr/bin/git "$@"; fi
 if [ "$1" = config ] || [ "$1" = rev-parse ] || [ "$1" = remote ] || [ "$1/$2" = ls-remote/--get-url ]; then exec /usr/bin/git "$@"; fi
test "$1" = push || exit 95
printf 'protocol=https\nhost=github.com\npath=EXAMPLE-ORG/REPO.git\n\n' | /usr/bin/git credential fill > "$MARKER" || exit 94
if printf 'protocol=https\nhost=github.com\npath=EXAMPLE-ORG/OTHER.git\n\n' | /usr/bin/git credential fill 2> "$MARKER.denied"; then exit 93; fi
exit "$EXIT_CODE"
`,
	} {
		if err := os.WriteFile(path, []byte(script), 0700); err != nil {
			t.Fatal(err)
		}
	}
	c.Tools["gh"] = gh
	b := appFixtureBroker(t, &c, &key, appNow)
	var minted atomic.Int32
	revoked := make(chan string, 12)
	transport := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "DELETE" {
			revoked <- strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
			w.WriteHeader(204)
			return
		}
		var request struct{ Permissions map[string]string }
		if json.NewDecoder(r.Body).Decode(&request) != nil {
			t.Error("invalid mint body")
		}
		set := "default"
		if request.Permissions["workflows"] == "write" {
			set = "command"
		}
		writeAppAnswer(w, appNow(), fmt.Sprintf("%s-fixture-%d", set, minted.Add(1)), nil)
	}))
	t.Cleanup(transport.Close)
	b.appAPI.base = transport.URL
	ctx, stop := context.WithCancel(t.Context())
	finished := make(chan error, 1)
	dir, err := os.MkdirTemp("", "ocab")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		stop()
		if err := <-finished; err != nil {
			t.Error(err)
		}
		os.RemoveAll(dir)
	})
	go func() { finished <- serve(ctx, dir, b) }()
	waitFor := func(f func() bool) {
		t.Helper()
		until := time.Now().Add(5 * time.Second)
		for !f() {
			if time.Now().After(until) {
				t.Fatal("timed out waiting for fixture")
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	waitFor(func() bool { _, err := os.Stat(filepath.Join(dir, "broker.sock")); return err == nil })
	unlockFixture(t, b, appUnlock())
	run := func(set, tool, marker, code string, hold bool, args ...string) *exec.Cmd {
		cmd := appTestCommand(t, dir, root, append([]string{"github-app", "run", "bot", set, "--", tool}, args...)...)
		cmd.Env = append(cmd.Env, "PATH="+bin+":/usr/bin:/bin", "MARKER="+marker, "EXIT_CODE="+code,
			"GH_TOKEN=must-not-use", "GITHUB_TOKEN=must-not-use", "GH_ENTERPRISE_TOKEN=must-not-use", "GITHUB_ENTERPRISE_TOKEN=must-not-use")
		if hold {
			cmd.Env = append(cmd.Env, "HOLD=yes")
		}
		return cmd
	}
	nextRevoke := func() string {
		t.Helper()
		select {
		case token := <-revoked:
			return token
		case <-time.After(5 * time.Second):
			t.Fatal("command did not revoke its token")
			return ""
		}
	}
	marker := filepath.Join(root, "workflow")
	expectAppExit(t, run("workflows", "git", marker, "0", false, "push", "origin", "HEAD"), 0, "")
	if token := nextRevoke(); token != "command-fixture-1" {
		t.Fatal("wrong token revoked")
	}
	got, _ := os.ReadFile(marker)
	denied, _ := os.ReadFile(marker + ".denied")
	if !bytes.Contains(got, []byte("password=command-fixture-1\n")) || !bytes.Contains(denied, []byte("told us to quit")) {
		t.Fatal("elevated Git did not use the environment token and refuse the foreign repo")
	}
	status := func() appStatus {
		t.Helper()
		out := expectAppExit(t, appTestCommand(t, dir, root, "github-app", "status", "bot"), 0, `"state":"unlocked"`)
		var result appStatus
		if strings.Contains(out, "fixture-") || json.Unmarshal([]byte(out), &result) != nil {
			t.Fatal("status leaked the token or was not JSON")
		}
		return result
	}
	if s := status(); s.TokenUntil != nil || s.Commands != 0 {
		t.Fatal("elevated Git filled cache or leaked open command")
	}
	marker = filepath.Join(root, "nonzero")
	expectAppExit(t, run("workflows", "gh", marker, "3", false, "workflow", "run", "test.yml"), 3, "")
	if token := nextRevoke(); token != "command-fixture-2" {
		t.Fatal("nonzero command did not revoke")
	}
	marker = filepath.Join(root, "default")
	expectAppExit(t, run("default", "gh", marker, "0", false, "pr", "list"), 0, "")
	if got, err := os.ReadFile(marker); err != nil || string(got) != "default-fixture-3|"+appFixtureRepo+"\n" {
		t.Fatal("default gh did not receive its own credential and target")
	}
	outsideHelper := func() {
		t.Helper()
		cmd := appTestCommand(t, dir, root, "credential", "--github-app", "bot", "workflows", "get")
		cmd.Stdin = strings.NewReader("protocol=https\nhost=github.com\npath=" + appFixtureRepo + "\n\n")
		if out, err := cmd.Output(); err != nil || string(out) != "quit=true\n\n" {
			t.Fatal("outside helper gained elevated token")
		}
	}
	var commands []*exec.Cmd
	var markers []string
	for i := range 2 {
		marker := filepath.Join(root, fmt.Sprintf("hold-%d", i))
		markers = append(markers, marker)
		cmd := run("workflows", "gh", marker, "0", true, "pr", "list")
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		commands = append(commands, cmd)
		defer func() { _ = os.WriteFile(marker+".release", nil, 0600); _ = cmd.Process.Kill() }()
		waitFor(func() bool { data, _ := os.ReadFile(marker); return bytes.Contains(data, []byte("|")) })
	}
	if st := status(); st.Commands != 2 || st.TokenUntil == nil {
		t.Fatal("open commands or cached expiry not reported")
	}
	outsideHelper()
	for i, cmd := range commands {
		if i == 0 {
			if err := cmd.Process.Kill(); err != nil {
				t.Fatal(err)
			}
			_ = cmd.Wait()
		} else {
			if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
				t.Fatal(err)
			}
			if err, ok := cmd.Wait().(*exec.ExitError); !ok || err.ExitCode() != 3 {
				t.Fatal("run did not forward SIGTERM and preserve the child's exit code")
			}
		}
		if token := nextRevoke(); token != fmt.Sprintf("command-fixture-%d", 4+i) {
			t.Fatal("connection did not revoke its own credential")
		}
		_ = os.WriteFile(markers[i]+".release", nil, 0600)
	}
	outsideHelper()
	expectAppExit(t, run("default", "gh", marker, "0", false, "pr", "list"), 0, "")
	if minted.Load() != 5 || status().Commands != 0 {
		t.Fatal("elevated commands disturbed the default cache")
	}
	for _, tc := range []struct {
		args []string
		code int
		msg  string
	}{
		{[]string{"run", "bot", "unknown", "--", "gh", "pr", "list"}, 77, appNotGranted},
		{[]string{"run", "missing", "default", "--", "git", "fetch"}, 77, appNotGranted},
		{[]string{"run", "bot", "default", "--", "echo"}, 64, appUsage},
		{[]string{"run", "bot", "default", "--", "gh", "pr", "list", "-Rother/repo"}, 77, appNotGranted},
	} {
		expectAppExit(t, appTestCommand(t, dir, root, append([]string{"github-app"}, tc.args...)...), tc.code, tc.msg)
	}
	expectAppExit(t, appTestCommand(t, filepath.Join(root, "absent"), root, "github-app", "run", "bot", "default", "--", "git", "fetch"), 69, brokerNotRunning)
	stop()
	if token := nextRevoke(); token != "default-fixture-3" {
		t.Fatal("serve exit did not revoke the cached token")
	}
	expectAppExit(t, appTestCommand(t, dir, root, "github-app", "status", "bot"), 69, brokerNotRunning)
}

func TestGitHubAppRevokesMintThatArrivesAfterLock(t *testing.T) {
	c := fixtureAppConfig(t)
	key := fixturePEM(fixtureRSA(t, 2048))
	b := appFixtureBroker(t, &c, &key, appNow)
	mint, finish, revoke := make(chan struct{}), make(chan struct{}), make(chan string, 1)
	var once sync.Once
	release := func() { once.Do(func() { close(finish) }) }
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "DELETE" {
			revoke <- r.Header.Get("Authorization")
			w.WriteHeader(401)
			return
		}
		close(mint)
		<-finish
		writeAppAnswer(w, appNow(), "late-fixture", nil)
	}))
	defer server.Close()
	defer release()
	b.appAPI.base = server.URL
	unlockFixture(t, b, appUnlock())
	result := make(chan cliCredentialReply, 1)
	go func() { result <- requestCLICredential(t, b, "github.com", appFixtureRepo, "gh") }()
	<-mint
	b.handle(t.Context(), request{Action: "lock"})
	release()
	got := <-result
	b.appWork.Wait()
	if got.Code != 75 || got.Isle != appFixtureIsle || got.Token != "" || len(revoke) != 1 || <-revoke != "Bearer late-fixture" {
		t.Fatal("late mint crossed a lock or did not revoke")
	}
}

// github-app run checks every repository that gh names, not only --repo.
// The stub daemon grants owner/fork only, as the App route would.
func TestGitHubAppRunChecksNamedTargets(t *testing.T) {
	var mu sync.Mutex
	var asked []string
	dir := fixtureSocket(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req appCommandRequest
		if json.NewDecoder(r.Body).Decode(&req) != nil {
			t.Error("invalid App command request")
		}
		mu.Lock()
		asked = append(asked, req.Repository)
		mu.Unlock()
		w.Header().Set("X-Broker-Credential-Policy", "1")
		out := appCommandReply{Path: "/bin/echo", Token: "app-fixture-token", Repository: "owner/fork", Repositories: []string{"owner/fork"}}
		if req.Repository != "" && !strings.EqualFold(req.Repository, "owner/fork") {
			out = appCommandFailure(failure(77, appNotGranted))
		}
		_ = json.NewEncoder(w).Encode(out)
	}))
	cwd := t.TempDir()
	for _, tc := range []struct {
		args []string
		code int
		want string
		ask  []string
	}{
		{[]string{"repo", "fork", "other/repo", "--clone=false"}, 77, appNotGranted, []string{"other/repo"}},
		{[]string{"repo", "fork", "repo-without-owner"}, 77, appNotGranted, nil},
		{[]string{"pr", "view", "https://github.com/other/repo/pull/7"}, 77, appNotGranted, []string{""}},
		{[]string{"pr", "view", "https://github.com/owner/fork/pull/7"}, 0, "pr view https://github.com/owner/fork/pull/7\n", []string{""}},
	} {
		mu.Lock()
		asked = nil
		mu.Unlock()
		out := expectAppExit(t, appTestCommand(t, dir, cwd, append([]string{"github-app", "run", "bot", "default", "--", "gh"}, tc.args...)...), tc.code, tc.want)
		if tc.code != 0 && out != tc.want+"\n" {
			t.Errorf("%v: refusal printed %q; the CLI must not start", tc.args, out)
		}
		mu.Lock()
		if !slices.Equal(asked, tc.ask) {
			t.Errorf("%v: asked the daemon for %q, want %q", tc.args, asked, tc.ask)
		}
		mu.Unlock()
	}
}

func TestGitHubAppRunDeniesAmbiguousTargetAndNamesLockedIsle(t *testing.T) {
	c := fixtureAppConfig(t)
	c.GitHubApps["bot"].Repositories = []string{appFixtureRepo, "EXAMPLE-ORG/OTHER"}
	value := fixturePEM(fixtureRSA(t, 2048))
	b := appFixtureBroker(t, &c, &value, appNow)
	b.appAPI.client = &http.Client{Transport: githubTransport(func(r *http.Request) (*http.Response, error) {
		t.Error("refusal reached the provider transport")
		w := httptest.NewRecorder()
		w.WriteHeader(500)
		return w.Result(), nil
	})}
	dir, cwd := fixtureSocket(t, b), t.TempDir()
	unlockFixture(t, b, appUnlock())
	expectAppExit(t, appTestCommand(t, dir, cwd, "github-app", "run", "bot", "default", "--", "gh", "pr", "list"), 64, cliAmbiguous)
	b.handle(t.Context(), request{Action: "lock"})
	expectAppExit(t, appTestCommand(t, dir, cwd, "github-app", "run", "bot", "default", "--", "git", "fetch"), 75, appFixtureIsle+" is locked")
	expectAppExit(t, appTestCommand(t, dir, cwd, "github-app", "run", "bot", "default", "--", "gh", "pr", "list",
		"--repo", "https://GITHUB.COM:443/"+strings.ToLower(appFixtureRepo)+".git/"),
		75, appFixtureIsle+" is locked")
	got := expectAppExit(t, appTestCommand(t, dir, cwd, "github-app", "status", "bot"), 75, `"state":"locked"`)
	var status appStatus
	if json.Unmarshal([]byte(got), &status) != nil || status.Isle != appFixtureIsle || status.Overrides != nil {
		t.Fatal("locked CLI diagnostic is not the expected JSON")
	}
}

func TestGitHubAppExpiryRevokesAndReportsFailure(t *testing.T) {
	c := fixtureAppConfig(t)
	value := fixturePEM(fixtureRSA(t, 2048))
	var advance atomic.Int64
	now := func() time.Time { return appNow().Add(time.Duration(advance.Load())) }
	b := &broker{now: now, loadStores: func() (storeConfig, error) {
		cfg := fixtureIsles(c, map[string]stubStore{appFixtureIsle: localStub(map[string]string{appFixtureKey: value})})
		s := cfg.isles[appFixtureIsle]
		s.lifetime = 30 * time.Minute
		cfg.isles[appFixtureIsle] = s
		return cfg, nil
	}}
	var deletes atomic.Int32
	b.appAPI.client = &http.Client{Transport: githubTransport(func(r *http.Request) (*http.Response, error) {
		w := httptest.NewRecorder()
		if r.Method == "DELETE" {
			deletes.Add(1)
			w.WriteHeader(500)
		} else {
			writeAppAnswer(w, now(), "expiring-fixture", nil)
		}
		return w.Result(), nil
	})}
	unlockFixture(t, b, appUnlock())
	if got := requestCLICredential(t, b, "github.com", appFixtureRepo, "gh"); got.Token != "expiring-fixture" {
		t.Fatal("did not mint under lease")
	}
	advance.Store(int64(31 * time.Minute))
	if got := requestCLICredential(t, b, "github.com", appFixtureRepo, "gh"); got.Code != 75 || got.Token != "" {
		t.Fatal("expired lease kept granting credentials")
	}
	b.appWork.Wait()
	w := httptest.NewRecorder()
	b.ServeHTTP(w, httptest.NewRequest("POST", "/github-app/status", strings.NewReader(`{"name":"bot"}`)))
	var got appCommandReply
	if json.Unmarshal(w.Body.Bytes(), &got) != nil || got.Code != 75 || got.Status.Failure == nil ||
		!got.Status.Failure.ValidUntil.Equal(appNow().Add(time.Hour)) || deletes.Load() != 1 ||
		strings.Contains(w.Body.String(), "expiring-fixture") {
		t.Fatal("expiry revocation did not happen once or failure was not reported")
	}
}

func TestGitHubAppSocketRepliesNeverCarryKeyOrJWT(t *testing.T) {
	c := fixtureAppConfig(t)
	key := fixturePEM(fixtureRSA(t, 2048))
	b := appFixtureBroker(t, &c, &key, appNow)
	var jwt string
	var mu sync.Mutex
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "DELETE" {
			w.WriteHeader(204)
			return
		}
		mu.Lock()
		jwt = strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		mu.Unlock()
		writeAppAnswer(w, appNow(), "safe-fixture-token", nil)
	}))
	defer server.Close()
	b.appAPI.base = server.URL
	unlockFixture(t, b, appUnlock())
	for _, tc := range []struct{ path, body string }{
		{"/cli-credential", `{"host":"github.com","repository":"EXAMPLE-ORG/REPO","tool":"gh"}`},
		{"/git-credential", "protocol=https\nhost=github.com\npath=" + appFixtureRepo + "\n\n"},
		{"/github-app/status", `{"name":"bot"}`},
		{"/github-app/command", `{"name":"bot","set":"default","tool":"git"}`},
		{"/github-app/command", `{"name":"bot","set":"default","tool":"gh"}`},
		{"/github-app/command", `{"name":"bot","set":"workflows","tool":"git"}`},
		{"/command", `{"action":"unlock","isle":"fixture/app","method":"local"}`},
		{"/command", `{"action":"input-key"}`}, {"/command", `{"action":"status"}`},
		{"/command", `{"action":"identity"}`}, {"/command", `{"action":"remote-head","repository":"EXAMPLE-ORG/REPO"}`},
		{"/command", `{"action":"bitbucket-read"}`}, {"/command", `{"action":"gh-upstream","ghArgs":["issue","comment","1","--repo","other/repo","--body","demo"]}`},
		{"/command", `{"action":"signing-status"}`}, {"/command", `{"action":"signing-agent"}`},
		{"/command", `{"action":"lock"}`}, {"/command", `{"action":"unknown"}`},
	} {
		w := httptest.NewRecorder()
		b.ServeHTTP(w, httptest.NewRequest("POST", tc.path, strings.NewReader(tc.body)))
		exposed := w.Body.String() + fmt.Sprint(w.Header())
		mu.Lock()
		signed := jwt
		mu.Unlock()
		if signed == "" || strings.Contains(exposed, signed) {
			t.Fatal("socket response leaked JWT or fixture never minted")
		}
		for _, line := range strings.Fields(key) {
			if len(line) > 10 && strings.Contains(exposed, line) {
				t.Fatal("socket response leaked a PEM line")
			}
		}
	}
	b.appWork.Wait()
}
