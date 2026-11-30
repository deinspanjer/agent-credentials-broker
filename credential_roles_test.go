package main

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	brokerconfig "github.com/deinspanjer/agent-credentials-broker/internal/config"
)

func TestSetupExampleWithConfiguredLogin(t *testing.T) {
	raw, err := os.ReadFile("config.example.json")
	if err != nil {
		t.Fatal(err)
	}
	var edited map[string]any
	if err := json.Unmarshal(raw, &edited); err != nil {
		t.Fatal(err)
	}
	routes := edited["githubIdentities"].(map[string]any)
	id := routes["your-login"].(map[string]any)
	delete(routes, "your-login")
	routes["fixture-login"] = id
	id["login"] = "fixture-login"
	id["gitCredentialRepositories"] = []string{"fixture-login/repo"}
	path := writeWorkConfig(t, func(c map[string]any) {
		clear(c)
		for k, v := range edited {
			c[k] = v
		}
	})
	var stdout, stderr bytes.Buffer
	if code := runConfigCheck(path, &stdout, &stderr); code != 0 {
		t.Fatalf("setup example exits %d: %s", code, &stderr)
	}
}

func keeperCustom(label string) map[string]any { return map[string]any{"custom": label} }

func TestConfigRejectsIncompatibleCredentialRoles(t *testing.T) {
	const diagnostic = "a credential name cannot be shared between these routes or signing roles"
	const (
		upstream    = "githubIdentities.owner.upstreamCredential"
		upstreamTwo = "githubIdentities.work.upstreamCredential"
		personal    = "githubIdentities.owner.credential"
		named       = "githubIdentities.work.credential"
		bbGit       = "bitbucketGit.credential"
		bbRead      = "bitbucketRead.credential"
		ownSign     = "githubIdentities.owner.signingCredential"
		ghSign      = "githubIdentities.work.signingCredential"
		bbSign      = "bitbucketGit.signingCredential"
		app         = "githubApps.one.credential"
		appTwo      = "githubApps.two.credential"
	)
	configPath := func(t *testing.T, shared, destination, store string) string {
		return writeWorkConfig(t, func(c map[string]any) {
			stores := c["stores"].(map[string]any)
			isles := stores["keeper"].(map[string]any)["isles"].(map[string]any)
			work := isles["work"].(map[string]any)
			fields := work["fields"].(map[string]any)
			for name, value := range isles["personal"].(map[string]any)["fields"].(map[string]any) {
				fields[name] = value
			}
			delete(isles, "personal")
			for _, name := range []string{"upstream", "upstream-work", "app-one", "app-two", "bb-read"} {
				fields[name] = keeperCustom("Fixture " + name)
			}
			routes := c["githubIdentities"].(map[string]any)
			routes["owner"].(map[string]any)["upstreamCredential"] = "upstream"
			routes["work"].(map[string]any)["upstreamCredential"] = "upstream-work"
			c["bitbucketRead"] = map[string]any{
				"credential": "bb-read", "email": "work@example.org", "repository": "WORKSPACE/repo",
			}
			appRoute := func(cred string) map[string]any {
				return map[string]any{"credential": cred, "appId": 123, "installationId": 456,
					"repositories":   []string{"app-org/" + cred},
					"permissionSets": map[string]any{"default": map[string]string{"metadata": "read"}},
					"commitIdentity": map[string]string{"name": "Fixture Bot", "email": "bot@example.org"}}
			}
			c["githubApps"] = map[string]any{"one": appRoute("app-one"), "two": appRoute("app-two")}
			if destination != "" {
				fields["bitbucket.signing"] = keeperCustom("Fixture Bitbucket signing passphrase")
				bitbucket := c["bitbucketGit"].(map[string]any)
				bitbucket["signingCredential"] = "bitbucket.signing"
				bitbucket["signingKey"] = "~/.ssh/fixture-other-work"
			}
			locate := func(path string) (map[string]any, string) {
				parts := strings.Split(path, ".")
				parent := c
				for _, part := range parts[:len(parts)-1] {
					parent = parent[part].(map[string]any)
				}
				return parent, parts[len(parts)-1]
			}
			if destination != "" {
				from, name := locate(shared)
				to, key := locate(destination)
				if store == "" {
					to[key] = from[name]
				} else {
					targetName := to[key].(string)
					if targetName == from[name] {
						targetName = "fixture-alias"
						to[key] = targetName
					}
					fields[targetName] = fields[from[name].(string)]
				}
			}
			switch store {
			case "keychain":
				for name, value := range fields {
					fields[name] = value.(map[string]any)["custom"]
				}
				c["stores"] = map[string]any{store: map[string]any{"isles": map[string]any{"work": map[string]any{"fields": fields}}}}
			case "onepassword":
				for name, value := range fields {
					fields[name] = "op://Fixture Vault/Fixture Item/" + value.(map[string]any)["custom"].(string)
				}
				c["stores"] = map[string]any{store: map[string]any{"isles": map[string]any{"work": map[string]any{"account": "Fixture", "fields": fields}}}}
			case "keeper-share":
				delete(work, "record")
			}
		})
	}
	t.Run("one signer can serve several routes", func(t *testing.T) {
		var out, errOut bytes.Buffer
		if code := runConfigCheck(configPath(t, "", "", ""), &out, &errOut); code != 0 {
			t.Fatalf("valid configuration rejected: %d %s", code, &errOut)
		}
		// Two GitHub routes that name the same pair share one signer too.
		path := writeWorkConfig(t, func(c map[string]any) {
			routes := c["githubIdentities"].(map[string]any)
			owner, work := routes["owner"].(map[string]any), routes["work"].(map[string]any)
			owner["signingCredential"], owner["signingKey"] = work["signingCredential"], work["signingKey"]
		})
		if code := runConfigCheck(path, &out, &errOut); code != 0 {
			t.Fatalf("shared signing pair rejected: %d %s", code, &errOut)
		}
	})
	for protected, incompatible := range map[string][]string{
		personal: {bbGit, bbRead, named},
		named:    {bbGit, bbRead},
		upstream: {personal, named, upstreamTwo, bbGit, bbRead, ownSign, ghSign, bbSign},
		ownSign:  {personal, named, bbGit, bbRead, ghSign, bbSign},
		ghSign:   {personal, named, bbGit, bbRead, bbSign},
		bbSign:   {personal, named, bbGit, bbRead},
		app:      {personal, named, bbGit, bbRead, upstream, ownSign, ghSign, bbSign, appTwo},
	} {
		for _, target := range incompatible {
			t.Run(protected+"+"+target, func(t *testing.T) {
				path := configPath(t, protected, target, "")
				want := diagnostic
				if (protected == ownSign || protected == ghSign) && (target == ghSign || target == bbSign) {
					want = "each signing key and credential must name only one signer"
				}
				var out, errOut bytes.Buffer
				code := runConfigCheck(path, &out, &errOut)
				first, reported := checkReports(errOut.String(), want)
				if code != 69 || out.Len() != 0 || !reported {
					t.Errorf("config-check exit %d, stderr %q, want diagnostic %q", code, &errOut, want)
				}
				now := time.Now()
				b := broker{now: func() time.Time { return now }, loadStores: func() (storeConfig, error) { return loadConfig(path, storeTypes) }}
				const isle = "keeper/work"
				b.activate(isle, map[string]string{"fixture": "retained"}, time.Hour, toolPaths{}, nil)
				t.Cleanup(func() { b.handle(t.Context(), request{Action: "lock"}) })
				state := b.handle(t.Context(), request{Action: "status"})
				if state.ConfigError != first || state.Methods == nil || len(*state.Methods) != 0 {
					t.Errorf("Work Status got diagnostic %q or did not offer zero methods", state.ConfigError)
				}
				if state.State != "unlocked" || state.Expires != now.Add(time.Hour).UTC().Format(time.RFC3339) ||
					b.active[isle].values["fixture"] != "retained" {
					t.Error("invalid configuration changed the existing lease")
				}
			})
			for _, kind := range []string{"keeper", "keeper-share", "keychain", "onepassword"} {
				t.Run(kind+"/"+protected+"+"+target, func(t *testing.T) {
					path := configPath(t, protected, target, kind)
					var out, errOut bytes.Buffer
					want := "a store locator cannot be shared between these routes or signing roles"
					code := runConfigCheck(path, &out, &errOut)
					first, reported := checkReports(errOut.String(), want)
					if code != 69 || out.Len() != 0 || !reported {
						t.Errorf("config-check exit %d, stderr %q, want %q", code, &errOut, want)
					}
					b := broker{now: time.Now, loadStores: func() (storeConfig, error) { return loadConfig(path, storeTypes) }}
					state := b.handle(t.Context(), request{Action: "status"})
					if state.ConfigError != first || state.Methods == nil || len(*state.Methods) != 0 {
						t.Errorf("Work Status got diagnostic %q or did not offer zero methods", state.ConfigError)
					}
				})
			}
		}
	}
}

