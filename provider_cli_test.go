package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

func TestProviderCLIProcess(t *testing.T) {
	if dir := os.Getenv("FIXTURE_BROKER"); dir != "" {
		os.Exit(runProviderCLI(dir, os.Args[3], os.Args[4:], os.Stderr))
	}
}

func TestProviderCLITargetAcceptsEquivalentRepositorySpelling(t *testing.T) {
	for _, tc := range []struct {
		tool, host string
		args       []string
	}{
		{"gh", "github.com", []string{"pr", "list", "--repo", "HTTPS://GITHUB.COM:443/OwNeR/RePo.git/"}},
		{"gh", "github.com", []string{"pr", "list", "-R", "GITHUB.COM/OwNeR/RePo/"}},
		{"gh", "github.com", []string{"pr", "list", "--repo=git@github.com:OwNeR/RePo.git"}},
		{"gh", "github.com", []string{"repo", "view", "HTTPS://GITHUB.COM:443/OwNeR/RePo.git/"}},
		{"gh", "github.com", []string{"pr", "view", "https://github.com/OwNeR/RePo/pull/7/files"}},
		{"bkt", "bitbucket.org", []string{"pr", "list", "--workspace", "OwNeR", "--repo", "RePo.git/"}},
		{"bkt", "bitbucket.org", []string{"skill", "install", "https://bitbucket.org/OwNeR/RePo.git"}},
	} {
		got, code := cliTargets(tc.tool, tc.host, parseCLIArgs(tc.tool, tc.args), cliRoute{}, "OwNeR/RePo")
		if code != 0 || len(got) != 1 || !strings.EqualFold(got[0], "owner/repo") {
			t.Errorf("%s %q: %d %q", tc.tool, tc.args, code, got)
		}
	}
}

