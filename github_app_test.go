package main

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const appFixturePath = "testdata/github-app/config.json"
const appFixtureRepo = "EXAMPLE-ORG/REPO"
const appFixtureIsle = "fixture/app"
const appFixtureKey = "work.app-key"

func fixtureRSA(t *testing.T, bits int) *rsa.PrivateKey {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, bits)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func fixturePEM(key *rsa.PrivateKey) string {
	return string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)}))
}

func appJSON(t *testing.T) (map[string]any, map[string]any) {
	t.Helper()
	raw, err := os.ReadFile(appFixturePath)
	if err != nil {
		t.Fatal(err)
	}
	var cfg map[string]any
	if json.Unmarshal(raw, &cfg) != nil {
		t.Fatal("invalid fixture")
	}
	return cfg, cfg["githubApps"].(map[string]any)["bot"].(map[string]any)
}

func loadAppJSON(t *testing.T, cfg map[string]any) (storeConfig, error) {
	t.Helper()
	data, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	return loadConfig(path, storeTypes)
}

func TestGitHubAppConfig(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func(map[string]any, map[string]any)
	}{
		{"valid placeholder", nil},
		{"null routes", func(c, _ map[string]any) { c["githubApps"] = nil }},
		{"wildcard", func(_, a map[string]any) { a["repositories"] = []string{"EXAMPLE-ORG/*"} }},
		{"two owners", func(_, a map[string]any) { a["repositories"] = []string{appFixtureRepo, "OTHER/repo"} }},
		{"empty repositories", func(_, a map[string]any) { a["repositories"] = []string{} }},
		{"too many repositories", func(_, a map[string]any) {
			repos := make([]string, 501)
			for i := range repos {
				repos[i] = fmt.Sprintf("EXAMPLE-ORG/repo%d", i)
			}
			a["repositories"] = repos
		}},
		{"default missing", func(_, a map[string]any) { delete(a["permissionSets"].(map[string]any), "default") }},
		{"missing identity", func(_, a map[string]any) { delete(a, "commitIdentity") }},
		{"missing email", func(_, a map[string]any) { delete(a["commitIdentity"].(map[string]any), "email") }},
		{"blank name", func(_, a map[string]any) { a["commitIdentity"].(map[string]any)["name"] = " " }},
		{"unmapped key", func(_, a map[string]any) { a["credential"] = "not-mapped" }},
		{"nonpositive id", func(_, a map[string]any) { a["appId"] = 0 }},
		{"fractional id", func(_, a map[string]any) { a["installationId"] = 2.5 }},
		{"wrong key", func(_, a map[string]any) { a["signingKey"] = "~/not-used" }},
		{"wrong branch", func(c, a map[string]any) { c["githubApps"] = map[string]any{"wrong/name": a} }},
		{"wrong set", func(_, a map[string]any) {
			a["permissionSets"].(map[string]any)["wrong\nname"] = map[string]string{"metadata": "read"}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg, a := appJSON(t)
			if tc.edit != nil {
				tc.edit(cfg, a)
			}
			got, err := loadAppJSON(t, cfg)
			if (err == nil) != (tc.edit == nil) || err != nil && len(got.methods()) != 0 {
				t.Fatalf("unexpected config validity or exposed methods: %v", err)
			}
		})
	}
	for _, tc := range []struct {
		name, level string
		valid       bool
	}{
		{"pull_request", "write", false}, {"contents", "admin", false}, {"workflows", "read", false},
		{"members", "read", false}, {"metadata", "", false}, {"metadata", "write", false},
		{"repository_projects", "admin", true}, {"workflows", "write", true}, {"issue_fields", "read", true},
	} {
		t.Run(tc.name+":"+tc.level, func(t *testing.T) {
			cfg, a := appJSON(t)
			p := a["permissionSets"].(map[string]any)["default"].(map[string]any)
			if tc.level == "" {
				delete(p, tc.name)
			} else {
				p[tc.name] = tc.level
			}
			if _, err := loadAppJSON(t, cfg); (err == nil) != tc.valid {
				t.Fatalf("unexpected permission result: %v", err)
			}
		})
	}
}