func TestCredentialLocatorScopes(t *testing.T) {
	const (
		label = "Fixture Field"
		opRef = "op://Fixture Vault/Fixture Item/Fixture Field"
		uid   = "AAAAAAAAAAAAAAAAAAAAAA"
		other = "BBBBBBBBBBBBBBBBBBBBBB"
	)
	for _, tc := range []struct {
		name, store   string
		first, second map[string]any
		conflict      bool
	}{
		{"same Keeper record across isles", "keeper", map[string]any{"record": uid}, map[string]any{"record": uid}, true},
		{"different Keeper records", "keeper", map[string]any{"record": uid}, map[string]any{"record": other}, false},
		{"different Keeper share-only isles", "keeper", map[string]any{}, map[string]any{}, false},
		{"different Keychain isles", "keychain", map[string]any{}, map[string]any{}, false},
		{"same 1Password reference across isles", "onepassword", map[string]any{"account": "Fixture"}, map[string]any{"serviceAccount": true}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := writeWorkConfig(t, func(c map[string]any) {
				clear(c)
				field := label
				if tc.store == "onepassword" {
					field = opRef
				}
				var mapping any = field
				if tc.store == "keeper" {
					mapping = keeperCustom(field)
				}
				tc.first["fields"] = map[string]any{"daily": mapping}
				tc.second["fields"] = map[string]any{"upstream": mapping}
				c["stores"] = map[string]any{tc.store: map[string]any{"isles": map[string]any{
					"daily": tc.first, "upstream": tc.second,
				}}}
				c["githubIdentities"] = map[string]any{"fixture-login": map[string]any{
					"login": "fixture-login", "credential": "daily", "upstreamCredential": "upstream"}}
			})
			_, err := loadConfig(path, storeTypes)
			if tc.conflict && (err == nil || err.(brokerconfig.Failure).Rule != "locator-role-conflict") || !tc.conflict && err != nil {
				t.Fatalf("unexpected config validation: %v", err)
			}
		})
	}
}

