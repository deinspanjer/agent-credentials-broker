package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	brokerconfig "github.com/deinspanjer/agent-credentials-broker/internal/config"
)

const githubPublicUsage = `usage:
  gh-agent public issue view NUMBER --repo OWNER/REPO [--comments]
  gh-agent public issue list --repo OWNER/REPO
  gh-agent public pr view NUMBER --repo OWNER/REPO [--comments]
  gh-agent public pr list --repo OWNER/REPO
  gh-agent public pr diff NUMBER --repo OWNER/REPO
  gh-agent public pr checks NUMBER --repo OWNER/REPO [--watch]
  gh-agent public pr reviews NUMBER --repo OWNER/REPO
  gh-agent public search issues QUERY --repo OWNER/REPO`

type githubPublicForm string

const (
	publicIssueView githubPublicForm = "issue view"
	publicIssueList githubPublicForm = "issue list"
	publicPRView    githubPublicForm = "pr view"
	publicPRList    githubPublicForm = "pr list"
	publicPRDiff    githubPublicForm = "pr diff"
	publicPRChecks  githubPublicForm = "pr checks"
	publicPRReviews githubPublicForm = "pr reviews"
	publicSearch    githubPublicForm = "search issues"
)

type githubPublicRead struct {
	form        githubPublicForm
	repo, query string
	number      uint64
	comments    bool
	watch       bool
}

func parseGitHubPublic(args []string) (githubPublicRead, bool) {
	var read githubPublicRead
	if len(args) < 2 {
		return read, false
	}
	read.form = githubPublicForm(args[0] + " " + args[1])
	args = args[2:]
	switch read.form {
	case publicIssueView, publicPRView, publicPRDiff, publicPRChecks, publicPRReviews:
		if len(args) == 0 || !issueNumber.MatchString(args[0]) {
			return read, false
		}
		number, err := strconv.ParseUint(args[0], 10, 64)
		if err != nil || number == 0 {
			return read, false
		}
		read.number, args = number, args[1:]
	case publicSearch:
		if len(args) == 0 || strings.TrimSpace(args[0]) == "" ||
			!utf8.ValidString(args[0]) || utf8.RuneCountInString(args[0]) > 256 {
			return read, false
		}
		query := strings.ToLower(args[0])
		if strings.Contains(query, "repo:") || strings.Contains(query, "org:") || strings.Contains(query, "user:") {
			return read, false
		}
		read.query, args = args[0], args[1:]
	case publicIssueList, publicPRList:
	default:
		return read, false
	}
	for len(args) > 0 {
		switch args[0] {
		case "--repo":
			if read.repo != "" || len(args) < 2 || !brokerconfig.ValidRepo(args[1]) {
				return read, false
			}
			read.repo, args = args[1], args[2:]
		case "--comments":
			if read.comments || read.form != publicIssueView && read.form != publicPRView {
				return read, false
			}
			read.comments, args = true, args[1:]
		case "--watch":
			if read.watch || read.form != publicPRChecks {
				return read, false
			}
			read.watch, args = true, args[1:]
		default:
			return read, false
		}
	}
	return read, read.repo != ""
}

const (
	publicJSONMedia       = "application/vnd.github+json"
	publicDiffMedia       = "application/vnd.github.diff"
	publicSearchPath      = "/search/issues?"
	publicJSONLimit       = 8 << 20
	publicDiffLimit       = 1 << 20
	publicListLimit       = 30
	publicCommentPageSize = 100
	publicCommentLimit    = 2 * publicCommentPageSize
	publicDiffTruncated   = "gh-agent public: the diff is longer than 1 MiB; output stops there."
	publicHTTPStatus      = "gh-agent public: GitHub refused the request with HTTP %d."
	publicRateLimit       = "gh-agent public: GitHub's anonymous rate limit is spent until %s. This command sends no credential and does not retry."
)

