package main

import (
	"net/url"
	"slices"
	"strings"

	brokerconfig "github.com/deinspanjer/agent-credentials-broker/internal/config"
)

// cliCommand records how one gh or bkt command names a repository other than
// with --repo. The tables follow gh 2.106 and bkt 0.41. A value flag missing
// from a table reads as a boolean, so its value counts as a positional word:
// the slot then holds that value, which must resolve to a granted
// repository, or the command exceeds max and is refused.
type cliCommand struct {
	values string // flags that take a value, space-separated
	slot   string // what positional index names: "repo" for gh OWNER/REPO forms, "slug" for a bkt slug, "full" for a bkt WORKSPACE/REPO, "path" for an API endpoint
	index  int
	adds   bool   // the slot names a repository that the command uses beside the base repository
	extra  string // flags whose value names a repository that the command uses beside the base repository
	max    int    // positional words the command accepts, counting none after "--" when git is set
	git    bool   // words after "--" that follow the slot are Git arguments
	local  string // a flag, or a slot value, that makes the slot a local path
}

var ghCommands = map[string]cliCommand{
	"repo view":         {values: "-b --branch -q --jq --json -t --template", slot: "repo", max: 1},
	"repo clone":        {values: "-u --upstream-remote-name", slot: "repo", max: 2, git: true},
	"repo fork":         {values: "--fork-name --org --remote-name", slot: "repo", max: 1, git: true},
	"repo create":       {values: "-d --description -g --gitignore -h --homepage -l --license -r --remote -s --source -t --team -p --template", slot: "repo", extra: "-p --template", max: 1},
	"repo edit":         {values: "--add-topic --default-branch -d --description -h --homepage --remove-topic --squash-merge-commit-message --visibility", slot: "repo", max: 1},
	"repo delete":       {slot: "repo", max: 1},
	"repo archive":      {slot: "repo", max: 1},
	"repo unarchive":    {slot: "repo", max: 1},
	"repo set-default":  {slot: "repo", max: 1},
	"repo sync":         {values: "-b --branch -s --source", slot: "repo", extra: "-s --source", max: 1},
	"issue transfer":    {slot: "repo", index: 1, adds: true, max: 2},
	"issue develop":     {values: "-b --base --branch-repo -n --name --worktree", extra: "--branch-repo", max: 1},
	"label clone":       {slot: "repo", adds: true, max: 1},
	"extension install": {values: "--pin", slot: "repo", max: 1, local: "."},
	"skill install":     {values: "--agent --dir --pin --scope", slot: "repo", max: 2, local: "--from-local"},
	"skill preview":     {slot: "repo", max: 2},
	"api": {values: "--cache -F --field -H --header --hostname --input -q --jq -X --method -p --preview -f --raw-field -t --template",
		slot: "path", max: 1},
}

var bktCommands = map[string]cliCommand{
	"repo view":     {values: "--project", slot: "slug", max: 1},
	"repo browse":   {values: "--project", slot: "slug", max: 1},
	"repo clone":    {values: "--dest --project", slot: "slug", max: 1},
	"repo create":   {values: "--cloud-project --default-branch --description --project --scm", slot: "slug", max: 1},
	"skill install": {values: "--agent --dir --pin --scope", slot: "full", max: 2, local: "--from-local"},
	"skill preview": {slot: "full", max: 2},
	"api":           {values: "-F --field -H --header -d --input -X --method -P --param", slot: "path", max: 1},
}

// bkt's persistent flags apply after any subcommand.
const bktGlobalValues = "-c --context --format --jq --template"

// Command aliases, by first word and then by command.
var cliFirstAlias = map[string]string{"ext": "extension", "extensions": "extension", "skills": "skill"}
var cliKeyAlias = map[string]string{"skill add": "skill install", "skill show": "skill preview"}

