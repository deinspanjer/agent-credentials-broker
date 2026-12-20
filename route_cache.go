package main

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"github.com/deinspanjer/agent-credentials-broker/internal/daemon"
)

func routeBase(root, common string) string {
	return filepath.Join(root, "routes", "default", fmt.Sprintf("%x", sha256.Sum256([]byte(common))))
}

// The plugin checks this snapshot without starting another process.
type routeExecutable struct {
	Path  string `json:"path"`
	Stamp string `json:"stamp"`
}
type routeRecord struct {
	Version     int      `json:"version"`
	Inputs      []any    `json:"inputs"`
	ConfigFiles []string `json:"configFiles"`
	routeResult
}

func routeStamp(file string) *string {
	info, err := os.Stat(file)
	if err != nil {
		return nil
	}
	st := info.Sys().(*syscall.Stat_t)
	stamp := fmt.Sprintf("%d:%d:%d:%d", st.Dev, st.Ino, info.Size(), info.ModTime().UnixNano())
	return &stamp
}

func selectedGit(cwd, path string) *routeExecutable {
	for _, dir := range strings.Split(path, ":") {
		file := filepath.Join(dir, "git")
		if !filepath.IsAbs(dir) {
			file = filepath.Join(cwd, file)
		}
		info, err := os.Stat(file)
		if err != nil || !info.Mode().IsRegular() || syscall.Access(file, 1) != nil {
			continue
		}
		if !filepath.IsAbs(dir) {
			return nil
		}
		stamp := routeStamp(file)
		if stamp == nil {
			return nil
		}
		return &routeExecutable{strings.TrimSuffix(dir, "/") + "/git", *stamp}
	}
	return nil
}

func (g routeGit) snapshot(root, common, build string, git *routeExecutable) (routeRecord, error) {
	raw, err := g.run("config", "--null", "--show-origin", "--name-only", "--list")
	if err != nil {
		return routeRecord{}, err
	}
	files := []string{}
	add := func(file string) {
		if !slices.Contains(files, file) {
			files = append(files, file)
		}
	}
	entries := strings.Split(raw, "\x00")
	for i := 0; i+1 < len(entries); i += 2 {
		if file, ok := strings.CutPrefix(entries[i], "file:"); ok {
			if !filepath.IsAbs(file) {
				file = filepath.Join(g.cwd, file)
			}
			add(filepath.Clean(file))
		}
	}
	sources := slices.Clone(files)
	var env []*string
	for _, key := range []string{"GIT_CONFIG_GLOBAL", "GIT_CONFIG_SYSTEM", "GIT_CONFIG_NOSYSTEM", "XDG_CONFIG_HOME"} {
		if v, ok := os.LookupEnv(key); ok {
			env = append(env, &v)
		} else {
			env = append(env, nil)
		}
	}
	if os.Getenv("GIT_CONFIG_NOSYSTEM") == "" {
		if system, ok := os.LookupEnv("GIT_CONFIG_SYSTEM"); ok {
			add(system)
		} else {
			add("/etc/gitconfig")
		}
	}
	if global := os.Getenv("GIT_CONFIG_GLOBAL"); global != "" {
		add(global)
	} else {
		home := os.Getenv("HOME")
		add(filepath.Join(home, ".gitconfig"))
		xdg, ok := os.LookupEnv("XDG_CONFIG_HOME")
		if !ok {
			xdg = filepath.Join(home, ".config")
		}
		add(filepath.Join(xdg, "git/config"))
	}
	stamps := make([][2]any, 0, len(files))
	for _, file := range files {
		stamps = append(stamps, [2]any{file, routeStamp(file)})
	}
	inputs := []any{build, routeStamp(filepath.Join(root, "config.json")), routeStamp(filepath.Join(common, "config")), git, env, stamps}
	return routeRecord{Version: 2, Inputs: inputs, ConfigFiles: sources}, nil
}

func routeFileExists(path string) bool { _, err := os.Stat(path); return !os.IsNotExist(err) }

