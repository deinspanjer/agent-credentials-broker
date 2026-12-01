package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	brokerconfig "github.com/deinspanjer/agent-credentials-broker/internal/config"
)

const fixtureLogin = "configured-fixture-login"

var fixtureRoutes = map[string]*brokerconfig.GitHubRoute{"own": {Login: fixtureLogin, Credential: "daily"}}

func fixture(now func() time.Time) *broker {
	return &broker{now: now, loadStores: fixtureStores(config{GitHubIdentities: fixtureRoutes}, map[string]string{"daily": "fixture-own-pat"}),
		check: func(_ context.Context, token, login string) (string, error) {
			if token != "fixture-own-pat" || login != fixtureLogin {
				return "", errors.New("wrong credential")
			}
			return "", nil
		}}
}

func TestLeaseDoesNotSlideAndStopsAtDeadline(t *testing.T) {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	now := start
	b := fixture(func() time.Time { return now })
	defer b.handle(t.Context(), request{Action: "lock"})
	cmd := func(action string) reply { return b.handle(t.Context(), request{Action: action}) }
	if got := b.handle(t.Context(), stubUnlock); got.Expires != "2026-01-01T08:00:00Z" {
		t.Fatal(got)
	}
	now = start.Add(8*time.Hour - time.Second)
	if got := cmd("identity"); got.Login != fixtureLogin {
		t.Fatal(got)
	}
	now = start.Add(8 * time.Hour)
	if got := cmd("identity"); got.Code != 75 {
		t.Fatal(got)
	}
	now = start
	if got := cmd("status"); got.State != "locked" {
		t.Fatal(got)
	}
}

func TestRenewingAnotherIsleCannotRebindAnOldValue(t *testing.T) {
	const changed = "keeper/personal"
	const other = "keeper/work"
	for _, change := range []string{"role", "locator", "account"} {
		t.Run(change, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.json")
			write := func(updated bool) {
				label, login := "Fixture old field", "owner"
				if updated && change == "locator" {
					label = "Fixture new field"
				}
				if updated && change == "account" {
					login = "different-owner"
				}
				fields := map[string]any{"record": "AAAAAAAAAAAAAAAAAAAAAA", "fields": map[string]any{"rebound": keeperCustom(label), "kept": keeperCustom("Fixture kept field")}}
				cfg := map[string]any{
					"stores": map[string]any{"keeper": map[string]any{"isles": map[string]any{
						"personal": fields, "work": map[string]any{"record": "BBBBBBBBBBBBBBBBBBBBBB", "fields": map[string]any{"other": keeperCustom("Fixture other field")}},
					}}},
					"githubIdentities": map[string]any{"unchanged": map[string]string{"credential": "kept", "login": "kept-owner"}},
				}
				routes := cfg["githubIdentities"].(map[string]any)
				if change == "role" && !updated {
					routes["unchanged"].(map[string]string)["upstreamCredential"] = "rebound"
				} else {
					routes["changed"] = map[string]string{"credential": "rebound", "login": login}
				}
				raw, _ := json.Marshal(cfg)
				if err := os.WriteFile(path, raw, 0600); err != nil {
					t.Fatal(err)
				}
			}
			write(false)
			fresh := false
			b := &broker{now: time.Now, loadStores: keeperFixture(path, func(_ context.Context, in keeperInput) (map[string]string, error) {
				values := map[string]string{}
				for name := range in.Fields {
					values[name] = "fixture-" + name
					if name == "rebound" && fresh {
						values[name] = "fixture-new-value"
					}
				}
				return values, nil
			})}
			var seen []string
			b.check = func(_ context.Context, value, _ string) (string, error) { seen = append(seen, value); return "", nil }
			t.Cleanup(func() { b.handle(t.Context(), request{Action: "lock"}) })
			for _, isle := range []string{changed, other} {
				unlockFixture(t, b, request{Action: "unlock", Isle: isle, Method: "commander"})
			}
			fresh = true
			write(true)
			unlockFixture(t, b, request{Action: "unlock", Isle: other, Method: "commander"})
			if got := b.handle(t.Context(), request{Action: "identity", Identity: "changed"}); got.Code != 75 || got.Isle != changed || len(seen) != 0 {
				t.Fatalf("changed binding reached provider or missed owning isle: code=%d isle=%q calls=%d", got.Code, got.Isle, len(seen))
			}
			if got := b.handle(t.Context(), request{Action: "identity", Identity: "unchanged"}); got.Code != 0 || len(seen) != 1 || seen[0] != "fixture-kept" {
				t.Fatal("unchanged binding stopped working")
			}
			unlockFixture(t, b, request{Action: "unlock", Isle: changed, Method: "commander"})
			if got := b.handle(t.Context(), request{Action: "identity", Identity: "changed"}); got.Code != 0 || len(seen) != 2 || seen[1] != "fixture-new-value" {
				t.Fatal("renewal did not activate the new binding")
			}
		})
	}
}

