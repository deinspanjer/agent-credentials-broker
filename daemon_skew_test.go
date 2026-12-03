package main

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/deinspanjer/agent-credentials-broker/internal/daemon"
)

func TestDaemonDistinguishesUnsupportedSocketRequests(t *testing.T) {
	dir := fixtureSocket(t, &broker{now: time.Now})
	client, err := daemon.Client(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		path, request string
		status        int
		body          string
	}{
		{"/future-endpoint", "", http.StatusNotImplemented, ""},
		{"/command", `{"action":"future-command"}`, http.StatusNotImplemented, `"code":64`},
		{"/command", `{"action":"future-command","repository":"owner/repo"}`, http.StatusNotImplemented, `"code":64`},
		{"/command", `{"action":"future-command","newArgument":true}`, http.StatusNotImplemented, `"code":64`},
		{"/command", `{"action":"status","typo":1}`, http.StatusBadRequest, `"code":64`},
		{"/command", `{"action":"status","identity":"owner"}`, http.StatusBadRequest, `"code":64`},
		{"/command", strings.Repeat(" ", 32<<10) + `{"action":"status"}`, http.StatusOK, `"error":"invalid broker request","code":64`},
		{"/command", `{"action":"status"}`, http.StatusOK, `"state":"locked"`},
		{"/git-public-read?fork=owner/fork&route=githubIdentities.owner&target=upstream/repo", "", http.StatusForbidden, ""},
	} {
		// Send the legacy client's wire format and inspect the daemon's raw reply.
		resp, err := client.Post("http://broker"+tc.path, "application/json", strings.NewReader(tc.request))
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil || resp.StatusCode != tc.status || !bytes.Contains(body, []byte(tc.body)) {
			t.Errorf("%s (request %d bytes): got %d %q (%v), want %d containing %q", tc.path, len(tc.request), resp.StatusCode, body, err, tc.status, tc.body)
		}
	}
}

func TestDaemonRejectsUnsupportedCredentialPolicyBeforeDispatch(t *testing.T) {
	b := &broker{now: func() time.Time {
		t.Error("the daemon entered credential dispatch")
		return time.Now()
	}}
	client, err := daemon.Client(fixtureSocket(t, b))
	if err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequest(http.MethodPost, "http://broker/git-credential",
		strings.NewReader("protocol=https\nhost=gist.github.com\n\n"))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("X-Broker-Credential-Policy", "future")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil || resp.StatusCode != http.StatusNotImplemented || len(body) != 0 {
		t.Fatalf("unsupported policy: status %d, body %q, error %v", resp.StatusCode, body, err)
	}
}

func TestUpstreamReportsOlderCommandForms(t *testing.T) {
	const restart = "agent-credentials-broker: this command and the running broker are incompatible; restart the broker with the installed build."
	for _, version := range []struct {
		refusal       string
		supportsClose bool
	}{
		{"expected issue/pr create or comment with explicit repo and inline arguments", false},
		{"expected issue/pr create, comment, or edit with explicit repo and inline arguments", false},
		{"expected issue/pr create, comment, or edit with explicit repo, inline arguments, and an optional --route NAME", false},
		{"expected one gh-agent upstream form with explicit repo, inline arguments, and an optional --route NAME", true},
	} {
		refusal := version.refusal
		var requests atomic.Int32
		dir := fixtureSocket(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			requests.Add(1)
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprintf(w, "{\"error\":%q,\"code\":77}\n", refusal)
		}))
		closeCode, closeMessage := 69, restart
		if version.supportsClose {
			closeCode, closeMessage = 77, refusal
		}
		for _, tc := range []struct {
			args []string
			code int
			msg  string
		}{
			{[]string{"pr", "close", "1", "--repo", "upstream/repo"}, closeCode, closeMessage},
			{[]string{"pr", "close", "invalid", "--repo", "upstream/repo"}, 77, refusal},
			{[]string{"pr", "create", "--repo", "upstream/repo", "--head", "another-login:branch", "--base", "main",
				"--title", "fixture", "--body", "fixture"}, 77, refusal},
		} {
			var out, stderr bytes.Buffer
			code := runGHAgent(dir, tc.args, &out, &stderr)
			if code != tc.code || out.Len() != 0 || stderr.String() != tc.msg+"\n" {
				t.Errorf("%q on %q: exit %d, stdout %q, stderr %q", tc.args, refusal, code, &out, &stderr)
			}
		}
		if requests.Load() != 3 {
			t.Errorf("got %d requests, want one per operation", requests.Load())
		}
	}
}

