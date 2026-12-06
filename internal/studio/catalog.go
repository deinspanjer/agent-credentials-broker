package studio

import (
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/deinspanjer/agent-credentials-broker/app"
	"github.com/deinspanjer/agent-credentials-broker/internal/guide"
)

var (
	sitePattern = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)*(:[0-9]{1,5})?$`)
	namePattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
)

const (
	errName       = app.Error("A guide's name has lowercase letters and digits, in parts joined by single hyphens.")
	errMissing    = app.Error("No guide or draft has this name.")
	errGuideCheck = app.Error("This guide does not pass the recipe check.")
	errDraftRead  = app.Error("This draft cannot be read.")
	errGuides     = app.Error("The studio could not read the guides.")
	errDrafts     = app.Error("The studio could not read the drafts.")
)

type entry struct {
	Name      string    `json:"name"`
	Site      string    `json:"site,omitempty"`
	Title     string    `json:"title,omitempty"`
	Service   string    `json:"service,omitempty"`
	Version   int       `json:"version,omitempty"`
	StepCount int       `json:"stepCount"`
	Problem   app.Error `json:"problem,omitempty"`
}

type outline struct {
	Name          string   `json:"name"`
	Title         string   `json:"title,omitempty"`
	Service       string   `json:"service,omitempty"`
	Version       int      `json:"version,omitempty"`
	Interruptions []string `json:"interruptions,omitempty"`
	Steps         []string `json:"steps"`
}

type draftStep struct {
	Label string `json:"label"`
}

type draft struct {
	Name   string      `json:"name"`
	Origin string      `json:"origin"`
	Steps  []draftStep `json:"steps"`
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
			if item.Problem == "" {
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
		recipe, err := readGuide(dir, name)
		if err != nil {
			guides = append(guides, entry{Name: name, Problem: errGuideCheck})
			continue
		}
		guides = append(guides, entry{
			Name: name, Site: canonicalSite(strings.TrimPrefix(recipe.Origin, "https://")),
			Title: recipe.Title, Service: recipe.Service, Version: recipe.Version, StepCount: len(recipe.Steps),
		})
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
				recipe, err := readDraft(dir, site, item.Name)
				dir.Close()
				if err == nil {
					item.Problem = ""
					item.Site = canonicalSite(site)
					item.StepCount = len(recipe.Steps)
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
	recipe, err := readGuide(dir, request.Name)
	if err != nil {
		return nil, err
	}
	result := outline{
		Name:  recipe.Name,
		Title: recipe.Title, Service: recipe.Service, Version: recipe.Version,
		Steps: make([]string, 0, len(recipe.Steps)),
	}
	for _, page := range recipe.States {
		result.Interruptions = append(result.Interruptions, page.Label)
	}
	for _, step := range recipe.Steps {
		result.Steps = append(result.Steps, step.Label)
	}
	return nil, s.windows.show(Work{
		Kind: "guide", Site: canonicalSite(strings.TrimPrefix(recipe.Origin, "https://")),
		Name: recipe.Name, Recipe: recipe, Values: testValues(),
	}, &result)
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
	recipe, err := findDraft(dir, site, request.Name)
	if err != nil {
		return nil, err
	}
	work, outline := draftWork(site, recipe)
	return nil, s.windows.show(work, outline)
}

func draftWork(site string, recipe draft) (Work, *outline) {
	origin := "https://" + site
	result := outline{Name: recipe.Name, Steps: make([]string, 0, len(recipe.Steps))}
	for _, step := range recipe.Steps {
		result.Steps = append(result.Steps, step.Label)
	}
	return Work{
		Kind: "draft", Site: site, Name: recipe.Name,
		Recipe: &guide.Recipe{Name: recipe.Name, Title: recipe.Name, Origin: origin, Open: origin + "/"},
	}, &result
}

func findDraft(dir *os.Root, site, name string) (draft, error) {
	recipe, err := readDraftAtSite(dir, site, name)
	if err != errMissing {
		return recipe, err
	}
	// Stage 2 kept an explicit default port in the directory key and saved
	// origin. Look up those keys without rewriting the store.
	sites, err := fs.ReadDir(dir.FS(), ".")
	if err != nil {
		return draft{}, errDrafts
	}
	for _, entry := range sites {
		key := entry.Name()
		if key == site || !entry.IsDir() || !sitePattern.MatchString(key) || canonicalSite(key) != site {
			continue
		}
		if recipe, err := readDraftAtSite(dir, key, name); err != errMissing {
			return recipe, err
		}
	}
	return draft{}, errMissing
}

func readDraftAtSite(dir *os.Root, key, name string) (draft, error) {
	site, err := openDraftKey(dir, key)
	if errors.Is(err, os.ErrNotExist) {
		return draft{}, errMissing
	}
	if err != nil {
		return draft{}, errDraftRead
	}
	defer site.Close()
	draftDir, err := openDraftKey(site, name)
	if errors.Is(err, os.ErrNotExist) {
		return draft{}, errMissing
	}
	if err != nil {
		return draft{}, errDraftRead
	}
	defer draftDir.Close()
	return readDraft(draftDir, key, name)
}

func openCatalog(parent, name string) (*os.Root, error) {
	root, err := os.OpenRoot(parent)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	return openDirectory(root, name)
}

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

func readGuide(dir *os.Root, name string) (*guide.Recipe, error) {
	data, err := readRegular(dir, name+".json")
	if errors.Is(err, os.ErrNotExist) {
		return nil, errMissing
	}
	if err != nil {
		return nil, errGuideCheck
	}
	recipe, failures := guide.Parse(data)
	if len(failures) != 0 || recipe.Name != name {
		return nil, errGuideCheck
	}
	return recipe, nil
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

func readDraft(draftDir *os.Root, site, name string) (draft, error) {
	data, err := readRegular(draftDir, "recipe.json")
	var recipe draft
	if err != nil || json.Unmarshal(data, &recipe) != nil || recipe.Name != name || recipe.Origin != "https://"+site {
		return draft{}, errDraftRead
	}
	return recipe, nil
}

func readRegular(dir *os.Root, name string) ([]byte, error) {
	info, err := dir.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fs.ErrInvalid
	}
	return fs.ReadFile(dir.FS(), filepath.ToSlash(name))
}
