package main

import (
	"context"
	"crypto/rsa"
	"errors"
	"maps"
	"path/filepath"
	"slices"
	"sync"
	"time"

	brokerconfig "github.com/deinspanjer/agent-credentials-broker/internal/config"
)

type request struct {
	Action        string   `json:"action"`
	Isle          string   `json:"isle,omitempty"`
	Method        string   `json:"method,omitempty"`
	Sealed        string   `json:"sealed,omitempty"`
	Repository    string   `json:"repository,omitempty"` // OWNER/REPO for remote-head
	GHArgs        []string `json:"ghArgs,omitempty"`
	Identity      string   `json:"identity,omitempty"`
	PublicKeyPath string   `json:"publicKeyPath,omitempty"` // file requested by ssh-keygen
}

type signerStatus struct {
	SigningKey   string `json:"signingKey"`
	SigningState string `json:"signingState"`
}

type isleStatus struct {
	Isle    string `json:"isle"`
	Expires string `json:"expires"`
}

type reply struct {
	State         string                  `json:"state,omitempty"`
	Expires       string                  `json:"expires,omitempty"`
	Login         string                  `json:"login,omitempty"`
	Error         string                  `json:"error,omitempty"`
	Code          int                     `json:"code,omitempty"`
	Isle          string                  `json:"isle,omitempty"`
	Operation     string                  `json:"operation,omitempty"`
	PublicKey     string                  `json:"publicKey,omitempty"`
	Isles         []isleStatus            `json:"isles,omitempty"`
	Methods       *[]isleMethod           `json:"methods,omitempty"`
	ConfigError   string                  `json:"configError,omitempty"`   // a refused unlock or lock
	ConfigErrors  *[]brokerconfig.Failure `json:"configErrors,omitempty"`  // status: every failure
	ConfigMissing bool                    `json:"configMissing,omitempty"` // status: no config.json
	TokenExpires  string                  `json:"tokenExpires,omitempty"`
	UnlockFailure bool                    `json:"unlockFailure,omitempty"` // Error is fixed store text
	Head          string                  `json:"head,omitempty"`
	Repository    string                  `json:"repository,omitempty"`
	SigningSocket string                  `json:"signingSocket,omitempty"`
	Signers       *[]signerStatus         `json:"signers,omitempty"`
	Output        string                  `json:"output,omitempty"`
	Notice        string                  `json:"notice,omitempty"` // gh-upstream: a note for standard error
}

func failure(code int, msg string) reply { return reply{Code: code, Error: msg} }

func configFailure(err error) reply {
	msg := configMessage(err)
	return reply{Code: 69, Error: msg, ConfigError: msg}
}

type broker struct {
	mu            sync.Mutex
	home          string
	now           func() time.Time
	check         func(context.Context, string, string) (string, error) // identity: the token's expiry
	remoteHead    func(context.Context, string, string) (string, error)
	bitbucketRead func(context.Context, brokerconfig.BitbucketRead, string) error
	upstream      upstreamClient
	startSigner   func(context.Context, string, string, time.Time) (*signingAgent, error)
	input         *inputOpener
	loadStores    func() (storeConfig, error)
	active        map[string]*lease
	pending       map[string]*pendingUnlock
	routes        storeConfig
	bindings      map[string]leaseBinding
	configRead    uint64
	activeConfig  uint64
	appAPI        appAPI
	apps          map[string]*appLease
	appFailures   map[string]appRevocationFailure
	appWork       sync.WaitGroup
	appStopping   bool
}

type lease struct {
	values      map[string]string
	expires     time.Time
	ctx         context.Context
	cancel      context.CancelFunc
	timer       *time.Timer
	tools       toolPaths
	signingKeys map[string]string
	signers     map[string]*signingAgent
	appKeys     map[string]*rsa.PrivateKey
	bindings    map[string]leaseBinding
}

type pendingUnlock struct{ cancel context.CancelFunc }

const lockedMessage = "broker locked; unlock to continue"

