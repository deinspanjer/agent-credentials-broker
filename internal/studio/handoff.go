//go:build studio

package studio

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strings"

	"github.com/deinspanjer/agent-credentials-broker/app"
	"golang.org/x/sys/unix"
)

const (
	errOpenRecipe     = app.Error("Open a draft or a guide first.")
	errHandoffMissing = app.Error("No file to take in. Write the recipe out first.")
	errHandoffSize    = app.Error("The file is larger than a recipe can be.")
	errHandoffName    = app.Error("The file names another guide or site.")
	errGuideHasDraft  = app.Error("This guide has a draft. Open the draft to take a file in.")
	errHandoffBase    = app.Error("Write the guide out first, then take the file in.")
	maxRecipeSize     = 1 << 20
)

func recipeDigest(data []byte) string {
	sum := sha256.Sum256(data)
	return "sha256:" + hex.EncodeToString(sum[:])
}

func readBase(data []byte) (*recipeBase, bool) {
	var doc struct {
		Version json.RawMessage
		Digest  string
	}
	if json.Unmarshal(data, &doc) != nil || len(doc.Version) == 0 {
		return nil, false
	}
	var version *int
	if json.Unmarshal(doc.Version, &version) != nil || (version != nil && *version < 1) {
		return nil, false
	}
	raw, has := strings.CutPrefix(doc.Digest, "sha256:")
	decoded, err := hex.DecodeString(raw)
	if !has || err != nil || len(decoded) != sha256.Size {
		return nil, false
	}
	return &recipeBase{version, strings.ToLower(doc.Digest)}, true
}

func (s library) recipeWork() (*workWindow, error) {
	w, _ := s.windows.currentSite(false)
	if w == nil {
		return nil, errOpenRecipe
	}
	<-w.ready
	if w.window == nil || w.window.Closed() || w.view.Kind == "site" || w.view.Site == "" {
		return nil, errOpenRecipe
	}
	return w, nil
}

func (s library) readWorkRecipe(view workView) ([]byte, error) {
	if view.Kind == "guide" {
		return s.readOpenGuide(view.Name)
	}
	dir, err := openCatalog(s.store, "drafts")
	if err != nil {
		return nil, errDraftRead
	}
	defer dir.Close()
	draftDir, _, err := findDraftDir(dir, view.Site, view.Name)
	if err != nil {
		return nil, err
	}
	defer draftDir.Close()
	return readRegular(draftDir, "recipe.json")
}

func checkHandoffRecipe(view workView, data []byte, personal []Personal, mode fieldMode) (recipeFile, any, error) {
	file, ok := parseRecipeFile(data)
	if !ok {
		failures := make([]workFailure, 0, len(file.failures))
		for _, f := range file.failures {
			failures = append(failures, workFailure{Owner: "The recipe", Place: failurePlace(problemPath(f.Path)), Text: f.Text})
		}
		return file, map[string]any{"failures": failures}, nil
	}
	if file.recipe.Name != view.Name || file.site != view.Site {
		return file, nil, errHandoffName
	}
	if findings := recipeLeaks(string(data), personal, mode); len(findings) != 0 {
		return file, map[string]any{"findings": findings}, nil
	}
	return file, nil, nil
}

func (s library) writeRecipeOut(body json.RawMessage) (any, error) {
	var request struct{ Replace bool }
	if len(body) != 0 && json.Unmarshal(body, &request) != nil {
		return nil, errWorkAreaWrite
	}
	s.tools.mu.Lock()
	defer s.tools.mu.Unlock()
	w, err := s.recipeWork()
	if err != nil {
		return nil, err
	}
	view := w.view
	data, err := s.readWorkRecipe(view)
	if err != nil {
		if view.Kind == "guide" {
			return nil, errNotRecipe
		}
		return nil, errDraftRead
	}
	file, refusal, err := checkHandoffRecipe(view, data, s.tools.personal(view.Site), contentField)
	if refusal != nil || err != nil {
		return refusal, err
	}
	parts := recipeHandoffParts(view.Site, view.Name)
	dir, err := openWorkArea(s.clone, false, parts...)
	var existing []byte
	if err == nil {
		existing, err = readRegularAt(dir, "recipe.json", 0)
		if view.Kind == "guide" {
			if _, baseErr := readRegularAt(dir, "base.json", maxRecipeSize); baseErr != nil && !errors.Is(baseErr, os.ErrNotExist) {
				dir.Close()
				return nil, workAreaError(baseErr)
			}
		}
		dir.Close()
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, workAreaError(err)
	}
	if existing != nil && !bytes.Equal(existing, data) && !request.Replace {
		return map[string]bool{"differs": true}, nil
	}
	dir, err = openWorkArea(s.clone, true, parts...)
	if err != nil {
		return nil, workAreaError(err)
	}
	defer dir.Close()
	if view.Kind == "guide" {
		var version *int
		if file.recipe.Version > 0 {
			v := file.recipe.Version
			version = &v
		}
		base, _ := json.Marshal(recipeBase{version, recipeDigest(data)})
		if err := putFile(dir, "base.json", append(base, '\n'), 0); err != nil {
			return nil, workAreaError(err)
		}
	}
	if !bytes.Equal(existing, data) {
		var flags uint32 = unix.RENAME_EXCL
		if request.Replace {
			flags = 0
		}
		if err := putFile(dir, "recipe.json", data, flags); err != nil {
			if !request.Replace && errors.Is(err, os.ErrExist) {
				return map[string]bool{"differs": true}, nil
			}
			return nil, workAreaError(err)
		}
	}
	s.windows.mu.Lock()
	w.view.HandoffDiffers = false
	s.windows.mu.Unlock()
	return map[string]string{"path": recipeHandoffPath(view.Site, view.Name)}, nil
}

