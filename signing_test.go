package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	brokerconfig "github.com/deinspanjer/agent-credentials-broker/internal/config"
)

func TestMain(m *testing.M) {
	if dir := os.Getenv("OC_FIXTURE_APP_SOCKET"); dir != "" {
		switch {
		case len(os.Args) >= 2 && os.Args[1] == "github-app":
			os.Exit(runAppCLI(dir, os.Args[2:]))
		case len(os.Args) == 3 && os.Args[1] == "credential":
			os.Exit(runGitHelper(dir, os.Args[2]))
		case len(os.Args) == 4 && os.Args[2] == "--github-app-command":
			os.Exit(runAppGitCommandHelper(os.Args[3]))
		case len(os.Args) == 6 && os.Args[2] == "--github-app":
			os.Exit(runGitHelperAt(dir, os.Args[5], os.Args[3], os.Args[4]))
		}
		os.Exit(64)
	}
	if dir := os.Getenv("FIXTURE_BROKER"); dir != "" && len(os.Args) == 3 && os.Args[1] == "credential" {
		os.Exit(runGitHelper(dir, os.Args[2]))
	}
	if home := os.Getenv("GOTEST_BROKER_COMMAND_HOME"); home != "" {
		os.Exit(runDaemonCLI(os.Args[1:], func() (*user.User, error) { return &user.User{HomeDir: home}, nil }))
	}
	if len(os.Args) == 2 && os.Args[1] == onePasswordTokenWorker {
		os.Exit(fixtureOnePasswordWorker())
	}
	if pass, ok := os.LookupEnv(signingPassEnv); ok {
		os.Exit(answerSigningPrompt(pass)) // Only the fixture agent starts this binary.
	}
	if dir := os.Getenv("OC_FIXTURE_SIGN_SOCKET_DIR"); dir != "" {
		os.Exit(runSigningProgramAt(dir, os.Args[1:]))
	}
	os.Exit(m.Run())
}

