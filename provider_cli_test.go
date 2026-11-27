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
	for _, tc := range []struct{ tool, host, input string }{
		{"gh", "github.com", "HTTPS://GITHUB.COM:443/OwNeR/RePo.git/"},
		{"gh", "github.com", "GITHUB.COM/OwNeR/RePo/"},
		{"gh", "github.com", "git@github.com:OwNeR/RePo.git"},
		{"bkt", "bitbucket.org", "OwNeR/RePo.git/"},
	} {
		args := cliArgs{namedRepo: true, repo: tc.input}
		if tc.tool == "bkt" {
			args.namedSpace, args.workspace, args.repo = true, "OwNeR", "RePo.git/"
		}
		if got, code := cliTarget(tc.tool, tc.host, args, cliRoute{}, ""); code != 0 || !strings.EqualFold(got, "owner/repo") {
			t.Errorf("%s target %q: %d %q", tc.tool, tc.input, code, got)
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
		{"locked", "bkt", f.cwd, f.state, "agent-credentials-broker: keeper/work is locked. Unlock it in Work Status, then run the command again.",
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

func TestGHAuthStatusRunsWithAnyFlags(t *testing.T) {
	f := newCLIFixture(t)
	f.route(t, f.cwd, "routed", "https://github.com/owner/fork.git")
	var appRequests atomic.Int32
	appDir := fixtureSocket(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		appRequests.Add(1)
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
	const locked = "agent-credentials-broker: keeper/work is locked. Unlock it in Work Status, then run the command again."
	const classic, renewed = "ghp_fixture-upstream", "ghp_fixture-renewed"
	for _, grant := range []string{"none", "personal", "work", "upstream"} {
		t.Run(grant, func(t *testing.T) {
			fields := map[string]string{
				"github.daily": "fixture-personal", "git.signing": "fixture-signature",
				"work.github": "fixture-work", "work.signing": "fixture-work-signature", "work.bitbucket": "fixture-bb",
				"github.upstream": classic,
			}
			path := writeWorkConfig(t, func(cfg map[string]any) {
				switch grant {
				case "personal":
					cfg["githubIdentity"].(map[string]any)["gistGitCredential"] = true
				case "work":
					cfg["githubIdentities"].(map[string]any)["work"].(map[string]any)["gistGitCredential"] = true
				case "upstream":
					addUpstreamGistFixture(cfg)
				}
			})
			b := newWorkFixtureBroker(t, path, fields)
			var actorChecks atomic.Int32
			b.upstream = upstreamWithClient(&http.Client{Transport: githubTransport(func(r *http.Request) (*http.Response, error) {
				want, login, scopes := classic, "OWNER", "notifications, public_repo, gist"
				switch actorChecks.Add(1) {
				case 1:
				case 2:
					scopes = "public_repo"
				case 3:
					login = "unexpected-actor"
				case 4:
					want = renewed
				case 5:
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
				call(dir, "get", gist, "", "", gitCredentialNotGranted)
			case "personal":
				call(dir, "get", gist, "owner", "fixture-personal", "")
			case "work":
				call(dir, "get", gist, "", "", locked)
				unlockFixture(t, b, workUnlock)
				call(dir, "get", gist, "work-user", "fixture-work", "")
				call(dir, "get", "protocol=https\nhost=github.com\n\n", "", "", gitCredentialNotGranted)
				call(dir, "get", "protocol=https\nhost=github.com\npath=owner/read-only.git\n\n", "", "", gitCredentialNotGranted)
				call(dir, "get", "protocol=https\nhost=github.com\npath=owner/repo.git\n\n", githubGitUser, "fixture-personal", "")
				for _, action := range []string{"store", "erase"} {
					call(dir, action, "protocol=https\nhost=gist.github.com\npassword=fixture-work\n\n", "", "", "")
				}
				call(dir, "get", gist, "work-user", "fixture-work", "")
				call(t.TempDir(), "get", gist, "", "", absent)
			case "upstream":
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
			wantChecks := int32(0)
			if grant == "upstream" {
				wantChecks = 5
			}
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
	for _, pair := range []struct {
		name                string
		personal, named, up bool
	}{
		{"personal and named", true, true, false},
		{"personal and upstream", true, false, true},
		{"named and upstream", false, true, true},
	} {
		t.Run(pair.name, func(t *testing.T) {
			path := writeWorkConfig(t, func(cfg map[string]any) {
				cfg["githubIdentity"].(map[string]any)["gistGitCredential"] = pair.personal
				cfg["githubIdentities"].(map[string]any)["work"].(map[string]any)["gistGitCredential"] = pair.named
				if pair.up {
					addUpstreamGistFixture(cfg)
				}
			})
			if _, err := loadConfig(path, storeTypes); err == nil ||
				configMessage(err) != "gistGitCredential can be enabled for only one GitHub route" {
				t.Fatalf("duplicate gist Git grant: %v", err)
			}
		})
	}
}

func addUpstreamGistFixture(cfg map[string]any) {
	isles := cfg["stores"].(map[string]any)["keeper"].(map[string]any)["isles"].(map[string]any)
	isles["work"].(map[string]any)["fields"].(map[string]any)["github.upstream"] = "Fixture upstream GitHub token"
	cfg["githubUpstream"] = map[string]any{"credential": "github.upstream", "gistGitCredential": true}
}

type cliFixture struct {
	state, cwd, home, record string
	mu                       sync.Mutex
	requests                 []cliCredentialRequest
}

func fixtureProviderToken(repo string) string {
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
