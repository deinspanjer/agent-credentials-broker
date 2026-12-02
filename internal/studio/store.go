package studio

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/deinspanjer/agent-credentials-broker/app"
)

const (
	storeEnv       = "GUIDE_STUDIO_STATE"
	errStorePath   = app.Error("GUIDE_STUDIO_STATE must be an absolute path.")
	errStoreAccess = app.Error("The studio's store can be read by other users. Make its directory readable by you alone.")
	errStoreInside = app.Error("The studio's store must be outside the clone.")
	errStoreOpen   = app.Error("The studio could not open its store.")
)

func defaultStore(home string) string {
	return filepath.Join(home, ".local", "state", "agent-credentials-broker-studio")
}

// ResolveStore chooses the store without opening or creating it.
func ResolveStore() (string, error) {
	if path, set := os.LookupEnv(storeEnv); set {
		if !filepath.IsAbs(path) {
			return "", errStorePath
		}
		return filepath.Clean(path), nil
	}
	if testing.Testing() {
		return "", app.Error("Tests must set GUIDE_STUDIO_STATE to a temporary directory.")
	}
	home, err := os.UserHomeDir()
	if err != nil || !filepath.IsAbs(home) {
		return "", errStoreOpen
	}
	return defaultStore(home), nil
}

// Check by identity so a symlink or case alias cannot point a store into the clone.
// For a store that does not exist yet, check its nearest existing parent.
func checkOutsideClone(path, clone string) error {
	cloneInfo, err := os.Stat(clone)
	if err != nil {
		return errStoreOpen
	}
	for {
		info, err := os.Stat(path)
		if err == nil && os.SameFile(info, cloneInfo) {
			return errStoreInside
		}
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return errStoreOpen
		}
		if err == nil {
			path, err = filepath.EvalSymlinks(path)
			if err != nil {
				return errStoreOpen
			}
		}
		parent := filepath.Dir(path)
		if parent == path {
			return nil
		}
		path = parent
	}
}

func checkStore(path string) error {
	info, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return privateStore(info, err)
}

func privateStore(info os.FileInfo, err error) error {
	if err != nil || !info.IsDir() {
		return errStoreOpen
	}
	if info.Mode().Perm()&0o077 != 0 || info.Sys().(*syscall.Stat_t).Uid != uint32(os.Geteuid()) {
		return errStoreAccess
	}
	return nil
}

// Lock the store directory itself: all starts share the name namespace,
// including starts on different sites or in different clones.
func lockStore(path string) (*os.File, error) {
	if err := checkStore(path); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, errStoreOpen
	}
	if err := os.Mkdir(path, 0o700); err != nil && !errors.Is(err, os.ErrExist) {
		return nil, errStoreOpen
	}
	dir, err := os.Open(path)
	if err != nil {
		return nil, errStoreOpen
	}
	if err := syscall.Flock(int(dir.Fd()), syscall.LOCK_EX); err != nil {
		dir.Close()
		return nil, errStoreOpen
	}
	if err := privateStore(dir.Stat()); err != nil {
		dir.Close()
		return nil, err
	}
	return dir, nil
}
