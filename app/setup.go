package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/deinspanjer/agent-credentials-broker/internal/config"
	"github.com/deinspanjer/agent-credentials-broker/internal/detect"
	"github.com/deinspanjer/agent-credentials-broker/internal/items"
	"github.com/deinspanjer/agent-credentials-broker/internal/keychain"
)

// The stores of the first run, by their config.json store type.
const (
	StoreKeeper      = "keeper"
	StoreOnePassword = "onepassword"
	StoreKeychain    = "keychain"
)

// The names that the first run chooses (design.md, "Names the first run
// chooses"). LOGIN is the username as entered.
const firstIsle = "agents"

func credentialName(login string) string { return "github-" + login }

const (
	errNoStore          Error = "Choose a store first."
	errNoAccount        Error = "Enter the 1Password account name that the app's sidebar shows."
	errKeychainUnsigned Error = "This build is not signed for the broker's Keychain access group. Install a signed build to use the Keychain."
	errNotUsername      Error = "Enter a GitHub username."
	errNoField          Error = "Pick the field that holds the token."
	errNoToken          Error = "Enter the token."
	errNoPassword       Error = "Enter the isle password."
	errPasswordsDiffer  Error = "The two passwords differ."
	errNotSaved         Error = "Save the token step first."
	errBadMethod        Error = "This unlock method does not belong to the chosen store."
	errConfigChanged    Error = "config.json changed while setup ran. Run setup again."
	errConfigWrite      Error = "Could not save config.json. Check the broker's state directory."
	errNotListed        Error = "Pick from the list."
	errNotFineGrained   Error = "Enter a fine-grained personal access token. It starts with github_pat_."
	errListVaults       Error = "Enter the service account token and list the vaults again."
	errStillUnlocked    Error = "The check failed, and the app could not lock the isle. Lock it on the home screen or in Work Status."
)

// fineGrained reports whether token has the form of a GitHub fine-grained
// personal access token. The first credential is one (first-run-setup).
func fineGrained(token []byte) bool {
	rest, ok := bytes.CutPrefix(token, []byte("github_pat_"))
	return ok && len(rest) > 0 && bytes.IndexFunc(rest, func(r rune) bool {
		return !(r == '_' || r >= '0' && r <= '9' || r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z')
	}) < 0
}

// KeeperStore lists and saves with Keeper Commander's login (items.Keeper).
type KeeperStore interface {
	Records(ctx context.Context) ([]items.KeeperRecord, error)
	Fields(ctx context.Context, record string) ([]items.KeeperField, error)
	SaveField(ctx context.Context, record string, field items.KeeperMapping, secret []byte) (items.KeeperLocator, error)
	AddRecord(ctx context.Context, title string, secret []byte) (items.KeeperLocator, error)
}

// OnePasswordStore lists and saves through one 1Password method
// (items.OnePassword).
type OnePasswordStore interface {
	Vaults(ctx context.Context) ([]items.OnePasswordVault, error)
	Items(ctx context.Context, vaultID string) ([]items.OnePasswordItem, error)
	Fields(ctx context.Context, vaultID, itemID string) ([]items.OnePasswordField, error)
	SaveNewItem(ctx context.Context, vaultID, title string, secret []byte) (items.OnePasswordField, error)
	SaveField(ctx context.Context, field items.OnePasswordField, secret []byte) (items.OnePasswordField, error)
}

// Stores opens a store's listing and saving. Each opens exactly one method;
// a failure never opens another.
type Stores struct {
	Keeper                    func(keeper, home string) (KeeperStore, error)
	OnePasswordDesktop        func(ctx context.Context, version, account string) (OnePasswordStore, error)
	OnePasswordServiceAccount func(ctx context.Context, version string, token []byte) (OnePasswordStore, error)
}

// SystemStores opens the stores through internal/items.
func SystemStores() Stores {
	return Stores{
		Keeper: func(keeper, home string) (KeeperStore, error) {
			k, err := items.NewKeeper(keeper, home)
			if err != nil {
				return nil, err
			}
			return k, nil
		},
		OnePasswordDesktop: func(ctx context.Context, version, account string) (OnePasswordStore, error) {
			c, err := items.OnePasswordDesktop(ctx, version, account)
			if err != nil {
				return nil, err
			}
			return c, nil
		},
		OnePasswordServiceAccount: func(ctx context.Context, version string, token []byte) (OnePasswordStore, error) {
			c, err := items.OnePasswordServiceAccount(ctx, version, token)
			if err != nil {
				return nil, err
			}
			return c, nil
		},
	}
}

// Setup runs the first run: the Store, Token, and Unlock steps. It holds the
// first run's choices between messages, and a secret only while setup needs
// it: the token and the isle password until the save ends, and a 1Password
// service account token until the first unlock that reuses it ends.
type Setup struct {
	Version    string // the app's build version, for the 1Password SDK
	ConfigPath string // STATE/config.json
	Home       string
	Detect     func(ctx context.Context) detect.Report
	Keychain   keychain.Store
	Stores     Stores
	Daemon     Daemon
	Timeout    time.Duration // for one store request

	mu      sync.Mutex
	report  *detect.Report
	hash    string // config.json's SHA-256 when the first run started, "" when none
	store   string
	oneStep bool
	account string // the 1Password account of the desktop app
	keeper  KeeperStore
	op      OnePasswordStore
	held    []byte // the 1Password service account token
	login   string
	touchID bool
	saved   *savedItem
}

// savedItem is what the Token step saved: the store item and the
// configuration that names it.
type savedItem struct {
	keeper *items.KeeperLocator
	op     *items.OnePasswordField
	new    bool // the item was created by this first run
}

// fixed passes a store's or a check's fixed text to the interface.
func fixed(err error) error {
	var item items.Failure
	var key keychain.Failure
	switch {
	case err == nil:
		return nil
	case errors.As(err, &item):
		return Error(item)
	case errors.As(err, &key):
		return Error(key)
	}
	return err
}

func (s *Setup) context() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), s.Timeout)
}

