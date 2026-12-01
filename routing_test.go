package main

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"os/user"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	brokerconfig "github.com/deinspanjer/agent-credentials-broker/internal/config"
)

type stubStore struct {
	method unlockMethod
	fields map[string]string
	read   func(context.Context, string) (map[string]string, error)
}

func (s stubStore) names() []string         { return slices.Collect(maps.Keys(s.fields)) }
func (s stubStore) methods() []unlockMethod { return []unlockMethod{s.method} }
func (s stubStore) load(ctx context.Context, _ string, input []byte, _ toolPaths) (map[string]string, error) {
	return s.read(ctx, string(input))
}

func localStub(fields map[string]string) stubStore {
	return stubStore{method: unlockMethod{ID: "local"}, fields: fields, read: func(context.Context, string) (map[string]string, error) {
		return maps.Clone(fields), nil
	}}
}

func selectUnlock(id, method, sealed string) request {
	return request{Action: "unlock", Isle: id, Method: method, Sealed: sealed}
}

var stubUnlock = selectUnlock("fixture/default", "local", "")
var commanderUnlock = selectUnlock("keeper/default", "commander", "")

var workUnlock = selectUnlock("keeper/work", "commander", "")
var personalUnlock = selectUnlock("keeper/personal", "commander", "")

func requestCLICredential(t *testing.T, b *broker, host, repository, tool string) cliCredentialReply {
	t.Helper()
	body, err := json.Marshal(map[string]string{"host": host, "repository": repository, "tool": tool})
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	b.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/cli-credential", strings.NewReader(string(body))))
	var got cliCredentialReply
	if w.Code != http.StatusOK || w.Header().Get("Cache-Control") != "no-store" || json.Unmarshal(w.Body.Bytes(), &got) != nil {
		t.Fatal("invalid credential response")
	}
	return got
}

func TestGitHubAppGrantPrecedence(t *testing.T) {
	for _, kind := range []string{"wildcard", "exact", "second App"} {
		t.Run(kind, func(t *testing.T) {
			c, a := appJSON(t)
			fields := c["stores"].(map[string]any)["keeper"].(map[string]any)["isles"].(map[string]any)["work"].(map[string]any)["fields"].(map[string]any)
			fields["other"] = keeperCustom("Other fixture secret")
			switch kind {
			case "wildcard", "exact":
				grant := "EXAMPLE-ORG/*"
				if kind == "exact" {
					grant = "example-org/repo"
				}
				c["githubIdentities"] = map[string]any{"work": map[string]any{"credential": "other", "login": "worker", "gitCredentialRepositories": []string{grant}}}
			case "second App":
				other := map[string]any{}
				maps.Copy(other, a)
				other["credential"] = "other"
				c["githubApps"].(map[string]any)["other"] = other
			}
			cfg, err := loadAppJSON(t, c)
			if (err == nil) != (kind == "wildcard") {
				t.Fatalf("unexpected overlap result: %v", err)
			}
			if err == nil && !slices.Equal(cfg.appOverrides(cfg.GitHubApps["bot"]), []string{"githubIdentities.work"}) {
				t.Fatal("accepted wildcard was not reported as overridden")
			}
		})
	}
}