func TestOversizedUpstreamRequestIsNotVersionSkew(t *testing.T) {
	var requests atomic.Int32
	dir := fixtureSocket(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		// The legacy daemon reports this for JSON that exceeds its body limit.
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintln(w, `{"error":"invalid broker request","code":64}`)
	}))
	args := []string{"issue", "comment", "1", "--repo", "upstream/repo", "--body", strings.Repeat("x", 32<<10)}
	var out, stderr bytes.Buffer
	code := runGHAgent(dir, args, &out, &stderr)
	if code != 64 || out.Len() != 0 || stderr.String() != "broker command exceeds 32 KiB\n" || requests.Load() != 0 {
		t.Fatalf("exit %d, stdout %q, stderr %q, %d socket requests", code, &out, &stderr, requests.Load())
	}
}

func TestSocketVersionSkew(t *testing.T) {
	if dir := os.Getenv("FIXTURE_SKEW_SOCKET"); dir != "" {
		switch os.Args[len(os.Args)-1] {
		case "public-read":
			os.Exit(runGitPublicRead(dir, "githubIdentities.owner", "owner/fork", "upstream/repo", "get"))
		case "git":
			os.Exit(runGitHelper(dir, "get"))
		case "gist":
			os.Exit(runGitHelper(dir, "get"))
		case "erase":
			os.Exit(runGitHelper(dir, "erase"))
		case "git-app":
			os.Exit(runGitHelperAt(dir, "get", "bot", "default"))
		case "gh-helper":
			os.Exit(runProviderCLI(dir, "gh", []string{"auth", "git-credential", "get"}, os.Stderr))
		case "gh":
			os.Exit(runProviderCLI(dir, "gh", []string{"pr", "view", "1"}, os.Stderr))
		case "bkt":
			os.Exit(runProviderCLI(dir, "bkt", []string{"repo", "view"}, os.Stderr))
		case "app-status":
			os.Exit(runAppCLI(dir, []string{"status", "bot"}))
		case "app-run":
			os.Exit(runAppCLI(dir, []string{"run", "bot", "workflows", "--", "git", "status"}))
		case "status":
			os.Exit(runBrokerCommand(dir, request{Action: "status"}, os.Stdout, os.Stderr))
		case "upstream":
			os.Exit(runGHAgent(dir, []string{"issue", "comment", "1", "--repo", "upstream/repo", "--body", "fixture"}, os.Stdout, os.Stderr))
		case "signing":
			_, code := signingSocket(dir, "/fixture/key.pub", os.Stderr)
			os.Exit(code)
		}
		os.Exit(64)
	}

	const restart = "agent-credentials-broker: this command and the running broker are incompatible; restart the broker with the installed build."
	const quit = "quit=true\n\n"
	for _, tc := range []struct {
		name, endpoint string
		code           int
		output         string
	}{
		{"public-read", "/git-public-read", 0, quit},
		{"git", "/git-credential", 0, quit},
		{"erase", "/git-credential", 0, ""},
		{"git-app", "/git-credential", 0, quit},
		{"gh-helper", "/git-credential", 0, quit},
		{"gh", "/cli-credential", 69, ""},
		{"bkt", "/cli-credential", 69, ""},
		{"app-status", "/github-app/status", 69, ""},
		{"app-run", "/github-app/command", 69, ""},
		{"status", "/command", 69, ""},
		{"upstream", "/command", 69, ""},
		{"signing", "/command", 69, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := &cliFixture{home: t.TempDir()}
			cwd := f.checkout(t)
			bin := t.TempDir()
			marker := filepath.Join(bin, "started")
			// Only the Git capability probe may run. A command launch marks a failure.
			if err := os.WriteFile(filepath.Join(bin, "git"), []byte(`#!/bin/sh
if [ "$1/$2" = help/--config ]; then printf '\nhttp.proactiveAuth\n'; exit 0; fi
touch "$FIXTURE_CHILD_MARKER"
`), 0700); err != nil {
				t.Fatal(err)
			}
			for _, legacy := range []bool{true, false} {
				var requests atomic.Int32
				dir := fixtureSocket(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					requests.Add(1)
					if r.Method != http.MethodPost || r.URL.Path != tc.endpoint {
						t.Errorf("unexpected socket request: %s %s", r.Method, r.URL.Path)
					}
					if tc.name == "erase" && r.URL.Query().Get("erase") != "1" {
						t.Error("erase flag missing")
					}
					if legacy {
						// The old dispatcher returns 200 and no credential or lease data.
						w.Header().Set("Content-Type", "application/json")
						message := "invalid broker request"
						if tc.endpoint == "/command" {
							message = "unknown broker command"
						}
						fmt.Fprintf(w, "{\"error\":%q,\"code\":64}\n", message)
					} else {
						w.WriteHeader(http.StatusNotImplemented)
					}
				}))
				url := "https://github.com/owner/fork.git"
				if tc.name == "bkt" {
					url = "https://bitbucket.org/owner/fork.git"
				}
				f.routeIn(t, dir, cwd, "routed", url)
				cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestSocketVersionSkew$", "--", tc.name)
				cmd.Dir = cwd
				cmd.Env = []string{"PATH=" + bin + ":/usr/bin:/bin", "HOME=" + f.home, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null",
					"GORACE=atexit_sleep_ms=0", "FIXTURE_SKEW_SOCKET=" + dir, "FIXTURE_CHILD_MARKER=" + marker}
				cmd.Stdin = strings.NewReader("protocol=https\nhost=github.com\npath=upstream/repo.git\n\n")
				var stderr bytes.Buffer
				cmd.Stderr = &stderr
				out, err := cmd.Output()
				if cmd.ProcessState == nil {
					t.Fatal(err)
				}
				if code := cmd.ProcessState.ExitCode(); code != tc.code || string(out) != tc.output || stderr.String() != restart+"\n" {
					t.Errorf("legacy=%t: exit %d (%v), stdout %q, stderr %q", legacy, code, err, out, stderr.String())
				}
				if requests.Load() != 1 {
					t.Errorf("legacy=%t: got %d socket requests, want one", legacy, requests.Load())
				}
				if _, err := os.Stat(marker); !os.IsNotExist(err) {
					t.Fatal("the wrapper launched its child")
				}
			}
		})
	}
}

