package studio

import (
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/deinspanjer/agent-credentials-broker/app"
)

const (
	errHTTPS      = app.Error("The address must be an HTTPS address.")
	errSite       = app.Error("The address does not name a site that the studio can keep.")
	errNameInUse  = app.Error("A guide or a draft already has this name.")
	errDraftWrite = app.Error("The studio could not start the draft.")
)

var nonNameCharacter = regexp.MustCompile(`[^a-z0-9]`)

type proposal struct {
	Site string `json:"site"`
	Name string `json:"name"`
}

func explore(body json.RawMessage) (any, error) {
	var request struct{ Address string }
	if json.Unmarshal(body, &request) != nil {
		return nil, errHTTPS
	}
	site, err := addressSite(request.Address)
	if err != nil {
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

func addressSite(address string) (string, error) {
	scheme, _, _ := strings.Cut(address, ":")
	if !strings.EqualFold(scheme, "https") {
		return "", errHTTPS
	}
	parsed, err := url.Parse(address)
	if err != nil {
		return "", errSite
	}
	site := strings.ToLower(parsed.Host)
	if !sitePattern.MatchString(site) {
		return "", errSite
	}
	return site, nil
}

func (s library) startDraft(body json.RawMessage) (any, error) {
	var request struct{ Address, Name string }
	if json.Unmarshal(body, &request) != nil {
		return nil, errHTTPS
	}
	site, err := addressSite(request.Address)
	if err != nil {
		return nil, err
	}
	name := request.Name
	if !namePattern.MatchString(name) {
		return nil, errName
	}
	if err := s.checkWrittenName(name); err != nil {
		return nil, err
	}
	if err := checkOutsideClone(s.store, s.clone); err != nil {
		return nil, err
	}
	lock, err := lockStore(s.store)
	if err != nil {
		return nil, err
	}
	defer lock.Close()
	current, err := s.snapshot()
	if err != nil {
		return nil, err
	}
	if slices.ContainsFunc(current.Drafts, func(item entry) bool { return item.Name == name }) {
		return nil, errNameInUse
	}
	if err := s.checkWrittenName(name); err != nil {
		return nil, err
	}
	dir := s.store
	for _, part := range []string{"drafts", site} {
		dir = filepath.Join(dir, part)
		if err := os.Mkdir(dir, 0o700); err != nil && !errors.Is(err, os.ErrExist) {
			return nil, errDraftWrite
		}
		info, err := os.Lstat(dir)
		if err != nil || !info.IsDir() {
			return nil, errDraftWrite
		}
	}
	recipe := draft{Name: name, Origin: "https://" + site, Steps: []draftStep{}}
	if err := writeDraft(filepath.Join(dir, name), recipe); err != nil {
		return nil, err
	}
	current.Drafts = append(current.Drafts, entry{Site: site, Name: name})
	slices.SortFunc(current.Drafts, func(a, b entry) int {
		if a.Site != b.Site {
			return strings.Compare(a.Site, b.Site)
		}
		return strings.Compare(a.Name, b.Name)
	})
	current.updateSites()
	return current, nil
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

func writeDraft(dir string, recipe draft) error {
	if err := os.Mkdir(dir, 0o700); err != nil {
		if errors.Is(err, os.ErrExist) {
			return errNameInUse
		}
		return errDraftWrite
	}
	if err := publishDraft(dir, recipe); err != nil {
		os.Remove(dir)
		return errDraftWrite
	}
	return nil
}

func publishDraft(dir string, recipe draft) error {
	file, err := os.CreateTemp(dir, ".recipe-")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	encoder := json.NewEncoder(file)
	encoder.SetIndent("", "  ")
	writeErr := encoder.Encode(recipe)
	closeErr := file.Close()
	if err := errors.Join(writeErr, closeErr); err != nil {
		return err
	}
	return os.Rename(file.Name(), filepath.Join(dir, "recipe.json"))
}