func TestGitHubAppGitAndCLICredentialsNeverFallBack(t *testing.T) {
	const work = "fixture/work"
	cfg := fixtureAppConfig(t)
	cfg.GitHubIdentities = map[string]*brokerconfig.GitHubRoute{"work": {
		Login: "worker", Credential: "work", GitCredentialRepositories: []string{"EXAMPLE-ORG/*"},
	}}
	value := fixturePEM(fixtureRSA(t, 2048))
	b := &broker{now: appNow, loadStores: func() (storeConfig, error) {
		return fixtureIsles(cfg, map[string]stubStore{
			work:           localStub(map[string]string{"work": "fixture-work-token"}),
			appFixtureIsle: localStub(map[string]string{appFixtureKey: value}),
		}), nil
	}}
	b.appAPI.client = &http.Client{Transport: githubTransport(func(r *http.Request) (*http.Response, error) {
		w := httptest.NewRecorder()
		if r.Method == "DELETE" {
			w.WriteHeader(204)
		} else {
			writeAppAnswer(w, appNow(), "fixture-app-token", nil)
		}
		return w.Result(), nil
	})}
	defer func() { b.handle(t.Context(), request{Action: "lock"}); b.appWork.Wait() }()
	unlockFixture(t, b, selectUnlock(work, "local", ""))
	unlockFixture(t, b, appUnlock())
	check := func(repo, token, isle string, code, httpCode int) {
		t.Helper()
		cli := requestCLICredential(t, b, "github.com", repo, "gh")
		w := httptest.NewRecorder()
		b.ServeHTTP(w, httptest.NewRequest("POST", "/git-credential",
			strings.NewReader("protocol=https\nhost=github.com\npath="+repo+".git\n\n")))
		if cli.Token != token || cli.Code != code || cli.Isle != isle || w.Code != httpCode || w.Header().Get("X-Broker-Isle") != isle {
			t.Fatalf("unexpected credentials or exit for %s (CLI %d, git %d)", repo, cli.Code, w.Code)
		}
		if token == "" && w.Body.Len() != 0 || token != "" && w.Body.String() != "username=x-access-token\npassword="+token+"\n\n" {
			t.Fatal("Git returned a different token or a token on refusal")
		}
	}
	check(appFixtureRepo, "fixture-app-token", "", 0, 200)
	check("EXAMPLE-ORG/OTHER", "fixture-work-token", "", 0, 200)
	b.mu.Lock()
	status, _ := b.appStatusLocked(b.routes, "bot")
	b.mu.Unlock()
	if !slices.Equal(status.Overrides, []string{"githubIdentities.work"}) {
		t.Fatal("override omitted from diagnostic")
	}
	b.handle(t.Context(), request{Action: "lock", Isle: appFixtureIsle})
	check(appFixtureRepo, "", appFixtureIsle, 75, 423)
	b.appWork.Wait()
	b.appAPI.client = &http.Client{Transport: githubTransport(func(r *http.Request) (*http.Response, error) {
		w := httptest.NewRecorder()
		w.WriteHeader(422)
		return w.Result(), nil
	})}
	unlockFixture(t, b, appUnlock())
	check(appFixtureRepo, "", "", 69, 502)
	check("EXAMPLE-ORG/OTHER", "fixture-work-token", "", 0, 200)
	// A shell route can get ahead of the daemon's accepted config. Neither
	// wrapper may replace its expected App with the newly visible wildcard.
	cfg.GitHubApps = nil
	unlockFixture(t, b, selectUnlock(work, "local", ""))
	for _, request := range []struct {
		path, body string
		want       int
	}{
		{"/git-credential?app=bot", "protocol=https\nhost=github.com\npath=" + appFixtureRepo + "\n\n", 403},
		{"/cli-credential", `{"host":"github.com","repository":"EXAMPLE-ORG/REPO","tool":"gh","app":"bot"}`, 200},
	} {
		w := httptest.NewRecorder()
		b.ServeHTTP(w, httptest.NewRequest("POST", request.path, strings.NewReader(request.body)))
		if w.Code != request.want || strings.Contains(w.Body.String(), "fixture-work-token") ||
			request.want == 200 && !strings.Contains(w.Body.String(), `"code":77`) {
			t.Fatal("an expected App silently fell back to the work credential")
		}
	}
}

func TestCLICredentialUsesOnlyGrantAndOwningIsle(t *testing.T) {
	b := newWorkFixtureBroker(t, workConfigPath, map[string]string{
		"work.github": "work-token", "work.bitbucket": "d29ya0BleGFtcGxlLm9yZzpmaXh0dXJlOnBhc3M=",
		"work.signing": "work-pass", "github.daily": "personal-token", "git.signing": "personal-pass",
	})
	unlockFixture(t, b, personalUnlock)
	unlockFixture(t, b, workUnlock)

	for _, tc := range []struct {
		host, repo, tool, token, account string
	}{
		{"github.com", "owner/repo", "gh", "personal-token", "owner"},
		{"github.com", "example-org/another", "gh", "work-token", "work-user"},
		{"bitbucket.org", "workspace/another", "bkt", "fixture:pass", "work@example.org"},
	} {
		got := requestCLICredential(t, b, tc.host, tc.repo, tc.tool)
		if got.Code != 0 || got.Token != tc.token || got.Account != tc.account || got.Path != "/usr/bin/true" {
			t.Fatalf("%s: wrong route, credential, or tool (code %d)", tc.repo, got.Code)
		}
	}
	for _, repo := range []string{"other/repo", "owner/read-only"} {
		got := requestCLICredential(t, b, "github.com", repo, "gh")
		if got.Code != 77 || got.Token != "" || got.Account != "" || got.Path != "" || got.Error != cliCredentialUpstream ||
			!strings.Contains(got.Error, "gh-agent upstream") || !strings.Contains(got.Error, "gh-agent public pr checks") {
			t.Fatal("denial did not preserve the credential boundary or name the gh-agent forms")
		}
	}
	b.handle(t.Context(), request{Action: "lock", Isle: "keeper/work"})
	for _, tc := range []struct{ host, repo, tool string }{
		{"github.com", "example-org/another", "gh"}, {"bitbucket.org", "workspace/another", "bkt"},
	} {
		got := requestCLICredential(t, b, tc.host, tc.repo, tc.tool)
		if got.Code != 75 || got.Isle != "keeper/work" || got.Operation != tc.tool ||
			got.Token != "" || got.Account != "" || got.Path != "" {
			t.Fatal("locked work credential did not fail closed")
		}
	}
	if got := requestCLICredential(t, b, "github.com", "owner/repo", "gh"); got.Token != "personal-token" {
		t.Fatal("locking work affected the personal isle")
	}
	if got := requestCLICredential(t, b, "github.com", "owner/repo", "bkt"); got.Code != 64 || got.Token != "" {
		t.Fatal("mismatched host and tool received a credential")
	}
}

