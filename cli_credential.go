package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
)

const cliCredentialInvalid = "invalid CLI credential request"
const cliCredentialUpstream = gitCredentialNotGranted + " For another owner's public repository, read with gh-agent public" +
	" (run it alone to list its forms) and post with gh-agent upstream. Do not reach it with gh api: gh api uses this checkout's credential." +
	" For CI, read the PR head commit's check runs, statuses, and Actions runs from GitHub's REST API without a credential."
const bitbucketEmailRequired = "Bitbucket CLI needs bitbucketGit.email in config.json."

type cliCredentialRequest struct {
	Host       string `json:"host"`
	Repository string `json:"repository"`
	Tool       string `json:"tool"`
	App        string `json:"app,omitempty"` // App recorded by the checkout route, if any
}

// The socket protocol keeps credentials out of the general command reply.
type cliCredentialReply struct {
	Code      int    `json:"code,omitempty"`
	Error     string `json:"error,omitempty"`
	Isle      string `json:"isle,omitempty"`
	Operation string `json:"operation,omitempty"`
	Token     string `json:"token,omitempty"`
	Account   string `json:"account,omitempty"`
	Path      string `json:"path,omitempty"`
}

func (b *broker) serveCLICredential(w http.ResponseWriter, h *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	d := json.NewDecoder(http.MaxBytesReader(w, h.Body, 4096))
	d.DisallowUnknownFields()
	var r cliCredentialRequest
	out := cliCredentialReply{Code: 64, Error: cliCredentialInvalid}
	if d.Decode(&r) == nil && d.Decode(new(any)) == io.EOF {
		out = b.cliCredential(h.Context(), r)
	}
	_ = json.NewEncoder(w).Encode(out)
}

func (b *broker) cliCredential(ctx context.Context, r cliCredentialRequest) cliCredentialReply {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.expire()
	cfg := b.operationRoutes()
	var name, account, path string
	denied := gitCredentialNotGranted
	var bb *bitbucketGitRoute
	switch {
	case r.Host == "github.com" && r.Tool == "gh" && validTarget(r.Repository):
		app := cfg.appForRepo(r.Repository)
		if r.App != "" && r.App != app {
			return cliCredentialReply{Code: 77, Error: appNotGranted}
		}
		if app != "" {
			a := cfg.GitHubApps[app]
			if l := b.active[cfg.byName[a.Credential]]; l != nil && l.appKeys[a.Credential] != nil && l.tools.gh == "" {
				return cliCredentialReply{Code: 69, Error: ghNotFound}
			}
			token, _, result := b.appIssue(ctx, cfg, app, appDefault)
			if result.Code != 0 {
				return cliCredentialReply{Code: result.Code, Error: result.Error, Isle: result.Isle, Operation: result.Operation}
			}
			return cliCredentialReply{Token: token.value, Account: a.Commit.Name, Path: b.active[cfg.byName[a.Credential]].tools.gh}
		}
		name, account = cfg.gitIdentity(r.Repository, gitCredential)
		owner, _, _ := strings.Cut(r.Repository, "/")
		if cfg.GitHubIdentity == nil || !strings.EqualFold(owner, cfg.GitHubIdentity.Login) {
			denied = cliCredentialUpstream
		}
	case r.Host == "bitbucket.org" && r.Tool == "bkt" && r.App == "" && bbRepo.MatchString(r.Repository):
		if bb = cfg.BitbucketGit; bb != nil && bb.permits(r.Repository) {
			name, account = bb.Credential, string(bb.Email)
		}
	default:
		return cliCredentialReply{Code: 64, Error: cliCredentialInvalid}
	}
	if name == "" {
		return cliCredentialReply{Code: 77, Error: denied}
	}
	l, token := b.credential(name)
	if l == nil {
		return cliCredentialReply{Code: 75, Error: lockedMessage, Isle: cfg.byName[name], Operation: r.Tool}
	}
	missing := ghNotFound
	path = l.tools.gh
	if bb != nil {
		if account == "" {
			return cliCredentialReply{Code: 77, Error: bitbucketEmailRequired}
		}
		var err error
		if token, err = bb.token(token); err != nil {
			return cliCredentialReply{Code: 77, Error: denied}
		}
		path, missing = l.tools.bkt, bktNotFound
	}
	if len(token) > 32000 || strings.ContainsAny(token, "\x00\r\n") {
		return cliCredentialReply{Code: 77, Error: denied}
	}
	if path == "" {
		return cliCredentialReply{Code: 69, Error: missing}
	}
	return cliCredentialReply{Token: token, Account: account, Path: path}
}