func TestBitbucketReadAndGitCanShareACredential(t *testing.T) {
	for _, name := range []string{"work.bitbucket", "read-alias"} {
		t.Run(name, func(t *testing.T) {
			path := writeWorkConfig(t, func(c map[string]any) {
				isles := c["stores"].(map[string]any)["keeper"].(map[string]any)["isles"].(map[string]any)
				fields := isles["work"].(map[string]any)["fields"].(map[string]any)
				fields["read-alias"] = fields["work.bitbucket"]
				c["bitbucketRead"] = map[string]any{
					"credential": name, "email": "work@example.org", "repository": "WORKSPACE/repo", "format": "openchamber-basic",
				}
			})
			if _, err := loadConfig(path, storeTypes); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestGitHubRoutesForOneLoginCanShareACredential(t *testing.T) {
	for _, name := range []string{"github.daily", "daily-alias"} {
		t.Run(name, func(t *testing.T) {
			path := writeWorkConfig(t, func(c map[string]any) {
				personal := c["stores"].(map[string]any)["keeper"].(map[string]any)["isles"].(map[string]any)["personal"].(map[string]any)
				fields := personal["fields"].(map[string]any)
				fields["daily-alias"] = fields["github.daily"]
				work := c["githubIdentities"].(map[string]any)["work"].(map[string]any)
				work["credential"], work["login"] = name, "OWNER"
			})
			if _, err := loadConfig(path, storeTypes); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// checkReports returns the text of config-check's first line, and whether a
// line of the form RULE-ID PATH TEXT carries want as its text.
func checkReports(stderr, want string) (first string, reported bool) {
	for i, line := range strings.Split(strings.TrimSuffix(stderr, "\n"), "\n") {
		fields := strings.SplitN(line, " ", 3)
		if len(fields) != 3 {
			return "", false
		}
		if i == 0 {
			first = fields[2]
		}
		reported = reported || fields[2] == want
	}
	return first, reported
}