const workConfigPath = "testdata/work/config.json"

func newWorkFixtureBroker(t *testing.T, path string, fields map[string]string) *broker {
	t.Helper()
	b := &broker{home: t.TempDir(), now: time.Now,
		loadStores: keeperFixture(path, func(_ context.Context, in keeperInput) (map[string]string, error) {
			values := make(map[string]string, len(in.Fields))
			for name := range in.Fields {
				values[name] = fields[name]
			}
			return values, nil
		}),
	}
	t.Cleanup(func() { b.handle(context.Background(), request{Action: "lock"}) })
	return b
}

func unlockFixture(t *testing.T, b *broker, r request) {
	t.Helper()
	if got := b.handle(t.Context(), r); got.State != "unlocked" {
		t.Fatal(got)
	}
}

func writeWorkConfig(t *testing.T, edit func(map[string]any)) string {
	t.Helper()
	raw, err := os.ReadFile(workConfigPath)
	if err != nil {
		t.Fatal(err)
	}
	var cfg map[string]any
	if err := json.Unmarshal(raw, &cfg); err != nil {
		t.Fatal(err)
	}
	edit(cfg)
	raw, err = json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func fixtureStores(cfg config, fields map[string]string) func() (storeConfig, error) {
	return func() (storeConfig, error) {
		return fixtureIsles(cfg, map[string]stubStore{stubUnlock.Isle: localStub(fields)}), nil
	}
}

func fixtureIsles(cfg config, isles map[string]stubStore) storeConfig {
	c := storeConfig{config: cfg, isles: make(map[string]configuredIsle), byName: make(map[string]string),
		order: slices.Sorted(maps.Keys(isles))}
	for id, s := range isles {
		store, name, _ := strings.Cut(id, "/")
		fields := map[string]string{}
		for credential := range s.fields {
			c.byName[credential] = id
			fields[credential] = credential
		}
		c.isles[id] = configuredIsle{s, &brokerconfig.Isle{Store: store, Name: name, Fields: fields}, defaultLease}
	}
	return c
}

func keeperFixture(path string, read func(context.Context, keeperInput) (map[string]string, error)) func() (storeConfig, error) {
	return func() (storeConfig, error) {
		cfg, err := loadConfig(path, map[string]storeConstructor{"keeper": func(name string, raw json.RawMessage) (isle, error) {
			s, err := newKeeperIsle(name, raw)
			if err != nil {
				return nil, err
			}
			k := s.(keeperIsle)
			k.read = read
			return k, nil
		}})
		if err == nil {
			if cfg.Tools == nil {
				cfg.Tools = map[string]string{}
			}
			for _, name := range []string{"gh", "bkt", "keeper"} {
				if _, ok := cfg.Tools[name]; !ok {
					cfg.Tools[name] = "/usr/bin/true"
				}
			}
		}
		return cfg, err
	}
}

// The provider would accept a broader credential, so an unintended fallback
// is observable both as a second call and as a false success.
func TestIdentityRoutesOneCredential(t *testing.T) {
	fixtures := map[string]string{
		"work.daily": "fixture-work-fine", "work.notifications": "fixture-work-classic",
		"personal.daily": "fixture-personal-fine", "personal.upstream": "fixture-personal-classic",
		"daily": "fixture-bitbucket",
	}
	for _, tc := range []struct {
		name, profile string
		denyDaily     bool
		want          reply
		calls         []string
	}{
		{"daily allowed", "github", false, reply{Login: "fixture-user"}, []string{"fixture-personal-fine"}},
		{"daily denied", "github", true, failure(69, "fixture forbidden"), []string{"fixture-personal-fine"}},
		{"no GitHub route", "bitbucket", false, failure(77, "no GitHub route in config.json"), nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls []string
			b := broker{now: time.Now, loadStores: keeperFixture(filepath.Join("testdata", tc.profile, "config.json"),
				func(_ context.Context, in keeperInput) (map[string]string, error) {
					fields := maps.Clone(fixtures)
					maps.DeleteFunc(fields, func(name, _ string) bool { _, ok := in.Fields[name]; return !ok })
					return fields, nil
				}), check: func(_ context.Context, token, login string) (string, error) {
				calls = append(calls, token)
				if login != "fixture-user" {
					t.Fatal("wrong account bound to operation")
				}
				if tc.denyDaily && token == "fixture-personal-fine" {
					return "", errors.New("fixture forbidden")
				}
				return "", nil
			}}
			unlock := b.handle(t.Context(), commanderUnlock)
			if unlock.State != "unlocked" {
				t.Fatal(unlock)
			}
			defer b.handle(t.Context(), request{Action: "lock"})
			got := b.handle(t.Context(), request{Action: "identity"})
			if got.Code != tc.want.Code || got.Login != tc.want.Login || !slices.Equal(calls, tc.calls) {
				t.Errorf("unexpected identity result or provider calls: code=%d login=%q calls=%v", got.Code, got.Login, calls)
			}
		})
	}
}

