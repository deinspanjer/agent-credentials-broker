package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"
)

const cliAuthRefused = "agent-credentials-broker: this auth command is not available through the broker."
const cliAmbiguous = "agent-credentials-broker: several repositories are routed on this host; add --repo."
const cliConfigUnavailable = "agent-credentials-broker: could not prepare isolated CLI configuration."
const cliInvalidResponse = "agent-credentials-broker: invalid CLI credential response."

type cliArgs struct {
	repo, workspace       string
	namedRepo, namedSpace bool
	authError             string
}

// Read only the target flags and the root command, never anything after --.
// The original argument vector always goes to the real CLI unchanged.
func parseCLIArgs(tool string, args []string) cliArgs {
	var out cliArgs
	var command, subcommand string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			break
		}
		key, value, hasValue := strings.Cut(arg, "=")
		if tool == "gh" && strings.HasPrefix(arg, "-R") && arg != "-R" {
			key, value, hasValue = "--repo", strings.TrimPrefix(arg[2:], "="), true
		} else if tool == "gh" && arg == "-R" {
			key = "--repo"
		}
		switch {
		case key == "--repo", tool == "bkt" && key == "--workspace":
			if !hasValue && i+1 < len(args) {
				i++
				value = args[i]
			}
			if key == "--repo" {
				out.repo, out.namedRepo = value, true
			} else {
				out.workspace, out.namedSpace = value, true
			}
		case command == "" && strings.HasPrefix(arg, "-") && !hasValue && i+1 < len(args) &&
			!slices.Contains([]string{"-h", "--help", "-v", "--version", "--json", "--yaml"}, arg):
			i++ // A global flag before the command, such as bkt --context NAME, takes the next word.
		case !strings.HasPrefix(arg, "-"):
			if command == "" {
				command = arg
			} else if subcommand == "" {
				subcommand = arg
			}
		}
	}
	if command == "auth" && subcommand != "status" {
		out.authError = cliAuthRefused
	}
	return out
}

