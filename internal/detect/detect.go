// Package detect reports what the Mac has for the broker to work with. It
// reads facts on disk and runs only `git --version`: it runs no store
// program, opens no store, reads no lease, writes no file, and raises no
// prompt.
package detect

import (
	"context"
	"io/fs"
	"path/filepath"
	"strings"
	"time"

	"github.com/deinspanjer/agent-credentials-broker/internal/config"
)

// Report is what detection found. An empty path means not found.
type Report struct {
	Keeper      string   `json:"keeper"`
	OnePassword bool     `json:"onePassword"`
	Keychain    Keychain `json:"keychain"`
	Git         Git      `json:"git"`
	GH          string   `json:"gh"`
	Bkt         string   `json:"bkt"`
	TouchID     bool     `json:"touchID"`
}

type Keychain struct {
	Usable bool   `json:"usable"`
	Reason string `json:"reason,omitempty"`
}

type Git struct {
	Path    string `json:"path"`
	Version string `json:"version"`
}

// NotSigned is the one reason today that the Keychain store is unavailable.
const NotSigned = "this build is not signed for the broker's Keychain access group"

const (
	onePasswordApp    = "/Applications/1Password.app"
	onePasswordBundle = "com.1password.1password"
	appleGitShim      = "/usr/bin/git"
)

// Without developer tools, Apple's /usr/bin/git asks to install them.
var developerGits = []string{
	"/var/db/xcode_select_link/usr/bin/git",
	"/Library/Developer/CommandLineTools/usr/bin/git",
	"/Applications/Xcode.app/Contents/Developer/usr/bin/git",
}

// Probes are the Mac as detection sees it.
type Probes struct {
	Tools        map[string]string // tools from a valid config.json
	Path         string            // the PATH that Git resolves on
	Stat         func(path string) (fs.FileInfo, error)
	BundleID     func(app string) string // an app bundle's identifier, "" when none
	Run          func(ctx context.Context, path string, args ...string) ([]byte, error)
	AccessGroups func() []string // the running program's keychain-access-groups entitlement
	BrokerGroup  string          // the broker's access group, TEAM_ID.BROKER_BUNDLE_ID, as the build recorded it
	TouchID      func() bool     // Touch ID can authenticate now, asked without a prompt
}

func Detect(ctx context.Context, p Probes) Report {
	isFile := func(path string) bool {
		info, err := p.Stat(path)
		return err == nil && info.Mode().IsRegular()
	}
	r := Report{
		Keeper:  config.ResolveTool("keeper", p.Tools, config.ToolDirs, isFile),
		GH:      config.ResolveTool("gh", p.Tools, config.ToolDirs, isFile),
		Bkt:     config.ResolveTool("bkt", p.Tools, config.ToolDirs, isFile),
		TouchID: p.TouchID(),
	}
	if info, err := p.Stat(onePasswordApp); err == nil && info.IsDir() {
		r.OnePassword = p.BundleID(onePasswordApp) == onePasswordBundle
	}
	// The daemon reads the Keychain only under exactly one access group, so a
	// program shares its items only when that one group is the broker's.
	if groups := p.AccessGroups(); p.BrokerGroup != "" && len(groups) == 1 && groups[0] == p.BrokerGroup {
		r.Keychain.Usable = true
	} else {
		r.Keychain.Reason = NotSigned
	}
	if path := resolveGit(p.Path, p.Stat); path != "" && (path != appleGitShim || anyFile(developerGits, isFile)) {
		ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		out, err := p.Run(ctx, path, "--version")
		if version, ok := strings.CutPrefix(strings.TrimSpace(string(out)), "git version "); err == nil && ok {
			r.Git = Git{path, version}
		}
	}
	return r
}

// resolveGit finds git as the route builder does: the first PATH entry
// with an executable file named git, and none when that entry is relative.
func resolveGit(path string, stat func(string) (fs.FileInfo, error)) string {
	for _, dir := range strings.Split(path, ":") {
		file := filepath.Join(dir, "git")
		info, err := stat(file)
		if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0111 == 0 {
			continue
		}
		if !filepath.IsAbs(dir) {
			return ""
		}
		return file
	}
	return ""
}

func anyFile(paths []string, isFile func(string) bool) bool {
	for _, path := range paths {
		if isFile(path) {
			return true
		}
	}
	return false
}
