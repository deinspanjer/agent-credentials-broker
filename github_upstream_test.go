package main

import (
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

func TestUpstreamParserAcceptsOnlyTheDocumentedForms(t *testing.T) {
	const repo = "third/repo"
	for _, args := range [][]string{
		{"pr", "create", "--repo", repo, "--title", "t", "--body", "b", "--head", "owner:fix", "--base", "main", "--draft"},
		{"pr", "create", "--draft", "--repo", repo, "--title", "t", "--body", "b", "--head", "owner:fix", "--base", "main"},
		{"pr", "edit", "7", "--repo", repo, "--title", "New title"},
		{"issue", "edit", "7", "--repo", repo, "--title", "New title", "--body", "New body"},
		{"issue", "close", "12", "--repo", repo},
		{"pr", "reopen", "7", "--repo", repo, "--route", "work"},
		{"pr", "draft", "7", "--repo", repo},
		{"pr", "ready", "7", "--repo", repo},
		{"pr", "reply", "7", "--comment-id", "99", "--repo", repo, "--body", "Fixed."},
		{"comment", "edit", "555", "--repo", repo, "--body", "Corrected"},
		{"comment", "delete", "555", "--repo", repo},
		{"run", "log", "4242", "--repo", repo},
	} {
		if _, _, ok := parseUpstreamWrite(args); !ok {
			t.Errorf("rejected a documented form: %q", args)
		}
	}
	for _, args := range [][]string{
		{"issue", "create", "--repo", repo, "--title", "t", "--body", "b", "--draft"},
		{"pr", "create", "--repo", repo, "--title", "t", "--body", "b", "--head", "owner:fix", "--base", "main", "--draft", "--draft"},
		{"pr", "edit", "7", "--repo", repo},
		{"pr", "edit", "7", "--repo", repo, "--title", "  "},
		{"pr", "edit", "7", "--repo", repo, "--draft"},
		{"issue", "close", "12", "--repo", repo, "--comment", "Text"},
		{"issue", "draft", "12", "--repo", repo},
		{"pr", "draft", "7", "--repo", repo, "--body", "b"},
		{"pr", "reply", "7", "--repo", repo, "--body", "b"},
		{"pr", "reply", "7", "--comment-id", "0", "--repo", repo, "--body", "b"},
		{"pr", "reply", "7", "--comment-id", "99", "--repo", repo, "--body-file", "reply.md"},
		{"comment", "edit", "555", "--repo", repo},
		{"comment", "delete", "0", "--repo", repo},
		{"comment", "delete", "555", "--repo", repo, "--body", "b"},
		{"run", "log", "4242"},
		{"run", "view", "4242", "--repo", repo},
	} {
		if _, _, ok := parseUpstreamWrite(args); ok {
			t.Errorf("accepted an undocumented form: %q", args)
		}
	}
}

// fakeGitHub answers each "METHOD /path" from routes, records calls, and fails
// the test on any other request.
type fakeGitHub struct {
	t      *testing.T
	calls  []string
	routes map[string]func(*http.Request) (int, string)
}

func (f *fakeGitHub) RoundTrip(r *http.Request) (*http.Response, error) {
	call := r.Method + " " + r.URL.Path
	f.calls = append(f.calls, call)
	h := make(http.Header)
	switch call {
	case "GET /user":
		h.Set("X-OAuth-Scopes", "public_repo")
		return &http.Response{StatusCode: 200, Header: h, Body: io.NopCloser(strings.NewReader(`{"login":"owner"}`))}, nil
	case "GET /repos/" + editRepo:
		return &http.Response{StatusCode: 200, Header: h, Body: io.NopCloser(strings.NewReader(`{"full_name":"community/tool","private":false}`))}, nil
	}
	route := f.routes[call]
	if route == nil {
		f.t.Fatalf("unexpected request: %s", call)
	}
	status, data := route(r)
	h.Set("Location", "https://api.github.com/must-not-follow")
	return &http.Response{StatusCode: status, Header: h, Body: io.NopCloser(strings.NewReader(data))}, nil
}

func (f *fakeGitHub) writes() int {
	n := 0
	for _, c := range f.calls {
		if !strings.HasPrefix(c, "GET ") {
			n++
		}
	}
	return n
}

func runUpstream(t *testing.T, routes map[string]func(*http.Request) (int, string), args ...string) (reply, *fakeGitHub) {
	t.Helper()
	fake := &fakeGitHub{t: t, routes: routes}
	b := upstreamEditBroker(t, fake.RoundTrip)
	return b.handle(t.Context(), request{Action: "gh-upstream", GHArgs: append(args, "--route", "owner", "--repo", editRepo)}), fake
}

func decodePayload(t *testing.T, r *http.Request) map[string]any {
	t.Helper()
	var payload map[string]any
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		t.Fatal("unreadable payload")
	}
	return payload
}

