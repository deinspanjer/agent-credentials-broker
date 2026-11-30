package config

import (
	"maps"
	"os/user"
	"slices"
	"strconv"
	"strings"
)

var userHome = func() (string, error) {
	u, err := user.Current()
	if err != nil {
		return "", err
	}
	return u.HomeDir, nil
}

type signer struct {
	Signing
	at path
}

func (c *Config) signers() []signer {
	var out []signer
	for _, name := range slices.Sorted(maps.Keys(c.GitHubIdentities)) {
		out = append(out, signer{c.GitHubIdentities[name].Signing, path{"githubIdentities", name}})
	}
	if c.BitbucketGit != nil {
		out = append(out, signer{c.BitbucketGit.Signing, path{"bitbucketGit"}})
	}
	return out
}

// relations checks what the schema cannot: cross-references, uniqueness,
// overlaps, credential roles, and signing pairs. It reports every failure.
func relations(c *Config, home func() (string, error)) []Failure {
	var out []Failure
	report := func(rule string, p path) { out = append(out, failure(rule, p)) }

	byName := map[string]*Isle{}
	for _, isle := range c.Isles {
		for _, name := range slices.Sorted(maps.Keys(isle.Fields)) {
			if byName[name] != nil {
				report(ruleMappingDup, path{"stores", isle.Store, "isles", isle.Name, "fields", name})
				continue
			}
			byName[name] = isle
		}
	}
	mapped := func(name string, p path) {
		if byName[name] == nil {
			report(ruleUnmapped, p)
		}
	}
	routes := slices.Sorted(maps.Keys(c.GitHubIdentities))
	for _, name := range routes {
		r, p := c.GitHubIdentities[name], path{"githubIdentities", name}
		mapped(r.Credential, p.with("credential"))
		if r.UpstreamCredential != "" {
			mapped(r.UpstreamCredential, p.with("upstreamCredential"))
		}
	}
	for _, s := range c.signers() {
		if s.SigningCredential != "" {
			mapped(s.SigningCredential, s.at.with("signingCredential"))
		}
	}
	apps := slices.Sorted(maps.Keys(c.GitHubApps))
	for _, name := range apps {
		mapped(c.GitHubApps[name].Credential, path{"githubApps", name, "credential"})
	}
	if r := c.BitbucketRead; r != nil {
		mapped(r.Credential, path{"bitbucketRead", "credential"})
	}
	if r := c.BitbucketGit; r != nil {
		mapped(r.Credential, path{"bitbucketGit", "credential"})
	}

	// The two grant lists are independent. A wildcard overlaps any grant for
	// its owner, but repeats within one route are harmless.
	type grant struct{ route, repo string }
	seen := [2]map[string][]grant{{}, {}}
	lists := [2]string{"gitRepositories", "gitCredentialRepositories"}
	gist := false
	for _, name := range routes {
		r, p := c.GitHubIdentities[name], path{"githubIdentities", name}
		if r.GistGitCredential {
			if gist {
				report(ruleGistOverlap, p.with("gistGitCredential"))
			}
			gist = true
		}
		for i, list := range [2][]string{r.GitRepositories, r.GitCredentialRepositories} {
			for j, repo := range list {
				repo = strings.ToLower(repo)
				owner, _, _ := strings.Cut(repo, "/")
				pattern := owner + "/*"
				if slices.ContainsFunc(seen[i][owner], func(prior grant) bool {
					return prior.route != name && (repo == prior.repo || repo == pattern || prior.repo == pattern)
				}) {
					report(ruleRouteOverlap, p.with(lists[i], strconv.Itoa(j)))
				}
				seen[i][owner] = append(seen[i][owner], grant{name, repo})
			}
		}
		for j, repo := range r.UpstreamRepositories {
			if r.Grants(repo, GitCredential) {
				report(ruleUpstreamGrant, p.with("upstreamRepositories", strconv.Itoa(j)))
			}
		}
	}
	appRepos := map[string]string{}
	for _, name := range apps {
		a := c.GitHubApps[name]
		first, _, _ := strings.Cut(a.Repositories[0], "/")
		for j, entry := range a.Repositories {
			p := path{"githubApps", name, "repositories", strconv.Itoa(j)}
			repo := strings.ToLower(entry)
			owner, _, _ := strings.Cut(repo, "/")
			if !strings.EqualFold(owner, first) {
				report(ruleGrantOwner, p)
			}
			if prior := appRepos[repo]; prior == "" {
				appRepos[repo] = name
			} else if prior != name {
				report(ruleAppOverlap, p)
			}
			for _, byOwner := range seen {
				if slices.ContainsFunc(byOwner[owner], func(g grant) bool { return g.repo == repo }) {
					report(ruleAppRoute, p)
					break
				}
			}
		}
	}

	// A shared name is also a shared locator, so a place that shares a name
	// reports only the name. An unmapped name has no locator to share.
	named := map[string]bool{}
	roleConflicts(c, func(name string) Locator { return Locator{Field: name} }, func(p path) {
		named[p.String()] = true
		report(ruleCredentialRole, p)
	})
	roleConflicts(c, func(name string) Locator {
		if isle := byName[name]; isle != nil {
			return isle.Locator(name)
		}
		return Locator{Kind: "unmapped", Field: name}
	}, func(p path) {
		if !named[p.String()] {
			report(ruleLocatorRole, p)
		}
	})

	keys, credentials := map[string]string{}, map[string]string{}
	homeDir, homeChecked := "", false
	for _, s := range c.signers() {
		if s.SigningCredential == "" {
			continue
		}
		if strings.HasPrefix(s.SigningKey, "~/") && !homeChecked {
			homeChecked = true
			dir, err := home()
			if err != nil {
				report(ruleAccountHome, nil)
				break
			}
			homeDir = dir
		}
		key, cred := ResolveSigningKey(homeDir, s.SigningKey), s.SigningCredential
		switch {
		case keys[cred] != "" && keys[cred] != key:
			report(ruleSignerConflict, s.at.with("signingKey"))
		case credentials[key] != "" && credentials[key] != cred:
			report(ruleSignerConflict, s.at.with("signingCredential"))
		default:
			keys[cred], credentials[key] = key, cred
		}
	}
	return out
}

