package app

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/deinspanjer/agent-credentials-broker/internal/config"
	"github.com/deinspanjer/agent-credentials-broker/internal/detect"
	"github.com/deinspanjer/agent-credentials-broker/internal/items"
	"github.com/deinspanjer/agent-credentials-broker/internal/keychain"
	"github.com/deinspanjer/agent-credentials-broker/internal/keychain/keychaintest"
)

// stubStores records every store method that the app opens and every call
// on it, so a test can show that no other method was tried.
type stubStores struct {
	calls   []string
	fail    map[string]error // by call name
	secrets [][]byte         // aliases of the secrets that saves received
}

func (s *stubStores) call(name string) error {
	s.calls = append(s.calls, name)
	return s.fail[name]
}

func (s *stubStores) stores() Stores {
	return Stores{
		Keeper: func(keeper, home string) (KeeperStore, error) {
			if err := s.call("keeper " + keeper); err != nil {
				return nil, err
			}
			return stubKeeper{s}, nil
		},
		OnePasswordDesktop: func(_ context.Context, version, account string) (OnePasswordStore, error) {
			if err := s.call("desktop " + version + " " + account); err != nil {
				return nil, err
			}
			return stubOnePassword{s}, nil
		},
		OnePasswordServiceAccount: func(_ context.Context, version string, token []byte) (OnePasswordStore, error) {
			if err := s.call("service-account " + version); err != nil {
				return nil, err
			}
			return stubOnePassword{s}, nil
		},
	}
}

const fixtureRecord = "EXAMPLE-RECORD-UID-0001"

type stubKeeper struct{ s *stubStores }

func (k stubKeeper) Records(context.Context) ([]items.KeeperRecord, error) {
	return []items.KeeperRecord{{UID: fixtureRecord, Title: "EXAMPLE-RECORD", Type: "login"}}, k.s.call("records")
}

func (k stubKeeper) Fields(_ context.Context, record string) ([]items.KeeperField, error) {
	return []items.KeeperField{{Kind: "custom", Type: "secret", Label: "EXAMPLE LABEL", Concealed: true}}, k.s.call("fields " + record)
}

func (k stubKeeper) SaveField(_ context.Context, record string, field items.KeeperMapping, secret []byte) (items.KeeperLocator, error) {
	k.s.secrets = append(k.s.secrets, secret)
	return items.KeeperLocator{Record: record, Field: field}, k.s.call("save-field " + record)
}

func (k stubKeeper) AddRecord(_ context.Context, title string, secret []byte) (items.KeeperLocator, error) {
	k.s.secrets = append(k.s.secrets, secret)
	return items.KeeperLocator{Record: "EXAMPLE-NEW-RECORD-0001", Field: items.KeeperMapping{Standard: "password"}}, k.s.call("add-record " + title)
}

type stubOnePassword struct{ s *stubStores }

var fixtureField = items.OnePasswordField{VaultID: "vault1", ItemID: "item1", ID: "credential", Title: "credential", Concealed: true}

func (o stubOnePassword) Vaults(context.Context) ([]items.OnePasswordVault, error) {
	return []items.OnePasswordVault{{ID: "vault1", Title: "EXAMPLE-VAULT"}}, o.s.call("vaults")
}

func (o stubOnePassword) Items(_ context.Context, vault string) ([]items.OnePasswordItem, error) {
	return []items.OnePasswordItem{{VaultID: vault, ID: "item1", Title: "EXAMPLE-ITEM"}}, o.s.call("items " + vault)
}

func (o stubOnePassword) Fields(_ context.Context, vault, item string) ([]items.OnePasswordField, error) {
	return []items.OnePasswordField{fixtureField}, o.s.call("op-fields " + vault + "/" + item)
}

func (o stubOnePassword) SaveNewItem(_ context.Context, vault, title string, secret []byte) (items.OnePasswordField, error) {
	o.s.secrets = append(o.s.secrets, secret)
	return items.OnePasswordField{VaultID: vault, ItemID: "new1", ID: "credential", Concealed: true}, o.s.call("save-new " + vault + " " + title)
}

func (o stubOnePassword) SaveField(_ context.Context, f items.OnePasswordField, secret []byte) (items.OnePasswordField, error) {
	o.s.secrets = append(o.s.secrets, secret)
	return f, o.s.call("save-op-field " + f.Reference())
}