func (c storeConfig) locked(name, operation, message string) reply {
	out := failure(75, message)
	if id := c.byName[name]; id != "" {
		out.Isle, out.Operation = id, operation
	}
	return out
}

func (b *broker) clear(id string) { // caller holds mu; pending renewals survive expiry
	b.clearAppIsle(id)
	b.releaseLease(id)
}

func (b *broker) releaseLease(id string) {
	if l := b.active[id]; l != nil {
		delete(b.active, id)
		l.timer.Stop()
		l.cancel()
		clear(l.values)
		for _, signer := range l.signers {
			signer.stop()
		}
	}
}

func (b *broker) expire() {
	now := b.now()
	// Compare wall time as well: the monotonic clock can pause during Mac sleep.
	for id, l := range b.active {
		if !now.Before(l.expires) || !now.UTC().Before(l.expires.UTC()) {
			b.clear(id)
		}
	}
}

func (b *broker) activate(id string, values map[string]string, lifetime time.Duration, tools toolPaths, keys map[string]string) {
	b.releaseLease(id)
	ctx, cancel := context.WithCancel(context.Background())
	l := &lease{values: values, expires: b.now().Add(lifetime), ctx: ctx, cancel: cancel, tools: tools,
		signingKeys: keys, signers: make(map[string]*signingAgent)}
	if b.active == nil {
		b.active = make(map[string]*lease)
	}
	b.active[id] = l
	l.timer = time.AfterFunc(lifetime, func() {
		b.mu.Lock()
		defer b.mu.Unlock()
		if b.active[id] == l {
			b.clear(id)
		}
	})
}

func (b *broker) status() reply { // caller holds mu
	b.expire()
	if len(b.active) == 0 {
		return reply{State: "locked"}
	}
	r := reply{State: "unlocked"}
	var soonest time.Time
	for _, id := range slices.Sorted(maps.Keys(b.active)) {
		until := b.active[id].expires.UTC()
		if soonest.IsZero() || until.Before(soonest) {
			soonest = until
		}
		r.Isles = append(r.Isles, isleStatus{id, until.Format(time.RFC3339)})
	}
	r.Expires = soonest.Format(time.RFC3339)
	return r
}

// Select exactly one owning isle. Never fall back to a different credential.
func (b *broker) credential(name string) (*lease, string) {
	if l := b.credentialLease(name); l != nil {
		if value := l.values[name]; value != "" {
			return l, value
		}
	}
	return nil, ""
}

func (b *broker) credentialLease(name string) *lease {
	wanted, ok := b.bindings[name]
	if l := b.active[wanted.isle]; ok && l != nil && l.bindings[name] == wanted {
		return l
	}
	return nil
}

// Before the first unlock, validate the current config to distinguish a
// locked route from an unknown one without opening a store.
func (b *broker) operationRoutes() storeConfig {
	if b.activeConfig == 0 && b.loadStores != nil {
		if cfg, err := b.loadStores(); err == nil {
			return cfg
		}
	}
	return b.routes
}

func (b *broker) replaceRoutes(cfg storeConfig, version uint64, bindings map[string]leaseBinding) {
	b.routes, b.activeConfig = cfg, version
	b.bindings = maps.Clone(bindings)
	keys := cfg.signingKeys(b.home)
	for id, l := range b.active {
		for name, binding := range l.bindings {
			if b.bindings[name] != binding {
				delete(l.bindings, name)
				delete(l.values, name)
				delete(l.appKeys, name)
			}
		}
		for name, key := range l.signingKeys {
			if cfg.byName[name] != id || keys[name] != key || l.bindings[name] != b.bindings[name] {
				if signer := l.signers[name]; signer != nil {
					signer.stop()
					delete(l.signers, name)
				}
				delete(l.signingKeys, name)
			}
		}
	}
}