// Report is what the Store step draws from.
type Report struct {
	detect.Report
	ConfigExists bool `json:"configExists"`
}

// begin starts a first run: it forgets earlier choices and secrets, runs
// detection, and records config.json's state.
func (s *Setup) begin() (Report, error) {
	ctx, cancel := s.context()
	defer cancel()
	report := s.Detect(ctx)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reset()
	s.report = &report
	data, err := os.ReadFile(s.ConfigPath)
	if err == nil {
		s.hash = config.Hash(data)
	}
	return Report{Report: report, ConfigExists: err == nil}, nil
}

// recheck runs detection again without leaving the first run.
func (s *Setup) recheck() (Report, error) {
	ctx, cancel := s.context()
	defer cancel()
	report := s.Detect(ctx)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.report == nil {
		return Report{}, errNoStore
	}
	s.report = &report
	return Report{Report: report, ConfigExists: s.hash != ""}, nil
}

// reset forgets the first run. The caller holds mu.
func (s *Setup) reset() {
	clear(s.held)
	s.report, s.hash, s.store, s.oneStep, s.account = nil, "", "", false, ""
	s.keeper, s.op, s.held, s.login, s.touchID, s.saved = nil, nil, nil, "", false, nil
}

type storeChoice struct {
	Store    string `json:"store"`
	EachTime bool   `json:"eachTime"` // use the each-time method, after a failed ready check
	Account  string `json:"account"`  // the 1Password account, for the desktop app
}

// StoreReady is the Store step's result: the chosen store, and the first
// listing of a one-step store.
type StoreReady struct {
	Store   string                   `json:"store"`
	OneStep bool                     `json:"oneStep"`
	Records []items.KeeperRecord     `json:"records,omitempty"`
	Vaults  []items.OnePasswordVault `json:"vaults,omitempty"`
}