type setupFixture struct {
	*Setup
	stores   *stubStores
	keychain *keychaintest.Stub
	report   detect.Report
	daemon   *stubDaemon
}

func newSetupFixture(t *testing.T, report detect.Report) *setupFixture {
	t.Helper()
	f := &setupFixture{stores: &stubStores{}, keychain: &keychaintest.Stub{}, report: report, daemon: newStubDaemon(t)}
	f.Setup = &Setup{
		Version:    "0.0.1",
		ConfigPath: filepath.Join(t.TempDir(), "state", "config.json"),
		Home:       "/fixture/home",
		Detect:     func(context.Context) detect.Report { return f.report },
		Keychain:   f.keychain,
		Stores:     f.stores.stores(),
		Daemon:     Daemon{Dir: f.daemon.dir},
		Timeout:    time.Minute,
	}
	if _, err := f.begin(); err != nil {
		t.Fatal(err)
	}
	return f
}

var (
	signedKeychain = detect.Keychain{Usable: true}
	keeperOnly     = detect.Report{Keeper: "/opt/homebrew/bin/keeper", Keychain: signedKeychain}
	onePassword    = detect.Report{OnePassword: true, Keychain: signedKeychain}
	keychainOnly   = detect.Report{Keychain: signedKeychain, TouchID: true}
)

func TestReadyCheckPassesAndListsTheFirstLevel(t *testing.T) {
	f := newSetupFixture(t, keeperOnly)
	ready, err := f.choose(storeChoice{Store: StoreKeeper})
	if err != nil || !ready.OneStep || len(ready.Records) != 1 || ready.Records[0].UID != fixtureRecord {
		t.Fatalf("ready %+v, %v", ready, err)
	}
	if want := []string{"keeper /opt/homebrew/bin/keeper", "records"}; !slices.Equal(f.stores.calls, want) {
		t.Fatalf("calls %q, want %q", f.stores.calls, want)
	}
}

func TestAFailedReadyCheckTriesNoOtherMethod(t *testing.T) {
	for name, fail := range map[string]map[string]error{
		// The app's integration is off: the SDK cannot connect.
		"refused connection": {"desktop 0.0.1 EXAMPLE-ACCOUNT": items.OnePasswordDeclined},
		// The user declines the approval prompt at the first listing.
		"declined prompt": {"vaults": items.OnePasswordDeclined},
	} {
		t.Run(name, func(t *testing.T) {
			f := newSetupFixture(t, onePassword)
			f.stores.fail = fail
			_, err := f.choose(storeChoice{Store: StoreOnePassword, Account: "EXAMPLE-ACCOUNT"})
			if err != Error(items.OnePasswordDeclined) {
				t.Fatalf("error %v, want the fixed text", err)
			}
			for _, call := range f.stores.calls {
				if !strings.HasPrefix(call, "desktop ") && call != "vaults" {
					t.Fatalf("a failed check tried %q", call)
				}
			}
			if f.store != "" {
				t.Fatalf("a failed check chose %q", f.store)
			}
			// The user's own choice of the each-time method opens nothing.
			f.stores.calls = nil
			ready, err := f.choose(storeChoice{Store: StoreOnePassword, EachTime: true})
			if err != nil || ready.OneStep || len(f.stores.calls) != 0 {
				t.Fatalf("each-time choice %+v %v opened %q", ready, err, f.stores.calls)
			}
		})
	}
}

func TestTheKeychainNeedsTheSignedAccessGroup(t *testing.T) {
	f := newSetupFixture(t, detect.Report{Keychain: detect.Keychain{Reason: detect.NotSigned}})
	if _, err := f.choose(storeChoice{Store: StoreKeychain}); err != errKeychainUnsigned {
		t.Fatalf("choose: %v", err)
	}
	// Detection is the gate for the save too, whatever the interface sends.
	f.store = StoreKeychain
	if _, err := f.save(TokenSave{Login: "octo-dev", Token: "github_pat_fixture_token", Password: "pw", Repeat: "pw"}); err != errKeychainUnsigned {
		t.Fatalf("save: %v", err)
	}
	if len(f.keychain.Calls) != 0 {
		t.Fatalf("keychain calls %q", f.keychain.Calls)
	}
	if _, err := os.Stat(f.ConfigPath); !os.IsNotExist(err) {
		t.Fatal("config.json was written")
	}
}