func TestGitHubAppKeyCredentialCannotBeShared(t *testing.T) {
	for _, route := range []string{"personal", "named", "upstream", "bitbucket-read", "bitbucket-git", "personal-signer", "named-signer", "bitbucket-signer", "other-app"} {
		t.Run(route, func(t *testing.T) {
			c, a := appJSON(t)
			fields := c["stores"].(map[string]any)["keeper"].(map[string]any)["isles"].(map[string]any)["work"].(map[string]any)["fields"].(map[string]any)
			fields["daily"] = "Other value"
			named := map[string]any{"credential": "daily", "login": "owner"}
			bb := map[string]any{"credential": "daily", "repositories": []string{"ws/repo"}}
			switch route {
			case "personal":
				c["githubIdentity"] = map[string]any{"credential": appFixtureKey, "login": "owner"}
			case "named":
				named["credential"] = appFixtureKey
				c["githubIdentities"] = map[string]any{"work": named}
			case "upstream":
				c["githubIdentity"] = map[string]any{"credential": "daily", "login": "owner"}
				c["githubUpstream"] = map[string]any{"credential": appFixtureKey}
			case "bitbucket-read":
				c["bitbucketRead"] = map[string]any{"credential": appFixtureKey, "repository": "ws/repo", "email": "owner@example.org"}
			case "bitbucket-git":
				bb["credential"] = appFixtureKey
				c["bitbucketGit"] = bb
			case "personal-signer":
				c["gitSigningCredential"] = appFixtureKey
			case "named-signer":
				named["signingCredential"], named["signingKey"] = appFixtureKey, "~/work"
				c["githubIdentities"] = map[string]any{"work": named}
			case "bitbucket-signer":
				bb["signingCredential"], bb["signingKey"] = appFixtureKey, "~/work"
				c["bitbucketGit"] = bb
			case "other-app":
				other := map[string]any{}
				for k, v := range a {
					other[k] = v
				}
				other["repositories"] = []string{"EXAMPLE-ORG/other"}
				c["githubApps"].(map[string]any)["other"] = other
			}
			if _, err := loadAppJSON(t, c); err == nil || err.Error() != "a credential name cannot be shared between these routes or signing roles" {
				t.Fatalf("shared key was not specifically rejected: %v", err)
			}
		})
	}
}

func fixtureAppConfig(t *testing.T) config {
	t.Helper()
	cfg, err := loadConfig(appFixturePath, storeTypes)
	if err != nil {
		t.Fatal(err)
	}
	cfg.Tools = map[string]string{"gh": "/usr/bin/true", "bkt": "/usr/bin/true"}
	return cfg.config
}

func appNow() time.Time { return time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC) }

func appUnlock() request { return selectUnlock(appFixtureIsle, "local", "") }

func appFixtureBroker(t *testing.T, c *config, value *string, now func() time.Time) *broker {
	t.Helper()
	b := &broker{now: now, loadStores: func() (storeConfig, error) {
		return fixtureIsles(*c, map[string]stubStore{appFixtureIsle: localStub(map[string]string{appFixtureKey: *value, "daily": "fixture-daily"})}), nil
	}}
	t.Cleanup(func() {
		b.handle(t.Context(), request{Action: "lock"})
		b.appWork.Wait()
	})
	return b
}

func TestGitHubAppKeyValidationKeepsEarlierLease(t *testing.T) {
	key := fixtureRSA(t, 2048)
	pkcs8, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	ec, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	ec8, err := x509.MarshalPKCS8PrivateKey(ec)
	if err != nil {
		t.Fatal(err)
	}
	wrap := func(kind string, bytes []byte) string {
		return string(pem.EncodeToMemory(&pem.Block{Type: kind, Bytes: bytes}))
	}
	c := fixtureAppConfig(t)
	now := appNow()
	value := fixturePEM(key)
	b := appFixtureBroker(t, &c, &value, func() time.Time { return now })
	for _, format := range []string{value, wrap("PRIVATE KEY", pkcs8)} {
		for _, candidate := range []string{strings.TrimSpace(format), format, "\n  \r\n" + format + "\n  "} {
			value = candidate
			unlockFixture(t, b, appUnlock())
		}
	}
	before := b.active[appFixtureIsle]
	now = now.Add(time.Minute)
	for _, candidate := range []string{
		wrap("RSA PUBLIC KEY", x509.MarshalPKCS1PublicKey(&key.PublicKey)), wrap("ENCRYPTED PRIVATE KEY", pkcs8),
		wrap("OPENSSH PRIVATE KEY", []byte("fixture")), wrap("PRIVATE KEY", ec8),
		fixturePEM(fixtureRSA(t, 1024)), fixturePEM(key) + "following text", fixturePEM(key) + fixturePEM(key),
	} {
		value = candidate
		got := b.handle(t.Context(), appUnlock())
		if got.Code != 69 || got.Error != appKeyFailure || !got.UnlockFailure || b.active[appFixtureIsle] != before {
			t.Fatal("invalid key did not preserve previous lease")
		}
	}
}

