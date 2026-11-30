package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	brokerconfig "github.com/deinspanjer/agent-credentials-broker/internal/config"
)

type githubTransport func(*http.Request) (*http.Response, error)

func (f githubTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestUpstreamRequiresClassicTokenWhenGitHubReportsNoScopes(t *testing.T) {
	const token = "fixture-upstream"
	var calls []string
	client := &http.Client{Transport: githubTransport(func(r *http.Request) (*http.Response, error) {
		calls = append(calls, r.Method+" "+r.URL.Path)
		if r.Header.Get("Authorization") != "Bearer "+token {
			t.Fatal("the upstream actor check received another credential")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"login":"owner"}`))}, nil
	})}
	cfg := config{GitHubIdentities: map[string]*brokerconfig.GitHubRoute{"owner": {
		Login: "owner", Credential: "daily", UpstreamCredential: "up", UpstreamRepositories: []string{"project/tool"},
	}}}
	b := broker{now: time.Now, upstream: upstreamWithClient(client),
		loadStores: fixtureStores(cfg, map[string]string{"daily": "fixture-daily", "up": token})}
	unlockFixture(t, &b, stubUnlock)
	defer b.handle(t.Context(), request{Action: "lock"})
	got := b.handle(t.Context(), request{Action: "gh-upstream",
		GHArgs: []string{"issue", "comment", "3", "--repo", "project/tool", "--body", "Fixture"}})
	if got.Code != 69 || got.Error != "upstream credential must be a classic personal access token" ||
		!slices.Equal(calls, []string{"GET /user"}) {
		t.Fatalf("unexpected upstream result: %+v, calls: %v", got, calls)
	}
}

func TestUpstreamOnlyPostsTheReviewedPublicPR(t *testing.T) {
	args := []string{"pr", "create", "--repo", "project/tool", "--head", "owner:fix", "--base", "main", "--title", "A title", "--body", "line one\nline two"}
	for _, tc := range []struct {
		name, scopes, visibility string
		allow, gistGrant         bool
	}{
		{"approved public PR", "public_repo", "false", true, false},
		{"shared inbox credential", "notifications, public_repo", "false", true, false},
		{"gist with its grant", "public_repo, gist", "false", true, true},
		{"gist without its grant", "public_repo, gist", "false", false, false},
		{"gist grant does not require gist for a write", "public_repo", "false", true, true},
		{"gist grant does not relax other scopes", "public_repo, gist, read:org", "false", false, true},
		{"gist grant still requires public_repo", "gist, notifications", "false", false, true},
		{"inbox only", "notifications", "false", false, false},
		{"unexpected extra scope", "notifications, public_repo, read:org", "false", false, false},
		{"broader grant", "repo", "false", false, false},
		{"private base", "public_repo", "true", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			posts := 0
			client := &http.Client{Transport: githubTransport(func(r *http.Request) (*http.Response, error) {
				if r.URL.Host != "api.github.com" {
					t.Fatal("wrong host")
				}
				h := http.Header{}
				status := 200
				data := ""
				auth := r.Header.Get("Authorization")
				switch r.Method + " " + r.URL.Path {
				case "GET /user":
					if auth != "Bearer fixture-upstream" {
						t.Fatal("wrong identity credential")
					}
					h.Set("X-OAuth-Scopes", tc.scopes)
					data = `{"login":"owner"}`
				case "GET /repos/project/tool":
					if auth != "" {
						t.Fatal("visibility check not public")
					}
					data = `{"full_name":"project/tool","private":` + tc.visibility + `}`
				case "POST /repos/project/tool/pulls":
					if auth != "Bearer fixture-upstream" {
						t.Fatal("wrong write credential")
					}
					var p map[string]string
					if json.NewDecoder(r.Body).Decode(&p) != nil || len(p) != 4 || p["head"] != "owner:fix" || p["base"] != "main" || p["title"] != "A title" || p["body"] != "line one\nline two" {
						t.Fatal("changed requested PR")
					}
					posts++
					status = 201
					data = `{"number":3,"user":{"login":"owner"},"html_url":"https://github.com/project/tool/pull/3"}`
				default:
					t.Fatal("unexpected GitHub call", r.Method, r.URL.Path)
				}
				return &http.Response{StatusCode: status, Header: h, Body: io.NopCloser(strings.NewReader(data))}, nil
			})}
			cfg := config{GitHubIdentities: map[string]*brokerconfig.GitHubRoute{"owner": {Login: "owner", Credential: "daily",
				UpstreamCredential: "up", UpstreamRepositories: []string{"project/tool"}, GistGitCredential: tc.gistGrant}}}
			b := broker{now: time.Now, upstream: upstreamWithClient(client), loadStores: fixtureStores(cfg, map[string]string{"daily": "fixture-daily", "up": "fixture-upstream"})}
			b.handle(t.Context(), stubUnlock)
			defer b.handle(t.Context(), request{Action: "lock"})
			got := b.handle(t.Context(), request{Action: "gh-upstream", GHArgs: args})
			if tc.allow {
				if posts != 1 || got.Output != "https://github.com/project/tool/pull/3\n" {
					t.Fatal(got)
				}
			} else if posts != 0 || got.Code == 0 {
				t.Fatal("unexpected write", got)
			}
		})
	}
}
func TestCreateRequiresInlineReviewedValues(t *testing.T) {
	for _, args := range [][]string{
		{"issue", "create", "--repo", "third/repo", "--title", "title", "--body-file", "notes.md"},
		{"issue", "create", "--repo", "third/repo", "--title", "title", "--body", "text", "--head", "owner:branch"},
		{"pr", "create", "--repo", "third/repo", "--title", "t", "--body", "b", "--head", "branch", "--base", "main"},
		{"pr", "create", "--repo", "third/repo", "--title", "t", "--body", "b", "--head", "owner:branch"},
	} {
		if _, _, ok := parseUpstreamWrite(args); ok {
			t.Fatalf("accepted unsupported arguments: %q", args)
		}
	}
}

func TestCommentParserRequiresInlineNumberRepoAndBody(t *testing.T) {
	for _, kind := range []string{"issue", "pr"} {
		repo := "third/repo"
		args := []string{kind, "comment", "12", "--repo", repo, "--body", "line one\nline two"}
		got, route, ok := parseUpstreamWrite(args)
		if !ok || route != "" || got.kind != kind || got.number != 12 || got.repo != repo || got.body != args[6] {
			t.Fatalf("wrong comment for %s: %#v", kind, got)
		}
	}
	for _, args := range [][]string{
		{"issue", "comment", "--repo", "third/repo", "--body", "text"},
		{"issue", "comment", "owner/repo#12", "--repo", "third/repo", "--body", "text"},
		{"issue", "comment", "0", "--repo", "third/repo", "--body", "text"},
		{"issue", "comment", "12", "--repo", "third/repo", "--body", ""},
		{"issue", "comment", "12", "--repo", "third/repo", "--body-file", "notes.md"},
		{"issue", "comment", "12", "--repo", "third/repo", "--body", "text", "--edit-last"},
		{"issue", "comment", "12", "-R", "third/repo", "--body", "text"},
		{"issue", "comment", "12", "--repo", "third/repo", "--body", "text", "--route"},
		{"issue", "comment", "12", "--repo", "third/repo", "--body", "text", "--route", ""},
		{"issue", "comment", "12", "--repo", "third/repo", "--body", "text", "--route", "bad/name"},
		{"issue", "comment", "12", "--route", "work", "--repo", "third/repo", "--body", "text", "--route", "work"},
		{"--route", "work", "issue", "comment", "12", "--repo", "third/repo", "--body", "text"},
	} {
		if _, _, ok := parseUpstreamWrite(args); ok {
			t.Fatalf("accepted invalid comment: %q", args)
		}
	}
	// --route may appear once anywhere among the flags; a flag's value is never read as one.
	for _, tc := range []struct {
		args        []string
		route, body string
	}{
		{[]string{"issue", "comment", "12", "--route", "work", "--repo", "third/repo", "--body", "text"}, "work", "text"},
		{[]string{"pr", "create", "--repo", "third/repo", "--title", "t", "--route", "work", "--body", "b", "--head", "work:fix", "--base", "main"}, "work", "b"},
		{[]string{"issue", "comment", "12", "--repo", "third/repo", "--body", "--route"}, "", "--route"},
	} {
		got, route, ok := parseUpstreamWrite(tc.args)
		if !ok || route != tc.route || got.body != tc.body {
			t.Fatalf("wrong route or body for %q: %q %#v", tc.args, route, got)
		}
	}
}

// Each upstream write selects one route by name, or the only route, before
// any provider call, and uses only that route's classic token and login.
func TestUpstreamSelectsOneRoute(t *testing.T) {
	var calls []string
	client := &http.Client{Transport: githubTransport(func(r *http.Request) (*http.Response, error) {
		auth := r.Header.Get("Authorization")
		calls = append(calls, r.Method+" "+r.URL.Path+" "+auth)
		login := map[string]string{"Bearer fixture-owner-classic": "owner", "Bearer fixture-work-classic": "work-user"}
		h := http.Header{}
		h.Set("X-OAuth-Scopes", "public_repo")
		status, data := 200, ""
		switch r.Method + " " + r.URL.Path {
		case "GET /user":
			data = fmt.Sprintf(`{"login":%q}`, login[auth])
		case "GET /repos/community/tool":
			data = `{"full_name":"community/tool","private":false}`
		case "POST /repos/community/tool/issues/3/comments":
			status = 201
			data = fmt.Sprintf(`{"id":5,"user":{"login":%q},"html_url":"https://github.com/community/tool/issues/3#issuecomment-5"}`, login[auth])
		default:
			t.Fatal("unexpected GitHub call", r.Method, r.URL.Path)
		}
		return &http.Response{StatusCode: status, Header: h, Body: io.NopCloser(strings.NewReader(data))}, nil
	})}
	routes := map[string]*brokerconfig.GitHubRoute{
		"owner": {Login: "owner", Credential: "owner-daily", UpstreamCredential: "owner-classic", GitCredentialRepositories: []string{"owner/*"}},
		"work":  {Login: "work-user", Credential: "work-daily", UpstreamCredential: "work-classic", GitCredentialRepositories: []string{"community/granted"}},
		"plain": {Login: "plain", Credential: "plain-daily"},
	}
	cfg := config{GitHubIdentities: routes}
	b := broker{now: time.Now, upstream: upstreamWithClient(client), loadStores: fixtureStores(cfg, map[string]string{
		"owner-daily": "fixture-owner-daily", "owner-classic": "fixture-owner-classic",
		"work-daily": "fixture-work-daily", "work-classic": "fixture-work-classic", "plain-daily": "fixture-plain-daily",
	})}
	unlockFixture(t, &b, stubUnlock)
	defer b.handle(t.Context(), request{Action: "lock"})
	comment := func(repo string, extra ...string) reply {
		return b.handle(t.Context(), request{Action: "gh-upstream",
			GHArgs: append([]string{"issue", "comment", "3", "--repo", repo, "--body", "Text"}, extra...)})
	}
	for _, tc := range []struct {
		name  string
		got   reply
		code  int
		error string
	}{
		{"several routes without a name", comment("community/tool"), 64, "config.json has several GitHub routes; name one with --route NAME"},
		{"unknown route", comment("community/tool", "--route", "missing"), 77, "unknown GitHub route"},
		{"route without a classic token", comment("community/tool", "--route", "plain"), 77, "this GitHub route has no upstreamCredential"},
		{"route's own wildcard grant", comment("owner/repo", "--route", "owner"), 77, "this route grants the repository; use gh in a routed checkout"},
		{"route's own exact grant", comment("community/granted", "--route", "work"), 77, "this route grants the repository; use gh in a routed checkout"},
		{"head of another login", b.handle(t.Context(), request{Action: "gh-upstream", GHArgs: []string{"pr", "create", "--repo", "community/tool",
			"--title", "t", "--body", "b", "--head", "owner:fix", "--base", "main", "--route", "work"}}), 77, "upstream target is not enabled"},
	} {
		if tc.got.Code != tc.code || tc.got.Error != tc.error || len(calls) != 0 {
			t.Fatalf("%s: %#v, calls %q", tc.name, tc.got, calls)
		}
	}
	if got := comment("community/tool", "--route", "work"); got.Output != "https://github.com/community/tool/issues/3#issuecomment-5\n" {
		t.Fatalf("named route did not post: %#v", got)
	}
	if !slices.Equal(calls, []string{"GET /user Bearer fixture-work-classic", "GET /repos/community/tool ",
		"POST /repos/community/tool/issues/3/comments Bearer fixture-work-classic"}) {
		t.Fatalf("the named route's classic token was not the only credential: %q", calls)
	}
	calls = nil
	delete(routes, "work")
	delete(routes, "plain")
	if got := comment("community/tool"); got.Code != 0 || !slices.Equal(calls, []string{"GET /user Bearer fixture-owner-classic",
		"GET /repos/community/tool ", "POST /repos/community/tool/issues/3/comments Bearer fixture-owner-classic"}) {
		t.Fatalf("the only route was not selected without --route: %#v %q", got, calls)
	}
}

func TestCommentSendsOnePostAndConfirmsGitHubResponse(t *testing.T) {
	const repo, body = "community/tool", "Example text\nsecond line"
	const issueURL = "https://github.com/community/tool/issues/12#issuecomment-123"
	const pullURL = "https://github.com/community/tool/pull/7#issuecomment-123"
	for _, tc := range []struct {
		name, kind, number, author, scopes, visibility, url string
		status, calls                                       int
		ok                                                  bool
	}{
		{"upstream issue", "issue", "12", "owner", "public_repo", "false", issueURL, 201, 3, true},
		{"upstream pull request", "pr", "7", "owner", "public_repo, notifications", "false", pullURL, 201, 3, true},
		{"private repository", "issue", "12", "owner", "public_repo", "true", issueURL, 201, 2, false},
		{"wider scope", "issue", "12", "owner", "repo", "false", issueURL, 201, 1, false},
		{"other author", "issue", "12", "other", "public_repo", "false", issueURL, 201, 3, false},
		{"other number", "issue", "12", "owner", "public_repo", "false", "https://github.com/community/tool/issues/13#issuecomment-123", 201, 3, false},
		{"other repository", "issue", "12", "owner", "public_repo", "false", "https://github.com/other/tool/issues/12#issuecomment-123", 201, 3, false},
		{"other comment ID", "issue", "12", "owner", "public_repo", "false", strings.TrimSuffix(issueURL, "123") + "124", 201, 3, false},
		{"post redirect", "issue", "12", "owner", "public_repo", "false", issueURL, 302, 3, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls []string
			client := &http.Client{Transport: githubTransport(func(r *http.Request) (*http.Response, error) {
				call := r.Method + " " + r.URL.Path
				calls = append(calls, call)
				h := make(http.Header)
				status, data := 200, ""
				switch call {
				case "GET /user":
					h.Set("X-OAuth-Scopes", tc.scopes)
					data = `{"login":"owner"}`
				case "GET /repos/" + repo:
					data = fmt.Sprintf(`{"full_name":%q,"private":%s}`, repo, tc.visibility)
				case "POST /repos/" + repo + "/issues/" + tc.number + "/comments":
					var got map[string]string
					if json.NewDecoder(r.Body).Decode(&got) != nil || len(got) != 1 || got["body"] != body {
						t.Fatal("POST did not contain only the reviewed body")
					}
					status = tc.status
					h.Set("Location", "https://api.github.com/redirect-must-not-run")
					data = fmt.Sprintf(`{"id":123,"user":{"login":%q},"html_url":%q}`, tc.author, tc.url)
				default:
					t.Fatalf("unexpected request: %s", call)
				}
				return &http.Response{StatusCode: status, Header: h, Body: io.NopCloser(strings.NewReader(data))}, nil
			})}
			c, _, ok := parseUpstreamWrite([]string{tc.kind, "comment", tc.number, "--repo", repo, "--body", body})
			if !ok {
				t.Fatal("valid request did not parse")
			}
			out, err := upstreamWithClient(client).write(t.Context(), "fixture-upstream", "owner", c, false)
			want := []string{"GET /user", "GET /repos/" + repo, "POST /repos/" + repo + "/issues/" + tc.number + "/comments"}
			if !slices.Equal(calls, want[:tc.calls]) {
				t.Fatalf("requests: %q, want %q", calls, want[:tc.calls])
			}
			if tc.ok {
				if err != nil || out != tc.url+"\n" {
					t.Fatalf("expected confirmed comment URL; got %q, %v", out, err)
				}
			} else if out != "" || err == nil || tc.calls == 3 && !strings.Contains(err.Error(), "before retrying") {
				t.Fatalf("unconfirmed write did not stop: %q, %v", out, err)
			}
		})
	}
}

func TestCommentRouteDenialNeverTriesTheOtherCredential(t *testing.T) {
	const personal, upstream = "fixture/personal", "fixture/upstream"
	cfg := config{GitHubIdentities: map[string]*brokerconfig.GitHubRoute{"owner": {Login: "owner", Credential: "daily",
		GitCredentialRepositories: []string{"owner/*"}, UpstreamCredential: "classic", UpstreamRepositories: []string{"community/tool"}}}}
	var attempts []string
	b := broker{
		now: time.Now,
		loadStores: func() (storeConfig, error) {
			return fixtureIsles(cfg, map[string]stubStore{
				personal: localStub(map[string]string{"daily": "fixture-daily"}),
				upstream: localStub(map[string]string{"classic": "fixture-classic"}),
			}), nil
		},
		upstream: upstreamWithClient(&http.Client{Transport: githubTransport(func(r *http.Request) (*http.Response, error) {
			const owner = `{"login":"owner"}`
			status, data := 200, owner
			h := make(http.Header)
			h.Set("X-OAuth-Scopes", "public_repo")
			if r.Method == "GET" && r.URL.Path == "/repos/community/tool" {
				data = `{"full_name":"community/tool","private":false}`
			}
			if r.Method == "POST" {
				attempts = append(attempts, r.URL.Path+" "+r.Header.Get("Authorization"))
				status, data = 403, "{}"
			}
			return &http.Response{StatusCode: status, Header: h, Body: io.NopCloser(strings.NewReader(data))}, nil
		})}),
	}
	// No provider path is executed before routing rejects the argument or lease.
	run := func(action, repo, flag string) reply {
		return b.handle(context.Background(), request{Action: action,
			GHArgs: []string{"issue", "comment", "12", "--repo", repo, flag, "text"}})
	}
	defer b.handle(t.Context(), request{Action: "lock"})
	unlockFixture(t, &b, selectUnlock(personal, "local", ""))
	if got := run("gh-upstream", "community/tool", "--body"); got.Code != 75 || got.Isle != upstream || len(attempts) != 0 {
		t.Fatalf("a locked upstream comment did not stop: %#v", got)
	}
	unlockFixture(t, &b, selectUnlock(upstream, "local", ""))
	for _, v := range [][3]string{
		{"gh-upstream", "owner/repo", "--body"}, {"gh-upstream", "elsewhere/repo", "--body"},
		{"gh-upstream", "community/tool", "--body-file"},
	} {
		if got := run(v[0], v[1], v[2]); got.Code != 77 || len(attempts) != 0 {
			t.Fatalf("an unapproved comment reached GitHub: %#v", got)
		}
	}
	if a := run("gh-upstream", "community/tool", "--body"); a.Code == 0 {
		t.Fatal("a denied comment was reported as successful")
	}
	if !slices.Equal(attempts, []string{
		"/repos/community/tool/issues/12/comments Bearer fixture-classic",
	}) {
		t.Fatalf("unexpected credential routing or retry: %q", attempts)
	}
}