func readSaved(t *testing.T, path string) (config.ReadResult, map[string]any) {
	t.Helper()
	read := config.Read(path)
	if !read.Exists || len(read.Failures) > 0 {
		t.Fatalf("config.json does not pass config-check: %+v", read.Failures)
	}
	var raw map[string]any
	if err := json.Unmarshal(read.Data, &raw); err != nil {
		t.Fatal(err)
	}
	return read, raw
}

func checkRoute(t *testing.T, read config.ReadResult, login string) {
	t.Helper()
	route := read.Config.GitHubIdentities[login]
	if route == nil || route.Login != login || route.Credential != "github-"+login ||
		!slices.Equal(route.GitRepositories, []string{login + "/*"}) || !slices.Equal(route.GitCredentialRepositories, []string{login + "/*"}) {
		t.Fatalf("route %+v", route)
	}
}

func TestContinueSavesTheKeychainItemAndThenAValidConfiguration(t *testing.T) {
	f := newSetupFixture(t, keychainOnly)
	if _, err := f.choose(storeChoice{Store: StoreKeychain}); err != nil {
		t.Fatal(err)
	}
	saved, err := f.save(TokenSave{Login: "octo-dev", Token: "github_pat_fixture_token", Password: "fixture-pw", Repeat: "fixture-pw", TouchID: true})
	if err != nil || saved.Isle != "keychain/agents" || saved.Login != "octo-dev" {
		t.Fatalf("save %+v, %v", saved, err)
	}
	read, raw := readSaved(t, f.ConfigPath)
	checkRoute(t, read, "octo-dev")
	isle := read.Config.Isles[0]
	if len(read.Config.Isles) != 1 || isle.ID() != "keychain/agents" || isle.Fields["github-octo-dev"] != "github-octo-dev" {
		t.Fatalf("isles %+v", read.Config.Isles)
	}
	if raw["stores"].(map[string]any)["keychain"].(map[string]any)["isles"].(map[string]any)["agents"].(map[string]any)["touchID"] != true {
		t.Fatal("the Touch ID option did not reach the isle")
	}
	item := f.keychain.Items[keychain.Item{Service: keychain.Service("agents"), Account: "github-octo-dev"}]
	if item != (keychaintest.Entry{Password: "fixture-pw", Value: "github_pat_fixture_token"}) {
		t.Fatalf("keychain item %+v", item)
	}
	if _, ok := f.keychain.Items[keychain.PresenceItem("agents")]; !ok {
		t.Fatal("no Touch ID item")
	}
	for _, input := range f.keychain.Inputs {
		if !bytes.Equal(input, make([]byte, len(input))) {
			t.Fatal("the app still holds the isle password after the save")
		}
	}
}

func TestAFailedItemSaveLeavesNoConfiguration(t *testing.T) {
	t.Run("keychain", func(t *testing.T) {
		f := newSetupFixture(t, keychainOnly)
		f.keychain.WriteStatus = keychain.Status(-25293)
		if _, err := f.choose(storeChoice{Store: StoreKeychain}); err != nil {
			t.Fatal(err)
		}
		if _, err := f.save(TokenSave{Login: "octo-dev", Token: "github_pat_fixture_token", Password: "pw", Repeat: "pw"}); err == nil {
			t.Fatal("save passed")
		}
		if _, err := os.Stat(f.ConfigPath); !os.IsNotExist(err) {
			t.Fatal("config.json was written")
		}
	})
	t.Run("keeper", func(t *testing.T) {
		f := newSetupFixture(t, keeperOnly)
		if _, err := f.choose(storeChoice{Store: StoreKeeper}); err != nil {
			t.Fatal(err)
		}
		f.stores.fail = map[string]error{"add-record github-octo-dev": items.KeeperSaveUnconfirmed}
		_, err := f.save(TokenSave{Login: "octo-dev", Token: "github_pat_fixture_token", NewRecord: true})
		if err != Error(items.KeeperSaveUnconfirmed) {
			t.Fatalf("save: %v", err)
		}
		if _, err := os.Stat(f.ConfigPath); !os.IsNotExist(err) {
			t.Fatal("config.json was written")
		}
		for _, secret := range f.stores.secrets {
			if !bytes.Equal(secret, make([]byte, len(secret))) {
				t.Fatal("the app still holds the token after the save")
			}
		}
	})
}