func writeAppAnswer(w http.ResponseWriter, now time.Time, token string, edit func(map[string]any)) {
	out := map[string]any{"token": token, "expires_at": now.Add(time.Hour), "repository_selection": "selected",
		"repositories": []map[string]string{{"full_name": strings.ToLower(appFixtureRepo)}},
		"permissions":  map[string]string{"contents": "read", "metadata": "read"}}
	if edit != nil {
		edit(out)
	}
	w.WriteHeader(201)
	_ = json.NewEncoder(w).Encode(out)
}

func TestGitHubAppMintRequestAndFixedErrors(t *testing.T) {
	key := fixtureRSA(t, 2048)
	now := appNow()
	for _, tc := range []struct {
		status      int
		issuer, msg string
	}{
		{201, "123456", ""}, {201, "client-fixture", ""}, {302, "123456", appMintFailed},
		{401, "123456", appJWTRejected}, {404, "123456", appInstallMissing},
		{403, "123456", appScopeRefused}, {422, "123456", appScopeRefused}, {500, "123456", appMintFailed},
	} {
		t.Run(fmt.Sprintf("%d-%s", tc.status, tc.issuer), func(t *testing.T) {
			cfg := fixtureAppConfig(t)
			a := cfg.GitHubApps["bot"]
			a.ClientID = ""
			if tc.issuer != "123456" {
				a.ClientID = tc.issuer
			}
			var requests atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests.Add(1)
				parts := strings.Split(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "), ".")
				if r.Method != "POST" || r.URL.Path != "/app/installations/7654321/access_tokens" || len(parts) != 3 ||
					r.Header.Get("X-GitHub-Api-Version") != "2026-03-10" {
					t.Error("incorrect mint route, API version, or auth")
					w.WriteHeader(500)
					return
				}
				header, _ := base64.RawURLEncoding.DecodeString(parts[0])
				claims, _ := base64.RawURLEncoding.DecodeString(parts[1])
				sig, _ := base64.RawURLEncoding.DecodeString(parts[2])
				digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
				var fields struct {
					Iss      string
					Iat, Exp int64
				}
				if string(header) != `{"alg":"RS256","typ":"JWT"}` || json.Unmarshal(claims, &fields) != nil ||
					fields.Iss != tc.issuer || fields.Iat != now.Add(-time.Minute).Unix() || fields.Exp != now.Add(9*time.Minute).Unix() ||
					rsa.VerifyPKCS1v15(&key.PublicKey, crypto.SHA256, digest[:], sig) != nil {
					t.Error("invalid JWT claims or signature")
				}
				var body struct {
					Repositories []string
					Permissions  map[string]string
				}
				if json.NewDecoder(r.Body).Decode(&body) != nil || strings.Join(body.Repositories, ",") != "REPO" ||
					body.Permissions["contents"] != "write" || body.Permissions["metadata"] != "read" || len(body.Permissions) != 3 {
					t.Error("mint payload did not bind requested repositories and permission set")
				}
				if tc.status == 201 {
					writeAppAnswer(w, now, "opaque-fixture-token", nil)
				} else {
					w.Header().Set("Location", "/do-not-follow")
					w.WriteHeader(tc.status)
					_, _ = io.WriteString(w, "provider text must not escape")
				}
			}))
			defer server.Close()
			token, got := (appAPI{base: server.URL}).mint(a, appDefault, key, func() time.Time { return now })
			if requests.Load() != 1 || got.Error != tc.msg || (got.Code == 0) != (tc.status == 201) ||
				(tc.status == 201 && token.value != "opaque-fixture-token") {
				t.Fatal("mint request count, credential, or failure was wrong")
			}
		})
	}
}