func TestCommitSignatureFollowsTheRouteKeyAndRenewal(t *testing.T) {
	const pass = "fixture-passphrase"
	const isle = "keeper/personal"
	const work = "keeper/work"
	home := t.TempDir()
	keys := filepath.Join(home, ".ssh")
	if err := os.Mkdir(keys, 0700); err != nil {
		t.Fatal(err)
	}
	gitHome := []string{"HOME=" + home, "PATH=/usr/bin:/bin", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_TERMINAL_PROMPT=0", "GORACE=atexit_sleep_ms=0"}
	keygen := func(name string) {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), "/usr/bin/ssh-keygen", "-q", "-t", "ed25519", "-N", pass, "-f", filepath.Join(keys, name))
		cmd.Env = gitHome
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("fixture key generation failed: %v %s", err, out)
		}
	}
	for _, name := range []string{"configured", "renewed", "work"} {
		keygen(name)
	}
	var cfg config
	personalPath, workPath := "~/.ssh/configured", "~/.ssh/work"
	workSigner := brokerconfig.Signing{SigningCredential: "fixture.work", SigningKey: workPath}
	cfg.GitHubIdentities = map[string]*brokerconfig.GitHubRoute{
		"owner": {Signing: brokerconfig.Signing{SigningCredential: "fixture.signing", SigningKey: personalPath}},
		"work":  {Signing: workSigner},
		"plain": {},
	}
	cfg.BitbucketGit = &brokerconfig.BitbucketGit{Signing: workSigner}
	b := broker{home: home, now: time.Now, loadStores: func() (storeConfig, error) {
		return fixtureIsles(cfg, map[string]stubStore{
			isle: localStub(map[string]string{"fixture.signing": pass}),
			work: localStub(map[string]string{"fixture.work": pass}),
		}), nil
	}}
	dir := fixtureSocket(t, &b)
	b.startSigner = newSigner(dir)
	defer b.handle(t.Context(), request{Action: "lock"})
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	wrapper := filepath.Join(home, "broker-ssh-keygen")
	if err := os.Symlink(exe, wrapper); err != nil {
		t.Fatal(err)
	}
	git := func(args ...string) (string, error) {
		cmd := exec.CommandContext(t.Context(), "/usr/bin/git", args...)
		cmd.Dir = home
		cmd.Env = append(slices.Clone(gitHome), "OC_FIXTURE_SIGN_SOCKET_DIR="+dir)
		out, err := cmd.CombinedOutput()
		return strings.TrimSpace(string(out)), err
	}
	mustGit := func(args ...string) string {
		t.Helper()
		out, err := git(args...)
		if err != nil {
			t.Fatalf("Git %v: %v\n%s", args, err, out)
		}
		return out
	}
	mustGit("init", "-qb", "main")
	mustGit("config", "user.name", "Fixture")
	mustGit("config", "user.email", "fixture@example.com")
	mustGit("config", "commit.gpgSign", "true")
	mustGit("config", "gpg.format", "ssh")
	mustGit("config", "gpg.ssh.program", wrapper)
	mustGit("config", "user.signingKey", filepath.Join(keys, "work.pub"))
	if out, err := git("commit", "--allow-empty", "-m", "locked"); err == nil || !strings.Contains(out, "keeper/work is locked") {
		t.Fatalf("locked commit: %v %s", err, out)
	}
	if _, err := git("rev-parse", "--verify", "HEAD"); err == nil {
		t.Fatal("locked signing created a commit")
	}
	for _, kind := range []string{"configured", "renewed", "missing", "work"} {
		target := isle
		if kind == "work" {
			target = work
		} else {
			cfg.GitHubIdentities["owner"].SigningKey = "~/.ssh/" + kind
		}
		unlockFixture(t, &b, selectUnlock(target, "local", ""))
		publicKey := filepath.Join(keys, kind+".pub")
		mustGit("config", "user.signingKey", publicKey)
		previous, _ := git("rev-parse", "--verify", "HEAD")
		out, err := git("commit", "--allow-empty", "-m", kind)
		if kind == "missing" {
			if current := mustGit("rev-parse", "HEAD"); err == nil || current != previous {
				t.Fatalf("missing key created a commit: %v %s", err, out)
			}
			want := []signerStatus{{filepath.Join(keys, "missing"), "not-loaded"}, {filepath.Join(keys, "work"), "not-loaded"}}
			if got := b.handle(t.Context(), request{Action: "signing-status"}); got.Signers == nil || !slices.Equal(*got.Signers, want) {
				t.Fatal(got)
			}
			continue
		}
		if err != nil {
			t.Fatalf("%s commit: %v %s", kind, err, out)
		}
		allowed := filepath.Join(home, "allowed-signers")
		pub, err := os.ReadFile(publicKey)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(allowed, append([]byte("fixture@example.com "), pub...), 0600); err != nil {
			t.Fatal(err)
		}
		mustGit("-c", "gpg.ssh.allowedSignersFile="+allowed, "verify-commit", "HEAD")
	}
}

func TestSigningClientReportsLockedAndUnreachableAndRefusesBeforeSocket(t *testing.T) {
	var calls atomic.Int32
	dir := fixtureSocket(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		_ = json.NewEncoder(w).Encode(reply{Code: 75, Isle: "keeper/work", Operation: "signing", Output: "fixture-credential-value"})
	}))
	t.Setenv("AGENT_CREDENTIALS_BROKER_REFUSED_REMOTES", `[{"name":"origin","targets":[{"route":"githubIdentities.owner","signing":true}]},{"name":"work","targets":[{"route":"bitbucketGit","signing":true}]}]`)
	for _, tc := range []struct {
		state, key, line string
		code             int
		requests         int32
	}{
		{dir, filepath.Join(dir, "routes/default/refused.pub"), "checkout refused; granted remotes need different signers: \"origin\" (\"githubIdentities.owner\"), \"work\" (\"bitbucketGit\").", 77, 0},
		{dir, "/fixture/work.pub", "agent-credentials-broker: keeper/work is locked. Unlock it in Work Status or the configuration app, then run the command again.", 75, 1},
		{filepath.Join(t.TempDir(), "absent"), "/fixture/work.pub", "agent-credentials-broker: the broker is not running.", 69, 1},
	} {
		var stderr bytes.Buffer
		socket, code := signingSocket(tc.state, tc.key, &stderr)
		if code != tc.code || socket != "" || calls.Load() != tc.requests ||
			!strings.Contains(stderr.String(), tc.line) || strings.Contains(stderr.String(), "fixture-credential-value") ||
			strings.Count(stderr.String(), "\n") != 1 {
			t.Fatalf("signer exit %d, calls %d: %q", code, calls.Load(), stderr.String())
		}
	}
}