func TestContinueWithAPasswordManagerSavesItsLocator(t *testing.T) {
	t.Run("keeper new record, then again after Back", func(t *testing.T) {
		f := newSetupFixture(t, keeperOnly)
		if _, err := f.choose(storeChoice{Store: StoreKeeper}); err != nil {
			t.Fatal(err)
		}
		for range 2 {
			if _, err := f.save(TokenSave{Login: "octo-dev", Token: "github_pat_fixture_token", NewRecord: true}); err != nil {
				t.Fatal(err)
			}
		}
		if want := []string{"keeper /opt/homebrew/bin/keeper", "records", "add-record github-octo-dev",
			"save-field EXAMPLE-NEW-RECORD-0001"}; !slices.Equal(f.stores.calls, want) {
			t.Fatalf("calls %q, want %q", f.stores.calls, want)
		}
		read, _ := readSaved(t, f.ConfigPath)
		checkRoute(t, read, "octo-dev")
		if got := read.Config.Isles[0].Fields["github-octo-dev"]; got != `{"standard":"password"}` {
			t.Fatalf("mapping %s", got)
		}
	})
	t.Run("keeper picked field", func(t *testing.T) {
		f := newSetupFixture(t, keeperOnly)
		if _, err := f.choose(storeChoice{Store: StoreKeeper}); err != nil {
			t.Fatal(err)
		}
		field := items.KeeperMapping{Custom: "EXAMPLE LABEL"}
		if _, err := f.save(TokenSave{Login: "octo-dev", Record: fixtureRecord, Field: &items.KeeperMapping{Custom: "OTHER"}}); err != errNotListed {
			t.Fatalf("an unlisted field: %v", err)
		}
		if _, err := f.save(TokenSave{Login: "octo-dev", Record: fixtureRecord, Field: &field}); err != nil {
			t.Fatal(err)
		}
		read, raw := readSaved(t, f.ConfigPath)
		isle := raw["stores"].(map[string]any)["keeper"].(map[string]any)["isles"].(map[string]any)["agents"].(map[string]any)
		if isle["record"] != fixtureRecord || read.Config.Isles[0].Fields["github-octo-dev"] != `{"custom":"EXAMPLE LABEL"}` {
			t.Fatalf("isle %v", isle)
		}
	})
	t.Run("keeper without Commander, typed label", func(t *testing.T) {
		f := newSetupFixture(t, detect.Report{Keychain: signedKeychain})
		if _, err := f.choose(storeChoice{Store: StoreKeeper}); err != nil {
			t.Fatal(err)
		}
		if _, err := f.save(TokenSave{Login: "octo-dev"}); err != errNoField {
			t.Fatalf("nothing typed: %v", err)
		}
		if _, err := f.save(TokenSave{Login: "octo-dev", Field: &items.KeeperMapping{Custom: "EXAMPLE LABEL"}}); err != nil {
			t.Fatal(err)
		}
		read, _ := readSaved(t, f.ConfigPath)
		if len(f.stores.calls) != 0 || read.Config.Isles[0].ID() != "keeper/agents" {
			t.Fatalf("calls %q", f.stores.calls)
		}
	})
	t.Run("1Password desktop picked field", func(t *testing.T) {
		f := newSetupFixture(t, onePassword)
		if _, err := f.choose(storeChoice{Store: StoreOnePassword, Account: "EXAMPLE-ACCOUNT"}); err != nil {
			t.Fatal(err)
		}
		if _, err := f.save(TokenSave{Login: "octo-dev", Vault: "vault1"}); err != errNoField {
			t.Fatalf("a vault and no item: %v", err)
		}
		field := fixtureField
		if _, err := f.save(TokenSave{Login: "octo-dev", OnePassword: &field}); err != nil {
			t.Fatal(err)
		}
		read, raw := readSaved(t, f.ConfigPath)
		isle := raw["stores"].(map[string]any)["onepassword"].(map[string]any)["isles"].(map[string]any)["agents"].(map[string]any)
		if isle["account"] != "EXAMPLE-ACCOUNT" || read.Config.Isles[0].Fields["github-octo-dev"] != "op://vault1/item1/credential" {
			t.Fatalf("isle %v", isle)
		}
	})
}

func TestTheUsernameFormComesFromTheConfigurationCheck(t *testing.T) {
	f := newSetupFixture(t, keychainOnly)
	for login, ok := range map[string]bool{"octo-dev": true, "Octo2": true, "": false, " octo": false, "-octo": false, "octo/dev": false, strings.Repeat("a", 40): false} {
		if err := f.username(login); (err == nil) != ok {
			t.Errorf("%q: %v", login, err)
		}
	}
}

