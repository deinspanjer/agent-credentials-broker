package main

import (
	"bytes"
	"context"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

const (
	gitAuthRefused       = "agent-credentials-broker: cannot isolate Git authentication."
	gitExecutableRefused = "agent-credentials-broker: cannot select supported Git. Put Git 2.54 or newer on PATH and start a new shell."
)

// Find the boundary only; Git interprets the unchanged prefix. A nil command
// means we cannot tell which repository or configuration Git will use.
func splitGitArgs(args []string) (prefix, command []string) {
	i := 0
	for i < len(args) {
		a := args[i]
		switch {
		case a == "-C" || a == "-c" || a == "--git-dir" || a == "--work-tree" || a == "--namespace" || a == "--config-env":
			if i+1 >= len(args) {
				return nil, nil
			}
			if a == "--config-env" && !probeConfigEnv(args[i+1]) {
				return nil, nil
			}
			i += 2
		case strings.HasPrefix(a, "--config-env="):
			if !probeConfigEnv(strings.TrimPrefix(a, "--config-env=")) {
				return nil, nil
			}
			i++
		case strings.HasPrefix(a, "--git-dir=") || strings.HasPrefix(a, "--work-tree=") ||
			strings.HasPrefix(a, "--namespace=") || strings.HasPrefix(a, "--exec-path=") ||
			strings.HasPrefix(a, "--attr-source=") ||
			slices.Contains([]string{"--bare", "--no-pager", "-P", "--paginate", "-p", "--no-optional-locks", "--literal-pathspecs",
				"--glob-pathspecs", "--noglob-pathspecs", "--icase-pathspecs", "--no-replace-objects", "--no-lazy-fetch", "--no-advice"}, a):
			i++
		case a == "" || strings.HasPrefix(a, "-"):
			return nil, nil
		default:
			return args[:i], args[i:]
		}
	}
	return nil, nil
}

func probeConfigEnv(option string) bool {
	_, key, ok := strings.Cut(option, "=")
	return ok && key != "" && !gitProbeEnvKey(key)
}

func gitProbeEnvKey(key string) bool {
	return strings.HasPrefix(key, "GIT_TRACE") || key == "GIT_PAGER" || key == "LC_ALL"
}

func withoutEnv(env []string, names ...string) []string {
	return slices.DeleteFunc(slices.Clone(env), func(line string) bool {
		key, _, _ := strings.Cut(line, "=")
		return slices.Contains(names, key)
	})
}

func readGit(ctx context.Context, path string, env, prefix []string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, path, append(slices.Clone(prefix), args...)...)
	cmd.Env = slices.DeleteFunc(slices.Clone(env), func(line string) bool {
		key, _, _ := strings.Cut(line, "=")
		return gitProbeEnvKey(key)
	})
	cmd.Env = append(cmd.Env, "LC_ALL=C", "GIT_PAGER=cat")
	raw, err := cmd.Output()
	return string(raw), err
}

func gitSupportsProactiveAuth(ctx context.Context, path string) bool {
	probe := exec.CommandContext(ctx, path, "help", "--config")
	probe.Env = []string{"PATH=/usr/bin:/bin"}
	keys, err := probe.Output()
	return err == nil && bytes.Contains(keys, []byte("\nhttp.proactiveAuth\n"))
}

func setGitEnv(env []string, settings ...string) ([]string, bool) {
	count := 0
	for _, line := range env {
		if value, ok := strings.CutPrefix(line, "GIT_CONFIG_COUNT="); ok {
			n, err := strconv.Atoi(value)
			if err != nil || n < 0 || n > 8192 {
				return nil, false
			}
			count = n
		}
	}
	env = withoutEnv(env, "GIT_CONFIG_COUNT")
	for i := 0; i < len(settings); i += 2 {
		n := strconv.Itoa(count)
		env = append(env, "GIT_CONFIG_KEY_"+n+"="+settings[i], "GIT_CONFIG_VALUE_"+n+"="+settings[i+1])
		count++
	}
	return append(env, "GIT_CONFIG_COUNT="+strconv.Itoa(count)), true
}

func urlHasUserInfo(raw string) bool {
	u, err := url.Parse(raw)
	if err == nil {
		return (strings.EqualFold(u.Scheme, "https") || strings.EqualFold(u.Scheme, "http")) && u.User != nil
	}
	// A URL rejected by Go can still be accepted by Git/Curl.
	scheme, rest, ok := strings.Cut(raw, "://")
	host, _, _ := strings.Cut(rest, "/")
	return ok && strings.Contains(host, "@") && (strings.EqualFold(scheme, "https") || strings.EqualFold(scheme, "http"))
}

