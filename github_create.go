package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type upstreamRoute struct {
	Credential        string   `json:"credential"`
	Repositories      []string `json:"repositories"`
	GistGitCredential bool     `json:"gistGitCredential,omitempty"`
}

func (r upstreamRoute) valid(identity *identityRoute, fields map[string]string) bool {
	if identity == nil || fields[r.Credential] == "" {
		return false
	}
	for _, repo := range r.Repositories {
		if !validTarget(repo) || strings.EqualFold(strings.Split(repo, "/")[0], identity.Login) {
			return false
		}
	}
	return true
}
func (r upstreamRoute) permits(repo string) bool {
	if r.Repositories == nil {
		return true
	} // An explicit route may target any verified public third-party repo.
	for _, s := range r.Repositories {
		if strings.EqualFold(s, repo) {
			return true
		}
	}
	return false
}
func validTarget(repo string) bool {
	p := githubRepo.FindStringSubmatch(repo)
	return p != nil && p[2] != "." && p[2] != ".."
}

type githubWrite struct {
	kind, verb, repo, title, body, head, base string
	number                                    uint64 // zero for a create
}

var branchName = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_./-]*$`)
var issueNumber = regexp.MustCompile(`^[0-9]+$`)

func parseUpstreamWrite(args []string, login string) (githubWrite, bool) {
	var c githubWrite
	if len(args) < 2 || args[0] != "issue" && args[0] != "pr" {
		return c, false
	}
	c.kind, c.verb = args[0], args[1]
	firstFlag := 2
	switch c.verb {
	case "comment", "edit":
		if len(args) != 7 || !issueNumber.MatchString(args[2]) {
			return c, false
		}
		n, err := strconv.ParseUint(args[2], 10, 64)
		if err != nil || n == 0 {
			return c, false
		}
		c.number, firstFlag = n, 3
	case "create":
		if !(c.kind == "issue" && len(args) == 8 || c.kind == "pr" && len(args) == 12) {
			return c, false
		}
	default:
		return c, false
	}
	m := map[string]string{}
	for i := firstFlag; i < len(args); i += 2 {
		k, v := args[i], args[i+1]
		if k == "-R" && c.verb == "create" {
			k = "--repo"
		}
		if _, dup := m[k]; dup || v == "" || c.verb == "create" && strings.TrimSpace(v) == "" || strings.ContainsRune(v, 0) {
			return c, false
		}
		m[k] = v
	}
	c.repo, c.title, c.body, c.head, c.base = m["--repo"], m["--title"], m["--body"], m["--head"], m["--base"]
	if !validTarget(c.repo) || c.body == "" || strings.EqualFold(strings.Split(c.repo, "/")[0], login) {
		return c, false
	}
	if c.verb != "create" {
		return c, true
	}
	if c.title == "" {
		return c, false
	}
	if c.kind == "pr" {
		owner, head, ok := strings.Cut(c.head, ":")
		if !ok || !strings.EqualFold(owner, login) {
			return c, false
		}
		if !branchName.MatchString(head) || !branchName.MatchString(c.base) {
			return c, false
		}
	}
	return c, true
}

type upstreamRequest func(ctx context.Context, method, path, auth string, data map[string]string, result any) (http.Header, error)

func upstreamWithClient(client *http.Client) upstreamRequest {
	httpClient := *client
	httpClient.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return func(ctx context.Context, method, path, auth string, data map[string]string, result any) (http.Header, error) {
		if until, ok := ctx.Deadline(); ok && !time.Now().UTC().Before(until.UTC()) {
			return nil, errors.New("GitHub operation deadline passed")
		}
		var body io.Reader
		if data != nil {
			raw, _ := json.Marshal(data)
			body = bytes.NewReader(raw)
		}
		req, err := http.NewRequestWithContext(ctx, method, "https://api.github.com/"+path, body)
		if err != nil {
			return nil, errors.New("invalid GitHub request")
		}
		if auth != "" {
			req.Header.Set("Authorization", "Bearer "+auth)
		}
		if data != nil {
			req.Header.Set("Content-Type", "application/json")
			req.GetBody = nil // A transport cannot replay this write's body.
		}
		res, err := httpClient.Do(req)
		if err != nil {
			return nil, errors.New("GitHub request did not complete; check the target before retrying")
		}
		defer res.Body.Close()
		expectedStatus := http.StatusOK
		if method == http.MethodPost {
			expectedStatus = http.StatusCreated
		}
		if res.StatusCode != expectedStatus {
			return nil, errors.New("GitHub returned an unexpected status; check the target before retrying")
		}
		if json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(result) != nil {
			return nil, errors.New("unconfirmed GitHub response; check the target before retrying")
		}
		return res.Header, nil
	}
}

type upstreamScopePolicy uint8

const (
	upstreamNoGist upstreamScopePolicy = iota
	upstreamAllowGist
	upstreamRequireGist
)

func (request upstreamRequest) checkActor(ctx context.Context, token, login string, policy upstreamScopePolicy) error {
	if policy == upstreamRequireGist && !strings.HasPrefix(token, "ghp_") {
		return errors.New("upstream credential must be a classic personal access token")
	}
	var actor struct{ Login string }
	headers, err := request(ctx, http.MethodGet, "user", token, nil, &actor)
	if err != nil {
		return err
	}
	if !strings.EqualFold(actor.Login, login) {
		return errors.New("GitHub did not confirm the expected actor")
	}
	scopes := strings.Join(headers.Values("X-OAuth-Scopes"), ",")
	if strings.Trim(scopes, ", \t") == "" {
		return errors.New("upstream credential must be a classic personal access token")
	}
	var hasPublicRepo, hasGist bool
	for scope := range strings.SplitSeq(scopes, ",") {
		switch strings.TrimSpace(scope) {
		case "public_repo":
			hasPublicRepo = true
			continue
		case "notifications":
			continue
		case "gist":
			if policy != upstreamNoGist {
				hasGist = true
				continue
			}
		}
		if policy == upstreamNoGist {
			return errors.New("upstream credential may have only public_repo and optional notifications")
		}
		return errors.New("upstream credential may have only public_repo, notifications, and gist")
	}
	if !hasPublicRepo {
		return errors.New("upstream credential requires public_repo")
	}
	if policy == upstreamRequireGist && !hasGist {
		return errors.New("upstream credential requires gist")
	}
	return nil
}

// Each approved command constructs exactly one POST or PATCH. Do not follow redirects,
// retry a write, or return provider payloads on failure.
func (request upstreamRequest) write(ctx context.Context, token, login string, c githubWrite, allowGist bool) (string, error) {
	policy := upstreamNoGist
	if allowGist {
		policy = upstreamAllowGist
	}
	if err := request.checkActor(ctx, token, login, policy); err != nil {
		return "", err
	}
	var repo struct {
		FullName string `json:"full_name"`
		Private  *bool  `json:"private"`
	}
	repoPath := "repos/" + c.repo
	if _, err := request(ctx, http.MethodGet, repoPath, "", nil, &repo); err != nil {
		return "", err
	}
	if repo.Private == nil || *repo.Private || !strings.EqualFold(c.repo, repo.FullName) {
		return "", errors.New("GitHub did not confirm the public base repository")
	}
	payload := map[string]string{"body": c.body}
	resource, web := "issues", "issues"
	if c.kind == "pr" {
		resource, web = "pulls", "pull"
	}
	type writeResult struct {
		Number      uint64
		ID          uint64
		User        struct{ Login string }
		URL         string    `json:"html_url"`
		PullRequest *struct{} `json:"pull_request"`
		Body        string
	}
	method := http.MethodPost
	var expected string
	switch c.verb {
	case "comment":
		resource = fmt.Sprintf("issues/%d/comments", c.number)
	case "edit":
		method = http.MethodPatch
		resource += "/" + strconv.FormatUint(c.number, 10)
		expected = fmt.Sprintf("https://github.com/%s/%s/%d", c.repo, web, c.number)
		var target writeResult
		if _, err := request(ctx, http.MethodGet, repoPath+"/"+resource, token, nil, &target); err != nil {
			return "", err
		}
		if target.Number != c.number || !strings.EqualFold(target.URL, expected) ||
			!strings.EqualFold(target.User.Login, login) || c.kind == "issue" && target.PullRequest != nil {
			return "", errors.New("GitHub did not confirm an edit target authored by the expected login")
		}
	case "create":
		payload["title"] = c.title
		if c.kind == "pr" {
			payload["base"], payload["head"] = c.base, c.head
		}
	}
	var result writeResult
	if _, err := request(ctx, method, repoPath+"/"+resource, token, payload, &result); err != nil {
		return "", err
	}
	switch c.verb {
	case "comment":
		if result.ID != 0 {
			expected = fmt.Sprintf("https://github.com/%s/%s/%d#issuecomment-%d", c.repo, web, c.number, result.ID)
		}
	case "edit":
		if result.Number != c.number || result.Body != c.body {
			expected = ""
		}
	case "create":
		if result.Number != 0 {
			expected = fmt.Sprintf("https://github.com/%s/%s/%d", c.repo, web, result.Number)
		}
	}
	if expected == "" || !strings.EqualFold(result.URL, expected) || !strings.EqualFold(result.User.Login, login) {
		return "", errors.New("write outcome unconfirmed; inspect GitHub before retrying")
	}
	return result.URL + "\n", nil
}
