package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	brokerconfig "github.com/deinspanjer/agent-credentials-broker/internal/config"
	"github.com/deinspanjer/agent-credentials-broker/internal/daemon"
)

const appUsage = "usage: agent-credentials-broker github-app status NAME | github-app run NAME SET -- git|gh ARGS..."
const appChildFailed = "Could not start the GitHub App command."
const appGitConfigInvalid = "Invalid inherited Git configuration for GitHub App command."
const appGitNeedsProactiveAuth = "GitHub App Git commands require Git with http.proactiveAuth support."
const appGitTokenEnv = "AGENT_CREDENTIALS_BROKER_APP_COMMAND_TOKEN"
const appGitReposEnv = "AGENT_CREDENTIALS_BROKER_APP_COMMAND_REPOSITORIES"

type appCommandRequest struct {
	Name       string `json:"name"`
	Set        string `json:"set,omitempty"`
	Tool       string `json:"tool,omitempty"`
	Repository string `json:"repository,omitempty"`
}

type appCommandReply struct {
	Code         int                         `json:"code,omitempty"`
	Error        string                      `json:"error,omitempty"`
	Isle         string                      `json:"isle,omitempty"`
	Operation    string                      `json:"operation,omitempty"`
	Status       *appStatus                  `json:"status,omitempty"`
	Repository   string                      `json:"repository,omitempty"`
	Repositories []string                    `json:"repositories,omitempty"`
	Commit       brokerconfig.CommitIdentity `json:"commitIdentity,omitempty"`
	Path         string                      `json:"path,omitempty"`
	Token        string                      `json:"token,omitempty"`
}

func appCommandFailure(r reply) appCommandReply {
	return appCommandReply{Code: r.Code, Error: r.Error, Isle: r.Isle, Operation: r.Operation}
}

func (b *broker) serveApp(w http.ResponseWriter, h *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	encode := json.NewEncoder(w).Encode
	d := json.NewDecoder(http.MaxBytesReader(w, h.Body, 4096))
	d.DisallowUnknownFields()
	var r appCommandRequest
	if d.Decode(&r) != nil || d.Decode(new(any)) != io.EOF || !brokerconfig.ValidName(r.Name) {
		_ = encode(appCommandFailure(failure(64, appUsage)))
		return
	}
	b.mu.Lock()
	b.expire()
	cfg := b.operationRoutes()
	if h.URL.Path == "/github-app/status" {
		status, result := b.appStatusLocked(cfg, r.Name)
		b.mu.Unlock()
		out := appCommandFailure(result)
		out.Status = status
		_ = encode(out)
		return
	}
	out, s, t := b.appCommand(h.Context(), cfg, r)
	b.mu.Unlock()
	if t == nil || r.Set == appDefault {
		_ = encode(out)
		return
	}
	defer b.finishAppCommand(r.Name, s, t)
	control := http.NewResponseController(w)
	if err := control.SetWriteDeadline(time.Time{}); err != nil {
		_ = encode(appCommandFailure(failure(69, appMintFailed)))
		return
	}
	if encode(out) != nil || control.Flush() != nil {
		return
	}
	select {
	case <-h.Context().Done():
	case <-s.ended:
	}
}

func (b *broker) appCommand(ctx context.Context, cfg storeConfig, r appCommandRequest) (appCommandReply, *appLease, *appToken) {
	refuse := func(code int, msg string) (appCommandReply, *appLease, *appToken) {
		return appCommandFailure(failure(code, msg)), nil, nil
	}
	if !brokerconfig.ValidName(r.Set) || r.Tool != "git" && r.Tool != "gh" || r.Tool == "git" && r.Repository != "" {
		return refuse(64, appUsage)
	}
	a := cfg.GitHubApps[r.Name]
	if a == nil || a.Permissions[r.Set] == nil {
		return refuse(77, appNotGranted)
	}
	out := appCommandReply{Commit: a.Commit, Repositories: a.Repositories}
	if r.Tool == "gh" {
		repo := githubCLITarget(r.Repository)
		if r.Repository == "" {
			if len(a.Repositories) != 1 {
				return refuse(64, cliAmbiguous)
			}
			repo = a.Repositories[0]
		}
		if !a.Permits(repo) {
			return refuse(77, appNotGranted)
		}
		out.Repository = repo
		l := b.active[cfg.byName[a.Credential]]
		if l != nil && l.appKeys[a.Credential] != nil && l.tools.gh == "" {
			return refuse(69, ghNotFound)
		}
	}
	t, s, result := b.appIssue(ctx, cfg, r.Name, r.Set)
	if result.Code != 0 {
		return appCommandFailure(result), nil, nil
	}
	if r.Tool == "gh" {
		out.Path = b.active[cfg.byName[a.Credential]].tools.gh
	}
	if r.Tool == "gh" || r.Set != appDefault {
		out.Token = t.value
	}
	return out, s, t
}

