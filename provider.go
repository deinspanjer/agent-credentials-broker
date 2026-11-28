package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"os/user"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

type config struct {
	Stores               orderedSettings           `json:"stores"`
	LeaseHours           int64                     `json:"leaseHours,omitempty"`
	Tools                map[string]string         `json:"tools,omitempty"`
	GitHubUpstream       *upstreamRoute            `json:"githubUpstream,omitempty"`
	GitHubIdentity       *identityRoute            `json:"githubIdentity,omitempty"`
	GitHubIdentities     map[string]*namedIdentity `json:"githubIdentities,omitempty"`
	GitHubApps           map[string]*appRoute      `json:"githubApps,omitempty"`
	BitbucketRead        *bitbucketRoute           `json:"bitbucketRead,omitempty"`
	BitbucketGit         *bitbucketGitRoute        `json:"bitbucketGit,omitempty"`
	GitSigningCredential string                    `json:"gitSigningCredential,omitempty"`
	GitSigningKey        string                    `json:"gitSigningKey,omitempty"`
}

type identityRoute struct {
	Credential                string   `json:"credential"`
	Login                     string   `json:"login"`
	GitRepositories           []string `json:"gitRepositories,omitempty"`
	GitCredentialRepositories []string `json:"gitCredentialRepositories,omitempty"`
	GistGitCredential         bool     `json:"gistGitCredential,omitempty"`
}

type namedIdentity struct {
	Credential                string   `json:"credential"`
	Login                     string   `json:"login"`
	Owner                     string   `json:"owner,omitempty"`
	GitRepositories           []string `json:"gitRepositories,omitempty"`
	GitCredentialRepositories []string `json:"gitCredentialRepositories,omitempty"`
	GistGitCredential         bool     `json:"gistGitCredential,omitempty"`
	signingRoute
}

type signingRoute struct {
	SigningCredential string  `json:"signingCredential,omitempty"`
	SigningKey        *string `json:"signingKey,omitempty"`
}

func (r namedIdentity) owner() string {
	if r.Owner == "" {
		return r.Login
	}
	return r.Owner
}

func (c config) validateRoutes(fields map[string]string, account func() (*user.User, error)) error {
	if r := c.GitHubIdentity; r != nil && fields[r.Credential] == "" {
		return configDiagnostic("github-identity")
	}
	if r := c.GitHubUpstream; r != nil && !r.valid(c.GitHubIdentity, fields) {
		return configDiagnostic("github-upstream")
	}
	if c.GitSigningCredential != "" && fields[c.GitSigningCredential] == "" {
		return configDiagnostic("personal-signing-credential")
	}
	if r := c.BitbucketRead; r != nil && fields[r.Credential] == "" {
		return configDiagnostic("bitbucket-read")
	}
	if r := c.BitbucketGit; r != nil && fields[r.Credential] == "" {
		return configDiagnostic("bitbucket-git")
	}
	if err := c.validateGitHubGrants(fields); err != nil {
		return err
	}
	if err := c.validateApps(fields); err != nil {
		return err
	}
	if err := c.validateCredentialBindings(func(name string) storeLocator {
		return storeLocator{field: name}
	}, incompatibleCredentialRoles); err != nil {
		return err
	}
	if len(c.GitHubIdentities) == 0 && c.BitbucketGit == nil {
		return nil
	}
	u, err := account()
	if err != nil {
		return configDiagnostic("account-home")
	}
	return c.validateSigningRoutes(fields, u.HomeDir)
}

type providerAccount struct {
	provider, account string
}

func (c config) tokenAccounts(visit func(string, providerAccount)) {
	if c.GitHubIdentity != nil {
		visit(c.GitHubIdentity.Credential, providerAccount{"github", strings.ToLower(c.GitHubIdentity.Login)})
	}
	for _, r := range c.GitHubIdentities {
		visit(r.Credential, providerAccount{"github", strings.ToLower(r.Login)})
	}
	if c.BitbucketGit != nil {
		visit(c.BitbucketGit.Credential, providerAccount{"bitbucket", strings.ToLower(c.BitbucketGit.Email)})
	}
	if c.BitbucketRead != nil {
		visit(c.BitbucketRead.Credential, providerAccount{"bitbucket", strings.ToLower(c.BitbucketRead.Email)})
	}
}

// Ordinary tokens may serve several grants for the same provider account.
func (c config) validateCredentialBindings(binding func(string) storeLocator, conflict configDiagnostic) error {
	used := map[storeLocator]bool{}
	accounts := map[storeLocator]providerAccount{}
	incompatible := false
	c.tokenAccounts(func(name string, account providerAccount) {
		key := binding(name)
		if old, exists := accounts[key]; exists {
			if old.provider != account.provider || old.account != "" && account.account != "" && old.account != account.account {
				incompatible = true
			}
			if account.account == "" {
				account = old
			}
		}
		accounts[key], used[key] = account, true
	})
	if incompatible {
		return conflict
	}
	if r := c.GitHubUpstream; r != nil {
		key := binding(r.Credential)
		if used[key] {
			return conflict
		}
		used[key] = true
	}

	signers := c.workSigningRoutes()
	signers = append(signers, signingRoute{SigningCredential: c.GitSigningCredential})
	signingNames := map[storeLocator]string{}
	for _, signer := range signers {
		name := signer.SigningCredential
		if name == "" {
			continue
		}
		key := binding(name)
		if used[key] || signingNames[key] != "" && signingNames[key] != name {
			return conflict
		}
		signingNames[key] = name
	}
	for key := range signingNames {
		used[key] = true
	}
	for _, r := range c.GitHubApps {
		key := binding(r.Credential)
		if used[key] {
			return conflict
		}
		used[key] = true
	}
	return nil
}