func (b *broker) unlock(ctx context.Context, r request) reply { // caller holds mu
	if b.pending[r.Isle] != nil {
		return failure(75, "unlock already in progress")
	}
	if b.loadStores == nil {
		return failure(69, "secret stores unavailable")
	}
	cfg, err := b.loadStores()
	if err != nil {
		return configFailure(err)
	}
	s := cfg.isles[r.Isle]
	if s.isle == nil {
		return failure(69, "unknown isle")
	}
	bindings := cfg.leaseBindings(b.home)
	b.configRead++
	version := b.configRead
	if b.pending == nil {
		b.pending = make(map[string]*pendingUnlock)
	}
	loadCtx, cancel := context.WithCancel(ctx)
	pending := &pendingUnlock{cancel}
	b.pending[r.Isle] = pending
	b.mu.Unlock()
	tools := cfg.resolveTools()
	values, err := b.input.readIsle(loadCtx, s.isle, r, tools)
	cancel()
	b.mu.Lock()
	if b.pending[r.Isle] != pending {
		clear(values)
		return failure(75, "unlock cancelled by lock")
	}
	delete(b.pending, r.Isle)
	if err != nil {
		out := failure(69, err.Error())
		var cause storeFailure
		out.UnlockFailure = errors.As(err, &cause)
		return out
	}
	appKeys := map[string]*rsa.PrivateKey{}
	for _, app := range cfg.GitHubApps {
		if cfg.byName[app.Credential] != r.Isle {
			continue
		}
		key := parseAppKey(values[app.Credential])
		if key == nil {
			clear(values)
			out := failure(69, appKeyFailure)
			out.UnlockFailure = true
			return out
		}
		appKeys[app.Credential] = key
		delete(values, app.Credential)
	}
	if ctx.Err() != nil {
		clear(values)
		return failure(69, "unlock did not complete")
	}
	// Check equal values under the configuration that these values will be
	// activated with: another unlock may have published a newer one meanwhile.
	active, activeBindings := cfg, bindings
	if version <= b.activeConfig {
		active, activeBindings = b.routes, b.bindings
	}
	value := func(name string) string {
		if binding := bindings[name]; binding.isle == r.Isle && binding == activeBindings[name] {
			return values[name]
		}
		if l := b.credentialLease(name); l != nil && l.bindings[name] == activeBindings[name] {
			return l.values[name]
		}
		return ""
	}
	for _, route := range active.GitHubIdentities {
		if route.UpstreamCredential == "" {
			continue
		}
		if token := value(route.UpstreamCredential); token != "" && token == value(route.Credential) {
			clear(values)
			return failure(69, "a route's upstreamCredential needs a separate value from its credential")
		}
	}
	if version > b.activeConfig {
		b.reconcileApps(cfg, bindings)
		b.replaceRoutes(cfg, version, bindings)
	}
	keys := cfg.signingKeys(b.home)
	maps.DeleteFunc(bindings, func(name string, binding leaseBinding) bool {
		if binding.isle != r.Isle || b.bindings[name] != binding {
			delete(values, name)
			delete(appKeys, name)
			delete(keys, name)
			return true
		}
		return false
	})
	b.activate(r.Isle, values, s.lifetime, tools, keys)
	b.active[r.Isle].appKeys = appKeys
	b.active[r.Isle].bindings = bindings
	return b.status()
}

// loaded: the signer's agent holds its key. not-loaded: its isle is locked or
// nothing has signed since the unlock. unavailable: the isle is unlocked, but
// the signer waits for a renewal after a config.json change, or the lease
// ended during the check.
func (b *broker) signerState(ctx context.Context, cfg storeConfig, name, key string) string { // caller holds mu
	l, _ := b.credential(name)
	if l == nil {
		if b.active[cfg.byName[name]] != nil {
			return "unavailable"
		}
		return "not-loaded"
	}
	if l.signingKeys[name] != key {
		return "unavailable"
	}
	signer := l.signers[name]
	loaded := signer != nil && signer.loaded(ctx)
	b.expire()
	if l.ctx.Err() != nil {
		return "unavailable"
	}
	if loaded {
		return "loaded"
	}
	return "not-loaded"
}

