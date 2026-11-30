package main

import (
	"context"
	"encoding/base64"
	"errors"
	"os/exec"
	"regexp"
	"strings"
)

var githubRepo = regexp.MustCompile(`^([A-Za-z0-9][A-Za-z0-9-]*)/([A-Za-z0-9_.-]+)$`)
var githubLogin = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,38}$`)
var headLine = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64})\tHEAD\n$`)

func ownedGitHubRepo(repo, owner string) bool {
	parts := githubRepo.FindStringSubmatch(repo)
	return parts != nil && strings.EqualFold(parts[1], owner) && parts[2] != "." && parts[2] != ".."
}

func matchesRepo(repo, owner string, repositories []string, wildcard bool) bool {
	for _, allowed := range repositories {
		if strings.EqualFold(allowed, repo) || wildcard && strings.EqualFold(allowed, owner+"/*") {
			return true
		}
	}
	return false
}

type gitGrant uint8

const (
	gitRead gitGrant = iota
	gitCredential
)

// A grant names its owner: OWNER/REPO, or OWNER/* for every repository of OWNER.
func (r githubRoute) grants(repo string, grant gitGrant) bool {
	owner, _, _ := strings.Cut(repo, "/")
	lists := [2][]string{r.GitRepositories, r.GitCredentialRepositories}
	return validTarget(repo) && matchesRepo(repo, owner, lists[grant], true)
}

func (c config) gitIdentity(repo string, grant gitGrant) (credential, login string) {
	for _, r := range c.GitHubIdentities {
		if r.grants(repo, grant) {
			return r.Credential, r.Login
		}
	}
	return "", ""
}

// The gist grant releases only the classic token of the one route that opts in.
func (c config) gistGitIdentity() (credential, login string) {
	for _, r := range c.GitHubIdentities {
		if r.gist() {
			return r.UpstreamCredential, r.Login
		}
	}
	return "", ""
}

// githubRouteFor selects the route a command names, or the only route.
func (c config) githubRouteFor(name string) (*githubRoute, reply) {
	if name != "" {
		if r := c.GitHubIdentities[name]; r != nil {
			return r, reply{}
		}
		return nil, failure(77, "unknown GitHub route")
	}
	switch len(c.GitHubIdentities) {
	case 0:
		return nil, failure(77, "no GitHub route in config.json")
	case 1:
		for _, r := range c.GitHubIdentities {
			return r, reply{}
		}
	}
	return nil, failure(64, "config.json has several GitHub routes; name one")
}

func (c config) validateGitHubGrants(fields map[string]string) error {
	// The two lists are independent grants. A wildcard overlaps any grant
	// for its owner, but repeats within a single route are harmless.
	type grantOwner struct {
		route string
		repo  string
	}
	seen := [2]map[string][]grantOwner{{}, {}}
	const invalidGrant = configDiagnostic("githubIdentities grants must be OWNER/REPO or OWNER/*")
	gistGranted := false
	for name, r := range c.GitHubIdentities {
		if !validIsleName(name) || r == nil || !githubLogin.MatchString(r.Login) || fields[r.Credential] == "" {
			return configDiagnostic("githubIdentities needs valid names, GitHub logins and mapped credentials")
		}
		if r.UpstreamCredential == "" && (r.UpstreamRepositories != nil || r.GistGitCredential != nil) {
			return configDiagnostic("upstreamRepositories and gistGitCredential need upstreamCredential on the same route")
		}
		if r.UpstreamCredential != "" && fields[r.UpstreamCredential] == "" {
			return configDiagnostic("upstreamCredential needs a configured credential")
		}
		if r.gist() {
			if gistGranted {
				return configDiagnostic("gistGitCredential can be enabled for only one GitHub route")
			}
			gistGranted = true
		}
		for i, list := range [2][]string{r.GitRepositories, r.GitCredentialRepositories} {
			for _, repo := range list {
				candidate := repo
				if owner, wildcard := strings.CutSuffix(repo, "/*"); wildcard {
					candidate = owner + "/repo"
				}
				if !validTarget(candidate) {
					return invalidGrant
				}
				repo = strings.ToLower(repo)
				owner, _, _ := strings.Cut(repo, "/")
				pattern := owner + "/*"
				for _, prior := range seen[i][owner] {
					if prior.route != name && (repo == prior.repo || repo == pattern || prior.repo == pattern) {
						return configDiagnostic("GitHub repository grants overlap across routes")
					}
				}
				seen[i][owner] = append(seen[i][owner], grantOwner{name, repo})
			}
		}
		for _, repo := range r.UpstreamRepositories {
			if !validTarget(repo) {
				return configDiagnostic("upstreamRepositories must be OWNER/REPO")
			}
			if r.grants(repo, gitCredential) {
				return configDiagnostic("upstreamRepositories cannot list a repository that the route's gitCredentialRepositories grant")
			}
		}
	}
	appRepos := map[string]string{}
	for name, app := range c.GitHubApps {
		if app == nil {
			continue // App shape validation reports this.
		}
		for _, entry := range app.Repositories {
			repo := strings.ToLower(entry)
			if prior := appRepos[repo]; prior != "" && prior != name {
				return configDiagnostic("GitHub App repository grants overlap")
			}
			appRepos[repo] = name
			owner, _, _ := strings.Cut(repo, "/")
			for _, byOwner := range seen {
				for _, g := range byOwner[owner] {
					if g.repo == repo {
						return configDiagnostic("GitHub App repository overlaps an exact route grant")
					}
				}
			}
		}
	}
	return nil
}

// Fixed read operation. No checkout, user URL rewrites, helper chain, inherited
// tracing or shell. Git receives the header in its environment, never argv.
func gitRemoteHead(ctx context.Context, token, repo string) (string, error) {
	url := "https://github.com/" + repo + ".git"
	cmd := exec.CommandContext(ctx, "/usr/bin/git", "-c", "credential.helper=", "-c", "http.followRedirects=false",
		"--config-env=http."+url+".extraHeader=AGENT_CREDENTIALS_BROKER_GIT_AUTH", "ls-remote", "--exit-code", url, "HEAD")
	cmd.Dir = "/"
	cmd.Env = []string{"PATH=/usr/bin:/bin", "HOME=/dev/null", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_TERMINAL_PROMPT=0", "GIT_ALLOW_PROTOCOL=https",
		"AGENT_CREDENTIALS_BROKER_GIT_AUTH=Authorization: Basic " + base64.StdEncoding.EncodeToString([]byte("x-access-token:"+token))}
	out, err := cmd.Output()
	if err != nil {
		return "", errors.New("Git could not read remote HEAD; check repository access or whether HEAD exists")
	}
	match := headLine.FindSubmatch(out)
	if match == nil {
		return "", errors.New("Git returned an unexpected remote HEAD")
	}
	return string(match[1]), nil
}
