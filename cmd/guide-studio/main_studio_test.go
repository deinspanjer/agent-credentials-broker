//go:build studio

package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestTaggedStudio(t *testing.T) {
	program := buildStudio(t, t.TempDir(), "studio")
	t.Run("refuses an option", func(t *testing.T) {
		stdout, stderr, status := runStudio(t, program, t.TempDir(), t.TempDir(), false, "--help")
		if stdout != "" || stderr != "guide-studio: takes no arguments\n" || status != 2 {
			t.Fatalf("studio with an option: status %d, stdout %q, stderr %q", status, stdout, stderr)
		}
		checkReference(t, fmt.Sprintf("| `%d` | The tagged executable was given an argument", status))
	})

	t.Run("refuses a different module", func(t *testing.T) {
		dir := t.TempDir()
		writeModule(t, dir, "example.test/other")
		stdout, stderr, status := runStudio(t, program, dir, t.TempDir(), false)
		if stdout != "" || !strings.Contains(stderr, "run the guide studio from a clone of agent-credentials-broker:") || status != 1 {
			t.Fatalf("studio outside a clone: status %d, stdout %q, stderr %q", status, stdout, stderr)
		}
	})

	t.Run("refuses a relative store before opening the window", func(t *testing.T) {
		dir := t.TempDir()
		writeModule(t, dir, "github.com/deinspanjer/agent-credentials-broker")
		stdout, stderr, status := runStudio(t, program, dir, "relative-store", true)
		if stdout != "" || stderr != "guide-studio: GUIDE_STUDIO_STATE must be an absolute path.\n" || status != 1 {
			t.Fatalf("studio with a relative store: status %d, stdout %q, stderr %q", status, stdout, stderr)
		}
	})

	t.Run("refuses a shared store before opening the window", func(t *testing.T) {
		dir := t.TempDir()
		writeModule(t, dir, "github.com/deinspanjer/agent-credentials-broker")
		store := t.TempDir()
		if err := os.Chmod(store, 0o755); err != nil {
			t.Fatal(err)
		}
		stdout, stderr, status := runStudio(t, program, dir, store, true)
		if stdout != "" || stderr != "guide-studio: The studio's store can be read by other users. Make its directory readable by you alone.\n" || status != 1 {
			t.Fatalf("studio with a shared store: status %d, stdout %q, stderr %q", status, stdout, stderr)
		}
		checkReference(t, "`~/.local/state/agent-credentials-broker-studio`", "`GUIDE_STUDIO_STATE`",
			fmt.Sprintf("| `%d` | The store was refused.", status))
	})

	t.Run("reports the clone from the native window", func(t *testing.T) {
		parent, err := filepath.EvalSymlinks(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		dir := filepath.Join(parent, "clone & <fixture>")
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		writeModule(t, dir, "github.com/deinspanjer/agent-credentials-broker")
		stdout, stderr, status := runStudio(t, program, dir, filepath.Join(t.TempDir(), "store"), true)
		if stdout != dir+"\n" || stderr != "" || status != 0 {
			t.Fatalf("studio self-check: status %d, stdout %q, stderr %q, want %q", status, stdout, stderr, dir)
		}
		checkReference(t, "GUIDE_STUDIO_SELF_CHECK=1 "+studioCommand,
			fmt.Sprintf("| `%d` | The window showed the clone's directory", status))
	})

	t.Run("documents the studio window", func(t *testing.T) {
		checkReference(t, "A site is open. Go back to Home before you open another.", "Broker checkout", "guide-studio test")
	})
}

func writeModule(t *testing.T, dir, module string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module "+module+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestSelfCheckTimesOutWithoutAReport(t *testing.T) {
	shown := make(chan string)
	after := func(duration time.Duration) <-chan time.Time {
		if duration != 20*time.Second {
			t.Fatalf("self-check deadline = %v, want 20 seconds", duration)
		}
		deadline := make(chan time.Time, 1)
		deadline <- time.Now()
		return deadline
	}
	var stdout, stderr bytes.Buffer
	status := waitForClone(shown, after, &stdout, &stderr)
	if stdout.Len() != 0 || stderr.String() != "guide-studio: the window showed nothing within 20 seconds\n" || status != 1 {
		t.Fatalf("self-check timeout: status %d, stdout %q, stderr %q", status, &stdout, &stderr)
	}
	checkReference(t, fmt.Sprintf("| `%d` | The window did not show the clone's directory within 20 seconds", status))
}