func TestSigningSocketEndsWithLease(t *testing.T) {
	now := time.Now()
	home := t.TempDir()
	stopped := 0
	const signerID, dailyID = "fixture/signing", "fixture/daily"
	signingUnlock, dailyUnlock := selectUnlock(signerID, "local", ""), selectUnlock(dailyID, "local", "")
	b := broker{home: home, now: func() time.Time { return now },
		loadStores: func() (storeConfig, error) {
			key := "~/.ssh/fixture-key"
			return fixtureIsles(config{GitHubIdentities: map[string]*brokerconfig.GitHubRoute{"own": {Login: "owner", Credential: "daily",
				Signing: brokerconfig.Signing{SigningCredential: "git-pass", SigningKey: key}}}},
				map[string]stubStore{signerID: localStub(map[string]string{"git-pass": "fixture-pass"}),
					dailyID: localStub(map[string]string{"daily": "fixture-token"})}), nil
		},
		startSigner: func(_ context.Context, key, pass string, until time.Time) (*signingAgent, error) {
			if key != filepath.Join(home, ".ssh", "fixture-key") || pass != "fixture-pass" || !until.Equal(now.Add(8*time.Hour)) {
				t.Fatal("wrong key credential or lifetime")
			}
			return &signingAgent{socket: "fixture-socket", stop: func() { stopped++ }, loaded: func(context.Context) bool { return true }}, nil
		}}
	op := func(name string) reply {
		r := request{Action: name}
		if name == "signing-agent" {
			r.PublicKeyPath = filepath.Join(home, ".ssh", "fixture-key.pub")
		}
		return b.handle(t.Context(), r)
	}
	state := func() string {
		got := op("signing-status")
		if got.Signers == nil || len(*got.Signers) != 1 || (*got.Signers)[0].SigningKey != filepath.Join(home, ".ssh", "fixture-key") {
			t.Fatal("signing-status did not name the one configured signer", got)
		}
		return (*got.Signers)[0].SigningState
	}
	defer op("lock")
	if got := b.handle(t.Context(), request{Action: "signing-agent"}); got.Code != 64 {
		t.Fatal("signing-agent without a public key path was accepted", got)
	}
	unlock := func(r request) {
		t.Helper()
		if got := b.handle(t.Context(), r); got.Code != 0 {
			t.Fatal(got)
		}
	}
	unlock(dailyUnlock)
	if op("signing-agent").Code != 75 {
		t.Fatal("unrelated isle made the signer available")
	}
	now = now.Add(time.Minute)
	for i, end := range []string{"lock", "expire", "renew"} {
		unlock(signingUnlock)
		if op("signing-agent").SigningSocket != "fixture-socket" {
			t.Fatal("missing signing socket")
		}
		if state() != "loaded" {
			t.Fatal("missing independent signing status")
		}
		b.handle(t.Context(), request{Action: "lock", Isle: dailyID})
		if state() != "loaded" || stopped != i {
			t.Fatal("locking an unrelated isle stopped the signer")
		}
		now = now.Add(time.Minute)
		unlock(dailyUnlock)
		if state() != "loaded" || stopped != i {
			t.Fatal("unlocking an unrelated isle stopped the signer")
		}
		switch end {
		case "lock":
			b.handle(t.Context(), request{Action: "lock", Isle: signerID})
		case "expire":
			now = now.Add(8*time.Hour - time.Second)
		case "renew":
			unlock(signingUnlock)
		}
		if end != "renew" && op("signing-agent").Code != 75 {
			t.Fatal("signer still available")
		}
		if stopped != i+1 {
			t.Fatal("previous signing agent survived", end)
		}
		if op("status").State != "unlocked" {
			t.Fatal("locking or expiring the signing isle locked the unrelated isle")
		}
	}
}