// choose runs the chosen store's ready check. A one-step store opens its one
// method and lists its first level; a failure keeps the earlier choice and
// tries no other method. An each-time store and the Keychain have no check.
func (s *Setup) choose(c storeChoice) (StoreReady, error) {
	s.mu.Lock()
	report := s.report
	s.mu.Unlock()
	if report == nil {
		return StoreReady{}, errNoStore
	}
	ready := StoreReady{Store: c.Store}
	ctx, cancel := s.context()
	defer cancel()
	var keeper KeeperStore
	var op OnePasswordStore
	switch {
	case c.Store == StoreKeychain:
		if !report.Keychain.Usable {
			return StoreReady{}, errKeychainUnsigned
		}
	case c.Store == StoreKeeper && !c.EachTime && report.Keeper != "":
		var err error
		if keeper, err = s.Stores.Keeper(report.Keeper, s.Home); err != nil {
			return StoreReady{}, fixed(err)
		}
		if ready.Records, err = keeper.Records(ctx); err != nil {
			return StoreReady{}, fixed(err)
		}
		ready.OneStep = true
	case c.Store == StoreOnePassword && !c.EachTime && report.OnePassword:
		if strings.TrimSpace(c.Account) == "" {
			return StoreReady{}, errNoAccount
		}
		var err error
		if op, err = s.Stores.OnePasswordDesktop(ctx, s.Version, c.Account); err != nil {
			return StoreReady{}, fixed(err)
		}
		if ready.Vaults, err = op.Vaults(ctx); err != nil {
			return StoreReady{}, fixed(err)
		}
		ready.OneStep = true
	case c.Store != StoreKeeper && c.Store != StoreOnePassword:
		return StoreReady{}, errNoStore
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	clear(s.held)
	s.store, s.oneStep, s.keeper, s.op, s.held, s.saved = c.Store, ready.OneStep, keeper, op, nil, nil
	s.account = ""
	if ready.OneStep && c.Store == StoreOnePassword {
		s.account = c.Account
	}
	return ready, nil
}

// serviceAccount takes the service account token of a 1Password store
// without the desktop app, lists the vaults that it grants, and holds the
// token for the first unlock.
func (s *Setup) serviceAccount(token []byte) ([]items.OnePasswordVault, error) {
	s.mu.Lock()
	if s.store != StoreOnePassword || s.oneStep {
		s.mu.Unlock()
		clear(token)
		return nil, errNoStore
	}
	s.mu.Unlock()
	ctx, cancel := s.context()
	defer cancel()
	op, err := s.Stores.OnePasswordServiceAccount(ctx, s.Version, token)
	if err != nil {
		clear(token)
		return nil, fixed(err)
	}
	vaults, err := op.Vaults(ctx)
	if err != nil {
		clear(token)
		return nil, fixed(err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	clear(s.held)
	s.op, s.held, s.saved = op, token, nil
	return vaults, nil
}

func (s *Setup) keeperFields(record string) ([]items.KeeperField, error) {
	s.mu.Lock()
	keeper := s.keeper
	s.mu.Unlock()
	if keeper == nil {
		return nil, errNoStore
	}
	ctx, cancel := s.context()
	defer cancel()
	fields, err := keeper.Fields(ctx, record)
	return fields, fixed(err)
}

func (s *Setup) onePasswordItems(vault string) ([]items.OnePasswordItem, error) {
	s.mu.Lock()
	op := s.op
	s.mu.Unlock()
	if op == nil {
		return nil, errNoStore
	}
	ctx, cancel := s.context()
	defer cancel()
	list, err := op.Items(ctx, vault)
	return list, fixed(err)
}

func (s *Setup) onePasswordFields(vault, item string) ([]items.OnePasswordField, error) {
	s.mu.Lock()
	op := s.op
	s.mu.Unlock()
	if op == nil {
		return nil, errNoStore
	}
	ctx, cancel := s.context()
	defer cancel()
	list, err := op.Fields(ctx, vault, item)
	return list, fixed(err)
}

// TokenSave is the Token step's Continue. Token and Password are the secrets
// that the user typed; save clears them before it returns.
type TokenSave struct {
	Login    string `json:"login"`
	Token    string `json:"token"`
	Password string `json:"password"`
	Repeat   string `json:"repeat"`
	TouchID  bool   `json:"touchID"`
	// Keeper: a picked record and field, the label that the user typed, or
	// NewRecord to save the token as a new record.
	Record    string               `json:"record"`
	Field     *items.KeeperMapping `json:"field"`
	NewRecord bool                 `json:"newRecord"`
	// 1Password: a picked field, or a vault and NewItem to save the token as
	// a new item.
	OnePassword *items.OnePasswordField `json:"onePassword"`
	Vault       string                  `json:"vault"`
	NewItem     bool                    `json:"newItem"`
}

// Saved is the configuration that the Token step saved.
type Saved struct {
	Isle  string `json:"isle"`
	Login string `json:"login"`
}

// username checks the username's form with the check of config.json, on the
// configuration that the first run would save.
func (s *Setup) username(login string) error {
	if strings.TrimSpace(login) != login || login == "" {
		return errNotUsername
	}
	draft, err := firstConfig(StoreKeychain, login, map[string]any{"fields": map[string]string{credentialName(login): credentialName(login)}})
	if err != nil || len(config.Check(draft)) > 0 {
		return errNotUsername
	}
	return nil
}

// firstConfig is the configuration of the first run: the isle agents of
// store with settings, and the route LOGIN that grants LOGIN/* with
// github-LOGIN.
func firstConfig(store, login string, settings map[string]any) ([]byte, error) {
	grants := []string{login + "/*"}
	return json.MarshalIndent(map[string]any{
		"stores": map[string]any{store: map[string]any{"isles": map[string]any{firstIsle: settings}}},
		"githubIdentities": map[string]any{login: map[string]any{
			"login": login, "credential": credentialName(login),
			"gitRepositories": grants, "gitCredentialRepositories": grants,
		}},
	}, "", "  ")
}

// save saves the store item, when there is one to save, and then
// config.json. A failed item save or a failed check saves no configuration.
func (s *Setup) save(t TokenSave) (Saved, error) {
	token, password, repeat := []byte(t.Token), []byte(t.Password), []byte(t.Repeat)
	defer clear(token)
	defer clear(password)
	defer clear(repeat)
	if err := s.username(t.Login); err != nil {
		return Saved{}, err
	}
	// A token that the user typed must be fine-grained. A picked field's
	// value never reaches the app, so it cannot be checked here.
	if len(token) > 0 && !fineGrained(token) {
		return Saved{}, errNotFineGrained
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.report == nil || s.store == "" {
		return Saved{}, errNoStore
	}
	name := credentialName(t.Login)
	ctx, cancel := s.context()
	defer cancel()
	var settings map[string]any
	saved := s.saved
	switch s.store {
	case StoreKeychain:
		switch {
		case !s.report.Keychain.Usable:
			return Saved{}, errKeychainUnsigned
		case len(token) == 0:
			return Saved{}, errNoToken
		case len(password) == 0:
			return Saved{}, errNoPassword
		case string(password) != string(repeat):
			return Saved{}, errPasswordsDiffer
		}
		if err := items.SaveKeychainItem(s.Keychain, firstIsle, name, password, token, t.TouchID); err != nil {
			return Saved{}, fixed(err)
		}
		settings = map[string]any{"touchID": t.TouchID, "fields": map[string]string{name: name}}
	case StoreKeeper:
		locator, err := s.saveKeeper(ctx, t, token)
		if err != nil {
			return Saved{}, err
		}
		saved = locator
		field := map[string]any{name: locator.keeper.Field}
		settings = map[string]any{"fields": field}
		if locator.keeper.Record != "" {
			settings["record"] = locator.keeper.Record
		}
	case StoreOnePassword:
		locator, err := s.saveOnePassword(ctx, t, token)
		if err != nil {
			return Saved{}, err
		}
		saved = locator
		settings = map[string]any{"fields": map[string]string{name: locator.op.Reference()}}
		if s.oneStep {
			settings["account"] = s.account
		} else {
			settings["serviceAccount"] = true
		}
	}
	s.saved = saved
	draft, err := firstConfig(s.store, t.Login, settings)
	if err != nil {
		return Saved{}, errFailed
	}
	hash, failures, err := config.Save(s.ConfigPath, draft, s.hash)
	switch {
	case len(failures) > 0:
		texts := make([]string, len(failures))
		for i, f := range failures {
			texts[i] = f.Text
		}
		return Saved{}, Error(strings.Join(slices.Compact(texts), " "))
	case errors.Is(err, config.ErrChanged):
		return Saved{}, errConfigChanged
	case err != nil:
		return Saved{}, errConfigWrite
	}
	s.hash, s.login, s.touchID = hash, t.Login, t.TouchID && s.store == StoreKeychain
	return Saved{Isle: s.store + "/" + firstIsle, Login: t.Login}, nil
}

// saveKeeper saves a held token into a picked field or a new record, or
// takes the field that the user picked or typed. The caller holds mu.
func (s *Setup) saveKeeper(ctx context.Context, t TokenSave, token []byte) (*savedItem, error) {
	switch {
	case !s.oneStep:
		// Without Commander, the user types the label and its kind.
		if t.Field == nil || t.Record != "" || t.NewRecord || len(token) > 0 {
			return nil, errNoField
		}
		return &savedItem{keeper: &items.KeeperLocator{Field: *t.Field}}, nil
	case t.NewRecord && len(token) > 0:
		// Saving again after Back replaces the value in the record that this
		// first run created, rather than adding another record.
		if s.saved != nil && s.saved.new {
			l, err := s.keeper.SaveField(ctx, s.saved.keeper.Record, s.saved.keeper.Field, token)
			if err != nil {
				return nil, fixed(err)
			}
			return &savedItem{keeper: &l, new: true}, nil
		}
		l, err := s.keeper.AddRecord(ctx, credentialName(t.Login), token)
		if err != nil {
			return nil, fixed(err)
		}
		return &savedItem{keeper: &l, new: true}, nil
	case t.Record == "" || t.Field == nil:
		return nil, errNoField
	case len(token) > 0:
		l, err := s.keeper.SaveField(ctx, t.Record, *t.Field, token)
		if err != nil {
			return nil, fixed(err)
		}
		return &savedItem{keeper: &l}, nil
	}
	fields, err := s.keeper.Fields(ctx, t.Record)
	if err != nil {
		return nil, fixed(err)
	}
	if !slices.ContainsFunc(fields, func(f items.KeeperField) bool { return f.Mapping() == *t.Field }) {
		return nil, errNotListed
	}
	return &savedItem{keeper: &items.KeeperLocator{Record: t.Record, Field: *t.Field}}, nil
}

// saveOnePassword saves a held token into a picked field or a new item, or
// takes the picked field. The caller holds mu.
func (s *Setup) saveOnePassword(ctx context.Context, t TokenSave, token []byte) (*savedItem, error) {
	if s.op == nil && !s.oneStep {
		return nil, errListVaults
	}
	if s.op == nil {
		return nil, errNoStore
	}
	switch {
	case t.NewItem && len(token) > 0:
		if s.saved != nil && s.saved.new {
			f, err := s.op.SaveField(ctx, *s.saved.op, token)
			if err != nil {
				return nil, fixed(err)
			}
			return &savedItem{op: &f, new: true}, nil
		}
		f, err := s.op.SaveNewItem(ctx, t.Vault, credentialName(t.Login), token)
		if err != nil {
			return nil, fixed(err)
		}
		return &savedItem{op: &f, new: true}, nil
	case t.OnePassword == nil:
		return nil, errNoField
	case len(token) > 0:
		f, err := s.op.SaveField(ctx, *t.OnePassword, token)
		if err != nil {
			return nil, fixed(err)
		}
		return &savedItem{op: &f}, nil
	}
	fields, err := s.op.Fields(ctx, t.OnePassword.VaultID, t.OnePassword.ItemID)
	if err != nil {
		return nil, fixed(err)
	}
	i := slices.IndexFunc(fields, func(f items.OnePasswordField) bool { return f.Reference() == t.OnePassword.Reference() })
	if i < 0 {
		return nil, errNotListed
	}
	return &savedItem{op: &fields[i]}, nil
}

// UnlockMethods are the unlock methods that the Unlock step offers for the
// chosen store, by the daemon's method IDs. Held is true while the app holds
// a service account token for the first unlock.
type UnlockMethods struct {
	Store   string   `json:"store"`
	Isle    string   `json:"isle"`
	Login   string   `json:"login"`
	Methods []string `json:"methods"`
	Held    bool     `json:"held"`
}

func (s *Setup) methods() []string {
	switch {
	case s.store == StoreKeychain && s.touchID:
		return []string{"touchid", "password"}
	case s.store == StoreKeychain:
		return []string{"password"}
	case s.store == StoreKeeper && s.oneStep:
		return []string{"commander"}
	case s.store == StoreKeeper:
		return []string{"share"}
	case s.store == StoreOnePassword && s.oneStep:
		return []string{"desktop"}
	case s.store == StoreOnePassword:
		return []string{"token"}
	}
	return nil
}

func (s *Setup) unlockMethods() (UnlockMethods, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.login == "" {
		return UnlockMethods{}, errNotSaved
	}
	return UnlockMethods{Store: s.store, Isle: s.store + "/" + firstIsle, Login: s.login, Methods: s.methods(), Held: s.held != nil}, nil
}

type unlockRequest struct {
	Method string  `json:"method"`
	Input  *string `json:"input"`
}

// Checked is what the Unlock step shows after a passed check.
type Checked struct {
	Store        string `json:"store"`
	Login        string `json:"login"`
	TokenExpires string `json:"tokenExpires,omitempty"`
	Expires      string `json:"expires"` // when the isle locks
}

// unlock unlocks the first run's isle and runs the identity check. A
// 1Password isle without the desktop app takes the held service account
// token as its input, once: the app clears it when that unlock ends. A
// failed check locks the isle again.
func (s *Setup) unlock(r unlockRequest) (Checked, error) {
	var input []byte
	if r.Input != nil {
		input = []byte(*r.Input)
	}
	defer func() { clear(input) }()
	s.mu.Lock()
	if s.login == "" {
		s.mu.Unlock()
		return Checked{}, errNotSaved
	}
	if !slices.Contains(s.methods(), r.Method) {
		s.mu.Unlock()
		return Checked{}, errBadMethod
	}
	store, login, isle := s.store, s.login, s.store+"/"+firstIsle
	if r.Method == "token" && s.held != nil {
		// The held token serves this one unlock. The SDK client keeps its
		// own copy, so the app lets go of the client too.
		clear(input)
		input, s.held, s.op = s.held, nil, nil
	}
	s.mu.Unlock()
	if !slices.Contains([]string{"password", "share", "token"}, r.Method) {
		input = nil
	} else if input == nil {
		input = []byte{}
	}
	lease, err := s.Daemon.Unlock(isle, r.Method, input)
	if err == errInputEmpty || err == errInputTooLong || err == errBrokerVersion {
		return Checked{}, err // the daemon did not dispatch the unlock
	}
	if err != nil {
		// The daemon may have unlocked before its reply failed.
		_, _ = s.Daemon.Lock(isle)
		return Checked{}, err
	}
	expires := ""
	for _, l := range lease.Isles {
		if l.Isle == isle {
			expires = l.Expires
		}
	}
	id, err := s.Daemon.Identity(login)
	if err != nil || expires == "" {
		if _, lockErr := s.Daemon.Lock(isle); lockErr != nil {
			return Checked{}, errStillUnlocked
		}
		if err == nil {
			err = errBrokerReply
		}
		return Checked{}, err
	}
	return Checked{Store: store, Login: id.Login, TokenExpires: id.TokenExpires, Expires: expires}, nil
}

// leave ends the first run and forgets its secrets.
func (s *Setup) leave() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reset()
}

func decode[T any](body json.RawMessage) (T, error) {
	var v T
	if body == nil {
		return v, errBadMessage
	}
	decoder := json.NewDecoder(strings.NewReader(string(body)))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&v) != nil {
		return v, errBadMessage
	}
	return v, nil
}

// Handlers are the first run's actions.
func (s *Setup) Handlers() map[string]Handler {
	return map[string]Handler{
		"setup.begin":   func(json.RawMessage) (any, error) { return s.begin() },
		"setup.recheck": func(json.RawMessage) (any, error) { return s.recheck() },
		"setup.store": func(body json.RawMessage) (any, error) {
			c, err := decode[storeChoice](body)
			if err != nil {
				return nil, err
			}
			return s.choose(c)
		},
		"setup.serviceAccount": func(body json.RawMessage) (any, error) {
			r, err := decode[struct {
				Token string `json:"token"`
			}](body)
			if err != nil {
				return nil, err
			}
			return s.serviceAccount([]byte(r.Token))
		},
		"setup.keeperFields": func(body json.RawMessage) (any, error) {
			r, err := decode[struct {
				Record string `json:"record"`
			}](body)
			if err != nil {
				return nil, err
			}
			return s.keeperFields(r.Record)
		},
		"setup.onePasswordItems": func(body json.RawMessage) (any, error) {
			r, err := decode[struct {
				Vault string `json:"vault"`
			}](body)
			if err != nil {
				return nil, err
			}
			return s.onePasswordItems(r.Vault)
		},
		"setup.onePasswordFields": func(body json.RawMessage) (any, error) {
			r, err := decode[struct {
				Vault string `json:"vault"`
				Item  string `json:"item"`
			}](body)
			if err != nil {
				return nil, err
			}
			return s.onePasswordFields(r.Vault, r.Item)
		},
		"setup.username": func(body json.RawMessage) (any, error) {
			r, err := decode[struct {
				Login string `json:"login"`
			}](body)
			if err != nil {
				return nil, err
			}
			return struct{}{}, s.username(r.Login)
		},
		"setup.save": func(body json.RawMessage) (any, error) {
			t, err := decode[TokenSave](body)
			if err != nil {
				return nil, err
			}
			return s.save(t)
		},
		"setup.methods": func(json.RawMessage) (any, error) { return s.unlockMethods() },
		"setup.unlock": func(body json.RawMessage) (any, error) {
			r, err := decode[unlockRequest](body)
			if err != nil {
				return nil, err
			}
			return s.unlock(r)
		},
		"setup.leave": func(json.RawMessage) (any, error) { s.leave(); return struct{}{}, nil },
	}
}