func requestAppCommand(dir, endpoint string, r appCommandRequest) (appCommandReply, io.Closer) {
	client, err := daemon.Client(dir)
	unavailable := appCommandFailure(unavailableBroker())
	if err != nil {
		return unavailable, nil
	}
	if endpoint == "command" && r.Set != appDefault {
		client.Timeout = 0 // the response body is held for the command's lifetime
		client.Transport.(*http.Transport).ResponseHeaderTimeout = 20 * time.Second
	}
	body, _ := json.Marshal(r)
	requirePolicy := endpoint == "command"
	resp, err := daemon.Post(client, "/github-app/"+endpoint, "application/json", bytes.NewReader(body), requirePolicy)
	if err == daemon.ErrUnsupported {
		return appCommandFailure(failure(69, daemon.VersionMismatch)), nil
	}
	if err != nil {
		return unavailable, nil
	}
	var out appCommandReply
	if resp.StatusCode != 200 || json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&out) != nil {
		resp.Body.Close()
		return appCommandFailure(failure(69, cliInvalidResponse)), nil
	}
	if requirePolicy && out.Code == 0 && !daemon.ConfirmsCredentialPolicy(resp.Header) {
		resp.Body.Close()
		return appCommandFailure(failure(69, daemon.VersionMismatch)), nil
	}
	return out, resp.Body
}

func appCommandError(out appCommandReply) (int, string) {
	if out.Code == 75 && out.Operation == "github-app" && validIsleID(out.Isle) {
		return 75, operationError(reply{Code: 75, Isle: out.Isle})
	}
	switch {
	case out.Code == 64 && (out.Error == appUsage || out.Error == cliAmbiguous):
	case out.Code == 77 && (out.Error == appNotGranted || out.Error == appTooBroad):
	case out.Code == 69 && (out.Error == brokerNotRunning || out.Error == daemon.VersionMismatch || out.Error == ghNotFound || appMintMessage(out.Error)):
	default:
		return 69, cliInvalidResponse
	}
	return out.Code, out.Error
}

func appCommandGitEnv(exe, name, set string, out appCommandReply) ([]string, bool) {
	// The bot identity comes from configuration, not from the caller.
	env := withoutEnv(providerGitEnv(), "GIT_AUTHOR_NAME", "GIT_AUTHOR_EMAIL", "GIT_COMMITTER_NAME", "GIT_COMMITTER_EMAIL")
	if set != appDefault {
		repos, _ := json.Marshal(out.Repositories)
		env = append(withoutEnv(env, appGitTokenEnv, appGitReposEnv), appGitTokenEnv+"="+out.Token, appGitReposEnv+"="+string(repos))
	}
	settings := []string{
		"protocol.ssh.allow", "never",
		"credential.helper", "",
		"credential.helper", appGitHelper(exe, name, set),
		"credential.https://github.com.useHttpPath", "true",
		"http.proactiveAuth", "basic",
		"commit.gpgSign", "false",
		"tag.gpgSign", "false",
		"user.name", out.Commit.Name,
		"user.email", out.Commit.Email,
	}
	for _, repo := range out.Repositories {
		url := "https://github.com/" + repo + ".git"
		for _, p := range []string{"git@github.com:", "ssh://git@github.com/"} {
			settings = append(settings, "url."+url+".insteadOf", p+repo+".git", "url."+url+".insteadOf", p+repo)
		}
	}
	return setGitEnv(env, settings...)
}

func appGitHelper(exe, name, set string) string {
	if set == appDefault {
		return gitHelperCommand(exe, "--github-app", name, set)
	}
	return gitHelperCommand(exe, "--github-app-command")
}

func runAppGitCommandHelper(action string) int {
	if action != "get" {
		if action == "store" || action == "erase" {
			_, _ = io.Copy(io.Discard, io.LimitReader(os.Stdin, 32768))
			return 0
		}
		return 64
	}
	data, err := io.ReadAll(io.LimitReader(os.Stdin, 32769))
	defer clear(data)
	token := os.Getenv(appGitTokenEnv)
	var a brokerconfig.AppRoute
	host, repo := gitTarget(string(data))
	if err != nil || len(data) > 32768 || host != "github.com" ||
		!validAppToken(token) || json.Unmarshal([]byte(os.Getenv(appGitReposEnv)), &a.Repositories) != nil || !a.Permits(repo) {
		fmt.Fprint(os.Stdout, "quit=true\n\n")
		return 0
	}
	if _, err := fmt.Fprintf(os.Stdout, "username=%s\npassword=%s\n\n", githubGitUser, token); err != nil {
		return 74
	}
	return 0
}