func (s library) takeRecipeIn(json.RawMessage) (any, error) {
	s.tools.mu.Lock()
	defer s.tools.mu.Unlock()
	w, err := s.recipeWork()
	if err != nil {
		return nil, err
	}
	end, err := s.windows.beginWrite(w)
	if err != nil {
		return nil, err
	}
	defer end()
	view := w.view
	dir, err := openWorkArea(s.clone, false, recipeHandoffParts(view.Site, view.Name)...)
	if errors.Is(err, os.ErrNotExist) {
		return nil, errHandoffMissing
	}
	if err != nil {
		return nil, workAreaError(err)
	}
	defer dir.Close()
	data, err := readRegularAt(dir, "recipe.json", maxRecipeSize)
	if errors.Is(err, os.ErrNotExist) {
		return nil, errHandoffMissing
	}
	if err != nil {
		return nil, workAreaError(err)
	}
	if len(data) > maxRecipeSize {
		return nil, errHandoffSize
	}
	file, refusal, err := checkHandoffRecipe(view, data, s.tools.personal(view.Site), contentField)
	if refusal != nil || err != nil {
		return refusal, err
	}
	var base *recipeBase
	if view.Kind == "guide" {
		baseData, err := readRegularAt(dir, "base.json", maxRecipeSize)
		var ok bool
		base, ok = readBase(baseData)
		if err != nil || len(baseData) > maxRecipeSize || !ok {
			return nil, errHandoffBase
		}
	}
	lock, err := s.windows.storeForWrite(w)
	if err != nil {
		return nil, err
	}
	defer lock.close()
	unchanged, err := s.saveHandoff(lock, view, data, base, "")
	if err != nil {
		return nil, err
	}
	digest := recipeDigest(data)
	if unchanged && w.recipeDigest == digest {
		s.windows.mu.Lock()
		w.view.HandoffDiffers = false
		s.windows.mu.Unlock()
		return map[string]bool{"unchanged": true}, nil
	}

	work, outline := file.work("draft", view.Name)
	if base == nil {
		base = w.base
	}
	guideData, guideErr := s.readOpenGuide(view.Name)
	notice := compareBase(base, guideData, guideErr)
	s.windows.mu.Lock()
	if s.windows.current() != w || w.closeRequested {
		s.windows.mu.Unlock()
		return nil, nil
	}
	w.base = base
	w.recipeDigest = digest
	w.view.HandoffDiffers = false
	w.replaceRecipe(work, outline, true)
	w.view.Kind, w.view.FileChange = work.Kind, nil
	w.view.Base = notice
	answer := w.snapshot()
	s.windows.mu.Unlock()
	w.window.Reload(work.Recipe, work.Values)
	if unchanged {
		return map[string]bool{"unchanged": true}, nil
	}
	return answer, nil
}

func compareBase(base *recipeBase, data []byte, readErr error) *baseView {
	if base == nil {
		return nil
	}
	view := &baseView{Started: base.Version, Gone: errors.Is(readErr, os.ErrNotExist)}
	if readErr == nil {
		view.Same = recipeDigest(data) == base.Digest
		if file, ok := parseRecipeFile(data); ok && file.recipe.Version > 0 {
			version := file.recipe.Version
			view.Checkout = &version
		}
	}
	return view
}

func (s library) saveHandoff(lock *lockedStore, view workView, data []byte, base *recipeBase, expected string) (bool, error) {
	if err := lock.check(s.store); err != nil {
		return false, err
	}
	if view.Kind == "guide" {
		items, err := listDrafts(lock.root)
		if err != nil {
			return false, err
		}
		if slices.ContainsFunc(items, func(e entry) bool { return strings.EqualFold(e.Name, view.Name) && canonicalSite(e.Site) == view.Site }) {
			return false, errGuideHasDraft
		}
		if slices.ContainsFunc(items, func(e entry) bool { return strings.EqualFold(e.Name, view.Name) }) {
			return false, errNameInUse
		}
		dir, err := draftSiteForWrite(lock.root, view.Site)
		if err != nil {
			return false, err
		}
		defer dir.Close()
		// Only the version and digest belong in the store, not arbitrary
		// text another program added to the handoff's metadata.
		baseData, _ := json.Marshal(base)
		return false, lock.writeDraft(s.store, dir, view.Name, bytes.NewReader(data), append(baseData, '\n'))
	}
	drafts, err := openDirectory(lock.root, "drafts")
	if err != nil {
		return false, errDraftRead
	}
	defer drafts.Close()
	draftDir, _, err := findDraftDir(drafts, view.Site, view.Name)
	if err != nil {
		return false, err
	}
	defer draftDir.Close()
	before, err := readRegular(draftDir, "recipe.json")
	if err != nil {
		return false, errDraftRead
	}
	if expected != "" && recipeDigest(before) != expected {
		return false, errPointRecipeChanged
	}
	if bytes.Equal(before, data) {
		return true, nil
	}
	dest, err := draftDir.Open(".")
	if err != nil {
		return false, errDraftWrite
	}
	defer dest.Close()
	staged, err := stageFile(dest, data)
	if err != nil {
		return false, errDraftWrite
	}
	fd := int(dest.Fd())
	defer unix.Unlinkat(fd, staged, 0)
	if err := lock.check(s.store); err != nil {
		return false, err
	}
	if err := unix.RenameatxNp(fd, staged, fd, "recipe.json", 0); err != nil {
		return false, errDraftWrite
	}
	return false, nil
}
