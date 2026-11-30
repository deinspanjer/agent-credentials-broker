package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/deinspanjer/agent-credentials-broker/internal/keychain"
	"github.com/deinspanjer/agent-credentials-broker/internal/keychain/keychaintest"
)

func testKeychainConfig(t *testing.T, initial string, stub *keychaintest.Stub) (*broker, func(string)) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.json")
	write := func(config string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(config), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(initial)
	input, err := newInputOpener()
	if err != nil {
		t.Fatal(err)
	}
	constructors := maps.Clone(storeTypes)
	constructors["keychain"] = func(name string, raw json.RawMessage) (isle, error) {
		created, err := storeTypes["keychain"](name, raw)
		if err != nil {
			return nil, err
		}
		s := created.(keychainIsle)
		s.keychain = stub
		return s, nil
	}
	b := &broker{now: time.Now, input: input, loadStores: func() (storeConfig, error) { return loadConfig(path, constructors) }}
	t.Cleanup(func() { b.handle(context.Background(), request{Action: "lock"}) })
	return b, write
}

func assertKeychainInputsCleared(t *testing.T, stub *keychaintest.Stub) {
	t.Helper()
	for _, input := range stub.Inputs {
		if !bytes.Equal(input, make([]byte, len(input))) {
			t.Fatal("password bytes survived the operation")
		}
	}
}

func TestKeychainFailureText(t *testing.T) {
	for _, tc := range []struct {
		name      string
		status    keychain.Status
		presence  bool
		inSession bool
		want      string
	}{
		{"wrong password", keychain.AuthFailed, false, true, "The password did not open this isle."},
		{"missing item", keychain.NotFound, false, true, "An item in this isle is missing or empty. Run agent-credentials-broker keychain-check."},
		{"user cancelled", keychain.Canceled, true, true, "Touch ID was cancelled."},
		{"LA authentication failed", keychain.AuthFailed, true, true, "Touch ID was cancelled."},
		{"LA not interactive in session", keychain.NotInteractive, true, true, "Touch ID was cancelled."},
		{"missing presence item", keychain.NotFound, true, true, "Touch ID is not set up for this isle. Run agent-credentials-broker keychain-touchid."},
		{"unsigned", keychain.NoEntitlement, false, true, "The Keychain store needs the signed build."},
		{"no session for interaction", keychain.NotInteractive, true, false, "The Keychain store needs a logged-in user session."},
		{"no session for read", keychain.Unavailable, false, false, "The Keychain store needs a logged-in user session."},
		{"unavailable in session", keychain.Unavailable, false, true, "The Keychain store could not read this isle."},
		{"unmapped", keychain.Status(-99999), false, true, "The Keychain store could not read this isle."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := keychainFailure(keychain.Classify(tc.status, tc.inSession), tc.presence).Error()
			if got != tc.want || strings.ContainsAny(got, "0123456789") {
				t.Fatalf("unexpected failure text: %q", got)
			}
		})
	}
}

