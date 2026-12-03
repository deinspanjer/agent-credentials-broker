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

	brokerconfig "github.com/deinspanjer/agent-credentials-broker/internal/config"
)

// githubWrite is one parsed gh-agent upstream command. kind is issue, pr,
// comment, or run; verb is the command's second word.
type githubWrite struct {
	kind, verb, repo, title, body, head, base string
	number                                    uint64 // the item, comment, or job; zero for a create
	commentID                                 uint64 // pr reply: the review comment answered
	draft, hasTitle, hasBody                  bool
}

const githubUpstreamUsage = `usage (each form also takes --route NAME):
  gh-agent upstream issue create --repo OWNER/REPO --title TEXT --body TEXT
  gh-agent upstream pr create --repo OWNER/REPO --title TEXT --body TEXT --base BRANCH --head LOGIN:BRANCH [--draft]
  gh-agent upstream issue|pr comment NUMBER --repo OWNER/REPO --body TEXT
  gh-agent upstream issue|pr edit NUMBER --repo OWNER/REPO [--title TEXT] [--body TEXT]
  gh-agent upstream issue|pr close|reopen NUMBER --repo OWNER/REPO
  gh-agent upstream pr draft|ready NUMBER --repo OWNER/REPO
  gh-agent upstream pr reply NUMBER --comment-id ID --repo OWNER/REPO --body TEXT
  gh-agent upstream comment edit ID --repo OWNER/REPO --body TEXT
  gh-agent upstream comment delete ID --repo OWNER/REPO
  gh-agent upstream run log JOB_ID --repo OWNER/REPO`

