package guidestudio

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// A snapshot is a scrubbed copy of a provider's page, saved without a
// recipe step, for designing a recipe against the provider's real page. It
// is not a fixture: no test reads it, and it lives in SnapshotDir, a
// directory of the clone that Git ignores, as SnapshotDir/RECIPE/NAME.html
// beside SnapshotDir/RECIPE/manifest.json. The studio never writes a
// snapshot under guides/ or testdata/ and never commits.
const SnapshotDir = ".studio-snapshots"

// The fixed texts of a refused snapshot.
const (
	errSnapshotName    Error = "A snapshot's name has lowercase letters, digits, and hyphens."
	errSnapshotFailed  Error = "The snapshot was not written."
	errSnapshotExists  Error = "A snapshot of that name exists. Press Replace the snapshot to write over it, or snapshot the page again with another name."
	errSnapshotChanged Error = "A snapshot of that name appeared since this one was taken. Nothing was written: press Replace the snapshot to write over it, or snapshot the page again with another name."
)

// SnapshotEntry records one snapshot: its file, the service, the date it
// was taken, and the page's address, scrubbed.
type SnapshotEntry struct {
	File     string `json:"file"`
	Service  string `json:"service"`
	Captured string `json:"captured"`
	Address  string `json:"address"`
}

// SnapshotManifest lists a recipe's snapshots.
type SnapshotManifest struct {
	Snapshots []SnapshotEntry `json:"snapshots"`
}

func (s Store) snapshotDir(recipe string) string {
	return filepath.Join(s.Root, SnapshotDir, recipe)
}

