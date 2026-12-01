package detect

import (
	"context"
	"io/fs"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

// mac is a stub Mac: files by absolute path, a recording runner, the running
// program's access groups, and whether Touch ID can authenticate now.
type mac struct {
	files   map[string]fs.FileMode
	bundles map[string]string
	groups  []string
	touchID bool
	runs    []string
}

func (m *mac) probes(tools map[string]string) Probes {
	tree := fstest.MapFS{}
	for path, mode := range m.files {
		tree[strings.TrimPrefix(path, "/")] = &fstest.MapFile{Mode: mode}
	}
	return Probes{
		Tools: tools,
		Path:  "/opt/homebrew/bin:/usr/bin:/bin",
		Stat:  func(path string) (fs.FileInfo, error) { return fs.Stat(tree, strings.TrimPrefix(path, "/")) },
		BundleID: func(app string) string {
			return m.bundles[app]
		},
		Run: func(_ context.Context, path string, args ...string) ([]byte, error) {
			m.runs = append(m.runs, strings.Join(append([]string{path}, args...), " "))
			return []byte("git version 2.47.1\n"), nil
		},
		AccessGroups: func() []string { return m.groups },
		BrokerGroup:  signedGroup,
		TouchID:      func() bool { return m.touchID },
	}
}

const signedGroup = "TEAMID1234.com.example.broker"

func TestAMacWithNoPasswordManager(t *testing.T) {
	m := &mac{files: map[string]fs.FileMode{"/usr/bin/git": 0755, "/Library/Developer/CommandLineTools/usr/bin/git": 0755},
		groups: []string{signedGroup}, touchID: true}
	got := Detect(t.Context(), m.probes(nil))
	if got.Keeper != "" || got.OnePassword || !got.Keychain.Usable || got.Keychain.Reason != "" || !got.TouchID ||
		got.Git != (Git{"/usr/bin/git", "2.47.1"}) {
		t.Fatalf("unexpected report: %+v", got)
	}
	if !slices.Equal(m.runs, []string{"/usr/bin/git --version"}) {
		t.Fatalf("detection ran %v", m.runs)
	}
}

func TestCommanderAtTheConfiguredPath(t *testing.T) {
	m := &mac{files: map[string]fs.FileMode{"/opt/keeper/bin/keeper": 0755, "/opt/homebrew/bin/keeper": 0755}}
	got := Detect(t.Context(), m.probes(map[string]string{"keeper": "/opt/keeper/bin/keeper"}))
	if got.Keeper != "/opt/keeper/bin/keeper" {
		t.Fatalf("Keeper at %q", got.Keeper)
	}
	if got := Detect(t.Context(), m.probes(nil)); got.Keeper != "/opt/homebrew/bin/keeper" {
		t.Fatalf("Keeper at %q", got.Keeper)
	}
}

func TestOnePasswordInstalled(t *testing.T) {
	m := &mac{files: map[string]fs.FileMode{"/Applications/1Password.app": fs.ModeDir | 0755,
		"/opt/homebrew/bin/keeper": 0755, "/opt/homebrew/bin/git": 0755},
		bundles: map[string]string{"/Applications/1Password.app": "com.1password.1password"}}
	if got := Detect(t.Context(), m.probes(nil)); !got.OnePassword || got.Keeper == "" {
		t.Fatal("1Password or Keeper not reported")
	}
	// Neither password manager runs: the only program is git --version.
	if !slices.Equal(m.runs, []string{"/opt/homebrew/bin/git --version"}) {
		t.Fatalf("detection ran %v", m.runs)
	}
	m.bundles["/Applications/1Password.app"] = "com.example.other"
	if got := Detect(t.Context(), m.probes(nil)); got.OnePassword {
		t.Fatal("another app at the 1Password path was reported as 1Password")
	}
}

func TestAProgramWithoutTheAccessGroup(t *testing.T) {
	// Signed for another single group, the program would save items that the
	// daemon cannot read.
	for _, groups := range [][]string{nil, {signedGroup, "TEAMID1234.other"}, {"TEAMID1234.other"}} {
		got := Detect(t.Context(), (&mac{groups: groups}).probes(nil))
		if got.Keychain != (Keychain{false, NotSigned}) {
			t.Fatalf("groups %v: %+v", groups, got.Keychain)
		}
	}
}

func TestAProviderCLIIsAbsent(t *testing.T) {
	m := &mac{files: map[string]fs.FileMode{"/opt/homebrew/bin/git": 0755, "/opt/homebrew/bin/gh": 0755}}
	got := Detect(t.Context(), m.probes(nil))
	if got.Git != (Git{"/opt/homebrew/bin/git", "2.47.1"}) || got.GH != "/opt/homebrew/bin/gh" || got.Bkt != "" {
		t.Fatalf("unexpected report: %+v", got)
	}
}

func TestTouchIDNotAvailable(t *testing.T) {
	if got := Detect(t.Context(), (&mac{}).probes(nil)); got.TouchID {
		t.Fatal("Touch ID reported available")
	}
}

func TestGitResolution(t *testing.T) {
	t.Run("Apple's shim without developer tools would prompt", func(t *testing.T) {
		m := &mac{files: map[string]fs.FileMode{"/usr/bin/git": 0755}}
		if got := Detect(t.Context(), m.probes(nil)); got.Git != (Git{}) || len(m.runs) != 0 {
			t.Fatalf("detection ran %v for %+v", m.runs, got.Git)
		}
	})
	t.Run("a file that is not executable is skipped", func(t *testing.T) {
		m := &mac{files: map[string]fs.FileMode{"/opt/homebrew/bin/git": 0644, "/bin/git": 0755}}
		if got := Detect(t.Context(), m.probes(nil)); got.Git.Path != "/bin/git" {
			t.Fatalf("Git at %q", got.Git.Path)
		}
	})
	t.Run("a relative PATH entry is not trusted", func(t *testing.T) {
		stat := func(path string) (fs.FileInfo, error) {
			return fs.Stat(fstest.MapFS{"bin/git": {Mode: 0755}, "usr/bin/git": {Mode: 0755}}, strings.TrimPrefix(path, "/"))
		}
		if got := resolveGit("bin:/usr/bin", stat); got != "" {
			t.Fatalf("Git at %q", got)
		}
	})
}

func TestABuildThatRecordedNoBrokerGroup(t *testing.T) {
	probes := (&mac{groups: []string{signedGroup}}).probes(nil)
	probes.BrokerGroup = ""
	if got := Detect(t.Context(), probes); got.Keychain != (Keychain{false, NotSigned}) {
		t.Fatalf("%+v", got.Keychain)
	}
}