func TestLockWinsOverPendingUnlock(t *testing.T) {
	started, finish := make(chan struct{}), make(chan struct{})
	b := fixture(time.Now)
	slow := localStub(map[string]string{"daily": "fixture-own-pat"})
	slow.read = func(context.Context, string) (map[string]string, error) {
		close(started)
		<-finish
		return map[string]string{"daily": "fixture-own-pat"}, nil
	}
	b.loadStores = func() (storeConfig, error) {
		return fixtureIsles(config{GitHubIdentities: fixtureRoutes}, map[string]stubStore{stubUnlock.Isle: slow}), nil
	}
	result := make(chan reply, 1)
	go func() { result <- b.handle(t.Context(), stubUnlock) }()
	<-started
	if got := b.handle(t.Context(), request{Action: "lock"}); got.State != "locked" {
		t.Fatal(got)
	}
	close(finish)
	if got := <-result; got.Code != 75 {
		t.Fatal(got)
	}
	if got := b.handle(t.Context(), request{Action: "identity"}); got.Code != 75 {
		t.Fatal(got)
	}
}

func TestIsleLeaseOverPrivateSocket(t *testing.T) {
	// Short basename: macOS limits Unix socket paths to 103 bytes.
	dir, err := os.MkdirTemp("", "acb")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	start := func() func() {
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan error, 1)
		b := fixture(time.Now)
		go func() {
			err := serve(ctx, dir, b)
			b.handle(context.Background(), request{Action: "lock"})
			done <- err
		}()
		deadline := time.Now().Add(3 * time.Second)
		for {
			select {
			case err := <-done:
				cancel()
				t.Fatalf("daemon failed: %v", err)
			default:
			}
			if call(dir, request{Action: "status"}).State == "locked" {
				break
			}
			if time.Now().After(deadline) {
				cancel()
				t.Fatal("daemon never ready")
			}
			time.Sleep(5 * time.Millisecond)
		}
		return func() {
			cancel()
			if err := <-done; err != nil {
				t.Fatal(err)
			}
		}
	}
	stop := start()
	if got := call(dir, request{Action: "unlock"}); got.Code != 64 {
		t.Fatal("missing isle or method was accepted", got)
	}
	var out, stderr bytes.Buffer
	if code := runBrokerCommand(dir, request{Action: "lock", Isle: "keeper/typo"}, &out, &stderr); code != 77 ||
		out.Len() != 0 || stderr.String() != "unknown isle\n" {
		t.Fatalf("unknown isle returned %d, stdout %q, stderr %q", code, &out, &stderr)
	}
	if got := call(dir, request{Action: "lock", Isle: stubUnlock.Isle}); got.State != "locked" || got.Code != 0 {
		t.Fatal("configured but already locked isle was refused", got)
	}
	if got := call(dir, selectUnlock(stubUnlock.Isle, "unsupported", "")); got.Code == 0 {
		t.Fatal("unknown method unlocked the isle")
	}
	activate := func() {
		got := call(dir, stubUnlock)
		out, _ := json.Marshal(got)
		if got.State != "unlocked" || len(got.Isles) != 1 || got.Isles[0].Isle != stubUnlock.Isle ||
			strings.Contains(string(out), "fixture-own-pat") {
			t.Fatal("unexpected unlock response")
		}
		if got := call(dir, request{Action: "identity"}); got.Login != fixtureLogin {
			t.Fatal(got)
		}
	}
	activate()
	if err := serve(t.Context(), dir, fixture(time.Now)); err == nil {
		t.Fatal("second daemon took ownership")
	}
	if got := call(dir, request{Action: "lock"}); got.State != "locked" {
		t.Fatal(got)
	}
	if got := call(dir, request{Action: "identity"}); got.Code != 75 {
		t.Fatal(got)
	}
	activate()
	stop()
	stop = start()
	defer stop()
	if got := call(dir, request{Action: "identity"}); got.Code != 75 {
		t.Fatal(got)
	}
	for _, name := range []string{"daemon.lock", "broker.sock"} {
		info, err := os.Stat(filepath.Join(dir, name))
		if err != nil || info.Mode().Perm()&0077 != 0 {
			t.Fatalf("non-private %s", name)
		}
	}
}

