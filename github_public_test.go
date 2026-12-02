package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/user"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	brokerconfig "github.com/deinspanjer/agent-credentials-broker/internal/config"
	"github.com/deinspanjer/agent-credentials-broker/internal/daemon"
)

const publicFixtureRepo = "OTHER-OWNER/REPO"

var publicReadForms = []struct {
	args []string
	plan githubPublicRead
}{
	{[]string{"issue", "view", "12", "--repo", publicFixtureRepo, "--comments"}, githubPublicRead{form: publicIssueView, repo: publicFixtureRepo, number: 12, comments: true}},
	{[]string{"issue", "view", "12", "--comments", "--repo", publicFixtureRepo}, githubPublicRead{form: publicIssueView, repo: publicFixtureRepo, number: 12, comments: true}},
	{[]string{"issue", "list", "--repo", publicFixtureRepo}, githubPublicRead{form: publicIssueList, repo: publicFixtureRepo}},
	{[]string{"pr", "view", "7", "--repo", publicFixtureRepo}, githubPublicRead{form: publicPRView, repo: publicFixtureRepo, number: 7}},
	{[]string{"pr", "view", "7", "--repo", publicFixtureRepo, "--comments"}, githubPublicRead{form: publicPRView, repo: publicFixtureRepo, number: 7, comments: true}},
	{[]string{"pr", "list", "--repo", publicFixtureRepo}, githubPublicRead{form: publicPRList, repo: publicFixtureRepo}},
	{[]string{"pr", "diff", "7", "--repo", publicFixtureRepo}, githubPublicRead{form: publicPRDiff, repo: publicFixtureRepo, number: 7}},
	{[]string{"pr", "checks", "7", "--repo", publicFixtureRepo}, githubPublicRead{form: publicPRChecks, repo: publicFixtureRepo, number: 7}},
	{[]string{"pr", "checks", "7", "--watch", "--repo", publicFixtureRepo}, githubPublicRead{form: publicPRChecks, repo: publicFixtureRepo, number: 7, watch: true}},
	{[]string{"pr", "reviews", "7", "--repo", publicFixtureRepo}, githubPublicRead{form: publicPRReviews, repo: publicFixtureRepo, number: 7}},
	{[]string{"search", "issues", "timeout is:open", "--repo", publicFixtureRepo}, githubPublicRead{form: publicSearch, repo: publicFixtureRepo, query: "timeout is:open"}},
	{[]string{"search", "issues", strings.Repeat("é", 256), "--repo", publicFixtureRepo}, githubPublicRead{form: publicSearch, repo: publicFixtureRepo, query: strings.Repeat("é", 256)}},
}

func forbidAccountLookup(t *testing.T) func() (*user.User, error) {
	t.Helper()
	return func() (*user.User, error) {
		t.Fatal("looked up the account home")
		return nil, nil
	}
}

func TestGHAgentUsage(t *testing.T) {
	for _, args := range [][]string{nil, {"unknown"}} {
		var out, errOut bytes.Buffer
		code := dispatchGHAgent(args, "", forbidAccountLookup(t), &out, &errOut)
		if code != 64 || out.Len() != 0 || !strings.Contains(errOut.String(), "gh-agent upstream") || !strings.Contains(errOut.String(), "gh-agent public") {
			t.Errorf("%q: exit %d, stdout %q, stderr %q", args, code, &out, &errOut)
		}
	}
}