func TestProviderCLISelectsAndExecsOnce(t *testing.T) {
	f := newCLIFixture(t)
	f.route(t, f.cwd, "routed", "https://github.com/owner/fork.git", "https://bitbucket.org/workspace/repo.git",
		"https://github.com/Owner/Fork.git")
	f.git(t, f.cwd, "remote", "add", "upstream", "https://github.com/other/ungranted.git")
	ownerGlobal := filepath.Join(f.home, ".gitconfig")
	const original = "[user]\n\tname = Fixture Owner\n"
	if err := os.WriteFile(ownerGlobal, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	ownerCLI := []struct{ tool, file string }{{"gh", "editor"}, {"bkt", "context"}}
	for _, tc := range ownerCLI {
		dir := filepath.Join(f.home, "owner-fixture-"+tc.tool)
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, tc.file), []byte("owner setting"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		tool, repo, ghRepo, code string
		args                     []string
	}{
		{"gh", "owner/fork", "", "0", []string{"pr", "create", "--title", "A title", "--body-file", "body.txt"}},
		{"gh", "org/work", "", "28", []string{"pr", "create", "--repo", "org/work", "--title", "Denied"}},
		{"gh", "org/work", "owner/fork", "0", []string{"issue", "list", "--repo", "org/work", "--json", "title"}},
		{"gh", "org/work", "", "0", []string{"pr", "view", "7", "-R", "github.com/org/work"}},
		{"gh", "org/work", "", "0", []string{"pr", "comment", "7", "--repo=org/work", "-b", "text"}},
		{"gh", "org/work", "", "0", []string{"pr", "review", "7", "-Rorg/work", "--approve"}},
		{"gh", "org/work", "", "0", []string{"pr", "merge", "-Rowner/fork", "--repo", "org/work", "--squash"}},
		{"gh", "org/work", "", "0", []string{"pr", "create", "-f", "-Rorg/work"}},
		{"gh", "org/work", "", "0", []string{"pr", "merge", "-s", "-Rorg/work"}},
		{"gh", "org/work", "org/work", "0", []string{"api", "-X", "PATCH", "repos/{owner}/{repo}", "-F", "archived=false"}},
		{"gh", "owner/fork", "", "0", []string{"pr", "list", "--", "--repo", "other/ungranted"}},
		{"gh", "owner/fork", "", "0", []string{"auth", "status", "--hostname", "github.com"}},
		{"gh", "owner/fork", "", "0", []string{"repo", "set-default", "owner/fork"}},
		{"gh", "owner/fork", "", "0", []string{"config", "set", "editor", "vim"}},
		{"gh", "owner/fork", "", "0", []string{"pr", "checkout", "12"}},
		{"bkt", "workspace/repo", "", "0", []string{"pr", "list"}},
		{"bkt", "workspace/other", "", "28", []string{"pr", "create", "--repo", "other", "--title", "A title", "--target", "main"}},
		{"bkt", "other-space/repo", "", "0", []string{"pr", "list", "--workspace=other-space", "--repo=repo"}},
		{"bkt", "workspace/repo", "", "0", []string{"--host", "https://bitbucket.org", "auth", "status"}},
		{"bkt", "workspace/repo", "", "0", []string{"context", "create", "EXAMPLE", "--host", "bitbucket.org"}},
	} {
		t.Run(tc.tool+"/"+strings.Join(tc.args, " "), func(t *testing.T) {
			wantCode := 0
			if tc.code == "28" {
				wantCode = 28
			}
			code, out := f.run(t, f.cwd, f.state, tc.tool, tc.ghRepo, tc.code, tc.args...)
			if code != wantCode || out != "fixture stdin\n" || string(f.read(t, "runs")) != "one\n" {
				t.Fatalf("exit=%d expected %d, output=%q; expected exactly one CLI start", code, wantCode, out)
			}
			if data, err := os.ReadFile(ownerGlobal); err != nil || string(data) != original {
				t.Fatal("CLI changed the owner's global Git config")
			}
			f.mu.Lock()
			requests := slices.Clone(f.requests)
			f.mu.Unlock()
			host := "github.com"
			if tc.tool == "bkt" {
				host = "bitbucket.org"
			}
			if len(requests) != 1 || requests[0].Host != host || !strings.EqualFold(requests[0].Repository, tc.repo) ||
				requests[0].Tool != tc.tool {
				t.Fatalf("unexpected credential requests: %v", requests)
			}
			args := strings.Split(strings.TrimSuffix(string(f.read(t, "argv")), "\x00"), "\x00")
			if !slices.Equal(args, tc.args) {
				t.Fatal("provider argv was changed")
			}
			env := map[string]string{}
			for _, line := range strings.Split(string(f.read(t, "env")), "\n") {
				k, v, ok := strings.Cut(line, "=")
				if ok {
					env[k] = v
				}
			}
			if strings.Contains(string(f.read(t, "env")), "owner-fixture") {
				t.Fatal("owner CLI state or credential reached the provider CLI")
			}
			dir := filepath.Join(f.state, "cli", tc.tool)
			for _, p := range []string{dir, filepath.Dir(dir)} {
				st, err := os.Stat(p)
				if err != nil || st.Mode().Perm() != 0700 {
					t.Fatal("CLI config is not private")
				}
			}
			want := map[string]string{"HOME": f.home, "XDG_DATA_HOME": dir,
				"GIT_CONFIG_GLOBAL": filepath.Join(dir, "gitconfig"), "GIT_CONFIG_KEY_0": "fixture.env",
				"GIT_CONFIG_VALUE_0": "kept", "GIT_CONFIG_NOSYSTEM": "1"}
			if tc.tool == "gh" {
				want["GH_TOKEN"], want["GH_HOST"], want["GH_REPO"], want["GH_CONFIG_DIR"] = fixtureProviderToken(tc.repo), "github.com", tc.repo, dir
				want["GH_PROMPT_DISABLED"], want["GH_NO_UPDATE_NOTIFIER"] = "1", "1"
			} else {
				workspace, slug, _ := strings.Cut(tc.repo, "/")
				want["BKT_TOKEN"], want["BKT_USERNAME"], want["BKT_AUTH_METHOD"] = fixtureProviderToken(tc.repo), "atlassian@example.org", "basic"
				want["BKT_HOST"], want["BKT_WORKSPACE"], want["BKT_REPO"], want["BKT_CONFIG_DIR"] = "https://bitbucket.org", workspace, slug, dir
			}
			for k, expected := range want {
				if v := env[k]; !strings.EqualFold(v, expected) {
					t.Fatalf("missing or wrong %s", k)
				}
			}
			if cwd := strings.TrimSpace(string(f.read(t, "cwd"))); cwd != f.cwd {
				t.Fatal("provider ran outside the original checkout")
			}
			switch tc.args[0] + "/" + tc.args[1] {
			case "repo/set-default":
				if got := f.git(t, f.cwd, "config", "--local", "--get", "remote.origin.gh-resolved"); got != "base" {
					t.Fatal("explicit checkout-local edit was lost")
				}
				if data, err := os.ReadFile(filepath.Join(dir, "gitconfig")); err != nil || !strings.Contains(string(data), "setting = isolated") {
					t.Fatal("global Git write did not go to broker state")
				}
			case "pr/checkout":
				if got := f.git(t, f.cwd, "config", "--local", "--get", "branch.fixture.remote"); got != "origin" {
					t.Fatal("explicit branch config edit was lost")
				}
			case "config/set", "context/create":
				for _, setting := range ownerCLI {
					if setting.tool == tc.tool {
						if _, err := os.Stat(filepath.Join(dir, setting.file)); err != nil {
							t.Fatal("CLI config edit did not go to broker state")
						}
					}
				}
			}
		})
	}
	for _, tc := range ownerCLI {
		if got, err := os.ReadFile(filepath.Join(f.home, "owner-fixture-"+tc.tool, tc.file)); err != nil || string(got) != "owner setting" {
			t.Fatal("CLI overwrote the owner's fixture config")
		}
	}
}

func TestProviderCLIStopsBeforeExecOrCredentialRequest(t *testing.T) {
	f := newCLIFixture(t)
	f.route(t, f.cwd, "routed", "https://github.com/owner/fork.git", "https://bitbucket.org/workspace/repo.git")
	multi, refused, excluded, none, missing := f.checkout(t), f.checkout(t), f.checkout(t), f.checkout(t), f.checkout(t)
	f.route(t, multi, "routed", "https://github.com/owner/fork.git", "https://github.com/org/work.git")
	f.route(t, refused, "refused", "https://github.com/owner/fork.git")
	f.route(t, none, "none")
	exclude := f.route(t, excluded, "routed", "https://github.com/owner/fork.git") + ".exclude"
	if err := os.WriteFile(exclude, nil, 0600); err != nil {
		t.Fatal(err)
	}
	offline := t.TempDir()
	f.routeIn(t, offline, f.cwd, "routed", "https://github.com/owner/fork.git")
	const upstreamRefusal = "agent-credentials-broker: config.json grants no credential for this repository. For another owner's public repository, read with gh-agent public (run it alone to list its forms) and post with gh-agent upstream. Do not reach it with gh api: gh api uses this checkout's credential. For a pull request's CI, run gh-agent public pr checks NUMBER --repo OWNER/REPO."
	for _, tc := range []struct {
		name, tool, cwd, dir, msg string
		args                      []string
		code, requests            int
	}{
		{"ambiguous", "gh", multi, f.state, cliAmbiguous, []string{"pr", "list"}, 64, 0},
		{"excluded", "gh", excluded, f.state, cliCredentialUpstream, []string{"pr", "list", "-Rowner/fork"}, 77, 0},
		{"refused", "gh", refused, f.state, cliCredentialUpstream, []string{"pr", "list"}, 77, 0},
		{"unrouted", "gh", none, f.state, cliCredentialUpstream, []string{"pr", "list"}, 77, 0},
		{"missing", "gh", missing, f.state, cliCredentialUpstream, []string{"pr", "list", "--repo=owner/fork"}, 77, 0},
		{"outside", "gh", t.TempDir(), f.state, cliCredentialUpstream, []string{"pr", "list"}, 77, 0},
		{"wrong host", "bkt", multi, f.state, gitCredentialNotGranted, []string{"pr", "list"}, 77, 0},
		{"setup-git", "gh", f.cwd, f.state, cliAuthRefused, []string{"auth", "setup-git"}, 64, 0},
		{"gh login", "gh", f.cwd, f.state, cliAuthRefused, []string{"auth", "login"}, 64, 0},
		{"gh token", "gh", f.cwd, f.state, cliAuthRefused, []string{"auth", "token"}, 64, 0},
		{"gh unsupported Git helper verb", "gh", f.cwd, f.state, cliAuthRefused, []string{"auth", "git-credential", "fill"}, 64, 0},
		{"gh Git helper with extra args", "gh", f.cwd, f.state, cliAuthRefused, []string{"auth", "git-credential", "get", "--hostname", "github.com"}, 64, 0},
		{"bkt login", "bkt", f.cwd, f.state, cliAuthRefused, []string{"--context", "fixture", "auth", "login"}, 64, 0},
		{"bkt Git helper", "bkt", f.cwd, f.state, cliAuthRefused, []string{"auth", "git-credential", "get"}, 64, 0},
		{"broker stopped", "gh", f.cwd, offline, brokerNotRunning, []string{"pr", "list"}, 69, 0},
		{"ungranted upstream", "gh", f.cwd, f.state, upstreamRefusal, []string{"issue", "view", "12", "--repo", "other/repo"}, 77, 1},
		{"ungranted upstream checks", "gh", f.cwd, f.state, upstreamRefusal, []string{"pr", "checks", "7", "--repo", "other/repo"}, 77, 1},
		{"ungranted bitbucket", "bkt", f.cwd, f.state, gitCredentialNotGranted, []string{"pr", "list", "--workspace", "other", "--repo", "denied"}, 77, 1},
		{"missing email", "bkt", f.cwd, f.state, bitbucketEmailRequired, []string{"pr", "list", "--repo", "no-email"}, 77, 1},
		{"locked", "bkt", f.cwd, f.state, "agent-credentials-broker: keeper/work is locked. Unlock it in Work Status or the configuration app, then run the command again.",
			[]string{"pr", "list", "--repo", "locked"}, 75, 1},
		{"missing bkt", "bkt", f.cwd, f.state, bktNotFound, []string{"pr", "list", "--repo", "no-tool"}, 69, 1},
		{"missing gh", "gh", f.cwd, f.state, ghNotFound, []string{"pr", "list", "--repo=org/no-tool"}, 69, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			code, out := f.run(t, tc.cwd, tc.dir, tc.tool, "", "0", tc.args...)
			if code != tc.code || out != tc.msg+"\n" {
				t.Fatalf("exit=%d line=%q; want %d %q", code, out, tc.code, tc.msg)
			}
			f.mu.Lock()
			count := len(f.requests)
			f.mu.Unlock()
			if _, err := os.Stat(filepath.Join(f.record, "runs")); !os.IsNotExist(err) || count != tc.requests {
				t.Fatal("refusal reached the provider CLI or made the wrong number of credential requests")
			}
		})
	}
	if code, out := f.run(t, multi, f.state, "gh", "", "0", "pr", "list", "--repo=org/work"); code != 0 || out != "fixture stdin\n" {
		t.Fatal("a named target did not disambiguate the checkout")
	}
	f.route(t, multi, "routed", "https://bitbucket.org/workspace/one.git", "https://bitbucket.org/workspace/two.git")
	if code, out := f.run(t, multi, f.state, "bkt", "", "0", "pr", "list", "--repo=two"); code != 0 || out != "fixture stdin\n" {
		t.Fatal("a named Bitbucket repo did not disambiguate a shared workspace")
	}
}