func TestKeychainExactNamesAndFailedRenewal(t *testing.T) {
	const (
		config = `{"stores":{"keychain":{"isles":{
			"personal":{"fields":{"first":"EXACT ITEM","second":"Other"},"leaseHours":2},
			"work":{"fields":{"third":"EXACT ITEM"},"leaseHours":3}
		}}}}`
		personal = "keychain/personal"
		work     = "keychain/work"
		password = "fixture-personal-password"
		workPass = "fixture-work-password"
	)
	first := keychain.Item{Service: "agent-credentials-broker/personal", Account: "EXACT ITEM"}
	second := keychain.Item{Service: first.Service, Account: "Other"}
	stub := &keychaintest.Stub{Items: map[keychain.Item]keychaintest.Entry{
		first: {Password: password, Value: "fixture-personal-value"}, second: {Password: password, Value: "fixture-other-value"},
		{Service: "agent-credentials-broker/work", Account: "EXACT ITEM"}: {Password: workPass, Value: "fixture-work-value"},
	}}
	b, write := testKeychainConfig(t, config, stub)
	now := time.Now()
	b.now = func() time.Time { return now }
	unlock := func(id, password string) reply {
		return b.handle(t.Context(), selectUnlock(id, "password", sealFixture(t, b, []byte(password))))
	}
	if got := unlock(personal, password); got.Code != 0 {
		t.Fatal(got)
	}
	if got := unlock(work, workPass); got.Code != 0 {
		t.Fatal(got)
	}
	status := func() reply { return b.handle(t.Context(), request{Action: "status"}) }
	wantIsles := []isleStatus{{personal, now.Add(2 * time.Hour).UTC().Format(time.RFC3339)},
		{work, now.Add(3 * time.Hour).UTC().Format(time.RFC3339)}}
	wantValues := map[string]string{"first": "fixture-personal-value", "second": "fixture-other-value", "third": "fixture-work-value"}
	checkLeases := func() {
		t.Helper()
		if got := status(); !slices.Equal(got.Isles, wantIsles) {
			t.Fatal("unexpected isle deadlines", got.Isles)
		}
		for name, want := range wantValues {
			if _, got := b.credential(name); got != want {
				t.Fatalf("unexpected value for %s", name)
			}
		}
	}
	checkLeases()
	// Change the first item so that publishing a partial renewal is observable.
	stub.Items[first] = keychaintest.Entry{Password: password, Value: "fixture-uncommitted-value"}
	now = now.Add(time.Minute)
	const missing = "An item in this isle is missing or empty. Run agent-credentials-broker keychain-check."
	for _, tc := range []struct {
		name, config, input, want string
		store                     *keychaintest.Entry
	}{
		{"case differs", strings.Replace(config, `"Other"`, `"other"`, 1), password, missing, &keychaintest.Entry{Password: password, Value: "fixture-other-value"}},
		{"space differs", strings.Replace(config, `"Other"`, `"Other "`, 1), password, missing, &keychaintest.Entry{Password: password, Value: "fixture-other-value"}},
		{"item missing", config, password, missing, nil},
		{"item empty", config, password, missing, &keychaintest.Entry{Password: password, Value: ""}},
		{"wrong password", config, "wrong", "The password did not open this isle.", &keychaintest.Entry{Password: password, Value: "fixture-other-value"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			write(tc.config)
			if tc.store == nil {
				delete(stub.Items, second)
			} else {
				stub.Items[second] = *tc.store
			}
			if got := unlock(personal, tc.input); got.Code != 69 || got.Error != tc.want || !got.UnlockFailure {
				t.Fatalf("unexpected failed renewal: %+v", got)
			}
			checkLeases()
			assertKeychainInputsCleared(t, stub)
		})
	}
}

func TestKeychainPasswordValidationBeforeRead(t *testing.T) {
	stub := &keychaintest.Stub{Items: map[keychain.Item]keychaintest.Entry{
		{Service: "agent-credentials-broker/default", Account: "ITEM"}: {Password: strings.Repeat("é", 95), Value: "fixture"},
	}}
	b, _ := testKeychainConfig(t, `{"stores":{"keychain":{"isles":{"default":{"fields":{"token":"ITEM"}}}}}}`, stub)
	cfg, err := b.loadStores()
	if err != nil {
		t.Fatal(err)
	}
	s := cfg.isles["keychain/default"].isle
	// An RSA envelope cannot hold 191 bytes. Exercise the store boundary directly.
	for _, input := range [][]byte{nil, []byte(strings.Repeat("é", 95) + "x"), {0xff}} {
		if _, err := s.load(t.Context(), "password", input, toolPaths{}); err == nil || len(stub.Calls) != 0 {
			t.Fatal("invalid password reached the keychain")
		}
	}
	if got, err := s.load(t.Context(), "password", []byte(strings.Repeat("é", 95)), toolPaths{}); err != nil || got["token"] != "fixture" {
		t.Fatal("a 190-byte UTF-8 password was refused")
	}
	assertKeychainInputsCleared(t, stub)
}

