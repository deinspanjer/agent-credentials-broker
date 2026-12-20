package main

import (
	"maps"
	"slices"

	brokerconfig "github.com/deinspanjer/agent-credentials-broker/internal/config"
)

// The shell generator gets only the public routing projection of the daemon's
// validated config. Loading it neither opens a store nor resolves tools.
type shellGrant struct {
	Host, Route, PublicKey  string
	Repositories, Overrides []string
	GistGitCredential       bool
	Commit                  *brokerconfig.CommitIdentity
}

func shellGrants(path, home string) ([]shellGrant, error) {
	cfg, err := loadConfig(path, storeTypes)
	if err != nil {
		return nil, err
	}
	keys := cfg.signingKeys(home)
	pub := func(credential string) string {
		if path := keys[credential]; path != "" {
			return path + ".pub"
		}
		return ""
	}
	grants := []shellGrant{}
	for _, name := range slices.Sorted(maps.Keys(cfg.GitHubApps)) {
		r := cfg.GitHubApps[name]
		route := "githubApps." + name
		grants = append(grants, shellGrant{Host: "github.com", Route: route, Repositories: r.Repositories,
			PublicKey: "unsigned:" + route, Commit: &r.Commit, Overrides: cfg.appOverrides(r)})
	}
	for _, name := range slices.Sorted(maps.Keys(cfg.GitHubIdentities)) {
		r := cfg.GitHubIdentities[name]
		grants = append(grants, shellGrant{Host: "github.com", Route: "githubIdentities." + name,
			Repositories: r.GitCredentialRepositories, GistGitCredential: r.GistGitCredential, PublicKey: pub(r.SigningCredential)})
	}
	if r := cfg.BitbucketGit; r != nil {
		grants = append(grants, shellGrant{Host: "bitbucket.org", Route: "bitbucketGit", Repositories: r.Repositories, PublicKey: pub(r.SigningCredential)})
	}
	return grants, nil
}
