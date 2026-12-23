//go:build studio

package studio

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/deinspanjer/agent-credentials-broker/app"
	"github.com/deinspanjer/agent-credentials-broker/internal/guide"
	"golang.org/x/sys/unix"
)

const (
	errNameInUse    = app.Error("A guide or a draft already has this name.")
	errDraftWrite   = app.Error("The studio could not start the draft.")
	errExploreFirst = app.Error("Explore a site before starting a guide.")
)

var nonNameCharacter = regexp.MustCompile(`[^a-z0-9]`)

type proposal struct {
	Site string `json:"site"`
	Name string `json:"name"`
}

func (s library) explore(body json.RawMessage) (any, error) {
	var request struct{ Address string }
	if json.Unmarshal(body, &request) != nil {
		return nil, errHTTPS
	}
	address, err := TypedAddress(request.Address)
	if err != nil {
		return nil, err
	}
	site, err := addressSite(address)
	if err != nil {
		return nil, err
	}
	if err := s.show(Work{
		Kind: "site", Site: site,
		Recipe: &guide.Recipe{Title: site, Origin: "https://" + site, Open: address},
	}, nil, nil); err != nil {
		return nil, err
	}
	host, _, _ := strings.Cut(site, ":")
	labels := strings.Split(host, ".")
	label := labels[0]
	if len(labels) > 1 {
		label = labels[len(labels)-2]
	}
	return proposal{Site: site, Name: nonNameCharacter.ReplaceAllString(label, "-") + "-"}, nil
}

func (s library) startDraft(body json.RawMessage) (any, error) {
	var request struct{ Name string }
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&request) != nil || !namePattern.MatchString(request.Name) {
		return nil, errName
	}
	s.tools.mu.Lock()
	defer s.tools.mu.Unlock()
	w := s.windows.explored()
	if w == nil {
		return nil, errExploreFirst
	}
	site, name := w.view.Site, request.Name
	end, err := s.windows.beginWrite(w)
	if err != nil {
		return nil, err
	}
	defer end()
	if err := s.checkWrittenName(name); err != nil {
		return nil, err
	}
	// A draft name is a sequence of hyphen-delimited parts, unlike a
	// captured identifier. Use the same site-specific values that the
	// panel shows as active and that the writer checks in the draft text.
	personal := s.tools.personal(site)
	nameHits := draftNameFindings("draft name", 1, name, personal)
	if len(nameHits) > 0 {
		return map[string]any{"findings": nameHits}, nil
	}
	document := struct {
		Name   string     `json:"name"`
		Origin string     `json:"origin"`
		Steps  []struct{} `json:"steps"`
	}{Name: name, Origin: "https://" + site, Steps: []struct{}{}}
	data, err := json.MarshalIndent(document, "", "  ")
	if err != nil {
		return nil, errDraftWrite
	}
	if hits := Leaks("draft", string(data), personal); len(hits) > 0 {
		return map[string]any{"findings": hits}, nil
	}
	data = append(data, '\n')
	file, ok := parseRecipeFile(data)
	if !ok || file.site == "" {
		return nil, errDraftWrite
	}
	lock, err := s.windows.storeForWrite(w)
	if err != nil {
		return nil, err
	}
	defer lock.close()
	if s.windows.explored() != w {
		return nil, errExploreFirst
	}
	if err := s.startDraftLocked(lock, site, name, data); err != nil {
		return nil, err
	}
	work, outline := file.work("draft", name)
	s.windows.mu.Lock()
	if s.windows.current() != w || w.closeRequested {
		// The draft was saved, but the author has since left this window.
		s.windows.mu.Unlock()
		return nil, nil
	}
	w.view.Kind, w.view.outline, w.recipe = work.Kind, outline, work.Recipe
	w.setPageValues(work.Values)
	w.recipeDigest = recipeDigest(data)
	w.view.Failures, w.view.Runs = work.failures, len(work.Recipe.Steps) != 0
	w.view.Handoff = recipeHandoffPath(site, name)
	s.windows.mu.Unlock()
	s.tools.clearPick()
	w.window.Reload(work.Recipe, testValues())
	return nil, nil
}

func (s library) startDraftLocked(lock *lockedStore, site, name string, data []byte) error {
	if err := lock.check(s.store); err != nil {
		return err
	}
	current, err := s.snapshot(lock.root)
	if err != nil {
		return err
	}
	if slices.ContainsFunc(current.Drafts, func(item entry) bool { return strings.EqualFold(item.Name, name) }) {
		return errNameInUse
	}
	if err := s.checkWrittenName(name); err != nil {
		return err
	}
	if err := lock.check(s.store); err != nil {
		return err
	}
	dir, err := draftSiteForWrite(lock.root, site)
	if err != nil {
		return err
	}
	defer dir.Close()
	if err := lock.writeDraft(s.store, dir, name, bytes.NewReader(data), nil); err != nil {
		return err
	}
	return nil
}

func (s library) checkWrittenName(name string) error {
	dir, err := openCatalog(s.clone, "guides")
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return errGuides
	}
	defer dir.Close()
	if _, err := dir.Lstat(name + ".json"); err == nil {
		return errNameInUse
	} else if !errors.Is(err, os.ErrNotExist) {
		return errGuides
	}
	return nil
}

func draftSiteForWrite(store *os.Root, site string) (*os.Root, error) {
	if err := store.Mkdir("drafts", 0o700); err != nil && !errors.Is(err, os.ErrExist) {
		return nil, errDraftWrite
	}
	drafts, err := openDirectory(store, "drafts")
	if err != nil {
		return nil, errDraftWrite
	}
	defer drafts.Close()
	siteDir, err := openDraftKey(drafts, site)
	if errors.Is(err, os.ErrNotExist) {
		if err := drafts.Mkdir(site, 0o700); err != nil {
			return nil, errDraftWrite
		}
		siteDir, err = openDirectory(drafts, site)
	}
	if err != nil {
		return nil, errDraftRead
	}
	return siteDir, nil
}

func (store *lockedStore) writeDraft(configuredPath string, site *os.Root, name string, content io.Reader, base []byte) error {
	dest, err := site.Open(".")
	if err != nil {
		return errDraftWrite
	}
	defer dest.Close()
	// A crash can leave a temporary directory, but it is outside drafts/.
	stage := ".draft-" + rand.Text()
	if err := store.root.Mkdir(stage, 0o700); err != nil {
		return errDraftWrite
	}
	recipe := filepath.Join(stage, "recipe.json")
	defer func() {
		store.root.Remove(filepath.Join(stage, "base.json"))
		store.root.Remove(recipe)
		store.root.Remove(stage)
	}()
	file, err := store.root.OpenFile(recipe, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return errDraftWrite
	}
	_, writeErr := io.Copy(file, content)
	closeErr := file.Close()
	if writeErr != nil || closeErr != nil {
		return errDraftWrite
	}
	if len(base) != 0 {
		baseFile, err := store.root.OpenFile(filepath.Join(stage, "base.json"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			return errDraftWrite
		}
		_, writeErr := baseFile.Write(base)
		if closeErr := baseFile.Close(); writeErr != nil || closeErr != nil {
			return errDraftWrite
		}
	}
	if err := store.check(configuredPath); err != nil {
		return err
	}
	// Publish relative to the opened directories and never replace a draft,
	// even when another program has created an empty destination directory.
	err = unix.RenameatxNp(int(store.dir.Fd()), stage, int(dest.Fd()), name, unix.RENAME_EXCL)
	if errors.Is(err, os.ErrExist) {
		return errNameInUse
	}
	if err != nil {
		return errDraftWrite
	}
	return nil
}