func TestIslesUnlockRenewAndLockIndependently(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	const cfg = `{"stores":{"keeper":{"isles":{"work":{"fields":{"bb":{"custom":"label"}}},"personal":{"fields":{"daily":{"custom":"label"}}}}}},
		"githubIdentities":{"own":{"login":"fixture-user","credential":"daily"}},
		"bitbucketRead":{"credential":"bb","email":"reader@example.org","repository":"team/tool"}}`
	if err := os.WriteFile(path, []byte(cfg), 0600); err != nil {
		t.Fatal(err)
	}
	tokens := map[string]string{"daily": "fixture-daily", "bb": "fixture-bb"}
	loadErrors := map[string]error{}
	var reads []string
	constructors := map[string]storeConstructor{
		"keeper": func(_ string, raw json.RawMessage) (isle, error) {
			var settings keeperSettings
			if err := json.Unmarshal(raw, &settings); err != nil {
				return nil, err
			}
			name := slices.Collect(maps.Keys(settings.Fields))[0]
			return stubStore{method: unlockMethod{ID: "local", Failure: "store unavailable"}, fields: map[string]string{name: name},
				read: func(context.Context, string) (map[string]string, error) {
					reads = append(reads, name)
					if err := loadErrors[name]; err != nil {
						return nil, err
					}
					return map[string]string{name: tokens[name]}, nil
				}}, nil
		},
	}
	now := time.Now()
	var received []string
	b := broker{now: func() time.Time { return now },
		loadStores: func() (storeConfig, error) { return loadConfig(path, constructors) },
		check: func(_ context.Context, token, _ string) (string, error) {
			received = append(received, token)
			return "", nil
		},
		bitbucketRead: func(_ context.Context, _ brokerconfig.BitbucketRead, token string) error {
			received = append(received, token)
			return nil
		}}
	defer b.handle(t.Context(), request{Action: "lock"})
	run := func(action string) reply { return b.handle(t.Context(), request{Action: action}) }
	unlock := func(id string) reply { return b.handle(t.Context(), selectUnlock(id, "local", "")) }
	const work, personal = "keeper/work", "keeper/personal"
	expires := func() string { return now.Add(defaultLease).UTC().Format(time.RFC3339) }
	workDeadline := expires()
	if got := unlock(work); got.Expires != workDeadline || !slices.Equal(reads, []string{"bb"}) {
		t.Fatal("unlock did not read only work", got, reads)
	}
	if run("bitbucket-read").Code != 0 || run("identity").Code != 75 || !slices.Equal(received, []string{"fixture-bb"}) {
		t.Fatal("the locked personal isle did not refuse identity")
	}
	now = now.Add(time.Hour)
	want := []isleStatus{{personal, expires()}, {work, workDeadline}}
	if got := unlock(personal); got.Expires != workDeadline || !slices.Equal(got.Isles, want) ||
		!slices.Equal(reads, []string{"bb", "daily"}) {
		t.Fatal("unlock changed another isle's deadline or read another isle", got, reads)
	}
	now = now.Add(time.Minute)
	for _, tc := range []struct {
		err  error
		want string
	}{{storeFailure("fixture label missing"), "fixture label missing"}, {errors.New("fixture provider payload"), "store unavailable"}} {
		loadErrors["daily"] = tc.err
		reads, received = nil, nil
		if got := unlock(personal); got.Code != 69 || got.Error != tc.want || !slices.Equal(reads, []string{"daily"}) {
			t.Fatal("wrong failure or unexpected read", got, reads)
		}
		if got := run("status"); got.Expires != workDeadline || !slices.Equal(got.Isles, want) {
			t.Fatal("failed renewal changed an isle deadline", got)
		}
		if run("identity").Code != 0 || run("bitbucket-read").Code != 0 ||
			!slices.Equal(received, []string{"fixture-daily", "fixture-bb"}) {
			t.Fatal("failed renewal changed an active credential", received)
		}
	}
	delete(loadErrors, "daily")
	tokens["daily"] = "fixture-renewed"
	want[0].Expires = expires()
	if got := unlock(personal); !slices.Equal(got.Isles, want) || got.Expires != workDeadline {
		t.Fatal("renewal changed another isle's deadline", got)
	}
	received = nil
	if run("identity").Code != 0 || !slices.Equal(received, []string{"fixture-renewed"}) {
		t.Fatal("renewal did not replace the selected credential", received)
	}
	deadline, err := time.Parse(time.RFC3339, workDeadline)
	if err != nil {
		t.Fatal(err)
	}
	now = deadline.Add(time.Second)
	if run("bitbucket-read").Code != 75 || run("identity").Code != 0 {
		t.Fatal("expiry did not affect only work")
	}
	unlock(work)
	b.handle(t.Context(), request{Action: "lock", Isle: personal})
	if run("identity").Code != 75 || run("bitbucket-read").Code != 0 {
		t.Fatal("locking personal did not leave work usable")
	}
	unlock(personal)
	if got := run("lock"); got.State != "locked" || len(got.Isles) != 0 {
		t.Fatal("global lock left isles active", got)
	}
}

