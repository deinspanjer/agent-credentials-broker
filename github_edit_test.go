package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	brokerconfig "github.com/deinspanjer/agent-credentials-broker/internal/config"
)

const (
	editRepo  = "community/tool"
	editToken = "fixture-upstream"
	editBody  = "Updated description\n\n![Screenshot](https://example.test/screenshot.png)\n"
)

func TestUpstreamEditReplacesBody(t *testing.T) {
	for _, tc := range []struct {
		kind, number, resource, url string
	}{
		{"issue", "12", "/repos/community/tool/issues/12", "https://github.com/community/tool/issues/12"},
		{"pr", "7", "/repos/community/tool/pulls/7", "https://github.com/community/tool/pull/7"},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			var calls []string
			b := upstreamEditBroker(t, func(r *http.Request) (*http.Response, error) {
				call := r.Method + " " + r.URL.Path
				calls = append(calls, call)
				switch call {
				case "GET " + tc.resource:
					return editResponse(200, fmt.Sprintf(`{"number":%s,"html_url":%q,"user":{"login":"OWNER"},"body":"Old body"}`, tc.number, tc.url)), nil
				case "PATCH " + tc.resource:
					var payload map[string]string
					if err := json.NewDecoder(r.Body).Decode(&payload); err != nil || len(payload) != 1 || payload["body"] != editBody {
						t.Fatal("PATCH did not contain exactly the reviewed body")
					}
					return editResponse(200, fmt.Sprintf(`{"number":%s,"html_url":%q,"user":{"login":"OWNER"},"body":%q}`, tc.number, tc.url, editBody)), nil
				default:
					return editPreflight(t, r), nil
				}
			})
			got := runUpstreamEdit(t, b, tc.kind, tc.number, editRepo, "--body")
			if got.Code != 0 || got.Output != tc.url+"\n" {
				t.Fatalf("expected confirmed edit URL, got code %d, out %q, err %q; requests %v", got.Code, got.Output, got.Error, calls)
			}
			want := []string{"GET /user", "GET /repos/community/tool", "GET " + tc.resource, "PATCH " + tc.resource}
			if !slices.Equal(calls, want) {
				t.Fatalf("requests %q, want %q", calls, want)
			}
		})
	}
}