var (
	errPublicIncomplete       = errors.New("gh-agent public: the GitHub request did not complete.")
	errPublicResponse         = errors.New("gh-agent public: GitHub's response could not be read.")
	errPublicNotFound         = errors.New("gh-agent public: GitHub found no such public repository, issue, or pull request.")
	errPublicSearch           = errors.New("gh-agent public: GitHub rejected the search. Check the query; the repository may not be public.")
	errPublicRateLimitUnknown = errors.New("gh-agent public: GitHub's anonymous rate limit is spent. This command sends no credential and does not retry.")
)

func (r githubPublicRead) path() string {
	if r.form == publicSearch {
		return publicSearchPath + "q=" + url.QueryEscape(r.query+" repo:"+r.repo) + "&per_page=" + strconv.Itoa(publicListLimit)
	}
	resource := "/issues"
	if r.form == publicPRView || r.form == publicPRList || r.form == publicPRDiff {
		resource = "/pulls"
	}
	path := "/repos/" + r.repo + resource
	if r.number != 0 {
		return path + "/" + strconv.FormatUint(r.number, 10)
	}
	return path + "?state=open&per_page=" + strconv.Itoa(publicListLimit)
}

type githubPublicClient struct {
	baseURL   string
	transport http.Transport
	// The rate-limit and Link headers of the last successful response.
	rateRemaining, rateReset, link string
}

func newGitHubPublicClient(baseURL string) *githubPublicClient {
	// The HTTP/1 transport only retries on reused connections. Use a fresh
	// connection each time and do not enable HTTP/2's separate retry logic.
	protocols := new(http.Protocols)
	protocols.SetHTTP1(true)
	return &githubPublicClient{baseURL: baseURL, transport: http.Transport{
		Proxy: http.ProxyFromEnvironment, DisableKeepAlives: true, Protocols: protocols,
	}}
}

// publicResetTime formats GitHub's X-RateLimit-Reset epoch as UTC text.
func publicResetTime(header string) (string, bool) {
	epoch, err := strconv.ParseInt(header, 10, 64)
	if err != nil || epoch <= 0 {
		return "", false
	}
	reset, err := time.Unix(epoch, 0).UTC().MarshalText()
	return string(reset), err == nil
}

func publicStatusError(status int, headers http.Header, isSearch bool) error {
	switch {
	case status == http.StatusNotFound:
		return errPublicNotFound
	case (status == http.StatusForbidden || status == http.StatusTooManyRequests) && headers.Get("X-RateLimit-Remaining") == "0":
		if reset, ok := publicResetTime(headers.Get("X-RateLimit-Reset")); ok {
			return fmt.Errorf(publicRateLimit, reset)
		}
		return errPublicRateLimitUnknown
	case status == http.StatusUnprocessableEntity && isSearch:
		return errPublicSearch
	default:
		return fmt.Errorf(publicHTTPStatus, status)
	}
}

func (c *githubPublicClient) get(path, accept string, limit int64) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+path, nil)
	if err != nil {
		return nil, errPublicIncomplete
	}
	req.Header.Set("Accept", accept)
	req.Header.Set("User-Agent", "agent-credentials-broker")
	// RoundTrip leaves redirects as responses; it does not add credentials.
	res, err := c.transport.RoundTrip(req)
	if err != nil {
		return nil, errPublicIncomplete
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return nil, publicStatusError(res.StatusCode, res.Header, strings.HasPrefix(path, publicSearchPath))
	}
	c.rateRemaining, c.rateReset = res.Header.Get("X-RateLimit-Remaining"), res.Header.Get("X-RateLimit-Reset")
	c.link = res.Header.Get("Link")
	data, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil || accept == publicJSONMedia && int64(len(data)) > limit {
		return nil, errPublicResponse
	}
	return data, nil
}

type publicAuthor struct {
	Login string `json:"login"`
}

func (a *publicAuthor) login() *string {
	if a == nil {
		return nil
	}
	return &a.Login
}

type publicItemResponse struct {
	Number    uint64        `json:"number"`
	Title     string        `json:"title"`
	State     string        `json:"state"`
	User      *publicAuthor `json:"user"`
	CreatedAt string        `json:"created_at"`
	UpdatedAt string        `json:"updated_at"`
	ClosedAt  *string       `json:"closed_at"`
	Labels    []struct {
		Name string `json:"name"`
	} `json:"labels"`
	Body         *string   `json:"body"`
	URL          string    `json:"html_url"`
	CommentCount *int      `json:"comments"`
	PullRequest  *struct{} `json:"pull_request"`
	Draft        bool      `json:"draft"`
	Merged       bool      `json:"merged"`
	Base         struct {
		Label string `json:"label"`
	} `json:"base"`
	Head struct {
		Label string `json:"label"`
	} `json:"head"`
}