// The repositories that a command names, read as gh 2.106 and bkt 0.41 read
// their arguments, replace or join the checkout's repository.
func TestCLITargetsReadEveryNamedRepository(t *testing.T) {
	route := func(urls ...string) cliRoute {
		var r cliRoute
		r.Remotes = make([]struct{ Targets []struct{ URL, Route string } }, 1)
		for _, u := range urls {
			r.Remotes[0].Targets = append(r.Remotes[0].Targets, struct{ URL, Route string }{URL: u})
		}
		return r
	}
	single := route("https://github.com/owner/fork.git", "https://bitbucket.org/workspace/repo.git")
	multi := route("https://github.com/owner/fork.git", "https://github.com/org/work.git")
	base, other := []string{"owner/fork"}, []string{"other/repo"}
	both := []string{"owner/fork", "other/repo"}
	for _, tc := range []struct {
		tool  string
		args  []string
		want  []string
		code  int
		route *cliRoute
	}{
		// The reported command and the other gh repository arguments.
		{"gh", []string{"repo", "fork", "other/repo", "--clone=false", "--default-branch-only"}, other, 0, nil},
		{"gh", []string{"repo", "fork", "--remote-name", "upstream", "--org", "an-org", "other/repo"}, other, 0, nil},
		{"gh", []string{"repo", "fork", "--", "other/repo"}, other, 0, nil},
		{"gh", []string{"repo", "view", "other/repo", "--json", "name"}, other, 0, nil},
		{"gh", []string{"repo", "view", "-b", "main", "github.com/other/repo"}, other, 0, nil},
		{"gh", []string{"repo", "view", "HTTPS://GitHub.com/other/repo.git"}, other, 0, nil},
		{"gh", []string{"repo", "clone", "git@github.com:other/repo.git", "dir", "--", "--depth", "1"}, other, 0, nil},
		{"gh", []string{"repo", "clone", "-uup", "other/repo"}, other, 0, nil},
		{"gh", []string{"repo", "sync", "other/repo"}, other, 0, nil},
		{"gh", []string{"repo", "edit", "other/repo", "-d", "text"}, other, 0, nil},
		{"gh", []string{"repo", "delete", "other/repo", "--yes"}, other, 0, nil},
		{"gh", []string{"repo", "archive", "-y", "other/repo"}, other, 0, nil},
		{"gh", []string{"repo", "unarchive", "other/repo"}, other, 0, nil},
		{"gh", []string{"repo", "set-default", "other/repo"}, other, 0, nil},
		{"gh", []string{"repo", "create", "other/repo", "--private", "-s", "."}, other, 0, nil},
		{"gh", []string{"extension", "install", "other/repo", "--pin", "v1"}, other, 0, nil},
		{"gh", []string{"ext", "install", "other/repo"}, other, 0, nil},
		{"gh", []string{"skills", "add", "other/repo", "a-skill", "--scope", "user"}, other, 0, nil},
		{"gh", []string{"skill", "show", "other/repo"}, other, 0, nil},
		{"gh", []string{"-R", "other/repo", "pr", "list"}, other, 0, nil},
		{"gh", []string{"pr", "list", "-R", "owner/fork", "--repo", "other/repo"}, other, 0, nil},
		{"gh", []string{"api", "repos/other/repo/issues"}, other, 0, nil},
		{"gh", []string{"api", "-X", "POST", "/repos/other/repo/forks", "-f", "name=x"}, other, 0, nil},
		{"gh", []string{"api", "https://api.github.com/repos/other/repo/pulls?state=all"}, other, 0, nil},
		// Repositories that a command uses beside its base repository.
		{"gh", []string{"repo", "sync", "owner/fork", "-s", "other/repo"}, both, 0, nil},
		{"gh", []string{"repo", "sync", "--source=other/repo"}, both, 0, nil},
		{"gh", []string{"-s", "other/repo", "repo", "sync"}, both, 0, nil},
		{"gh", []string{"repo", "create", "owner/new", "--template", "other/repo"}, []string{"owner/new", "other/repo"}, 0, nil},
		{"gh", []string{"issue", "transfer", "3", "other/repo"}, both, 0, nil},
		{"gh", []string{"issue", "develop", "3", "--branch-repo", "other/repo"}, both, 0, nil},
		{"gh", []string{"label", "clone", "other/repo", "--force"}, both, 0, nil},
		{"gh", []string{"pr", "view", "https://github.com/other/repo/pull/7"}, both, 0, nil},
		{"gh", []string{"co", "https://github.com/other/repo/pull/7"}, both, 0, nil},
		{"gh", []string{"issue", "comment", "https://www.github.com/other/repo/issues/3#issuecomment-1", "--body", "text"}, both, 0, nil},
		{"gh", []string{"issue", "edit", "1", "--", "https://github.com/other/repo/issues/2"}, both, 0, nil},
		{"gh", []string{"pr", "comment", "7", "--body", "https://github.com/other/repo/issues/1"}, both, 0, nil},
		{"gh", []string{"issue", "transfer", "3", "owner/fork", "-R", "owner/fork"}, base, 0, nil},
		{"gh", []string{"pr", "view", "https://github.com/owner/fork/pull/7"}, base, 0, nil},
		// Forms that name no repository keep the checkout's.
		{"gh", []string{"repo", "view", "--json", "name"}, base, 0, nil},
		{"gh", []string{"pr", "comment", "7", "--body", "See https://github.com/other/repo/issues/1"}, base, 0, nil},
		{"gh", []string{"pr", "comment", "7", "--body", "https://example.com/%zz"}, base, 0, nil},
		{"gh", []string{"pr", "view", "https://github.com/settings"}, base, 0, nil},
		{"gh", []string{"pr", "list", "--", "--repo", "other/repo"}, base, 0, nil},
		{"gh", []string{"api", "repos/{owner}/{repo}/pulls"}, base, 0, nil},
		{"gh", []string{"api", "graphql", "-f", "query=query { viewer { login } }"}, base, 0, nil},
		{"gh", []string{"skill", "install", "./skills", "--from-local"}, base, 0, nil},
		{"gh", []string{"extension", "install", "."}, base, 0, nil},
		// A named target that cannot be read never becomes the checkout's.
		{"gh", []string{"repo", "fork", "repo-without-owner"}, nil, 77, nil},
		{"gh", []string{"repo", "view", "https://gitlab.com/other/repo"}, nil, 77, nil},
		{"gh", []string{"repo", "view", "owner/fork", "extra"}, nil, 77, nil},
		{"gh", []string{"pr", "view", "https://github.com/other/re%2Fpo/pull/7"}, nil, 77, nil},
		{"gh", []string{"api", "repos/{owner}/other/issues"}, nil, 77, nil},
		// A named target disambiguates a checkout with several repositories.
		{"gh", []string{"repo", "view", "org/work"}, []string{"org/work"}, 0, &multi},
		{"gh", []string{"pr", "view", "https://github.com/org/work/pull/7"}, nil, 64, &multi},
		{"bkt", []string{"repo", "view", "denied"}, []string{"workspace/denied"}, 0, nil},
		{"bkt", []string{"repo", "clone", "--dest", "dir", "denied"}, []string{"workspace/denied"}, 0, nil},
		{"bkt", []string{"repo", "create", "denied", "--description", "text"}, []string{"workspace/denied"}, 0, nil},
		{"bkt", []string{"repo", "browse", "-c", "ctx", "denied", "--workspace", "other"}, []string{"other/denied"}, 0, nil},
		{"bkt", []string{"variable", "list", "-R", "denied"}, []string{"workspace/denied"}, 0, nil},
		{"bkt", []string{"variable", "list", "-Rdenied"}, []string{"workspace/denied"}, 0, nil},
		{"bkt", []string{"--repo", "denied", "pr", "list"}, []string{"workspace/denied"}, 0, nil},
		{"bkt", []string{"skill", "install", "other/denied", "a-skill"}, []string{"other/denied"}, 0, nil},
		{"bkt", []string{"skills", "show", "https://bitbucket.org/other/denied"}, []string{"other/denied"}, 0, nil},
		{"bkt", []string{"api", "/repositories/other/denied/pullrequests"}, []string{"other/denied"}, 0, nil},
		{"bkt", []string{"api", "-X", "GET", "https://api.bitbucket.org/2.0/repositories/other/denied"}, []string{"other/denied"}, 0, nil},
		{"bkt", []string{"api", "/user"}, []string{"workspace/repo"}, 0, nil},
		{"bkt", []string{"skill", "install", "./skills", "--from-local"}, []string{"workspace/repo"}, 0, nil},
		{"bkt", []string{"repo", "view", "other/repo"}, nil, 77, nil},
		{"bkt", []string{"skill", "install", "slug-without-workspace"}, nil, 77, nil},
	} {
		host, r := "github.com", single
		if tc.tool == "bkt" {
			host = "bitbucket.org"
		}
		if tc.route != nil {
			r = *tc.route
		}
		got, code := cliTargets(tc.tool, host, parseCLIArgs(tc.tool, tc.args), r, "")
		if code != tc.code || !slices.Equal(got, tc.want) {
			t.Errorf("%s %q: %d %q; want %d %q", tc.tool, tc.args, code, got, tc.code, tc.want)
		}
	}
}

