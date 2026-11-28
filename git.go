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

func permitsRepo(repo, owner string, repositories []string, wildcard bool) bool {
	if !ownedGitHubRepo(repo, owner) {
		return false
	}
	return matchesRepo(repo, owner, repositories, wildcard)
}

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

func (c config) gitIdentity(repo string, grant gitGrant) (credential, login string) {
	if r := c.GitHubIdentity; r != nil {
		lists := [2][]string{r.GitRepositories, r.GitCredentialRepositories}
		if permitsRepo(repo, r.Login, lists[grant], false) {
			return r.Credential, r.Login
		}
	}
	for _, r := range c.GitHubIdentities {
		lists := [2][]string{r.GitRepositories, r.GitCredentialRepositories}
		if permitsRepo(repo, r.owner(), lists[grant], true) {
			return r.Credential, r.Login
		}
	}
	return "", ""
}

func (c config) upstreamGrantsGist() bool {
	return c.GitHubUpstream != nil && c.GitHubUpstream.GistGitCredential
}

func (c config) gistGitIdentity() (credential, login string) {
	if c.upstreamGrantsGist() {
		return c.GitHubUpstream.Credential, c.GitHubIdentity.Login
	}
	if r := c.GitHubIdentity; r != nil && r.GistGitCredential {
		return r.Credential, r.Login
	}
	for _, r := range c.GitHubIdentities {
		if r.GistGitCredential {
			return r.Credential, r.Login
		}
	}
	return "", ""
}

func (c config) validateGitHubGrants(fields map[string]string) error {
	// The two lists are independent grants. A wildcard overlaps any grant
	// for its owner, but repeats within a single identity are harmless.
	type grantOwner struct {
		identity string
		repo     string
	}
	seen := [2]map[string][]grantOwner{{}, {}}
	const duplicateGistGrant = configDiagnostic("github-gist-overlap")
	gistGranted := c.upstreamGrantsGist()
	if r := c.GitHubIdentity; r != nil {
		if gistGranted && r.GistGitCredential {
			return duplicateGistGrant
		}
		gistGranted = gistGranted || r.GistGitCredential
		owner := strings.ToLower(r.Login)
		for i, list := range [2][]string{r.GitRepositories, r.GitCredentialRepositories} {
			for _, repo := range list {
				repoOwner, _, _ := strings.Cut(repo, "/")
				if !strings.EqualFold(repoOwner, r.Login) {
					return configDiagnostic("github-personal-grant")
				}
				seen[i][owner] = append(seen[i][owner], grantOwner{"", strings.ToLower(repo)})
			}
		}
	}
	for name, r := range c.GitHubIdentities {
		if fields[r.Credential] == "" {
			return configDiagnostic("github-identities")
		}
		if r.GistGitCredential {
			if gistGranted {
				return duplicateGistGrant
			}
			gistGranted = true
		}
		owner := strings.ToLower(r.owner())
		pattern := owner + "/*"
		for i, list := range [2][]string{r.GitRepositories, r.GitCredentialRepositories} {
			for _, repo := range list {
				repoOwner, _, _ := strings.Cut(repo, "/")
				if !strings.EqualFold(repoOwner, r.owner()) {
					return configDiagnostic("github-named-grant")
				}
				repo = strings.ToLower(repo)
				for _, prior := range seen[i][owner] {
					if prior.identity != name && (repo == prior.repo || repo == pattern || prior.repo == pattern) {
						return configDiagnostic("github-identity-overlap")
					}
				}
				seen[i][owner] = append(seen[i][owner], grantOwner{name, repo})
			}
		}
	}
	appRepos := map[string]string{}
	for name, app := range c.GitHubApps {
		for _, entry := range app.Repositories {
			repo := strings.ToLower(entry)
			if prior := appRepos[repo]; prior != "" && prior != name {
				return configDiagnostic("github-app-overlap")
			}
			appRepos[repo] = name
			owner, _, _ := strings.Cut(repo, "/")
			for _, byOwner := range seen {
				for _, g := range byOwner[owner] {
					if g.repo == repo {
						return configDiagnostic("github-app-identity-overlap")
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