// serviceAccountRun is a first run with 1Password and no desktop app, saved
// up to the Unlock step with a held service account token.
func serviceAccountRun(t *testing.T) *setupFixture {
	t.Helper()
	f := newSetupFixture(t, detect.Report{Keychain: signedKeychain})
	if ready, err := f.choose(storeChoice{Store: StoreOnePassword}); err != nil || ready.OneStep {
		t.Fatal(ready, err)
	}
	if _, err := f.serviceAccount([]byte("ops_fixture-service-account")); err != nil {
		t.Fatal(err)
	}
	field := fixtureField
	if _, err := f.save(TokenSave{Login: "octo-dev", OnePassword: &field}); err != nil {
		t.Fatal(err)
	}
	read, raw := readSaved(t, f.ConfigPath)
	if raw["stores"].(map[string]any)["onepassword"].(map[string]any)["isles"].(map[string]any)["agents"].(map[string]any)["serviceAccount"] != true ||
		read.Config.Isles[0].ID() != "onepassword/agents" {
		t.Fatal("not a service account isle")
	}
	if m, _ := f.unlockMethods(); !m.Held || !slices.Equal(m.Methods, []string{"token"}) {
		t.Fatalf("methods %+v", m)
	}
	return f
}

func (f *setupFixture) answer(unlock func(daemonRequest) any) {
	f.daemon.mu.Lock()
	defer f.daemon.mu.Unlock()
	f.daemon.reply = func(r daemonRequest) any {
		switch r.Action {
		case "unlock":
			return unlock(r)
		case "identity":
			return map[string]any{"login": "octo-dev", "tokenExpires": "2027-01-31T00:00:00Z"}
		}
		return map[string]any{"state": "locked"}
	}
}

func unlocked(r daemonRequest) any {
	return map[string]any{"state": "unlocked", "expires": "2026-12-01T08:00:00Z",
		"isles": []map[string]string{{"isle": r.Isle, "expires": "2026-12-01T08:00:00Z"}}}
}

func (f *setupFixture) sealedInputs(t *testing.T) []string {
	t.Helper()
	var inputs []string
	for _, raw := range f.daemon.requests {
		var r daemonRequest
		_ = json.Unmarshal(raw, &r)
		if r.Sealed != "" {
			inputs = append(inputs, string(f.daemon.open(t, r.Sealed)))
		}
	}
	return inputs
}

func TestTheFirstUnlockReusesTheHeldServiceAccountTokenOnce(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		f := serviceAccountRun(t)
		held := f.held
		f.answer(unlocked)
		got, err := f.unlock(unlockRequest{Method: "token"})
		if err != nil || got.Login != "octo-dev" || got.Store != StoreOnePassword {
			t.Fatalf("unlock %+v, %v", got, err)
		}
		if inputs := f.sealedInputs(t); !slices.Equal(inputs, []string{"ops_fixture-service-account"}) {
			t.Fatalf("sealed inputs %q", inputs)
		}
		for _, raw := range f.daemon.requests {
			if bytes.Contains(raw, []byte("ops_fixture")) {
				t.Fatal("the socket carried the token in plain text")
			}
		}
		if m, _ := f.unlockMethods(); m.Held || f.held != nil || !bytes.Equal(held, make([]byte, len(held))) {
			t.Fatal("the app still holds the token after the unlock")
		}
	})
	t.Run("failure, then a retry that asks for the token", func(t *testing.T) {
		f := serviceAccountRun(t)
		held := f.held
		f.answer(func(daemonRequest) any {
			return map[string]any{"code": 69, "unlockFailure": true, "error": "1Password could not read the configured references."}
		})
		if _, err := f.unlock(unlockRequest{Method: "token"}); err != Error("1Password could not read the configured references.") {
			t.Fatalf("unlock: %v", err)
		}
		if m, _ := f.unlockMethods(); m.Held || f.held != nil || !bytes.Equal(held, make([]byte, len(held))) {
			t.Fatal("the app still holds the token after a failed unlock")
		}
		before := len(f.daemon.requests)
		if _, err := f.unlock(unlockRequest{Method: "token"}); err != errInputEmpty || len(f.daemon.requests) != before {
			t.Fatalf("a retry without input: %v", err)
		}
		f.answer(unlocked)
		retry := "ops_fixture-typed-again"
		if _, err := f.unlock(unlockRequest{Method: "token", Input: &retry}); err != nil {
			t.Fatal(err)
		}
		if inputs := f.sealedInputs(t); !slices.Equal(inputs, []string{"ops_fixture-service-account", retry}) {
			t.Fatalf("sealed inputs %q", inputs)
		}
	})
	t.Run("leaving the first run", func(t *testing.T) {
		f := serviceAccountRun(t)
		held := f.held
		f.leave()
		if f.held != nil || !bytes.Equal(held, make([]byte, len(held))) {
			t.Fatal("the app still holds the token after leaving the first run")
		}
	})
}

