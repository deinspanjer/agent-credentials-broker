package main

import (
	"bytes"
	"errors"
	"maps"
	"os"
	"strings"
	"testing"

	"github.com/deinspanjer/agent-credentials-broker/internal/keychain"
	"github.com/deinspanjer/agent-credentials-broker/internal/keychain/keychaintest"
)

type fakeSecretTerminal struct {
	answers []string
	prompts []string
}

func (t *fakeSecretTerminal) isTerminal() bool { return true }

func (t *fakeSecretTerminal) readSecret(prompt string) ([]byte, error) {
	t.prompts = append(t.prompts, prompt)
	if len(t.answers) == 0 {
		return nil, errors.New("unexpected prompt")
	}
	answer := t.answers[0]
	t.answers = t.answers[1:]
	return []byte(answer), nil
}

func TestKeychainCLINeedsTerminalBeforeCallingStore(t *testing.T) {
	pipe, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer pipe.Close()
	defer writer.Close()
	for _, args := range [][]string{
		{"keychain-set", "default", "ITEM"},
		{"keychain-check", "default"},
		{"keychain-delete", "default", "ITEM"},
		{"keychain-touchid", "default", "on"},
		{"keychain-touchid", "default", "off"},
	} {
		t.Run(args[0]+strings.Join(args[2:], ""), func(t *testing.T) {
			var out bytes.Buffer
			store := &keychaintest.Stub{}
			cli := keychainCLI{store: store, input: stdinTerminal{pipe, &out}, out: &out, errOut: &out,
				mapped: func(string) (map[string]string, error) { t.Fatal("read config from a pipe"); return nil, nil }}
			if code := cli.run(args); code != 64 || len(store.Calls) != 0 {
				t.Fatalf("pipe reached the store: code=%d calls=%v", code, store.Calls)
			}
		})
	}
}

func TestKeychainCLISetupKeepsOnePassword(t *testing.T) {
	const (
		password = "fixture-password"
		newValue = "fixture-new-value"
	)
	item := keychain.Item{Service: "agent-credentials-broker/default", Account: "EXAMPLE ITEM"}
	stored := keychain.Item{Service: item.Service, Account: "ALREADY THERE"}
	touch := keychain.Item{Service: "agent-credentials-broker.touchid", Account: "default"}
	others := keychain.Item{Service: "agent-credentials-broker.touchid", Account: "other"}
	for _, tc := range []struct {
		name   string
		args   []string
		input  []string
		exists bool
		code   int
	}{
		{"first mismatch", []string{"keychain-set", "default", item.Account}, []string{password, "mismatch"}, false, 64},
		{"first too long", []string{"keychain-set", "default", item.Account}, []string{strings.Repeat("é", 96)}, false, 64},
		{"wrong password to set", []string{"keychain-set", "default", item.Account}, []string{"fixture-wrong-password"}, true, 69},
		{"wrong password to enable touch", []string{"keychain-touchid", "default", "on"}, []string{"fixture-wrong-password"}, true, 69},
		{"first clears stale touch", []string{"keychain-set", "default", item.Account}, []string{password, password, newValue}, false, 0},
		{"more items share password", []string{"keychain-set", "default", item.Account}, []string{password, newValue}, true, 0},
		{"replace existing", []string{"keychain-set", "default", stored.Account}, []string{password, newValue}, true, 0},
		{"enable touch with checked password", []string{"keychain-touchid", "default", "on"}, []string{password}, true, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			items := map[keychain.Item]keychaintest.Entry{touch: {Value: "fixture-stale-password"}, others: {Value: "fixture-other-password"}}
			if tc.exists {
				items[stored] = keychaintest.Entry{Password: password, Value: "fixture-old-value"}
			}
			want := maps.Clone(items)
			if tc.code == 0 {
				if tc.args[0] == "keychain-touchid" {
					want[touch] = keychaintest.Entry{Value: password}
				} else {
					if !tc.exists {
						delete(want, touch)
					}
					want[keychain.Item{Service: item.Service, Account: tc.args[2]}] = keychaintest.Entry{Password: password, Value: newValue}
				}
			}
			stub := &keychaintest.Stub{Items: items}
			terminal := &fakeSecretTerminal{answers: tc.input}
			var out bytes.Buffer
			cli := keychainCLI{store: stub, input: terminal, out: &out, errOut: &out}
			if code := cli.run(tc.args); code != tc.code || !maps.Equal(items, want) || len(terminal.answers) != 0 {
				t.Fatalf("unexpected setup outcome: code=%d calls=%v prompts=%v", code, stub.Calls, terminal.prompts)
			}
			if tc.code == 69 && out.String() != "The password did not open this isle.\n" {
				t.Fatalf("wrong password gave an unexpected error: %q", out.String())
			}
			if tc.code != 0 {
				for _, call := range stub.Calls {
					if strings.HasPrefix(call, "add ") || strings.HasPrefix(call, "delete ") {
						t.Fatal("invalid setup attempted a Keychain write")
					}
				}
			}
			for _, secret := range tc.input {
				if strings.Contains(out.String(), secret) {
					t.Fatal("setup output contained a secret")
				}
			}
			assertKeychainInputsCleared(t, stub)
		})
	}
}

