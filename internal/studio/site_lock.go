package studio

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"syscall"

	"github.com/deinspanjer/agent-credentials-broker/app"
	"golang.org/x/sys/unix"
)

const errOpenElsewhere = app.Error("This site is open in another studio. Go back to Home there, or quit it, first.")
const errSiteLockChanged = app.Error("The studio's store changed. Go back to Home, then open the site again.")

type siteOwner struct {
	Checkout string `json:"checkout"`
	PID      int    `json:"pid"`
}

func (w *workWindows) lockSite(site string, create bool) (*os.File, *siteOwner, error) {
	if site == "" || w.store == "" {
		return nil, nil, nil
	}
	store, err := openStudioStore(w.store, w.clone, create)
	if err != nil || store == nil {
		return nil, nil, err
	}
	defer store.close()
	sites, err := captureDir(store.root, "sites")
	if err != nil {
		return nil, nil, err
	}
	defer sites.Close()
	dir, err := captureDir(sites, site)
	if err != nil {
		return nil, nil, err
	}
	defer dir.Close()
	parent, err := dir.Open(".")
	if err != nil {
		return nil, nil, errStoreOpen
	}
	defer parent.Close()
	fd, err := unix.Openat(int(parent.Fd()), "open", unix.O_RDWR|unix.O_CREAT|unix.O_CLOEXEC|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0600)
	if err != nil {
		return nil, nil, errStoreOpen
	}
	f := os.NewFile(uintptr(fd), "open")
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&077 != 0 ||
		info.Sys().(*syscall.Stat_t).Uid != uint32(os.Geteuid()) {
		f.Close()
		return nil, nil, errStoreAccess
	}
	if err := unix.Flock(fd, unix.LOCK_EX|unix.LOCK_NB); err != nil {
		defer f.Close()
		if !errors.Is(err, unix.EWOULDBLOCK) {
			return nil, nil, errStoreOpen
		}
		var owner siteOwner
		data, err := io.ReadAll(io.LimitReader(f, 65536))
		if err != nil || json.Unmarshal(data, &owner) != nil || owner.PID < 1 || !filepath.IsAbs(owner.Checkout) {
			owner = siteOwner{}
		}
		return nil, &owner, nil
	}
	owner, _ := json.Marshal(siteOwner{w.clone, os.Getpid()})
	if _, err := f.WriteAt(owner, 0); err != nil || f.Truncate(int64(len(owner))) != nil {
		f.Close()
		return nil, nil, errStoreOpen
	}
	return f, nil, nil
}

// Actions hold pageTools.mu, so at most one store write can be admitted in
// a work window. The descriptor outlives native close if that write remains.
func (w *workWindows) beginWrite(current *workWindow) (func(), error) {
	w.mu.Lock()
	if w.current() != current || current.closeRequested || current.view.Site == "" {
		w.mu.Unlock()
		return nil, errOffSite
	}
	current.writing = true
	w.mu.Unlock()
	end := func() {
		w.mu.Lock()
		defer w.mu.Unlock()
		current.writing = false
		if w.active != current || current.closeRequested {
			current.releaseSite()
		}
	}
	if err := w.ensureSite(current, false); err != nil {
		end()
		return nil, err
	}
	return end, nil
}

func (w *workWindows) ensureSite(current *workWindow, create bool) error {
	w.mu.Lock()
	held := current.siteLock != nil
	w.mu.Unlock()
	if held {
		return nil
	}
	lock, owner, err := w.lockSite(current.view.Site, create)
	if err != nil {
		return err
	}
	w.mu.Lock()
	previous := current.view.OpenElsewhere
	current.siteLock, current.view.OpenElsewhere = lock, owner
	w.mu.Unlock()
	if (previous == nil) != (owner == nil) || (owner != nil && previous != nil && *owner != *previous) {
		current.window.PanelChanged()
	}
	if owner != nil {
		return errOpenElsewhere
	}
	return nil
}

func (w *workWindows) storeForWrite(current *workWindow) (*lockedStore, error) {
	if err := w.ensureSite(current, true); err != nil {
		return nil, err
	}
	store, err := lockStore(w.store, w.clone, false)
	if err != nil {
		return nil, err
	}
	if store == nil {
		return nil, errSiteLockChanged
	}
	w.mu.Lock()
	lock := current.siteLock
	w.mu.Unlock()
	// The configured path can now resolve to a restored store. Compare the
	// actual lock file with the one in the store this action would write.
	if lock != nil {
		info, err := lock.Stat()
		path, pathErr := store.root.Lstat(filepath.Join("sites", current.view.Site, "open"))
		if err == nil && pathErr == nil && os.SameFile(info, path) {
			return store, nil
		}
	}
	store.close()
	return nil, errSiteLockChanged
}

// The caller holds workWindows.mu.
func (current *workWindow) releaseSite() {
	if current.siteLock != nil {
		current.siteLock.Close()
		current.siteLock = nil
	}
}