// The wrapper requests a credential for each target and starts the CLI only
// with one credential that grants them all. The fixture broker refuses
// other/repo and */denied and gives each owner or repository its own token.
func TestProviderCLINamedTargetSelectsTheCredential(t *testing.T) {
	f := newCLIFixture(t)
	f.route(t, f.cwd, "routed", "https://github.com/owner/fork.git", "https://bitbucket.org/workspace/repo.git")
	for _, tc := range []struct {
		tool, msg string
		args      []string
		code      int
		requests  []string // in order; the CLI starts only when code is 0
	}{
		{"gh", cliCredentialUpstream, []string{"repo", "fork", "other/repo", "--clone=false", "--default-branch-only"}, 77, []string{"other/repo"}},
		{"gh", cliCredentialUpstream, []string{"repo", "fork", "repo-without-owner"}, 77, nil},
		{"gh", cliTargetsDiffer, []string{"issue", "transfer", "3", "org/work"}, 77, []string{"owner/fork", "org/work"}},
		{"gh", "", []string{"issue", "transfer", "3", "owner/other"}, 0, []string{"owner/fork", "owner/other"}},
		{"gh", "", []string{"repo", "view", "org/work"}, 0, []string{"org/work"}},
		{"bkt", gitCredentialNotGranted, []string{"repo", "view", "denied"}, 77, []string{"workspace/denied"}},
	} {
		t.Run(tc.tool+"/"+strings.Join(tc.args, " "), func(t *testing.T) {
			code, out := f.run(t, f.cwd, f.state, tc.tool, "", "0", tc.args...)
			want := tc.msg + "\n"
			if tc.code == 0 {
				want = "fixture stdin\n"
			}
			if code != tc.code || out != want {
				t.Fatalf("exit=%d output=%q; want %d %q", code, out, tc.code, want)
			}
			f.mu.Lock()
			var got []string
			for _, r := range f.requests {
				got = append(got, r.Repository)
			}
			f.mu.Unlock()
			if !slices.Equal(got, tc.requests) {
				t.Fatalf("credential requests %v; want %v", got, tc.requests)
			}
			if _, err := os.Stat(filepath.Join(f.record, "runs")); tc.code != 0 {
				if !os.IsNotExist(err) {
					t.Fatal("a refused command started the provider CLI")
				}
				return
			}
			env := "\n" + string(f.read(t, "env"))
			if string(f.read(t, "runs")) != "one\n" || !strings.Contains(env, "\nGH_TOKEN="+fixtureProviderToken(tc.requests[0])+"\n") ||
				!strings.Contains(env, "\nGH_REPO="+tc.requests[0]+"\n") {
				t.Fatal("expected one CLI start with the named target's credential")
			}
		})
	}
}

