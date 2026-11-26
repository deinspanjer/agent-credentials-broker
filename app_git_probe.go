package main

import (
	"context"
	"errors"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

type appGitProbe struct {
	ctx         context.Context
	path        string
	env, prefix []string
}

func (g appGitProbe) run(args ...string) (string, error) {
	return readGit(g.ctx, g.path, g.env, g.prefix, args...)
}

// This is a snapshot of the original invocation, not the subcommand's
// behavior after it starts. No probe runs the requested subcommand.
func checkedAppGitEnv(ctx context.Context, path string, env, args, repositories []string) ([]string, bool) {
	prefix, command := splitGitArgs(args)
	if command == nil {
		return nil, false
	}
	g := appGitProbe{ctx, path, env, prefix}
	config, err := g.run("config", "--null", "--list")
	if err != nil || config != "" && !strings.HasSuffix(config, "\x00") {
		return nil, false
	}
	env, ok := appHTTPSettings(env, config)
	if !ok {
		return nil, false
	}
	var rewrites, destinations []string
	hasRemoteConfig := false
	for entry := range strings.SplitSeq(strings.TrimSuffix(config, "\x00"), "\x00") {
		if entry == "" {
			continue
		}
		key, value, _ := strings.Cut(entry, "\n")
		if !probeField(key) || !strings.Contains(key, ".") {
			return nil, false
		}
		switch {
		case strings.HasPrefix(key, "url.") && (strings.HasSuffix(key, ".insteadof") || strings.HasSuffix(key, ".pushinsteadof")):
			rewrites = append(rewrites, key, value)
		case strings.HasPrefix(key, "remote.") && (strings.HasSuffix(key, ".url") || strings.HasSuffix(key, ".pushurl")):
			hasRemoteConfig = true
		case key == "remote.pushdefault",
			strings.HasPrefix(key, "branch.") && (strings.HasSuffix(key, ".remote") || strings.HasSuffix(key, ".pushremote")):
			if value != "" && !slices.Contains(destinations, value) {
				destinations = append(destinations, value)
			}
		}
	}
	dirs, ok := g.remoteDirs()
	if !ok || len(dirs) == 0 && hasRemoteConfig {
		return nil, false
	}
	var names []string
	if len(dirs) != 0 {
		names, ok = g.remoteNames(dirs)
		if !ok || !g.checkRemotes(names, repositories) || !g.checkFetchDefault(repositories) {
			return nil, false
		}
	}
	candidates := map[string]bool{} // Value is true for the stricter argument rule.
	addRewriteCandidate := func(raw string, fromArg bool) {
		for i := 1; i < len(rewrites); i += 2 {
			if strings.HasPrefix(raw, rewrites[i]) {
				candidates[raw] = candidates[raw] || fromArg
				return
			}
		}
	}
	for _, destination := range destinations {
		// Git selects a named remote before treating the name as a URL.
		if slices.Contains(names, destination) {
			continue
		}
		if !safeAppURL(destination, repositories) {
			return nil, false
		}
		addRewriteCandidate(destination, false)
	}
	checkArgument := func(raw string) bool {
		if _, isHTTP := appHTTPURL(raw); isHTTP && !safeAppURL(raw, nil) {
			return false
		}
		addRewriteCandidate(raw, true)
		return true
	}
	for _, arg := range args {
		if !checkArgument(arg) {
			return nil, false
		}
		// An attached option value is an additional candidate. A positional
		// shortcut can contain '=' and match a rewrite only in its full form.
		if key, value, ok := strings.Cut(arg, "="); ok && !strings.Contains(key, "://") && !checkArgument(value) {
			return nil, false
		}
	}
	if len(candidates) != 0 && !g.checkRewrites(candidates, rewrites, repositories) {
		return nil, false
	}
	if configHasAppPassword(config) {
		return nil, false
	}
	return env, true
}

func (g appGitProbe) remoteDirs() ([]string, bool) {
	out, err := g.run("rev-parse", "--path-format=absolute", "--absolute-git-dir", "--git-path", "remotes", "--git-path", "branches")
	if err != nil {
		var exit *exec.ExitError
		// This specific discovery result permits commands such as clone
		// outside a repository. A bad explicit repository path does not.
		return nil, out == "" && errors.As(err, &exit) && exit.ExitCode() == 128 &&
			string(exit.Stderr) == "fatal: not a git repository (or any of the parent directories): .git\n"
	}
	paths, ok := probeLines(out)
	if !ok || len(paths) != 3 {
		return nil, false
	}
	for _, path := range paths {
		if !filepath.IsAbs(path) {
			return nil, false
		}
	}
	return paths[1:], true
}

func (g appGitProbe) remoteNames(dirs []string) ([]string, bool) {
	out, err := g.run("remote")
	names, ok := probeLines(out)
	if err != nil || !ok {
		return nil, false
	}
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return nil, false
		}
		// Git resolves these by name but does not list them in git remote.
		for _, entry := range entries {
			if !entry.IsDir() && !slices.Contains(names, entry.Name()) {
				names = append(names, entry.Name())
			}
		}
	}
	return names, true
}

func (g appGitProbe) checkRemotes(names, repositories []string) bool {
	for _, name := range names {
		if !probeField(name) {
			return false
		}
		for _, direction := range [][]string{{}, {"--push"}} {
			out, err := g.run(append([]string{"remote", "get-url", "--all"}, append(direction, "--", name)...)...)
			urls, ok := probeLines(out)
			if err != nil || !ok || len(urls) == 0 {
				return false
			}
			for _, raw := range urls {
				if !safeAppURL(raw, repositories) {
					return false
				}
			}
		}
	}
	return true
}