const pr7 = "https://github.com/community/tool/pull/7"

func pullView(state, author string, draft bool) func(*http.Request) (int, string) {
	return func(*http.Request) (int, string) {
		return 200, fmt.Sprintf(`{"number":7,"node_id":"PR_node7","html_url":%q,"user":{"login":%q},"state":%q,"draft":%t}`, pr7, author, state, draft)
	}
}

func graphqlAnswer(field string, draft bool, author string) string {
	return fmt.Sprintf(`{"data":{%q:{"pullRequest":{"number":7,"isDraft":%t,"url":%q,"author":{"login":%q},"repository":{"nameWithOwner":"community/tool"}}}}}`,
		field, draft, pr7, author)
}

func TestUpstreamDraftAndReadyConvertAnOwnOpenPullRequest(t *testing.T) {
	for _, tc := range []struct{ verb, field, mutation string }{
		{"draft", "convertPullRequestToDraft", "convertPullRequestToDraft(input:{pullRequestId:$id})"},
		{"ready", "markPullRequestReadyForReview", "markPullRequestReadyForReview(input:{pullRequestId:$id})"},
	} {
		t.Run(tc.verb, func(t *testing.T) {
			want := tc.verb == "draft"
			got, fake := runUpstream(t, map[string]func(*http.Request) (int, string){
				"GET /repos/community/tool/pulls/7": pullView("open", "owner", !want),
				"POST /graphql": func(r *http.Request) (int, string) {
					p := decodePayload(t, r)
					vars, _ := p["variables"].(map[string]any)
					if !strings.Contains(p["query"].(string), tc.mutation) || vars["id"] != "PR_node7" || len(p) != 2 {
						t.Fatalf("wrong mutation: %v", p)
					}
					return 200, graphqlAnswer(tc.field, want, "owner")
				},
			}, "pr", tc.verb, "7")
			if got.Code != 0 || got.Output != pr7+"\n" || fake.writes() != 1 {
				t.Fatalf("expected one confirmed conversion: %+v, calls %q", got, fake.calls)
			}
		})
	}
}

func TestUpstreamDraftWritesNothingUnlessTheTargetIsAnOwnOpenPullRequest(t *testing.T) {
	for _, tc := range []struct {
		name string
		view func(*http.Request) (int, string)
		code int
	}{
		{"already a draft", pullView("open", "owner", true), 0},
		{"another author", pullView("open", "other", false), 69},
		{"closed", pullView("closed", "owner", false), 69},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, fake := runUpstream(t, map[string]func(*http.Request) (int, string){"GET /repos/community/tool/pulls/7": tc.view}, "pr", "draft", "7")
			if got.Code != tc.code || fake.writes() != 0 {
				t.Fatalf("got %+v, calls %q", got, fake.calls)
			}
		})
	}
}