func TestIsleConfig(t *testing.T) {
	const valid = `{"stores":{"keeper":{"isles":{"one":{"fields":{"daily":{"custom":"Label"}}},"two":{"leaseHours":2,"fields":{"other":{"custom":"Label"}}}}}}}`
	for _, tc := range []struct {
		name, input string
		first       time.Duration
	}{
		{"default and override", valid, 8 * time.Hour},
		{"top level and override", `{"leaseHours":3,` + valid[1:], 3 * time.Hour},
		{"unknown top", `{"keeperRecord":"legacy"}`, 0},
		{"missing stores object", `{}`, 0},
		{"null stores", `{"stores":null}`, 0},
		{"unknown type", strings.Replace(valid, `"keeper"`, `"other"`, 1), 0},
		{"unknown store setting", strings.Replace(valid, `"isles":`, `"record":"old","isles":`, 1), 0},
		{"unknown isle setting", strings.Replace(valid, `"leaseHours":2`, `"typo":2`, 1), 0},
		{"no isles key", `{"stores":{"keeper":{}}}`, 0},
		{"empty isles", `{"stores":{"keeper":{"isles":{}}}}`, 0},
		{"null isles", `{"stores":{"keeper":{"isles":null}}}`, 0},
		{"empty mapping", strings.Replace(valid, `"daily":{"custom":"Label"}`, "", 1), 0},
		{"duplicate within store", strings.Replace(valid, `"other"`, `"daily"`, 1), 0},
		{"duplicate across stores", `{"stores":{"keeper":{"isles":{"one":{"fields":{"daily":{"custom":"Label"}}}}},"keychain":{"isles":{"two":{"fields":{"daily":"Other"}}}}}}`, 0},
		{"unmapped GitHub route", `{"githubIdentities":{"own":{"login":"fixture-user","credential":"missing"}},` + valid[1:], 0},
		{"unmapped Bitbucket route", `{"bitbucketRead":{"email":"reader@example.org","repository":"team/tool","credential":"missing"},` + valid[1:], 0},
		{"unmapped upstream", `{"githubIdentities":{"own":{"login":"fixture-user","credential":"daily","upstreamCredential":"missing"}},` + valid[1:], 0},
		{"unmapped signing credential", `{"githubIdentities":{"own":{"login":"fixture-user","credential":"daily","signingCredential":"missing","signingKey":"~/.ssh/k"}},` + valid[1:], 0},
		{"zero hours", `{"leaseHours":0,` + valid[1:], 0},
		{"negative hours", strings.Replace(valid, `"leaseHours":2`, `"leaseHours":-1`, 1), 0},
		{"fractional hours", strings.Replace(valid, `"leaseHours":2`, `"leaseHours":1.5`, 1), 0},
		{"null hours", `{"leaseHours":null,` + valid[1:], 0},
		{"overflow hours", `{"leaseHours":9999999999999,` + valid[1:], 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.json")
			if err := os.WriteFile(path, []byte(tc.input), 0600); err != nil {
				t.Fatal(err)
			}
			got, err := loadConfig(path, storeTypes)
			if tc.first == 0 {
				if err == nil {
					t.Fatal("invalid config was accepted")
				}
			} else if err != nil || got.isles["keeper/one"].lifetime != tc.first || got.isles["keeper/two"].lifetime != 2*time.Hour {
				t.Fatal("unexpected configured lease lengths", got.isles, err)
			}
		})
	}
}