func TestGitHubAppRejectsAndRevokesEveryOutOfScopeAnswer(t *testing.T) {
	key := fixturePEM(fixtureRSA(t, 2048))
	now := appNow()
	for _, tc := range []struct {
		name string
		edit func(map[string]any)
	}{
		{"bounded", nil},
		{"extra permission", func(a map[string]any) { a["permissions"].(map[string]string)["administration"] = "read" }},
		{"higher permission", func(a map[string]any) { a["permissions"].(map[string]string)["metadata"] = "write" }},
		{"all repos", func(a map[string]any) { a["repository_selection"] = "all" }},
		{"foreign repo", func(a map[string]any) { a["repositories"] = []map[string]string{{"full_name": "FOREIGN/REPO"}} }},
		{"no repositories", func(a map[string]any) { delete(a, "repositories") }},
		{"too long", func(a map[string]any) { a["expires_at"] = now.Add(62 * time.Minute) }},
		{"past", func(a map[string]any) { a["expires_at"] = now.Add(-time.Second) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := fixtureAppConfig(t)
			var deleted atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == "DELETE" {
					deleted.Add(1)
					if r.URL.Path != "/installation/token" || r.Header.Get("Authorization") != "Bearer checked-fixture-token" {
						t.Error("revoked wrong token or path")
					}
					w.WriteHeader(204)
					return
				}
				writeAppAnswer(w, now, "checked-fixture-token", tc.edit)
			}))
			defer server.Close()
			b := appFixtureBroker(t, &c, &key, appNow)
			b.appAPI.base = server.URL
			unlockFixture(t, b, appUnlock())
			got := requestCLICredential(t, b, "github.com", appFixtureRepo, "gh")
			b.appWork.Wait()
			if tc.edit == nil {
				if got.Token != "checked-fixture-token" || got.Code != 0 || deleted.Load() != 0 {
					t.Fatal("bounded token not handed out")
				}
			} else if got.Code != 77 || got.Token != "" || deleted.Load() != 1 {
				t.Fatalf("out-of-scope token did not get one revocation and refusal: code %d, deletes %d", got.Code, deleted.Load())
			}
			b.handle(t.Context(), request{Action: "lock"})
			b.appWork.Wait()
		})
	}
}

func TestGitHubAppCacheAndLockLifecycle(t *testing.T) {
	c := fixtureAppConfig(t)
	key := fixturePEM(fixtureRSA(t, 2048))
	var ticks atomic.Int64
	now := func() time.Time { return appNow().Add(time.Duration(ticks.Load()) * time.Minute) }
	b := appFixtureBroker(t, &c, &key, now)
	var mints, deletes atomic.Int32
	revokeStarted := make(chan struct{}, 10)
	revokeReply := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "DELETE" {
			deletes.Add(1)
			revokeStarted <- struct{}{}
			<-revokeReply
			w.WriteHeader(500)
			return
		}
		writeAppAnswer(w, now(), fmt.Sprintf("fixture-token-%d", mints.Add(1)), nil)
	}))
	defer server.Close()
	var release sync.Once
	unblock := func() { release.Do(func() { close(revokeReply) }) }
	defer unblock()
	b.appAPI.base = server.URL
	unlockFixture(t, b, appUnlock())
	credential := func() cliCredentialReply { return requestCLICredential(t, b, "github.com", appFixtureRepo, "gh") }
	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if got := credential(); got.Token != "fixture-token-1" {
				t.Error("concurrent caller did not share mint")
			}
		}()
	}
	wg.Wait()
	ticks.Store(10)
	if credential().Token != "fixture-token-1" || mints.Load() != 1 {
		t.Fatal("cache not reused after ten minutes")
	}
	unlockFixture(t, b, appUnlock())
	if credential().Token != "fixture-token-1" {
		t.Fatal("unchanged renewal dropped cache")
	}
	ticks.Store(46)
	if credential().Token != "fixture-token-2" {
		t.Fatal("token with 14 minutes left was reused")
	}
	erase := func(token string) {
		w := httptest.NewRecorder()
		b.ServeHTTP(w, httptest.NewRequest("POST", "/git-credential?erase=1",
			strings.NewReader("protocol=https\nhost=github.com\npath="+appFixtureRepo+"\npassword="+token+"\n\n")))
	}
	erase("wrong")
	if credential().Token != "fixture-token-2" {
		t.Fatal("erase with wrong token dropped cache")
	}
	erase("fixture-token-2")
	if credential().Token != "fixture-token-3" {
		t.Fatal("matching erase did not drop cache")
	}
	ticks.Store(61) // the first retired token is now expired
	c = fixtureAppConfig(t)
	c.GitHubApps["bot"].Permissions[appDefault]["contents"] = "read"
	unlockFixture(t, b, appUnlock())
	if credential().Token != "fixture-token-4" {
		t.Fatal("changed default permissions did not invalidate cache")
	}
	b.mu.Lock()
	status, _ := b.appStatusLocked(b.routes, "bot")
	b.mu.Unlock()
	if status.State != "unlocked" || status.TokenUntil == nil || !status.TokenUntil.Equal(now().Add(time.Hour)) {
		t.Fatal("status omitted live expiry")
	}
	locked := make(chan reply, 1)
	go func() { locked <- b.handle(t.Context(), request{Action: "lock"}) }()
	select {
	case out := <-locked:
		if out.State != "locked" {
			t.Fatal("lock did not return locked")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("lock waited for provider")
	}
	unblock()
	b.appWork.Wait()
	if deletes.Load() != 3 || mints.Load() != 4 {
		t.Fatalf("expected three distinct, unexpired revocations and four mints, got %d and %d", deletes.Load(), mints.Load())
	}
	b.mu.Lock()
	status, got := b.appStatusLocked(b.routes, "bot")
	b.mu.Unlock()
	if got.Code != 75 || status.TokenUntil != nil || status.Failure == nil || !status.Failure.ValidUntil.After(now()) {
		t.Fatal("locked status omitted failed revocation or retained a cache entry")
	}
}

