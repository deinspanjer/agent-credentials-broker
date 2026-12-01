// Package guidestudio is the guide studio's own code: a developer program
// that authors and repairs a guide's recipe on the provider's live page,
// in the configuration app's guide window, and saves a scrubbed fixture of
// the page for each step. It reads and writes the recipe files of the
// clone it runs in. The configuration app links none of it.
package guidestudio

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/deinspanjer/agent-credentials-broker/internal/guide"
)

// Error is fixed text that the studio's interface shows.
type Error string

func (e Error) Error() string { return string(e) }

// The fixed texts of a refused action.
const (
	errBadBody       Error = "The studio sent a message that it cannot read."
	errName          Error = "A name has lowercase letters, digits, and hyphens."
	errNameInUse     Error = "That name is in use."
	errHTTPS         Error = "The address must be HTTPS."
	errOpen          Error = "Close the open recipe first."
	errNoRecipe      Error = "No recipe is open."
	errBadRecipe     Error = "The recipe fails the check. Fix its file first."
	errNoWindow      Error = "The page is closed. Open the page first."
	errNotExact      Error = "Each matcher of the step must find exactly one element on the page."
	errElsewhere     Error = "The page is not on the recipe's origin."
	errOpenAddress   Error = "The opening address is not on the recipe's origin."
	errRoute         Error = "The route does not cover the page's path."
	errStateName     Error = "A fixture state has lowercase letters, digits, and hyphens."
	errPage          Error = "The studio could not read the page."
	errNothing       Error = "Nothing waits to be written."
	errPersonal      Error = "A personal value has a kind of lowercase letters and a value of two characters or more."
	errPersonalPick  Error = "The picked element shows no value that the studio can keep: pick one element that shows two characters or more and no token."
	errPersonalPart  Error = "The picked element holds no such part in its text or attributes: take a part of two characters or more that it shows, with no token."
	errValues        Error = "The app values are not valid."
	errWriteFailed   Error = "The save failed. Nothing was replaced."
	errRecipeWritten Error = "The fixtures were written; the recipe file was not. Press Write again."
	errRepositories  Error = "A repository is OWNER/REPO, such as octo/example."
	errDiskChanged   Error = "The recipe file changed on disk. Press Reload from disk or Keep mine first."
	errNoDisk        Error = "The recipe file has no change on disk to choose."
	errDiskApplied   Error = "The recipe file changed on disk, and the studio runs the new version. Nothing was written."
	errReplace       Error = "Write replaces or removes the files that the panel lists. Press Write and replace to go ahead."
	errReplaced      Error = "The files that Write would replace or remove changed since the save. Nothing was written: check the panel and press Write again."
)

// The studio's notices.
const (
	noticeReloaded    = "The recipe file changed on disk. The studio runs the new version."
	noticeDiskFails   = "The recipe file on disk fails the check. The studio keeps running the last valid version."
	noticeDiskKept    = "The studio keeps your changes. The next save writes over the changes in the file."
	noticeHeld        = " is held in the studio's memory and is written with the recipe's first saved step. Closing the recipe drops it."
	noticeClosed      = "The page closed. Open the page to continue."
	noticeToken       = " This step creates a real token: delete it at the provider."
	noticePickToken   = "The picked element showed a token, so the studio discarded it."
	noticePickOutside = "Pick works on a loaded page of the recipe's origin."
)

// Window is a guide window that runs a recipe in the studio's mode, which
// relays no click and reads no token.
type Window interface {
	// Address is the page's address.
	Address() string
	// Reload runs another version of the recipe, with the app's values, on
	// the loaded page, without a navigation.
	Reload(recipe *guide.Recipe, values guide.Values)
	// Run runs the pick script with input on the page, when the page is on
	// the recipe's origin.
	Run(input []byte, done func(output []byte, ok bool))
	// NextAction is the index of the step whose next action the guide
	// would relay now, or -1.
	NextAction() int
	Close()
}

// Opener opens a guide window for recipe with values. closed runs once
// after the window closed.
type Opener func(recipe *guide.Recipe, values guide.Values, closed func()) Window

// Studio is one run of the studio: its app values and personal values,
// which live in memory for the session, and the recipe that is open.
type Studio struct {
	store Store
	open  Opener
	now   func() time.Time
	// every is the watcher's interval; wait is how long a save waits for
	// the page's fixture.
	every time.Duration
	wait  time.Duration

	mu       sync.Mutex
	values   guide.Values
	personal []Personal
	s        *session
	notice   string
}

type session struct {
	name string
	// recipe is the working copy; saved is the version on disk, nil before
	// the first write.
	recipe *guide.Recipe
	saved  *guide.Recipe
	window Window
	watch  *Watcher

	counts   map[string]Count
	counting bool
	// extra is a matcher that the developer edits, counted as "extra".
	extra *guide.Matcher

	failures []guide.Failure
	leaks    []Finding
	notice   string

	picking bool
	pickSeq int
	picked  json.RawMessage

	pending *pending
	// held are fixtures of page states saved before the recipe's first
	// write, which a recipe without a step cannot have: they wait in
	// memory and are written with the first saved step.
	held []*heldState
	// conflict is set while the recipe file on disk differs from the
	// working copy's saved version in a way that the studio did not apply:
	// a valid change during unsaved work, whose version is disk, or a file
	// that fails the check, with disk nil. Saves wait until the developer
	// reloads the file or keeps the working copy.
	conflict bool
	disk     *guide.Recipe
	// above is the version of a file on disk that the developer chose to
	// write over: the next write's version is above it.
	above int
	// snapshot is a scrubbed snapshot of the page that waits for Write.
	snapshot *snapshotPending
}

type pending struct {
	data     []byte
	recipe   *guide.Recipe
	fixture  *Fixture
	report   json.RawMessage
	personal []Personal
	token    bool
	// held are the held page states' fixtures that this save writes too.
	held []*Fixture
	// hold says that Write holds this page state's fixture in memory, with
	// route, the route that the save added, instead of writing.
	hold  bool
	route string
	// replaces and removes are the files that Write replaces or removes,
	// as the panel shows them; Write goes ahead only when they still are.
	replaces []string
	removes  []string
}

// heldState is a held fixture of a page state, with the state as it was
// when its page verified it.
type heldState struct {
	id      string
	state   string
	fixture *Fixture
}

// Count is how many elements a matcher finds on the page, and whether it
// finds exactly one by the guide's rule.
type Count struct {
	Count int  `json:"count"`
	One   bool `json:"one"`
}

// New returns a studio for the clone at root.
func New(root string, open Opener) *Studio {
	return &Studio{
		store: Store{Root: root}, open: open, now: time.Now,
		every: 300 * time.Millisecond, wait: 15 * time.Second,
		values: DefaultValues(time.Now()),
	}
}

// DefaultValues are the configuration app's defaults: a 90-day expiry,
// the dated token name, the three permissions with write, and all
// repositories.
func DefaultValues(now time.Time) guide.Values {
	return guide.Values{
		TokenName: "agent-credentials-broker " + now.Format(time.DateOnly), ExpiryDays: 90, Today: now,
		Contents: guide.AccessWrite, Issues: guide.AccessWrite, PullRequests: guide.AccessWrite,
		AllRepositories: true,
	}
}

// Handler answers one action of the studio's interface.
type Handler func(body json.RawMessage) (any, error)

