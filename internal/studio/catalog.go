//go:build studio

package studio

import (
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"os"
	"regexp"
	"slices"
	"strings"

	"github.com/deinspanjer/agent-credentials-broker/app"
)

var (
	namePattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
)

const (
	errName      = app.Error("A guide's name has lowercase letters and digits, in parts joined by single hyphens.")
	errMissing   = app.Error("No guide or draft has this name.")
	errNotRecipe = app.Error("This file is not a recipe.")
	errDraftRead = app.Error("This draft cannot be read.")
	errGuides    = app.Error("The studio could not read the guides.")
	errDrafts    = app.Error("The studio could not read the drafts.")
)

type entry struct {
	Name         string    `json:"name"`
	Site         string    `json:"site,omitempty"`
	Title        string    `json:"title,omitempty"`
	Service      string    `json:"service,omitempty"`
	Version      int       `json:"version,omitempty"`
	StepCount    int       `json:"stepCount"`
	FailureCount int       `json:"failureCount"`
	Problem      app.Error `json:"problem,omitempty"`
}

type state struct {
	Clone         string         `json:"clone"`
	SelfCheck     bool           `json:"selfCheck,omitempty"`
	Guides        []entry        `json:"guides"`
	Drafts        []entry        `json:"drafts"`
	Sites         []string       `json:"sites"`
	CaptureCounts map[string]int `json:"captureCounts"`
}

func (s library) readState(json.RawMessage) (any, error) {
	store, err := os.OpenRoot(s.store)
	if err == nil {
		defer store.Close()
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, errDrafts
	}
	return s.snapshot(store)
}

func (s library) snapshot(store *os.Root) (state, error) {
	guides, err := s.listGuides()
	if err != nil {
		return state{}, err
	}
	drafts, err := listDrafts(store)
	if err != nil {
		return state{}, err
	}
	counts, err := flowCounts(store)
	if err != nil {
		return state{}, err
	}
	result := state{Clone: s.clone, SelfCheck: s.selfCheck, Guides: guides, Drafts: drafts, CaptureCounts: counts}
	result.updateSites()
	return result, nil
}

func (s *state) updateSites() {
	sites := map[string]struct{}{}
	for site := range s.CaptureCounts {
		sites[site] = struct{}{}
	}
	for _, group := range [][]entry{s.Guides, s.Drafts} {
		for _, item := range group {
			if item.Problem == "" && item.Site != "" {
				sites[item.Site] = struct{}{}
			}
		}
	}
	s.Sites = slices.Sorted(maps.Keys(sites))
	if s.Sites == nil {
		s.Sites = []string{}
	}
}

func (s library) listGuides() ([]entry, error) {
	guides := []entry{}
	dir, err := openCatalog(s.clone, "guides")
	if errors.Is(err, os.ErrNotExist) {
		return guides, nil
	}
	if err != nil {
		return nil, errGuides
	}
	defer dir.Close()
	files, err := fs.ReadDir(dir.FS(), ".")
	if err != nil {
		return nil, errGuides
	}
	for _, file := range files {
		if file.IsDir() || !strings.HasSuffix(file.Name(), ".json") {
			continue
		}
		name := strings.TrimSuffix(file.Name(), ".json")
		file, _, err := readGuide(dir, name)
		if err != nil {
			guides = append(guides, entry{Name: name, Problem: errNotRecipe})
			continue
		}
		guides = append(guides, file.entry(name, file.site))
	}
	return guides, nil
}

func listDrafts(store *os.Root) ([]entry, error) {
	drafts := []entry{}
	if store == nil {
		return drafts, nil
	}
	dir, err := openDirectory(store, "drafts")
	if errors.Is(err, os.ErrNotExist) {
		return drafts, nil
	}
	if err != nil {
		return nil, errDrafts
	}
	defer dir.Close()
	sites, err := fs.ReadDir(dir.FS(), ".")
	if err != nil {
		return nil, errDrafts
	}
	for _, site := range sites {
		if !site.IsDir() || !sitePattern.MatchString(strings.ToLower(site.Name())) {
			continue
		}
		items, err := listSiteDrafts(dir, site.Name())
		if err != nil {
			return nil, errDrafts
		}
		drafts = append(drafts, items...)
	}
	return drafts, nil
}

func listSiteDrafts(dir *os.Root, site string) ([]entry, error) {
	siteDir, err := openDirectory(dir, site)
	if err != nil {
		return nil, err
	}
	defer siteDir.Close()
	names, err := fs.ReadDir(siteDir.FS(), ".")
	if err != nil {
		return nil, err
	}
	var drafts []entry
	for _, name := range names {
		if !name.IsDir() || !namePattern.MatchString(strings.ToLower(name.Name())) {
			continue
		}
		item := entry{Name: name.Name(), Site: site, Problem: errDraftRead}
		if site == strings.ToLower(site) && item.Name == strings.ToLower(item.Name) {
			dir, err := openDirectory(siteDir, item.Name)
			if err == nil {
				file, _, err := readDraft(dir, site, item.Name)
				dir.Close()
				if err == nil {
					item = file.entry(item.Name, canonicalSite(site))
				}
			}
		}
		drafts = append(drafts, item)
	}
	return drafts, nil
}

