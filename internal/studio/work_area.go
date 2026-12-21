//go:build studio

package studio

import (
	"bytes"
	"crypto/rand"
	"errors"
	"io/fs"
	"os"

	"github.com/deinspanjer/agent-credentials-broker/app"
	"golang.org/x/sys/unix"
)

const (
	errWorkArea      = app.Error("The work area holds something that the studio did not write. Remove .studio/ and try again.")
	errWorkAreaWrite = app.Error("The studio could not write into the work area.")
)

func openDirAt(parent *os.File, name string, create bool) (*os.File, error) {
	fd := int(parent.Fd())
	if create {
		if err := unix.Mkdirat(fd, name, 0700); err != nil && !errors.Is(err, os.ErrExist) {
			return nil, err
		}
	}
	child, err := unix.Openat(fd, name, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(child), name), nil
}

// A directory descriptor from the clone's root anchors each no-link step.
func openWorkArea(clone string, create bool, parts ...string) (*os.File, error) {
	root, err := os.OpenRoot(clone)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	dir, err := root.Open(".")
	if err != nil {
		return nil, err
	}
	for _, name := range parts {
		child, err := openDirAt(dir, name, create)
		dir.Close()
		if err != nil {
			return nil, err
		}
		dir = child
		if create && name == ".studio" {
			ignores, err := readRegularAt(dir, ".gitignore", 16)
			if err != nil && !errors.Is(err, os.ErrNotExist) {
				dir.Close()
				return nil, err
			}
			if !bytes.Equal(ignores, []byte("*\n")) {
				if err := putFile(dir, ".gitignore", []byte("*\n"), 0); err != nil {
					dir.Close()
					return nil, err
				}
			}
		}
	}
	return dir, nil
}

func workAreaError(err error) error {
	switch {
	case errors.Is(err, unix.ELOOP), errors.Is(err, unix.ENOTDIR),
		errors.Is(err, unix.EISDIR), errors.Is(err, fs.ErrInvalid):
		return errWorkArea
	default:
		return errWorkAreaWrite
	}
}

func putFile(dir *os.File, name string, data []byte, flags uint32) error {
	staged, err := stageFile(dir, data)
	if err != nil {
		return err
	}
	parent := int(dir.Fd())
	defer unix.Unlinkat(parent, staged, 0)
	return unix.RenameatxNp(parent, staged, parent, name, flags)
}

func stageFile(dir *os.File, data []byte) (string, error) {
	stage := ".pending-" + rand.Text()
	parent := int(dir.Fd())
	fd, err := unix.Openat(parent, stage, unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL|unix.O_CLOEXEC, 0600)
	if err != nil {
		return "", err
	}
	file := os.NewFile(uintptr(fd), stage)
	_, writeErr := file.Write(data)
	closeErr := file.Close()
	if err := errors.Join(writeErr, closeErr); err != nil {
		_ = unix.Unlinkat(parent, stage, 0)
		return "", err
	}
	return stage, nil
}