// snapshotManifest reads a recipe's snapshot manifest; none is empty.
func (s Store) snapshotManifest(recipe string) (SnapshotManifest, error) {
	var m SnapshotManifest
	data, err := os.ReadFile(filepath.Join(s.snapshotDir(recipe), "manifest.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return m, nil
	}
	if err != nil {
		return m, err
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&m) != nil {
		return m, errors.New("the snapshot manifest is not valid")
	}
	return m, nil
}

// SnapshotExists reports whether a snapshot of that name exists.
func (s Store) SnapshotExists(recipe, name string) bool {
	_, err := os.Stat(filepath.Join(s.snapshotDir(recipe), name+".html"))
	return err == nil
}

// CheckSnapshot returns each token form, email address, and personal value
// that a snapshot, or its entry in the manifest, still holds: its address,
// its file's name, which may come from the page's path, and its service.
func CheckSnapshot(html []byte, entry SnapshotEntry, personal []Personal) []Finding {
	leaks := Leaks("snapshot", string(html), personal)
	leaks = append(leaks, Leaks("address", entry.Address, personal)...)
	return append(leaks, Leaks("manifest", entry.File+"\n"+entry.Service, personal)...)
}

// WriteSnapshot writes a snapshot of recipe's pages as NAME.html, where
// entry.File is NAME.html, and records it in the recipe's snapshot
// manifest. It replaces a snapshot of the same name only when replace is
// set, and otherwise refuses with errSnapshotExists, also when one appears
// while it writes. It refuses, before it touches anything, a name that is
// not one, and a snapshot or address that holds a token form, an email
// address, or a personal value. The snapshot directory holds a .gitignore
// that ignores everything in it, so that a clone without the project's own
// rule commits none either.
func (s Store) WriteSnapshot(recipe string, html []byte, entry SnapshotEntry, personal []Personal, replace bool) error {
	if !namePattern.MatchString(recipe) || !snapshotFile.MatchString(entry.File) {
		return errSnapshotName
	}
	if leaks := CheckSnapshot(html, entry, personal); leaks != nil {
		return &Refusal{Leaks: leaks}
	}
	top := filepath.Join(s.Root, SnapshotDir)
	if err := os.MkdirAll(top, 0o755); err != nil {
		return err
	}
	ignore := filepath.Join(top, ".gitignore")
	if _, err := os.Stat(ignore); errors.Is(err, fs.ErrNotExist) {
		if err := writeReplacing(top, ".gitignore", []byte("*\n")); err != nil {
			return err
		}
	}
	dir := s.snapshotDir(recipe)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	m, err := s.snapshotManifest(recipe)
	if err != nil {
		return err
	}
	write := writeNew
	if replace {
		write = writeReplacing
	}
	if err := write(dir, entry.File, html); err != nil {
		return err
	}
	m.Snapshots = slices.DeleteFunc(m.Snapshots, func(e SnapshotEntry) bool { return e.File == entry.File })
	m.Snapshots = append(m.Snapshots, entry)
	slices.SortFunc(m.Snapshots, func(a, b SnapshotEntry) int { return snapshotOrder(a.File, b.File) })
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return writeReplacing(dir, "manifest.json", append(data, '\n'))
}

var snapshotFile = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*\.html$`)

// writeNew writes data beside dir/name and links it in as name, which
// fails when a file of that name exists, so that nothing is replaced: not
// even one that appeared after the caller looked.
func writeNew(dir, name string, data []byte) error {
	file, err := os.CreateTemp(dir, "."+name+".")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, err = file.Write(data)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Chmod(file.Name(), 0o644)
	}
	if err != nil {
		return err
	}
	if err := os.Link(file.Name(), filepath.Join(dir, name)); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return errSnapshotExists
		}
		return err
	}
	return nil
}

// freeSnapshotName returns name when no snapshot of the recipe has it or
// NAME-N, and otherwise NAME-N for one above the highest N that a snapshot
// has, NAME itself counting as 1, so that a proposed name never replaces a
// snapshot and the newest snapshot of a page has the highest number. A
// snapshot is any file of the directory, in any case, or entry of its
// manifest.
func (s Store) freeSnapshotName(recipe, name string) string {
	taken := map[string]bool{}
	files, _ := os.ReadDir(s.snapshotDir(recipe))
	for _, file := range files {
		taken[strings.ToLower(strings.TrimSuffix(file.Name(), ".html"))] = true
	}
	if m, err := s.snapshotManifest(recipe); err == nil {
		for _, entry := range m.Snapshots {
			taken[strings.ToLower(strings.TrimSuffix(entry.File, ".html"))] = true
		}
	}
	highest := 0
	if taken[name] {
		highest = 1
	}
	suffixed := regexp.MustCompile(`^` + regexp.QuoteMeta(name) + `-([1-9][0-9]{0,8})$`)
	for stem := range taken {
		if match := suffixed.FindStringSubmatch(stem); match != nil {
			n, _ := strconv.Atoi(match[1])
			highest = max(highest, n)
		}
	}
	if highest == 0 {
		return name
	}
	return name + "-" + strconv.Itoa(highest+1)
}

// snapshotOrder orders snapshot files by name, and NAME, NAME-2, NAME-10
// by their number rather than as text.
func snapshotOrder(a, b string) int {
	split := func(file string) (string, int) {
		stem := strings.TrimSuffix(file, ".html")
		if match := numbered.FindStringSubmatch(stem); match != nil {
			n, _ := strconv.Atoi(match[2])
			return match[1], n
		}
		return stem, 1
	}
	stemA, nA := split(a)
	stemB, nB := split(b)
	if c := strings.Compare(stemA, stemB); c != 0 {
		return c
	}
	return nA - nB
}

var numbered = regexp.MustCompile(`^(.+)-([1-9][0-9]{0,8})$`)

// writeReplacing writes data beside dir/name and renames it over the file.
func writeReplacing(dir, name string, data []byte) error {
	file, err := os.CreateTemp(dir, "."+name+".")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, err = file.Write(data)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Chmod(file.Name(), 0o644)
	}
	if err != nil {
		return err
	}
	return os.Rename(file.Name(), filepath.Join(dir, name))
}

var notName = regexp.MustCompile(`[^a-z0-9]+`)

// SnapshotName proposes a snapshot's name from a page's path: its segments
// joined by hyphens, each all-digit segment as "id", such as
// settings-tokens-id for /settings/tokens/123; "home" for the root.
func SnapshotName(p string) string {
	var parts []string
	for _, part := range strings.Split(strings.ToLower(p), "/") {
		if allDigits(part) && part != "" {
			part = "id"
		}
		if part = strings.Trim(notName.ReplaceAllString(part, "-"), "-"); part != "" {
			parts = append(parts, part)
		}
	}
	if len(parts) == 0 {
		return "home"
	}
	return strings.Join(parts, "-")
}

// snapshotPending is a scrubbed snapshot that waits for Write.
type snapshotPending struct {
	name     string
	html     []byte
	address  string
	report   json.RawMessage
	personal []Personal
	replaces bool
}

type snapshotView struct {
	// File is the snapshot's path in the clone.
	File     string          `json:"file"`
	Size     int             `json:"size"`
	Report   json.RawMessage `json:"report"`
	Address  string          `json:"address"`
	Replaces bool            `json:"replaces,omitempty"`
}

func (p *snapshotPending) view(recipe string) *snapshotView {
	return &snapshotView{
		File: SnapshotDir + "/" + recipe + "/" + p.name + ".html", Size: len(p.html), Report: p.report,
		Address: p.address, Replaces: p.replaces,
	}
}

// takeSnapshot scrubs the page that the window shows, on any path of the
// recipe's origin, as a fixture is scrubbed, and holds it for Write. It
// needs no step: a recipe without steps can take one.
func (st *Studio) takeSnapshot(body json.RawMessage) (any, error) {
	var request struct {
		// Name is the snapshot's name; empty proposes one from the path.
		Name string `json:"name"`
	}
	if err := decode(body, &request); err != nil {
		return nil, err
	}
	st.mu.Lock()
	s := st.s
	if s == nil || s.window == nil {
		st.mu.Unlock()
		return nil, errNoWindow
	}
	u, err := url.Parse(s.window.Address())
	if err != nil || u.Scheme+"://"+u.Host != s.recipe.Origin {
		st.mu.Unlock()
		return nil, errElsewhere
	}
	name := strings.TrimSpace(request.Name)
	if name != "" && !namePattern.MatchString(name) {
		st.mu.Unlock()
		return nil, errSnapshotName
	}
	s.snapshot, s.failures, s.leaks = nil, nil, nil
	personal := slices.Clone(st.personal)
	var collect any
	if s.recipe.Scrub != nil {
		collect = s.recipe.Scrub.Collect
	}
	input, _ := json.Marshal(map[string]any{"call": "fixture", "origin": s.recipe.Origin, "personal": personal, "collect": collect})
	w := s.window
	st.mu.Unlock()

	page, err := readPage(runWait(w, input, st.wait))
	if err != nil {
		return nil, err
	}
	if name == "" {
		// The scrubbed address's path, so that a personal value in the
		// path, such as a login, names no file.
		scrubbed, err := url.Parse(page.Address)
		if err != nil {
			return nil, errPage
		}
		// A proposed name never replaces a snapshot: another snapshot of
		// the same page gets the next free name.
		name = st.store.freeSnapshotName(s.name, SnapshotName(scrubbed.EscapedPath()))
	}
	p := &snapshotPending{
		name: name, html: []byte(page.HTML), address: page.Address, report: page.report(personal),
		personal: append(personal, page.found()...), replaces: st.store.SnapshotExists(s.name, name),
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.s != s {
		return nil, errNoRecipe
	}
	if leaks := CheckSnapshot(p.html, SnapshotEntry{File: name + ".html", Service: s.recipe.Service, Address: p.address}, p.personal); leaks != nil {
		s.leaks = leaks
		return saveResult{Leaks: leaks}, nil
	}
	s.snapshot = p
	return saveResult{Snapshot: p.view(s.name)}, nil
}

// writeSnapshot writes the waiting snapshot, checked again with the
// session's personal values as they are now. It replaces a snapshot of the
// same name only when the request says Replace, which the interface sends
// only from Replace the snapshot.
func (st *Studio) writeSnapshot(body json.RawMessage) (any, error) {
	var request struct {
		Replace bool `json:"replace"`
	}
	if err := decode(body, &request); err != nil {
		return nil, err
	}
	st.mu.Lock()
	s := st.s
	if s == nil || s.snapshot == nil {
		st.mu.Unlock()
		return nil, errNothing
	}
	if exists := st.store.SnapshotExists(s.name, s.snapshot.name); exists && !request.Replace {
		changed := !s.snapshot.replaces
		s.snapshot.replaces = true
		st.mu.Unlock()
		if changed {
			return nil, errSnapshotChanged
		}
		return nil, errSnapshotExists
	}
	p := *s.snapshot
	personal := append(slices.Clone(p.personal), st.personal...)
	entry := SnapshotEntry{File: p.name + ".html", Service: s.recipe.Service, Captured: st.now().Format(time.DateOnly), Address: p.address}
	st.mu.Unlock()
	err := st.store.WriteSnapshot(s.name, p.html, entry, personal, request.Replace)
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.s != s {
		return nil, errNoRecipe
	}
	var refusal *Refusal
	switch {
	case errors.As(err, &refusal):
		s.leaks = refusal.Leaks
		return saveResult{Leaks: refusal.Leaks}, nil
	case errors.Is(err, errSnapshotExists):
		if s.snapshot != nil {
			s.snapshot.replaces = true
		}
		return nil, errSnapshotChanged
	case err != nil:
		return nil, errSnapshotFailed
	}
	s.snapshot = nil
	s.notice = "Wrote " + p.view(s.name).File + ". Git ignores it, and the studio commits nothing."
	return saveResult{Written: true, Notice: s.notice}, nil
}

func (st *Studio) discardSnapshot(json.RawMessage) (any, error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.s != nil {
		st.s.snapshot = nil
	}
	return nil, nil
}