func TestTheUnlockStepConfirmsTheAccount(t *testing.T) {
	run := func(t *testing.T, identity any) (*setupFixture, Checked, error) {
		f := newSetupFixture(t, keychainOnly)
		if _, err := f.choose(storeChoice{Store: StoreKeychain}); err != nil {
			t.Fatal(err)
		}
		if _, err := f.save(TokenSave{Login: "octo-dev", Token: "github_pat_fixture_token", Password: "pw", Repeat: "pw", TouchID: true}); err != nil {
			t.Fatal(err)
		}
		f.daemon.reply = func(r daemonRequest) any {
			switch r.Action {
			case "unlock":
				return unlocked(r)
			case "identity":
				if r.Identity != "octo-dev" {
					t.Errorf("identity for route %q", r.Identity)
				}
				return identity
			}
			return map[string]any{"state": "locked"}
		}
		got, err := f.unlock(unlockRequest{Method: "touchid"})
		return f, got, err
	}
	actions := func(f *setupFixture) []string {
		var out []string
		for _, raw := range f.daemon.requests {
			var r daemonRequest
			_ = json.Unmarshal(raw, &r)
			out = append(out, r.Action+" "+r.Isle)
		}
		return out
	}
	t.Run("match", func(t *testing.T) {
		f, got, err := run(t, map[string]any{"login": "octo-dev", "tokenExpires": "2027-01-31T00:00:00Z"})
		want := Checked{Store: StoreKeychain, Login: "octo-dev", TokenExpires: "2027-01-31T00:00:00Z", Expires: "2026-12-01T08:00:00Z"}
		if err != nil || got != want {
			t.Fatalf("got %+v, %v", got, err)
		}
		if a := actions(f); !slices.Equal(a, []string{"unlock keychain/agents", "identity "}) {
			t.Fatalf("actions %q", a)
		}
	})
	for name, tc := range map[string]struct {
		identity any
		want     Error
	}{
		"mismatch": {map[string]any{"code": 69, "error": "GitHub did not confirm the expected account"}, errOtherAccount},
		"rejected": {map[string]any{"code": 69, "error": "GitHub rejected the identity check: Unauthorized"}, errTokenRejected},
		"provider": {map[string]any{"code": 69, "error": "GitHub said: EXAMPLE PROVIDER TEXT"}, errIdentityFailed},
	} {
		t.Run(name, func(t *testing.T) {
			f, _, err := run(t, tc.identity)
			if err != tc.want {
				t.Fatalf("error %v, want %v", err, tc.want)
			}
			if a := actions(f); !slices.Equal(a, []string{"unlock keychain/agents", "identity ", "lock keychain/agents"}) {
				t.Fatalf("a failed check did not lock the isle: %q", a)
			}
			// The interface receives only the router's reply.
			reply := NewRouter(map[string]Handler{"x": func(json.RawMessage) (any, error) { return nil, err }}).Handle([]byte(`{"action":"x"}`))
			if bytes.Contains(reply, []byte("EXAMPLE PROVIDER TEXT")) {
				t.Fatalf("provider text reached the interface: %s", reply)
			}
		})
	}
	t.Run("a method of another store", func(t *testing.T) {
		f := newSetupFixture(t, keychainOnly)
		if _, err := f.choose(storeChoice{Store: StoreKeychain}); err != nil {
			t.Fatal(err)
		}
		if _, err := f.save(TokenSave{Login: "octo-dev", Token: "github_pat_t", Password: "pw", Repeat: "pw"}); err != nil {
			t.Fatal(err)
		}
		if _, err := f.unlock(unlockRequest{Method: "touchid"}); err != errBadMethod || len(f.daemon.requests) != 0 {
			t.Fatalf("Touch ID off: %v", err)
		}
	})
}

