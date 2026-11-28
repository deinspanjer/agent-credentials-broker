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
)

type stubKeychainItem struct{ password, value string }

type stubKeychain struct {
	items       map[keychainItem]stubKeychainItem
	calls       []string
	inputs      [][]byte // retain aliases to observe cleanup, not password copies
	writeStatus keychainStatus
}

type stubKeychainPassword struct {
	store *stubKeychain
	bytes []byte
}

func (s *stubKeychain) password(p []byte) (keychainPassword, keychainStatus) {
	s.calls = append(s.calls, "password")
	s.inputs = append(s.inputs, p)
	return stubKeychainPassword{s, p}, keychainOK
}

func (p stubKeychainPassword) read(item keychainItem) ([]byte, keychainStatus) {
	p.store.calls = append(p.store.calls, "read "+item.service+"/"+item.account)
	got, ok := p.store.items[item]
	if !ok {
		return nil, keychainNotFound
	}
	if !bytes.Equal(p.bytes, []byte(got.password)) {
		return nil, keychainNotInteractive
	}
	return []byte(got.value), keychainOK
}

func (p stubKeychainPassword) add(item keychainItem, value []byte) keychainStatus {
	return p.store.add(item, stubKeychainItem{string(p.bytes), string(value)})
}

func (p stubKeychainPassword) update(item keychainItem, value []byte) keychainStatus {
	p.store.calls = append(p.store.calls, "update "+item.service+"/"+item.account)
	if p.store.writeStatus != keychainOK {
		return p.store.writeStatus
	}
	old, exists := p.store.items[item]
	if !exists {
		return keychainNotFound
	}
	if old.password != string(p.bytes) {
		return keychainAuthFailed
	}
	old.value = string(value)
	p.store.items[item] = old
	return keychainOK
}

func (p stubKeychainPassword) close() { p.store.calls = append(p.store.calls, "close") }

func (s *stubKeychain) touchID(_ context.Context, item keychainItem) ([]byte, keychainStatus) {
	s.calls = append(s.calls, "presence "+item.service+"/"+item.account)
	got, ok := s.items[item]
	if !ok {
		return nil, keychainNotFound
	}
	return []byte(got.value), keychainOK
}

func (s *stubKeychain) addTouchID(item keychainItem, password []byte) keychainStatus {
	return s.add(item, stubKeychainItem{value: string(password)})
}

func (s *stubKeychain) add(item keychainItem, value stubKeychainItem) keychainStatus {
	s.calls = append(s.calls, "add "+item.service+"/"+item.account)
	if s.writeStatus != keychainOK {
		return s.writeStatus
	}
	if _, exists := s.items[item]; exists {
		return keychainStatus(-99999) // SecItemAdd cannot overwrite an item.
	}
	s.items[item] = value
	return keychainOK
}

func (s *stubKeychain) delete(item keychainItem) keychainStatus {
	s.calls = append(s.calls, "delete "+item.service+"/"+item.account)
	if _, ok := s.items[item]; !ok {
		return keychainNotFound
	}
	delete(s.items, item)
	return keychainOK
}

func (p stubKeychainPassword) list(service string) ([]string, keychainStatus) {
	p.store.calls = append(p.store.calls, "list "+service)
	var names []string
	for item, value := range p.store.items {
		if item.service == service {
			// The data protection keychain requires the application password
			// even when the match returns only attributes.
			if !bytes.Equal(p.bytes, []byte(value.password)) {
				return nil, keychainNotInteractive
			}
			names = append(names, item.account)
		}
	}
	return names, keychainOK
}

func testKeychainConfig(t *testing.T, initial string, stub *stubKeychain) (*broker, func(string)) {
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
	constructors["keychain"] = storeType{func(name string, raw json.RawMessage) (isle, error) {
		created, err := newKeychainIsle(name, raw)
		if err != nil {
			return nil, err
		}
		s := created.(keychainIsle)
		s.keychain = stub
		return s, nil
	}, keychainSchema}
	b := &broker{now: time.Now, input: input, loadStores: func() (storeConfig, error) { return loadConfig(path, constructors) }}
	t.Cleanup(func() { b.handle(context.Background(), request{Action: "lock"}) })
	return b, write
}

func assertKeychainInputsCleared(t *testing.T, stub *stubKeychain) {
	t.Helper()
	for _, input := range stub.inputs {
		if !bytes.Equal(input, make([]byte, len(input))) {
			t.Fatal("password bytes survived the operation")
		}
	}
}

