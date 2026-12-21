package studio

import (
	"crypto/sha256"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

type pathSnapshot struct {
	Mode   fs.FileMode
	Digest [sha256.Size]byte
}

func cloneContents(t *testing.T, clone string) map[string]pathSnapshot {
	t.Helper()
	contents := map[string]pathSnapshot{}
	err := fs.WalkDir(os.DirFS(clone), ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		snapshot := pathSnapshot{Mode: info.Mode()}
		if info.Mode().IsRegular() {
			content, err := os.ReadFile(filepath.Join(clone, path))
			if err != nil {
				return err
			}
			snapshot.Digest = sha256.Sum256(content)
		}
		contents[path] = snapshot
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return contents
}

func TestStudioDoesNotRunCommands(t *testing.T) {
	for _, tags := range []string{"", "studio"} {
		command := exec.CommandContext(t.Context(), "go", "list", "-tags="+tags, "-f", "{{join .Imports \"\\n\"}}",
			"./internal/studio", "./cmd/guide-studio")
		command.Dir = filepath.Join("..", "..")
		out, err := command.CombinedOutput()
		if err != nil {
			t.Fatalf("go list with tags %q: %v\n%s", tags, err, out)
		}
		if slices.Contains(strings.Fields(string(out)), "os/exec") {
			t.Errorf("studio code imports os/exec with tags %q", tags)
		}
	}
}

func makeClone(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	writeFixture(t, filepath.Join(dir, "go.mod"), "module "+module+"\n")
	return dir
}

func writeFixture(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestTheConfigurationAppLinksNoStudioCode(t *testing.T) {
	studio := []string{module + "/cmd/guide-studio", module + "/internal/studio"}
	if !slices.Contains(deps(t, "studio", "./cmd/guide-studio"), studio[1]) {
		t.Fatal("the check would not see the studio's package")
	}
	for _, pkg := range deps(t, "", "./cmd/config-app") {
		if slices.Contains(studio, pkg) {
			t.Errorf("the configuration app links %s", pkg)
		}
	}
}

func deps(t *testing.T, tags, pkg string) []string {
	t.Helper()
	command := exec.CommandContext(t.Context(), "go", "list", "-tags="+tags, "-deps", pkg)
	command.Dir = filepath.Join("..", "..")
	out, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("go list %s: %v\n%s", pkg, err, out)
	}
	return strings.Fields(string(out))
}