func cliCommandKey(words []string) string {
	words = slices.Clone(words)
	if alias, ok := cliFirstAlias[words[0]]; ok {
		words[0] = alias
	}
	key := strings.Join(words, " ")
	if alias, ok := cliKeyAlias[key]; ok {
		return alias
	}
	return key
}

func hasWord(list, word string) bool { return slices.Contains(strings.Fields(list), word) }

// cliArgs is what a command names. The original argument vector always goes
// to the real CLI unchanged.
type cliArgs struct {
	repo, workspace       string // the last --repo or -R, and bkt's last --workspace, as the CLIs read them
	namedRepo, namedSpace bool
	named                 []string // references that replace the base repository
	adds                  []string // references the command uses beside the base repository
	urls                  []string // gh: whole arguments that are github.com URLs
	path                  string   // an API endpoint
	invalid               bool     // more positional words than the command accepts
	authError             string
}

func parseCLIArgs(tool string, args []string) cliArgs {
	table := ghCommands
	if tool == "bkt" {
		table = bktCommands
	}
	// Find the command as cobra does: until the command is known, a flag
	// without "=" other than a known boolean takes the next word.
	var words []string
	var cmd cliCommand
	found, end := false, len(args)
	wordAt, valueAt := map[int]bool{}, map[int]bool{}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" || found || len(words) == 2 {
			end = i
			break
		}
		if strings.HasPrefix(arg, "-") && len(arg) > 1 {
			if !strings.Contains(arg, "=") && (strings.HasPrefix(arg, "--") || len(arg) == 2) && i+1 < len(args) &&
				!slices.Contains([]string{"-h", "--help", "-v", "--version", "--json", "--yaml"}, arg) {
				valueAt[i+1] = true
				i++
			}
			continue
		}
		wordAt[i] = true
		words = append(words, arg)
		cmd, found = table[cliCommandKey(words)]
	}
	var out cliArgs
	if len(words) > 0 && words[0] == "auth" && (len(words) < 2 || words[1] != "status") {
		out.authError = cliAuthRefused
	}
	takes := func(name string) bool {
		return name == "--repo" || name == "-R" || tool == "bkt" && (name == "--workspace" || hasWord(bktGlobalValues, name)) ||
			found && hasWord(cmd.values, name)
	}
	consumes := func(i int, name string) bool {
		if i < end {
			return valueAt[i+1]
		}
		return i+1 < len(args) && takes(name)
	}
	flag := func(name, value string) {
		switch {
		case name == "--repo" || name == "-R":
			out.repo, out.namedRepo = value, true
		case tool == "bkt" && name == "--workspace":
			out.workspace, out.namedSpace = value, true
		case found && hasWord(cmd.extra, name):
			out.adds = append(out.adds, value)
		}
	}
	var positional []string
	dash, local := -1, false
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if tool == "gh" && isGitHubWebURL(arg) {
			out.urls = append(out.urls, arg)
		}
		switch {
		case dash >= 0:
			positional = append(positional, arg) // pflag reads words after "--" as positional
		case wordAt[i]:
		case arg == "--":
			dash = len(positional)
		case strings.HasPrefix(arg, "--") && len(arg) > 2:
			name, value, hasValue := strings.Cut(arg, "=")
			if found && name == cmd.local {
				local = !hasValue || value != "false"
			}
			if !hasValue && consumes(i, name) {
				i++
				value, hasValue = args[i], true
			}
			if hasValue {
				flag(name, value)
			}
		case strings.HasPrefix(arg, "-") && len(arg) > 1:
			// In a short group such as -yR VALUE, the first flag that takes a
			// value takes the rest of the word or, at its end, the next word.
			name, value := "", ""
			for j := 1; j < len(arg) && name == ""; j++ {
				if c := "-" + arg[j:j+1]; takes(c) || j+1 == len(arg) {
					name, value = c, strings.TrimPrefix(arg[j+1:], "=")
				}
			}
			if value == "" && consumes(i, name) {
				i++
				value = args[i]
			}
			if value != "" {
				flag(name, value)
			}
		default:
			positional = append(positional, arg)
		}
	}
	if !found || cmd.slot == "" {
		return out
	}
	accepted := len(positional)
	if cmd.git && dash >= 0 {
		accepted = max(dash, min(len(positional), cmd.index+1))
	}
	out.invalid = accepted > cmd.max
	if cmd.index >= len(positional) || local || positional[cmd.index] == cmd.local {
		return out
	}
	value := positional[cmd.index]
	switch {
	case cmd.slot == "path":
		out.path = value
	case cmd.slot == "slug":
		out.repo, out.namedRepo = value, true // bkt reads the argument over --repo
	case cmd.adds:
		out.adds = append(out.adds, value)
	default:
		out.named = append(out.named, value)
	}
	return out
}