type publicItemSummary struct {
	Number    uint64  `json:"number"`
	Title     string  `json:"title"`
	State     string  `json:"state"`
	Author    *string `json:"author"`
	UpdatedAt string  `json:"updatedAt"`
	URL       string  `json:"url"`
}

func (item publicItemResponse) summary() publicItemSummary {
	return publicItemSummary{item.Number, item.Title, item.State, item.User.login(), item.UpdatedAt, item.URL}
}

type publicItemView struct {
	publicItemSummary
	CreatedAt    string   `json:"createdAt"`
	ClosedAt     *string  `json:"closedAt"`
	Labels       []string `json:"labels"`
	Body         *string  `json:"body"`
	CommentCount int      `json:"commentCount"`
}

type publicIssueViewResult struct {
	publicItemView
	IsPullRequest bool `json:"isPullRequest"`
	*publicConversation
}

type publicPRViewResult struct {
	publicItemView
	Draft  bool   `json:"draft"`
	Merged bool   `json:"merged"`
	Base   string `json:"base"`
	Head   string `json:"head"`
	*publicConversation
}

type publicComment struct {
	Author    *string `json:"author"`
	CreatedAt string  `json:"createdAt"`
	Body      string  `json:"body"`
	URL       string  `json:"url"`
}

type publicConversation struct {
	Comments          []publicComment `json:"comments"`
	CommentsTruncated bool            `json:"commentsTruncated"`
}

func decodePublicJSON[T any](data []byte) (T, error) {
	var value *T
	if json.Unmarshal(data, &value) != nil || value == nil {
		var zero T
		return zero, errPublicResponse
	}
	return *value, nil
}

func (r githubPublicRead) conversation(c *githubPublicClient, count int) (*publicConversation, error) {
	out := &publicConversation{Comments: make([]publicComment, 0, min(count, publicCommentLimit)), CommentsTruncated: count > publicCommentLimit}
	pages := 1
	if count > publicCommentPageSize {
		pages = 2
	}
	path := fmt.Sprintf("/repos/%s/issues/%d/comments?per_page=%d&page=", r.repo, r.number, publicCommentPageSize)
	for page := 1; page <= pages; page++ {
		data, err := c.get(path+strconv.Itoa(page), publicJSONMedia, publicJSONLimit)
		if err != nil {
			return nil, err
		}
		type commentResponse struct {
			User      *publicAuthor `json:"user"`
			CreatedAt string        `json:"created_at"`
			Body      string        `json:"body"`
			URL       string        `json:"html_url"`
		}
		comments, err := decodePublicJSON[[]commentResponse](data)
		if err != nil {
			return nil, err
		}
		// GitHub returns comments in ascending ID order, oldest first.
		remaining := publicCommentLimit - len(out.Comments)
		for _, comment := range comments[:min(len(comments), remaining)] {
			out.Comments = append(out.Comments, publicComment{comment.User.login(), comment.CreatedAt, comment.Body, comment.URL})
		}
		out.CommentsTruncated = out.CommentsTruncated || len(comments) > remaining
	}
	return out, nil
}

func (r githubPublicRead) view(c *githubPublicClient, data []byte) (any, error) {
	item, err := decodePublicJSON[publicItemResponse](data)
	if err != nil || item.Number == 0 || item.State == "" || item.CommentCount == nil || *item.CommentCount < 0 {
		return nil, errPublicResponse
	}
	out := publicItemView{
		publicItemSummary: item.summary(), CreatedAt: item.CreatedAt, ClosedAt: item.ClosedAt,
		Labels: make([]string, 0, len(item.Labels)), Body: item.Body, CommentCount: *item.CommentCount,
	}
	for _, label := range item.Labels {
		out.Labels = append(out.Labels, label.Name)
	}
	var conversation *publicConversation
	if r.comments {
		conversation, err = r.conversation(c, out.CommentCount)
		if err != nil {
			return nil, err
		}
	}
	if r.form == publicPRView {
		return publicPRViewResult{out, item.Draft, item.Merged, item.Base.Label, item.Head.Label, conversation}, nil
	}
	return publicIssueViewResult{out, item.PullRequest != nil, conversation}, nil
}