// Purpose identifies the consumer and its identity, not the set of repositories
// it can reach. Editing a grant does not repurpose a token.
func (c config) credentialPurposes(home string) map[string]string {
	list := map[string][]string{}
	add := func(name string, parts ...string) { list[name] = append(list[name], strings.Join(parts, "\x00")) }
	c.tokenAccounts(func(name string, a providerAccount) { add(name, a.provider, a.account) })
	if c.BitbucketRead != nil {
		add(c.BitbucketRead.Credential, "bitbucket-read", c.BitbucketRead.Format)
	}
	if c.BitbucketGit != nil {
		add(c.BitbucketGit.Credential, "bitbucket-git", c.BitbucketGit.Format)
	}
	if c.GitHubUpstream != nil {
		add(c.GitHubUpstream.Credential, "upstream", strings.ToLower(c.GitHubIdentity.Login))
		if c.upstreamGrantsGist() {
			add(c.GitHubUpstream.Credential, "upstream-gist-git")
		}
	}
	for name, path := range c.signingKeys(home) {
		add(name, "signer", path)
	}
	for _, app := range c.GitHubApps {
		add(app.Credential, "app", strconv.FormatInt(app.AppID, 10),
			strconv.FormatInt(app.Installation, 10), app.ClientID)
	}
	out := make(map[string]string, len(list))
	for name, purposes := range list {
		slices.Sort(purposes)
		out[name] = strings.Join(slices.Compact(purposes), "\x01")
	}
	return out
}

func loadConfig(path string, constructors map[string]storeType) (storeConfig, error) {
	var cfg config
	raw, err := os.ReadFile(path)
	if err != nil {
		return storeConfig{}, configDiagnostic("config-open")
	}
	schema, err := schemaFor(constructors)
	if err != nil {
		return storeConfig{}, err
	}
	if err := schema.validate(raw); err != nil {
		return storeConfig{}, err
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return storeConfig{}, invalidConfig
	}
	return cfg.configureIsles(constructors)
}

func (c config) signingKey(home string) string {
	if c.GitSigningKey == "" {
		return filepath.Join(home, ".ssh", "agent_credentials_broker_signing")
	}
	return resolveSigningKey(home, c.GitSigningKey)
}

func resolveSigningKey(home, key string) string {
	if path, ok := strings.CutPrefix(key, "~/"); ok {
		return filepath.Join(home, path)
	}
	return filepath.Clean(key)
}

func (c config) workSigningRoutes() []signingRoute {
	routes := make([]signingRoute, 0, len(c.GitHubIdentities)+1)
	for _, r := range c.GitHubIdentities {
		routes = append(routes, r.signingRoute)
	}
	if c.BitbucketGit != nil {
		routes = append(routes, c.BitbucketGit.signingRoute)
	}
	return routes
}

func (c config) validateSigningRoutes(fields map[string]string, home string) error {
	keys, credentials := map[string]string{}, map[string]string{}
	for _, r := range c.workSigningRoutes() {
		if r.SigningCredential == "" && r.SigningKey == nil {
			continue
		}
		if fields[r.SigningCredential] == "" {
			return configDiagnostic("work-signing")
		}
		key, cred := resolveSigningKey(home, *r.SigningKey), r.SigningCredential
		if cred == c.GitSigningCredential || key == c.signingKey(home) {
			return configDiagnostic("signing-personal-conflict")
		}
		if keys[cred] != "" && keys[cred] != key || credentials[key] != "" && credentials[key] != cred {
			return configDiagnostic("signing-pair-conflict")
		}
		keys[cred], credentials[key] = key, cred
	}
	return nil
}

func (c config) signingKeys(home string) map[string]string {
	keys := make(map[string]string)
	if c.GitSigningCredential != "" {
		keys[c.GitSigningCredential] = c.signingKey(home)
	}
	for _, r := range c.workSigningRoutes() {
		if r.SigningCredential != "" {
			keys[r.SigningCredential] = resolveSigningKey(home, *r.SigningKey)
		}
	}
	return keys
}

// Identity is the first consumer. Its URL, method, and output are fixed.
func identity(ctx context.Context, token, expectedLogin string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.github.com/user", nil)
	if err != nil {
		return errors.New("cannot construct GitHub identity request")
	}
	req.Header.Set("Authorization", "Bearer "+token)
	client := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return errors.New("GitHub identity request did not complete")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return errors.New("GitHub rejected the identity check: " + http.StatusText(resp.StatusCode))
	}
	var result struct{ Login string }
	if json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&result) != nil || !strings.EqualFold(result.Login, expectedLogin) {
		return errors.New("GitHub did not confirm the expected account")
	}
	return nil
}
