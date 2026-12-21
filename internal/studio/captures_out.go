//go:build studio

package studio

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"github.com/deinspanjer/agent-credentials-broker/app"
	"golang.org/x/sys/unix"
)

const (
	capturesArea  = "_captures"
	capturesStage = ".pending-captures"
)

type captureRefusal struct {
	File       string    `json:"file"`
	Findings   []Finding `json:"findings,omitempty"`
	Unreadable bool      `json:"unreadable,omitempty"`
}

type capturesOut struct {
	Written int              `json:"written"`
	Path    string           `json:"path"`
	Refused []captureRefusal `json:"refused"`
}

func (s library) writeCapturesOut(json.RawMessage) (any, error) {
	s.tools.mu.Lock()
	defer s.tools.mu.Unlock()
	w, _ := s.windows.currentSite(false)
	if w == nil {
		return nil, app.Error("Open a site, draft, or guide first.")
	}
	<-w.ready
	if w.window == nil || w.window.Closed() || w.view.Site == "" {
		return nil, errOffSite
	}
	site := w.view.Site
	parts := []string{".studio", "handoff", site}
	if old, err := openWorkArea(s.clone, false, append(parts, capturesArea)...); err == nil {
		old.Close()
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, workAreaError(err)
	}

	root, err := os.OpenRoot(s.store)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, errCaptureStore
	}
	var source *os.Root
	if root != nil {
		defer root.Close()
		source, err = openCaptureSite(root, site)
		if err != nil {
			return nil, err
		}
		if source != nil {
			defer source.Close()
		}
	}
	saved, err := readFlow(source)
	if err != nil {
		return nil, err
	}
	parent, err := openWorkArea(s.clone, true, parts...)
	if err != nil {
		return nil, workAreaError(err)
	}
	defer parent.Close()

	// Both studios can export. Serialize only this checkout's site area
	// so either studio can recover the staging directory after a crash.
	fd := int(parent.Fd())
	if err := unix.Flock(fd, unix.LOCK_EX); err != nil {
		return nil, errWorkAreaWrite
	}
	if err := removeAreaTree(parent, capturesStage); err != nil {
		return nil, workAreaError(err)
	}
	stage, err := openDirAt(parent, capturesStage, true)
	if err != nil {
		return nil, workAreaError(err)
	}
	defer stage.Close()
	defer func() { _ = removeAreaTree(parent, capturesStage) }()

	result := capturesOut{Path: filepath.Join(append(parts, capturesArea)...), Refused: []captureRefusal{}}
	filtered := flow{Captures: []capture{}}
	personal := s.tools.personal(site)
	for _, entry := range saved.Captures {
		data, err := readRegular(source, entry.File)
		hits := entry.findings(personal)
		if err == nil {
			hits = append(hits, Leaks("capture", string(data), personal)...)
		}
		if err != nil || len(hits) != 0 {
			result.Refused = append(result.Refused, captureRefusal{File: entry.File, Findings: hits, Unreadable: err != nil})
			continue
		}
		if err := putFile(stage, entry.File, data, unix.RENAME_EXCL); err != nil {
			return nil, workAreaError(err)
		}
		filtered.Captures = append(filtered.Captures, entry)
	}
	manifest, err := json.MarshalIndent(filtered, "", "  ")
	if err != nil {
		return nil, errWorkAreaWrite
	}
	if err := putFile(stage, "captures.json", append(manifest, '\n'), unix.RENAME_EXCL); err != nil {
		return nil, workAreaError(err)
	}
	var flags uint32 = unix.RENAME_EXCL
	if old, err := openDirAt(parent, capturesArea, false); err == nil {
		old.Close()
		flags = unix.RENAME_SWAP
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, workAreaError(err)
	}
	if err := unix.RenameatxNp(fd, capturesStage, fd, capturesArea, flags); err != nil {
		return nil, workAreaError(err)
	}
	if flags == unix.RENAME_SWAP {
		if err := removeAreaTree(parent, capturesStage); err != nil {
			return nil, workAreaError(err)
		}
	}
	result.Written = len(filtered.Captures)
	return result, nil
}

// Remove an unpublished directory or the directory moved out by a swap.
// No link inside it can make cleanup leave the opened parent.
func removeAreaTree(parent *os.File, name string) error {
	dir, err := openDirAt(parent, name, false)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if errors.Is(err, unix.ENOTDIR) || errors.Is(err, unix.ELOOP) {
		return unix.Unlinkat(int(parent.Fd()), name, 0)
	}
	if err != nil {
		return err
	}
	defer dir.Close()
	entries, err := dir.ReadDir(-1)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if err := removeAreaTree(dir, entry.Name()); err != nil {
			return err
		}
	}
	return unix.Unlinkat(int(parent.Fd()), name, unix.AT_REMOVEDIR)
}