func TestGHAuthStatusRunsWithAnyFlags(t *testing.T) {
	f := newCLIFixture(t)
	f.route(t, f.cwd, "routed", "https://github.com/owner/fork.git")
	var appRequests atomic.Int32
	appDir := fixtureSocket(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		appRequests.Add(1)
		w.Header().Set("X-Broker-Credential-Policy", "1")
		_ = json.NewEncoder(w).Encode(appCommandReply{
			Path: "/bin/echo", Token: "app-fixture-token", Repository: "owner/fork", Repositories: []string{"owner/fork"},
		})
	}))
	for _, args := range [][]string{{"auth", "status", "--show-token"}, {"auth", "status", "-t"}} {
		if code, out := f.run(t, f.cwd, f.state, "gh", "", "0", args...); code != 0 || out != "fixture stdin\n" ||
			string(f.read(t, "runs")) != "one\n" {
			t.Errorf("routed gh %v: exit %d, output %q", args, code, out)
		}
		cmd := appTestCommand(t, appDir, f.cwd, append([]string{"github-app", "run", "bot", "workflows", "--", "gh"}, args...)...)
		expectAppExit(t, cmd, 0, strings.Join(args, " ")+"\n")
	}
	if appRequests.Load() != 2 {
		t.Errorf("App gh requested %d tokens, want 2", appRequests.Load())
	}
	if code, out := f.run(t, f.cwd, f.state, "gh", "", "0", "auth", "login"); code != 64 || out != cliAuthRefused+"\n" {
		t.Errorf("gh auth login: exit %d, output %q", code, out)
	}
}