func buildRoute(cwd, root, common, build, bin, path string) error {
	g := checkoutGit(cwd, true)
	base := routeBase(root, common)
	changed := errors.New("checkout changed before routing")
	if common == "" || g.commonDir() != common {
		return changed
	}
	if routeFileExists(base + ".exclude") {
		return nil
	}
	selected := selectedGit(cwd, path)
	record, err := g.snapshot(root, common, build, selected)
	if err != nil {
		return err
	}
	record.routeResult, err = g.generate(root, base, bin, selected)
	if err != nil {
		return err
	}
	if record.invalid {
		var prior routeRecord
		data, err := os.ReadFile(base + ".json")
		if err == nil && json.Unmarshal(data, &prior) == nil && prior.Version == 2 && slices.Contains([]string{"none", "refused", "routed", "unsupported-git"}, prior.Kind) {
			return nil
		}
	}
	if g.commonDir() != common || !sameGit(selected, selectedGit(cwd, path)) {
		return changed
	}
	return record.publish(base)
}

func sameGit(a, b *routeExecutable) bool { return a == b || a != nil && b != nil && *a == *b }

func (r routeRecord) publish(base string) error {
	dir := filepath.Dir(base)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(dir, ".build-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	data, err := json.Marshal(r)
	if err != nil {
		return err
	}
	if r.shell == "" && routeFileExists(base+".shell.gitconfig") {
		var c routeConfig
		c.section("include")
		c.set("path", base+".gitconfig")
		r.shell = c.String()
	}
	// Stage every file before replacing any include. The result commits the snapshot.
	var suffixes []string
	for _, f := range []struct{ suffix, body string }{{".gitconfig", r.include}, {".shell.gitconfig", r.shell}, {".json", string(data)}} {
		if f.body == "" {
			continue
		}
		if err := os.WriteFile(filepath.Join(tmp, f.suffix), []byte(f.body), 0600); err != nil {
			return err
		}
		suffixes = append(suffixes, f.suffix)
	}
	if routeFileExists(base + ".exclude") {
		return nil
	}
	for _, s := range suffixes {
		if err := os.Rename(filepath.Join(tmp, s), base+s); err != nil {
			return err
		}
	}
	return nil
}

func checkoutRoute(args []string) int {
	fail := func(message string) int { fmt.Fprintln(os.Stderr, message); return 1 }
	if len(args) != 2 || args[1] == "" || !slices.Contains([]string{"show", "include", "exclude"}, args[0]) {
		return fail("Expected exclude CHECKOUT, include CHECKOUT, or show CHECKOUT")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return fail("Expected a home directory")
	}
	root := daemon.StateDir(home)
	g := checkoutGit(args[1], false)
	common := g.commonDir()
	if common == "" {
		return fail("Expected a Git working tree")
	}
	base := routeBase(root, common)
	marker := base + ".exclude"
	switch args[0] {
	case "exclude":
		if err = os.MkdirAll(filepath.Dir(base), 0700); err == nil {
			err = os.WriteFile(marker, nil, 0600)
		}
	case "include":
		err = os.Remove(marker)
		if os.IsNotExist(err) {
			return 0
		}
	case "show":
		if routeFileExists(marker) {
			fmt.Println("excluded")
			return 0
		}
		var result routeResult
		result, err = g.generate(root, base, filepath.Dir(os.Args[0]), selectedGit(g.cwd, os.Getenv("PATH")))
		if err == nil {
			return result.show()
		}
	}
	if err != nil {
		return fail("Git did not confirm the checkout route")
	}
	return 0
}

func (r routeResult) show() int {
	switch r.Kind {
	case "unsupported-git":
		fmt.Fprintln(os.Stderr, gitExecutableRefused)
		return 1
	case "none":
		fmt.Println("not routed: " + r.Reason)
	case "refused":
		fmt.Println("refused: " + r.Reason)
	case "routed":
		fmt.Println("routed")
		for _, remote := range r.Remotes {
			for _, t := range remote.Targets {
				fmt.Printf("%q: %s — %s", remote.Name, t.URL, t.Route)
				if len(t.Overrides) > 0 {
					fmt.Printf(" (overrides %s)", strings.Join(t.Overrides, ", "))
				}
				if bot := t.CommitIdentity; bot != nil {
					fmt.Printf(" (unsigned as %s <%s>)", bot.Name, bot.Email)
				} else if !t.Signing {
					fmt.Print(" (no signer)")
				}
				fmt.Println()
			}
		}
		for _, read := range r.PublicReads {
			route := "refused (ambiguous GitHub route)"
			if read.Route != nil {
				route = *read.Route
			}
			if read.PushRefused {
				route += "; credential-bearing implicit push refused"
			}
			fmt.Printf("%q: https://github.com/%s.git — public fetch: %s\n", read.Name, read.Repo, route)
		}
	}
	return 0
}
