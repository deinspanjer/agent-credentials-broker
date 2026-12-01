package guidestudio

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestTheStudioStartsOnlyInAClone(t *testing.T) {
	for _, content := range []string{"", "module example.com/other\n", "module " + module + "/sub\n"} {
		dir := t.TempDir()
		if content != "" {
			os.WriteFile(filepath.Join(dir, "go.mod"), []byte(content), 0o644)
		}
		if _, err := FindRoot(dir); err == nil {
			t.Errorf("started with go.mod %q", content)
		}
	}
	if _, err := FindRoot(filepath.Join("..", "..")); err != nil {
		t.Fatalf("the clone itself was refused: %v", err)
	}
}

func deps(t *testing.T, pkg string) []string {
	t.Helper()
	command := exec.Command("go", "list", "-deps", pkg)
	command.Dir = filepath.Join("..", "..")
	out, err := command.Output()
	if err != nil {
		t.Fatalf("go list %s: %v", pkg, err)
	}
	return strings.Fields(string(out))
}

func TestTheConfigurationAppLinksNoStudioCode(t *testing.T) {
	studio := []string{module + "/cmd/guide-studio", module + "/internal/guidestudio"}
	if !slices.Contains(deps(t, "./cmd/guide-studio"), studio[1]) {
		t.Fatal("the check would not see the studio's package")
	}
	for _, pkg := range deps(t, "./cmd/config-app") {
		if slices.Contains(studio, pkg) {
			t.Errorf("the configuration app links %s", pkg)
		}
	}
}
