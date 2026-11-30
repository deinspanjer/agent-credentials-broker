package config

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func stateFixture(t *testing.T) (dir, path string) {
	t.Helper()
	dir = filepath.Join(t.TempDir(), "state")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	return dir, filepath.Join(dir, "config.json")
}

func write(t *testing.T, path, data string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
}

func contents(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

var valid = draft(`"githubIdentities":{"work":{"login":"owner","credential":"daily"}}`)

func TestReadAValidFile(t *testing.T) {
	_, path := stateFixture(t)
	write(t, path, valid)
	got := Read(path)
	if !got.Exists || len(got.Failures) != 0 || got.Hash != Hash([]byte(valid)) || string(got.Data) != valid {
		t.Fatalf("unexpected read: %+v", got)
	}
	if len(got.Config.Isles) != 1 || got.Config.Isles[0].ID() != "keeper/work" || got.Config.Isles[0].Fields["daily"] != `{"custom":"Daily"}` ||
		got.Config.GitHubIdentities["work"].Credential != "daily" {
		t.Fatalf("unexpected configuration: %+v", got.Config)
	}
}

func TestReadKeepsIsleOrder(t *testing.T) {
	_, path := stateFixture(t)
	write(t, path, `{"stores":{"onepassword":{"isles":{"z":{"serviceAccount":true,"fields":{"c":"op://V/I/F"}}}},
		"keeper":{"isles":{"b":{"fields":{"a":{"custom":"A"}}},"a":{"leaseHours":2,"fields":{"b":{"custom":"B"}}}}}}}`)
	got := Read(path)
	var ids []string
	for _, isle := range got.Config.Isles {
		ids = append(ids, isle.ID())
	}
	if !slices.Equal(ids, []string{"onepassword/z", "keeper/b", "keeper/a"}) || got.Config.Isles[2].LeaseHours != 2 {
		t.Fatalf("isles %v", ids)
	}
}

func TestReadAnInvalidFileReturnsNoContents(t *testing.T) {
	_, path := stateFixture(t)
	write(t, path, draft(`"EXAMPLE_KEY":"`+private+`"`))
	got := Read(path)
	if !got.Exists || got.Config != nil || got.Data != nil || got.Hash != "" ||
		!slices.Equal(lines(got.Failures), []string{"unknown-setting EXAMPLE_KEY"}) {
		t.Fatalf("unexpected read: %+v", got)
	}
}

func TestReadNoFile(t *testing.T) {
	_, path := stateFixture(t)
	if got := Read(path); got.Exists || got.Config != nil || got.Failures != nil {
		t.Fatalf("unexpected read: %+v", got)
	}
}

func TestSave(t *testing.T) {
	other := strings.Replace(valid, `"owner"`, `"other-owner"`, 1)
	t.Run("the current hash replaces the file", func(t *testing.T) {
		_, path := stateFixture(t)
		write(t, path, valid)
		hash, failures, err := Save(path, []byte(other), Read(path).Hash)
		if err != nil || failures != nil || hash != Hash([]byte(other)) || contents(t, path) != other {
			t.Fatal(hash, failures, err)
		}
		if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0600 {
			t.Fatal("saved file is not private", err)
		}
	})
	t.Run("an old hash keeps another program's write", func(t *testing.T) {
		_, path := stateFixture(t)
		write(t, path, valid)
		old := Read(path).Hash
		third := strings.Replace(valid, `"owner"`, `"third"`, 1)
		if _, _, err := Save(path, []byte(third), old); err != nil {
			t.Fatal(err)
		}
		if _, _, err := Save(path, []byte(other), old); !errors.Is(err, ErrChanged) || contents(t, path) != third {
			t.Fatal("a save over another write was not refused", err)
		}
	})
	t.Run("a failed check leaves the file", func(t *testing.T) {
		_, path := stateFixture(t)
		write(t, path, valid)
		_, failures, err := Save(path, []byte(draft(`"leaseHours":0`)), Read(path).Hash)
		if err != nil || !slices.Equal(lines(failures), []string{"lease-hours leaseHours"}) || contents(t, path) != valid {
			t.Fatal(failures, err)
		}
	})
	t.Run("a first save creates the file", func(t *testing.T) {
		dir, path := stateFixture(t)
		hash, failures, err := Save(path, []byte(valid), "")
		if err != nil || failures != nil || hash != Hash([]byte(valid)) || contents(t, path) != valid {
			t.Fatal(hash, failures, err)
		}
		if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0600 {
			t.Fatal("saved file is not private", err)
		}
		if entries, _ := os.ReadDir(dir); len(entries) != 2 {
			t.Fatal("save left more than config.json and config.lock", entries)
		}
	})
	t.Run("a first save refuses an existing file", func(t *testing.T) {
		_, path := stateFixture(t)
		write(t, path, valid)
		if _, _, err := Save(path, []byte(other), ""); !errors.Is(err, ErrChanged) || contents(t, path) != valid {
			t.Fatal("a first save replaced an existing file", err)
		}
	})
	t.Run("a hash for a file that is gone", func(t *testing.T) {
		_, path := stateFixture(t)
		if _, _, err := Save(path, []byte(other), Hash([]byte(valid))); !errors.Is(err, ErrChanged) {
			t.Fatal("a save recreated a removed file", err)
		}
	})
	t.Run("a state directory with mode 0755 is refused", func(t *testing.T) {
		dir, path := stateFixture(t)
		write(t, path, valid)
		if err := os.Chmod(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if _, _, err := Save(path, []byte(other), Read(path).Hash); !errors.Is(err, ErrStateDir) || contents(t, path) != valid {
			t.Fatal("an open state directory was accepted", err)
		}
	})
	t.Run("a symbolic link to the state directory is refused", func(t *testing.T) {
		dir, _ := stateFixture(t)
		link := filepath.Join(t.TempDir(), "link")
		if err := os.Symlink(dir, link); err != nil {
			t.Fatal(err)
		}
		if _, _, err := Save(filepath.Join(link, "config.json"), []byte(valid), ""); !errors.Is(err, ErrStateDir) {
			t.Fatal("a linked state directory was accepted", err)
		}
	})
}
