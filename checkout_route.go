package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	brokerconfig "github.com/deinspanjer/agent-credentials-broker/internal/config"
)

// Only normalized, public fields belong in the cache and refusal environment.
type routeTarget struct {
	URL            string                       `json:"url"`
	Route          string                       `json:"route"`
	Signing        bool                         `json:"signing"`
	CommitIdentity *brokerconfig.CommitIdentity `json:"commitIdentity,omitempty"`
	Overrides      []string                     `json:"overrides,omitempty"`
}
type routeRemote struct {
	Name    string        `json:"name"`
	Targets []routeTarget `json:"targets"`
}
type publicRead struct {
	Name        string  `json:"name"`
	Repo        string  `json:"repo"`
	Route       *string `json:"route"`
	PushRefused bool    `json:"pushRefused,omitempty"`
}
type routeResult struct {
	Kind           string        `json:"kind"`
	Reason         string        `json:"reason,omitempty"`
	Remotes        []routeRemote `json:"remotes,omitempty"`
	PublicReads    []publicRead  `json:"publicReads,omitempty"`
	Gist           bool          `json:"gistGitCredential,omitempty"`
	invalid        bool
	include, shell string
}

type destination struct {
	grant     *shellGrant
	repo, url string
}

func resolveDestination(raw string, grants []shellGrant) destination {
	if strings.HasPrefix(strings.ToLower(raw), "http://") {
		return destination{}
	}
	host, repo := providerRemote(raw)
	if repo == "" {
		return destination{}
	}
	owner, _, _ := strings.Cut(repo, "/")
	for i, g := range grants {
		if host == g.Host && brokerconfig.MatchesRepo(repo, owner, g.Repositories, true) {
			return destination{&grants[i], repo, "https://" + host + "/" + repo + ".git"}
		}
	}
	return destination{}
}

type configuredRemote struct {
	name           string
	urls, pushURLs []string
}

func (g routeGit) remotes() ([]configuredRemote, error) {
	raw, err := g.run("config", "--null", "--get-regexp", `^remote\..*\.(url|pushurl)$`)
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() == 1 {
			return nil, nil
		}
		return nil, err
	}
	var remotes []configuredRemote
	index := map[string]int{}
	for entry := range strings.SplitSeq(raw, "\x00") {
		key, value, ok := strings.Cut(entry, "\n")
		if !ok {
			continue
		}
		name, push := strings.CutSuffix(strings.TrimPrefix(key, "remote."), ".pushurl")
		if !push {
			name = strings.TrimSuffix(name, ".url")
		}
		i, found := index[name]
		if !found {
			i = len(remotes)
			index[name] = i
			remotes = append(remotes, configuredRemote{name: name})
		}
		list := &remotes[i].urls
		if push {
			list = &remotes[i].pushURLs
		}
		if value == "" {
			*list = nil
		} else {
			*list = append(*list, value)
		}
	}
	return remotes, nil
}

// Prefer direct grants. Ask Git for rewrites only for unresolved entries.
func (g routeGit) resolve(name string, urls []string, push bool, grants []shellGrant) ([]destination, []string, error) {
	targets := make([]destination, len(urls))
	var effective []string
	for i, raw := range urls {
		targets[i] = resolveDestination(raw, grants)
		if targets[i].grant != nil {
			continue
		}
		if effective == nil {
			args := []string{"remote", "get-url", "--all"}
			if push {
				args = append(args, "--push")
			}
			output, err := g.run(append(args, "--", name)...)
			if err != nil {
				return nil, nil, err
			}
			effective = strings.Split(output, "\n")
		}
		if len(effective) == len(urls) {
			targets[i] = resolveDestination(effective[i], grants)
		}
	}
	return targets, effective, nil
}

type grantedRemote struct {
	name        string
	fetch, push []destination
}
type upstream struct {
	name, repo   string
	implicitPush []string
}