func TestGitHubPublicArguments(t *testing.T) {
	for _, tc := range publicReadForms {
		if got, ok := parseGitHubPublic(tc.args); !ok || got != tc.plan {
			t.Errorf("%q: got %+v (valid %t), want %+v", tc.args, got, ok, tc.plan)
		}
	}

	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { requests.Add(1) }))
	defer server.Close()
	for _, args := range [][]string{
		{"pr", "view", "7", "--repo", publicFixtureRepo, "--json", "title"},
		{"pr", "list", "-R", publicFixtureRepo},
		{"issue", "list", "--repo", publicFixtureRepo, "--repo", "EXAMPLE-ORG/REPO"},
		{"pr", "list"},
		{"pr", "list", "--repo", publicFixtureRepo, "--comments"},
		{"pr", "view", "7", "--repo", publicFixtureRepo, "--watch"},
		{"pr", "checks", "7", "--repo", publicFixtureRepo, "--watch", "--watch"},
		{"pr", "checks", "7", "--repo", publicFixtureRepo, "--comments"},
		{"pr", "reviews", "7", "--repo", publicFixtureRepo, "--comments"},
		{"pr", "reviews", "--repo", publicFixtureRepo},
		{"pr", "checks", "--repo", publicFixtureRepo},
		{"pr", "diff", "0", "--repo", publicFixtureRepo},
		{"pr", "diff", "-1", "--repo", publicFixtureRepo},
		{"pr", "diff", "1e3", "--repo", publicFixtureRepo},
		{"issue", "comment", "12", "--repo", publicFixtureRepo, "--body", "Text"},
		{"issue", "view", "12", "--comments", "--comments", "--repo", publicFixtureRepo},
		{"issue", "list", "--repo", "https://github.com/" + publicFixtureRepo},
		{"issue", "list", "--repo", "OTHER_OWNER/REPO"},
		{"search", "issues", "", "--repo", publicFixtureRepo},
		{"search", "issues", strings.Repeat("a", 257), "--repo", publicFixtureRepo},
		{"search", "issues", "crash Repo:EXAMPLE-ORG/REPO", "--repo", publicFixtureRepo},
		{"search", "issues", "crash ORG:EXAMPLE-ORG", "--repo", publicFixtureRepo},
		{"search", "issues", "crash User:example", "--repo", publicFixtureRepo},
	} {
		var out, errOut bytes.Buffer
		code := dispatchGHAgent(append([]string{"public"}, args...), server.URL, forbidAccountLookup(t), &out, &errOut)
		if code != 64 || out.Len() != 0 || errOut.String() != githubPublicUsage+"\n" {
			t.Errorf("%q: exit %d, stdout %q, stderr %q", args, code, &out, &errOut)
		}
	}
	if n := requests.Load(); n != 0 {
		t.Errorf("%d requests for refused arguments", n)
	}
}

func runPublicFixture(t *testing.T, baseURL string, args ...string) (int, string, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code := dispatchGHAgent(append([]string{"public"}, args...), baseURL, forbidAccountLookup(t), &out, &errOut)
	return code, out.String(), errOut.String()
}

func publicFixtureResponse(w http.ResponseWriter, r *http.Request, comments int) {
	switch {
	case r.Header.Get("Accept") == "application/vnd.github.diff":
		fmt.Fprint(w, "fixture diff")
	case r.URL.Path == "/search/issues":
		fmt.Fprint(w, `{"total_count":0,"incomplete_results":false,"items":[]}`)
	case strings.HasSuffix(r.URL.Path, "/comments"), strings.HasSuffix(r.URL.Path, "/reviews"), r.URL.Query().Has("state"):
		fmt.Fprint(w, `[]`)
	case strings.HasSuffix(r.URL.Path, "/pulls/7"):
		fmt.Fprintf(w, `{"number":7,"title":"Title","state":"open","comments":%d,"base":{"label":"base:main"},"head":{"label":"fork:patch","sha":"%s"}}`, comments, checksHead)
	case strings.HasSuffix(r.URL.Path, "/check-runs"):
		fmt.Fprint(w, `{"total_count":1,"check_runs":[{"name":"build","status":"completed","conclusion":"success"}]}`)
	case strings.HasSuffix(r.URL.Path, "/status"):
		fmt.Fprint(w, `{"total_count":0,"statuses":[]}`)
	case strings.HasSuffix(r.URL.Path, "/actions/runs"):
		fmt.Fprint(w, `{"total_count":1,"workflow_runs":[{"id":1,"status":"completed","conclusion":"success"}]}`)
	default:
		fmt.Fprintf(w, `{"number":12,"title":"Title","state":"open","comments":%d}`, comments)
	}
}