func TestInvalidSettingsKeepAnUnlockedIsleWithoutOfferingMethods(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	const good = `{"stores":{"keeper":{"isles":{"default":{"record":"AAAAAAAAAAAAAAAAAAAAAA","fields":{"daily":{"custom":"Fixture"}}}}}},"githubIdentities":{"own":{"login":"fixture-user","credential":"daily"}}}`
	write := func(data string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(good)
	reads := 0
	b := &broker{now: time.Now, loadStores: keeperFixture(path, func(context.Context, keeperInput) (map[string]string, error) {
		reads++
		return map[string]string{"daily": "fixture-pat"}, nil
	})}
	defer b.handle(t.Context(), request{Action: "lock"})
	r := selectUnlock("keeper/default", "commander", "")
	unlockFixture(t, b, r)
	active := b.active[r.Isle]
	for _, invalid := range []struct{ text, rule, path, diagnostic string }{
		{`{"account":"retired",` + good[1:], "unknown-setting", "account", "config.json has an unknown setting"},
		{`{"bootstrap":"retired",` + good[1:], "unknown-setting", "bootstrap", "config.json has an unknown setting"},
		{`{"own":"retired",` + good[1:], "unknown-setting", "own", "config.json has an unknown setting"},
		{`{"secret-key-fixture":"secret-value-fixture",` + good[1:], "unknown-setting", "secret-key-fixture", "config.json has an unknown setting"},
		{strings.Replace(good, `"fields":`, `"secret-key-fixture":"secret-value-fixture","fields":`, 1), "unknown-setting", "stores.keeper.isles.default.secret-key-fixture", "config.json has an unknown setting"},
		{strings.Replace(good, `"keeper"`, `"example"`, 1), "unsupported-store", "stores.example", "unsupported secret store type"},
		{strings.Replace(good, `,"credential":"daily"`, "", 1), "github-route", "githubIdentities.own", "a GitHub route needs a login and a credential name"},
		{strings.Replace(good, `fixture-user`, `not a login`, 1), "github-route", "githubIdentities.own.login", "a GitHub route needs a login and a credential name"},
		{`{"leaseHours":"secret-value-fixture",` + good[1:], "lease-hours", "leaseHours", "leaseHours must be a whole number from 1 to 2562047"},
	} {
		write(invalid.text)
		var out, stderr bytes.Buffer
		if code := runConfigCheck(path, &out, &stderr); code != 69 || out.Len() != 0 ||
			stderr.String() != invalid.rule+" "+invalid.path+" "+invalid.diagnostic+"\n" || strings.Contains(stderr.String(), "secret-value") {
			t.Fatalf("config-check returned %d, stdout %q, stderr %q", code, &out, &stderr)
		}
		if got := b.handle(t.Context(), r); got.Code != 69 || got.ConfigError != invalid.diagnostic {
			t.Fatal("renewal did not return the configuration diagnostic", got)
		}
		got := b.handle(t.Context(), request{Action: "status"})
		if firstConfigError(got) != invalid.diagnostic || got.Methods == nil || len(*got.Methods) != 0 ||
			got.Expires != active.expires.UTC().Format(time.RFC3339) ||
			b.active[r.Isle] != active || active.values["daily"] != "fixture-pat" || reads != 1 {
			t.Fatal("invalid configuration changed lease, offered methods, or hid the diagnostic", got)
		}
	}
	write(good)
	if got := b.handle(t.Context(), request{Action: "status"}); firstConfigError(got) != "" ||
		got.Methods == nil || len(*got.Methods) != 2 || b.active[r.Isle] != active || reads != 1 {
		t.Fatal("correcting the config did not restore methods without a restart", got)
	}
	write(`{"stores": {"bad": {}}}`)
	if got := b.handle(t.Context(), request{Action: "lock", Isle: r.Isle}); got.State != "locked" {
		t.Fatal("invalid configuration prevented locking an active isle", got)
	}
	write(`{"stores":{}}`)
	if got := b.handle(t.Context(), request{Action: "status"}); firstConfigError(got) != "" ||
		got.Methods == nil || len(*got.Methods) != 0 {
		t.Fatal("valid empty stores reported a diagnostic", got)
	}
}

func TestRemovedUnlockCommandsPrintUsageWithoutIPC(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, retired := range []string{"unlock-mac", "unlock-card"} {
		cmd := exec.CommandContext(t.Context(), exe, retired)
		cmd.Env = []string{"GOTEST_BROKER_COMMAND_HOME=" + t.TempDir(), "GORACE=atexit_sleep_ms=0"}
		out, err := cmd.CombinedOutput()
		var exit *exec.ExitError
		if !errors.As(err, &exit) || exit.ExitCode() != 64 ||
			!strings.Contains(string(out), "usage: agent-credentials-broker") || strings.Contains(string(out), retired) {
			t.Fatalf("removed command did not return 64 and usage: %v %s", err, out)
		}
	}
}

func TestLockedOperationsNameOnlyTheOwningIsle(t *testing.T) {
	const personal, work = "keeper/personal", "keeper/work"
	now := time.Now()
	home := t.TempDir()
	signingKey := "~/.ssh/fixture-sign"
	cfg := config{
		GitHubIdentities: map[string]*brokerconfig.GitHubRoute{
			"owner": {Login: "owner", Credential: "daily", UpstreamCredential: "upstream", UpstreamRepositories: []string{"elsewhere/repo"}},
			"work": {Login: "work", Credential: "work-gh", GitRepositories: []string{"org/*"},
				Signing: brokerconfig.Signing{SigningCredential: "sign", SigningKey: signingKey}},
		},
		BitbucketRead: &brokerconfig.BitbucketRead{Credential: "bb", Repository: "ws/repo", Email: "fixture@example.com"},
		BitbucketGit:  &brokerconfig.BitbucketGit{Credential: "bb", Repositories: []string{"ws/*"}},
	}
	b := broker{
		home: home,
		now:  func() time.Time { return now },
		loadStores: func() (storeConfig, error) {
			return fixtureIsles(cfg, map[string]stubStore{
				personal: localStub(map[string]string{"daily": "fixture-daily", "upstream": "fixture-upstream"}),
				work:     localStub(map[string]string{"work-gh": "fixture-work", "sign": "fixture-pass", "bb": "fixture-bb"}),
			}), nil
		},
		check: func(_ context.Context, token, login string) (string, error) {
			if token != "fixture-daily" || login != "owner" {
				t.Fatal("identity used another credential")
			}
			return "", nil
		},
	}
	defer b.handle(t.Context(), request{Action: "lock"})
	requests := []struct {
		cmd             request
		isle, operation string
	}{
		{request{Action: "identity", Identity: "owner"}, personal, "identity"},
		{request{Action: "gh-upstream", GHArgs: []string{"issue", "create", "--repo", "elsewhere/repo", "--title", "fixture", "--body", "fixture", "--route", "owner"}}, personal, "gh-upstream"},
		{request{Action: "identity", Identity: "work"}, work, "identity"},
		{request{Action: "remote-head", Repository: "org/repo"}, work, "remote-head"},
		{request{Action: "signing-agent", PublicKeyPath: filepath.Join(home, ".ssh", "fixture-sign.pub")}, work, "signing"},
		{request{Action: "bitbucket-read"}, work, "bitbucket-read"},
	}
	verify := func(isle string) {
		t.Helper()
		for _, r := range requests {
			if isle == "" || r.isle == isle {
				if got := b.handle(t.Context(), r.cmd); got.Code != 75 || got.Isle != r.isle || got.Operation != r.operation {
					t.Fatalf("%s: %#v", r.cmd.Action, got)
				}
			}
		}
		if isle == "" || isle == work {
			req := httptest.NewRequest(http.MethodPost, "/git-credential", strings.NewReader("protocol=https\nhost=bitbucket.org\npath=ws/repo.git\n\n"))
			out := httptest.NewRecorder()
			b.ServeHTTP(out, req)
			if out.Code != 423 || out.Header().Get("X-Broker-Code") != "75" ||
				out.Header().Get("X-Broker-Isle") != work || out.Header().Get("X-Broker-Operation") != "git-credential" || out.Body.Len() != 0 {
				t.Fatal("credential reply did not identify the locked isle without a body")
			}
		}
	}
	verify("") // cold daemon
	unlockFixture(t, &b, selectUnlock(work, "local", ""))
	verify(personal)
	now = now.Add(time.Minute)
	unlockFixture(t, &b, selectUnlock(personal, "local", ""))
	now = now.Add(defaultLease - time.Minute)
	verify(work) // expired while personal stays unlocked
	if got := b.handle(t.Context(), request{Action: "identity", Identity: "owner"}); got.Login != "owner" || got.Code != 0 || got.Isle != "" || got.Operation != "" {
		t.Fatalf("unlocked identity changed: %#v", got)
	}
}

// Each route's classic token must differ from that route's own daily token.
func TestUnlockRefusesAClassicTokenEqualToItsRouteDailyToken(t *testing.T) {
	const personal, upstream, work = "fixture/personal", "fixture/upstream", "fixture/work"
	values := map[string]string{
		"owner-daily": "fixture-owner-daily", "owner-classic": "fixture-owner-classic",
		"work-daily": "fixture-work-daily", "work-classic": "fixture-work-classic",
	}
	stub := func(names ...string) stubStore {
		fields := map[string]string{}
		for _, name := range names {
			fields[name] = name
		}
		s := localStub(fields)
		s.read = func(context.Context, string) (map[string]string, error) {
			out := map[string]string{}
			for _, name := range names {
				out[name] = values[name]
			}
			return out, nil
		}
		return s
	}
	now := time.Now()
	cfg := config{GitHubIdentities: map[string]*brokerconfig.GitHubRoute{
		"owner": {Login: "owner", Credential: "owner-daily", UpstreamCredential: "owner-classic"},
		"work":  {Login: "work-user", Credential: "work-daily", UpstreamCredential: "work-classic"},
	}}
	b := &broker{now: func() time.Time { return now }, loadStores: func() (storeConfig, error) {
		return fixtureIsles(cfg, map[string]stubStore{
			personal: stub("owner-daily"), upstream: stub("owner-classic"), work: stub("work-daily", "work-classic"),
		}), nil
	}}
	defer b.handle(t.Context(), request{Action: "lock"})
	for _, isle := range []string{personal, upstream, work} {
		unlockFixture(t, b, selectUnlock(isle, "local", ""))
	}
	before := b.handle(t.Context(), request{Action: "status"})
	if len(before.Isles) != 3 {
		t.Fatal("two routes whose classic tokens differ from their own daily tokens did not unlock", before)
	}
	now = now.Add(time.Minute)
	for _, tc := range []struct{ name, isle, credential, value string }{
		{"renewal across isles", upstream, "owner-classic", "fixture-owner-daily"},
		{"one isle", work, "work-classic", "fixture-work-daily"},
	} {
		old := values[tc.credential]
		values[tc.credential] = tc.value
		got := b.handle(t.Context(), selectUnlock(tc.isle, "local", ""))
		if got.Code != 69 || got.Error != "a route's upstreamCredential needs a separate value from its credential" {
			t.Fatalf("%s: equal values unlocked: %#v", tc.name, got)
		}
		after := b.handle(t.Context(), request{Action: "status"})
		if !slices.Equal(after.Isles, before.Isles) || b.active[tc.isle].values[tc.credential] != old {
			t.Fatalf("%s: a refused unlock changed an isle: %#v", tc.name, after)
		}
		values[tc.credential] = old
	}
}

// An unlock that read its isle under an older config.json is checked under
// the config that its values will be activated with.
func TestEqualValueCheckFollowsTheConfigPublishedDuringAnUnlock(t *testing.T) {
	const classicIsle, dailyIsle = "fixture/classic", "fixture/daily"
	route := func(daily, classic string) *brokerconfig.GitHubRoute {
		return &brokerconfig.GitHubRoute{Login: "owner", Credential: daily, UpstreamCredential: classic}
	}
	older := config{GitHubIdentities: map[string]*brokerconfig.GitHubRoute{"one": route("daily-one", "classic"), "two": route("daily-two", "")}}
	newer := config{GitHubIdentities: map[string]*brokerconfig.GitHubRoute{"one": route("daily-one", ""), "two": route("daily-two", "classic")}}
	current := older
	started, finish := make(chan struct{}), make(chan struct{})
	slow := localStub(map[string]string{"classic": "fixture-shared"})
	slow.read = func(context.Context, string) (map[string]string, error) {
		close(started)
		<-finish
		return map[string]string{"classic": "fixture-shared"}, nil
	}
	b := &broker{now: time.Now, loadStores: func() (storeConfig, error) {
		return fixtureIsles(current, map[string]stubStore{
			classicIsle: slow,
			dailyIsle:   localStub(map[string]string{"daily-one": "fixture-one", "daily-two": "fixture-shared"}),
		}), nil
	}}
	defer b.handle(t.Context(), request{Action: "lock"})
	unlockFixture(t, b, selectUnlock(dailyIsle, "local", ""))
	result := make(chan reply, 1)
	go func() { result <- b.handle(t.Context(), selectUnlock(classicIsle, "local", "")) }()
	<-started
	current = newer // The classic token moves to the route whose daily token has the same value.
	unlockFixture(t, b, selectUnlock(dailyIsle, "local", ""))
	close(finish)
	if got := <-result; got.Code != 69 || b.active[classicIsle] != nil {
		t.Fatalf("a classic token equal to its route's daily token was activated: %#v", got)
	}
}

// Listing and saving store items belong to the configuration app. A socket
// caller cannot ask the daemon for the names in a vault.
func TestDaemonOffersNoStoreListing(t *testing.T) {
	b := &broker{now: time.Now, loadStores: func() (storeConfig, error) {
		t.Fatal("a listing request reached the stores")
		return storeConfig{}, nil
	}}
	for _, action := range []string{"list-items", "list-records", "list-fields", "save-field", "add-record"} {
		if got := b.handle(t.Context(), request{Action: action}); got.Code != 64 || got.Error != "unknown broker command" {
			t.Fatalf("%s: %+v", action, got)
		}
	}
	out, err := exec.Command("go", "list", "-deps", ".").Output()
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(strings.Fields(string(out)), "github.com/deinspanjer/agent-credentials-broker/internal/items") {
		t.Fatal("the daemon links internal/items")
	}
}

// firstConfigError is the text of a status reply's first configuration failure.
func firstConfigError(r reply) string {
	if r.ConfigErrors == nil || len(*r.ConfigErrors) == 0 {
		return ""
	}
	return (*r.ConfigErrors)[0].Text
}
