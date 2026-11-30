package main

import (
	"context"
	"encoding/base64"
	"errors"
	"os/exec"
	"regexp"

	brokerconfig "github.com/deinspanjer/agent-credentials-broker/internal/config"
)

var githubLogin = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,38}$`)
var headLine = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64})\tHEAD\n$`)

func (c config) gitIdentity(repo string, grant brokerconfig.GitGrant) (credential, login string) {
	for _, r := range c.GitHubIdentities {
		if r.Grants(repo, grant) {
			return r.Credential, r.Login
		}
	}
	return "", ""
}

// The gist grant releases only the classic token of the one route that opts in.
func (c config) gistGitIdentity() (credential, login string) {
	for _, r := range c.GitHubIdentities {
		if r.GistGitCredential {
			return r.UpstreamCredential, r.Login
		}
	}
	return "", ""
}

// githubRouteFor selects the route a command names, or the only route.
func (c config) githubRouteFor(name string) (*brokerconfig.GitHubRoute, reply) {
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