func TestGitHubAppLocatorChangeStopsCachedAndNewTokensUntilRenewal(t *testing.T) {
	const work = "keeper/work"
	path := filepath.Join(t.TempDir(), "config.json")
	configure := func(label string) {
		t.Helper()
		raw, err := os.ReadFile(appFixturePath)
		if err != nil {
			t.Fatal(err)
		}
		text := strings.Replace(string(raw), `"KEY_FIELD_LABEL"`, `"`+label+`"`, 1)
		text = strings.Replace(text, `"work": {`, `"other": {"record":"BBBBBBBBBBBBBBBBBBBBBB","fields":{"other":"Fixture other"}}, "work": {`, 1)
		text = strings.Replace(text, `"githubApps": {`, `"tools":{"gh":"/usr/bin/true"}, "githubApps": {`, 1)
		if err := os.WriteFile(path, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	old, next := fixtureRSA(t, 2048), fixtureRSA(t, 2048)
	b := &broker{now: appNow, loadStores: keeperFixture(path, func(_ context.Context, in keeperInput) (map[string]string, error) {
		result := make(map[string]string, len(in.Fields))
		for name, label := range in.Fields {
			switch label {
			case "Fixture old App key":
				result[name] = fixturePEM(old)
			case "Fixture new App key":
				result[name] = fixturePEM(next)
			default:
				result[name] = "fixture-other"
			}
		}
		return result, nil
	})}
	configure("Fixture old App key")
	oldJWT, _ := appJWT(fixtureAppConfig(t).GitHubApps["bot"], old, appNow())
	nextJWT, _ := appJWT(fixtureAppConfig(t).GitHubApps["bot"], next, appNow())
	var mints atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete {
			w.WriteHeader(204)
			return
		}
		mints.Add(1)
		switch r.Header.Get("Authorization") {
		case "Bearer " + oldJWT:
			writeAppAnswer(w, appNow(), "fixture-old-token", nil)
		case "Bearer " + nextJWT:
			writeAppAnswer(w, appNow(), "fixture-new-token", nil)
		default:
			t.Error("unexpected App identity")
			w.WriteHeader(401)
		}
	}))
	t.Cleanup(server.Close)
	t.Cleanup(func() { b.handle(t.Context(), request{Action: "lock"}); b.appWork.Wait() })
	b.appAPI.base = server.URL
	unlock := func(id string) {
		unlockFixture(t, b, request{Action: "unlock", Isle: id, Method: "commander"})
	}
	get := func() cliCredentialReply { return requestCLICredential(t, b, "github.com", appFixtureRepo, "gh") }
	unlock(work)
	if got := get(); got.Token != "fixture-old-token" {
		t.Fatalf("initial App mint failed: %d", got.Code)
	}
	configure("Fixture new App key")
	unlock("keeper/other")
	if got := get(); got.Code != 75 || got.Isle != work || got.Token != "" || mints.Load() != 1 {
		t.Fatalf("changed App binding reached provider or served a cached token: %d", got.Code)
	}
	unlock(work)
	if got := get(); got.Token != "fixture-new-token" || mints.Load() != 2 {
		t.Fatalf("renewal did not mint with the replacement App key: %d", got.Code)
	}
}