func (r githubPublicRead) list(data []byte) ([]publicItemSummary, error) {
	items, err := decodePublicJSON[[]publicItemResponse](data)
	if err != nil {
		return nil, err
	}
	items = items[:min(len(items), publicListLimit)]
	out := make([]publicItemSummary, 0, len(items))
	// Both list endpoints default to newest-created first.
	for _, item := range items {
		if item.Number == 0 || item.State == "" {
			return nil, errPublicResponse
		}
		if r.form != publicIssueList || item.PullRequest == nil {
			out = append(out, item.summary())
		}
	}
	return out, nil
}

type publicSearchItem struct {
	publicItemSummary
	IsPullRequest bool `json:"isPullRequest"`
}

type publicSearchResult struct {
	TotalCount        int                `json:"totalCount"`
	IncompleteResults bool               `json:"incompleteResults"`
	Items             []publicSearchItem `json:"items"`
}

func searchPublicIssues(data []byte) (publicSearchResult, error) {
	type searchResponse struct {
		TotalCount        *int                 `json:"total_count"`
		IncompleteResults *bool                `json:"incomplete_results"`
		Items             []publicItemResponse `json:"items"`
	}
	var out publicSearchResult
	response, err := decodePublicJSON[searchResponse](data)
	if err != nil || response.TotalCount == nil || response.IncompleteResults == nil || response.Items == nil {
		return out, errPublicResponse
	}
	out.TotalCount, out.IncompleteResults = *response.TotalCount, *response.IncompleteResults
	items := response.Items[:min(len(response.Items), publicListLimit)]
	out.Items = make([]publicSearchItem, 0, len(items))
	for _, item := range items {
		if item.Number == 0 || item.State == "" {
			return out, errPublicResponse
		}
		out.Items = append(out.Items, publicSearchItem{item.summary(), item.PullRequest != nil})
	}
	return out, nil
}

func (r githubPublicRead) fetchJSON(c *githubPublicClient) ([]byte, error) {
	data, err := c.get(r.path(), publicJSONMedia, publicJSONLimit)
	if err != nil {
		return nil, err
	}
	var output any
	switch r.form {
	case publicIssueView, publicPRView:
		output, err = r.view(c, data)
	case publicIssueList, publicPRList:
		output, err = r.list(data)
	case publicSearch:
		output, err = searchPublicIssues(data)
	}
	if err != nil {
		return nil, err
	}
	encoded, err := json.Marshal(output)
	if err != nil {
		return nil, errPublicResponse
	}
	return append(encoded, '\n'), nil
}

func runGitHubPublic(args []string, baseURL string, out, errOut io.Writer) int {
	read, ok := parseGitHubPublic(args)
	if !ok {
		fmt.Fprintln(errOut, githubPublicUsage)
		return 64
	}
	client := newGitHubPublicClient(baseURL)
	if read.form == publicPRChecks {
		return runPublicChecks(read, client, out, errOut)
	}
	var data []byte
	var err error
	if read.form == publicPRReviews {
		data, err = read.reviews(client)
	} else if read.form == publicPRDiff {
		data, err = client.get(read.path(), publicDiffMedia, publicDiffLimit)
	} else {
		data, err = read.fetchJSON(client)
	}
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 69
	}
	truncated := read.form == publicPRDiff && len(data) > publicDiffLimit
	if truncated {
		data = data[:publicDiffLimit]
	}
	if n, err := out.Write(data); err != nil || n != len(data) {
		return 74
	}
	if truncated {
		fmt.Fprintln(errOut, publicDiffTruncated)
	}
	return 0
}