// isGitHubWebURL reports a whole argument that is a github.com URL, as gh
// accepts for a pull request, issue, or repository. Text with a URL inside
// it, such as a comment body, is not one.
func isGitHubWebURL(arg string) bool {
	scheme, rest, ok := strings.Cut(arg, "://")
	if !ok || !strings.EqualFold(scheme, "https") && !strings.EqualFold(scheme, "http") || strings.ContainsAny(arg, " \t\r\n") {
		return false
	}
	authority, _, _ := strings.Cut(rest, "/")
	host, _, _ := strings.Cut(authority[strings.LastIndexByte(authority, '@')+1:], ":")
	return strings.EqualFold(host, "github.com") || strings.EqualFold(host, "www.github.com")
}

// githubWebTarget reads OWNER/REPO from a github.com URL such as a pull
// request or issue link. A URL with fewer than two path segments names no
// repository; any other URL that does not resolve is refused.
func githubWebTarget(raw string) (repo string, names bool) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", true
	}
	if p := u.Port(); p != "" && p != "443" && p != "80" {
		return "", true
	}
	path := strings.Trim(u.EscapedPath(), "/")
	parts := strings.SplitN(path, "/", 3)
	if len(parts) < 2 || parts[1] == "" {
		return "", false
	}
	if strings.Contains(parts[0]+parts[1], "%") {
		return "", true
	}
	return repositoryPath("github.com", parts[0]+"/"+parts[1]), true
}

// apiTarget reads the repository from a REST endpoint path or URL:
// repos/OWNER/REPO for gh, repositories/WORKSPACE/REPO for bkt. {owner} and
// {repo} together mean the base repository. Other endpoints, including
// GraphQL, name no repository.
func apiTarget(tool, raw string) (repo string, names bool) {
	prefix, hosts, host := "repos/", []string{"api.github.com", "uploads.github.com"}, "github.com"
	if tool == "bkt" {
		prefix, hosts, host = "repositories/", []string{"api.bitbucket.org"}, "bitbucket.org"
	}
	if scheme, _, ok := strings.Cut(raw, "://"); ok {
		u, err := url.Parse(raw)
		if err != nil || !strings.EqualFold(scheme, "https") || !slices.Contains(hosts, strings.ToLower(u.Hostname())) ||
			u.Port() != "" && u.Port() != "443" {
			return "", false
		}
		raw = u.EscapedPath()
	}
	raw, _, _ = strings.Cut(raw, "?")
	raw = strings.TrimLeft(raw, "/")
	if tool == "bkt" {
		raw = strings.TrimPrefix(raw, "2.0/")
	}
	rest, ok := strings.CutPrefix(raw, prefix)
	if !ok {
		return "", false
	}
	parts := strings.SplitN(rest, "/", 3)
	if tool == "bkt" && len(parts) == 1 {
		return "", false // A workspace's repository list.
	}
	if len(parts) >= 2 && parts[0] == "{owner}" && parts[1] == "{repo}" {
		return "", false
	}
	if len(parts) < 2 || strings.ContainsAny(parts[0]+parts[1], "%{}") {
		return "", true
	}
	return repositoryPath(host, parts[0]+"/"+parts[1]), true
}

