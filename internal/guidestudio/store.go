package guidestudio

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/deinspanjer/agent-credentials-broker/internal/guide"
)

// The module that the studio's working directory must be a clone of.
const module = "github.com/deinspanjer/agent-credentials-broker"

var modulePattern = regexp.MustCompile(`(?m)^module\s+(\S+)\s*$`)

// errNotClone is the refusal to start outside a clone.
var errNotClone = errors.New("run the guide studio from a clone of agent-credentials-broker: the working directory's go.mod names another module or is missing")

// FindRoot returns dir when its go.mod names this module. The studio reads
// and writes recipes and fixtures only there.
func FindRoot(dir string) (string, error) {
	data, err := os.ReadFile(filepath.Join(dir, "go.mod"))
	if err != nil {
		return "", errNotClone
	}
	match := modulePattern.FindSubmatch(data)
	if match == nil || string(match[1]) != module {
		return "", errNotClone
	}
	return dir, nil
}

// Store is the clone's recipes, guides/NAME.json, and their fixtures,
// testdata/guides/NAME/.
type Store struct {
	Root string
	// rename replaces os.Rename in tests.
	rename func(from, to string) error
}

var namePattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

func (s Store) recipePath(name string) string {
	return filepath.Join(s.Root, "guides", name+".json")
}

func (s Store) fixtureDir(name string) string {
	return filepath.Join(s.Root, "testdata", "guides", name)
}

func (s Store) doRename(from, to string) error {
	if s.rename != nil {
		return s.rename(from, to)
	}
	return os.Rename(from, to)
}

// Manifest lists a recipe's fixtures: testdata/guides/NAME/manifest.json.
type Manifest struct {
	Fixtures []Entry `json:"fixtures"`
}

// Entry is one fixture: its file, the id of its step or page state, the
// service, the recipe's version when it was saved, the date it was saved,
// and the page's address, scrubbed.
type Entry struct {
	File     string `json:"file"`
	Step     string `json:"step"`
	Service  string `json:"service"`
	Version  int    `json:"version"`
	Captured string `json:"captured"`
	Address  string `json:"address"`
}