// roleConflicts reports a credential that serves roles that cannot share it.
// Ordinary tokens may serve several grants for the same provider account. A
// classic token is its route's alone, so two routes cannot name one
// upstreamCredential.
func roleConflicts(c *Config, binding func(string) Locator, conflict func(path)) {
	used := map[Locator]bool{}
	accounts := map[Locator]ProviderAccount{}
	c.tokenAccounts(func(name string, account ProviderAccount, p path) {
		key := binding(name)
		if old, exists := accounts[key]; exists {
			if old.Provider != account.Provider || old.Account != "" && account.Account != "" && old.Account != account.Account {
				conflict(p)
			}
			if account.Account == "" {
				account = old
			}
		}
		accounts[key], used[key] = account, true
	})
	for _, name := range slices.Sorted(maps.Keys(c.GitHubIdentities)) {
		r := c.GitHubIdentities[name]
		if r.UpstreamCredential == "" {
			continue
		}
		key := binding(r.UpstreamCredential)
		if used[key] {
			conflict(path{"githubIdentities", name, "upstreamCredential"})
		}
		used[key] = true
	}
	signingNames := map[Locator]string{}
	for _, s := range c.signers() {
		name := s.SigningCredential
		if name == "" {
			continue
		}
		key := binding(name)
		if used[key] || signingNames[key] != "" && signingNames[key] != name {
			conflict(s.at.with("signingCredential"))
			continue
		}
		signingNames[key] = name
	}
	for key := range signingNames {
		used[key] = true
	}
	for _, name := range slices.Sorted(maps.Keys(c.GitHubApps)) {
		key := binding(c.GitHubApps[name].Credential)
		if used[key] {
			conflict(path{"githubApps", name, "credential"})
		}
		used[key] = true
	}
}