func TestUpstreamDraftNeverRetriesAnUnconfirmedConversion(t *testing.T) {
	for _, tc := range []struct{ name, answer string }{
		{"GraphQL errors", `{"errors":[{"message":"private provider detail"}]}`},
		{"state unchanged", graphqlAnswer("convertPullRequestToDraft", false, "owner")},
		{"another author", graphqlAnswer("convertPullRequestToDraft", true, "other")},
		{"the other mutation", graphqlAnswer("markPullRequestReadyForReview", true, "owner")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, fake := runUpstream(t, map[string]func(*http.Request) (int, string){
				"GET /repos/community/tool/pulls/7": pullView("open", "owner", false),
				"POST /graphql":                     func(*http.Request) (int, string) { return 200, tc.answer },
			}, "pr", "draft", "7")
			if got.Code != 69 || fake.writes() != 1 || !strings.Contains(got.Error, "before retrying") || strings.Contains(got.Error, "private provider detail") {
				t.Fatalf("expected one unconfirmed write: %+v, calls %q", got, fake.calls)
			}
		})
	}
}

func TestUpstreamCreateDraftRequiresGitHubToReportADraft(t *testing.T) {
	for _, reported := range []bool{true, false} {
		got, fake := runUpstream(t, map[string]func(*http.Request) (int, string){
			"POST /repos/community/tool/pulls": func(r *http.Request) (int, string) {
				if p := decodePayload(t, r); p["draft"] != true || len(p) != 5 {
					t.Fatalf("create did not ask for a draft: %v", p)
				}
				return 201, fmt.Sprintf(`{"number":7,"html_url":%q,"user":{"login":"owner"},"draft":%t}`, pr7, reported)
			},
		}, "pr", "create", "--title", "t", "--body", "b", "--head", "owner:fix", "--base", "main", "--draft")
		if reported != (got.Code == 0) || fake.writes() != 1 {
			t.Fatalf("draft reported %t: %+v", reported, got)
		}
	}
}

func TestUpstreamEditAndStateChangeSendOnlyTheNamedFields(t *testing.T) {
	for _, tc := range []struct {
		name    string
		args    []string
		payload map[string]any
		answer  string
		ok      bool
	}{
		{"title only", []string{"pr", "edit", "7", "--title", "New title"}, map[string]any{"title": "New title"}, `"title":"New title","state":"open"`, true},
		{"title differs", []string{"pr", "edit", "7", "--title", "New title"}, map[string]any{"title": "New title"}, `"title":"Old","state":"open"`, false},
		{"close", []string{"pr", "close", "7"}, map[string]any{"state": "closed"}, `"state":"closed"`, true},
		{"close not applied", []string{"pr", "close", "7"}, map[string]any{"state": "closed"}, `"state":"open"`, false},
		{"reopen", []string{"pr", "reopen", "7"}, map[string]any{"state": "open"}, `"state":"open"`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, fake := runUpstream(t, map[string]func(*http.Request) (int, string){
				"GET /repos/community/tool/pulls/7": pullView("open", "owner", false),
				"PATCH /repos/community/tool/pulls/7": func(r *http.Request) (int, string) {
					if p := decodePayload(t, r); fmt.Sprint(p) != fmt.Sprint(tc.payload) {
						t.Fatalf("PATCH sent %v, want %v", p, tc.payload)
					}
					return 200, fmt.Sprintf(`{"number":7,"html_url":%q,"user":{"login":"owner"},%s}`, pr7, tc.answer)
				},
			}, tc.args...)
			if tc.ok != (got.Code == 0) || fake.writes() != 1 {
				t.Fatalf("got %+v, calls %q", got, fake.calls)
			}
		})
	}
}