func TestGHGitCredentialUsesGitGrantsAndLease(t *testing.T) {
	const gist = "protocol=https\nhost=gist.github.com\nusername=ignored\n\n"
	const absent = "agent-credentials-broker: the broker is not running."
	const locked = "agent-credentials-broker: keeper/work is locked. Unlock it in Work Status or the configuration app, then run the command again."
	const classic, renewed, workClassic = "ghp_fixture-upstream", "ghp_fixture-renewed", "ghp_fixture-work-upstream"
	for _, grant := range []string{"none", "owner", "work"} {
		t.Run(grant, func(t *testing.T) {
			fields := map[string]string{
				"github.daily": "fixture-personal", "git.signing": "fixture-signature",
				"work.github": "fixture-work", "work.signing": "fixture-work-signature", "work.bitbucket": "fixture-bb",
				"github.upstream": classic, "work.upstream": workClassic,
			}
			path := writeWorkConfig(t, func(cfg map[string]any) {
				// Both routes hold a classic token; only the gist grant releases one.
				addUpstreamFixture(cfg, "owner", "github.upstream", grant == "owner")
				addUpstreamFixture(cfg, "work", "work.upstream", grant == "work")
			})
			b := newWorkFixtureBroker(t, path, fields)
			var actorChecks atomic.Int32
			b.upstream = upstreamWithClient(&http.Client{Transport: githubTransport(func(r *http.Request) (*http.Response, error) {
				want, login, scopes := classic, "OWNER", "notifications, public_repo, gist"
				switch n := actorChecks.Add(1); {
				case grant == "work":
					want, login = workClassic, "WORK-USER"
					if n == 2 {
						scopes = "public_repo"
					}
				case n == 1:
				case n == 2:
					scopes = "public_repo"
				case n == 3:
					login = "unexpected-actor"
				case n == 4:
					want = renewed
				case n == 5:
					want = renewed
					b.handle(r.Context(), request{Action: "lock", Isle: workUnlock.Isle})
				default:
					t.Error("unexpected extra actor check")
				}
				if r.Method != "GET" || r.URL.Host != "api.github.com" || r.URL.Path != "/user" ||
					r.Header.Get("Authorization") != "Bearer "+want {
					t.Error("gist verification sent an unexpected request or credential")
				}
				header := make(http.Header)
				header.Set("X-OAuth-Scopes", scopes)
				return &http.Response{StatusCode: 200, Header: header,
					Body: io.NopCloser(strings.NewReader(fmt.Sprintf(`{"login":%q}`, login)))}, nil
			})})
			var cliRequests atomic.Int32
			dir := fixtureSocket(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/cli-credential" {
					cliRequests.Add(1)
				}
				b.ServeHTTP(w, r)
			}))
			cwd, exe := t.TempDir(), fixtureGitGuard(t)
			call := func(dir, action, input, user, token, diagnostic string) {
				t.Helper()
				cmd := exec.CommandContext(t.Context(), exe, "-test.run=^TestProviderCLIProcess$", "--", "gh", "auth", "git-credential", action)
				cmd.Dir, cmd.Stdin = cwd, strings.NewReader(input)
				cmd.Env = []string{"FIXTURE_BROKER=" + dir, "PATH=/usr/bin:/bin", "GORACE=atexit_sleep_ms=0",
					"GH_REPO=owner/repo", "GH_TOKEN=fixture-inherited"}
				var stderr bytes.Buffer
				cmd.Stderr = &stderr
				out, err := cmd.Output()
				var want string
				if action == "get" {
					if token == "" {
						want = "quit=true\n\n"
					} else {
						want = "username=" + user + "\npassword=" + token + "\n\n"
					}
				}
				if diagnostic != "" {
					diagnostic += "\n"
				}
				if err != nil || string(out) != want || stderr.String() != diagnostic {
					t.Fatalf("%s: exit %v, stdout %q, stderr %q; want stdout %q, stderr %q", action, err, out, stderr.String(), want, diagnostic)
				}
			}

			unlockFixture(t, b, personalUnlock)
			switch grant {
			case "none":
				// No route opts in: neither a daily nor a classic token reaches the gist host.
				call(dir, "get", gist, "", "", gitCredentialNotGranted)
				unlockFixture(t, b, workUnlock)
				call(dir, "get", gist, "", "", gitCredentialNotGranted)
			case "work":
				call(dir, "get", gist, "", "", locked)
				unlockFixture(t, b, workUnlock)
				call(dir, "get", gist, "work-user", workClassic, "")
				call(dir, "get", gist, "", "", upstreamGistUnverified)
				call(dir, "get", "protocol=https\nhost=github.com\n\n", "", "", gitCredentialNotGranted)
				call(dir, "get", "protocol=https\nhost=github.com\npath=owner/read-only.git\n\n", "", "", gitCredentialNotGranted)
				call(dir, "get", "protocol=https\nhost=github.com\npath=owner/repo.git\n\n", githubGitUser, "fixture-personal", "")
				for _, action := range []string{"store", "erase"} {
					call(dir, action, "protocol=https\nhost=gist.github.com\npassword="+workClassic+"\n\n", "", "", "")
				}
				call(dir, "get", gist, "work-user", workClassic, "")
				call(t.TempDir(), "get", gist, "", "", absent)
			case "owner":
				call(dir, "get", gist, "", "", locked)
				unlockFixture(t, b, workUnlock)
				call(dir, "get", gist, "owner", classic, "")
				call(dir, "get", gist, "", "", upstreamGistUnverified)
				call(dir, "get", gist, "", "", upstreamGistUnverified)
				call(dir, "get", "protocol=https\nhost=github.com\npath=owner/repo.git\n\n", githubGitUser, "fixture-personal", "")
				fields["github.upstream"] = renewed
				unlockFixture(t, b, workUnlock)
				call(dir, "get", gist, "owner", renewed, "")
				call(dir, "get", gist, "", "", locked)
				fields["github.upstream"] = "github_pat_fixture"
				unlockFixture(t, b, workUnlock)
				call(dir, "get", gist, "", "", upstreamGistUnverified)
			}
			wantChecks := map[string]int32{"none": 0, "owner": 5, "work": 3}[grant]
			if got := actorChecks.Load(); got != wantChecks {
				t.Fatalf("gist actor checks: got %d, want %d", got, wantChecks)
			}
			if cliRequests.Load() != 0 {
				t.Fatal("git credential requests reached the provider CLI route")
			}
		})
	}
}