func (s library) openGuide(body json.RawMessage) (any, error) {
	var request struct{ Name string }
	if json.Unmarshal(body, &request) != nil || !namePattern.MatchString(request.Name) {
		return nil, errName
	}
	dir, err := openCatalog(s.clone, "guides")
	if errors.Is(err, os.ErrNotExist) {
		return nil, errMissing
	}
	if err != nil {
		return nil, errGuides
	}
	defer dir.Close()
	file, data, err := readGuide(dir, request.Name)
	if err != nil {
		return nil, err
	}
	work, outline := file.work("guide", request.Name)
	work.recipeDigest = recipeDigest(data)
	work.guideHasDraft, err = s.guideHasDraft(work.Site, work.Name)
	if err != nil {
		return nil, err
	}
	return nil, s.show(work, outline, func(stop <-chan struct{}, current *workWindow) {
		s.watchGuide(stop, current, work.Name, work.Site, data, nil, nil)
	})
}

func (s library) openDraft(body json.RawMessage) (any, error) {
	var request struct{ Site, Name string }
	if json.Unmarshal(body, &request) != nil || !sitePattern.MatchString(request.Site) {
		return nil, errSite
	}
	if !namePattern.MatchString(request.Name) {
		return nil, errName
	}
	dir, err := openCatalog(s.store, "drafts")
	if errors.Is(err, os.ErrNotExist) {
		return nil, errMissing
	}
	if err != nil {
		return nil, errDrafts
	}
	defer dir.Close()
	site := canonicalSite(request.Site)
	draftDir, key, err := findDraftDir(dir, site, request.Name)
	if err != nil {
		return nil, err
	}
	defer draftDir.Close()
	file, draftData, err := readDraft(draftDir, key, request.Name)
	if err != nil {
		return nil, err
	}
	work, outline := file.work("draft", request.Name)
	work.recipeDigest = recipeDigest(draftData)
	baseData, baseErr := readRegular(draftDir, "base.json")
	base, ok := readBase(baseData)
	if baseErr != nil || !ok {
		return nil, s.show(work, outline, nil)
	}
	data, err := s.readOpenGuide(work.Name)
	work.base, work.baseNotice = base, compareBase(base, data, err)
	return nil, s.show(work, outline, func(stop <-chan struct{}, current *workWindow) {
		s.watchGuide(stop, current, work.Name, work.Site, data, err, base)
	})
}

func findDraftDir(dir *os.Root, site, name string) (*os.Root, string, error) {
	draftDir, err := openDraftAtSite(dir, site, name)
	if err != errMissing {
		return draftDir, site, err
	}
	// Stage 2 kept an explicit default port in the directory key and saved
	// origin. Look up those keys without rewriting the store.
	sites, err := fs.ReadDir(dir.FS(), ".")
	if err != nil {
		return nil, "", errDrafts
	}
	for _, entry := range sites {
		key := entry.Name()
		if key == site || !entry.IsDir() || !sitePattern.MatchString(key) || canonicalSite(key) != site {
			continue
		}
		if draftDir, err := openDraftAtSite(dir, key, name); err != errMissing {
			return draftDir, key, err
		}
	}
	return nil, "", errMissing
}

func openDraftAtSite(dir *os.Root, key, name string) (*os.Root, error) {
	site, err := openDraftKey(dir, key)
	if errors.Is(err, os.ErrNotExist) {
		return nil, errMissing
	}
	if err != nil {
		return nil, errDraftRead
	}
	defer site.Close()
	draftDir, err := openDraftKey(site, name)
	if errors.Is(err, os.ErrNotExist) {
		return nil, errMissing
	}
	if err != nil {
		return nil, errDraftRead
	}
	return draftDir, nil
}

func openCatalog(parent, name string) (*os.Root, error) {
	root, err := os.OpenRoot(parent)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	return openDirectory(root, name)
}

func readGuide(dir *os.Root, name string) (recipeFile, []byte, error) {
	data, err := readRegular(dir, name+".json")
	if errors.Is(err, os.ErrNotExist) {
		return recipeFile{}, nil, errMissing
	}
	if err != nil {
		return recipeFile{}, nil, errNotRecipe
	}
	file, ok := parseRecipeFile(data)
	if !ok || (file.recipe.Name != "" && file.recipe.Name != name) {
		return recipeFile{}, nil, errNotRecipe
	}
	return file, data, nil
}

// An exact name wins even on a volume that supports both spellings. A
// differently cased key alone cannot stand in for a canonical directory.
func openDraftKey(dir *os.Root, key string) (*os.Root, error) {
	entries, err := fs.ReadDir(dir.FS(), ".")
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		if entry.Name() == key {
			return openDirectory(dir, key)
		}
	}
	for _, entry := range entries {
		if strings.EqualFold(entry.Name(), key) {
			return nil, errDraftRead
		}
	}
	return nil, os.ErrNotExist
}

func readDraft(draftDir *os.Root, site, name string) (recipeFile, []byte, error) {
	data, err := readRegular(draftDir, "recipe.json")
	if err != nil {
		return recipeFile{}, nil, errDraftRead
	}
	file, ok := parseRecipeFile(data)
	if !ok || file.recipe.Name != name || (file.site != "" && file.site != canonicalSite(site)) {
		return recipeFile{}, nil, errDraftRead
	}
	return file, data, nil
}