func TestUpstreamCommentChangeRequiresAnOwnCommentInTheRepository(t *testing.T) {
	const issueComment = "https://github.com/community/tool/issues/12#issuecomment-555"
	view := func(url, author string) func(*http.Request) (int, string) {
		return func(*http.Request) (int, string) {
			return 200, fmt.Sprintf(`{"id":555,"html_url":%q,"user":{"login":%q},"body":"Old"}`, url, author)
		}
	}
	for _, tc := range []struct {
		name, verb, url, author string
	}{
		{"another author", "delete", issueComment, "other"},
		{"another repository", "edit", "https://github.com/elsewhere/tool/issues/12#issuecomment-555", "owner"},
		{"another comment", "delete", "https://github.com/community/tool/issues/12#issuecomment-556", "owner"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			args := []string{"comment", tc.verb, "555"}
			if tc.verb == "edit" {
				args = append(args, "--body", "New")
			}
			got, fake := runUpstream(t, map[string]func(*http.Request) (int, string){
				"GET /repos/community/tool/issues/comments/555": view(tc.url, tc.author),
			}, args...)
			if got.Code != 69 || fake.writes() != 0 {
				t.Fatalf("got %+v, calls %q", got, fake.calls)
			}
		})
	}
	t.Run("edit", func(t *testing.T) {
		got, fake := runUpstream(t, map[string]func(*http.Request) (int, string){
			"GET /repos/community/tool/issues/comments/555": view(issueComment, "owner"),
			"PATCH /repos/community/tool/issues/comments/555": func(r *http.Request) (int, string) {
				if p := decodePayload(t, r); len(p) != 1 || p["body"] != "New" {
					t.Fatalf("PATCH sent %v", p)
				}
				return 200, fmt.Sprintf(`{"id":555,"html_url":%q,"user":{"login":"owner"},"body":"New"}`, issueComment)
			},
		}, "comment", "edit", "555", "--body", "New")
		if got.Code != 0 || got.Output != issueComment+"\n" || fake.writes() != 1 {
			t.Fatalf("got %+v", got)
		}
	})
	for _, status := range []int{204, 200} {
		t.Run(fmt.Sprintf("delete answered %d", status), func(t *testing.T) {
			got, fake := runUpstream(t, map[string]func(*http.Request) (int, string){
				"GET /repos/community/tool/issues/comments/555":    view(pr7+"#issuecomment-555", "owner"),
				"DELETE /repos/community/tool/issues/comments/555": func(*http.Request) (int, string) { return status, "" },
			}, "comment", "delete", "555")
			if fake.writes() != 1 || (status == 204) != (got.Code == 0 && got.Output == pr7+"\n") {
				t.Fatalf("got %+v, calls %q", got, fake.calls)
			}
		})
	}
}

func TestUpstreamReplyAnswersTheNamedReviewComment(t *testing.T) {
	for _, tc := range []struct {
		url string
		ok  bool
	}{
		{pr7 + "#discussion_r1001", true},
		{"https://github.com/community/tool/pull/8#discussion_r1001", false},
	} {
		got, fake := runUpstream(t, map[string]func(*http.Request) (int, string){
			"POST /repos/community/tool/pulls/7/comments/99/replies": func(r *http.Request) (int, string) {
				if p := decodePayload(t, r); len(p) != 1 || p["body"] != "Fixed." {
					t.Fatalf("reply sent %v", p)
				}
				return 201, fmt.Sprintf(`{"id":1001,"html_url":%q,"user":{"login":"owner"}}`, tc.url)
			},
		}, "pr", "reply", "7", "--comment-id", "99", "--body", "Fixed.")
		if tc.ok != (got.Code == 0) || fake.writes() != 1 {
			t.Fatalf("got %+v, calls %q", got, fake.calls)
		}
	}
}