func TestGitHubPublicRequests(t *testing.T) {
	for _, tc := range []struct {
		args []string
		uris []string
		diff bool
	}{
		{[]string{"issue", "view", "12", "--repo", publicFixtureRepo}, []string{"/repos/OTHER-OWNER/REPO/issues/12"}, false},
		{[]string{"issue", "list", "--repo", publicFixtureRepo}, []string{"/repos/OTHER-OWNER/REPO/issues?state=open&per_page=30"}, false},
		{[]string{"pr", "view", "7", "--repo", publicFixtureRepo}, []string{"/repos/OTHER-OWNER/REPO/pulls/7"}, false},
		{[]string{"pr", "list", "--repo", publicFixtureRepo}, []string{"/repos/OTHER-OWNER/REPO/pulls?state=open&per_page=30"}, false},
		{[]string{"pr", "diff", "7", "--repo", publicFixtureRepo}, []string{"/repos/OTHER-OWNER/REPO/pulls/7"}, true},
		{[]string{"search", "issues", "timeout is:open", "--repo", publicFixtureRepo}, []string{"/search/issues?q=timeout+is%3Aopen+repo%3AOTHER-OWNER%2FREPO&per_page=30"}, false},
		{[]string{"pr", "view", "7", "--comments", "--repo", publicFixtureRepo}, []string{
			"/repos/OTHER-OWNER/REPO/pulls/7",
			"/repos/OTHER-OWNER/REPO/issues/7/comments?per_page=100&page=1",
			"/repos/OTHER-OWNER/REPO/issues/7/comments?per_page=100&page=2",
		}, false},
	} {
		t.Run(strings.Join(tc.args[0:2], " "), func(t *testing.T) {
			seen := make(chan string, 4)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				wantAccept := "application/vnd.github+json"
				if tc.diff {
					wantAccept = "application/vnd.github.diff"
				}
				if r.Method != http.MethodGet || r.Header.Get("Accept") != wantAccept || r.UserAgent() != "agent-credentials-broker" {
					t.Errorf("got %s, Accept %q, User-Agent %q", r.Method, r.Header.Get("Accept"), r.UserAgent())
				}
				select {
				case seen <- r.RequestURI:
				default:
					t.Error("too many requests")
				}
				publicFixtureResponse(w, r, 250)
			}))
			defer server.Close()
			if code, _, stderr := runPublicFixture(t, server.URL, tc.args...); code != 0 {
				t.Fatalf("exit %d, stderr %q", code, stderr)
			}
			if n := len(seen); n != len(tc.uris) {
				t.Fatalf("got %d requests, want %d", n, len(tc.uris))
			}
			for _, want := range tc.uris {
				if got := <-seen; got != want {
					t.Errorf("request %s, want %s", got, want)
				}
			}
		})
	}
}

