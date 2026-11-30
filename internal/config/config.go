// Package config reads, checks, and saves the broker's config.json with the
// broker's own rules. It opens no store and contacts no provider.
package config

import (
	"encoding/json"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// Config is a configuration that passed every check.
type Config struct {
	LeaseHours       int                     `json:"leaseHours"` // 0: the broker default
	Tools            map[string]string       `json:"tools"`
	GitHubIdentities map[string]*GitHubRoute `json:"githubIdentities"`
	GitHubApps       map[string]*AppRoute    `json:"githubApps"`
	BitbucketRead    *BitbucketRead          `json:"bitbucketRead"`
	BitbucketGit     *BitbucketGit           `json:"bitbucketGit"`
	// Isles in file order, which Work Status keeps for "Unlock all".
	Isles []*Isle `json:"-"`
}

// Isle is one isle of one store.
type Isle struct {
	Store      string          `json:"-"`
	Name       string          `json:"-"`
	LeaseHours int             `json:"leaseHours"` // 0: the configuration's lease length
	Fields     Locators        `json:"fields"`
	Settings   json.RawMessage `json:"-"` // the isle's object, for its store's constructor
}

// Locators maps each credential name to the store's locator text: a string
// as written, or a Keeper mapping such as {"custom":"LABEL"} as canonical
// JSON, so two mappings of one field compare equal.
type Locators map[string]string

func (l *Locators) UnmarshalJSON(data []byte) error {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	*l = make(Locators, len(raw))
	for name, value := range raw {
		var text string
		if json.Unmarshal(value, &text) != nil {
			var mapping map[string]string
			if err := json.Unmarshal(value, &mapping); err != nil {
				return err
			}
			canonical, err := json.Marshal(mapping)
			if err != nil {
				return err
			}
			text = string(canonical)
		}
		(*l)[name] = text
	}
	return nil
}

func (i *Isle) ID() string { return i.Store + "/" + i.Name }

// Locator names the place in a store that holds a credential.
type Locator struct{ Kind, Scope, Field string }

func (i *Isle) Locator(credential string) Locator {
	kind, scope := i.Store, i.ID()
	if t, ok := storeTypes[i.Store]; ok {
		kind, scope = t.scope(i)
	}
	return Locator{kind, scope, i.Fields[credential]}
}

// The one GitHub route shape. The daily token serves the route's own grants;
// the optional classic token serves only upstream writes and the gist grant.
type GitHubRoute struct {
	Credential                string   `json:"credential"`
	Login                     string   `json:"login"`
	GitRepositories           []string `json:"gitRepositories"`
	GitCredentialRepositories []string `json:"gitCredentialRepositories"`
	UpstreamCredential        string   `json:"upstreamCredential"`
	UpstreamRepositories      []string `json:"upstreamRepositories"` // nil: any public repository
	GistGitCredential         bool     `json:"gistGitCredential"`
	Signing
}

type Signing struct {
	SigningCredential string `json:"signingCredential"`
	SigningKey        string `json:"signingKey"`
}

type CommitIdentity struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}

type AppRoute struct {
	Credential   string                       `json:"credential"`
	AppID        int                          `json:"appId"`
	ClientID     string                       `json:"clientId"`
	Installation int                          `json:"installationId"`
	Repositories []string                     `json:"repositories"`
	Permissions  map[string]map[string]string `json:"permissionSets"`
	Commit       CommitIdentity               `json:"commitIdentity"`
}

type BitbucketRead struct {
	Credential string `json:"credential"`
	Email      string `json:"email"`
	Repository string `json:"repository"`
	Format     string `json:"format"`
}

type BitbucketGit struct {
	Credential   string   `json:"credential"`
	Repositories []string `json:"repositories"`
	Format       string   `json:"format"`
	Email        string   `json:"email"`
	Signing
}

var githubRepo = regexp.MustCompile(`^([A-Za-z0-9][A-Za-z0-9-]*)/([A-Za-z0-9_.-]+)$`)