func TestKeychainFailureText(t *testing.T) {
	for _, tc := range []struct {
		name      string
		status    keychainStatus
		presence  bool
		inSession bool
		want      string
	}{
		{"wrong password", keychainAuthFailed, false, true, "The password did not open this isle."},
		{"missing item", keychainNotFound, false, true, "An item in this isle is missing or empty. Run agent-credentials-broker keychain-check."},
		{"user cancelled", keychainCanceled, true, true, "Touch ID was cancelled."},
		{"LA authentication failed", keychainAuthFailed, true, true, "Touch ID was cancelled."},
		{"LA not interactive in session", keychainNotInteractive, true, true, "Touch ID was cancelled."},
		{"missing presence item", keychainNotFound, true, true, "Touch ID is not set up for this isle. Run agent-credentials-broker keychain-touchid."},
		{"unsigned", keychainNoEntitlement, false, true, "The Keychain store needs the signed build."},
		{"no session for interaction", keychainNotInteractive, true, false, "The Keychain store needs a logged-in user session."},
		{"no session for read", keychainUnavailable, false, false, "The Keychain store needs a logged-in user session."},
		{"unavailable in session", keychainUnavailable, false, true, "The Keychain store could not read this isle."},
		{"unmapped", keychainStatus(-99999), false, true, "The Keychain store could not read this isle."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := keychainFailure(classifyKeychainStatus(tc.status, tc.inSession), tc.presence).Error()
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
	first := keychainItem{"agent-credentials-broker/personal", "EXACT ITEM"}
	second := keychainItem{first.service, "Other"}
	stub := &stubKeychain{items: map[keychainItem]stubKeychainItem{
		first: {password, "fixture-personal-value"}, second: {password, "fixture-other-value"},
		{"agent-credentials-broker/work", "EXACT ITEM"}: {workPass, "fixture-work-value"},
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
	stub.items[first] = stubKeychainItem{password, "fixture-uncommitted-value"}
	now = now.Add(time.Minute)
	const missing = "An item in this isle is missing or empty. Run agent-credentials-broker keychain-check."
	for _, tc := range []struct {
		name, config, input, want string
		store                     *stubKeychainItem
	}{
		{"case differs", strings.Replace(config, `"Other"`, `"other"`, 1), password, missing, &stubKeychainItem{password, "fixture-other-value"}},
		{"space differs", strings.Replace(config, `"Other"`, `"Other "`, 1), password, missing, &stubKeychainItem{password, "fixture-other-value"}},
		{"item missing", config, password, missing, nil},
		{"item empty", config, password, missing, &stubKeychainItem{password, ""}},
		{"wrong password", config, "wrong", "The password did not open this isle.", &stubKeychainItem{password, "fixture-other-value"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			write(tc.config)
			if tc.store == nil {
				delete(stub.items, second)
			} else {
				stub.items[second] = *tc.store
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
	stub := &stubKeychain{items: map[keychainItem]stubKeychainItem{
		{"agent-credentials-broker/default", "ITEM"}: {strings.Repeat("é", 95), "fixture"},
	}}
	b, _ := testKeychainConfig(t, `{"stores":{"keychain":{"isles":{"default":{"fields":{"token":"ITEM"}}}}}}`, stub)
	cfg, err := b.loadStores()
	if err != nil {
		t.Fatal(err)
	}
	s := cfg.isles["keychain/default"].isle
	// An RSA envelope cannot hold 191 bytes. Exercise the store boundary directly.
	for _, input := range [][]byte{nil, []byte(strings.Repeat("é", 95) + "x"), {0xff}} {
		if _, err := s.load(t.Context(), "password", input, toolPaths{}); err == nil || len(stub.calls) != 0 {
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
	stub := &stubKeychain{items: map[keychainItem]stubKeychainItem{
		{"agent-credentials-broker.touchid", "default"}:   {value: password},
		{"agent-credentials-broker/default", "ITEM NAME"}: {password, "fixture-value"},
		{"agent-credentials-broker/other", "ITEM NAME"}:   {"other-password", "other-value"},
	}}
	b, _ := testKeychainConfig(t, `{"stores":{"keychain":{"isles":{
		"default":{"fields":{"token":"ITEM NAME"},"touchID":true},
		"other":{"fields":{"other-token":"ITEM NAME"}}
	}}}}`, stub)
	status := b.handle(t.Context(), request{Action: "status"})
	want := []isleMethod{
		{"keychain/default", unlockMethod{ID: "touchid", Label: "Touch ID", Failure: keychainReadFailed}},
		{"keychain/default", unlockMethod{ID: "password", Label: "Keychain password", Input: true, Prompt: "Isle password", Failure: keychainReadFailed}},
		{"keychain/other", unlockMethod{ID: "password", Label: "Keychain password", Input: true, Prompt: "Isle password", Failure: keychainReadFailed}},
	}
	if status.Methods == nil || !slices.Equal(*status.Methods, want) || len(stub.calls) != 0 {
		t.Fatal("wrong unlock methods, or status accessed the keychain", status)
	}
	if got := b.handle(t.Context(), selectUnlock("keychain/other", "touchid", "")); got.Code == 0 || len(stub.calls) != 0 {
		t.Fatal("Touch ID was available without opt-in")
	}
	if got := b.handle(t.Context(), selectUnlock("keychain/default", "touchid", "")); got.Code != 0 {
		t.Fatal(got)
	}
	if !slices.Equal(stub.calls, []string{"presence agent-credentials-broker.touchid/default", "password", "read agent-credentials-broker/default/ITEM NAME", "close"}) {
		t.Fatal("Touch ID did not open the password-protected item", stub.calls)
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
			stub := &stubKeychain{items: map[keychainItem]stubKeychainItem{
				{"agent-credentials-broker/default", "ITEM"}: {tc.input, "fixture-value"},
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