func TestUpstreamEditStopsBeforeWritingAnUnverifiedTarget(t *testing.T) {
	for _, tc := range []struct {
		name, kind, resource string
		status               int
		view                 string
	}{
		{
			"another author", "issue", "/issues/12", 200,
			`{"number":12,"html_url":"https://github.com/community/tool/issues/12","user":{"login":"other"}}`,
		},
		{
			"another route's login", "issue", "/issues/12", 200,
			`{"number":12,"html_url":"https://github.com/community/tool/issues/12","user":{"login":"work-user"}}`,
		},
		{
			"another number", "issue", "/issues/12", 200,
			`{"number":13,"html_url":"https://github.com/community/tool/issues/12","user":{"login":"owner"}}`,
		},
		{
			"issue endpoint returns a pull request", "issue", "/issues/12", 200,
			`{"number":12,"html_url":"https://github.com/community/tool/pull/12","pull_request":{},"user":{"login":"owner"}}`,
		},
		{"pull request endpoint does not find the issue", "pr", "/pulls/12", 404, `{}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			lookups := 0
			b := upstreamEditBroker(t, func(r *http.Request) (*http.Response, error) {
				if r.Method == http.MethodGet && r.URL.Path == "/repos/"+editRepo+tc.resource {
					lookups++
					return editResponse(tc.status, tc.view), nil
				}
				return editPreflight(t, r), nil // Any write fails the test.
			})
			got := runUpstreamEdit(t, b, tc.kind, "12", editRepo, "--body")
			if lookups != 1 || got.Code != 69 || got.Output != "" {
				t.Fatalf("expected unverified target to stop the edit: %+v, target lookups: %d", got, lookups)
			}
		})
	}
}

func TestUpstreamEditRouteRefusalSendsNoProviderRequest(t *testing.T) {
	b := upstreamEditBroker(t, func(r *http.Request) (*http.Response, error) {
		t.Fatalf("refused edit reached GitHub: %s %s", r.Method, r.URL.Path)
		return nil, nil
	})
	for _, tc := range []struct {
		name, number, repo, flag string
	}{
		{"outside filter", "12", "other/repo", "--body"},
		{"personal repository", "12", "OwNeR/tool", "--body"},
		{"body from file", "12", editRepo, "--body-file"},
		{"nonpositive number", "0", editRepo, "--body"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := runUpstreamEdit(t, b, "issue", tc.number, tc.repo, tc.flag); got.Code != 77 {
				t.Fatalf("expected refusal, got %+v", got)
			}
		})
	}
	b.handle(t.Context(), request{Action: "lock", Isle: "fixture/upstream"})
	got := runUpstreamEdit(t, b, "pr", "12", editRepo, "--body")
	if got.Code != 75 || got.Isle != "fixture/upstream" {
		t.Fatalf("expected locked upstream, got %+v", got)
	}
}

func TestUpstreamEditNeverRetriesAnUnconfirmedWrite(t *testing.T) {
	const url = "https://github.com/community/tool/pull/12"
	for _, tc := range []struct {
		name, number, url, author, body string
		status                          int
	}{
		{"different body", "12", url, "owner", "Old body", 200},
		{"different number", "13", url, "owner", editBody, 200},
		{"different URL", "12", url + "3", "owner", editBody, 200},
		{"different author", "12", url, "other", editBody, 200},
		{"unexpected success status", "12", url, "owner", editBody, 201},
		{"redirect", "12", url, "owner", editBody, 302},
		{"denied", "12", url, "owner", editBody, 403},
		{"transport error", "", "", "", "", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			writes := 0
			b := upstreamEditBroker(t, func(r *http.Request) (*http.Response, error) {
				switch r.Method + " " + r.URL.Path {
				case "GET /repos/community/tool/pulls/12":
					return editResponse(200, `{"number":12,"html_url":"`+url+`","user":{"login":"owner"}}`), nil
				case "PATCH /repos/community/tool/pulls/12":
					writes++
					if tc.status == 0 {
						return nil, errors.New("private provider transport detail")
					}
					res := editResponse(tc.status, fmt.Sprintf(`{"number":%s,"html_url":%q,"user":{"login":%q},"body":%q}`, tc.number, tc.url, tc.author, tc.body))
					res.Header.Set("Location", "https://api.github.com/must-not-follow")
					return res, nil
				default:
					return editPreflight(t, r), nil
				}
			})
			got := runUpstreamEdit(t, b, "pr", "12", editRepo, "--body")
			if writes != 1 || got.Code != 69 || got.Output != "" ||
				!strings.Contains(got.Error, "before retrying") || strings.Contains(got.Error, "private provider transport detail") {
				t.Fatalf("expected one unconfirmed write without fallback, got %+v, writes: %d", got, writes)
			}
		})
	}
}

func upstreamEditBroker(t *testing.T, transport githubTransport) *broker {
	t.Helper()
	cfg := config{GitHubIdentities: map[string]*brokerconfig.GitHubRoute{
		"owner": {Login: "owner", Credential: "daily", GitCredentialRepositories: []string{"owner/*"},
			UpstreamCredential: "classic", UpstreamRepositories: []string{editRepo}},
		"work": {Login: "work-user", Credential: "work-daily"},
	}}
	b := &broker{
		now: time.Now,
		loadStores: func() (storeConfig, error) {
			return fixtureIsles(cfg, map[string]stubStore{
				"fixture/personal": localStub(map[string]string{"daily": "fixture-daily", "work-daily": "fixture-work-daily"}),
				"fixture/upstream": localStub(map[string]string{"classic": editToken}),
			}), nil
		},
		upstream: upstreamWithClient(&http.Client{Transport: githubTransport(func(r *http.Request) (*http.Response, error) {
			want := "Bearer " + editToken
			if r.URL.Path == "/repos/"+editRepo {
				want = ""
			}
			if r.URL.Host != "api.github.com" || r.Header.Get("Authorization") != want {
				t.Fatalf("wrong host or credential for %s %s", r.Method, r.URL.Path)
			}
			return transport(r)
		})}),
	}
	unlockFixture(t, b, selectUnlock("fixture/personal", "local", ""))
	unlockFixture(t, b, selectUnlock("fixture/upstream", "local", ""))
	t.Cleanup(func() { b.handle(t.Context(), request{Action: "lock"}) })
	return b
}

func runUpstreamEdit(t *testing.T, b *broker, kind, number, repo, bodyFlag string) reply {
	t.Helper()
	return b.handle(t.Context(), request{Action: "gh-upstream", GHArgs: []string{kind, "edit", number, "--route", "owner", "--repo", repo, bodyFlag, editBody}})
}

func editPreflight(t *testing.T, r *http.Request) *http.Response {
	t.Helper()
	switch r.Method + " " + r.URL.Path {
	case "GET /user":
		res := editResponse(200, `{"login":"owner"}`)
		res.Header.Set("X-OAuth-Scopes", "notifications, public_repo")
		return res
	case "GET /repos/" + editRepo:
		return editResponse(200, `{"full_name":"community/tool","private":false}`)
	default:
		t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
		return nil
	}
}

func editResponse(status int, data string) *http.Response {
	return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(data))}
}