func TestCredentialPolicyRejectsLegacySuccess(t *testing.T) {
	const restart = "agent-credentials-broker: this command and the running broker are incompatible; restart the broker with the installed build."
	for _, tc := range []struct {
		name, path, input string
		reply, output     string
		code              int
	}{
		{"gist", "/git-credential", "host=gist.github.com\n", "username=x-access-token\npassword=legacy-daily-fixture\n\n", "quit=true\n\n", 0},
		{"git", "/git-credential", "host=github.com\npath=owner/fork.git\n", "username=x-access-token\npassword=legacy-git-fixture\n\n", "quit=true\n\n", 0},
		{"git-app", "/git-credential", "host=github.com\npath=owner/fork.git\n", "username=x-access-token\npassword=legacy-app-git-fixture\n\n", "quit=true\n\n", 0},
		{"gh-helper", "/git-credential", "host=gist.github.com\n", "username=x-access-token\npassword=legacy-daily-fixture\n\n", "quit=true\n\n", 0},
		{"gh", "/cli-credential", "", `{"token":"legacy-cli-fixture","account":"owner"}`, "", 69},
		{"bkt", "/cli-credential", "", `{"token":"legacy-cli-fixture","account":"owner"}`, "", 69},
		{"app-run", "/github-app/command", "", `{"token":"legacy-app-fixture","repositories":["owner/fork"]}`, "", 69},
		{"signing", "/command", "", `{"signingSocket":"/fixture/legacy.sock"}`, "", 69},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := &cliFixture{home: t.TempDir()}
			cwd := f.checkout(t)
			bin := t.TempDir()
			child := filepath.Join(bin, "git")
			if err := os.WriteFile(child, []byte(`#!/bin/sh
if [ "$1/$2" = help/--config ]; then printf '\nhttp.proactiveAuth\n'; exit 0; fi
printf 'provider child started\n'
`), 0700); err != nil {
				t.Fatal(err)
			}
			var requests atomic.Int32
			dir := fixtureSocket(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests.Add(1)
				if r.Method != http.MethodPost || r.URL.Path != tc.path {
					t.Errorf("unexpected socket request: %s %s", r.Method, r.URL.Path)
				}
				if r.Header.Get("X-Broker-Credential-Policy") != "1" {
					t.Error("the client did not require the current credential policy")
				}
				if tc.path == "/cli-credential" {
					fmt.Fprintf(w, `{"token":"legacy-cli-fixture","account":"owner","path":%q}`, child)
					return
				}
				fmt.Fprint(w, tc.reply)
			}))
			url := "https://github.com/owner/fork.git"
			if tc.name == "bkt" {
				url = "https://bitbucket.org/owner/fork.git"
			}
			f.routeIn(t, dir, cwd, "routed", url)
			cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestSocketVersionSkew$", "--", tc.name)
			cmd.Dir = cwd
			cmd.Env = []string{"PATH=" + bin + ":/usr/bin:/bin", "HOME=" + f.home, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null",
				"GORACE=atexit_sleep_ms=0", "FIXTURE_SKEW_SOCKET=" + dir}
			cmd.Stdin = strings.NewReader("protocol=https\n" + tc.input + "\n")
			var stderr bytes.Buffer
			cmd.Stderr = &stderr
			out, err := cmd.Output()
			if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != tc.code || string(out) != tc.output || stderr.String() != restart+"\n" {
				t.Errorf("stdout %q, stderr %q: %v", out, &stderr, err)
			}
			if requests.Load() != 1 {
				t.Errorf("got %d socket requests, want one", requests.Load())
			}
		})
	}
}
