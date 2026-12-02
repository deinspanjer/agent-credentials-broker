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
		stdout, stderr, status := runStudio(t, program, t.TempDir(), "--help")
		if stdout != "" || stderr != "guide-studio: takes no arguments\n" || status != 2 {
			t.Fatalf("studio with an option: status %d, stdout %q, stderr %q", status, stdout, stderr)
		}
		checkReference(t, fmt.Sprintf("| `%d` | The tagged executable was given an argument", status))
	})

	t.Run("refuses a different module", func(t *testing.T) {
		dir := t.TempDir()
		writeModule(t, dir, "example.test/other")
		stdout, stderr, status := runStudio(t, program, dir)
		if stdout != "" || !strings.Contains(stderr, "run the guide studio from a clone of agent-credentials-broker:") || status != 1 {
			t.Fatalf("studio outside a clone: status %d, stdout %q, stderr %q", status, stdout, stderr)
		}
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
		t.Setenv("GUIDE_STUDIO_SELF_CHECK", "1")
		stdout, stderr, status := runStudio(t, program, dir)
		if stdout != dir+"\n" || stderr != "" || status != 0 {
			t.Fatalf("studio self-check: status %d, stdout %q, stderr %q, want %q", status, stdout, stderr, dir)
		}
		checkReference(t, "GUIDE_STUDIO_SELF_CHECK=1 "+studioCommand,
			fmt.Sprintf("| `%d` | The window showed the clone's directory", status))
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
