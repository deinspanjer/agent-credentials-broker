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
	Site          string   `json:"site"`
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

func (s library) snapshot() (state, error) {
	guides, err := s.listGuides()
	if err != nil {
		return state{}, err
	}
	drafts, err := s.listDrafts()
	if err != nil {
		return state{}, err
	}
	result := state{Clone: s.clone, SelfCheck: s.selfCheck, Guides: guides, Drafts: drafts}
	result.updateSites()
	return result, nil
}

func (s *state) updateSites() {
	sites := map[string]struct{}{}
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
			Name: name, Site: strings.TrimPrefix(recipe.Origin, "https://"),
			Title: recipe.Title, Service: recipe.Service, Version: recipe.Version, StepCount: len(recipe.Steps),
		})
	}
	return guides, nil
}

func (s library) listDrafts() ([]entry, error) {
	drafts := []entry{}
	dir, err := openCatalog(s.store, "drafts")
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
		if !site.IsDir() || !sitePattern.MatchString(site.Name()) {
			continue
		}
		names, err := fs.ReadDir(dir.FS(), site.Name())
		if err != nil {
			return nil, errDrafts
		}
		for _, name := range names {
			if !name.IsDir() || !namePattern.MatchString(name.Name()) {
				continue
			}
			item := entry{Name: name.Name(), Site: site.Name()}
			recipe, err := readDraft(dir, item.Site, item.Name)
			if err != nil {
				item.Problem = errDraftRead
			} else {
				item.StepCount = len(recipe.Steps)
			}
			drafts = append(drafts, item)
		}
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
		Name: recipe.Name, Site: strings.TrimPrefix(recipe.Origin, "https://"),
		Title: recipe.Title, Service: recipe.Service, Version: recipe.Version,
		Steps: make([]string, 0, len(recipe.Steps)),
	}
	for _, page := range recipe.States {
		result.Interruptions = append(result.Interruptions, page.Label)
	}
	for _, step := range recipe.Steps {
		result.Steps = append(result.Steps, step.Label)
	}
	return result, nil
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
	recipe, err := readDraft(dir, request.Site, request.Name)
	if err != nil {
		return nil, err
	}
	result := outline{Name: recipe.Name, Site: request.Site, Steps: make([]string, 0, len(recipe.Steps))}
	for _, step := range recipe.Steps {
		result.Steps = append(result.Steps, step.Label)
	}
	return result, nil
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

func readDraft(dir *os.Root, site, name string) (draft, error) {
	siteDir, err := openDirectory(dir, site)
	if errors.Is(err, os.ErrNotExist) {
		return draft{}, errMissing
	}
	if err != nil {
		return draft{}, errDraftRead
	}
	defer siteDir.Close()
	draftDir, err := openDirectory(siteDir, name)
	if errors.Is(err, os.ErrNotExist) {
		return draft{}, errMissing
	}
	if err != nil {
		return draft{}, errDraftRead
	}
	defer draftDir.Close()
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