func (g appGitProbe) checkFetchDefault(repositories []string) bool {
	out, err := g.run("ls-remote", "--get-url")
	if err != nil {
		var exit *exec.ExitError
		return out == "" && errors.As(err, &exit) && exit.ExitCode() == 128 &&
			string(exit.Stderr) == "fatal: No remote configured to list refs from.\n"
	}
	urls, ok := probeLines(out)
	return ok && len(urls) == 1 && safeAppURL(urls[0], repositories)
}

func (g appGitProbe) checkRewrites(candidates map[string]bool, rewrites, repositories []string) bool {
	// Replay only the already effective rewrite entries. Adding synthetic
	// remotes to the real context could activate includeIf.hasconfig rules.
	dir, err := os.MkdirTemp("", "broker-app-git-")
	if err != nil {
		return false
	}
	defer os.RemoveAll(dir)
	g.env = []string{"PATH=/usr/bin:/bin", "HOME=" + dir, "GIT_CONFIG_SYSTEM=/dev/null", "GIT_CONFIG_GLOBAL=/dev/null"}
	g.prefix = nil
	if _, err := g.run("init", "--quiet", "--bare", "--template=", dir); err != nil {
		return false
	}
	g.prefix = []string{"--git-dir=" + dir}
	// remote -v reports both directions of a single-URL, command-scope
	// remote. remote get-url does not accept a command-scope-only name.
	const base = "broker-probe-"
	settings := slices.Clone(rewrites)
	fromArgs := make([]bool, 0, len(candidates))
	for candidate, fromArg := range candidates {
		i := len(fromArgs)
		fromArgs = append(fromArgs, fromArg)
		settings = append(settings, "remote."+base+strconv.Itoa(i)+".url", candidate)
	}
	var ok bool
	if g.env, ok = setGitEnv(g.env, settings...); !ok {
		return false
	}
	out, err := g.run("remote", "-v")
	lines, ok := probeLines(out)
	if err != nil || !ok {
		return false
	}
	seen := make([]uint8, len(candidates))
	for _, line := range lines {
		name, raw, ok := strings.Cut(line, "\t")
		if !ok {
			return false
		}
		suffix, found := strings.CutPrefix(name, base)
		i, err := strconv.Atoi(suffix)
		if !found || err != nil || i < 0 || i >= len(seen) {
			return false
		}
		var direction uint8
		if raw, ok = strings.CutSuffix(raw, " (fetch)"); ok {
			direction = 1
		} else if raw, ok = strings.CutSuffix(raw, " (push)"); ok {
			direction = 2
		}
		grants := repositories
		if fromArgs[i] {
			grants = nil
		}
		if direction == 0 || seen[i]&direction != 0 || !safeAppURL(raw, grants) {
			return false
		}
		seen[i] |= direction
	}
	return !slices.ContainsFunc(seen, func(directions uint8) bool { return directions != 3 })
}

func configHasAppPassword(config string) bool {
	for entry := range strings.SplitSeq(config, "\x00") {
		key, value, _ := strings.Cut(entry, "\n")
		if containsAppPassword(key) || containsAppPassword(value) {
			return true
		}
		// The last dot separates the variable name from the subsection.
		// Strip it so a URL in a subsection need not have a path.
		if at := strings.LastIndexByte(key, '.'); at >= 0 && containsAppPassword(key[:at]) {
			return true
		}
	}
	return false
}

var httpScheme = regexp.MustCompile(`(?i)https?://`)

func containsAppPassword(text string) bool {
	for _, span := range httpScheme.FindAllStringIndex(text, -1) {
		end := len(text)
		if at := strings.IndexFunc(text[span[1]:], func(r rune) bool {
			return unicode.IsSpace(r) || strings.ContainsRune(`/ ?#<>"`, r)
		}); at >= 0 {
			end = span[1] + at
		}
		raw := strings.TrimRight(text[span[0]:end], `')]};,`)
		u, err := url.Parse(raw)
		if err == nil && isAppGitHost(u.Hostname()) {
			if _, password := u.User.Password(); password {
				return true
			}
		}
	}
	return false
}

func isAppGitHost(host string) bool {
	return strings.EqualFold(strings.TrimSuffix(host, "."), "github.com")
}

func probeLines(raw string) ([]string, bool) {
	if raw == "" {
		return nil, true
	}
	body, ok := strings.CutSuffix(raw, "\n")
	lines := strings.Split(body, "\n")
	return lines, ok && !slices.ContainsFunc(lines, func(line string) bool {
		return !utf8.ValidString(line) || line == "" || strings.ContainsAny(line, "\r\x00")
	})
}

func probeField(raw string) bool {
	return raw != "" && utf8.ValidString(raw) && !strings.ContainsFunc(raw, unicode.IsControl)
}

func appHTTPURL(raw string) (string, bool) {
	// Git also accepts the explicit built-in HTTP helper form, http::URL.
	for _, helper := range []string{"http::", "https::"} {
		raw = strings.TrimPrefix(raw, helper)
	}
	scheme, _, ok := strings.Cut(raw, "://")
	return raw, ok && (strings.EqualFold(scheme, "http") || strings.EqualFold(scheme, "https"))
}

// A nil grant list means this came from argv. Refuse any HTTP password there.
func safeAppURL(raw string, grants []string) bool {
	if !probeField(raw) {
		return false
	}
	raw, isHTTP := appHTTPURL(raw)
	if !isHTTP {
		return true // Local paths, SCP syntax, and non-HTTP transports.
	}
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" {
		return false
	}
	if _, password := u.User.Password(); !password {
		return true
	}
	if grants == nil {
		return false
	}
	if !isAppGitHost(u.Hostname()) {
		return true
	}
	host, repo := providerRemote(raw)
	return host == "github.com" && repo != "" && !slices.ContainsFunc(grants, func(grant string) bool {
		return strings.EqualFold(grant, repo)
	})
}