func TestKeychainCLIDeleteAndTouchOffNeedNoPassword(t *testing.T) {
	item := keychain.Item{Service: "agent-credentials-broker/default", Account: "EXAMPLE ITEM"}
	touch := keychain.Item{Service: "agent-credentials-broker.touchid", Account: "default"}
	keep := keychain.Item{Service: "agent-credentials-broker/other", Account: "EXAMPLE ITEM"}
	store := &keychaintest.Stub{Items: map[keychain.Item]keychaintest.Entry{item: {Password: "fixture-password", Value: "fixture-value"}, touch: {Value: "fixture-password"}, keep: {Password: "fixture-other-password", Value: "fixture-other-value"}}}
	terminal := &fakeSecretTerminal{}
	var out bytes.Buffer
	cli := keychainCLI{store: store, input: terminal, out: &out, errOut: &out}
	for _, args := range [][]string{{"keychain-delete", "default", item.Account}, {"keychain-touchid", "default", "off"}} {
		if code := cli.run(args); code != 0 {
			t.Fatalf("delete returned %d", code)
		}
	}
	if len(terminal.prompts) != 0 || len(store.Items) != 1 || store.Items[keep].Value != "fixture-other-value" || out.Len() != 0 {
		t.Fatal("deletion prompted, wrote output, or changed the wrong item")
	}
}

func TestKeychainCLIFailedReplacementKeepsOldItem(t *testing.T) {
	item := keychain.Item{Service: keychain.Service("default"), Account: "FIXTURE ITEM"}
	old := keychaintest.Entry{Password: "fixture-password", Value: "fixture-old-value"}
	store := &keychaintest.Stub{
		Items: map[keychain.Item]keychaintest.Entry{item: old}, WriteStatus: keychain.BadResult,
	}
	var diag bytes.Buffer
	cli := keychainCLI{store: store, errOut: &diag, input: &fakeSecretTerminal{
		answers: []string{old.Password, "fixture-replacement"},
	}}
	if code := cli.run([]string{"keychain-set", "default", item.Account}); code != 69 || diag.String() != keychain.ReadFailed+"\n" {
		t.Fatalf("replacement exit %d, diagnostic %q", code, diag.String())
	}
	if got, exists := store.Items[item]; !exists || got != old {
		t.Fatal("rejected replacement did not preserve the old item and its access control")
	}
	assertKeychainInputsCleared(t, store)
}

func TestKeychainCLICheckReportsNamesNotValues(t *testing.T) {
	const password = "fixture-password"
	const itemValue = "fixture-item-value"
	stub := &keychaintest.Stub{Items: map[keychain.Item]keychaintest.Entry{
		{Service: "agent-credentials-broker/default", Account: "REAL ITEM"}: {Password: password, Value: itemValue},
		{Service: "agent-credentials-broker/default", Account: "EMPTY"}:     {Password: password, Value: ""},
	}}
	for _, tc := range []struct {
		name, password, out, err string
		explicit                 []string
		code                     int
	}{
		{"mapped reports credential names", password, "daily ok\nother missing\nsigning empty\n", "", nil, 69},
		{"explicit reports item names", password, "REAL ITEM ok\nMISSING missing\nEMPTY empty\n", "", []string{"REAL ITEM", "MISSING", "EMPTY"}, 69},
		{"every item ok", password, "REAL ITEM ok\n", "", []string{"REAL ITEM"}, 0},
		{"wrong password", "fixture-wrong", "", "The password did not open this isle.\n", []string{"REAL ITEM"}, 69},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out, errOut bytes.Buffer
			terminal := &fakeSecretTerminal{answers: []string{tc.password}}
			cli := keychainCLI{store: stub, input: terminal, out: &out, errOut: &errOut, mapped: func(isle string) (map[string]string, error) {
				if isle != "default" || tc.explicit != nil {
					t.Fatal("config read for the wrong isle or for explicit names")
				}
				return map[string]string{"daily": "REAL ITEM", "other": "MISSING", "signing": "EMPTY"}, nil
			}}
			code := cli.run(append([]string{"keychain-check", "default"}, tc.explicit...))
			if code != tc.code || out.String() != tc.out || errOut.String() != tc.err {
				t.Fatalf("unexpected status or output (code %d)", code)
			}
			assertKeychainInputsCleared(t, stub)
		})
	}
}