func TestGistGitCredentialRejectsTwoGrants(t *testing.T) {
	path := writeWorkConfig(t, func(cfg map[string]any) {
		addUpstreamFixture(cfg, "owner", "github.upstream", true)
		addUpstreamFixture(cfg, "work", "work.upstream", true)
	})
	if _, err := loadConfig(path, storeTypes); err == nil ||
		configMessage(err) != "gistGitCredential can be enabled for only one GitHub route" {
		t.Fatalf("duplicate gist Git grant: %v", err)
	}
}

// Give a route of the work fixture its own classic token in the work isle.
func addUpstreamFixture(cfg map[string]any, route, credential string, gist bool) {
	isles := cfg["stores"].(map[string]any)["keeper"].(map[string]any)["isles"].(map[string]any)
	isles["work"].(map[string]any)["fields"].(map[string]any)[credential] = keeperCustom("Fixture " + credential)
	r := cfg["githubIdentities"].(map[string]any)[route].(map[string]any)
	r["upstreamCredential"], r["gistGitCredential"] = credential, gist
}

type cliFixture struct {
	state, cwd, home, record string
	mu                       sync.Mutex
	requests                 []cliCredentialRequest
}

// One identity grants every repository of the fixture login "owner".
func fixtureProviderToken(repo string) string {
	if owner, _, _ := strings.Cut(strings.ToLower(repo), "/"); owner == "owner" {
		return "fixture-token-for-owner"
	}
	return "fixture-token-for-" + strings.ToLower(repo)
}

