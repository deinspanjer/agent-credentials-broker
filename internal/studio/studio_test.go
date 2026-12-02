package studio

import (
	"crypto/sha256"
	"encoding/json"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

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
		if _, err := NewControls(dir, filepath.Join(t.TempDir(), "store"), false, time.After, new(workRecorder).open); err == nil {
			t.Errorf("started with go.mod %q", content)
		}
	}
	if _, err := NewControls(filepath.Join("..", ".."), filepath.Join(t.TempDir(), "store"), false, time.After, new(workRecorder).open); err != nil {
		t.Fatalf("the clone itself was refused: %v", err)
	}
}

func TestStateNamesTheClone(t *testing.T) {
	dir := makeClone(t)
	controls, err := NewControls(dir, filepath.Join(t.TempDir(), "store"), false, time.After, new(workRecorder).open)
	if err != nil {
		t.Fatal(err)
	}
	reply := app.NewRouter(controls.Actions).Handle([]byte(`{"action":"studio.state"}`))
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

func TestOpeningAndClosingWriteNothing(t *testing.T) {
	clone := makeClone(t)
	home := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		command := exec.CommandContext(t.Context(), "/usr/bin/git", args...)
		command.Dir = clone
		command.Env = []string{"HOME=" + home, "PATH=/usr/bin:/bin", "GIT_CONFIG_NOSYSTEM=1"}
		out, err := command.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return string(out)
	}
	git("init", "--template=")
	writeFixture(t, filepath.Join(clone, ".gitignore"), ".ignored/\n")
	writeFixture(t, filepath.Join(clone, ".ignored", "fixture"), "ignored content\n")
	writeFixture(t, filepath.Join(clone, "guides", "test-form.json"), guideFixture(t))
	status := git("--no-optional-locks", "status", "--porcelain", "--ignored")
	before := cloneContents(t, clone)

	store := filepath.Join(t.TempDir(), "store")
	rec := new(workRecorder)
	router := routerWithOpener(t, clone, store, rec.open)
	result[state](t, startAt(t, router, "https://example.com", "example-token"))
	storeBefore := cloneContents(t, store)
	openTestDraft(t, router)
	rec.window.address = "https://example.com/fixture-user?private=draft"
	result[workReply](t, callStudio(t, router, "studio.work", nil))
	assertOpened(t, callStudio(t, router, "studio.work.close", nil))
	exploreTestSite(t, router, "https://example.com/fixture-user?private=explore")
	rec.window.address = "https://example.com/fixture-user?private=navigated"
	result[workReply](t, callStudio(t, router, "studio.work", nil))
	assertOpened(t, callStudio(t, router, "studio.work.close", nil))

	if after := cloneContents(t, store); !reflect.DeepEqual(after, storeBefore) {
		t.Errorf("store paths, modes or contents changed:\nbefore %+v\nafter  %+v", storeBefore, after)
	}
	if after := cloneContents(t, clone); !reflect.DeepEqual(after, before) {
		t.Errorf("clone paths, modes or contents changed:\nbefore %+v\nafter  %+v", before, after)
	}
	if after := git("--no-optional-locks", "status", "--porcelain", "--ignored"); after != status {
		t.Errorf("git status changed:\nbefore %q\nafter  %q", status, after)
	}
}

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