func (s Store) manifest(name string) (Manifest, error) {
	var m Manifest
	data, err := os.ReadFile(filepath.Join(s.fixtureDir(name), "manifest.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return m, nil
	}
	if err != nil {
		return m, err
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&m); err != nil {
		return m, errors.New("the manifest is not valid")
	}
	return m, nil
}

// Summary describes one saved recipe on the home screen.
type Summary struct {
	Name    string `json:"name"`
	Service string `json:"service,omitempty"`
	Version int    `json:"version,omitempty"`
	Steps   int    `json:"steps"`
	// Captured is the oldest capture date in the recipe's manifest.
	Captured string `json:"captured,omitempty"`
	// Failures is set when the file fails the check.
	Failures []guide.Failure `json:"failures,omitempty"`
}

// List summarizes each guides/*.json in name order.
func (s Store) List() []Summary {
	files, _ := filepath.Glob(filepath.Join(s.Root, "guides", "*.json"))
	slices.Sort(files)
	var out []Summary
	for _, file := range files {
		name := strings.TrimSuffix(filepath.Base(file), ".json")
		summary := Summary{Name: name}
		recipe, _, failures := s.Load(name)
		if failures != nil {
			summary.Failures = failures
		} else {
			summary.Service, summary.Version, summary.Steps = recipe.Service, recipe.Version, len(recipe.Steps)
		}
		if m, err := s.manifest(name); err == nil {
			for _, entry := range m.Fixtures {
				if summary.Captured == "" || entry.Captured < summary.Captured {
					summary.Captured = entry.Captured
				}
			}
		}
		out = append(out, summary)
	}
	return out
}

// Load reads and checks guides/NAME.json. A recipe whose name is not its
// file's fails.
func (s Store) Load(name string) (*guide.Recipe, []byte, []guide.Failure) {
	data, err := os.ReadFile(s.recipePath(name))
	if err != nil {
		return nil, nil, []guide.Failure{{Path: ".", Text: textUnreadable}}
	}
	recipe, failures := parseNamed(name, data)
	return recipe, data, failures
}

func parseNamed(name string, data []byte) (*guide.Recipe, []guide.Failure) {
	recipe, failures := guide.Parse(data)
	if failures != nil {
		return nil, failures
	}
	if recipe.Name != name {
		return nil, []guide.Failure{{Path: "name", Text: textFileName}}
	}
	return recipe, nil
}

// Exists reports whether guides/NAME.json exists.
func (s Store) Exists(name string) bool {
	_, err := os.Stat(s.recipePath(name))
	return err == nil
}

// Fixture is one scrubbed page to save with its manifest entry.
type Fixture struct {
	HTML  []byte
	Entry Entry
}

// Refusal is a save that wrote nothing: the recipe fails the check, or a
// text holds a token form, an email address, or a personal value.
type Refusal struct {
	Failures []guide.Failure
	Leaks    []Finding
}

func (r *Refusal) Error() string { return "the save was refused" }

// ErrRecipeNotWritten says that the fixtures were replaced and the recipe
// file was not.
var ErrRecipeNotWritten = errors.New("the fixtures were written; the recipe file was not")

// Check refuses a save of data, the formatted recipe, and adds, the new
// fixtures, when the recipe fails the check or a text holds a token form,
// an email address, or one of the personal values.
func Check(name string, data []byte, adds []*Fixture, personal []Personal) error {
	refusal := &Refusal{}
	if _, failures := parseNamed(name, data); failures != nil {
		refusal.Failures = failures
	}
	refusal.Leaks = Leaks("recipe", string(data), personal)
	if failures, leaks := checkFixtures(adds, personal); failures != nil || leaks != nil {
		refusal.Failures = append(refusal.Failures, failures...)
		refusal.Leaks = append(refusal.Leaks, leaks...)
	}
	if refusal.Failures != nil || refusal.Leaks != nil {
		return refusal
	}
	return nil
}

// checkFixtures returns what refuses fixtures: a bad file name, and each
// token form, email address, and personal value in a fixture or its
// address.
func checkFixtures(adds []*Fixture, personal []Personal) ([]guide.Failure, []Finding) {
	var failures []guide.Failure
	var leaks []Finding
	for _, add := range adds {
		leaks = append(leaks, Leaks("fixture", string(add.HTML), personal)...)
		leaks = append(leaks, Leaks("address", add.Entry.Address, personal)...)
		if !validFixtureName(add.Entry.File) {
			failures = append(failures, guide.Failure{Path: ".", Text: textFixtureName})
		}
	}
	return failures, leaks
}

var fixturePattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*(--[a-z0-9]+(-[a-z0-9]+)*)?\.html$`)

func validFixtureName(file string) bool { return fixturePattern.MatchString(file) }

// FixtureFile names a step's fixture: STEP.html, or STEP--STATE.html for a
// further state of the step's page.
func FixtureFile(step, state string) string {
	if state == "" {
		return step + ".html"
	}
	return step + "--" + state + ".html"
}

// Write saves a recipe and its new fixtures. It refuses, before it touches
// anything, as Check does. Then it replaces two things, each whole: first
// testdata/guides/NAME/, staged beside it and swapped in by renames that
// restore the previous directory if the swap fails; then guides/NAME.json,
// written beside it and renamed over it. The new directory holds adds and
// the fixtures of the manifest whose step or page state the recipe still
// has. It returns ErrRecipeNotWritten when only the fixtures were replaced.
func (s Store) Write(name string, data []byte, adds []*Fixture, personal []Personal) error {
	if err := Check(name, data, adds, personal); err != nil {
		return err
	}
	recipe, _ := guide.Parse(data)
	if err := s.writeFixtures(name, recipe, adds); err != nil {
		return err
	}
	if err := s.writeRecipe(name, data); err != nil {
		if len(adds) > 0 {
			return ErrRecipeNotWritten
		}
		return err
	}
	return nil
}

func ids(recipe *guide.Recipe) []string {
	var out []string
	for _, state := range recipe.States {
		out = append(out, state.ID)
	}
	for _, step := range recipe.Steps {
		out = append(out, step.ID)
	}
	return out
}

func (s Store) writeFixtures(name string, recipe *guide.Recipe, adds []*Fixture) error {
	old, err := s.manifest(name)
	if err != nil {
		return err
	}
	keep := slices.DeleteFunc(slices.Clone(old.Fixtures), func(e Entry) bool {
		return !slices.Contains(ids(recipe), e.Step) || slices.ContainsFunc(adds, func(add *Fixture) bool { return e.File == add.Entry.File })
	})
	if len(adds) == 0 && len(keep) == len(old.Fixtures) {
		return nil // No fixture changes.
	}
	dir := s.fixtureDir(name)
	parent := filepath.Dir(dir)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return err
	}
	stage, err := os.MkdirTemp(parent, "."+name+".stage-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	m := Manifest{Fixtures: keep}
	for _, entry := range keep {
		data, err := os.ReadFile(filepath.Join(dir, entry.File))
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(stage, entry.File), data, 0o644); err != nil {
			return err
		}
	}
	for _, add := range adds {
		if err := os.WriteFile(filepath.Join(stage, add.Entry.File), add.HTML, 0o644); err != nil {
			return err
		}
		m.Fixtures = append(m.Fixtures, add.Entry)
	}
	slices.SortFunc(m.Fixtures, func(a, b Entry) int { return strings.Compare(a.File, b.File) })
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(stage, "manifest.json"), append(data, '\n'), 0o644); err != nil {
		return err
	}
	if err := os.Chmod(stage, 0o755); err != nil {
		return err
	}

	previous := ""
	if _, err := os.Stat(dir); err == nil {
		previous = filepath.Join(parent, "."+name+".previous-"+strings.TrimPrefix(filepath.Base(stage), "."+name+".stage-"))
		if err := s.doRename(dir, previous); err != nil {
			return err
		}
	}
	if len(m.Fixtures) > 0 {
		if err := s.doRename(stage, dir); err != nil {
			if previous != "" {
				if restore := s.doRename(previous, dir); restore != nil {
					return errors.Join(err, restore)
				}
			}
			return err
		}
	}
	if previous != "" {
		os.RemoveAll(previous)
	}
	return nil
}

func (s Store) writeRecipe(name string, data []byte) error {
	dir := filepath.Join(s.Root, "guides")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, "."+name+".json.")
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
	return s.doRename(file.Name(), s.recipePath(name))
}

// Problem is one failure of the repository check: a file and what is
// wrong, never a value.
type Problem struct {
	File string
	Text string
}

func (p Problem) String() string { return p.File + ": " + p.Text }

// CheckRepository checks guides/ and testdata/guides/ as they are on disk:
// each recipe passes the check; each manifest entry has its file, names a
// step or page state of its recipe, and has a version no higher than the
// recipe's; each fixture has an entry; each step has a fixture; and no file
// holds a token form or an email address.
func (s Store) CheckRepository() []Problem {
	var out []Problem
	add := func(file, text string) {
		rel, _ := filepath.Rel(s.Root, file)
		out = append(out, Problem{File: filepath.ToSlash(rel), Text: text})
	}
	recipes := map[string]*guide.Recipe{}
	files, _ := filepath.Glob(filepath.Join(s.Root, "guides", "*.json"))
	for _, file := range files {
		name := strings.TrimSuffix(filepath.Base(file), ".json")
		recipe, data, failures := s.Load(name)
		for _, f := range failures {
			add(file, f.Error())
		}
		for _, leak := range Leaks("recipe", string(data), nil) {
			add(file, fmt.Sprintf("line %d holds a %s", leak.Line, leak.Kind))
		}
		recipes[name] = recipe
	}
	dirs, _ := os.ReadDir(filepath.Join(s.Root, "testdata", "guides"))
	for _, d := range dirs {
		dir := filepath.Join(s.Root, "testdata", "guides", d.Name())
		if !d.IsDir() {
			add(dir, textStray)
			continue
		}
		recipe, ok := recipes[d.Name()]
		if !ok {
			add(dir, textNoRecipe)
		}
		m, err := s.manifest(d.Name())
		if err != nil {
			add(filepath.Join(dir, "manifest.json"), textBadManifest)
		}
		listed := map[string]bool{}
		for _, entry := range m.Fixtures {
			listed[entry.File] = true
			if _, err := os.Stat(filepath.Join(dir, entry.File)); err != nil || !validFixtureName(entry.File) {
				add(filepath.Join(dir, entry.File), textNoFile)
			}
			if recipe != nil && !slices.Contains(ids(recipe), entry.Step) {
				add(filepath.Join(dir, entry.File), textNoStep)
			}
			if recipe != nil && entry.Version > recipe.Version {
				add(filepath.Join(dir, entry.File), textNewerEntry)
			}
		}
		filepath.WalkDir(dir, func(file string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() {
				return nil
			}
			if data, err := os.ReadFile(file); err == nil {
				for _, leak := range Leaks("fixture", string(data), nil) {
					add(file, fmt.Sprintf("line %d holds a %s", leak.Line, leak.Kind))
				}
			}
			if rel, _ := filepath.Rel(dir, file); rel != "manifest.json" && !listed[rel] {
				add(file, textUnlisted)
			}
			return nil
		})
		if recipe != nil {
			for _, step := range recipe.Steps {
				if !slices.ContainsFunc(m.Fixtures, func(e Entry) bool { return e.Step == step.ID }) {
					add(dir, "step "+step.ID+" has no fixture")
				}
			}
		}
	}
	for name, recipe := range recipes {
		if _, err := os.Stat(s.fixtureDir(name)); err != nil && recipe != nil && len(recipe.Steps) > 0 {
			add(s.fixtureDir(name), textNoFixtures)
		}
	}
	slices.SortFunc(out, func(a, b Problem) int { return strings.Compare(a.String(), b.String()) })
	return out
}

// Fixed texts of the store.
const (
	textUnreadable  = "the recipe file cannot be read"
	textFileName    = "the recipe's name is its file's name"
	textFixtureName = "a fixture is STEP.html or STEP--STATE.html"
	textStray       = "a file where only fixture directories belong"
	textNoRecipe    = "fixtures without a recipe"
	textBadManifest = "the manifest is not valid"
	textNoFile      = "a manifest entry without its fixture file"
	textNoStep      = "a manifest entry for a step that the recipe does not have"
	textNewerEntry  = "a manifest entry with a recipe version above the recipe's"
	textUnlisted    = "a file that the manifest does not list"
	textNoFixtures  = "a recipe without fixtures"
)