func TestGitHubPublicDoesNotReachTheBrokerOrSendTokens(t *testing.T) {
	// Darwin limits Unix socket paths to 103 bytes, including the state path.
	home, err := os.MkdirTemp("/tmp", "acb")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(home) })
	t.Setenv("HOME", home)
	const ghToken, githubToken, leasedToken = "fixture-gh-env", "fixture-github-env", "fixture-leased-token"
	t.Setenv("GH_TOKEN", ghToken)
	t.Setenv("GITHUB_TOKEN", githubToken)

	dir := daemon.StateDir(home)
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte("invalid fixture config"), 0600); err != nil {
		t.Fatal(err)
	}
	b := &broker{now: time.Now, loadStores: fixtureStores(config{
		GitHubIdentities: map[string]*brokerconfig.GitHubRoute{"other-owner": {Login: "other-owner", Credential: "daily", GitCredentialRepositories: []string{publicFixtureRepo}}},
		Tools:            map[string]string{"gh": "/usr/bin/false"},
	}, map[string]string{"daily": leasedToken})}
	unlockFixture(t, b, stubUnlock)
	t.Cleanup(func() { b.handle(context.Background(), request{Action: "lock"}) })
	if got := requestCLICredential(t, b, "github.com", publicFixtureRepo, "gh"); got.Token != leasedToken {
		t.Fatal("fixture lease cannot lend the fixture token")
	}

	listener, err := net.Listen("unix", filepath.Join(dir, "broker.sock"))
	if err != nil {
		t.Fatal(err)
	}
	var connections atomic.Int32
	socket := &http.Server{Handler: b, ConnContext: func(ctx context.Context, _ net.Conn) context.Context {
		connections.Add(1)
		return ctx
	}}
	done := make(chan struct{})
	go func() { _ = socket.Serve(listener); close(done) }()
	t.Cleanup(func() { _ = socket.Close(); <-done })

	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if _, ok := r.Header["Authorization"]; ok {
			t.Error("authorization header reached the server")
		}
		for _, token := range []string{ghToken, githubToken, leasedToken} {
			if strings.Contains(r.RequestURI, token) || strings.Contains(r.Host, token) || strings.Contains(fmt.Sprint(r.Header), token) {
				t.Error("fixture credential reached the server")
			}
		}
		publicFixtureResponse(w, r, 250)
	}))
	defer server.Close()
	for _, tc := range publicReadForms {
		before := requests.Load()
		if code, _, stderr := runPublicFixture(t, server.URL, tc.args...); code != 0 || requests.Load() <= before {
			t.Errorf("%q: exit %d, stderr %q, requests %d", tc.args, code, stderr, requests.Load()-before)
		}
	}
	if n := connections.Load(); n != 0 {
		t.Fatalf("got %d broker connections, want none", n)
	}
}

func TestGitHubPublicDoesNotUseNetrc(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := r.Header["Authorization"]; ok {
			t.Error("authorization header reached the server")
		}
		publicFixtureResponse(w, r, 0)
	}))
	defer server.Close()
	host, _, err := net.SplitHostPort(server.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	netrc := "machine " + host + " login fixture-user password fixture-password\n" +
		"machine api.github.com login fixture-user password fixture-password\n"
	if err := os.WriteFile(filepath.Join(home, ".netrc"), []byte(netrc), 0600); err != nil {
		t.Fatal(err)
	}
	if code, _, stderr := runPublicFixture(t, server.URL, "pr", "view", "7", "--repo", publicFixtureRepo); code != 0 {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
}

func TestGitHubPublicCommentRequestCount(t *testing.T) {
	for _, tc := range []struct {
		comments, requests int
		flag               bool
	}{{100, 2, true}, {250, 3, true}, {250, 1, false}, {0, 2, true}} {
		t.Run(fmt.Sprintf("%d/flag=%t", tc.comments, tc.flag), func(t *testing.T) {
			var seen atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				seen.Add(1)
				publicFixtureResponse(w, r, tc.comments)
			}))
			defer server.Close()
			args := []string{"issue", "view", "12", "--repo", publicFixtureRepo}
			if tc.flag {
				args = append(args, "--comments")
			}
			if code, _, stderr := runPublicFixture(t, server.URL, args...); code != 0 || int(seen.Load()) != tc.requests {
				t.Fatalf("exit %d, stderr %q, requests %d, want %d", code, stderr, seen.Load(), tc.requests)
			}
		})
	}
}

func TestGitHubPublicStopsAtRedirect(t *testing.T) {
	var seen atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen.Add(1)
		http.Redirect(w, r, "/elsewhere", http.StatusMovedPermanently)
	}))
	defer server.Close()
	code, stdout, _ := runPublicFixture(t, server.URL, "issue", "view", "12", "--repo", publicFixtureRepo, "--comments")
	if code != 69 || stdout != "" || seen.Load() != 1 {
		t.Fatalf("exit %d, stdout %q, requests %d", code, stdout, seen.Load())
	}
}

func TestGitHubPublicDoesNotReplayARequest(t *testing.T) {
	var seen atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if seen.Add(1) == 1 {
			publicFixtureResponse(w, r, 250)
			return
		}
		conn, _, err := http.NewResponseController(w).Hijack()
		if err != nil {
			t.Error(err)
			io.WriteString(w, "fixture could not drop connection")
			return
		}
		_ = conn.Close()
	}))
	defer server.Close()
	code, stdout, _ := runPublicFixture(t, server.URL, "issue", "view", "12", "--repo", publicFixtureRepo, "--comments")
	if code != 69 || stdout != "" || seen.Load() != 2 {
		t.Fatalf("exit %d, stdout %q, requests %d", code, stdout, seen.Load())
	}
}

