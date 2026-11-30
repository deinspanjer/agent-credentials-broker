package config

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
)

// ReadResult is one of: no file (Exists false); a configuration that passed
// with its bytes and their SHA-256; or the failures of a file that did not.
type ReadResult struct {
	Exists   bool
	Config   *Config
	Data     []byte
	Hash     string
	Failures []Failure
}

// Read reads and checks config.json. It never returns the contents of a file
// that fails the check.
func Read(path string) ReadResult {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return ReadResult{}
	}
	if err != nil {
		return ReadResult{Exists: true, Failures: []Failure{OpenFailure()}}
	}
	cfg, failures := parse(data)
	if len(failures) > 0 {
		return ReadResult{Exists: true, Failures: failures}
	}
	return ReadResult{Exists: true, Config: cfg, Data: data, Hash: Hash(data)}
}

// OpenFailure is the failure of a config.json that cannot be opened. Read
// returns it for an unreadable file; the daemon also uses it for a missing one.
func OpenFailure() Failure { return failure(ruleConfigOpen, nil) }

// InvalidFailure is the failure of the whole file, for a caller that cannot
// use a configuration that passed.
func InvalidFailure() Failure { return failure(ruleInvalidConfig, nil) }

// Hash is the SHA-256 of a file's bytes, as Read reports it.
func Hash(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

var (
	ErrChanged  = errors.New("config.json changed since it was read; read it again")
	ErrStateDir = errors.New("broker state directory must be owned by this user with mode 0700")
	ErrOpen     = errors.New("cannot open broker config.json")
	ErrWrite    = errors.New("cannot write broker config.json")
)

// Save replaces config.json with draft when the draft passes the check and
// the file's SHA-256 still equals hash. A first save passes "" and succeeds
// only when no file exists. A refused or failed save leaves the file as it
// was. Writers that use Save take turns on STATE/config.lock; a hand edit
// between the read and the rename is caught only up to the rename.
func Save(path string, draft []byte, hash string) (string, []Failure, error) {
	if failures := Check(draft); len(failures) > 0 {
		return "", failures, nil
	}
	dir := filepath.Dir(path)
	if err := stateDir(dir); err != nil {
		return "", nil, ErrStateDir
	}
	lock, err := os.OpenFile(filepath.Join(dir, "config.lock"), os.O_RDWR|os.O_CREATE|syscall.O_NOFOLLOW, 0600)
	if err != nil {
		return "", nil, ErrWrite
	}
	defer lock.Close()
	if syscall.Flock(int(lock.Fd()), syscall.LOCK_EX) != nil {
		return "", nil, ErrWrite
	}
	current, err := os.ReadFile(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		if hash != "" {
			return "", nil, ErrChanged
		}
	case err != nil:
		return "", nil, ErrOpen
	case hash == "" || Hash(current) != hash:
		return "", nil, ErrChanged
	}
	if err := replace(dir, path, draft); err != nil {
		return "", nil, ErrWrite
	}
	return Hash(draft), nil, nil
}

// replace writes data beside path with mode 0600, syncs it, and renames it
// over path.
func replace(dir, path string, data []byte) error {
	f, err := os.CreateTemp(dir, ".config-*.json")
	if err != nil {
		return err
	}
	temp := f.Name()
	_, err = f.Write(data)
	if err == nil {
		err = f.Chmod(0600)
	}
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(temp, path)
	}
	if err != nil {
		_ = os.Remove(temp)
		return err
	}
	if d, err := os.Open(dir); err == nil {
		_ = d.Sync()
		_ = d.Close()
	}
	return nil
}

// stateDir creates a missing state directory and refuses one with another
// owner, another mode, or a symbolic link.
func stateDir(dir string) error {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode().Perm() != 0700 || info.Sys().(*syscall.Stat_t).Uid != uint32(os.Getuid()) {
		return ErrStateDir
	}
	return nil
}
