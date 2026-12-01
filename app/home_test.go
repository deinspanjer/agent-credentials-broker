package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestHomeReadsConfigurationThroughTheConfigurationPackage(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	home := Home{ConfigPath: path}
	if got := home.config(); got.Exists || got.Failures != nil || got.Isles != nil {
		t.Fatalf("no file: %+v", got)
	}
	if err := os.WriteFile(path, []byte(`{"stores":{},"leaseHours":0.5,"bitbucketRead":{"credential":"x"}}`), 0600); err != nil {
		t.Fatal(err)
	}
	if got := home.config(); !got.Exists || len(got.Failures) != 2 || got.Isles != nil {
		t.Fatalf("invalid file: %+v", got)
	}
	draft, err := firstConfig(StoreKeychain, "octo-dev", map[string]any{"fields": map[string]string{"github-octo-dev": "github-octo-dev"}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, draft, 0600); err != nil {
		t.Fatal(err)
	}
	if got := home.config(); !got.Exists || got.Failures != nil || !slices.Equal(got.Isles, []string{"keychain/agents"}) ||
		!slices.Equal(got.Logins, []string{"octo-dev"}) {
		t.Fatalf("valid file: %+v", got)
	}
}

func TestDaemonStatusCarriesMethodsAndEveryConfigurationFailure(t *testing.T) {
	stub := newStubDaemon(t)
	stub.reply = func(daemonRequest) any {
		return map[string]any{"state": "locked", "methods": []any{},
			"configErrors": []map[string]string{{"rule": "lease-hours", "path": "leaseHours", "text": "leaseHours must be a whole number from 1 to 2562047"}}}
	}
	got, err := Daemon{Dir: stub.dir}.Status()
	if err != nil || len(got.ConfigErrors) != 1 || got.ConfigErrors[0].Rule != "lease-hours" || got.Methods == nil {
		t.Fatalf("status %+v, %v", got, err)
	}
	stub.reply = func(daemonRequest) any {
		return map[string]any{"state": "locked", "configErrors": []map[string]string{{"rule": "x", "path": "", "text": "line\nfixture-secret"}}}
	}
	if _, err := (Daemon{Dir: stub.dir}).Status(); err != errBrokerReply {
		t.Fatalf("a failure that is not fixed text: %v", err)
	}
	encoded, _ := json.Marshal(got)
	if string(encoded) != `{"state":"locked","methods":[],"configErrors":[{"rule":"lease-hours","path":"leaseHours","text":"leaseHours must be a whole number from 1 to 2562047"}]}` {
		t.Fatalf("encoded %s", encoded)
	}
}
