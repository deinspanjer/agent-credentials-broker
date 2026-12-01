package main

import (
	"bytes"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	brokerconfig "github.com/deinspanjer/agent-credentials-broker/internal/config"
)

func TestStoreConstructorsMatchRegisteredStoreTypes(t *testing.T) {
	if got, want := slices.Sorted(maps.Keys(storeTypes)), brokerconfig.StoreTypes(); !slices.Equal(got, want) {
		t.Fatalf("daemon constructors %v, registered store types %v", got, want)
	}
}

func TestConfigCheckAcceptsEveryFixture(t *testing.T) {
	paths, err := filepath.Glob("testdata/*/config.json")
	if err != nil || len(paths) == 0 {
		t.Fatal("no fixture configurations", err)
	}
	for _, path := range append(paths, "config.example.json") {
		var out, errOut bytes.Buffer
		if code := runConfigCheck(path, &out, &errOut); code != 0 || errOut.Len() != 0 {
			t.Fatalf("%s: config-check exit %d: %s", path, code, errOut.String())
		}
	}
}

func writeConfig(t *testing.T, data string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

const checkFixture = `{"stores":{"keeper":{"isles":{"work":{"record":"AAAAAAAAAAAAAAAAAAAAAA","fields":{"daily":{"custom":"Fixture"}}}}}},
	"githubIdentities":{"own":{"login":"fixture-user","credential":"daily"}}`

func TestConfigCheckOutput(t *testing.T) {
	for _, tc := range []struct {
		name, input, stdout string
		stderr              []string
		code                int
	}{
		{"an unrecognized setting holds private text", checkFixture + `,"EXAMPLE_KEY":"EXAMPLE-PRIVATE-TEXT"}`, "",
			[]string{"unknown-setting EXAMPLE_KEY config.json has an unknown setting"}, 69},
		{"two failures", strings.Replace(checkFixture, `"record"`, `"leaseHours":0,"record"`, 1) + `,"tools":{"gh":"gh"}}`, "",
			[]string{"lease-hours stores.keeper.isles.work.leaseHours leaseHours must be a whole number from 1 to 2562047",
				"tool-path tools.gh a tool path must be absolute"}, 69},
		{"a valid file", checkFixture + `}`, "config.json is valid\n", nil, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out, errOut bytes.Buffer
			code := runConfigCheck(writeConfig(t, tc.input), &out, &errOut)
			var stderr []string
			if errOut.Len() > 0 {
				stderr = strings.Split(strings.TrimSuffix(errOut.String(), "\n"), "\n")
			}
			if code != tc.code || out.String() != tc.stdout || !slices.Equal(stderr, tc.stderr) ||
				strings.Contains(errOut.String(), "EXAMPLE-PRIVATE-TEXT") {
				t.Fatalf("config-check exit %d, stdout %q, stderr %q", code, &out, &errOut)
			}
		})
	}
	var out, errOut bytes.Buffer
	if code := runConfigCheck(filepath.Join(t.TempDir(), "config.json"), &out, &errOut); code != 69 ||
		errOut.String() != "config-open . cannot open broker config.json\n" {
		t.Fatalf("missing file: exit %d, stderr %q", code, &errOut)
	}
}

// The daemon's load and the check accept the same files.
func TestLoadRefusesWholeNumbersWithAFractionOrExponent(t *testing.T) {
	const app = `"githubApps":{"bot":{"credential":"daily","appId":APP,"installationId":1,"repositories":["org/repo"],
		"permissionSets":{"default":{"metadata":"read"}},"commitIdentity":{"name":"Bot","email":"bot@example.test"}}}`
	for _, tc := range []struct{ input, rule string }{
		{strings.Replace(checkFixture, `"record"`, `"leaseHours":8.0,"record"`, 1) + `}`, "lease-hours"},
		{strings.Replace(checkFixture, `"record"`, `"leaseHours":8e0,"record"`, 1) + `}`, "lease-hours"},
		{strings.Replace(checkFixture, `"record"`, `"leaseHours":8.5,"record"`, 1) + `}`, "lease-hours"},
		{`{"stores":{"keeper":{"isles":{"work":{"fields":{"daily":{"custom":"Fixture"}}}}}},` + strings.Replace(app, "APP", "1e5", 1) + `}`, "github-app"},
	} {
		path := writeConfig(t, tc.input)
		_, err := loadConfig(path, storeTypes)
		failures, _ := configFailures(err)
		failure := failures[0]
		if err == nil || failure.Rule != tc.rule {
			t.Fatalf("load accepted or misreported %s: %v", tc.input, err)
		}
		b := broker{now: time.Now, loadStores: func() (storeConfig, error) { return loadConfig(path, storeTypes) }}
		got := b.handle(t.Context(), request{Action: "status"})
		if got.Methods == nil || len(*got.Methods) != 0 || firstConfigError(got) != failure.Text {
			t.Fatalf("the daemon offered an unlock method for %s", tc.input)
		}
	}
	path := writeConfig(t, `{"stores":{"keeper":{"isles":{"work":{"fields":{"daily":{"custom":"Fixture"}}}}}},`+strings.Replace(app, "APP", "100000", 1)+`}`)
	if cfg, err := loadConfig(path, storeTypes); err != nil || cfg.GitHubApps["bot"].AppID != 100000 {
		t.Fatalf("a plain integer was refused: %v", err)
	}
}

func TestStatusCarriesEveryConfigurationFailure(t *testing.T) {
	path := writeConfig(t, `{"stores":{},"leaseHours":0.5,"bitbucketRead":{"credential":"x"}}`)
	read := brokerconfig.Read(path)
	if len(read.Failures) != 2 {
		t.Fatalf("fixture should fail two rules, got %v", read.Failures)
	}
	b := broker{now: time.Now, loadStores: func() (storeConfig, error) { return loadConfig(path, storeTypes) }}
	got := b.handle(t.Context(), request{Action: "status"})
	if got.ConfigErrors == nil || !slices.Equal(*got.ConfigErrors, read.Failures) || got.ConfigMissing || len(*got.Methods) != 0 {
		t.Fatalf("status did not carry both failures in config-check order: %+v", got)
	}

	missing := filepath.Join(t.TempDir(), "config.json")
	b = broker{now: time.Now, loadStores: func() (storeConfig, error) { return loadConfig(missing, storeTypes) }}
	got = b.handle(t.Context(), request{Action: "status"})
	if !got.ConfigMissing || got.ConfigErrors == nil || len(*got.ConfigErrors) != 0 || len(*got.Methods) != 0 {
		t.Fatalf("status without config.json did not say so: %+v", got)
	}
	if r := b.handle(t.Context(), request{Action: "unlock", Isle: "keeper/work", Method: "commander"}); r.Code != 69 ||
		r.ConfigError != brokerconfig.OpenFailure().Text {
		t.Fatalf("unlock without config.json did not refuse with the open failure: %+v", r)
	}
}