var branchName = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_./-]*$`)
var issueNumber = regexp.MustCompile(`^[0-9]+$`)

// upstreamForms lists each accepted form: whether it takes a positional
// number, its required flags, and its optional flags. --route is optional
// everywhere; --draft is the only flag without a value.
var upstreamForms = map[string]struct {
	numbered           bool
	required, optional []string
}{
	"issue create":   {false, []string{"--repo", "--title", "--body"}, nil},
	"pr create":      {false, []string{"--repo", "--title", "--body", "--head", "--base"}, []string{"--draft"}},
	"issue comment":  {true, []string{"--repo", "--body"}, nil},
	"pr comment":     {true, []string{"--repo", "--body"}, nil},
	"issue edit":     {true, []string{"--repo"}, []string{"--title", "--body"}},
	"pr edit":        {true, []string{"--repo"}, []string{"--title", "--body"}},
	"issue close":    {true, []string{"--repo"}, nil},
	"issue reopen":   {true, []string{"--repo"}, nil},
	"pr close":       {true, []string{"--repo"}, nil},
	"pr reopen":      {true, []string{"--repo"}, nil},
	"pr draft":       {true, []string{"--repo"}, nil},
	"pr ready":       {true, []string{"--repo"}, nil},
	"pr reply":       {true, []string{"--repo", "--comment-id", "--body"}, nil},
	"comment edit":   {true, []string{"--repo", "--body"}, nil},
	"comment delete": {true, []string{"--repo"}, nil},
	"run log":        {true, []string{"--repo"}, nil},
}

func positiveNumber(s string) (uint64, bool) {
	if !issueNumber.MatchString(s) {
		return 0, false
	}
	n, err := strconv.ParseUint(s, 10, 64)
	return n, err == nil && n != 0
}

// parseUpstreamWrite reads one inline form. --route NAME may appear once among
// the flags; the caller selects the route, then checks the command against it.
func parseUpstreamWrite(args []string) (c githubWrite, route string, ok bool) {
	if len(args) < 2 {
		return c, "", false
	}
	c.kind, c.verb = args[0], args[1]
	form, known := upstreamForms[c.kind+" "+c.verb]
	if !known {
		return c, "", false
	}
	rest := args[2:]
	if form.numbered {
		if len(rest) == 0 {
			return c, "", false
		}
		if c.number, ok = positiveNumber(rest[0]); !ok {
			return c, "", false
		}
		rest = rest[1:]
	}
	allowed := map[string]bool{"--route": true}
	for _, k := range append(form.required, form.optional...) {
		allowed[k] = true
	}
	m := map[string]string{}
	for len(rest) > 0 {
		k := rest[0]
		if k == "-R" && c.verb == "create" {
			k = "--repo"
		}
		if _, dup := m[k]; dup || !allowed[k] {
			return c, "", false
		}
		if k == "--draft" {
			m[k], rest = "", rest[1:]
			continue
		}
		if len(rest) < 2 {
			return c, "", false
		}
		v := rest[1]
		blankText := strings.TrimSpace(v) == "" && (c.verb == "create" || k == "--title")
		if v == "" || blankText || strings.ContainsRune(v, 0) {
			return c, "", false
		}
		m[k], rest = v, rest[2:]
	}
	for _, k := range form.required {
		if _, ok := m[k]; !ok {
			return c, "", false
		}
	}
	route, named := m["--route"]
	if named && !brokerconfig.ValidName(route) {
		return c, "", false
	}
	_, c.draft = m["--draft"]
	c.title, c.hasTitle = m["--title"]
	c.body, c.hasBody = m["--body"]
	c.repo, c.head, c.base = m["--repo"], m["--head"], m["--base"]
	if !brokerconfig.ValidRepo(c.repo) || c.verb == "edit" && !c.hasTitle && !c.hasBody {
		return c, "", false
	}
	if id, present := m["--comment-id"]; present {
		if c.commentID, ok = positiveNumber(id); !ok {
			return c, "", false
		}
	}
	if c.kind == "pr" && c.verb == "create" {
		_, head, ok := strings.Cut(c.head, ":")
		if !ok || !branchName.MatchString(head) || !branchName.MatchString(c.base) {
			return c, "", false
		}
	}
	return c, route, true
}

// The old parsers also used these usage replies for genuine denials, such as
// a PR head that belonged to another login. Only identify forms they lacked.
func legacyUnsupportedUpstreamForm(args []string, message string) bool {
	var supportsEdit, supportsRoute bool
	switch message {
	case "expected issue/pr create or comment with explicit repo and inline arguments":
	case "expected issue/pr create, comment, or edit with explicit repo and inline arguments":
		supportsEdit = true
	case "expected issue/pr create, comment, or edit with explicit repo, inline arguments, and an optional --route NAME":
		supportsEdit, supportsRoute = true, true
	default:
		return false
	}
	c, route, ok := parseUpstreamWrite(args)
	if !ok {
		return false
	}
	if c.draft || route != "" && !supportsRoute {
		return true
	}
	switch c.kind + " " + c.verb {
	case "issue create", "pr create", "issue comment", "pr comment":
		return false
	case "issue edit", "pr edit":
		return !supportsEdit || c.hasTitle
	default:
		return true
	}
}

// A pull request's --head names a branch of the route's own login.
func (c githubWrite) headOwnedBy(login string) bool {
	owner, _, _ := strings.Cut(c.head, ":")
	return c.kind != "pr" || c.verb != "create" || strings.EqualFold(owner, login)
}

// upstreamClient sends the broker's own GitHub requests: upstream writes, the
// classic token's actor check, and job log reads. It follows no redirect.
type upstreamClient struct{ http *http.Client }

func upstreamWithClient(client *http.Client) upstreamClient {
	httpClient := *client
	httpClient.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return upstreamClient{&httpClient}
}

const graphqlPath = "graphql"

// call sends one JSON request to the GitHub API and decodes the response into
// result. It never returns provider text.
func (u upstreamClient) call(ctx context.Context, method, path, auth string, data, result any) (http.Header, error) {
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
	res, err := u.http.Do(req)
	if err != nil {
		return nil, errors.New("GitHub request did not complete; check the target before retrying")
	}
	defer res.Body.Close()
	expectedStatus := http.StatusOK
	switch {
	case method == http.MethodPost && path != graphqlPath:
		expectedStatus = http.StatusCreated
	case method == http.MethodDelete:
		expectedStatus = http.StatusNoContent
	}
	if res.StatusCode != expectedStatus {
		return nil, errors.New("GitHub returned an unexpected status; check the target before retrying")
	}
	if result != nil && json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(result) != nil {
		return nil, errors.New("unconfirmed GitHub response; check the target before retrying")
	}
	return res.Header, nil
}

type upstreamScopePolicy uint8

const (
	upstreamNoGist upstreamScopePolicy = iota
	upstreamAllowGist
	upstreamRequireGist
)

func (u upstreamClient) checkActor(ctx context.Context, token, login string, policy upstreamScopePolicy) error {
	if policy == upstreamRequireGist && !strings.HasPrefix(token, "ghp_") {
		return errors.New("upstream credential must be a classic personal access token")
	}
	var actor struct{ Login string }
	headers, err := u.call(ctx, http.MethodGet, "user", token, nil, &actor)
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

// checkPublic asks GitHub, without a credential, whether repo is public.
func (u upstreamClient) checkPublic(ctx context.Context, repo string) error {
	var found struct {
		FullName string `json:"full_name"`
		Private  *bool  `json:"private"`
	}
	if _, err := u.call(ctx, http.MethodGet, "repos/"+repo, "", nil, &found); err != nil {
		return err
	}
	if found.Private == nil || *found.Private || !strings.EqualFold(repo, found.FullName) {
		return errors.New("GitHub did not confirm the public base repository")
	}
	return nil
}

var errUnconfirmed = errors.New("write outcome unconfirmed; inspect GitHub before retrying")

type upstreamItem struct {
	Number      uint64
	ID          uint64
	NodeID      string `json:"node_id"`
	User        struct{ Login string }
	URL         string    `json:"html_url"`
	PullRequest *struct{} `json:"pull_request"`
	Title       string
	Body        string
	State       string
	Draft       bool
}

// Each approved command constructs exactly one POST, PATCH, or DELETE. Do not
// follow redirects, retry a write, or return provider payloads on failure.
func (u upstreamClient) write(ctx context.Context, token, login string, c githubWrite, allowGist bool) (string, error) {
	policy := upstreamNoGist
	if allowGist {
		policy = upstreamAllowGist
	}
	if err := u.checkActor(ctx, token, login, policy); err != nil {
		return "", err
	}
	if err := u.checkPublic(ctx, c.repo); err != nil {
		return "", err
	}
	repoPath := "repos/" + c.repo + "/"
	web := "issues"
	if c.kind == "pr" {
		web = "pull"
	}
	itemURL := fmt.Sprintf("https://github.com/%s/%s/%d", c.repo, web, c.number)
	sameAuthor := func(item upstreamItem) bool { return strings.EqualFold(item.User.Login, login) }
	switch c.verb {
	case "create":
		return u.create(ctx, token, login, c)
	case "comment":
		var result upstreamItem
		if _, err := u.call(ctx, http.MethodPost, repoPath+fmt.Sprintf("issues/%d/comments", c.number), token, map[string]any{"body": c.body}, &result); err != nil {
			return "", err
		}
		if result.ID == 0 || !sameAuthor(result) || !strings.EqualFold(result.URL, fmt.Sprintf("%s#issuecomment-%d", itemURL, result.ID)) {
			return "", errUnconfirmed
		}
		return result.URL + "\n", nil
	case "reply":
		var result upstreamItem
		path := repoPath + fmt.Sprintf("pulls/%d/comments/%d/replies", c.number, c.commentID)
		if _, err := u.call(ctx, http.MethodPost, path, token, map[string]any{"body": c.body}, &result); err != nil {
			return "", err
		}
		if result.ID == 0 || !sameAuthor(result) || !strings.EqualFold(result.URL, fmt.Sprintf("%s#discussion_r%d", itemURL, result.ID)) {
			return "", errUnconfirmed
		}
		return result.URL + "\n", nil
	}
	if c.kind == "comment" {
		return u.changeComment(ctx, token, login, c)
	}
	// edit, close, reopen, draft, ready: confirm the target before the write.
	resource := "issues/"
	if c.kind == "pr" {
		resource = "pulls/"
	}
	resource += strconv.FormatUint(c.number, 10)
	var target upstreamItem
	if _, err := u.call(ctx, http.MethodGet, repoPath+resource, token, nil, &target); err != nil {
		return "", err
	}
	if target.Number != c.number || !strings.EqualFold(target.URL, itemURL) || !sameAuthor(target) ||
		c.kind == "issue" && target.PullRequest != nil {
		return "", errors.New("GitHub did not confirm a target authored by the expected login")
	}
	if c.verb == "draft" || c.verb == "ready" {
		return u.setDraft(ctx, token, login, c, target)
	}
	payload := map[string]any{}
	switch c.verb {
	case "close":
		payload["state"] = "closed"
	case "reopen":
		payload["state"] = "open"
	case "edit":
		if c.hasTitle {
			payload["title"] = c.title
		}
		if c.hasBody {
			payload["body"] = c.body
		}
	}
	var result upstreamItem
	if _, err := u.call(ctx, http.MethodPatch, repoPath+resource, token, payload, &result); err != nil {
		return "", err
	}
	if result.Number != c.number || !strings.EqualFold(result.URL, itemURL) || !sameAuthor(result) ||
		c.hasTitle && result.Title != c.title || c.hasBody && result.Body != c.body ||
		payload["state"] != nil && result.State != payload["state"] {
		return "", errUnconfirmed
	}
	return result.URL + "\n", nil
}

func (u upstreamClient) create(ctx context.Context, token, login string, c githubWrite) (string, error) {
	payload := map[string]any{"title": c.title, "body": c.body}
	resource, web := "issues", "issues"
	if c.kind == "pr" {
		resource, web = "pulls", "pull"
		payload["base"], payload["head"] = c.base, c.head
		if c.draft {
			payload["draft"] = true
		}
	}
	var result upstreamItem
	if _, err := u.call(ctx, http.MethodPost, "repos/"+c.repo+"/"+resource, token, payload, &result); err != nil {
		return "", err
	}
	if result.Number == 0 || !strings.EqualFold(result.URL, fmt.Sprintf("https://github.com/%s/%s/%d", c.repo, web, result.Number)) ||
		!strings.EqualFold(result.User.Login, login) || c.draft && !result.Draft {
		return "", errUnconfirmed
	}
	return result.URL + "\n", nil
}

// REST cannot change a pull request's draft state; GitHub's GraphQL API has
// one mutation for each direction.
const (
	draftMutation = `mutation($id:ID!){convertPullRequestToDraft(input:{pullRequestId:$id}){pullRequest{number isDraft url author{login} repository{nameWithOwner}}}}`
	readyMutation = `mutation($id:ID!){markPullRequestReadyForReview(input:{pullRequestId:$id}){pullRequest{number isDraft url author{login} repository{nameWithOwner}}}}`
)

func (u upstreamClient) setDraft(ctx context.Context, token, login string, c githubWrite, target upstreamItem) (string, error) {
	want := c.verb == "draft"
	if target.State != "open" || target.NodeID == "" {
		return "", errors.New("GitHub did not confirm an open pull request")
	}
	if target.Draft == want {
		return target.URL + "\n", nil
	}
	query, field := readyMutation, "markPullRequestReadyForReview"
	if want {
		query, field = draftMutation, "convertPullRequestToDraft"
	}
	type pullRequest struct {
		Number     uint64
		IsDraft    bool
		URL        string
		Author     *struct{ Login string }
		Repository struct{ NameWithOwner string }
	}
	var result struct {
		Data   map[string]*struct{ PullRequest *pullRequest }
		Errors []json.RawMessage
	}
	payload := map[string]any{"query": query, "variables": map[string]string{"id": target.NodeID}}
	if _, err := u.call(ctx, http.MethodPost, graphqlPath, token, payload, &result); err != nil {
		return "", err
	}
	changed := result.Data[field]
	if len(result.Errors) != 0 || changed == nil || changed.PullRequest == nil {
		return "", errUnconfirmed
	}
	pr := changed.PullRequest
	if pr.Number != c.number || pr.IsDraft != want || pr.Author == nil || !strings.EqualFold(pr.Author.Login, login) ||
		!strings.EqualFold(pr.Repository.NameWithOwner, c.repo) || !strings.EqualFold(pr.URL, target.URL) {
		return "", errUnconfirmed
	}
	return target.URL + "\n", nil
}

// changeComment edits or deletes a conversation comment that login wrote in
// c.repo, after GitHub confirms both.
func (u upstreamClient) changeComment(ctx context.Context, token, login string, c githubWrite) (string, error) {
	path := fmt.Sprintf("repos/%s/issues/comments/%d", c.repo, c.number)
	var target upstreamItem
	if _, err := u.call(ctx, http.MethodGet, path, token, nil, &target); err != nil {
		return "", err
	}
	item, fragment, _ := strings.Cut(target.URL, "#")
	prefix := "https://github.com/" + strings.ToLower(c.repo) + "/"
	kind, number, _ := strings.Cut(strings.TrimPrefix(strings.ToLower(item), prefix), "/")
	if target.ID != c.number || !strings.HasPrefix(strings.ToLower(item), prefix) || kind != "issues" && kind != "pull" ||
		!issueNumber.MatchString(number) || fragment != "issuecomment-"+strconv.FormatUint(c.number, 10) ||
		!strings.EqualFold(target.User.Login, login) {
		return "", errors.New("GitHub did not confirm a comment written by the expected login")
	}
	if c.verb == "delete" {
		if _, err := u.call(ctx, http.MethodDelete, path, token, nil, nil); err != nil {
			return "", err
		}
		return item + "\n", nil
	}
	var result upstreamItem
	if _, err := u.call(ctx, http.MethodPatch, path, token, map[string]any{"body": c.body}, &result); err != nil {
		return "", err
	}
	if result.ID != c.number || result.URL != target.URL || !strings.EqualFold(result.User.Login, login) || result.Body != c.body {
		return "", errUnconfirmed
	}
	return result.URL + "\n", nil
}