func assertPublicJSON(t *testing.T, got, want string) {
	t.Helper()
	var actual, expected any
	if json.Unmarshal([]byte(got), &actual) != nil || json.Unmarshal([]byte(want), &expected) != nil || !reflect.DeepEqual(actual, expected) {
		t.Fatalf("got %s, want %s", got, want)
	}
}

func TestGitHubPublicIssueView(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `{
			"number":12,"title":"A pull request","state":"closed","user":null,"created_at":"2026-10-01T00:00:00Z",
			"updated_at":"2026-10-04T00:00:00Z","closed_at":"2026-10-03T00:00:00Z",
			"labels":[{"id":6,"color":"blue","name":"bug"}],"body":"line 1\n\u001b[31mline 2",
			"html_url":"https://github.com/other-owner/repo/pull/12","comments":4,
			"pull_request":{"url":"provider API URL"},"node_id":"extra provider field"
		}`)
	}))
	defer server.Close()
	code, stdout, stderr := runPublicFixture(t, server.URL, "issue", "view", "12", "--repo", publicFixtureRepo)
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	if strings.ContainsRune(stdout, '\x1b') || strings.Count(stdout, "\n") != 1 || !strings.Contains(stdout, `\n\u001b`) {
		t.Errorf("item body is not escaped: %q", stdout)
	}
	assertPublicJSON(t, stdout, `{
		"number":12,"title":"A pull request","state":"closed","author":null,"createdAt":"2026-10-01T00:00:00Z",
		"updatedAt":"2026-10-04T00:00:00Z","closedAt":"2026-10-03T00:00:00Z","labels":["bug"],
		"body":"line 1\n\u001b[31mline 2","url":"https://github.com/other-owner/repo/pull/12",
		"commentCount":4,"isPullRequest":true
	}`)
}

func TestGitHubPublicPRViewWithComments(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/comments") {
			fmt.Fprint(w, `[
				{"user":{"login":"alice","id":21},"created_at":"2026-10-01T00:00:00Z","body":"First","html_url":"comment 1","id":61},
				{"user":null,"created_at":"2026-10-02T00:00:00Z","body":"Second","html_url":"comment 2"},
				{"user":{"login":"bob"},"created_at":"2026-10-03T00:00:00Z","body":"Third","html_url":"comment 3"}
			]`)
			return
		}
		fmt.Fprint(w, `{
			"number":7,"title":"Title","state":"open","user":{"login":"alice","id":21},"created_at":"2026-10-01T00:00:00Z",
			"updated_at":"2026-10-04T00:00:00Z","closed_at":null,"labels":[],"body":"Description",
			"html_url":"https://github.com/other-owner/repo/pull/7","comments":3,"draft":true,"merged":false,
			"base":{"label":"base:main","ref":"main"},"head":{"label":"fork:patch","ref":"patch"},"review_comments":64
		}`)
	}))
	defer server.Close()
	code, stdout, stderr := runPublicFixture(t, server.URL, "pr", "view", "7", "--repo", publicFixtureRepo, "--comments")
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	assertPublicJSON(t, stdout, `{
		"number":7,"title":"Title","state":"open","author":"alice","createdAt":"2026-10-01T00:00:00Z",
		"updatedAt":"2026-10-04T00:00:00Z","closedAt":null,"labels":[],"body":"Description",
		"url":"https://github.com/other-owner/repo/pull/7","commentCount":3,
		"draft":true,"merged":false,"base":"base:main","head":"fork:patch","commentsTruncated":false,
		"comments":[
			{"author":"alice","createdAt":"2026-10-01T00:00:00Z","body":"First","url":"comment 1"},
			{"author":null,"createdAt":"2026-10-02T00:00:00Z","body":"Second","url":"comment 2"},
			{"author":"bob","createdAt":"2026-10-03T00:00:00Z","body":"Third","url":"comment 3"}
		]
	}`)
}

