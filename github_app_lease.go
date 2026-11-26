package main

import (
	"context"
	"maps"
	"slices"
	"time"
)

const appNotGranted = "GitHub App route, permission set, or repository is not granted."

// An App generation belongs to an unlocked isle. Renewing the same scope
// keeps it; a lock or a changed scope detaches it before revoking its tokens.
type appLease struct {
	isle   string
	cached *appToken
	flight *appMint
	issued map[*appToken]bool // true for tokens held by an open command
	ended  chan struct{}
}

type appMint struct {
	done  chan struct{}
	err   reply
	token *appToken
}

type appRevocationFailure struct {
	Set        string    `json:"set"`
	At         time.Time `json:"at"`
	ValidUntil time.Time `json:"validUntil"`
}

type appStatus struct {
	Route      string                `json:"route"`
	Isle       string                `json:"isle"`
	State      string                `json:"state"`
	Expires    *time.Time            `json:"expires,omitempty"`
	TokenUntil *time.Time            `json:"tokenExpires,omitempty"`
	Commands   int                   `json:"commands"`
	Failure    *appRevocationFailure `json:"revocationFailure,omitempty"`
	Overrides  []string              `json:"overrides,omitempty"`
}

func (b *broker) appRevoke(name string, token appToken, force bool) {
	if !force && !b.now().Before(token.expires) {
		return
	}
	b.appWork.Add(1)
	go func() {
		defer b.appWork.Done()
		if b.appAPI.revoke(token) {
			return
		}
		b.mu.Lock()
		defer b.mu.Unlock()
		if b.appFailures == nil {
			b.appFailures = map[string]appRevocationFailure{}
		}
		b.appFailures[name] = appRevocationFailure{token.set, b.now().UTC(), token.expires.UTC()}
	}()
}

func (b *broker) detachApp(name string, s *appLease) {
	delete(b.apps, name)
	close(s.ended)
	for token := range s.issued {
		b.appRevoke(name, *token, false)
	}
	clear(s.issued)
	s.cached = nil
}

func (b *broker) clearAppIsle(isle string) {
	for name, s := range b.apps {
		if s.isle == isle {
			b.detachApp(name, s)
		}
	}
}

func (b *broker) reconcileApps(next storeConfig, bindings map[string]leaseBinding) {
	for name, s := range b.apps {
		old, a := b.routes.GitHubApps[name], next.GitHubApps[name]
		if a == nil || old.Credential != a.Credential || next.byName[a.Credential] != s.isle ||
			b.bindings[a.Credential] != bindings[a.Credential] ||
			old.AppID != a.AppID || old.ClientID != a.ClientID || old.Installation != a.Installation ||
			!slices.Equal(old.Repositories, a.Repositories) || !maps.Equal(old.Permissions[appDefault], a.Permissions[appDefault]) {
			b.detachApp(name, s)
			continue
		}
		for token, command := range s.issued {
			if command && !maps.Equal(old.Permissions[token.set], a.Permissions[token.set]) {
				delete(s.issued, token)
				b.appRevoke(name, *token, false)
			}
		}
	}
}

// appIssue is called with b.mu held and returns with it held. Network work
// runs without the mutex. Keep the short mint alive to capture and revoke a
// token GitHub may have already issued when a caller disconnects or locks.
func (b *broker) appIssue(ctx context.Context, cfg storeConfig, name, set string) (*appToken, *appLease, reply) {
	a := cfg.GitHubApps[name]
	if a == nil || a.Permissions[set] == nil {
		return nil, nil, failure(77, appNotGranted)
	}
	if b.appStopping {
		return nil, nil, unavailableBroker()
	}
	isle := cfg.byName[a.Credential]
	locked := cfg.locked(a.Credential, "github-app", lockedMessage)
	l := b.credentialLease(a.Credential)
	if l == nil || l.appKeys[a.Credential] == nil {
		return nil, nil, locked
	}
	key := l.appKeys[a.Credential]
	s := b.apps[name]
	if s == nil {
		s = &appLease{isle: isle, issued: map[*appToken]bool{}, ended: make(chan struct{})}
		if b.apps == nil {
			b.apps = map[string]*appLease{}
		}
		b.apps[name] = s
	}
	now := b.now()
	for token := range s.issued {
		if !now.Before(token.expires) {
			delete(s.issued, token)
		}
	}
	if set == appDefault {
		if t := s.cached; t != nil && t.expires.Sub(now) >= 15*time.Minute {
			return t, s, reply{}
		}
		if f := s.flight; f != nil {
			b.mu.Unlock()
			select {
			case <-f.done:
			case <-ctx.Done():
			case <-s.ended:
			}
			b.mu.Lock()
			b.expire()
			switch {
			case b.apps[name] != s:
				return nil, nil, locked
			case ctx.Err() != nil:
				return nil, nil, failure(69, appMintFailed)
			case f.err.Code != 0:
				return nil, nil, f.err
			default:
				return f.token, s, reply{}
			}
		}
		s.flight = &appMint{done: make(chan struct{})}
	}
	b.appWork.Add(1)
	b.mu.Unlock()
	token, result := b.appAPI.mint(a, set, key, b.now)
	b.mu.Lock()
	defer b.appWork.Done()
	b.expire()
	if b.apps[name] != s {
		if token.value != "" {
			b.appRevoke(name, token, result.Code == 77)
		}
		result = locked
	} else if result.Code != 0 {
		if token.value != "" {
			b.appRevoke(name, token, true)
		}
	} else if set != appDefault && ctx.Err() != nil {
		b.appRevoke(name, token, false)
		result = failure(69, appMintFailed)
	} else if set != appDefault && !maps.Equal(a.Permissions[set], b.routes.GitHubApps[name].Permissions[set]) {
		b.appRevoke(name, token, false)
		result = failure(77, appNotGranted)
	} else {
		// An older cached token may still be in use. Retain it for
		// revocation at isle end even after minting its replacement.
		s.issued[&token] = set != appDefault
		if set == appDefault {
			s.cached = &token
		}
	}
	if set == appDefault {
		f := s.flight
		s.flight = nil
		f.err = result
		f.token = &token
		close(f.done)
	}
	if result.Code != 0 {
		return nil, nil, result
	}
	return &token, s, reply{}
}

func (b *broker) finishAppCommand(name string, s *appLease, t *appToken) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if s.issued[t] {
		delete(s.issued, t)
		b.appRevoke(name, *t, false)
	}
}

func (b *broker) appStatusLocked(cfg storeConfig, name string) (*appStatus, reply) {
	a := cfg.GitHubApps[name]
	if a == nil {
		return nil, failure(77, appNotGranted)
	}
	isle := cfg.byName[a.Credential]
	out := &appStatus{Route: "githubApps." + name, Isle: isle, State: "locked", Overrides: cfg.appOverrides(a)}
	if fail, ok := b.appFailures[name]; ok {
		out.Failure = &fail
	}
	l := b.credentialLease(a.Credential)
	if l == nil || l.appKeys[a.Credential] == nil {
		return out, cfg.locked(a.Credential, "github-app", lockedMessage)
	}
	deadline := l.expires.UTC()
	out.State, out.Expires = "unlocked", &deadline
	if s := b.apps[name]; s != nil {
		if t := s.cached; t != nil && t.expires.After(b.now()) {
			expiry := t.expires.UTC()
			out.TokenUntil = &expiry
		}
		for t, command := range s.issued {
			if command && t.expires.After(b.now()) {
				out.Commands++
			}
		}
	}
	return out, reply{}
}
