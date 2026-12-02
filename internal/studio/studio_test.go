package studio

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/deinspanjer/agent-credentials-broker/app"
)

func TestTheStudioStartsOnlyInAClone(t *testing.T) {
	for _, content := range []string{"", "module example.com/other\n", "module " + module + "/sub\n"} {
		dir := t.TempDir()
		if content != "" {
			if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := Handlers(dir, false); err == nil {
			t.Errorf("started with go.mod %q", content)
		}
	}
	if _, err := Handlers(filepath.Join("..", ".."), false); err != nil {
		t.Fatalf("the clone itself was refused: %v", err)
	}
}

func TestStateNamesTheClone(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module "+module+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	handlers, err := Handlers(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	reply := app.NewRouter(handlers).Handle([]byte(`{"action":"studio.state"}`))
	var got struct {
		Result struct {
			Clone string `json:"clone"`
		}
	}
	if err := json.Unmarshal(reply, &got); err != nil {
		t.Fatal(err)
	}
	if got.Result.Clone != dir {
		t.Fatalf("state: got %s, want clone %q", reply, dir)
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
