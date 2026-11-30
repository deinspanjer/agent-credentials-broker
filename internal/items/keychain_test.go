package items

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/deinspanjer/agent-credentials-broker/internal/keychain"
	"github.com/deinspanjer/agent-credentials-broker/internal/keychain/keychaintest"
)

const islePassword = "EXAMPLE-ISLE-PASSWORD"

var (
	agentsItem = keychain.Item{Service: "agent-credentials-broker/agents", Account: "github.daily"}
	presence   = keychain.Item{Service: "agent-credentials-broker.touchid", Account: "agents"}
)

func TestKeychainFirstItemAndUserPresenceItem(t *testing.T) {
	for _, touchID := range []bool{true, false} {
		// A stale user-presence item from an earlier isle of this name.
		stub := &keychaintest.Stub{Items: map[keychain.Item]keychaintest.Entry{presence: {Value: "EXAMPLE-OLD-PASSWORD"}}}
		password, value := []byte(islePassword), []byte("EXAMPLE-TOKEN")
		if err := SaveKeychainItem(stub, "agents", "github.daily", password, value, touchID); err != nil {
			t.Fatal(err)
		}
		want := map[keychain.Item]keychaintest.Entry{agentsItem: {Password: islePassword, Value: "EXAMPLE-TOKEN"}}
		if touchID {
			want[presence] = keychaintest.Entry{Value: islePassword}
		}
		if !maps.Equal(stub.Items, want) {
			t.Fatalf("Touch ID %v: items %v", touchID, stub.Items)
		}
		if string(password) != islePassword || string(value) != "EXAMPLE-TOKEN" {
			t.Fatal("the save changed the caller's held secrets")
		}
	}
}

func TestKeychainFailedItemSaveWritesNoUserPresenceItem(t *testing.T) {
	stub := &keychaintest.Stub{Items: map[keychain.Item]keychaintest.Entry{presence: {Value: "EXAMPLE-OLD-PASSWORD"}},
		WriteStatus: keychain.BadResult}
	err := SaveKeychainItem(stub, "agents", "github.daily", []byte(islePassword), []byte("EXAMPLE-TOKEN"), true)
	if err != Failure(keychain.ReadFailed) || len(stub.Items) != 0 {
		t.Fatalf("failed save: %v, items %v", err, stub.Items)
	}
}

func TestKeychainSavedItemWithoutTouchIDItemSaysSo(t *testing.T) {
	stub := &keychaintest.Stub{TouchIDStatus: keychain.BadResult}
	err := SaveKeychainItem(stub, "agents", "github.daily", []byte(islePassword), []byte("EXAMPLE-TOKEN"), true)
	if err != KeychainTouchIDNotSet || stub.Items[agentsItem].Value != "EXAMPLE-TOKEN" {
		t.Fatalf("partial save: %v, items %v", err, stub.Items)
	}
	stub.TouchIDStatus = keychain.OK
	if err := SaveKeychainItem(stub, "agents", "github.daily", []byte(islePassword), []byte("EXAMPLE-TOKEN"), true); err != nil ||
		stub.Items[presence].Value != islePassword || len(stub.Items) != 2 {
		t.Fatalf("saving again: %v, items %v", err, stub.Items)
	}
}

func TestKeychainLaterItemNeedsTheIslePassword(t *testing.T) {
	stub := &keychaintest.Stub{Items: map[keychain.Item]keychaintest.Entry{agentsItem: {Password: islePassword, Value: "EXAMPLE-TOKEN"}}}
	err := SaveKeychainItem(stub, "agents", "github.upstream", []byte("EXAMPLE-WRONG"), []byte("EXAMPLE-CLASSIC"), true)
	if err != Failure(keychain.WrongPassword) || len(stub.Items) != 1 {
		t.Fatalf("wrong password: %v, items %v", err, stub.Items)
	}
	for _, call := range stub.Calls {
		if strings.HasPrefix(call, "add ") || strings.HasPrefix(call, "delete ") {
			t.Fatal("a wrong password reached a write")
		}
	}
	if err := SaveKeychainItem(stub, "agents", "github.upstream", []byte(islePassword), []byte("EXAMPLE-CLASSIC"), false); err != nil {
		t.Fatal(err)
	}
	if got := stub.Items[keychain.Item{Service: agentsItem.Service, Account: "github.upstream"}]; got.Password != islePassword {
		t.Fatal("a later item did not take the isle's password")
	}
	for _, bad := range [][3]string{{"a/b", "item", islePassword}, {"agents", "it\nem", islePassword}, {"agents", "item", ""}} {
		if SaveKeychainItem(stub, bad[0], bad[1], []byte(bad[2]), []byte("v"), false) != KeychainInvalid {
			t.Fatalf("invalid save %q accepted", bad)
		}
	}
	if !slices.Contains(stub.Calls, "list agent-credentials-broker/agents") {
		t.Fatal("the stub was not used")
	}
}