func TestGitHubPublicCapsCommentsAtTheOldest200(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/comments") {
			publicFixtureResponse(w, r, 250)
			return
		}
		start := 1
		if r.URL.Query().Get("page") == "2" {
			start = 101
		}
		page := make([]map[string]any, 0, 100)
		for number := start; number < start+100; number++ {
			page = append(page, map[string]any{"id": number, "body": fmt.Sprintf("comment %d", number)})
		}
		_ = json.NewEncoder(w).Encode(page)
	}))
	defer server.Close()
	code, stdout, stderr := runPublicFixture(t, server.URL, "issue", "view", "12", "--repo", publicFixtureRepo, "--comments")
	var result struct {
		CommentCount      int
		Comments          []struct{ Body string }
		CommentsTruncated bool
	}
	if code != 0 || stderr != "" || json.Unmarshal([]byte(stdout), &result) != nil {
		t.Fatalf("exit %d, stderr %q, unusable output", code, stderr)
	}
	if result.CommentCount != 250 || len(result.Comments) != 200 || !result.CommentsTruncated {
		t.Fatalf("count %d, got %d comments, truncated %t", result.CommentCount, len(result.Comments), result.CommentsTruncated)
	}
	for i, comment := range result.Comments {
		if want := fmt.Sprintf("comment %d", i+1); comment.Body != want {
			t.Fatalf("comment %d: got %q, want %q", i+1, comment.Body, want)
		}
	}
}

func TestGitHubPublicIssueListOmitsPullRequests(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `[
			{"number":3,"title":"Issue","state":"open","user":{"login":"alice","id":21},"updated_at":"later","html_url":"issue 3","body":"extra"},
			{"number":2,"title":"PR","state":"open","pull_request":{"url":"extra"}},
			{"number":1,"title":"Issue","state":"open","user":null,"updated_at":"earlier","html_url":"issue 1"}
		]`)
	}))
	defer server.Close()
	code, stdout, stderr := runPublicFixture(t, server.URL, "issue", "list", "--repo", publicFixtureRepo)
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	assertPublicJSON(t, stdout, `[
		{"number":3,"title":"Issue","state":"open","author":"alice","updatedAt":"later","url":"issue 3"},
		{"number":1,"title":"Issue","state":"open","author":null,"updatedAt":"earlier","url":"issue 1"}
	]`)
}

func TestGitHubPublicPRListCapsAtNewest30(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		var page []map[string]any
		for i := 45; i > 0; i-- {
			page = append(page, map[string]any{"number": i, "title": "PR", "state": "open", "updated_at": "time", "html_url": "pull URL", "draft": true})
		}
		_ = json.NewEncoder(w).Encode(page)
	}))
	defer server.Close()
	code, stdout, stderr := runPublicFixture(t, server.URL, "pr", "list", "--repo", publicFixtureRepo)
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	want := make([]string, 0, 30)
	for i := 45; i > 15; i-- {
		want = append(want, fmt.Sprintf(`{"number":%d,"title":"PR","state":"open","author":null,"updatedAt":"time","url":"pull URL"}`, i))
	}
	assertPublicJSON(t, stdout, "["+strings.Join(want, ",")+"]")
}

func TestGitHubPublicSearchResult(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		var page []map[string]any
		for i := 1; i <= 33; i++ {
			item := map[string]any{"number": i, "title": "Match", "state": "open", "updated_at": "time", "html_url": "match URL", "score": 0.1}
			if i == 1 {
				item["pull_request"] = map[string]any{"url": "extra"}
			}
			page = append(page, item)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"total_count": 85, "incomplete_results": true, "items": page, "extra": true})
	}))
	defer server.Close()
	code, stdout, stderr := runPublicFixture(t, server.URL, "search", "issues", "timeout is:open", "--repo", publicFixtureRepo)
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	want := make([]string, 0, 30)
	for i := 1; i <= 30; i++ {
		want = append(want, fmt.Sprintf(`{"number":%d,"title":"Match","state":"open","author":null,"updatedAt":"time","url":"match URL","isPullRequest":%t}`, i, i == 1))
	}
	assertPublicJSON(t, stdout, `{"totalCount":85,"incompleteResults":true,"items":[`+strings.Join(want, ",")+"]}")
}