func TestWorkRouteConfig(t *testing.T) {
	u, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	validIdentity := map[string]any{"credential": "work.github", "login": "work-user"}
	owner := func(extra map[string]any) map[string]any {
		route := map[string]any{"credential": "github.daily", "login": "owner", "gitRepositories": []string{"owner/repo", "owner/read-only"},
			"gitCredentialRepositories": []string{"owner/repo"}, "signingCredential": "git.signing", "signingKey": "~/.ssh/agent_credentials_broker_signing"}
		maps.Copy(route, extra)
		maps.DeleteFunc(route, func(_ string, v any) bool { return v == nil })
		return route
	}
	work := func(extra map[string]any) map[string]any {
		route := map[string]any{"credential": "work.github", "login": "work-user", "gitRepositories": []string{"EXAMPLE-ORG/*"},
			"gitCredentialRepositories": []string{"EXAMPLE-ORG/*"}, "signingCredential": "work.signing", "signingKey": "~/.ssh/fixture-work"}
		maps.Copy(route, extra)
		return route
	}
	classic := map[string]any{"upstreamCredential": "github.upstream"}
	const badGrant = "github-grant"
	const needsClassic = "github-upstream"
	for _, tc := range []struct {
		name, path string
		value      any
		wantError  string
	}{
		{name: "fixture"},
		{"a route grants its login and an organization", "githubIdentities.work", map[string]any{
			"credential": "work.github", "login": "work-user", "gitCredentialRepositories": []string{"WORK-USER/*", "OTHER-ORG/REPO"},
		}, ""},
		{"unknown route key", "githubIdentities.work.ghRepositories", []string{"EXAMPLE-ORG/repo"}, "unknown-setting"},
		{"removed owner key", "githubIdentities.work.owner", "EXAMPLE-ORG", "unknown-setting"},
		{"removed unnamed route", "githubIdentity", validIdentity, "unknown-setting"},
		{"removed upstream route", "githubUpstream", map[string]any{"credential": "github.upstream"}, "unknown-setting"},
		{"removed signing credential", "gitSigningCredential", "git.signing", "unknown-setting"},
		{"removed signing key", "gitSigningKey", "~/.ssh/agent_credentials_broker_signing", "unknown-setting"},
		{"empty name", "githubIdentities.", validIdentity, "github-route"},
		{"slash in name", "githubIdentities.bad/name", validIdentity, "github-route"},
		{"control in name", "githubIdentities.bad\nname", validIdentity, "github-route"},
		{"null route entry", "githubIdentities.work", nil, "github-route"},
		{"missing login", "githubIdentities.work.login", nil, "github-route"},
		{"unmapped credential", "githubIdentities.work.credential", "missing", "unmapped-credential"},
		{"any owner exact", "githubIdentities.work.gitCredentialRepositories", []string{"OTHER-ORG/repo"}, ""},
		{"any owner wildcard", "githubIdentities.work.gitCredentialRepositories", []string{"OTHER-ORG/*"}, ""},
		{"all owners wildcard", "githubIdentities.work.gitRepositories", []string{"*/*"}, badGrant},
		{"repository prefix wildcard", "githubIdentities.work.gitRepositories", []string{"EXAMPLE-ORG/api-*"}, badGrant},
		{"bare wildcard", "githubIdentities.work.gitRepositories", []string{"*"}, badGrant},
		{"wildcard owner only", "githubIdentities.work.gitRepositories", []string{"*/repo"}, badGrant},
		{"invalid owner", "githubIdentities.work.gitRepositories", []string{"EXAMPLE/ORG/repo"}, badGrant},
		{"login wildcard", "githubIdentities.owner.gitCredentialRepositories", []string{"owner/*"}, ""},
		{"owner is case insensitive", "githubIdentities.owner.gitRepositories", []string{"OwNeR/repo"}, ""},
		{"two routes grant one repository", "githubIdentities.other", map[string]any{
			"credential": "work.github", "login": "work-user", "gitCredentialRepositories": []string{"OWNER/REPO"},
		}, "github-identity-overlap"},
		{"wildcard over another route's exact grant", "githubIdentities.other", map[string]any{
			"credential": "work.github", "login": "work-user", "gitCredentialRepositories": []string{"OWNER/*"},
		}, "github-identity-overlap"},
		{"exact grant under another route's wildcard", "githubIdentities.other", map[string]any{
			"credential": "work.github", "login": "work-user", "gitRepositories": []string{"EXAMPLE-ORG/other"},
		}, "github-identity-overlap"},
		{"wildcard duplicate", "githubIdentities.other", map[string]any{
			"credential": "work.github", "login": "work-user", "gitCredentialRepositories": []string{"example-org/*"},
		}, "github-identity-overlap"},
		{"same repo in separate lists", "githubIdentities.other", map[string]any{
			"credential": "work.github", "login": "work-user", "gitCredentialRepositories": []string{"owner/read-only"},
		}, ""},
		{"a classic token", "githubIdentities.owner.upstreamCredential", "github.upstream", ""},
		{"unmapped classic token", "githubIdentities.owner.upstreamCredential", "missing", "unmapped-credential"},
		{"upstream repositories without a classic token", "githubIdentities.owner.upstreamRepositories", []string{"community/tool"}, needsClassic},
		{"empty upstream repositories without a classic token", "githubIdentities.owner.upstreamRepositories", []string{}, needsClassic},
		{"gist grant without a classic token", "githubIdentities.owner.gistGitCredential", true, needsClassic},
		{"disabled gist grant without a classic token", "githubIdentities.owner.gistGitCredential", false, needsClassic},
		{"gist grant that is not a boolean", "githubIdentities.owner", owner(map[string]any{"upstreamCredential": "github.upstream", "gistGitCredential": "true"}), "github-upstream"},
		{"gist grant with a classic token", "githubIdentities.owner", owner(map[string]any{"upstreamCredential": "github.upstream", "gistGitCredential": true}), ""},
		{"upstream repositories with a classic token", "githubIdentities.owner", owner(map[string]any{"upstreamCredential": "github.upstream", "upstreamRepositories": []string{"community/tool", "OTHER-ORG/REPO"}}), ""},
		{"upstream repository the route grants", "githubIdentities.owner", owner(map[string]any{"upstreamCredential": "github.upstream", "upstreamRepositories": []string{"OWNER/REPO"}}), "github-upstream-grant"},
		{"upstream repository under the route's wildcard", "githubIdentities.owner", owner(map[string]any{"gitCredentialRepositories": []string{"owner/*"},
			"upstreamCredential": "github.upstream", "upstreamRepositories": []string{"owner/tool"}}), "github-upstream-grant"},
		{"upstream repository wildcard", "githubIdentities.owner", owner(map[string]any{"upstreamCredential": "github.upstream", "upstreamRepositories": []string{"community/*"}}), "github-grant"},
		{"two routes with classic tokens", "githubIdentities", map[string]any{"owner": owner(classic), "work": work(map[string]any{"upstreamCredential": "work.upstream"})}, ""},
		{"two gist grants", "githubIdentities", map[string]any{
			"owner": owner(map[string]any{"upstreamCredential": "github.upstream", "gistGitCredential": true}),
			"work":  work(map[string]any{"upstreamCredential": "work.upstream", "gistGitCredential": true}),
		}, "github-gist-overlap"},
		{"Bitbucket email missing", "bitbucketGit.email", nil, "bitbucket-git"},
		{"Bitbucket format unknown", "bitbucketGit.format", "other", "bitbucket-git"},
		{"Bitbucket empty format", "bitbucketGit.format", "", "bitbucket-git"},
		{"Bitbucket credential unmapped", "bitbucketGit.credential", "missing", "unmapped-credential"},
		{"Bitbucket empty list", "bitbucketGit.repositories", []string{}, "bitbucket-git"},
		{"Bitbucket invalid repository", "bitbucketGit.repositories", []string{"WORKSPACE/../repo"}, "bitbucket-git"},
		{"Bitbucket broad wildcard", "bitbucketGit.repositories", []string{"*/*"}, "bitbucket-git"},
		{"Bitbucket prefix wildcard", "bitbucketGit.repositories", []string{"WORKSPACE/rep*"}, "bitbucket-git"},
		{"signing key missing", "bitbucketGit.signingKey", nil, "signing-pair"},
		{"signing credential missing", "githubIdentities.work.signingCredential", nil, "signing-pair"},
		{"empty signing key without credential", "githubIdentities.work", map[string]any{
			"credential": "work.github", "login": "work-user", "signingKey": "",
		}, "signing-pair"},
		{"signing credential unmapped", "githubIdentities.work.signingCredential", "missing", "unmapped-credential"},
		{"relative key", "githubIdentities.work.signingKey", "relative", "signing-pair"},
		{"route without a signer", "githubIdentities.owner", owner(map[string]any{"signingCredential": nil, "signingKey": nil}), ""},
		{"one credential with two paths", "bitbucketGit.signingKey", "~/.ssh/other", "signing-pair-conflict"},
		{"one path with two credentials", "bitbucketGit.signingCredential", "work.other-signing", "signing-pair-conflict"},
		{"one GitHub credential with two paths", "githubIdentities.owner.signingCredential", "work.signing", "signing-pair-conflict"},
		{"one GitHub path with two credentials", "githubIdentities.owner.signingKey", "~/.ssh/fixture-work", "signing-pair-conflict"},
		{"two GitHub routes share a pair", "githubIdentities.owner", owner(map[string]any{"signingCredential": "work.signing", "signingKey": "~/.ssh/./fixture-work"}), ""},
		{"shared resolved work signer", "bitbucketGit.signingKey", filepath.Join(u.HomeDir, ".ssh", "fixture-work"), ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := workConfigPath
			if tc.path != "" {
				path = writeWorkConfig(t, func(cfg map[string]any) {
					isles := cfg["stores"].(map[string]any)["keeper"].(map[string]any)["isles"].(map[string]any)
					personalFields := isles["personal"].(map[string]any)["fields"].(map[string]any)
					workFields := isles["work"].(map[string]any)["fields"].(map[string]any)
					personalFields["github.upstream"] = keeperCustom("Fixture personal classic token")
					workFields["work.upstream"] = keeperCustom("Fixture work classic token")
					if tc.value == "work.other-signing" {
						workFields["work.other-signing"] = keeperCustom("Fixture other signing passphrase")
					}
					keys := strings.Split(tc.path, ".")
					for _, key := range keys[:len(keys)-1] {
						cfg = cfg[key].(map[string]any)
					}
					cfg[keys[len(keys)-1]] = tc.value
				})
			}
			load := func() (storeConfig, error) { return loadConfig(path, storeTypes) }
			_, err := load()
			b := broker{now: time.Now, loadStores: load}
			status := b.handle(t.Context(), request{Action: "status"})
			if tc.wantError == "" {
				if err != nil || status.Methods == nil || len(*status.Methods) != 4 {
					t.Fatalf("valid configuration was refused or offered no unlocks: %v", err)
				}
			} else if err == nil || !slices.Contains(configRules(t, path), tc.wantError) || status.Methods == nil || len(*status.Methods) != 0 {
				t.Fatalf("expected refusal and no unlock methods, got error=%v rules=%v methods=%v", err, configRules(t, path), status.Methods)
			}
		})
	}
}