// Handlers returns the studio's actions.
func (st *Studio) Handlers() map[string]Handler {
	return map[string]Handler{
		"studio.state":           st.state,
		"studio.values":          st.setValues,
		"studio.personal":        st.setPersonal,
		"studio.markPersonal":    st.markPersonal,
		"studio.pickValues":      st.pickValues,
		"studio.openPresets":     st.openPresets,
		"studio.new":             st.newRecipe,
		"studio.open":            st.openRecipe,
		"studio.close":           st.closeRecipe,
		"studio.reopen":          st.reopen,
		"studio.edit":            st.edit,
		"studio.count":           st.countExtra,
		"studio.pick":            st.pick,
		"studio.cancelPick":      st.cancelPick,
		"studio.save":            st.save,
		"studio.write":           st.write,
		"studio.discard":         st.discard,
		"studio.reloadDisk":      st.reloadDisk,
		"studio.keepMine":        st.keepMine,
		"studio.snapshot":        st.takeSnapshot,
		"studio.writeSnapshot":   st.writeSnapshot,
		"studio.discardSnapshot": st.discardSnapshot,
	}
}

func decode(body json.RawMessage, v any) error {
	if body == nil {
		body = []byte("{}")
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	if decoder.Decode(v) != nil || decoder.Decode(&struct{}{}) != io.EOF {
		return errBadBody
	}
	return nil
}

// cloneRecipe copies a recipe, so that the window's host and the working
// copy never share one.
func cloneRecipe(r *guide.Recipe) *guide.Recipe {
	data, err := guide.Format(r)
	if err != nil {
		panic(err) // A recipe is plain data.
	}
	var c guide.Recipe
	if err := json.Unmarshal(data, &c); err != nil {
		panic(err)
	}
	for _, step := range c.Steps {
		step.Done = conditions(step.Done)
		if step.Next != nil && step.Next.When != nil {
			step.Next.When = conditions(step.Next.When)
		}
		if step.Read == nil {
			step.Read = map[string]*guide.Reading{}
		}
	}
	return &c
}

// ---- Home ----

type valuesView struct {
	TokenName       string   `json:"tokenName"`
	ExpiryDays      int      `json:"expiryDays"`
	Contents        string   `json:"contents"`
	Issues          string   `json:"issues"`
	PullRequests    string   `json:"pullRequests"`
	AllRepositories bool     `json:"allRepositories"`
	Repositories    []string `json:"repositories"`
}

type homeView struct {
	Open     bool       `json:"open"`
	Recipes  []Summary  `json:"recipes"`
	Personal []Personal `json:"personal"`
	Values   valuesView `json:"values"`
	Notice   string     `json:"notice,omitempty"`
}

type recipeView struct {
	Open      bool             `json:"open"`
	Name      string           `json:"name"`
	New       bool             `json:"new"`
	Recipe    *guide.Recipe    `json:"recipe"`
	Window    bool             `json:"window"`
	Address   string           `json:"address"`
	Counts    map[string]Count `json:"counts"`
	Next      int              `json:"next"`
	Failures  []guide.Failure  `json:"failures"`
	Leaks     []Finding        `json:"leaks"`
	Notice    string           `json:"notice,omitempty"`
	Picking   bool             `json:"picking"`
	Picked    json.RawMessage  `json:"picked"`
	Pending   *pendingView     `json:"pending"`
	AppValues []guide.AppValue `json:"appValues"`
	// Values are the values the app fills in, which the recipe screen
	// changes too, so that the open page runs with them.
	Values   valuesView `json:"values"`
	Personal []Personal `json:"personal"`
	// OpenAddress is the opening address with the current app values, as
	// the guide opens it.
	OpenAddress string `json:"openAddress"`
	// Exact and StateExact tell, per step and page state, whether each
	// matcher that must find one element does; Save step needs it.
	Exact      []bool `json:"exact"`
	StateExact []bool `json:"stateExact"`
	// Held lists the held page states' fixtures.
	Held []heldView `json:"held"`
	// Disk is set while the recipe file changed on disk and the working
	// copy keeps unsaved work.
	Disk bool `json:"disk"`
	// DiskFails is set when the changed file fails the check, so that
	// only Keep mine is offered.
	DiskFails bool          `json:"diskFails"`
	Snapshot  *snapshotView `json:"snapshot"`
	// PresetNotes name each preset whose opening address carries a value
	// that its field's options do not have.
	PresetNotes []presetNote `json:"presetNotes"`
	// SiteRules counts the studio's scrub rules for the recipe's site that
	// the recipe lacks.
	SiteRules int `json:"siteRules"`
}

type heldView struct {
	ID   string `json:"id"`
	File string `json:"file"`
}

// presetNote is a preset whose parameter carries Value, which none of the
// field's Options names, so that Fill this step cannot choose it and Done
// cannot confirm it.
type presetNote struct {
	Step      int      `json:"step"`
	Fill      string   `json:"fill"`
	Parameter string   `json:"parameter"`
	Value     string   `json:"value"`
	Options   []string `json:"options"`
}

type pendingView struct {
	File   string          `json:"file,omitempty"`
	Size   int             `json:"size"`
	Report json.RawMessage `json:"report"`
	// Held names the held page states' fixtures that Write writes too.
	Held []string `json:"held,omitempty"`
	// Hold says that Write holds the page state in memory.
	Hold bool `json:"hold,omitempty"`
	// Replaces and Removes name each file that Write replaces or removes.
	Replaces []string `json:"replaces,omitempty"`
	Removes  []string `json:"removes,omitempty"`
}

func (p *pending) view() *pendingView {
	v := &pendingView{Report: p.report, Hold: p.hold, Replaces: p.replaces, Removes: p.removes}
	if p.fixture != nil {
		v.File, v.Size = p.fixture.Entry.File, len(p.fixture.HTML)
	}
	for _, f := range p.held {
		v.Held = append(v.Held, f.Entry.File)
	}
	return v
}

func (st *Studio) state(json.RawMessage) (any, error) {
	st.mu.Lock()
	s := st.s
	if s == nil {
		v := st.valuesView()
		home := homeView{Recipes: st.store.List(), Personal: slices.Clone(st.personal), Values: v, Notice: st.notice}
		st.mu.Unlock()
		return home, nil
	}
	view := recipeView{
		Open: true, Name: s.name, New: s.saved == nil, Recipe: cloneRecipe(s.recipe), Window: s.window != nil,
		Counts: s.counts, Next: -1, Failures: s.failures, Leaks: s.leaks, Notice: s.notice,
		Picking: s.picking, Picked: s.picked, AppValues: guide.AppValues(), Values: st.valuesView(),
		Personal: slices.Clone(st.personal), OpenAddress: guide.NewHost(cloneRecipe(s.recipe), st.values).OpenAddress(),
	}
	if s.window != nil {
		view.Address = s.window.Address()
		view.Next = s.window.NextAction()
	}
	view.Exact, view.StateExact = make([]bool, len(s.recipe.Steps)), make([]bool, len(s.recipe.States))
	for i := range s.recipe.Steps {
		view.Exact[i] = s.exact(s.recipe, i, false)
	}
	for i := range s.recipe.States {
		view.StateExact[i] = s.exact(s.recipe, i, true)
	}
	if p := s.pending; p != nil {
		view.Pending = p.view()
	}
	view.Held = []heldView{}
	for _, h := range s.held {
		view.Held = append(view.Held, heldView{h.id, h.fixture.Entry.File})
	}
	view.Disk, view.DiskFails = s.conflict, s.conflict && s.disk == nil
	if s.snapshot != nil {
		view.Snapshot = s.snapshot.view(s.name)
	}
	view.PresetNotes = presetNotes(s.recipe, view.OpenAddress)
	view.SiteRules = len(missingSiteRules(s.recipe))
	window, input := st.startCount(s)
	st.mu.Unlock()
	if window != nil {
		window.Run(input, func(output []byte, ok bool) { st.counted(s, output, ok) })
	}
	return view, nil
}

func (st *Studio) valuesView() valuesView {
	v := st.values
	return valuesView{v.TokenName, v.ExpiryDays, v.Contents, v.Issues, v.PullRequests, v.AllRepositories, slices.Clone(v.Repositories)}
}

func (st *Studio) setValues(body json.RawMessage) (any, error) {
	var v valuesView
	if err := decode(body, &v); err != nil {
		return nil, err
	}
	levels := []string{guide.AccessNone, guide.AccessRead, guide.AccessWrite}
	if v.TokenName == "" || v.ExpiryDays < 1 || v.ExpiryDays > 366 || !slices.Contains(levels, v.Contents) ||
		!slices.Contains(levels, v.Issues) || !slices.Contains(levels, v.PullRequests) {
		return nil, errValues
	}
	repositories := []string{}
	for _, repository := range v.Repositories {
		repository = strings.TrimSpace(repository)
		if !repositoryPattern.MatchString(repository) {
			return nil, errRepositories
		}
		if !slices.Contains(repositories, repository) {
			repositories = append(repositories, repository)
		}
	}
	st.mu.Lock()
	st.values = guide.Values{
		TokenName: v.TokenName, ExpiryDays: v.ExpiryDays, Today: st.now(),
		Contents: v.Contents, Issues: v.Issues, PullRequests: v.PullRequests,
		AllRepositories: v.AllRepositories, Repositories: repositories,
	}
	// The open page runs with the new values at once, so that a fill or a
	// Done condition on them can be tried without a new sign-in.
	var w Window
	var c *guide.Recipe
	if s := st.s; s != nil && s.window != nil {
		w, c = s.window, cloneRecipe(s.recipe)
	}
	values := st.values
	st.mu.Unlock()
	if w != nil {
		w.Reload(c, values)
	}
	return nil, nil
}

// repositoryPattern is a repository as OWNER/REPO.
var repositoryPattern = regexp.MustCompile(`^[A-Za-z0-9-]+/[A-Za-z0-9._-]+$`)

var kindPattern = regexp.MustCompile(`^[a-z]+$`)

func (st *Studio) setPersonal(body json.RawMessage) (any, error) {
	var request struct {
		Values []Personal `json:"values"`
	}
	if err := decode(body, &request); err != nil {
		return nil, err
	}
	for i, p := range request.Values {
		request.Values[i].Value = strings.TrimSpace(p.Value)
		request.Values[i].Collected = false
		if !kindPattern.MatchString(p.Kind) || len(request.Values[i].Value) < 2 {
			return nil, errPersonal
		}
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	// The interface sends the values that the developer typed or marked;
	// the collected ones stay while their rule finds them.
	collected := slices.DeleteFunc(st.personal, func(p Personal) bool { return !p.Collected })
	st.personal = nil
	for _, p := range append(request.Values, collected...) {
		st.addPersonal(p)
	}
	return nil, nil
}

// addPersonal adds a personal value to the session, once in any case,
// unless it is too short, has no valid kind, or holds a token form. The
// caller holds st.mu.
func (st *Studio) addPersonal(p Personal) bool {
	p.Value = strings.TrimSpace(p.Value)
	if !kindPattern.MatchString(p.Kind) || len(p.Value) < 2 {
		return false
	}
	for _, leak := range Leaks("personal", p.Value, nil) {
		if leak.Kind != emailKind {
			return false
		}
	}
	for _, have := range st.personal {
		if strings.EqualFold(have.Value, p.Value) {
			return false
		}
	}
	st.personal = append(st.personal, p)
	return true
}

// pickValues returns where the one element that a matcher finds holds a
// value, for the developer to take a personal value from: its text and its
// readable attributes, which the page scrubs first, the session's personal
// values included. Only the answer A personal value asks for them, so an
// ordinary pick sends no element's text. A value that holds a token form is
// dropped.
func (st *Studio) pickValues(body json.RawMessage) (any, error) {
	var request struct {
		Matcher *guide.Matcher `json:"matcher"`
	}
	if err := decode(body, &request); err != nil {
		return nil, err
	}
	if request.Matcher == nil {
		return nil, errNoMatcher
	}
	st.mu.Lock()
	s := st.s
	if s == nil || s.window == nil {
		st.mu.Unlock()
		return nil, errNoWindow
	}
	var collect []*guide.Collect
	if s.recipe.Scrub != nil {
		collect = s.recipe.Scrub.Collect
	}
	input, _ := json.Marshal(map[string]any{"call": "values", "origin": s.recipe.Origin, "matcher": request.Matcher,
		"personal": slices.Clone(st.personal), "collect": collect})
	w := s.window
	st.mu.Unlock()
	output, ok := runWait(w, input, st.wait)
	var reply struct {
		Page   string        `json:"page"`
		Values []valueSource `json:"values"`
	}
	if !ok || json.Unmarshal(output, &reply) != nil || reply.Page != "ok" {
		return nil, errPage
	}
	values := []valueSource{}
	for _, v := range reply.Values {
		if !slices.ContainsFunc(Leaks("pick", v.Value, nil), func(f Finding) bool { return f.Kind != emailKind }) {
			values = append(values, v)
		}
	}
	return map[string]any{"values": values}, nil
}

// valueSource is where a picked element holds a value: "text", or the
// attribute's name.
type valueSource struct {
	From  string `json:"from"`
	Value string `json:"value"`
}

// markPersonal adds the text of the one element that a matcher finds on
// the page to the session's personal values, as if the developer typed it;
// with Value, the part of its text or of one of its attributes that the
// developer took, such as the login in "Signed in as LOGIN", which the page
// confirms the element holds.
func (st *Studio) markPersonal(body json.RawMessage) (any, error) {
	var request struct {
		Kind    string         `json:"kind"`
		Matcher *guide.Matcher `json:"matcher"`
		Value   string         `json:"value"`
	}
	if err := decode(body, &request); err != nil {
		return nil, err
	}
	if !kindPattern.MatchString(request.Kind) {
		return nil, errPersonal
	}
	if request.Matcher == nil {
		return nil, errNoMatcher
	}
	st.mu.Lock()
	s := st.s
	if s == nil || s.window == nil {
		st.mu.Unlock()
		return nil, errNoWindow
	}
	call := map[string]any{"call": "personal", "origin": s.recipe.Origin, "matcher": request.Matcher}
	if part := strings.TrimSpace(request.Value); part != "" {
		call["part"] = part
	}
	input, _ := json.Marshal(call)
	w := s.window
	st.mu.Unlock()
	output, ok := runWait(w, input, st.wait)
	var reply struct {
		Page  string `json:"page"`
		Value string `json:"value"`
	}
	if !ok || json.Unmarshal(output, &reply) != nil || reply.Page != "ok" {
		return nil, errPage
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.s != s {
		return nil, errNoRecipe
	}
	value := strings.Join(strings.Fields(reply.Value), " ")
	known := slices.ContainsFunc(st.personal, func(p Personal) bool { return strings.EqualFold(p.Value, value) })
	if !known && !st.addPersonal(Personal{Kind: request.Kind, Value: value}) {
		if strings.TrimSpace(request.Value) != "" {
			return nil, errPersonalPart
		}
		return nil, errPersonalPick
	}
	s.picked, s.extra = nil, nil
	return nil, nil
}

// openPresets loads the opening address, with the current app values, in
// the window, as the guide opens it.
func (st *Studio) openPresets(json.RawMessage) (any, error) {
	st.mu.Lock()
	s := st.s
	if s == nil || s.window == nil {
		st.mu.Unlock()
		return nil, errNoWindow
	}
	if pageOf(s.recipe, s.window.Address()) == "" {
		st.mu.Unlock()
		return nil, errElsewhere
	}
	address := guide.NewHost(cloneRecipe(s.recipe), st.values).OpenAddress()
	if pageOf(s.recipe, address) == "" {
		st.mu.Unlock()
		return nil, errOpenAddress
	}
	input, _ := json.Marshal(map[string]any{"call": "visit", "origin": s.recipe.Origin, "address": address})
	w := s.window
	st.mu.Unlock()
	w.Run(input, func([]byte, bool) {})
	return nil, nil
}

// serviceOf names a new recipe's service after its host's registrable
// label, such as github for api.github.com.
func serviceOf(host string) string {
	service := siteLabel(host)
	if service == "" {
		return "service"
	}
	return service
}

// secondLevels are the labels that, under a two-letter country domain,
// stand for a kind of registrant, as co in example.co.uk.
var secondLevels = []string{"ac", "co", "com", "edu", "gov", "net", "org"}

// siteLabel returns the label of a host that names the site, such as
// github for github.com and bitbucket for api.bitbucket.org, in lowercase
// letters, digits, and hyphens; "" for an IP address or a single label.
func siteLabel(host string) string {
	labels := strings.Split(strings.Trim(strings.ToLower(host), "."), ".")
	if len(labels) < 2 || allDigits(labels[len(labels)-1]) {
		return ""
	}
	i := len(labels) - 2
	if i > 0 && len(labels[i+1]) == 2 && slices.Contains(secondLevels, labels[i]) {
		i--
	}
	return strings.Trim(regexp.MustCompile(`[^a-z0-9]+`).ReplaceAllString(labels[i], "-"), "-")
}

func (st *Studio) newRecipe(body json.RawMessage) (any, error) {
	var request struct {
		Name    string `json:"name"`
		Address string `json:"address"`
	}
	if err := decode(body, &request); err != nil {
		return nil, err
	}
	if !namePattern.MatchString(request.Name) {
		return nil, errName
	}
	if st.store.Exists(request.Name) {
		return nil, errNameInUse
	}
	u, err := url.Parse(request.Address)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.Opaque != "" {
		return nil, errHTTPS
	}
	route := u.EscapedPath()
	if route == "" {
		route = "/"
	}
	recipe := &guide.Recipe{
		Name: request.Name, Title: request.Name, Version: 1, Service: serviceOf(u.Hostname()), Credential: "token",
		Origin: "https://" + strings.ToLower(u.Host), Routes: []string{route}, Languages: []string{"en"},
		Open: strings.Split(request.Address, "#")[0], Steps: []*guide.Step{},
	}
	// On a site that the studio knows, the recipe starts with the studio's
	// scrub rules, so the developer types none of their values.
	if rules := SiteRules(recipe.Origin); len(rules) > 0 {
		recipe.Scrub = &guide.Scrub{Collect: rules}
	}
	return nil, st.start(&session{name: request.Name, recipe: recipe}, nil)
}

func (st *Studio) openRecipe(body json.RawMessage) (any, error) {
	var request struct {
		Name string `json:"name"`
	}
	if err := decode(body, &request); err != nil {
		return nil, err
	}
	recipe, data, failures := st.store.Load(request.Name)
	if failures != nil {
		return nil, errBadRecipe
	}
	return nil, st.start(&session{name: request.Name, recipe: recipe, saved: cloneRecipe(recipe)}, data)
}

// start opens the session's window and watches the recipe's file. data is
// the file as read, nil for a new recipe, whose file another program could
// still create before the studio's first write.
func (st *Studio) start(s *session, data []byte) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.s != nil {
		return errOpen
	}
	st.s, st.notice = s, ""
	s.watch = Watch(st.store.recipePath(s.name), data, st.every, func(data []byte) { st.onDisk(s, data) })
	st.openWindow(s)
	return nil
}

func (st *Studio) openWindow(s *session) {
	var w Window
	closed := func() { st.closed(s, &w) }
	w = st.open(cloneRecipe(s.recipe), st.values, closed)
	s.window = w
}

func (st *Studio) closed(s *session, w *Window) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.s == s && s.window == *w {
		s.window, s.counts, s.picking, s.picked = nil, nil, false, nil
		s.notice = noticeClosed
	}
}

func (st *Studio) reopen(json.RawMessage) (any, error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.s == nil {
		return nil, errNoRecipe
	}
	if st.s.window == nil {
		st.s.notice = ""
		st.openWindow(st.s)
	}
	return nil, nil
}

func (st *Studio) closeRecipe(json.RawMessage) (any, error) {
	st.mu.Lock()
	s := st.s
	st.s = nil
	st.mu.Unlock()
	if s == nil {
		return nil, nil
	}
	if s.watch != nil {
		s.watch.Stop()
	}
	if s.window != nil {
		s.window.Close()
	}
	return nil, nil
}

// onDisk applies a change of the open recipe's file: the new version when
// it passes the check, or the failures while the last valid version runs.
// While the working copy has unsaved work, it keeps the working copy and
// waits for the developer to reload the file's version or keep their own.
func (st *Studio) onDisk(s *session, data []byte) {
	st.mu.Lock()
	if st.s != s {
		st.mu.Unlock()
		return
	}
	recipe, failures := parseNamed(s.name, data)
	if failures != nil {
		// A save would write over the file's edit, which may be half done.
		s.failures, s.notice, s.conflict, s.disk = failures, noticeDiskFails, true, nil
		st.mu.Unlock()
		return
	}
	if s.unsaved() {
		if s.notice == noticeDiskFails {
			s.failures = nil // The file's earlier failures are gone.
		}
		s.conflict, s.disk, s.notice = true, recipe, ""
		// A file put back as the studio last saved it needs no choice.
		if same(recipe, s.saved) {
			s.conflict, s.disk = false, nil
		}
		st.mu.Unlock()
		return
	}
	st.applyDisk(s, recipe)
}

// same reports whether two recipes format alike.
func same(a, b *guide.Recipe) bool {
	if a == nil || b == nil {
		return a == b
	}
	x, _ := guide.Format(cloneRecipe(a))
	y, _ := guide.Format(cloneRecipe(b))
	return bytes.Equal(x, y)
}

// unsaved reports whether the session holds work that the recipe file does
// not: a change of the working copy, a save that waits for Write, or a
// held page state.
func (s *session) unsaved() bool {
	return s.pending != nil || len(s.held) > 0 || !same(s.recipe, s.saved)
}

// applyDisk runs recipe, the file's version, as the working copy and the
// saved version. The caller holds st.mu, which applyDisk releases.
func (st *Studio) applyDisk(s *session, recipe *guide.Recipe) {
	s.recipe, s.saved, s.pending, s.held, s.conflict, s.disk, s.above = recipe, cloneRecipe(recipe), nil, nil, false, nil, 0
	s.failures, s.leaks, s.notice = nil, nil, noticeReloaded
	w, c, values := s.window, cloneRecipe(recipe), st.values
	st.mu.Unlock()
	if w != nil {
		w.Reload(c, values)
	}
}

// reloadDisk runs the version on disk and drops the working copy's
// unsaved work.
func (st *Studio) reloadDisk(json.RawMessage) (any, error) {
	st.mu.Lock()
	s := st.s
	if s == nil || s.disk == nil {
		st.mu.Unlock()
		return nil, errNoDisk
	}
	st.applyDisk(s, s.disk)
	return nil, nil
}

// keepMine keeps the working copy and its unsaved work over the version on
// disk. Saves still compare with the version that the studio saved, so
// each step's own change waits for its own Save step as before, and the
// next write replaces the file whole, with a version above the file's.
func (st *Studio) keepMine(json.RawMessage) (any, error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	s := st.s
	if s == nil || !s.conflict {
		return nil, errNoDisk
	}
	if s.disk != nil {
		s.above = max(s.above, s.disk.Version)
	}
	if s.notice == noticeDiskFails {
		s.failures = nil
	}
	s.conflict, s.disk, s.notice = false, nil, noticeDiskKept
	if p := s.pending; p != nil && p.recipe.Version <= s.above {
		p.recipe.Version = s.above + 1
		p.data, _ = guide.Format(p.recipe)
		if p.fixture != nil {
			p.fixture.Entry.Version = p.recipe.Version
		}
		for _, f := range p.held {
			f.Entry.Version = p.recipe.Version
		}
	}
	return nil, nil
}

// ---- Editing and counting ----

func (st *Studio) edit(body json.RawMessage) (any, error) {
	var e Edit
	if err := decode(body, &e); err != nil {
		return nil, err
	}
	st.mu.Lock()
	s := st.s
	if s == nil {
		st.mu.Unlock()
		return nil, errNoRecipe
	}
	e.Page = ""
	if s.window != nil {
		e.Page = s.window.Address()
	}
	if err := Apply(s.recipe, e); err != nil {
		st.mu.Unlock()
		return nil, err
	}
	s.pending, s.failures, s.leaks, s.notice = nil, nil, nil, ""
	if e.Op == "answer" {
		s.picked, s.extra = nil, nil
	}
	w, c, values := s.window, cloneRecipe(s.recipe), st.values
	st.mu.Unlock()
	if w != nil {
		w.Reload(c, values)
	}
	return st.state(nil)
}

func (st *Studio) countExtra(body json.RawMessage) (any, error) {
	var request struct {
		Matcher *guide.Matcher `json:"matcher"`
	}
	if err := decode(body, &request); err != nil {
		return nil, err
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.s == nil {
		return nil, errNoRecipe
	}
	st.s.extra = request.Matcher
	return nil, nil
}

// matchers lists every matcher of the recipe by its path, as a failure of
// the recipe check names it.
func matchers(r *guide.Recipe) map[string]*guide.Matcher {
	out := map[string]*guide.Matcher{}
	put := func(key string, m *guide.Matcher) {
		if m != nil {
			out[key] = m
		}
	}
	for i, state := range r.States {
		put(path("states", i, "recognize"), state.Recognize)
	}
	for i, step := range r.Steps {
		put(path("steps", i, "recognize"), step.Recognize)
		for name, reading := range step.Read {
			put(path("steps", i, "read."+name+".control"), reading.Control)
		}
		for j, fill := range step.Fill {
			put(path("steps", i, "fill."+strconv.Itoa(j)+".control"), fill.Control)
		}
		if step.Next != nil {
			put(path("steps", i, "next.control"), step.Next.Control)
		}
		put(path("steps", i, "token"), step.Token)
	}
	return out
}

func path(list string, i int, rest string) string {
	return list + "." + strconv.Itoa(i) + "." + rest
}

// startCount returns the call that counts the recipe's matchers on the
// page, unless one runs or the page is closed.
func (st *Studio) startCount(s *session) (Window, []byte) {
	if s.window == nil || s.counting {
		return nil, nil
	}
	all := matchers(s.recipe)
	if s.extra != nil {
		all["extra"] = s.extra
	}
	var outline *guide.Matcher
	if i := s.window.NextAction(); i >= 0 && i < len(s.recipe.Steps) && s.recipe.Steps[i].Next != nil {
		outline = s.recipe.Steps[i].Next.Control
	}
	// Each count also runs the recipe's scrub rules, so that the values
	// they find on each page join the session's personal values.
	var collect []*guide.Collect
	if s.recipe.Scrub != nil {
		collect = s.recipe.Scrub.Collect
	}
	input, _ := json.Marshal(map[string]any{"call": "count", "origin": s.recipe.Origin, "matchers": all, "outline": outline, "collect": collect})
	s.counting = true
	return s.window, input
}

func (st *Studio) counted(s *session, output []byte, ok bool) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.s != s {
		return
	}
	s.counting = false
	var reply struct {
		Page      string           `json:"page"`
		Counts    map[string]Count `json:"counts"`
		Collected []Personal       `json:"collected"`
	}
	if !ok || json.Unmarshal(output, &reply) != nil || reply.Page != "ok" {
		s.counts = nil
		return
	}
	s.counts = reply.Counts
	for _, p := range reply.Collected {
		st.addPersonal(Personal{Kind: p.Kind, Value: p.Value, Collected: true})
	}
}

// ---- Picking ----

func (st *Studio) pick(body json.RawMessage) (any, error) {
	var request struct {
		Step      int            `json:"step"`
		State     bool           `json:"state"`
		Container bool           `json:"container"`
		Scope     *guide.Matcher `json:"scope"`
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
	var scopes []*guide.Matcher
	if !request.State && request.Step >= 0 && request.Step < len(s.recipe.Steps) && s.recipe.Steps[request.Step].Recognize != nil {
		scopes = append(scopes, s.recipe.Steps[request.Step].Recognize)
	}
	if request.Scope != nil {
		scopes = append(scopes, request.Scope)
	}
	s.pickSeq++
	seq := s.pickSeq
	s.picking, s.picked = true, nil
	input, _ := json.Marshal(map[string]any{
		"call": "pick", "origin": s.recipe.Origin, "container": request.Container, "scopes": scopes, "roles": guide.Roles(),
	})
	w := s.window
	st.mu.Unlock()
	w.Run(input, func(output []byte, ok bool) { st.picked(s, seq, output, ok) })
	return nil, nil
}

func (st *Studio) picked(s *session, seq int, output []byte, ok bool) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.s != s || s.pickSeq != seq {
		return
	}
	s.picking = false
	var reply struct {
		Page      string          `json:"page"`
		Cancelled bool            `json:"cancelled"`
		Picked    json.RawMessage `json:"picked"`
	}
	if !ok || json.Unmarshal(output, &reply) != nil || reply.Page != "ok" || reply.Cancelled || reply.Picked == nil {
		if ok && reply.Page == "outside" {
			s.notice = noticePickOutside
		}
		return
	}
	// The pick script drops what holds a token form; check again here.
	for _, leak := range Leaks("pick", string(reply.Picked), nil) {
		if leak.Kind != emailKind {
			s.notice = noticePickToken
			return
		}
	}
	s.picked = reply.Picked
}

func (st *Studio) cancelPick(json.RawMessage) (any, error) {
	st.mu.Lock()
	s := st.s
	if s == nil {
		st.mu.Unlock()
		return nil, nil
	}
	if s.window == nil {
		s.picking, s.picked, s.extra = false, nil, nil
		st.mu.Unlock()
		return nil, nil
	}
	s.pickSeq++
	s.picking, s.picked, s.extra = false, nil, nil
	input, _ := json.Marshal(map[string]any{"call": "cancel", "origin": s.recipe.Origin})
	w := s.window
	st.mu.Unlock()
	w.Run(input, func([]byte, bool) {})
	return nil, nil
}

// ---- Saving ----

// setVersion gives c, the working copy as the next save writes it, its
// version: 1 for a new recipe, and the saved version raised by one when
// anything changed.
func (s *session) setVersion(c *guide.Recipe) {
	if s.saved == nil {
		c.Version = max(1, s.above+1)
		return
	}
	c.Version = s.saved.Version
	now, _ := guide.Format(c)
	before, _ := guide.Format(s.saved)
	if !bytes.Equal(now, before) {
		c.Version = s.saved.Version + 1
	}
	if c.Version <= s.above {
		c.Version = s.above + 1
	}
}

// otherChanges names each step and page state of c, other than the one
// whose id is keep, that is new or differs from the saved version. A save
// writes only its own step's changes, which its page has just verified:
// another step's change waits for that step's own Save step. Order,
// removals, and the recipe's own fields need no page.
func otherChanges(c, saved *guide.Recipe, keep string, held map[string]string) []guide.Failure {
	savedStates := maps.Clone(held)
	if savedStates == nil {
		savedStates = map[string]string{}
	}
	savedSteps := map[string]string{}
	if saved != nil {
		for _, step := range saved.Steps {
			savedSteps[step.ID] = encode(step)
		}
		for _, state := range saved.States {
			savedStates[state.ID] = encode(state)
		}
	}
	var out []guide.Failure
	for i, step := range c.Steps {
		if step.ID != keep && savedSteps[step.ID] != encode(step) {
			out = append(out, guide.Failure{Path: "steps." + strconv.Itoa(i), Text: textUnsavedStep})
		}
	}
	for i, state := range c.States {
		if state.ID != keep && savedStates[state.ID] != encode(state) {
			out = append(out, guide.Failure{Path: "states." + strconv.Itoa(i), Text: textUnsavedStep})
		}
	}
	return out
}

func encode(v any) string {
	data, _ := json.Marshal(v)
	return string(data)
}

// textUnsavedStep is the failure of a save that would write another
// step's unsaved change.
const textUnsavedStep = "this step has unsaved changes: save it with its own Save step, on its page"

// heldStates maps each held page state's id to the state as its page
// verified it.
func (s *session) heldStates() map[string]string {
	out := map[string]string{}
	for _, h := range s.held {
		out[h.id] = h.state
	}
	return out
}

// heldFixtures returns the fixtures of the held page states that c still
// has as their pages verified them.
func (s *session) heldFixtures(c *guide.Recipe) []*Fixture {
	var out []*Fixture
	for _, h := range s.held {
		i := slices.IndexFunc(c.States, func(state *guide.State) bool { return state.ID == h.id })
		if i >= 0 && encode(c.States[i]) == h.state {
			f := *h.fixture
			f.Entry.Version = c.Version
			out = append(out, &f)
		}
	}
	return out
}

// holdFailures keeps the failures of the recipe check that hold a page
// state back: those of the recipe's own fields and of state i. A recipe
// that has no written step fails on its steps until the first is saved.
func holdFailures(failures []guide.Failure, i int) []guide.Failure {
	own := "states." + strconv.Itoa(i)
	out := slices.DeleteFunc(failures, func(f guide.Failure) bool {
		if f.Path == "steps" || strings.HasPrefix(f.Path, "steps.") || f.Path == "tokenForm" {
			return true
		}
		return strings.HasPrefix(f.Path, "states.") && f.Path != own && !strings.HasPrefix(f.Path, own+".")
	})
	if len(out) == 0 {
		return nil
	}
	return out
}

// exactKeys are the matchers of a step or page state that must find
// exactly one element where it is saved. A count reading counts, and a
// list match reads a list, so neither needs one.
func exactKeys(r *guide.Recipe, i int, state bool) []string {
	if state {
		return []string{path("states", i, "recognize")}
	}
	step := r.Steps[i]
	keys := []string{path("steps", i, "recognize")}
	for name, reading := range step.Read {
		value, _ := appValue(reading.App)
		if reading.Kind != guide.ReadCount && !(reading.Kind == guide.ReadMatch && value.Kind == "list") {
			keys = append(keys, path("steps", i, "read."+name+".control"))
		}
	}
	for j := range step.Fill {
		keys = append(keys, path("steps", i, "fill."+strconv.Itoa(j)+".control"))
	}
	if step.Next != nil {
		keys = append(keys, path("steps", i, "next.control"))
	}
	if step.Token != nil {
		keys = append(keys, path("steps", i, "token"))
	}
	return keys
}

// preparedKeys are the matchers of step i that may find no element where
// the step is saved: those that an earlier fill of the step prepares, such
// as a permission's row, which GitHub's form opened without presets shows
// only once Add permissions has chosen the permission. They are the
// control of a reading that more than one fill follows, and each of those
// fills but the first.
func preparedKeys(r *guide.Recipe, i int) map[string]bool {
	out := map[string]bool{}
	step := r.Steps[i]
	first := map[string]bool{}
	for j, fill := range step.Fill {
		if !first[fill.Reading] {
			first[fill.Reading] = true
			continue
		}
		out[path("steps", i, "fill."+strconv.Itoa(j)+".control")] = true
		out[path("steps", i, "read."+fill.Reading+".control")] = true
	}
	return out
}

// exact reports whether each matcher of a step or page state that must
// find exactly one element does on the page, by the last count; one that
// an earlier fill prepares may find none.
func (s *session) exact(r *guide.Recipe, i int, state bool) bool {
	prepared := map[string]bool{}
	if !state {
		prepared = preparedKeys(r, i)
	}
	for _, key := range exactKeys(r, i, state) {
		if c := s.counts[key]; !c.One && !(prepared[key] && c.Count == 0) {
			return false
		}
	}
	return true
}

// routeCovers reports whether a path is one of the routes, "*" standing
// for one whole segment, as the guide matches them.
func routeCovers(routes []string, p string) bool {
	got := strings.Split(p, "/")
	for _, route := range routes {
		want := strings.Split(route, "/")
		if len(want) != len(got) {
			continue
		}
		match := true
		for i := range want {
			if want[i] != got[i] && !(want[i] == "*" && got[i] != "") {
				match = false
				break
			}
		}
		if match {
			return true
		}
	}
	return false
}

// ProposeRoute is the route that the studio proposes for a page's path:
// the path with each all-digit segment as "*".
func ProposeRoute(p string) string {
	parts := strings.Split(p, "/")
	for i, part := range parts {
		if allDigits(part) {
			parts[i] = "*"
		}
	}
	return strings.Join(parts, "/")
}

type saveResult struct {
	NeedRoute string          `json:"needRoute,omitempty"`
	Failures  []guide.Failure `json:"failures,omitempty"`
	Leaks     []Finding       `json:"leaks,omitempty"`
	Pending   *pendingView    `json:"pending,omitempty"`
	Written   bool            `json:"written,omitempty"`
	Held      bool            `json:"held,omitempty"`
	Snapshot  *snapshotView   `json:"snapshot,omitempty"`
	Notice    string          `json:"notice,omitempty"`
}

var statePattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

func (st *Studio) save(body json.RawMessage) (any, error) {
	var request struct {
		// Fixture saves the page as a fixture of step Step, or of page
		// state Step when State is set; As names a further state of the
		// page. Without Fixture, only the recipe is saved.
		Fixture bool   `json:"fixture"`
		Step    int    `json:"step"`
		State   bool   `json:"state"`
		As      string `json:"as"`
		Route   string `json:"route"`
	}
	if err := decode(body, &request); err != nil {
		return nil, err
	}
	st.mu.Lock()
	s := st.s
	if s == nil {
		st.mu.Unlock()
		return nil, errNoRecipe
	}
	if s.conflict {
		st.mu.Unlock()
		return nil, errDiskChanged
	}
	s.failures, s.leaks, s.pending = nil, nil, nil
	c := cloneRecipe(s.recipe)
	var id, address string
	if request.Fixture {
		list := len(c.Steps)
		if request.State {
			list = len(c.States)
		}
		switch {
		case s.window == nil:
			st.mu.Unlock()
			return nil, errNoWindow
		case request.Step < 0 || request.Step >= list:
			st.mu.Unlock()
			return nil, errNoStep
		case request.As != "" && !statePattern.MatchString(request.As):
			st.mu.Unlock()
			return nil, errStateName
		}
		if !s.exact(c, request.Step, request.State) {
			st.mu.Unlock()
			return nil, errNotExact
		}
		if request.State {
			id = c.States[request.Step].ID
		} else {
			id = c.Steps[request.Step].ID
		}
		address = s.window.Address()
		u, err := url.Parse(address)
		if err != nil || u.Scheme+"://"+u.Host != c.Origin {
			st.mu.Unlock()
			return nil, errElsewhere
		}
		p := u.EscapedPath()
		if p == "" {
			p = "/"
		}
		if !routeCovers(c.Routes, p) {
			if request.Route == "" {
				st.mu.Unlock()
				return saveResult{NeedRoute: ProposeRoute(p)}, nil
			}
			if !routeCovers([]string{request.Route}, p) {
				st.mu.Unlock()
				return nil, errRoute
			}
			c.Routes = append(c.Routes, request.Route)
		}
	}
	// A page state of a recipe that has no written step waits in memory
	// for the first step, because a recipe without a step fails the check.
	hold := request.Fixture && request.State && s.saved == nil
	var held []*Fixture
	if hold {
		c.Version = 1
	} else {
		if failures := otherChanges(c, s.saved, id, s.heldStates()); failures != nil {
			s.failures = failures
			st.mu.Unlock()
			return saveResult{Failures: failures}, nil
		}
		s.setVersion(c)
		held = s.heldFixtures(c)
	}
	data, err := guide.Format(c)
	if err != nil {
		st.mu.Unlock()
		return nil, err
	}
	personal := slices.Clone(st.personal)
	if hold {
		failures, leaks := holdFailures(guide.Check(data), request.Step), Leaks("recipe", string(data), personal)
		if len(failures) > 0 || len(leaks) > 0 {
			return st.refused(s, &Refusal{Failures: failures, Leaks: leaks})
		}
	} else if err := Check(s.name, data, held, personal); err != nil {
		return st.refused(s, err)
	}
	p := &pending{data: data, recipe: c, personal: personal, report: json.RawMessage("[]"), held: held, hold: hold}
	if !request.Fixture {
		// A save that removes a step's fixtures waits for Write, which the
		// panel names them for; any other writes the recipe at once.
		if p.replaces, p.removes = st.fileChanges(s, p); len(p.removes) > 0 {
			s.pending = p
			view := p.view()
			st.mu.Unlock()
			return saveResult{Pending: view}, nil
		}
		st.mu.Unlock()
		return st.doWrite(s, p)
	}
	if hold && len(c.Routes) > len(s.recipe.Routes) {
		p.route = c.Routes[len(c.Routes)-1]
	}
	var collect []*guide.Collect
	if c.Scrub != nil {
		collect = c.Scrub.Collect
	}
	input, _ := json.Marshal(map[string]any{"call": "fixture", "origin": c.Origin, "personal": personal, "collect": collect})
	w, step := s.window, id
	if !request.State {
		p.token = c.Steps[request.Step].Token != nil
	}
	st.mu.Unlock()

	page, err := readPage(runWait(w, input, st.wait))
	if err != nil {
		return nil, err
	}
	p.report, p.personal = page.report(personal), append(p.personal, page.found()...)
	p.fixture = &Fixture{HTML: []byte(page.HTML), Entry: Entry{
		File: FixtureFile(step, request.As), Step: step, Service: c.Service, Version: c.Version,
		Captured: st.now().Format(time.DateOnly), Address: page.Address,
	}}
	st.mu.Lock()
	if st.s != s {
		st.mu.Unlock()
		return nil, errNoRecipe
	}
	if hold {
		if failures, leaks := checkFixtures([]*Fixture{p.fixture}, p.personal); failures != nil || leaks != nil {
			return st.refused(s, &Refusal{Failures: failures, Leaks: leaks})
		}
	} else if err := Check(s.name, data, append([]*Fixture{p.fixture}, held...), p.personal); err != nil {
		return st.refused(s, err)
	}
	p.replaces, p.removes = st.fileChanges(s, p)
	s.pending = p
	view := p.view()
	st.mu.Unlock()
	return saveResult{Pending: view}, nil
}

// heldSuffix marks a held page state's fixture in the panel's list.
const heldSuffix = " (held in memory)"

// fileChanges names the files that writing p replaces or removes: a
// fixture of the same name, in the fixture directory or held in memory,
// and each fixture whose step or page state the recipe no longer has, or
// that the manifest does not list, which the write's new directory drops.
// The caller holds st.mu.
func (st *Studio) fileChanges(s *session, p *pending) (replaces, removes []string) {
	if p.hold {
		for _, h := range s.held {
			if h.fixture.Entry.File == p.fixture.Entry.File {
				replaces = append(replaces, h.fixture.Entry.File+heldSuffix)
			}
		}
		return replaces, nil
	}
	var adds []string
	if p.fixture != nil {
		adds = append(adds, p.fixture.Entry.File)
	}
	for _, f := range p.held {
		adds = append(adds, f.Entry.File)
	}
	m, _ := st.store.manifest(s.name)
	listed := map[string]bool{}
	for _, entry := range m.Fixtures {
		listed[entry.File] = true
		switch {
		case slices.Contains(adds, entry.File):
			replaces = append(replaces, entry.File)
		case !slices.Contains(ids(p.recipe), entry.Step):
			removes = append(removes, entry.File)
		}
	}
	if len(adds) > 0 || len(removes) > 0 {
		files, _ := os.ReadDir(st.store.fixtureDir(s.name))
		for _, file := range files {
			name := file.Name()
			switch {
			case name == "manifest.json" || listed[name]:
			case slices.Contains(adds, name):
				replaces = append(replaces, name)
			default:
				removes = append(removes, name)
			}
		}
	}
	slices.Sort(replaces)
	slices.Sort(removes)
	return replaces, removes
}

// scrubbedPage is the pick script's fixture of a page: its scrubbed HTML
// and address, and the report of each replacement.
type scrubbedPage struct {
	Page    string `json:"page"`
	HTML    string `json:"html"`
	Address string `json:"address"`
	Report  []struct {
		Kind        string `json:"kind"`
		Value       string `json:"value"`
		Session     *int   `json:"session"`
		Placeholder string `json:"placeholder"`
		Count       int    `json:"count"`
	} `json:"report"`
}

func readPage(output []byte, ok bool) (*scrubbedPage, error) {
	var page scrubbedPage
	if !ok || json.Unmarshal(output, &page) != nil || page.Page != "ok" {
		return nil, errPage
	}
	return &page, nil
}

// report is the replacement report as the interface shows it: a value of
// the session's, which the page names by its index in personal, by value.
func (page *scrubbedPage) report(personal []Personal) json.RawMessage {
	type item struct {
		Kind        string `json:"kind"`
		Value       string `json:"value,omitempty"`
		Placeholder string `json:"placeholder"`
		Count       int    `json:"count"`
	}
	report := []item{}
	for _, entry := range page.Report {
		if entry.Session != nil && *entry.Session >= 0 && *entry.Session < len(personal) {
			entry.Value = personal[*entry.Session].Value
		}
		report = append(report, item{entry.Kind, entry.Value, entry.Placeholder, entry.Count})
	}
	out, _ := json.Marshal(report)
	return out
}

// found returns the values that a recipe's rule collected on the page
// alone, which protect the write too.
func (page *scrubbedPage) found() []Personal {
	var out []Personal
	for _, entry := range page.Report {
		if entry.Session == nil && entry.Value != "" {
			out = append(out, Personal{Kind: entry.Kind, Value: entry.Value})
		}
	}
	return out
}

// refused records a refusal on the session and unlocks the studio.
func (st *Studio) refused(s *session, err error) (any, error) {
	defer st.mu.Unlock()
	var refusal *Refusal
	if !errors.As(err, &refusal) {
		return nil, err
	}
	s.failures, s.leaks = refusal.Failures, refusal.Leaks
	return saveResult{Failures: refusal.Failures, Leaks: refusal.Leaks}, nil
}

func runWait(w Window, input []byte, wait time.Duration) ([]byte, bool) {
	type result struct {
		output []byte
		ok     bool
	}
	done := make(chan result, 1)
	w.Run(input, func(output []byte, ok bool) { done <- result{output, ok} })
	select {
	case r := <-done:
		return r.output, r.ok
	case <-time.After(wait):
		return nil, false
	}
}

// write writes the save that waits. When it replaces or removes a file,
// the request must say Replace, which the interface sends only from the
// panel that lists them, and the list must be the one the panel shows.
func (st *Studio) write(body json.RawMessage) (any, error) {
	var request struct {
		Replace bool `json:"replace"`
	}
	if err := decode(body, &request); err != nil {
		return nil, err
	}
	st.mu.Lock()
	s := st.s
	if s == nil || s.pending == nil {
		st.mu.Unlock()
		return nil, errNothing
	}
	if s.conflict {
		st.mu.Unlock()
		return nil, errDiskChanged
	}
	replaces, removes := st.fileChanges(s, s.pending)
	if !slices.Equal(replaces, s.pending.replaces) || !slices.Equal(removes, s.pending.removes) {
		s.pending.replaces, s.pending.removes = replaces, removes
		st.mu.Unlock()
		return nil, errReplaced
	}
	if (len(replaces) > 0 || len(removes) > 0) && !request.Replace {
		st.mu.Unlock()
		return nil, errReplace
	}
	// A value that the developer marked or a rule collected since the save
	// protects the write too.
	p := *s.pending
	p.personal = append(slices.Clone(p.personal), st.personal...)
	if p.hold {
		return st.hold(s, &p)
	}
	st.mu.Unlock()
	return st.doWrite(s, &p)
}

// hold keeps a page state's checked fixture in memory until the recipe's
// first step is written, and adds the route that its save added to the
// working copy. The caller holds st.mu, which hold releases.
func (st *Studio) hold(s *session, p *pending) (any, error) {
	if failures, leaks := checkFixtures([]*Fixture{p.fixture}, p.personal); failures != nil || leaks != nil {
		return st.refused(s, &Refusal{Failures: failures, Leaks: leaks})
	}
	// An edit drops a pending save, so the working copy has the state as
	// its page verified it.
	id := p.fixture.Entry.Step
	state := encode(p.recipe.States[slices.IndexFunc(p.recipe.States, func(state *guide.State) bool { return state.ID == id })])
	s.held = slices.DeleteFunc(s.held, func(h *heldState) bool { return h.fixture.Entry.File == p.fixture.Entry.File })
	// The newest save verified the state as it is now, for each of its
	// fixtures.
	for _, h := range s.held {
		if h.id == id {
			h.state = state
		}
	}
	s.held = append(s.held, &heldState{id: id, state: state, fixture: p.fixture})
	s.pending = nil
	s.notice = "The page state " + id + noticeHeld
	var w Window
	var c *guide.Recipe
	if p.route != "" && !slices.Contains(s.recipe.Routes, p.route) {
		s.recipe.Routes = append(s.recipe.Routes, p.route)
		w, c = s.window, cloneRecipe(s.recipe)
	}
	values, notice := st.values, s.notice
	st.mu.Unlock()
	if w != nil {
		w.Reload(c, values)
	}
	return saveResult{Held: true, Notice: notice}, nil
}

func (st *Studio) discard(json.RawMessage) (any, error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.s != nil {
		st.s.pending = nil
	}
	return nil, nil
}

// doWrite writes a pending save, with the held page states, and on
// success makes it the saved version, watches the file, and runs it in the
// window.
func (st *Studio) doWrite(s *session, p *pending) (any, error) {
	var adds []*Fixture
	if p.fixture != nil {
		adds = append(adds, p.fixture)
	}
	adds = append(adds, p.held...)
	// A change on disk that the watcher has not reported yet, or a file
	// that another program created for a new recipe, would be written over
	// without the choice: the watcher looks first.
	changed, err := s.watch.Write(func() error { return st.store.Write(s.name, p.data, adds, p.personal) })
	if changed != nil {
		st.onDisk(s, changed)
		st.mu.Lock()
		conflict := s.conflict
		st.mu.Unlock()
		if conflict {
			return nil, errDiskChanged
		}
		return nil, errDiskApplied
	}
	st.mu.Lock()
	if st.s != s {
		st.mu.Unlock()
		return nil, errNoRecipe
	}
	switch {
	case errors.As(err, new(*Refusal)):
		return st.refused(s, err)
	case errors.Is(err, ErrRecipeNotWritten):
		s.pending = p
		st.mu.Unlock()
		return nil, errRecipeWritten
	case err != nil:
		s.pending = nil
		st.mu.Unlock()
		return nil, errWriteFailed
	}
	s.recipe, s.saved, s.pending, s.held, s.above = cloneRecipe(p.recipe), cloneRecipe(p.recipe), nil, nil, 0
	s.notice = "Saved version " + strconv.Itoa(p.recipe.Version) + "."
	if p.token {
		s.notice += noticeToken
	}
	w, c, values, notice := s.window, cloneRecipe(p.recipe), st.values, s.notice
	st.mu.Unlock()
	if w != nil {
		w.Reload(c, values)
	}
	return saveResult{Written: true, Notice: notice}, nil
}
