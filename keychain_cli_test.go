package main

import (
	"bytes"
	"errors"
	"maps"
	"os"
	"strings"
	"testing"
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
			store := &stubKeychain{}
			cli := keychainCLI{store: store, input: stdinTerminal{pipe, &out}, out: &out, errOut: &out,
				mapped: func(string) (map[string]string, error) { t.Fatal("read config from a pipe"); return nil, nil }}
			if code := cli.run(args); code != 64 || len(store.calls) != 0 {
				t.Fatalf("pipe reached the store: code=%d calls=%v", code, store.calls)
			}
		})
	}
}

func TestKeychainCLISetupKeepsOnePassword(t *testing.T) {
	const (
		password = "fixture-password"
		newValue = "fixture-new-value"
	)
	item := keychainItem{"agent-credentials-broker/default", "EXAMPLE ITEM"}
	stored := keychainItem{item.service, "ALREADY THERE"}
	touch := keychainItem{"agent-credentials-broker.touchid", "default"}
	others := keychainItem{"agent-credentials-broker.touchid", "other"}
	for _, tc := range []struct {
		name   string
		args   []string
		input  []string
		exists bool
		code   int
	}{
		{"first mismatch", []string{"keychain-set", "default", item.account}, []string{password, "mismatch"}, false, 64},
		{"first too long", []string{"keychain-set", "default", item.account}, []string{strings.Repeat("é", 96)}, false, 64},
		{"wrong password to set", []string{"keychain-set", "default", item.account}, []string{"fixture-wrong-password"}, true, 69},
		{"wrong password to enable touch", []string{"keychain-touchid", "default", "on"}, []string{"fixture-wrong-password"}, true, 69},
		{"first clears stale touch", []string{"keychain-set", "default", item.account}, []string{password, password, newValue}, false, 0},
		{"more items share password", []string{"keychain-set", "default", item.account}, []string{password, newValue}, true, 0},
		{"replace existing", []string{"keychain-set", "default", stored.account}, []string{password, newValue}, true, 0},
		{"enable touch with checked password", []string{"keychain-touchid", "default", "on"}, []string{password}, true, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			items := map[keychainItem]stubKeychainItem{touch: {value: "fixture-stale-password"}, others: {value: "fixture-other-password"}}
			if tc.exists {
				items[stored] = stubKeychainItem{password, "fixture-old-value"}
			}
			want := maps.Clone(items)
			if tc.code == 0 {
				if tc.args[0] == "keychain-touchid" {
					want[touch] = stubKeychainItem{value: password}
				} else {
					if !tc.exists {
						delete(want, touch)
					}
					want[keychainItem{item.service, tc.args[2]}] = stubKeychainItem{password, newValue}
				}
			}
			stub := &stubKeychain{items: items}
			terminal := &fakeSecretTerminal{answers: tc.input}
			var out bytes.Buffer
			cli := keychainCLI{store: stub, input: terminal, out: &out, errOut: &out}
			if code := cli.run(tc.args); code != tc.code || !maps.Equal(items, want) || len(terminal.answers) != 0 {
				t.Fatalf("unexpected setup outcome: code=%d calls=%v prompts=%v", code, stub.calls, terminal.prompts)
			}
			if tc.code == 69 && out.String() != "The password did not open this isle.\n" {
				t.Fatalf("wrong password gave an unexpected error: %q", out.String())
			}
			if tc.code != 0 {
				for _, call := range stub.calls {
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
	item := keychainItem{"agent-credentials-broker/default", "EXAMPLE ITEM"}
	touch := keychainItem{"agent-credentials-broker.touchid", "default"}
	keep := keychainItem{"agent-credentials-broker/other", "EXAMPLE ITEM"}
	store := &stubKeychain{items: map[keychainItem]stubKeychainItem{item: {"fixture-password", "fixture-value"}, touch: {value: "fixture-password"}, keep: {"fixture-other-password", "fixture-other-value"}}}
	terminal := &fakeSecretTerminal{}
	var out bytes.Buffer
	cli := keychainCLI{store: store, input: terminal, out: &out, errOut: &out}
	for _, args := range [][]string{{"keychain-delete", "default", item.account}, {"keychain-touchid", "default", "off"}} {
		if code := cli.run(args); code != 0 {
			t.Fatalf("delete returned %d", code)
		}
	}
	if len(terminal.prompts) != 0 || len(store.items) != 1 || store.items[keep].value != "fixture-other-value" || out.Len() != 0 {
		t.Fatal("deletion prompted, wrote output, or changed the wrong item")
	}
}

func TestKeychainCLIFailedReplacementKeepsOldItem(t *testing.T) {
	item := keychainItem{keychainService("default"), "FIXTURE ITEM"}
	old := stubKeychainItem{"fixture-password", "fixture-old-value"}
	store := &stubKeychain{
		items: map[keychainItem]stubKeychainItem{item: old}, writeStatus: keychainBadResult,
	}
	var diag bytes.Buffer
	cli := keychainCLI{store: store, errOut: &diag, input: &fakeSecretTerminal{
		answers: []string{old.password, "fixture-replacement"},
	}}
	if code := cli.run([]string{"keychain-set", "default", item.account}); code != 69 || diag.String() != keychainReadFailed+"\n" {
		t.Fatalf("replacement exit %d, diagnostic %q", code, diag.String())
	}
	if got, exists := store.items[item]; !exists || got != old {
		t.Fatal("rejected replacement did not preserve the old item and its access control")
	}
	assertKeychainInputsCleared(t, store)
}

func TestKeychainCLICheckReportsNamesNotValues(t *testing.T) {
	const password = "fixture-password"
	const itemValue = "fixture-item-value"
	stub := &stubKeychain{items: map[keychainItem]stubKeychainItem{
		{"agent-credentials-broker/default", "REAL ITEM"}: {password, itemValue},
		{"agent-credentials-broker/default", "EMPTY"}:     {password, ""},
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