func (g routeGit) selectRemotes(grants []shellGrant) ([]grantedRemote, []upstream, error) {
	configured, err := g.remotes()
	if err != nil {
		return nil, nil, err
	}
	var granted []grantedRemote
	var upstreams []upstream
	for _, r := range configured {
		if len(r.urls) == 0 {
			continue
		}
		fetch, read, err := g.resolve(r.name, r.urls, false, grants)
		if err != nil {
			return nil, nil, err
		}
		pushes := r.pushURLs
		if len(pushes) == 0 {
			pushes = r.urls
		}
		push, write, err := g.resolve(r.name, pushes, true, grants)
		if err != nil {
			return nil, nil, err
		}
		missing := func(d destination) bool { return d.grant == nil }
		if !slices.ContainsFunc(fetch, missing) && !slices.ContainsFunc(push, missing) {
			granted = append(granted, grantedRemote{r.name, fetch, push})
		} else if fetch[0].grant == nil {
			if host, repo := providerRemote(read[0]); host == "github.com" && repo != "" && !strings.HasPrefix(strings.ToLower(read[0]), "http://") {
				if len(r.pushURLs) > 0 {
					write = nil
				}
				upstreams = append(upstreams, upstream{r.name, repo, write})
			}
		}
	}
	return granted, upstreams, nil
}

type routeConfig struct{ strings.Builder }

