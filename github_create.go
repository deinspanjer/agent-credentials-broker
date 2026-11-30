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
	"slices"
	"strconv"
	"strings"
	"time"
)

// A route's own grants go through its daily token, never its classic token.
func (r githubRoute) permitsUpstream(repo string) bool {
	if r.UpstreamRepositories == nil {
		return true // Any verified public repository that the route does not grant.
	}
	return slices.ContainsFunc(r.UpstreamRepositories, func(s string) bool { return strings.EqualFold(s, repo) })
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

// parseUpstreamWrite reads one inline form. --route NAME may appear once among
// the flags; the caller selects the route, then checks the write against it.
func parseUpstreamWrite(args []string) (c githubWrite, route string, ok bool) {
	if len(args) < 2 || args[0] != "issue" && args[0] != "pr" {
		return c, "", false
	}
	c.kind, c.verb = args[0], args[1]
	firstFlag := 2
	required := []string{"--repo", "--body"}
	switch c.verb {
	case "comment", "edit":
		if len(args) < 3 || !issueNumber.MatchString(args[2]) {
			return c, "", false
		}
		n, err := strconv.ParseUint(args[2], 10, 64)
		if err != nil || n == 0 {
			return c, "", false
		}
		c.number, firstFlag = n, 3
	case "create":
		required = append(required, "--title")
		if c.kind == "pr" {
			required = append(required, "--head", "--base")
		}
	default:
		return c, "", false
	}
	if (len(args)-firstFlag)%2 != 0 {
		return c, "", false
	}
	m := map[string]string{}
	for i := firstFlag; i < len(args); i += 2 {
		k, v := args[i], args[i+1]
		if k == "-R" && c.verb == "create" {
			k = "--repo"
		}
		if _, dup := m[k]; dup || v == "" || c.verb == "create" && strings.TrimSpace(v) == "" || strings.ContainsRune(v, 0) {
			return c, "", false
		}
		m[k] = v
	}
	route, named := m["--route"]
	delete(m, "--route")
	if named && !validIsleName(route) || len(m) != len(required) {
		return c, "", false
	}
	for _, k := range required {
		if _, ok := m[k]; !ok {
			return c, "", false
		}
	}
	c.repo, c.title, c.body, c.head, c.base = m["--repo"], m["--title"], m["--body"], m["--head"], m["--base"]
	if !validTarget(c.repo) {
		return c, "", false
	}
	if c.kind == "pr" && c.verb == "create" {
		_, head, ok := strings.Cut(c.head, ":")
		if !ok || !branchName.MatchString(head) || !branchName.MatchString(c.base) {
			return c, "", false
		}
	}
	return c, route, true
}

// A pull request's --head names a branch of the route's own login.
func (c githubWrite) headOwnedBy(login string) bool {
	owner, _, _ := strings.Cut(c.head, ":")
	return c.kind != "pr" || c.verb != "create" || strings.EqualFold(owner, login)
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