// Match the plugin's working tree and explicit Git-directory handling. This
// subprocess only reads local Git metadata and receives no provider credential.
func cliCommonDir() string {
	args := []string{"rev-parse", "--path-format=absolute"}
	env := []string{"PATH=/usr/bin:/bin"}
	gitOverride := false
	for _, key := range []string{"HOME", "XDG_CONFIG_HOME", "GIT_CONFIG_GLOBAL", "GIT_CONFIG_SYSTEM", "GIT_CONFIG_NOSYSTEM",
		"GIT_DIR", "GIT_WORK_TREE", "GIT_COMMON_DIR"} {
		if value, ok := os.LookupEnv(key); ok {
			env = append(env, key+"="+value)
			gitOverride = gitOverride || key == "GIT_DIR" || key == "GIT_WORK_TREE" || key == "GIT_COMMON_DIR"
		}
	}
	probe, prefix := "--is-inside-work-tree", "true\n"
	if gitOverride {
		probe, prefix = "--is-bare-repository", "false\n"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/usr/bin/git", append(args, probe, "--git-common-dir")...)
	cmd.Env = env
	raw, err := cmd.Output()
	path, valid := strings.CutPrefix(strings.TrimSuffix(string(raw), "\n"), prefix)
	if err != nil || !valid || !filepath.IsAbs(path) {
		return ""
	}
	common, _ := filepath.EvalSymlinks(path)
	return common
}

type cliRoute struct {
	Version int
	Kind    string
	Remotes []struct {
		Targets []struct{ URL, Route string }
	}
}

func (r cliRoute) appForRepo(repo string) string {
	for _, remote := range r.Remotes {
		for _, target := range remote.Targets {
			host, targetRepo := providerRemote(target.URL)
			if name, ok := strings.CutPrefix(target.Route, "githubApps."); ok &&
				host == "github.com" && strings.EqualFold(targetRepo, repo) {
				return name
			}
		}
	}
	return ""
}

func readCLIRoute(dir, common string) (cliRoute, bool) {
	var route cliRoute
	if common == "" {
		return route, false
	}
	base := filepath.Join(dir, "routes", "default", fmt.Sprintf("%x", sha256.Sum256([]byte(common))))
	if _, err := os.Lstat(base + ".exclude"); !os.IsNotExist(err) {
		return route, false
	}
	if info, err := os.Stat(base + ".gitconfig"); err != nil || !info.Mode().IsRegular() {
		return route, false
	}
	f, err := os.Open(base + ".json")
	if err != nil {
		return route, false
	}
	defer f.Close()
	d := json.NewDecoder(io.LimitReader(f, 4<<20))
	ok := d.Decode(&route) == nil && d.Decode(new(any)) == io.EOF && route.Version == 2 && route.Kind == "routed"
	return route, ok
}

func cliTarget(tool, host string, args cliArgs, route cliRoute, ghRepo string) (string, int) {
	picks := map[string]string{}
	for _, remote := range route.Remotes {
		for _, target := range remote.Targets {
			if targetHost, repo := providerRemote(target.URL); targetHost == host && repo != "" {
				picks[strings.ToLower(repo)] = repo
			}
		}
	}
	if tool == "gh" {
		if args.namedRepo {
			ghRepo = args.repo
		}
		if args.namedRepo || ghRepo != "" {
			ghRepo = githubCLITarget(ghRepo)
			if ghRepo != "" {
				return ghRepo, 0
			}
			return "", 77
		}
	} else if args.namedRepo || args.namedSpace {
		if args.namedRepo != args.namedSpace {
			// A partial Bitbucket target is sufficient if the omitted
			// part is the same across the routed repositories.
			parts := map[string]string{}
			for _, repo := range picks {
				workspace, slug, _ := strings.Cut(repo, "/")
				part := slug
				if args.namedRepo {
					part = workspace
				}
				parts[strings.ToLower(part)] = part
			}
			if len(parts) > 1 {
				return "", 64
			}
			for _, part := range parts {
				if args.namedRepo {
					args.workspace = part
				} else {
					args.repo = part
				}
			}
		}
		if target := repositoryPath(host, args.workspace+"/"+args.repo); target != "" {
			return target, 0
		}
		return "", 77
	}
	if len(picks) > 1 {
		return "", 64
	}
	for _, repo := range picks {
		if tool == "bkt" && bbRepo.MatchString(repo) || tool == "gh" && validTarget(repo) {
			return repo, 0
		}
	}
	return "", 77
}

func requestProviderCredential(dir string, r cliCredentialRequest) cliCredentialReply {
	unavailable := cliCredentialReply{Code: 69, Error: brokerNotRunning}
	client, err := socketClient(dir)
	if err != nil {
		return unavailable
	}
	body, _ := json.Marshal(r)
	resp, err := client.Post("http://broker/cli-credential", "application/json", bytes.NewReader(body))
	if err != nil {
		return unavailable
	}
	defer resp.Body.Close()
	d := json.NewDecoder(io.LimitReader(resp.Body, 2<<20))
	var result cliCredentialReply
	if resp.StatusCode != 200 || d.Decode(&result) != nil || d.Decode(new(any)) != io.EOF {
		return cliCredentialReply{Code: 69, Error: cliInvalidResponse}
	}
	return result
}

func cliError(tool string, result cliCredentialReply) (int, string) {
	switch result.Code {
	case 75:
		if validIsleID(result.Isle) && (result.Operation == tool || tool == "gh" && result.Operation == "github-app") {
			return 75, operationError(reply{Code: 75, Isle: result.Isle})
		}
	case 77:
		if result.Error == appTooBroad || result.Error == appNotGranted {
			return 77, result.Error
		}
		switch result.Error {
		case cliCredentialUpstream:
			if tool == "gh" {
				return 77, cliCredentialUpstream
			}
		case bitbucketEmailRequired:
			if tool == "bkt" {
				return 77, bitbucketEmailRequired
			}
		}
		return 77, gitCredentialNotGranted
	case 69:
		if appMintMessage(result.Error) {
			return 69, result.Error
		}
		if result.Error == brokerNotRunning {
			return 69, brokerNotRunning
		}
		if result.Error == ghNotFound && tool == "gh" || result.Error == bktNotFound && tool == "bkt" {
			return 69, result.Error
		}
	}
	return 69, cliInvalidResponse
}

func providerCLIEnv(tool, repo, configDir string, result cliCredentialReply) []string {
	return providerCLIEnvironment(os.Environ(), tool, repo, configDir, result)
}

func providerCLIEnvironment(inherited []string, tool, repo, configDir string, result cliCredentialReply) []string {
	env := make([]string, 0, len(inherited))
	for _, entry := range inherited {
		key, _, _ := strings.Cut(entry, "=")
		if strings.HasPrefix(key, "BKT_") {
			continue
		}
		switch key {
		case "GH_TOKEN", "GITHUB_TOKEN", "GH_ENTERPRISE_TOKEN", "GITHUB_ENTERPRISE_TOKEN",
			"GH_HOST", "GH_REPO", "GH_CONFIG_DIR", "GH_PROMPT_DISABLED", "GH_NO_UPDATE_NOTIFIER",
			"GH_NO_EXTENSION_UPDATE_NOTIFIER", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_CACHE_HOME",
			"GIT_CONFIG", "GIT_CONFIG_GLOBAL":
			continue
		}
		env = append(env, entry)
	}
	// A private global Git configuration keeps a user's HTTPS-to-SSH rewrite
	// from sending the CLI's clones and fetches to their own SSH key.
	env = append(env, "GIT_CONFIG_GLOBAL="+filepath.Join(configDir, "gitconfig"),
		"XDG_CONFIG_HOME="+configDir, "XDG_DATA_HOME="+configDir, "XDG_CACHE_HOME="+configDir)
	if tool == "gh" {
		return append(env, "GH_TOKEN="+result.Token, "GH_HOST=github.com", "GH_REPO="+repo,
			"GH_CONFIG_DIR="+configDir, "GH_PROMPT_DISABLED=1", "GH_NO_UPDATE_NOTIFIER=1", "GH_NO_EXTENSION_UPDATE_NOTIFIER=1")
	}
	workspace, slug, _ := strings.Cut(repo, "/")
	return append(env, "BKT_TOKEN="+result.Token, "BKT_USERNAME="+result.Account, "BKT_AUTH_METHOD=basic",
		"BKT_HOST=https://bitbucket.org", "BKT_WORKSPACE="+workspace, "BKT_REPO="+slug, "BKT_CONFIG_DIR="+configDir)
}

func prepareProviderCLI(dir, tool, path string) (string, string) {
	missing := ghNotFound
	if tool == "bkt" {
		missing = bktNotFound
	}
	if self, err := os.Executable(); err == nil {
		selfInfo, selfErr := os.Stat(self)
		toolInfo, toolErr := os.Stat(path)
		if selfErr == nil && toolErr == nil && os.SameFile(selfInfo, toolInfo) {
			return "", missing
		}
	}
	base := filepath.Join(dir, "cli")
	configDir := filepath.Join(base, tool)
	if privateDir(base) != nil || privateDir(configDir) != nil {
		return "", cliConfigUnavailable
	}
	return configDir, ""
}

func runProviderCLI(dir, tool string, argv []string, stderr io.Writer) int {
	fail := func(code int, msg string) int { fmt.Fprintln(stderr, msg); return code }
	// Git runs the helper in the target clone, not necessarily a routed
	// checkout. Its protocol target, not the CLI target, selects the grant.
	if tool == "gh" && len(argv) == 3 && argv[0] == "auth" && argv[1] == "git-credential" {
		switch argv[2] {
		case "get", "store", "erase":
			return runGitHelper(dir, argv[2])
		}
	}
	args := parseCLIArgs(tool, argv)
	if args.authError != "" {
		return fail(64, args.authError)
	}
	host, denied, missing := "github.com", cliCredentialUpstream, ghNotFound
	if tool == "bkt" {
		host, denied, missing = "bitbucket.org", gitCredentialNotGranted, bktNotFound
	}
	common := cliCommonDir()
	route, ok := readCLIRoute(dir, common)
	if !ok {
		return fail(77, denied)
	}
	repo, code := cliTarget(tool, host, args, route, os.Getenv("GH_REPO"))
	switch code {
	case 64:
		return fail(64, cliAmbiguous)
	case 77:
		return fail(77, denied)
	}
	request := cliCredentialRequest{Host: host, Repository: repo, Tool: tool}
	if tool == "gh" {
		request.App = route.appForRepo(repo)
	}
	result := requestProviderCredential(dir, request)
	if result.Code != 0 {
		return fail(cliError(tool, result))
	}
	if !filepath.IsAbs(result.Path) || result.Token == "" || result.Account == "" ||
		strings.ContainsAny(result.Token+result.Account, "\x00\r\n") {
		return fail(69, cliInvalidResponse)
	}
	configDir, msg := prepareProviderCLI(dir, tool, result.Path)
	if msg != "" {
		return fail(69, msg)
	}
	env := providerCLIEnv(tool, repo, configDir, result)
	exe, err := os.Executable()
	if err != nil {
		return fail(69, cliConfigUnavailable)
	}
	// macOS may report the gh or bkt launch link. Git must invoke the
	// broker's credential entry point, not enter the provider wrapper again.
	exe, err = filepath.EvalSymlinks(exe)
	if err != nil {
		return fail(69, cliConfigUnavailable)
	}
	helper := gitHelperCommand(exe)
	base := filepath.Join(dir, "routes", "default", fmt.Sprintf("%x", sha256.Sum256([]byte(common)))) + ".gitconfig"
	literal := strings.NewReplacer("*", "\\*", "?", "\\?", "[", "\\[", "\\", "\\\\").Replace(common)
	env, ok = setGitEnv(env, "includeIf.gitdir:"+literal+".path", base,
		"includeIf.gitdir:"+literal+"/worktrees/*.path", base)
	if ok && tool == "bkt" {
		// bkt adds no helper of its own. Reset after the route include so a
		// clone, a new remote, and a routed fetch have the same helper. gh's
		// Git children use the helper that gh adds, with the selected token.
		env, ok = setGitEnv(env, "credential.helper", "", "credential.helper", helper, "credential.useHttpPath", "true")
	}
	if !ok {
		return fail(64, gitAuthRefused)
	}
	// Exec preserves stdin, stdout, signals, cwd, and the provider's exit code.
	_ = syscall.Exec(result.Path, append([]string{result.Path}, argv...), env)
	return fail(69, missing)
}
