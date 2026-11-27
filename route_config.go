package main

import (
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
)

// The shell generator gets only the public routing projection of the daemon's
// validated config. Loading it neither opens a store nor resolves tools.
type shellGrant struct {
	Host              string          `json:"host"`
	Route             string          `json:"route"`
	Owner             string          `json:"owner,omitempty"`
	Repositories      []string        `json:"repositories"`
	GistGitCredential bool            `json:"gistGitCredential,omitempty"`
	PublicKey         string          `json:"publicKey,omitempty"`
	Commit            *commitIdentity `json:"commitIdentity,omitempty"`
	Overrides         []string        `json:"overrides,omitempty"`
}

func printShellGrants(path, home string, out, stderr io.Writer) int {
	cfg, err := loadConfig(path, storeTypes)
	if err != nil {
		fmt.Fprintln(stderr, "cannot validate broker config.json")
		return 78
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
	if r := cfg.GitHubIdentity; r != nil {
		grants = append(grants, shellGrant{Host: "github.com", Route: "githubIdentity", Owner: r.Login,
			Repositories: r.GitCredentialRepositories, GistGitCredential: r.GistGitCredential || cfg.upstreamGrantsGist(),
			PublicKey: pub(cfg.GitSigningCredential)})
	}
	for name, r := range cfg.GitHubIdentities {
		grants = append(grants, shellGrant{Host: "github.com", Route: "githubIdentities." + name, Owner: r.owner(),
			Repositories: r.GitCredentialRepositories, GistGitCredential: r.GistGitCredential, PublicKey: pub(r.SigningCredential)})
	}
	if r := cfg.BitbucketGit; r != nil {
		grants = append(grants, shellGrant{Host: "bitbucket.org", Route: "bitbucketGit", Repositories: r.Repositories, PublicKey: pub(r.SigningCredential)})
	}
	if json.NewEncoder(out).Encode(grants) != nil {
		return 74
	}
	return 0
}

// Only normalized public targets leave this offline process. Read raw URLs
// from a pipe rather than from the command line; they may embed passwords.
func normalizeShellRemotes(in io.Reader, out io.Writer) int {
	const limit = 4 << 20
	raw, err := io.ReadAll(io.LimitReader(in, limit+1))
	defer clear(raw)
	var urls []string
	if err != nil || len(raw) > limit || json.Unmarshal(raw, &urls) != nil {
		return 64
	}
	type target struct {
		Host string `json:"host"`
		Repo string `json:"repo"`
	}
	targets := make([]*target, len(urls))
	for i, raw := range urls {
		if strings.HasPrefix(strings.ToLower(raw), "http://") {
			continue // Checkout routing recognizes HTTPS and SSH.
		}
		if host, repo := providerRemote(raw); repo != "" {
			targets[i] = &target{host, repo}
		}
	}
	if json.NewEncoder(out).Encode(targets) != nil {
		return 74
	}
	return 0
}
