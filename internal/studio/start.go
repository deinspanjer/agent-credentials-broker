package studio

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"net/url"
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

func (s library) explore(body json.RawMessage) (any, error) {
	var request struct{ Address string }
	if json.Unmarshal(body, &request) != nil {
		return nil, errHTTPS
	}
	site, err := addressSite(request.Address)
	if err != nil {
		return nil, err
	}
	if err := s.windows.show(Work{
		Kind: "site", Site: site,
		Recipe: &guide.Recipe{Title: site, Origin: "https://" + site, Open: request.Address},
	}, nil); err != nil {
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
	return canonicalSite(site), nil
}

func canonicalSite(site string) string {
	return strings.TrimPrefix(guide.HTTPSOrigin(&url.URL{Scheme: "https", Host: site}), "https://")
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
	lock, err := lockStore(s.store, s.clone)
	if err != nil {
		return nil, err
	}
	defer lock.close()
	return s.startDraftLocked(lock, site, name)
}

func (s library) startDraftLocked(lock *lockedStore, site, name string) (any, error) {
	if err := lock.check(s.store); err != nil {
		return nil, err
	}
	current, err := s.snapshot(lock.root)
	if err != nil {
		return nil, err
	}
	if slices.ContainsFunc(current.Drafts, func(item entry) bool { return strings.EqualFold(item.Name, name) }) {
		return nil, errNameInUse
	}
	if err := s.checkWrittenName(name); err != nil {
		return nil, err
	}
	if err := lock.check(s.store); err != nil {
		return nil, err
	}
	dir, err := draftSiteForWrite(lock.root, site)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	recipe := draft{Name: name, Origin: "https://" + site, Steps: []draftStep{}}
	data, err := json.MarshalIndent(recipe, "", "  ")
	if err != nil {
		return nil, errDraftWrite
	}
	if err := lock.writeDraft(s.store, dir, name, bytes.NewReader(append(data, '\n'))); err != nil {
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

func (store *lockedStore) writeDraft(configuredPath string, site *os.Root, name string, content io.Reader) error {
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