func TestKeychainTouchIDUnlock(t *testing.T) {
	const password = "fixture-password"
	stub := &keychaintest.Stub{Items: map[keychain.Item]keychaintest.Entry{
		{Service: "agent-credentials-broker.touchid", Account: "default"}:   {Value: password},
		{Service: "agent-credentials-broker/default", Account: "ITEM NAME"}: {Password: password, Value: "fixture-value"},
		{Service: "agent-credentials-broker/other", Account: "ITEM NAME"}:   {Password: "other-password", Value: "other-value"},
	}}
	b, _ := testKeychainConfig(t, `{"stores":{"keychain":{"isles":{
		"default":{"fields":{"token":"ITEM NAME"},"touchID":true},
		"other":{"fields":{"other-token":"ITEM NAME"}}
	}}}}`, stub)
	status := b.handle(t.Context(), request{Action: "status"})
	want := []isleMethod{
		{"keychain/default", unlockMethod{ID: "touchid", Label: "Touch ID", Failure: keychain.ReadFailed}},
		{"keychain/default", unlockMethod{ID: "password", Label: "Keychain password", Input: true, Prompt: "Isle password", Failure: keychain.ReadFailed}},
		{"keychain/other", unlockMethod{ID: "password", Label: "Keychain password", Input: true, Prompt: "Isle password", Failure: keychain.ReadFailed}},
	}
	if status.Methods == nil || !slices.Equal(*status.Methods, want) || len(stub.Calls) != 0 {
		t.Fatal("wrong unlock methods, or status accessed the keychain", status)
	}
	if got := b.handle(t.Context(), selectUnlock("keychain/other", "touchid", "")); got.Code == 0 || len(stub.Calls) != 0 {
		t.Fatal("Touch ID was available without opt-in")
	}
	if got := b.handle(t.Context(), selectUnlock("keychain/default", "touchid", "")); got.Code != 0 {
		t.Fatal(got)
	}
	if !slices.Equal(stub.Calls, []string{"presence agent-credentials-broker.touchid/default", "password", "read agent-credentials-broker/default/ITEM NAME", "close"}) {
		t.Fatal("Touch ID did not open the password-protected item", stub.Calls)
	}
	if _, got := b.credential("token"); got != "fixture-value" {
		t.Fatal("Touch ID did not load the item")
	}
	assertKeychainInputsCleared(t, stub)
	active := b.active["keychain/default"]
	payload, _ := json.Marshal(b.handle(t.Context(), request{Action: "status"}))
	if strings.Contains(fmt.Sprintf("%+v", *active), password) || bytes.Contains(payload, []byte(password)) || bytes.Contains(payload, []byte("fixture-value")) {
		t.Fatal("an unlock secret survived in the lease or the status reply")
	}
}

func TestSealedKeychainLease(t *testing.T) {
	for _, tc := range []struct{ name, input string }{
		{"surrounding whitespace", " \tfixture-secret-é\u00a0 "},
		{"only whitespace", " \t\u00a0 "},
		{"empty input", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stub := &keychaintest.Stub{Items: map[keychain.Item]keychaintest.Entry{
				{Service: "agent-credentials-broker/default", Account: "ITEM"}: {Password: tc.input, Value: "fixture-value"},
			}}
			b, _ := testKeychainConfig(t, `{"stores":{"keychain":{"isles":{"default":{"fields":{"token":"ITEM"}}}}}}`, stub)
			fixture, err := json.Marshal(map[string]any{
				"state":     b.handle(t.Context(), request{Action: "status"}),
				"publicKey": b.handle(t.Context(), request{Action: "input-key"}).PublicKey,
				"input":     tc.input,
			})
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, "node", "testdata/submit-work-status.mjs")
			cmd.Stdin = bytes.NewReader(fixture)
			output, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("Work Status fixture failed: %v\n%s", err, output)
			}
			var unlock *request
			if err := json.Unmarshal(output, &unlock); err != nil {
				t.Fatal("invalid panel output", err)
			}
			if tc.input == "" {
				if unlock != nil {
					t.Fatal("empty input submitted an unlock")
				}
				return
			}
			if unlock == nil {
				t.Fatal("Work Status did not submit an unlock")
			}
			unlock.Action = "unlock"
			if got := b.handle(t.Context(), *unlock); got.Code != 0 {
				t.Fatalf("Keychain did not receive the exact decrypted password: %+v", got)
			}
			got := b.handle(t.Context(), request{Action: "status"})
			if got.State != "unlocked" || len(got.Isles) != 1 || got.Isles[0].Isle != "keychain/default" {
				t.Fatalf("status did not list the Keychain isle: %+v", got)
			}
			assertKeychainInputsCleared(t, stub)
		})
	}
}
