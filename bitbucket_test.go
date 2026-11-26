package main

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestBitbucketBasicCredentialFormats(t *testing.T) {
	const email = "fixture@example.org"
	const token = "fixture:token"
	encoded := base64.StdEncoding.EncodeToString([]byte(email + ":" + token))
	for _, tc := range []struct {
		format, value, account string
		valid                  bool
	}{
		{"", token, email, true},
		{"openchamber-basic", encoded, email, true},
		{"openchamber-basic", encoded, "different@example.org", false},
		{"openchamber-basic", token, email, false},
	} {
		req, err := bitbucketRequest(t.Context(), bitbucketRoute{Repository: "fixture/repo", Email: tc.account, Format: tc.format}, tc.value)
		if !tc.valid {
			if err == nil {
				t.Fatal("invalid account or format accepted")
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		u, p, ok := req.BasicAuth()
		if !ok || u != email || p != token {
			t.Fatal("wrong credential on outgoing request")
		}
	}
}

func TestBitbucketCLIEmailDoesNotChangeGitCredential(t *testing.T) {
	const email = "work@example.org"
	const token = "fixture:token"
	basic := base64.StdEncoding.EncodeToString([]byte(email + ":" + token))
	for _, tc := range []struct {
		name       string
		settings   map[string]any
		stored     string
		valid      bool
		code       int
		gitAllowed bool
	}{
		{"raw without email", nil, token, true, 77, true},
		{"raw with email", map[string]any{"email": email}, token, true, 0, true},
		{"display name", map[string]any{"email": "Your Name <you@example.com>"}, token, false, 0, false},
		{"empty address", map[string]any{"email": ""}, token, false, 0, false},
		{"null address", map[string]any{"email": nil}, token, false, 0, false},
		{"null format", map[string]any{"format": nil}, token, false, 0, false},
		{"basic without email", map[string]any{"format": "openchamber-basic"}, basic, false, 0, false},
		{"basic with email", map[string]any{"format": "openchamber-basic", "email": email}, basic, true, 0, true},
		{"basic with mismatched email", map[string]any{"format": "openchamber-basic", "email": "other@example.org"}, basic, true, 77, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := writeWorkConfig(t, func(cfg map[string]any) {
				route := cfg["bitbucketGit"].(map[string]any)
				delete(route, "format")
				delete(route, "email")
				for name, value := range tc.settings {
					route[name] = value
				}
			})
			b := newWorkFixtureBroker(t, path, map[string]string{
				"work.github": "work-token", "work.bitbucket": tc.stored, "work.signing": "work-pass",
			})
			if !tc.valid {
				got := b.handle(t.Context(), request{Action: "status"})
				if got.Methods == nil || len(*got.Methods) != 0 || b.handle(t.Context(), workUnlock).Code == 0 {
					t.Fatal("invalid config offered an unlock")
				}
				return
			}
			unlockFixture(t, b, workUnlock)
			got := requestCLICredential(t, b, "bitbucket.org", "workspace/repo", "bkt")
			if got.Code != tc.code {
				t.Fatalf("wrong CLI code: %d", got.Code)
			}
			if tc.code == 0 && (got.Account != email || got.Token != token) ||
				tc.code != 0 && (got.Token != "" || got.Account != "" || got.Path != "") {
				t.Fatal("wrong CLI account or token exposure")
			}
			if tc.settings == nil && got.Error != bitbucketEmailRequired {
				t.Fatal("missing email did not name the setting")
			}

			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/git-credential", strings.NewReader("protocol=https\nhost=bitbucket.org\npath=workspace/repo\n\n"))
			b.ServeHTTP(rec, req)
			if tc.gitAllowed && (rec.Code != 200 || rec.Body.String() != "username=x-bitbucket-api-token-auth\npassword=fixture:token\n\n") ||
				!tc.gitAllowed && (rec.Code != 403 || rec.Body.Len() != 0) {
				t.Fatal("unexpected change to Git's credential reply")
			}
		})
	}
}
