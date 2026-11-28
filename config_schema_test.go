package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

func TestPublishedConfigurationExamples(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	cmd := exec.CommandContext(t.Context(), exe, "config-schema")
	cmd.Env = []string{"GOTEST_BROKER_COMMAND_HOME=" + home, "GORACE=atexit_sleep_ms=0"}
	out, err := cmd.Output()
	if err != nil || !json.Valid(out) {
		t.Fatalf("config-schema did not print a document and exit 0: %v", err)
	}
	if entries, err := os.ReadDir(home); err != nil || len(entries) != 0 {
		t.Fatalf("config-schema touched the offline fixture home: %v %v", entries, err)
	}
	schema, err := defaultBrokerSchema()
	if err != nil {
		t.Fatal(err)
	}
	files, err := filepath.Glob("testdata/*/config.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range append(files, "config.example.json") {
		t.Run(path, func(t *testing.T) {
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if err := schema.validate(raw); err != nil {
				t.Fatal(err)
			}
			if _, err := loadConfig(path, storeTypes); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestRegisteredStoreFragmentIsComposed(t *testing.T) {
	types := maps.Clone(storeTypes)
	types["stub"] = storeType{newKeeperIsle, strings.Replace(keeperSchema, `"Keeper"`, `"Fixture store"`, 1)}
	schema, err := schemaFor(types)
	if err != nil {
		t.Fatal(err)
	}
	fragment := schema.schema.Properties["stores"].Properties["stub"]
	if fragment.Title != "Fixture store" {
		t.Fatal("published schema omitted the registered fragment")
	}
	const cfg = `{"stores":{"stub":{"isles":{"a":{"fields":{"daily":"Fixture"}}}}}}`
	if err := schema.validate([]byte(cfg)); err != nil {
		t.Fatal(err)
	}
	if err := schema.validate([]byte(strings.Replace(cfg, `"stub"`, `"keepass"`, 1))); err != configDiagnostic("unsupported-store") {
		t.Fatalf("planned store validation: %v", err)
	}
}

func TestCanonicalPermissionSetNames(t *testing.T) {
	cfg, app := appJSON(t)
	sets := app["permissionSets"].(map[string]any)
	sets["Default"] = map[string]string{"metadata": "read", "issues": "write"}
	if _, err := loadAppJSON(t, cfg); err != nil {
		t.Fatalf("canonical named set was mistaken for a fixed setting: %v", err)
	}
	delete(sets, "default")
	if _, err := loadAppJSON(t, cfg); err != configDiagnostic("setting-case") {
		t.Fatalf("a case variant must not replace the fixed default set: %v", err)
	}
}

func TestConfigurationRuleIdentifiers(t *testing.T) {
	const keep = `{"keeper":{"isles":{"work":{"fields":{"daily":"Fixture","other":"Other","sign":"Signer"}}}}}`
	const ident = `"githubIdentity":{"login":"owner","credential":"daily"}`
	const app = `{"appId":1,"installationId":1,"credential":"other","repositories":["org/repo"],"permissionSets":{"default":{"metadata":"read"}},"commitIdentity":{"name":"Bot","email":"bot@example.test"}}`
	cfg := func(extra string) string { return `{"stores":` + keep + `,` + extra + `}` }
	keeper := func(settings string) string { return `{"stores":{"keeper":{"isles":{"work":` + settings + `}}}}` }
	keychain := func(settings string) string { return strings.Replace(keeper(settings), `"keeper"`, `"keychain"`, 1) }
	op := func(settings string) string { return strings.Replace(keeper(settings), `"keeper"`, `"onepassword"`, 1) }
	withApp := func(text string) string { return cfg(`"githubApps":{"fixture":` + text + `}`) }
	bbGit := `"bitbucketGit":{"credential":"other","repositories":["ws/repo"]}`
	named := `"githubIdentities":{"fixture":{"credential":"other","login":"org","gitCredentialRepositories":["org/repo"]}}`
	cases := map[configDiagnostic]string{
		"invalid-config":               `{}]`,
		"unknown-setting":              cfg(`"private-mark-key":"private-mark-value"`),
		"duplicate-key":                keeper(`{"fields":{"private-mark-key":"private-mark-value","\u0070rivate-mark-key":"private-mark-value"}}`),
		"setting-case":                 keeper(`{"FIELDS":{"private-mark-key":"private-mark-value"}}`),
		"config-open":                  "", // Leave the file absent.
		"stores-required":              `{}`,
		"stores-object":                `{"stores":[]}`,
		"unsupported-store":            `{"stores":{"keepass":{"isles":{"fixture":{}}}}}`,
		"store-settings":               keeper(`[]`),
		"isles-required":               `{"stores":{"keeper":{"isles":{}}}}`,
		"isle-name":                    strings.Replace(keeper(`{"fields":{"daily":"Fixture"}}`), `"work"`, `"a/b"`, 1),
		"mapping-duplicate":            `{"stores":{"keeper":{"isles":{"a":{"fields":{"daily":"A"}},"b":{"fields":{"daily":"B"}}}}}}`,
		"lease-hours":                  cfg(`"leaseHours":"private-mark-value"`),
		"keeper-mapping-required":      keeper(`{"fields":{}}`),
		"keeper-mapping":               keeper(`{"fields":{"daily":""}}`),
		"keychain-mapping-required":    keychain(`{"fields":{}}`),
		"keychain-mapping":             keychain(`{"fields":{"daily":"\u007f"}}`),
		"onepassword-account":          op(`{"account":"","fields":{"daily":"op://V/I/F"}}`),
		"onepassword-service-account":  op(`{"serviceAccount":0,"account":"Fixture","fields":{"daily":"op://V/I/F"}}`),
		"onepassword-method":           op(`{"serviceAccount":false,"fields":{"daily":"op://V/I/F"}}`),
		"onepassword-mapping-required": op(`{"serviceAccount":true,"fields":{}}`),
		"onepassword-mapping":          op(`{"serviceAccount":true,"fields":{"daily":"Fixture"}}`),
		"unknown-tool":                 cfg(`"tools":{"private-mark-key":"private-mark-value"}`),
		"gh-path":                      cfg(`"tools":{"gh":"private-mark-value"}`),
		"bkt-path":                     cfg(`"tools":{"bkt":"private-mark-value"}`),
		"keeper-path":                  cfg(`"tools":{"keeper":"private-mark-value"}`),
		"github-identity":              cfg(`"githubIdentity":{"login":"owner","credential":"missing"}`),
		"github-identities":            cfg(strings.Replace(named, `"other"`, `"missing"`, 1)),
		"github-personal-wildcard":     cfg(`"githubIdentity":{"login":"owner","credential":"daily","gitRepositories":["owner/*"]}`),
		"github-personal-grant":        cfg(`"githubIdentity":{"login":"owner","credential":"daily","gitRepositories":["org/repo"]}`),
		"github-named-grant":           cfg(strings.Replace(named, `"org/repo"`, `"different/repo"`, 1)),
		"github-identity-overlap":      cfg(strings.Replace(named, `}}`, `},"second":{"credential":"sign","login":"org","gitCredentialRepositories":["org/repo"]}}`, 1)),
		"github-gist-overlap":          cfg(`"githubIdentity":{"login":"owner","credential":"daily","gistGitCredential":true},"githubUpstream":{"credential":"other","gistGitCredential":true}`),
		"github-upstream":              cfg(`"githubUpstream":{"credential":"other"}`),
		"github-app":                   withApp(strings.Replace(app, `"appId":1`, `"appId":0`, 1)),
		"github-app-owner":             withApp(strings.Replace(app, `"org/repo"`, `"org/repo","another/repo"`, 1)),
		"github-app-set":               withApp(strings.Replace(app, `"metadata":"read"`, `"metadata":"write"`, 1)),
		"github-app-permission":        withApp(strings.Replace(app, `"metadata":"read"`, `"metadata":"read","private-mark-key":"private-mark-value"`, 1)),
		"github-app-overlap":           cfg(`"githubApps":{"one":` + app + `,"two":` + app + `}`),
		"github-app-identity-overlap":  cfg(`"githubApps":{"one":` + app + `},` + named),
		"bitbucket-read":               cfg(`"bitbucketRead":{"credential":"daily","email":"invalid","repository":"ws/one"}`),
		"bitbucket-git":                cfg(strings.Replace(bbGit, `"ws/repo"`, `""`, 1)),
		"personal-signing-credential":  cfg(`"gitSigningCredential":"missing"`),
		"personal-signing-path":        cfg(`"gitSigningKey":"relative"`),
		"work-signing":                 cfg(strings.Replace(bbGit, `}`, `,"signingKey":"~/fixture"}`, 1)),
		"signing-personal-conflict":    cfg(`"gitSigningCredential":"sign",` + strings.Replace(bbGit, `}`, `,"signingKey":"~/fixture","signingCredential":"sign"}`, 1)),
		"signing-pair-conflict":        cfg(strings.Replace(named, `}}`, `,"signingKey":"~/one","signingCredential":"sign"} }`, 1) + `,` + strings.Replace(bbGit, `"other"`, `"daily","signingKey":"~/two","signingCredential":"sign"`, 1)),
		"credential-role-conflict":     cfg(ident + `,"githubUpstream":{"credential":"daily"}`),
		"locator-role-conflict":        strings.Replace(cfg(ident+`,"githubUpstream":{"credential":"other"}`), `"other":"Other"`, `"other":"Fixture"`, 1),
		"account-home":                 cfg(bbGit),
	}
	rules := regexp.MustCompile(`^[a-z0-9-]+$`)
	seen := map[string]bool{}
	for id, text := range configDiagnostics {
		if !rules.MatchString(string(id)) || seen[text] {
			t.Fatalf("invalid or shared diagnostic: %s", id)
		}
		seen[text] = true
		input, ok := cases[id]
		if !ok {
			t.Fatalf("missing diagnostic fixture for %s", id)
		}
		t.Run(string(id), func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.json")
			if input != "" {
				if err := os.WriteFile(path, []byte(input), 0600); err != nil {
					t.Fatal(err)
				}
			}
			var out, stderr bytes.Buffer
			load := func() (storeConfig, error) { return loadConfig(path, storeTypes) }
			if id == "account-home" {
				load = func() (storeConfig, error) {
					valid, err := loadConfig(path, storeTypes)
					if err != nil {
						return storeConfig{}, err
					}
					return storeConfig{}, valid.validateRoutes(valid.byName, func() (*user.User, error) {
						return nil, errors.New("private-mark OS failure")
					})
				}
			}
			if code := reportConfigCheck(load, &out, &stderr); code != 69 || out.Len() != 0 ||
				stderr.String() != text+" ["+string(id)+"]\n" ||
				strings.Contains(stderr.String(), "private-mark") {
				t.Errorf("config-check = %d %q; want %s", code, &stderr, id)
			}
			b := &broker{loadStores: load, now: time.Now}
			got := b.handle(t.Context(), request{Action: "status"})
			if got.ConfigError != text || got.ConfigRule != string(id) || len(*got.Methods) != 0 {
				t.Errorf("status = %s [%s]; want %s", got.ConfigError, got.ConfigRule, id)
			}
		})
	}
}