func TestGitHubPublicDiffStopsAfterOneMiB(t *testing.T) {
	const capBytes = 1048576
	diff := strings.Repeat("x", capBytes-1) + "\n" + strings.Repeat("y", 2*capBytes)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, diff)
	}))
	defer server.Close()
	code, stdout, stderr := runPublicFixture(t, server.URL, "pr", "diff", "7", "--repo", publicFixtureRepo)
	if code != 0 || stdout != diff[:capBytes] || stderr != "gh-agent public: the diff is longer than 1 MiB; output stops there.\n" {
		t.Fatalf("exit %d, stdout %d bytes, stderr %q", code, len(stdout), stderr)
	}
}

func TestGitHubPublicFailures(t *testing.T) {
	for _, tc := range []struct {
		name       string
		status     int
		search     bool
		body, want string
	}{
		{"not found", 404, false, "Example provider text", "GitHub found no such public repository, issue, or pull request."},
		{"bad gateway", 502, false, "Example provider text", "GitHub refused the request with HTTP 502."},
		{"search refused", 422, true, "Example provider text", "GitHub rejected the search. Check the query; the repository may not be public."},
		{"other 422", 422, false, "Example provider text", "GitHub refused the request with HTTP 422."},
		{"malformed redirect", 301, false, "Example provider text", "GitHub refused the request with HTTP 301."},
		{"unexpected JSON", 200, false, `{"error":"Example provider text"}`, "GitHub's response could not be read."},
		{"null JSON", 200, false, "null", "GitHub's response could not be read."},
		{"oversized JSON", 200, false, "[]" + strings.Repeat(" ", 8<<20), "GitHub's response could not be read."},
		{"no response", 0, false, "", "the GitHub request did not complete."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var seen atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				seen.Add(1)
				if tc.status == 301 {
					w.Header().Set("Location", "https://example.invalid/%zz")
				}
				w.WriteHeader(tc.status)
				io.WriteString(w, tc.body)
			}))
			defer server.Close()
			wantRequests := int32(1)
			if tc.status == 0 {
				server.Close()
				wantRequests = 0
			}
			args := []string{"pr", "list", "--repo", publicFixtureRepo}
			if tc.search {
				args = []string{"search", "issues", "timeout is:open", "--repo", publicFixtureRepo}
			}
			code, stdout, stderr := runPublicFixture(t, server.URL, args...)
			if code != 69 || stdout != "" || stderr != "gh-agent public: "+tc.want+"\n" || seen.Load() != wantRequests {
				t.Fatalf("exit %d, stdout %q, stderr %q, requests %d", code, stdout, stderr, seen.Load())
			}
		})
	}
}

func TestGitHubPublicRateLimit(t *testing.T) {
	const (
		spent = "gh-agent public: GitHub's anonymous rate limit is spent. This command sends no credential and does not retry.\n"
		reset = "gh-agent public: GitHub's anonymous rate limit is spent until 2026-12-23T04:26:40Z. This command sends no credential and does not retry.\n"
	)
	for _, tc := range []struct {
		name                 string
		status               int
		remaining, epoch     string
		firstRequestSucceeds bool
		message              string
	}{
		{"spent on item", 403, "0", "1798000000", false, reset},
		{"spent on comments", 429, "0", "1798000000", true, reset},
		{"missing reset", 403, "0", "", false, spent},
		{"invalid reset", 403, "0", "Example provider text", false, spent},
		{"out-of-range reset", 429, "0", "9223372036854775807", false, spent},
		{"other 403", 403, "", "", false, "gh-agent public: GitHub refused the request with HTTP 403.\n"},
		{"other 429", 429, "1", "1798000000", false, "gh-agent public: GitHub refused the request with HTTP 429.\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var seen atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if _, ok := r.Header["Authorization"]; ok {
					t.Error("authorization header reached the server")
				}
				if seen.Add(1) == 1 && tc.firstRequestSucceeds {
					publicFixtureResponse(w, r, 250)
					return
				}
				if tc.remaining != "" {
					w.Header().Set("X-RateLimit-Remaining", tc.remaining)
				}
				if tc.epoch != "" {
					w.Header().Set("X-RateLimit-Reset", tc.epoch)
				}
				w.WriteHeader(tc.status)
				fmt.Fprint(w, "Example provider text")
			}))
			defer server.Close()
			wantRequests := int32(1)
			if tc.firstRequestSucceeds {
				wantRequests = 2
			}
			code, stdout, stderr := runPublicFixture(t, server.URL, "issue", "view", "12", "--repo", publicFixtureRepo, "--comments")
			if code != 69 || stdout != "" || stderr != tc.message || seen.Load() != wantRequests {
				t.Fatalf("exit %d, stdout %q, stderr %q, requests %d", code, stdout, stderr, seen.Load())
			}
		})
	}
}