const invalidBrokerRequest = "invalid broker request"
const unknownBrokerCommand = "unknown broker command"

func (b *broker) handle(ctx context.Context, r request) reply {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.expire()
	if r.Action == "unlock" && (r.Isle == "" || r.Method == "") ||
		r.Action != "unlock" && (r.Method != "" || r.Sealed != "" || r.Isle != "" && r.Action != "lock") {
		return failure(64, "invalid unlock request")
	}
	if (r.Repository != "") != (r.Action == "remote-head") {
		return failure(64, "remote-head requires a repository")
	}
	if (len(r.GHArgs) > 0) != (r.Action == "gh-upstream") {
		return failure(64, "invalid upstream arguments")
	}
	if r.Identity != "" && r.Action != "identity" || r.PublicKeyPath != "" && r.Action != "signing-agent" {
		return failure(64, invalidBrokerRequest)
	}
	switch r.Action {
	case "input-key":
		if b.input == nil {
			return failure(69, "sealed input unavailable")
		}
		return reply{PublicKey: b.input.publicKey()}
	case "status":
		s := b.status()
		methods := []isleMethod{}
		lines := []brokerconfig.Failure{}
		if b.loadStores != nil {
			if cfg, err := b.loadStores(); err == nil {
				methods = cfg.methods()
			} else if failures, missing := configFailures(err); missing {
				s.ConfigMissing = true
			} else {
				lines = failures
			}
		}
		s.Methods, s.ConfigErrors = &methods, &lines
		return s
	case "signing-status":
		cfg := b.operationRoutes()
		keys := cfg.signingKeys(b.home)
		signers := make([]signerStatus, 0, len(keys))
		for _, name := range slices.Sorted(maps.Keys(keys)) {
			signers = append(signers, signerStatus{keys[name], b.signerState(ctx, cfg, name, keys[name])})
		}
		return reply{Signers: &signers}
	case "signing-agent":
		if r.PublicKeyPath == "" {
			return failure(64, "signing-agent requires a public key path")
		}
		cfg := b.operationRoutes()
		var name, key string
		requested := filepath.Clean(r.PublicKeyPath)
		for credential, path := range cfg.signingKeys(b.home) {
			if path+".pub" == requested {
				name, key = credential, path
				break
			}
		}
		if name == "" {
			return failure(77, "no Git signer configured for the requested public key")
		}
		l, pass := b.credential(name)
		if l == nil {
			return cfg.locked(name, "signing", lockedMessage)
		}
		if l.signingKeys[name] != key {
			return cfg.locked(name, "signing", lockedMessage)
		}
		if b.startSigner == nil {
			return failure(77, "no Git signing credential in this lease")
		}
		signer := l.signers[name]
		if signer != nil && !signer.loaded(ctx) {
			signer.stop()
			delete(l.signers, name)
			signer = nil
		}
		if signer == nil {
			var err error
			signer, err = b.startSigner(ctx, key, pass, l.expires)
			if err != nil {
				b.expire()
				if l.ctx.Err() != nil {
					return cfg.locked(name, "signing", "lease ended while loading signer")
				}
				return failure(69, err.Error())
			}
			l.signers[name] = signer
		}
		b.expire()
		if l.ctx.Err() != nil {
			return cfg.locked(name, "signing", "lease ended while loading signer")
		}
		return reply{SigningSocket: signer.socket}
	case "lock":
		if r.Isle != "" && !validIsleID(r.Isle) {
			return failure(64, "lock needs an isle in TYPE/NAME form")
		}
		if r.Isle != "" && b.active[r.Isle] == nil && b.pending[r.Isle] == nil {
			if b.loadStores == nil {
				return failure(77, "unknown isle")
			}
			cfg, err := b.loadStores()
			if err != nil {
				return configFailure(err)
			}
			if _, known := cfg.isles[r.Isle]; !known {
				return failure(77, "unknown isle")
			}
		}
		for id, pending := range b.pending {
			if r.Isle == "" || r.Isle == id {
				pending.cancel()
				delete(b.pending, id)
			}
		}
		for id := range b.active {
			if r.Isle == "" || r.Isle == id {
				b.clear(id)
			}
		}
		return b.status()
	case "unlock":
		return b.unlock(ctx, r)
	case "identity", "remote-head", "bitbucket-read", "gh-upstream":
		cfg := b.operationRoutes()
		var name, login string
		var route *brokerconfig.GitHubRoute
		bb := cfg.BitbucketRead
		var write *githubWrite
		switch r.Action {
		case "remote-head":
			name, _ = cfg.gitIdentity(r.Repository, brokerconfig.GitRead)
			if name == "" {
				return failure(77, "repository not enabled for Git remote HEAD")
			}
		case "bitbucket-read":
			if bb == nil {
				return failure(77, "no Bitbucket repository route in this lease")
			}
			name = bb.Credential
		case "identity":
			var refused reply
			if route, refused = cfg.githubRouteFor(r.Identity); route == nil {
				if refused.Code == 64 {
					refused.Error = "config.json has several GitHub routes; run identity NAME"
				}
				return refused
			}
			name, login = route.Credential, route.Login
		case "gh-upstream":
			c, routeName, ok := parseUpstreamWrite(r.GHArgs)
			if !ok {
				return failure(77, "expected one gh-agent upstream form with explicit repo, inline arguments, and an optional --route NAME")
			}
			var refused reply
			if route, refused = cfg.githubRouteFor(routeName); route == nil {
				if refused.Code == 64 {
					refused.Error = "config.json has several GitHub routes; name one with --route NAME"
				}
				return refused
			}
			if c.kind == "run" {
				// A job log is a read: the route's daily token serves it,
				// and the classic token stays write-only.
				if route.Grants(c.repo, brokerconfig.GitCredential) {
					return failure(77, "this route grants the repository; use gh in a routed checkout")
				}
				name, login, write = route.Credential, route.Login, &c
				break
			}
			if route.UpstreamCredential == "" {
				return failure(77, "this GitHub route has no upstreamCredential")
			}
			if route.Grants(c.repo, brokerconfig.GitCredential) {
				return failure(77, "this route grants the repository; use gh in a routed checkout")
			}
			if !route.PermitsUpstream(c.repo) || !c.headOwnedBy(route.Login) {
				return failure(77, "upstream target is not enabled")
			}
			name, login, write = route.UpstreamCredential, route.Login, &c
		}
		l, token := b.credential(name)
		if l == nil {
			return cfg.locked(name, r.Action, lockedMessage)
		}
		callCtx, cancel := context.WithDeadline(ctx, l.expires.UTC())
		stop := context.AfterFunc(l.ctx, cancel)
		b.mu.Unlock()
		var result reply
		var err error
		if write != nil && write.kind == "run" {
			var truncated bool
			result.Output, truncated, err = b.upstream.jobLog(callCtx, token, write.repo, write.number)
			if truncated {
				result.Notice = jobLogTruncated
			}
		} else if write != nil {
			result.Output, err = b.upstream.write(callCtx, token, login, *write, route.GistGitCredential)
		} else if r.Action == "bitbucket-read" {
			err = b.bitbucketRead(callCtx, *bb, token)
			result.Repository = bb.Repository
		} else if r.Action == "remote-head" {
			result.Head, err = b.remoteHead(callCtx, token, r.Repository)
		} else {
			result.TokenExpires, err = b.check(callCtx, token, login)
			result.Login = login
		}
		stop()
		cancel()
		b.mu.Lock()
		b.expire()
		if l.ctx.Err() != nil {
			if write != nil && write.kind != "run" {
				return cfg.locked(name, r.Action, writeUncertainMessage)
			}
			return cfg.locked(name, r.Action, "lease ended during provider operation")
		}
		if err != nil {
			return failure(69, err.Error())
		}
		return result
	default:
		return failure(64, unknownBrokerCommand)
	}
}