var gitEscapes = strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`, "\t", `\t`, "\b", `\b`)

func (c *routeConfig) section(name string, sub ...string) {
	if len(sub) > 0 {
		name += ` "` + gitEscapes.Replace(sub[0]) + `"`
	}
	fmt.Fprintf(c, "[%s]\n", name)
}
func (c *routeConfig) set(key, value string) {
	fmt.Fprintf(c, "\t%s = \"%s\"\n", key, gitEscapes.Replace(value))
}

func (c *routeConfig) credential(url, helper string) {
	c.section("credential", url)
	c.set("useHttpPath", "true")
	c.set("helper", "")
	c.set("helper", helper)
}

func (g routeGit) generate(root, base, bin string, selected *routeExecutable) (routeResult, error) {
	grants, err := shellGrants(filepath.Join(root, "config.json"), os.Getenv("HOME"))
	if err != nil {
		return routeResult{Kind: "none", Reason: "cannot validate broker config.json", invalid: true}, nil
	}
	remotes, upstreams, err := g.selectRemotes(grants)
	if err != nil {
		return routeResult{}, err
	}
	if len(remotes) == 0 {
		return routeResult{Kind: "none", Reason: "no remote is granted"}, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if selected == nil || !gitSupportsProactiveAuth(ctx, selected.Path) {
		return routeResult{Kind: "unsupported-git"}, nil
	}

	result := routeResult{Kind: "routed"}
	first := remotes[0].fetch[0].grant
	forks := map[string]string{}
	var unique []destination
	seen := map[string]bool{}
	for _, r := range remotes {
		summary := routeRemote{Name: r.name}
		for _, d := range slices.Concat(r.fetch, r.push) {
			grant := d.grant
			if grant.PublicKey != first.PublicKey {
				result.Kind = "refused"
			}
			if grant.Host == "github.com" {
				forks[grant.Route] = d.repo
			}
			if !seen[d.url] {
				unique = append(unique, d)
				seen[d.url] = true
			}
			result.Gist = result.Gist || grant.GistGitCredential
			if !slices.ContainsFunc(summary.Targets, func(t routeTarget) bool { return t.URL == d.url }) {
				summary.Targets = append(summary.Targets, routeTarget{d.url, grant.Route, grant.PublicKey != "" && grant.Commit == nil, grant.Commit, grant.Overrides})
			}
		}
		result.Remotes = append(result.Remotes, summary)
	}
	refused := result.Kind == "refused"
	alias := "agent-credentials-broker-route:" + filepath.Base(base) + ".gitconfig:"
	exe := filepath.Join(bin, "agent-credentials-broker")
	var c routeConfig
	for _, r := range remotes {
		c.section("remote", r.name)
		for _, list := range []struct {
			key     string
			targets []destination
		}{{"url", r.fetch}, {"pushurl", r.push}} {
			c.set(list.key, "")
			if refused {
				c.set(list.key, "agent-credentials-broker-refused::"+r.name)
				continue
			}
			for _, d := range list.targets {
				c.set(list.key, alias+d.url)
			}
		}
	}
	key := first.PublicKey
	if refused {
		key = filepath.Join(filepath.Dir(base), "refused.pub")
		result.Gist = false
		result.Reason = "different signers: " + refusalDetails(result.Remotes)
	} else {
		for _, d := range unique {
			c.section("url", d.url)
			c.set("insteadOf", alias+d.url)
			helper := gitHelperCommand(exe)
			if d.grant.Commit != nil {
				helper += " --github-app " + quoteGitHelperArg(strings.TrimPrefix(d.grant.Route, "githubApps.")) + " default"
			}
			for _, url := range []string{d.url, strings.TrimSuffix(d.url, ".git")} {
				c.section("http", url)
				c.set("proactiveAuth", "basic")
				c.credential(url, helper)
			}
		}
	}
	if !refused && first.Commit != nil {
		c.section("commit")
		c.set("gpgSign", "false")
		c.section("tag")
		c.set("gpgSign", "false")
		c.section("user")
		c.set("name", first.Commit.Name)
		c.set("email", first.Commit.Email)
	} else if key != "" {
		c.section("commit")
		c.set("gpgSign", "true")
		c.section("gpg")
		c.set("format", "ssh")
		c.section("gpg", "ssh")
		c.set("program", filepath.Join(bin, "broker-ssh-keygen"))
		c.section("user")
		c.set("signingKey", key)
	}
	result.include = c.String()
	if len(forks) > 0 && len(upstreams) > 0 {
		result.addPublicReads(base, alias, exe, upstreams, forks)
	}
	return result, nil
}

func credentialBearingPush(raw string) bool {
	scheme, rest, ok := strings.Cut(raw, "://")
	if !ok || strings.Contains(scheme, ":") {
		return strings.Contains(raw, "::")
	}
	authority, _, _ := strings.Cut(rest, "/")
	at := strings.LastIndexByte(authority, '@')
	return strings.ContainsAny(rest, "?#") || at >= 0 && (!strings.EqualFold(scheme, "ssh") || strings.Contains(authority[:at], ":"))
}

// Only shell Git gets these settings. Provider CLI children use the base include.
func (r *routeResult) addPublicReads(base, alias, exe string, upstreams []upstream, forks map[string]string) {
	var c routeConfig
	c.section("include")
	c.set("path", base+".gitconfig")
	for i, u := range upstreams {
		read := publicRead{Name: u.name, Repo: u.repo}
		gated := "https://broker-public-read@github.com/" + u.repo + ".git"
		c.section("remote", u.name)
		c.set("url", "")
		if len(forks) == 1 && r.Kind == "routed" {
			for route := range forks {
				read.Route = &route
			}
			c.set("url", alias+gated)
		} else {
			c.set("url", "agent-credentials-broker-refused::public-read/ambiguous")
		}
		// Preserve implicit pushes without applying the user's rewrites twice.
		if slices.ContainsFunc(u.implicitPush, credentialBearingPush) {
			read.PushRefused = true
			c.set("pushurl", "agent-credentials-broker-refused::public-read/credentialed-push")
		} else {
			pushAlias := func(j int) string { return fmt.Sprintf("%spush:%d:%d:", alias, i+1, j) }
			for j := range u.implicitPush {
				c.set("pushurl", pushAlias(j))
			}
			for j, url := range u.implicitPush {
				c.section("url", url)
				c.set("insteadOf", pushAlias(j))
			}
		}
		r.PublicReads = append(r.PublicReads, read)
		if read.Route == nil {
			continue
		}
		c.section("url", gated)
		c.set("insteadOf", alias+gated)
		c.section("http", gated)
		c.set("proactiveAuth", "basic")
		c.set("extraHeader", "")
		c.set("extraHeader", "Authorization:")
		c.set("extraHeader", "Cookie:")
		c.set("cookieFile", "/dev/null")
		c.set("saveCookies", "false")
		c.set("followRedirects", "false")
		route := *read.Route
		command := quoteGitHelperArg(exe) + " credential --public-read " + quoteGitHelperArg(route) + " " + quoteGitHelperArg(forks[route]) + " " + quoteGitHelperArg(u.repo)
		c.credential(gated, `!f() { `+command+` "$@" || echo quit=true; }; f`)
	}
	r.shell = c.String()
}