type publicFailedWriter struct{}

func (publicFailedWriter) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }

func TestGitHubPublicReportsOutputWriteFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		publicFixtureResponse(w, r, 0)
	}))
	defer server.Close()
	var stderr bytes.Buffer
	args := []string{"public", "pr", "list", "--repo", publicFixtureRepo}
	code := dispatchGHAgent(args, server.URL, forbidAccountLookup(t), publicFailedWriter{}, &stderr)
	if code != 74 || stderr.Len() != 0 {
		t.Fatalf("exit %d, stderr %q", code, stderr.String())
	}
}

func TestGitHubPublicReviewsListsNewestCommentsOldestFirst(t *testing.T) {
	for _, tc := range []struct {
		name      string
		next      bool
		truncated bool
	}{
		{"one page", false, false},
		{"a further page", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var paths []string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Authorization") != "" {
					t.Error("a public read sent a credential")
				}
				paths = append(paths, r.URL.RequestURI())
				switch r.URL.Path {
				case "/repos/OTHER-OWNER/REPO/pulls/7/reviews":
					fmt.Fprint(w, `[{"id":1,"user":{"login":"maintainer"},"state":"CHANGES_REQUESTED","submitted_at":"2026-01-01T00:00:00Z","body":"See notes","html_url":"r1"}]`)
				case "/repos/OTHER-OWNER/REPO/pulls/7/comments":
					if tc.next {
						w.Header().Set("Link", `<https://api.github.com/x?page=2>; rel="next", <https://api.github.com/x?page=2>; rel="last"`)
					}
					fmt.Fprint(w, `[{"id":30,"pull_request_review_id":1,"in_reply_to_id":20,"user":{"login":"owner"},"created_at":"2026-01-03T00:00:00Z","path":"a.go","line":4,"body":"Fixed","html_url":"c30"},
						{"id":20,"pull_request_review_id":1,"user":{"login":"maintainer"},"created_at":"2026-01-02T00:00:00Z","path":"a.go","line":4,"body":"Rename this","html_url":"c20"}]`)
				default:
					t.Errorf("unexpected request %s", r.URL.Path)
				}
			}))
			defer server.Close()
			code, out, errOut := runPublicFixture(t, server.URL, "pr", "reviews", "7", "--repo", publicFixtureRepo)
			var got publicReviews
			if code != 0 || errOut != "" || json.Unmarshal([]byte(out), &got) != nil {
				t.Fatalf("exit %d, stdout %q, stderr %q", code, out, errOut)
			}
			if len(paths) != 2 || !strings.Contains(paths[1], "direction=desc") {
				t.Fatalf("requests %q", paths)
			}
			if len(got.Reviews) != 1 || got.ReviewsTruncated || len(got.ReviewComments) != 2 ||
				got.ReviewComments[0].ID != 20 || got.ReviewComments[1].ID != 30 || *got.ReviewComments[1].InReplyToID != 20 ||
				got.ReviewCommentsTruncated != tc.truncated {
				t.Fatalf("wrong reviews: %+v", got)
			}
		})
	}
}
