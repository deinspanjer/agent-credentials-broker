package studio

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/deinspanjer/agent-credentials-broker/app"
	"golang.org/x/sys/unix"
)

func openDirectory(root *os.Root, name string) (*os.Root, error) {
	info, err := root.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fs.ErrInvalid
	}
	return root.OpenRoot(name)
}

func readRegular(dir *os.Root, name string) ([]byte, error) {
	if name == "." || name == ".." || name != filepath.Base(name) {
		return nil, fs.ErrInvalid
	}
	parent, err := dir.Open(".")
	if err != nil {
		return nil, err
	}
	defer parent.Close()
	return readRegularAt(parent, name, 0)
}

func readRegularAt(parent *os.File, name string, limit int64) ([]byte, error) {
	if name == "." || name == ".." || name != filepath.Base(name) {
		return nil, fs.ErrInvalid
	}
	// An editor can replace the file while we open it. Check the descriptor
	// and don't wait for a pipe or follow a link in the last path segment.
	fd, err := unix.Openat(int(parent.Fd()), name, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	file := os.NewFile(uintptr(fd), name)
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fs.ErrInvalid
	}
	if limit > 0 {
		return io.ReadAll(io.LimitReader(file, limit+1))
	}
	return io.ReadAll(file)
}

const (
	storeEnv        = "GUIDE_STUDIO_STATE"
	errStorePath    = app.Error("GUIDE_STUDIO_STATE must be an absolute path.")
	errStoreAccess  = app.Error("The studio's store can be read by other users. Make its directory readable by you alone.")
	errStoreInside  = app.Error("The studio's store must be outside the clone.")
	errStoreOpen    = app.Error("The studio could not open its store.")
	errStoreChanged = app.Error("The studio's store changed while starting the draft. Try again.")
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

// Resolve the existing part of the path, then check by identity so a symlink
// or a case alias cannot point a store into the clone.
func resolveOutsideClone(path, clone string) (string, error) {
	cloneInfo, err := os.Stat(clone)
	if err != nil {
		return "", errStoreOpen
	}
	ancestor := path
	var resolved string
	for {
		real, err := filepath.EvalSymlinks(ancestor)
		if err == nil {
			suffix, err := filepath.Rel(ancestor, path)
			if err != nil {
				return "", errStoreOpen
			}
			resolved = filepath.Join(real, suffix)
			ancestor = real
			break
		}
		parent := filepath.Dir(ancestor)
		if parent == ancestor || !errors.Is(err, os.ErrNotExist) {
			return "", errStoreOpen
		}
		ancestor = parent
	}
	for {
		info, err := os.Stat(ancestor)
		if err != nil {
			return "", errStoreOpen
		}
		if os.SameFile(info, cloneInfo) {
			return "", errStoreInside
		}
		parent := filepath.Dir(ancestor)
		if parent == ancestor {
			return resolved, nil
		}
		ancestor = parent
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

type lockedStore struct {
	root *os.Root
	dir  *os.File
}

func (store *lockedStore) close() {
	store.dir.Close()
	store.root.Close()
}

func (store *lockedStore) check(path string) error {
	info, err := store.dir.Stat()
	if err := privateStore(info, err); err != nil {
		return err
	}
	// Check the configured path for replacement, but never use it for a write.
	current, err := os.Stat(path)
	if err != nil || !os.SameFile(info, current) {
		return errStoreChanged
	}
	return nil
}

// Lock the open store directory itself: all starts share the name namespace,
// including starts on different sites or in different clones.
func lockStore(path, clone string, create bool) (*lockedStore, error) {
	store, err := openStudioStore(path, clone, create)
	if err != nil || store == nil {
		return store, err
	}
	if err := syscall.Flock(int(store.dir.Fd()), syscall.LOCK_EX); err != nil {
		store.close()
		return nil, errStoreOpen
	}
	return store, nil
}

func openStudioStore(path, clone string, create bool) (*lockedStore, error) {
	resolved, err := resolveOutsideClone(path, clone)
	if err != nil {
		return nil, err
	}
	info, err := os.Lstat(resolved)
	if errors.Is(err, os.ErrNotExist) {
		if !create {
			return nil, nil
		}
		if err := os.MkdirAll(filepath.Dir(resolved), 0o755); err != nil {
			return nil, errStoreOpen
		}
		if err := os.Mkdir(resolved, 0o700); err != nil && !errors.Is(err, os.ErrExist) {
			return nil, errStoreOpen
		}
		info, err = os.Lstat(resolved)
	}
	if err := privateStore(info, err); err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(resolved)
	if err != nil {
		return nil, errStoreOpen
	}
	dir, err := root.Open(".")
	if err != nil {
		root.Close()
		return nil, errStoreOpen
	}
	store := &lockedStore{root: root, dir: dir}
	opened, err := dir.Stat()
	if err != nil || !os.SameFile(info, opened) {
		store.close()
		return nil, errStoreChanged
	}
	return store, nil
}
