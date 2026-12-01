package main

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/deinspanjer/agent-credentials-broker/app"
	"github.com/deinspanjer/agent-credentials-broker/internal/detect"
	"github.com/deinspanjer/agent-credentials-broker/internal/keychain"
)

const testGroup = "TEAM123456.com.example.broker"

// installed is a signed build's Info.plist values for an installation whose
// starter is the launch agent, so only isolation keeps the app from it.
func installed(t *testing.T) (home, state string, info build) {
	t.Helper()
	root := t.TempDir()
	home, state = filepath.Join(root, "home"), filepath.Join(root, "isolated")
	prefix := filepath.Join(root, "prefix")
	for _, dir := range []string{home, state, prefix} {
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(prefix, "starter"), []byte(app.StarterLaunchAgent+"\n"), 0644); err != nil {
		t.Fatal(err)
	}
	return home, state, build{Version: "1.0.0", BrokerBundleID: "com.example.broker", Prefix: prefix, AccessGroup: testGroup}
}

func TestIsolatedRunKeepsEveryBrokerPathInItsStateDirectory(t *testing.T) {
	home, state, info := installed(t)
	p := resolve(home, state, true, info)
	for name, path := range map[string]string{"config": p.Config, "daemon": p.Daemon} {
		if rel, err := filepath.Rel(state, path); err != nil || strings.HasPrefix(rel, "..") {
			t.Errorf("%s path %q is outside %q", name, path, state)
		}
	}
	for name, value := range map[string]string{"starter home": p.StarterHome, "prefix": p.Prefix, "bundle ID": p.BundleID,
		"access group": p.AccessGroup, "launchctl": p.Launchctl} {
		if value != "" {
			t.Errorf("isolated %s = %q, want none", name, value)
		}
	}
}

// recordingKeychain counts every call; it never reaches the Keychain.
type recordingKeychain struct{ calls int }

func (k *recordingKeychain) Password([]byte) (keychain.Password, keychain.Status) {
	k.calls++
	return nil, keychain.NoEntitlement
}
func (k *recordingKeychain) TouchID(context.Context, keychain.Item) ([]byte, keychain.Status) {
	k.calls++
	return nil, keychain.NoEntitlement
}
func (k *recordingKeychain) AddTouchID(keychain.Item, []byte) keychain.Status {
	k.calls++
	return keychain.NoEntitlement
}
func (k *recordingKeychain) Delete(keychain.Item) keychain.Status { k.calls++; return keychain.NoEntitlement }

// signedProbes report a program signed for exactly testGroup, so the
// Keychain is usable whenever the app passes testGroup as the broker's group.
func signedProbes(_, accessGroup string) detect.Probes {
	return detect.Probes{
		Stat:         func(string) (fs.FileInfo, error) { return nil, fs.ErrNotExist },
		BundleID:     func(string) string { return "" },
		Run:          func(context.Context, string, ...string) ([]byte, error) { return nil, errors.New("not run") },
		AccessGroups: func() []string { return []string{testGroup} },
		BrokerGroup:  accessGroup,
		TouchID:      func() bool { return false },
	}
}

func TestIsolatedRunNeverCallsTheKeychain(t *testing.T) {
	home, state, info := installed(t)
	choose := func(isolated bool, k *recordingKeychain) error {
		h := handlers(resolve(home, state, isolated, info), info.Version, system{Keychain: k, Probes: signedProbes})
		if _, err := h["setup.begin"](nil); err != nil {
			t.Fatal(err)
		}
		if _, err := h["setup.store"](json.RawMessage(`{"store":"keychain"}`)); err != nil {
			return err
		}
		_, err := h["setup.save"](json.RawMessage(`{"login":"octocat","token":"github_pat_abc","password":"pw","repeat":"pw"}`))
		return err
	}
	// The same inputs without isolation reach the Keychain, so the fixture
	// would catch a call.
	if k := new(recordingKeychain); choose(false, k) == nil || k.calls == 0 {
		t.Fatalf("installed run: %d Keychain calls, want some", k.calls)
	}
	k := new(recordingKeychain)
	err := choose(true, k)
	if err == nil || !strings.Contains(err.Error(), "not signed for the broker's Keychain access group") {
		t.Fatalf("isolated Keychain store: %v", err)
	}
	if k.calls != 0 {
		t.Fatalf("isolated run made %d Keychain calls", k.calls)
	}
}

func TestIsolatedRunStartsNoLaunchAgent(t *testing.T) {
	home, state, info := installed(t)
	calls := filepath.Join(t.TempDir(), "calls")
	launchctl := filepath.Join(t.TempDir(), "launchctl")
	if err := os.WriteFile(launchctl, []byte("#!/bin/sh\nprintf '%s\\n' \"$*\" >> '"+calls+"'\nexit 0\n"), 0755); err != nil {
		t.Fatal(err)
	}
	p := resolve(home, state, true, info)
	p.Launchctl = launchctl // even with a launchctl at hand
	if _, err := handlers(p, info.Version, system{Probes: signedProbes})["daemon.start"](nil); err == nil {
		t.Fatal("isolated Start succeeded")
	}
	if _, err := os.Stat(calls); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("launchctl ran: %v", err)
	}
	if _, err := os.Stat(filepath.Join(home, "Library")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("isolated Start wrote under the home: %v", err)
	}
}