func providerRemote(raw string) (host, repo string) {
	if len(raw) >= 4 && strings.EqualFold(raw[:4], "git@") && !strings.Contains(raw, "://") {
		host, repo, ok := strings.Cut(raw[4:], ":")
		if !ok {
			return "", ""
		}
		raw = "ssh://git@" + host + "/" + repo
	}
	if urlHasUserInfo(raw) {
		scheme, rest, _ := strings.Cut(raw, "://")
		authority, rest, _ := strings.Cut(rest, "/")
		raw = scheme + "://" + authority[strings.LastIndexByte(authority, '@')+1:] + "/" + rest
	}
	u, err := url.Parse(raw)
	if err != nil || u.ForceQuery || u.RawQuery != "" || u.Fragment != "" {
		return "", ""
	}
	host = strings.ToLower(u.Hostname())
	switch strings.ToLower(u.Scheme) {
	case "https", "http":
		if p := u.Port(); p != "" && (u.Scheme == "https" && p != "443" || u.Scheme == "http" && p != "80") {
			return "", ""
		}
	case "ssh":
		if u.User == nil || !strings.EqualFold(u.User.Username(), "git") || u.Port() != "" && u.Port() != "22" {
			return "", ""
		}
	default:
		return "", ""
	}
	if host == "ssh.bitbucket.org" && u.Scheme == "ssh" {
		host = "bitbucket.org"
	}
	return host, escapedRepositoryPath(host, strings.TrimPrefix(u.EscapedPath(), "/"))
}

func githubCLITarget(raw string) string {
	if host, repo := providerRemote(raw); host == "github.com" {
		return repo
	}
	if host, rest, ok := strings.Cut(raw, "/"); ok && strings.EqualFold(host, "github.com") {
		raw = rest
	}
	return repositoryPath("github.com", raw)
}

func appHTTPEnv(ctx context.Context, path string, env, prefix []string) []string {
	raw, _ := readGit(ctx, path, env, prefix, "config", "--null", "--list")
	if next, ok := appHTTPSettings(env, raw); ok {
		return next
	}
	return env
}

func appHTTPSettings(env []string, raw string) ([]string, bool) {
	var settings []string
	seen := map[string]bool{}
	for entry := range strings.SplitSeq(raw, "\x00") {
		key, _, _ := strings.Cut(entry, "\n")
		last := strings.LastIndexByte(key, '.')
		if !strings.HasPrefix(key, "http.") || last < len("http.") || seen[key] {
			continue
		}
		scope, err := url.Parse(key[len("http."):last])
		if err != nil || !strings.EqualFold(scope.Hostname(), "github.com") {
			continue
		}
		seen[key] = true
		switch key[last+1:] {
		case "extraheader":
			settings = append(settings, key, "")
		case "proactiveauth":
			settings = append(settings, key, "basic")
		case "followredirects", "emptyauth":
			settings = append(settings, key, "false")
		}
	}
	return setGitEnv(env, settings...)
}

func gitHelperCommand(exe string, args ...string) string {
	command := "!" + quoteGitHelperArg(exe) + " credential"
	for _, arg := range args {
		command += " " + quoteGitHelperArg(arg)
	}
	return command
}

func quoteGitHelperArg(arg string) string {
	return "'" + strings.ReplaceAll(arg, "'", "'\\''") + "'"
}

func ghGitEnvironment(env []string, git, helper string) ([]string, bool) {
	exe, err := os.Executable()
	if err != nil {
		return nil, false
	}
	dir := filepath.Dir(exe)
	for {
		shim := filepath.Join(dir, "gh-git", "git")
		if info, err := os.Stat(shim); err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0111 != 0 {
			dir = filepath.Dir(shim)
			break
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return nil, false
		}
		dir = parent
	}
	const target = "AGENT_CREDENTIALS_BROKER_GH_GIT"
	const helperKey = "AGENT_CREDENTIALS_BROKER_GIT_HELPER"
	return append(withoutEnv(env, "PATH", target, helperKey), target+"="+git, helperKey+"="+helper,
		"PATH="+dir+":"+os.Getenv("PATH")), true
}