// configRules lists the rules that the check reports for a file.
func configRules(t *testing.T, path string) []string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var rules []string
	for _, f := range brokerconfig.Check(data) {
		rules = append(rules, f.Rule)
	}
	return rules
}

func TestNamedGitHubIdentityCheck(t *testing.T) {
	b := newWorkFixtureBroker(t, workConfigPath, map[string]string{
		"work.github": "work-token", "work.bitbucket": "bitbucket-token", "work.signing": "work-pass",
		"github.daily": "personal-token", "git.signing": "personal-pass",
	})
	logins := map[string]string{"work-token": "work-user", "personal-token": "owner"}
	var calls []string
	b.check = func(_ context.Context, token, expected string) (string, error) {
		calls = append(calls, token)
		if logins[token] != expected {
			return "", errors.New("fixture account mismatch")
		}
		return "", nil
	}
	identity := func(name string) reply {
		return b.handle(t.Context(), request{Action: "identity", Identity: name})
	}
	unlockFixture(t, b, personalUnlock)
	if unknown, locked := identity("missing"), identity("work"); unknown.Code != 77 || locked.Code != 75 || len(calls) != 0 {
		t.Fatal(unknown, locked, calls)
	}
	unlockFixture(t, b, workUnlock)
	if unnamed := identity(""); unnamed.Code != 64 || len(calls) != 0 {
		t.Fatal("several routes without a name did not ask for one", unnamed, calls)
	}
	if work, personal := identity("work"), identity("owner"); work.Login != "work-user" || personal.Login != "owner" {
		t.Fatal(work, personal)
	}
	logins["work-token"] = "owner"
	if got := identity("work"); got.Code != 69 || got.Login != "" || !slices.Equal(calls, []string{"work-token", "personal-token", "work-token"}) {
		t.Fatal("wrong account did not fail without fallback", got, calls)
	}
}

