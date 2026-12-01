package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestIdentityReportsTheTokenExpiryFromGitHubsHeader(t *testing.T) {
	for _, tc := range []struct {
		name, header, want string
	}{
		{"UTC", "2026-12-31 00:00:00 UTC", "2026-12-31T00:00:00Z"},
		{"offset", "2026-12-31 00:00:00 -0800", "2026-12-31T08:00:00Z"},
		{"no header", "", ""},
		{"unreadable", "next tuesday", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/user" || r.Header.Get("Authorization") != "Bearer fixture-token" {
					t.Error("identity sent another request")
				}
				if tc.header != "" {
					w.Header().Set("github-authentication-token-expiration", tc.header)
				}
				_, _ = w.Write([]byte(`{"login":"fixture-login"}`))
			}))
			defer server.Close()
			got, err := githubIdentity(server.Client(), server.URL)(t.Context(), "fixture-token", "fixture-login")
			if err != nil || got != tc.want {
				t.Fatalf("expiry %q, %v; want %q", got, err, tc.want)
			}
		})
	}
}

func TestIdentityFailuresAreFixedText(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		body   string
		want   string
	}{
		{"rejected", http.StatusUnauthorized, `{"message":"private provider text"}`, identityRejected + "Unauthorized"},
		{"another account", http.StatusOK, `{"login":"other-login"}`, identityMismatch},
		{"unreadable", http.StatusOK, `private provider text`, identityUnreadable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("github-authentication-token-expiration", "2026-12-31 00:00:00 UTC")
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer server.Close()
			expires, err := githubIdentity(server.Client(), server.URL)(t.Context(), "fixture-token", "fixture-login")
			if err == nil || err.Error() != tc.want || expires != "" {
				t.Fatalf("got %q, %v; want %q", expires, err, tc.want)
			}
		})
	}
}

func TestIdentityPrintsTokenExpiresBesideLogin(t *testing.T) {
	for _, expires := range []string{"2026-12-31T00:00:00Z", ""} {
		b := fixture(time.Now)
		b.check = func(_ context.Context, _, _ string) (string, error) { return expires, nil }
		unlockFixture(t, b, stubUnlock)
		var out, errOut bytes.Buffer
		got := b.handle(t.Context(), request{Action: "identity"})
		want := `{"login":"` + fixtureLogin + `"}`
		if expires != "" {
			want = `{"login":"` + fixtureLogin + `","tokenExpires":"` + expires + `"}`
		}
		if json.NewEncoder(&out).Encode(got) != nil || strings.TrimSpace(out.String()) != want || errOut.Len() != 0 {
			t.Fatalf("identity printed %s, want %s", &out, want)
		}
		b.handle(t.Context(), request{Action: "lock"})
	}
}
