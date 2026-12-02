package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const studioCommand = "go run -tags studio ./cmd/guide-studio"

func TestUntaggedStudioPrintsHowToRunIt(t *testing.T) {
	dir := t.TempDir()
	program := buildStudio(t, dir, "")
	stdout, stderr, status := runStudio(t, program, dir, t.TempDir(), false)
	if stdout != "" || stderr != "guide-studio: run it with "+studioCommand+"\n" || status != 2 {
		t.Fatalf("untagged studio: status %d, stdout %q, stderr %q", status, stdout, stderr)
	}
	checkReference(t, studioCommand, fmt.Sprintf("| `%d` | The executable was built without `studio`", status))
}

func buildStudio(t *testing.T, dir, tags string) string {
	t.Helper()
	program := filepath.Join(dir, "guide-studio")
	if out, err := exec.CommandContext(t.Context(), "go", "build", "-tags="+tags, "-o", program, ".").CombinedOutput(); err != nil {
		t.Fatalf("build studio: %v\n%s", err, out)
	}
	return program
}

func runStudio(t *testing.T, program, dir, store string, selfCheck bool, args ...string) (string, string, int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 40*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, program, args...)
	cmd.Dir = dir
	cmd.Env = []string{"HOME=" + t.TempDir(), "GUIDE_STUDIO_STATE=" + store}
	if selfCheck {
		cmd.Env = append(cmd.Env, "GUIDE_STUDIO_SELF_CHECK=1")
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	var exit *exec.ExitError
	status := 0
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil || !errors.As(err, &exit) {
			t.Fatalf("run studio: %v\n%s%s", err, stdout.String(), stderr.String())
		}
		status = exit.ExitCode()
	}
	return stdout.String(), stderr.String(), status
}

func checkReference(t *testing.T, excerpts ...string) {
	t.Helper()
	data, err := os.ReadFile("../../docs/reference.md")
	if err != nil {
		t.Fatal(err)
	}
	_, section, _ := strings.Cut(string(data), "### cmd/guide-studio\n")
	section, _, _ = strings.Cut(section, "\n### ")
	for _, excerpt := range excerpts {
		if !strings.Contains(section, excerpt) {
			t.Errorf("cmd/guide-studio reference is missing %q", excerpt)
		}
	}
}