// BitbucketRepo matches a Bitbucket Cloud workspace/repository.
var BitbucketRepo = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]*/[a-zA-Z0-9][a-zA-Z0-9_.-]*$`)

// ValidRepo reports whether repo is an exact GitHub OWNER/REPO.
func ValidRepo(repo string) bool {
	p := githubRepo.FindStringSubmatch(repo)
	return p != nil && p[2] != "." && p[2] != ".."
}

// ValidName reports whether name can name an isle, a route, or a set.
func ValidName(name string) bool {
	return name != "" && !strings.ContainsFunc(name, func(r rune) bool { return r == '/' || r < 0x20 || r == 0x7f })
}

// MatchesRepo reports whether repositories grant repo of owner, exactly or,
// with wildcard, by OWNER/*.
func MatchesRepo(repo, owner string, repositories []string, wildcard bool) bool {
	for _, allowed := range repositories {
		if strings.EqualFold(allowed, repo) || wildcard && strings.EqualFold(allowed, owner+"/*") {
			return true
		}
	}
	return false
}

type GitGrant uint8

const (
	GitRead GitGrant = iota
	GitCredential
)

// Grants reports whether the route grants repo. A grant names its owner:
// OWNER/REPO, or OWNER/* for every repository of OWNER.
func (r GitHubRoute) Grants(repo string, grant GitGrant) bool {
	owner, _, _ := strings.Cut(repo, "/")
	lists := [2][]string{r.GitRepositories, r.GitCredentialRepositories}
	return ValidRepo(repo) && MatchesRepo(repo, owner, lists[grant], true)
}

// PermitsUpstream reports whether the route's classic token may write to repo.
// A route's own grants go through its daily token, never its classic token.
func (r GitHubRoute) PermitsUpstream(repo string) bool {
	if r.UpstreamRepositories == nil {
		return true // Any verified public repository that the route does not grant.
	}
	return slices.ContainsFunc(r.UpstreamRepositories, func(s string) bool { return strings.EqualFold(s, repo) })
}

func (a *AppRoute) Permits(repo string) bool {
	return slices.ContainsFunc(a.Repositories, func(r string) bool { return strings.EqualFold(r, repo) })
}

func (r BitbucketGit) Permits(repo string) bool {
	workspace, _, _ := strings.Cut(repo, "/")
	return BitbucketRepo.MatchString(repo) && MatchesRepo(repo, workspace, r.Repositories, true)
}

// SigningRoutes lists every route's signing pair, in a fixed order.
func (c *Config) SigningRoutes() []Signing {
	var routes []Signing
	for _, s := range c.signers() {
		routes = append(routes, s.Signing)
	}
	return routes
}

// SigningKeys maps each signing credential to its key's path.
func (c *Config) SigningKeys(home string) map[string]string {
	keys := make(map[string]string)
	for _, r := range c.SigningRoutes() {
		if r.SigningCredential != "" {
			keys[r.SigningCredential] = ResolveSigningKey(home, r.SigningKey)
		}
	}
	return keys
}

func ResolveSigningKey(home, key string) string {
	if path, ok := strings.CutPrefix(key, "~/"); ok {
		return filepath.Join(home, path)
	}
	return filepath.Clean(key)
}

type ProviderAccount struct{ Provider, Account string }

// TokenAccounts visits each ordinary token with its provider account, in a
// fixed order: GitHub routes by name, then bitbucketGit and bitbucketRead.
func (c *Config) TokenAccounts(visit func(credential string, account ProviderAccount)) {
	c.tokenAccounts(func(name string, a ProviderAccount, _ path) { visit(name, a) })
}

func (c *Config) tokenAccounts(visit func(string, ProviderAccount, path)) {
	for _, name := range slices.Sorted(maps.Keys(c.GitHubIdentities)) {
		r := c.GitHubIdentities[name]
		visit(r.Credential, ProviderAccount{"github", strings.ToLower(r.Login)}, path{"githubIdentities", name, "credential"})
	}
	if r := c.BitbucketGit; r != nil {
		visit(r.Credential, ProviderAccount{"bitbucket", strings.ToLower(r.Email)}, path{"bitbucketGit", "credential"})
	}
	if r := c.BitbucketRead; r != nil {
		visit(r.Credential, ProviderAccount{"bitbucket", strings.ToLower(r.Email)}, path{"bitbucketRead", "credential"})
	}
}