func TestATypedTokenMustBeFineGrained(t *testing.T) {
	f := newSetupFixture(t, keychainOnly)
	if _, err := f.choose(storeChoice{Store: StoreKeychain}); err != nil {
		t.Fatal(err)
	}
	for _, token := range []string{"ghp_EXAMPLEclassic", "github_pat_", "github_pat_with space", "gho_EXAMPLE"} {
		if _, err := f.save(TokenSave{Login: "octo-dev", Token: token, Password: "pw", Repeat: "pw"}); err != errNotFineGrained {
			t.Errorf("%q: %v", token, err)
		}
	}
	if len(f.keychain.Calls) != 0 {
		t.Fatalf("keychain calls %q", f.keychain.Calls)
	}
}

func TestTheFirstUnlockLetsGoOfTheServiceAccountClient(t *testing.T) {
	f := serviceAccountRun(t)
	f.answer(unlocked)
	if _, err := f.unlock(unlockRequest{Method: "token"}); err != nil {
		t.Fatal(err)
	}
	if f.op != nil {
		t.Fatal("the app still holds the SDK client, and its token, after the first unlock")
	}
	field := fixtureField
	if _, err := f.save(TokenSave{Login: "octo-dev", OnePassword: &field}); err != errListVaults {
		t.Fatalf("a save after the unlock: %v", err)
	}
}

func TestAFailedUnlockLeavesTheIsleLocked(t *testing.T) {
	keychainRun := func(t *testing.T) *setupFixture {
		f := newSetupFixture(t, keychainOnly)
		if _, err := f.choose(storeChoice{Store: StoreKeychain}); err != nil {
			t.Fatal(err)
		}
		if _, err := f.save(TokenSave{Login: "octo-dev", Token: "github_pat_t", Password: "pw", Repeat: "pw"}); err != nil {
			t.Fatal(err)
		}
		return f
	}
	actions := func(f *setupFixture) []string {
		var out []string
		for _, raw := range f.daemon.requests {
			var r daemonRequest
			_ = json.Unmarshal(raw, &r)
			out = append(out, r.Action+" "+r.Isle)
		}
		return out
	}
	t.Run("an unreadable unlock reply", func(t *testing.T) {
		f := keychainRun(t)
		f.daemon.reply = func(r daemonRequest) any {
			if r.Action == "unlock" {
				return "not an object"
			}
			return map[string]any{"state": "locked"}
		}
		input := "pw"
		if _, err := f.unlock(unlockRequest{Method: "password", Input: &input}); err != errBrokerReply {
			t.Fatalf("unlock: %v", err)
		}
		if a := actions(f); !slices.Equal(a, []string{"input-key ", "unlock keychain/agents", "lock keychain/agents"}) {
			t.Fatalf("actions %q", a)
		}
	})
	t.Run("an unsupported unlock does not send a lock", func(t *testing.T) {
		f := keychainRun(t)
		f.daemon.reply = func(daemonRequest) any {
			return json.RawMessage(`{"error":"unknown broker command","code":64}`)
		}
		input := "pw"
		if _, err := f.unlock(unlockRequest{Method: "password", Input: &input}); err != errBrokerVersion {
			t.Fatalf("unlock: %v", err)
		}
		if a := actions(f); !slices.Equal(a, []string{"input-key ", "unlock keychain/agents"}) {
			t.Fatalf("actions %q", a)
		}
	})
	t.Run("a failed check whose lock fails", func(t *testing.T) {
		f := keychainRun(t)
		f.daemon.reply = func(r daemonRequest) any {
			switch r.Action {
			case "unlock":
				return unlocked(r)
			case "identity":
				return map[string]any{"code": 69, "error": "GitHub did not confirm the expected account"}
			}
			return map[string]any{"code": 69, "error": "fixture lock failure"}
		}
		input := "pw"
		if _, err := f.unlock(unlockRequest{Method: "password", Input: &input}); err != errStillUnlocked {
			t.Fatalf("unlock: %v", err)
		}
	})
	t.Run("an empty input reaches nothing", func(t *testing.T) {
		f := keychainRun(t)
		empty := ""
		if _, err := f.unlock(unlockRequest{Method: "password", Input: &empty}); err != errInputEmpty || len(f.daemon.requests) != 0 {
			t.Fatalf("unlock: %v, requests %q", err, f.daemon.requests)
		}
	})
}