type publicReview struct {
	ID          uint64  `json:"id"`
	Author      *string `json:"author"`
	State       string  `json:"state"`
	SubmittedAt *string `json:"submittedAt"`
	Body        string  `json:"body"`
	URL         string  `json:"url"`
}

type publicReviewComment struct {
	ID          uint64  `json:"id"`
	ReviewID    *uint64 `json:"reviewId"`
	InReplyToID *uint64 `json:"inReplyToId"`
	Author      *string `json:"author"`
	CreatedAt   string  `json:"createdAt"`
	Path        string  `json:"path"`
	Line        *int    `json:"line"`
	Body        string  `json:"body"`
	URL         string  `json:"url"`
}

type publicReviews struct {
	Reviews                 []publicReview        `json:"reviews"`
	ReviewsTruncated        bool                  `json:"reviewsTruncated"`
	ReviewComments          []publicReviewComment `json:"reviewComments"`
	ReviewCommentsTruncated bool                  `json:"reviewCommentsTruncated"`
}

// hasNextPage reports whether the last response's Link header names a
// further page, the only evidence that a list was cut.
func (c *githubPublicClient) hasNextPage() bool {
	for part := range strings.SplitSeq(c.link, ",") {
		if strings.Contains(part, `rel="next"`) {
			return true
		}
	}
	return false
}

// reviews reads a pull request's reviews, oldest first, and its newest review
// comments, printed oldest first: two requests.
func (r githubPublicRead) reviews(c *githubPublicClient) ([]byte, error) {
	base := fmt.Sprintf("/repos/%s/pulls/%d/", r.repo, r.number)
	page := "per_page=" + strconv.Itoa(publicCommentPageSize)
	data, err := c.get(base+"reviews?"+page, publicJSONMedia, publicJSONLimit)
	if err != nil {
		return nil, err
	}
	type reviewResponse struct {
		ID          uint64        `json:"id"`
		User        *publicAuthor `json:"user"`
		State       string        `json:"state"`
		SubmittedAt *string       `json:"submitted_at"`
		Body        string        `json:"body"`
		URL         string        `json:"html_url"`
	}
	reviews, err := decodePublicJSON[[]reviewResponse](data)
	if err != nil {
		return nil, err
	}
	out := publicReviews{Reviews: make([]publicReview, 0, len(reviews)), ReviewsTruncated: c.hasNextPage()}
	for _, review := range reviews[:min(len(reviews), publicCommentPageSize)] {
		if review.ID == 0 || review.State == "" {
			return nil, errPublicResponse
		}
		out.Reviews = append(out.Reviews, publicReview{review.ID, review.User.login(), review.State, review.SubmittedAt, review.Body, review.URL})
	}
	data, err = c.get(base+"comments?sort=created&direction=desc&"+page, publicJSONMedia, publicJSONLimit)
	if err != nil {
		return nil, err
	}
	type commentResponse struct {
		ID          uint64        `json:"id"`
		ReviewID    *uint64       `json:"pull_request_review_id"`
		InReplyToID *uint64       `json:"in_reply_to_id"`
		User        *publicAuthor `json:"user"`
		CreatedAt   string        `json:"created_at"`
		Path        string        `json:"path"`
		Line        *int          `json:"line"`
		Body        string        `json:"body"`
		URL         string        `json:"html_url"`
	}
	comments, err := decodePublicJSON[[]commentResponse](data)
	if err != nil {
		return nil, err
	}
	comments = comments[:min(len(comments), publicCommentPageSize)]
	out.ReviewComments, out.ReviewCommentsTruncated = make([]publicReviewComment, 0, len(comments)), c.hasNextPage()
	// GitHub returned the newest first; print them oldest first.
	for i := len(comments) - 1; i >= 0; i-- {
		comment := comments[i]
		if comment.ID == 0 {
			return nil, errPublicResponse
		}
		out.ReviewComments = append(out.ReviewComments, publicReviewComment{comment.ID, comment.ReviewID, comment.InReplyToID,
			comment.User.login(), comment.CreatedAt, comment.Path, comment.Line, comment.Body, comment.URL})
	}
	encoded, err := json.Marshal(out)
	if err != nil {
		return nil, errPublicResponse
	}
	return append(encoded, '\n'), nil
}
