//go:build studio

package studio

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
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