func TestWorkSignerFollowsItsOwnIsle(t *testing.T) {
	now := time.Now()
	b := newWorkFixtureBroker(t, workConfigPath, map[string]string{
		"work.github": "work-token", "work.bitbucket": "bitbucket-token", "work.signing": "work-pass",
		"github.daily": "personal-token", "git.signing": "personal-pass",
	})
	b.now = func() time.Time { return now }
	personalKey := filepath.Join(b.home, ".ssh", "agent_credentials_broker_signing")
	workKey := filepath.Join(b.home, ".ssh", "fixture-work")
	personalDeadline := now.Add(defaultLease)
	var workDeadline time.Time
	var starts, stops []string
	b.startSigner = func(_ context.Context, key, pass string, until time.Time) (*signingAgent, error) {
		starts = append(starts, key)
		switch {
		case key == personalKey && pass == "personal-pass" && until.Equal(personalDeadline):
		case key == workKey && pass == "work-pass" && until.Equal(workDeadline):
		default:
			t.Fatal("incorrect fixture signing key, passphrase or deadline")
		}
		return &signingAgent{socket: key + ".socket", stop: func() { stops = append(stops, key) },
			loaded: func(context.Context) bool { return true }}, nil
	}
	socket := func(key string) reply {
		return b.handle(t.Context(), request{Action: "signing-agent", PublicKeyPath: key + ".pub"})
	}
	unlockFixture(t, b, personalUnlock)
	if got := socket(workKey); got.Code != 75 || len(starts) != 0 {
		t.Fatal("locked work signer tried another key", got)
	}
	if got := socket(personalKey); got.SigningSocket != personalKey+".socket" {
		t.Fatal(got)
	}
	// The GitHub work route and Bitbucket name one pair, so they share one signer.
	want := []signerStatus{{personalKey, "loaded"}, {workKey, "not-loaded"}}
	if got := b.handle(t.Context(), request{Action: "signing-status"}); got.Signers == nil || !slices.Equal(*got.Signers, want) {
		t.Fatal("signing-status did not report each configured signer", got)
	}
	if got := socket(filepath.Join(b.home, "unknown")); got.Code != 77 || len(starts) != 1 {
		t.Fatal("unknown path selected a signer", got)
	}
	for _, end := range []string{"renew", "lock", "expire"} {
		workDeadline = now.Add(2 * time.Hour)
		unlockFixture(t, b, workUnlock)
		n := len(starts)
		if got := socket(workKey); got.SigningSocket != workKey+".socket" || len(starts) != n+1 {
			t.Fatal(got, starts)
		}
		stops = nil
		switch end {
		case "renew":
			unlockFixture(t, b, workUnlock)
		case "lock":
			b.handle(t.Context(), request{Action: "lock", Isle: workUnlock.Isle})
		case "expire":
			now = workDeadline
			if got := socket(workKey); got.Code != 75 {
				t.Fatal(got)
			}
		}
		if !slices.Equal(stops, []string{workKey}) || socket(personalKey).SigningSocket != personalKey+".socket" || len(starts) != n+1 {
			t.Fatal("work lifecycle affected the personal signer", stops)
		}
		now = now.Add(time.Second)
	}
}

func TestSigningPublicKeyUsesGitPath(t *testing.T) {
	const path = "/fixture/sign key.pub"
	if got := signingPublicKey([]string{"-n", "git", "-f", path, "/fixture/payload"}); got != path {
		t.Fatal(got)
	}
	for _, args := range [][]string{{"-n", "git"}, {"-f"}, {"-f", path, "-f", "/other"}} {
		if got := signingPublicKey(args); got != "" {
			t.Fatal("selected an ambiguous public key", got)
		}
	}
}

func TestSigningAgentCommandRequiresAPublicKey(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), exe, "signing-agent")
	cmd.Env = []string{"GOTEST_BROKER_COMMAND_HOME=" + t.TempDir(), "GORACE=atexit_sleep_ms=0"}
	out, err := cmd.CombinedOutput()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 64 || !strings.Contains(string(out), "signing-agent PUBLIC_KEY") {
		t.Fatalf("signing-agent without PUBLIC_KEY: %v %s", err, out)
	}
}