// A job log is read with the route's daily token, never the classic token,
// and the signed download address gets no credential.
func TestUpstreamRunLogUsesTheDailyTokenAndPrintsTheTail(t *testing.T) {
	const download = "https://results.example.test/job-4242.txt?sig=fixture"
	for _, tc := range []struct {
		name      string
		log       string
		output    string
		truncated bool
	}{
		{"short log", "line one\nline two\n", "line one\nline two\n", false},
		{"long log", "head line\n" + strings.Repeat("y\n", jobLogTail/2) + "last line\n", "y\nlast line\n", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls []string
			cfg := config{GitHubIdentities: map[string]*brokerconfig.GitHubRoute{
				"owner": {Login: "owner", Credential: "daily", GitCredentialRepositories: []string{"owner/*"}},
			}}
			b := broker{now: time.Now, loadStores: fixtureStores(cfg, map[string]string{"daily": "fixture-daily"}),
				upstream: upstreamWithClient(&http.Client{Transport: githubTransport(func(r *http.Request) (*http.Response, error) {
					call := r.Method + " " + r.URL.Host + r.URL.Path + " " + r.Header.Get("Authorization")
					calls = append(calls, call)
					h := make(http.Header)
					switch call {
					case "GET api.github.com/repos/community/tool ":
						return &http.Response{StatusCode: 200, Header: h, Body: io.NopCloser(strings.NewReader(`{"full_name":"community/tool","private":false}`))}, nil
					case "GET api.github.com/repos/community/tool/actions/jobs/4242/logs Bearer fixture-daily":
						h.Set("Location", download)
						return &http.Response{StatusCode: 302, Header: h, Body: io.NopCloser(strings.NewReader(""))}, nil
					case "GET results.example.test/job-4242.txt ":
						return &http.Response{StatusCode: 200, Header: h, Body: io.NopCloser(strings.NewReader(tc.log))}, nil
					}
					t.Fatalf("unexpected request: %s", call)
					return nil, nil
				})})}
			unlockFixture(t, &b, stubUnlock)
			defer b.handle(t.Context(), request{Action: "lock"})
			got := b.handle(t.Context(), request{Action: "gh-upstream", GHArgs: []string{"run", "log", "4242", "--repo", "community/tool"}})
			if got.Code != 0 || len(calls) != 3 {
				t.Fatalf("got %+v, calls %q", got, calls)
			}
			if !strings.HasSuffix(got.Output, tc.output) || len(got.Output) > jobLogTail || (got.Notice != "") != tc.truncated {
				t.Fatalf("wrong output: %d bytes ending %q, notice %q", len(got.Output), got.Output[max(0, len(got.Output)-20):], got.Notice)
			}
			if tc.truncated && (!strings.HasPrefix(got.Output, "y\n") || strings.Contains(got.Output, "head")) {
				t.Fatal("the tail did not start at a whole line near the end")
			}
		})
	}
}

func TestUpstreamRunLogRefusesBeforeUsingTheToken(t *testing.T) {
	for _, tc := range []struct {
		name, repo, visibility string
		code                   int
		calls                  []string
	}{
		{"granted repository", "owner/tool", "false", 77, nil},
		{"private repository", "community/tool", "true", 69, []string{"GET /repos/community/tool "}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls []string
			cfg := config{GitHubIdentities: map[string]*brokerconfig.GitHubRoute{
				"owner": {Login: "owner", Credential: "daily", GitCredentialRepositories: []string{"owner/*"}},
			}}
			b := broker{now: time.Now, loadStores: fixtureStores(cfg, map[string]string{"daily": "fixture-daily"}),
				upstream: upstreamWithClient(&http.Client{Transport: githubTransport(func(r *http.Request) (*http.Response, error) {
					calls = append(calls, r.Method+" "+r.URL.Path+" "+r.Header.Get("Authorization"))
					return &http.Response{StatusCode: 200, Header: make(http.Header),
						Body: io.NopCloser(strings.NewReader(`{"full_name":"community/tool","private":` + tc.visibility + `}`))}, nil
				})})}
			unlockFixture(t, &b, stubUnlock)
			defer b.handle(t.Context(), request{Action: "lock"})
			got := b.handle(t.Context(), request{Action: "gh-upstream", GHArgs: []string{"run", "log", "4242", "--repo", tc.repo}})
			if got.Code != tc.code || !slices.Equal(calls, tc.calls) {
				t.Fatalf("got %+v, calls %q", got, calls)
			}
		})
	}
}