func TestStatusOffersKeeperAndKeychainMethods(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	const config = `{"stores":{
		"keeper":{"isles":{"work":{"fields":{"work.daily":{"custom":"Token"}}}}},
		"keychain":{"isles":{"personal":{"fields":{"personal.daily":"Token"},"touchID":true}}}
	}}`
	if err := os.WriteFile(path, []byte(config), 0600); err != nil {
		t.Fatal(err)
	}
	b := broker{now: time.Now, loadStores: func() (storeConfig, error) { return loadConfig(path, storeTypes) }}
	status := b.handle(t.Context(), request{Action: "status"})
	if status.Methods == nil {
		t.Fatal("status omitted unlock methods")
	}
	var methods []string
	for _, m := range *status.Methods {
		methods = append(methods, m.Isle+":"+m.ID)
	}
	want := []string{"keeper/work:commander", "keeper/work:share", "keychain/personal:touchid", "keychain/personal:password"}
	if !slices.Equal(methods, want) {
		t.Fatalf("status offered %v, want %v", methods, want)
	}
}

func TestPendingUnlocksAreScopedToTheirIsle(t *testing.T) {
	a, b := selectUnlock("stub/a", "local", ""), selectUnlock("stub/b", "local", "")
	started := make(chan struct{})
	finish := make(chan struct{})
	release := sync.OnceFunc(func() { close(finish) })
	slow := localStub(map[string]string{"slow": "fixture-slow"})
	slow.read = func(context.Context, string) (map[string]string, error) {
		close(started)
		<-finish // provider may return success even after cancellation
		return maps.Clone(slow.fields), nil
	}
	broker := broker{now: time.Now, loadStores: func() (storeConfig, error) {
		return fixtureIsles(config{}, map[string]stubStore{a.Isle: slow, b.Isle: localStub(map[string]string{"fast": "fixture-fast"})}), nil
	}}
	defer broker.handle(t.Context(), request{Action: "lock"})
	result := make(chan reply, 1)
	done := make(chan struct{})
	go func() {
		defer close(done)
		result <- broker.handle(t.Context(), a)
	}()
	defer func() { release(); <-done }()
	<-started
	if got := broker.handle(t.Context(), a); got.Code != 75 {
		t.Fatal("duplicate unlock was allowed", got)
	}
	if got := broker.handle(t.Context(), b); len(got.Isles) != 1 || got.Isles[0].Isle != b.Isle {
		t.Fatal("a pending unlock blocked an unrelated isle", got)
	}
	if got := broker.handle(t.Context(), request{Action: "lock", Isle: "stub/typo"}); got.Code != 77 {
		t.Fatal("unknown named lock was not refused", got)
	}
	if got := broker.handle(t.Context(), a); got.Code != 75 || got.Error != "unlock already in progress" {
		t.Fatal("an unknown named lock affected a pending unlock", got)
	}
	if got := broker.handle(t.Context(), request{Action: "lock", Isle: a.Isle}); got.Code != 0 {
		t.Fatal("pending isle was not lockable", got)
	}
	release()
	got := <-result
	if got.Code != 75 {
		t.Fatal("a late provider reply reopened the locked isle", got)
	}
	if got := broker.handle(t.Context(), request{Action: "status"}); len(got.Isles) != 1 || got.Isles[0].Isle != b.Isle {
		t.Fatal("locking one pending isle changed another", got)
	}
}