func runAppCLI(dir string, argv []string) int {
	fail := func(code int, msg string) int { fmt.Fprintln(os.Stderr, msg); return code }
	if len(argv) == 2 && argv[0] == "status" && brokerconfig.ValidName(argv[1]) {
		out, body := requestAppCommand(dir, "status", appCommandRequest{Name: argv[1]})
		if body != nil {
			defer body.Close()
		}
		if out.Status != nil && (out.Code == 0 || out.Code == 75) {
			if json.NewEncoder(os.Stdout).Encode(out.Status) != nil {
				return 74
			}
			return out.Code
		}
		return fail(appCommandError(out))
	}
	if len(argv) < 5 || argv[0] != "run" || !brokerconfig.ValidName(argv[1]) || !brokerconfig.ValidName(argv[2]) ||
		argv[3] != "--" || argv[4] != "git" && argv[4] != "gh" {
		return fail(64, appUsage)
	}
	name, set, tool, args := argv[1], argv[2], argv[4], argv[5:]
	exe, exeErr := os.Executable()
	if exeErr != nil {
		return fail(69, appChildFailed)
	}
	r := appCommandRequest{Name: name, Set: set, Tool: tool}
	var named, beside []string
	if tool == "gh" {
		p := parseCLIArgs(tool, args)
		if p.authError != "" {
			return fail(64, p.authError)
		}
		var code int
		if named, beside, code = cliNamed(tool, "github.com", p, nil); code != 0 {
			return fail(77, appNotGranted)
		}
		r.Repository = os.Getenv("GH_REPO")
		if len(named) > 0 {
			r.Repository = named[0]
		}
	}
	gitPath, err := exec.LookPath("git")
	if err != nil || !filepath.IsAbs(gitPath) {
		return fail(64, gitExecutableRefused)
	}
	probe, stop := context.WithTimeout(context.Background(), 3*time.Second)
	supported := gitSupportsProactiveAuth(probe, gitPath)
	stop()
	if !supported {
		return fail(64, appGitNeedsProactiveAuth)
	}
	out, body := requestAppCommand(dir, "command", r)
	if body != nil {
		defer body.Close()
	}
	if out.Code != 0 {
		return fail(appCommandError(out))
	}
	path := out.Path
	if len(out.Repositories) == 0 || set != appDefault && !validAppToken(out.Token) {
		return fail(69, cliInvalidResponse)
	}
	env, ok := appCommandGitEnv(exe, name, set, out)
	if !ok {
		return fail(64, appGitConfigInvalid)
	}
	if tool == "gh" {
		if !filepath.IsAbs(path) || !validAppToken(out.Token) || !brokerconfig.ValidRepo(out.Repository) {
			return fail(69, cliInvalidResponse)
		}
		// The daemon checked the base repository. Every other repository the
		// command names must be one of the token's repositories too.
		granted := brokerconfig.AppRoute{Repositories: out.Repositories}
		for _, repo := range append(named, beside...) {
			if !granted.Permits(repo) {
				return fail(77, appNotGranted)
			}
		}
		configDir, msg := prepareProviderCLI(dir, tool, path)
		if msg != "" {
			return fail(69, msg)
		}
		// Git children of gh use the helper that gh adds, which answers with this token.
		env = providerCLIEnvironment(env, tool, out.Repository, configDir, cliCredentialReply{Token: out.Token})
	} else {
		path = gitPath
	}
	if set == appDefault {
		_ = body.Close()
		_ = syscall.Exec(path, append([]string{path}, args...), env)
		return fail(69, appChildFailed)
	}
	cmd := exec.Command(path, args...)
	cmd.Env, cmd.Stdin, cmd.Stdout, cmd.Stderr = env, os.Stdin, os.Stdout, os.Stderr
	signals := make(chan os.Signal, 4)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer signal.Stop(signals)
	if cmd.Start() != nil {
		return fail(69, appChildFailed)
	}
	wait := make(chan error, 1)
	go func() { wait <- cmd.Wait() }()
	for {
		select {
		case sig := <-signals:
			_ = cmd.Process.Signal(sig)
		case err := <-wait:
			if err == nil {
				return 0
			}
			if exit, ok := err.(*exec.ExitError); ok {
				if status, ok := exit.Sys().(syscall.WaitStatus); ok && status.Signaled() {
					return 128 + int(status.Signal())
				}
				return exit.ExitCode()
			}
			return fail(69, appChildFailed)
		}
	}
}
