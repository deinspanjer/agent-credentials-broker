//go:build studio

package studio

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestResolveStore(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("GUIDE_STUDIO_STATE", "relative")
	if _, err := ResolveStore(); !errors.Is(err, errStorePath) {
		t.Fatalf("relative store: %v", err)
	}

	store := filepath.Join(t.TempDir(), "store")
	t.Setenv("GUIDE_STUDIO_STATE", store)
	if path, err := ResolveStore(); err != nil || path != store {
		t.Fatalf("absolute store: %q, %v", path, err)
	}
	if err := os.Unsetenv("GUIDE_STUDIO_STATE"); err != nil {
		t.Fatal(err)
	}
	if path, err := ResolveStore(); err == nil || path != "" {
		t.Fatalf("test reached the default: %q, %v", path, err)
	}
	if got := defaultStore("/fixture/home"); got != "/fixture/home/.local/state/agent-credentials-broker-studio" {
		t.Fatalf("default store: %q", got)
	}
}

func TestStudioRefusesSharedStoreWithoutChanges(t *testing.T) {
	clone := makeClone(t)
	for _, tc := range []struct {
		name string
		mode os.FileMode
	}{{"readable by others", 0o755}, {"writable by group", 0o770}} {
		t.Run(tc.name, func(t *testing.T) {
			store := t.TempDir()
			marker := filepath.Join(store, "existing")
			writeFixture(t, marker, "unchanged")
			if err := os.Chmod(store, tc.mode); err != nil {
				t.Fatal(err)
			}
			if _, err := NewControls(clone, store, false, time.After, new(workRecorder).open); !errors.Is(err, errStoreAccess) {
				t.Fatalf("shared store: %v", err)
			}
			info, err := os.Stat(store)
			if err != nil || info.Mode().Perm() != tc.mode {
				t.Fatalf("store permissions changed: %v, %v", info, err)
			}
			entries, err := os.ReadDir(store)
			if err != nil || len(entries) != 1 || entries[0].Name() != "existing" {
				t.Fatalf("store contents changed: %v, %v", entries, err)
			}
			data, err := os.ReadFile(marker)
			if err != nil || string(data) != "unchanged" {
				t.Fatalf("existing file changed: %q, %v", data, err)
			}
		})
	}
}

func TestStudioRefusesAStoreInsideTheClone(t *testing.T) {
	clone := makeClone(t)
	alias := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(clone, alias); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{clone, filepath.Join(clone, "new", "store"), filepath.Join(alias, "new", "store")} {
		if _, err := NewControls(clone, path, false, time.After, new(workRecorder).open); !errors.Is(err, errStoreInside) {
			t.Errorf("store %q: %v", path, err)
		}
	}
	if _, err := os.Stat(filepath.Join(clone, "new")); !os.IsNotExist(err) {
		t.Fatalf("refusal touched the clone: %v", err)
	}
}