// cliNamed resolves the repositories that a command names. named replace
// the base repository; beside are used with it. Code 64 means a partial bkt
// target is ambiguous, and 77 means a named target cannot be resolved or
// the command takes more positional words than it accepts.
func cliNamed(tool, host string, args cliArgs, picks map[string]string) (named, beside []string, code int) {
	if args.invalid {
		return nil, nil, 77
	}
	resolve := func(raw string) string {
		if tool == "gh" {
			return githubCLITarget(raw)
		}
		if strings.Contains(raw, "://") || strings.HasPrefix(raw, "git@") {
			if h, repo := providerRemote(raw); h == host {
				return repo
			}
			return ""
		}
		return repositoryPath(host, raw)
	}
	if tool == "gh" && args.namedRepo {
		named = append(named, resolve(args.repo))
	} else if tool == "bkt" && (args.namedRepo || args.namedSpace) {
		// A partial Bitbucket target is sufficient if the omitted part is
		// the same across the routed repositories.
		workspace, slug := args.workspace, args.repo
		if args.namedRepo != args.namedSpace {
			parts := map[string]string{}
			for _, repo := range picks {
				w, s, _ := strings.Cut(repo, "/")
				part := s
				if args.namedRepo {
					part = w
				}
				parts[strings.ToLower(part)] = part
			}
			if len(parts) > 1 {
				return nil, nil, 64
			}
			for _, part := range parts {
				if args.namedRepo {
					workspace = part
				} else {
					slug = part
				}
			}
		}
		if strings.Contains(strings.TrimRight(slug, "/"), "/") {
			return nil, nil, 77
		}
		named = append(named, repositoryPath(host, workspace+"/"+slug))
	}
	if args.path != "" {
		if repo, names := apiTarget(tool, args.path); names {
			named = append(named, repo)
		}
	}
	for _, raw := range args.named {
		named = append(named, resolve(raw))
	}
	for _, raw := range args.adds {
		beside = append(beside, resolve(raw))
	}
	for _, raw := range args.urls {
		if repo, names := githubWebTarget(raw); names {
			beside = append(beside, repo)
		}
	}
	if slices.Contains(named, "") || slices.Contains(beside, "") {
		return nil, nil, 77
	}
	return named, beside, 0
}

// cliTargets lists the repositories a command uses, each once: the named
// ones, or else the base repository from GH_REPO or the checkout's single
// routed repository on the host, then the ones used beside them. The first
// is the CLI's base repository. Each must be granted with one credential.
func cliTargets(tool, host string, args cliArgs, route cliRoute, ghRepo string) ([]string, int) {
	picks := map[string]string{}
	for _, remote := range route.Remotes {
		for _, target := range remote.Targets {
			if targetHost, repo := providerRemote(target.URL); targetHost == host && repo != "" {
				picks[strings.ToLower(repo)] = repo
			}
		}
	}
	named, beside, code := cliNamed(tool, host, args, picks)
	if code != 0 {
		return nil, code
	}
	if len(named) == 0 {
		switch {
		case tool == "gh" && ghRepo != "":
			named = []string{githubCLITarget(ghRepo)}
		case len(picks) > 1:
			return nil, 64
		}
		for _, repo := range picks {
			if len(named) == 0 && (tool == "bkt" && brokerconfig.BitbucketRepo.MatchString(repo) || tool == "gh" && brokerconfig.ValidRepo(repo)) {
				named = []string{repo}
			}
		}
		if len(named) == 0 || named[0] == "" {
			return nil, 77
		}
	}
	return uniqueRepos(append(named, beside...)), 0
}

func uniqueRepos(repos []string) []string {
	var out []string
	for _, repo := range repos {
		if !slices.ContainsFunc(out, func(r string) bool { return strings.EqualFold(r, repo) }) {
			out = append(out, repo)
		}
	}
	return out
}
