package main

import (
	"bytes"
	"context"
	"net/url"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
)

const (
	gitAuthRefused       = "agent-credentials-broker: cannot isolate Git authentication."
	gitExecutableRefused = "agent-credentials-broker: cannot select supported Git. Put Git 2.46 or newer on PATH and start a new shell."
)

func withoutEnv(env []string, names ...string) []string {
	return slices.DeleteFunc(slices.Clone(env), func(line string) bool {
		key, _, _ := strings.Cut(line, "=")
		return slices.Contains(names, key)
	})
}

// Replace only the broker's shell-specific include. CLI Git children use the
// same granted remotes, but authenticate as the enclosing provider command.
func providerGitEnv() []string {
	env := os.Environ()
	shell := os.Getenv("AGENT_CREDENTIALS_BROKER_SHELL_INCLUDE")
	base, ok := strings.CutSuffix(shell, ".shell.gitconfig")
	if !ok {
		return env
	}
	for i, line := range env {
		key, value, _ := strings.Cut(line, "=")
		index, ok := strings.CutPrefix(key, "GIT_CONFIG_VALUE_")
		if ok && value == shell && strings.HasPrefix(os.Getenv("GIT_CONFIG_KEY_"+index), "includeIf.gitdir:") {
			env[i] = key + "=" + base + ".gitconfig"
		}
	}
	return withoutEnv(env, "AGENT_CREDENTIALS_BROKER_SHELL_INCLUDE")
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
	path := strings.TrimPrefix(u.EscapedPath(), "/")
	if strings.Contains(path, "%") {
		return "", "" // No ordinary remote percent-encodes its repository path.
	}
	return host, repositoryPath(host, path)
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
