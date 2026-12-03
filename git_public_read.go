package main

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"

	brokerconfig "github.com/deinspanjer/agent-credentials-broker/internal/config"
	"github.com/deinspanjer/agent-credentials-broker/internal/daemon"
)

const publicReadRefused = "agent-credentials-broker: no matching fork route authorizes this public upstream read."

// No credential is requested or returned on this endpoint, even for a granted fork.
func (b *broker) serveGitPublicRead(w http.ResponseWriter, h *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	q := h.URL.Query()
	fork, target, route := q.Get("fork"), q.Get("target"), q.Get("route")
	b.mu.Lock()
	defer b.mu.Unlock()
	b.expire()
	cfg := b.operationRoutes()
	targetCredential, _ := cfg.gitIdentity(target, brokerconfig.GitCredential)
	if !brokerconfig.ValidRepo(fork) || !brokerconfig.ValidRepo(target) || targetCredential != "" || cfg.appForRepo(target) != "" {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	var binding string
	if app := cfg.appForRepo(fork); app != "" {
		if route == "githubApps."+app {
			binding = cfg.GitHubApps[app].Credential
		}
	} else if name, ok := strings.CutPrefix(route, "githubIdentities."); ok {
		if identity := cfg.GitHubIdentities[name]; identity != nil && identity.Grants(fork, brokerconfig.GitCredential) {
			binding = identity.Credential
		}
	}
	if binding == "" {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	if b.credentialLease(binding) == nil {
		w.Header().Set("X-Broker-Isle", cfg.locked(binding, "git-public-read", lockedMessage).Isle)
		w.WriteHeader(http.StatusLocked)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func runGitPublicRead(dir, route, fork, target, action string) int {
	if action == "store" || action == "erase" {
		_, _ = io.Copy(io.Discard, io.LimitReader(os.Stdin, gitCredentialLimit))
		return 0
	}
	deny := func(message string) int {
		fmt.Fprintln(os.Stderr, message)
		fmt.Print("quit=true\n\n")
		return 0
	}
	data, err := io.ReadAll(io.LimitReader(os.Stdin, 32769))
	defer clear(data)
	host, repo := gitTarget(string(data))
	if action != "get" || err != nil || len(data) > 32768 || host != "github.com" || !strings.EqualFold(repo, target) {
		return deny(publicReadRefused)
	}
	client, err := daemon.Client(dir)
	if err != nil {
		return deny(brokerNotRunning)
	}
	q := url.Values{"route": {route}, "fork": {fork}, "target": {target}}
	res, err := daemon.Post(client, "/git-public-read?"+q.Encode(), "text/plain", nil, false)
	if err == daemon.ErrUnsupported {
		return deny(daemon.VersionMismatch)
	}
	if err != nil {
		return deny(brokerNotRunning)
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusNoContent:
		fmt.Print("username=\npassword=\n\n")
		return 0
	case http.StatusLocked:
		return deny(operationError(reply{Code: 75, Error: lockedMessage, Isle: res.Header.Get("X-Broker-Isle")}))
	case http.StatusForbidden:
		return deny(publicReadRefused)
	default:
		return deny("agent-credentials-broker: invalid broker response.")
	}
}