func newCLIFixture(t *testing.T) *cliFixture {
	t.Helper()
	f := &cliFixture{home: t.TempDir(), record: t.TempDir()}
	f.cwd = f.checkout(t)
	path := filepath.Join(t.TempDir(), "record-cli")
	const program = `#!/bin/sh
printf 'one\n' >> "$FIXTURE_RECORD/runs"
printf '%s\0' "$@" > "$FIXTURE_RECORD/argv"
/usr/bin/env > "$FIXTURE_RECORD/env"
/bin/pwd -P > "$FIXTURE_RECORD/cwd"
if [ "$1/$2" = repo/set-default ]; then
    /usr/bin/git config --local remote.origin.gh-resolved base || exit 91
    /usr/bin/git config --global fixture.setting isolated || exit 92
elif [ "$1/$2" = config/set ]; then
    /usr/bin/touch "$GH_CONFIG_DIR/editor" || exit 93
elif [ "$1/$2" = pr/checkout ]; then
    /usr/bin/git config --local branch.fixture.remote origin || exit 94
elif [ "$1/$2" = context/create ]; then
    /usr/bin/touch "$BKT_CONFIG_DIR/context" || exit 95
fi
/bin/cat
exit "$FIXTURE_CODE"
`
	if err := os.WriteFile(path, []byte(program), 0700); err != nil {
		t.Fatal(err)
	}
	f.state = fixtureSocket(t, http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		var r cliCredentialRequest
		if req.URL.Path != "/cli-credential" || req.Method != http.MethodPost || json.NewDecoder(req.Body).Decode(&r) != nil {
			http.Error(w, "invalid fixture request", http.StatusBadRequest)
			return
		}
		f.mu.Lock()
		f.requests = append(f.requests, r)
		f.mu.Unlock()
		w.Header().Set("X-Broker-Credential-Policy", "1")
		account := "fixture-login"
		if r.Tool == "bkt" {
			account = "atlassian@example.org"
		}
		out := cliCredentialReply{Token: fixtureProviderToken(r.Repository), Account: account, Path: path}
		switch {
		case r.Repository == "other/repo" || strings.HasSuffix(r.Repository, "/denied"):
			out.Code, out.Error = 77, "fixture-secret-in-error"
			if r.Tool == "gh" {
				out.Error = cliCredentialUpstream
			}
		case strings.HasSuffix(r.Repository, "/locked"):
			out.Code, out.Isle, out.Operation, out.Error = 75, "keeper/work", r.Tool, "fixture-secret-in-error"
		case strings.HasSuffix(r.Repository, "/no-email"):
			out.Code, out.Error = 77, bitbucketEmailRequired
		case strings.HasSuffix(r.Repository, "/no-tool"):
			out.Code, out.Error = 69, ghNotFound
			if r.Tool == "bkt" {
				out.Error = bktNotFound
			}
		}
		_ = json.NewEncoder(w).Encode(out)
	}))
	return f
}

func (f *cliFixture) checkout(t *testing.T) string {
	t.Helper()
	path, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	f.git(t, path, "init", "-q")
	return path
}

func (f *cliFixture) git(t *testing.T, cwd string, args ...string) string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "/usr/bin/git", args...)
	cmd.Dir, cmd.Env = cwd, []string{"PATH=/usr/bin:/bin", "HOME=" + f.home, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null"}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("fixture git: %s: %v", out, err)
	}
	return strings.TrimSpace(string(out))
}

func (f *cliFixture) route(t *testing.T, cwd, kind string, urls ...string) string {
	t.Helper()
	return f.routeIn(t, f.state, cwd, kind, urls...)
}

func (f *cliFixture) routeIn(t *testing.T, state, cwd, kind string, urls ...string) string {
	t.Helper()
	dir := filepath.Join(state, "routes", "default")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	base := filepath.Join(dir, fmt.Sprintf("%x", sha256.Sum256([]byte(filepath.Join(cwd, ".git")))))
	targets := []map[string]string{}
	for _, u := range urls {
		targets = append(targets, map[string]string{"url": u})
	}
	data, err := json.Marshal(map[string]any{"version": 2, "kind": kind, "remotes": []map[string]any{{"targets": targets}}})
	if err != nil {
		t.Fatal(err)
	}
	for path, value := range map[string][]byte{base + ".json": data, base + ".gitconfig": nil} {
		if err := os.WriteFile(path, value, 0600); err != nil {
			t.Fatal(err)
		}
	}
	return base
}

func (f *cliFixture) read(t *testing.T, file string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(f.record, file))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func (f *cliFixture) run(t *testing.T, cwd, dir, tool, ghRepo, exit string, args ...string) (int, string) {
	t.Helper()
	for _, file := range []string{"runs", "argv", "env", "cwd"} {
		if err := os.Remove(filepath.Join(f.record, file)); err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
	}
	f.mu.Lock()
	f.requests = nil
	f.mu.Unlock()
	cmd := exec.CommandContext(t.Context(), fixtureGitGuard(t), append([]string{"-test.run=^TestProviderCLIProcess$", "--", tool}, args...)...)
	cmd.Dir, cmd.Stdin = cwd, strings.NewReader("fixture stdin\n")
	owner := "owner-fixture"
	cmd.Env = []string{"PATH=/usr/bin:/bin", "HOME=" + f.home,
		"FIXTURE_BROKER=" + dir, "FIXTURE_RECORD=" + f.record, "FIXTURE_CODE=" + exit, "GORACE=atexit_sleep_ms=0",
		"GH_TOKEN=" + owner, "GITHUB_TOKEN=" + owner, "GH_ENTERPRISE_TOKEN=" + owner, "GITHUB_ENTERPRISE_TOKEN=" + owner,
		"GH_HOST=" + owner, "GH_CONFIG_DIR=" + filepath.Join(f.home, owner+"-gh"),
		"BKT_TOKEN=" + owner, "BKT_CONFIG_DIR=" + filepath.Join(f.home, owner+"-bkt"),
		"BKT_HOST=" + owner, "BKT_RANDOM=" + owner, "XDG_DATA_HOME=" + owner, "GH_REPO=" + ghRepo,
		"GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=" + filepath.Join(f.home, ".gitconfig"),
		"GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=fixture.env", "GIT_CONFIG_VALUE_0=kept"}
	out, err := cmd.CombinedOutput()
	if e, ok := err.(*exec.ExitError); ok {
		return e.ExitCode(), string(out)
	}
	if err != nil {
		t.Fatal(err)
	}
	return 0, string(out)
}
