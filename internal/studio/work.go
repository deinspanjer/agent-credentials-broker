package studio

import (
	"context"
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/deinspanjer/agent-credentials-broker/app"
	"github.com/deinspanjer/agent-credentials-broker/internal/guide"
)

const (
	errWorkOpen     = app.Error("A site is open. Go back to Home before you open another.")
	errCloseTimeout = app.Error("The page did not close.")
	errHTTPS        = app.Error("The address must be an HTTPS address.")
	errSite         = app.Error("The address does not name a site that the studio can keep.")
)

var sitePattern = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)*(:[0-9]{1,5})?$`)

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
	if !sitePattern.MatchString(site) || !validSitePort(parsed) {
		return "", errSite
	}
	return canonicalSite(site), nil
}

func validSitePort(address *url.URL) bool {
	port := address.Port()
	if port == "" {
		return !strings.HasSuffix(address.Host, ":")
	}
	number, err := strconv.ParseUint(port, 10, 16)
	return err == nil && number != 0
}

func canonicalSite(site string) string {
	return strings.TrimPrefix(guide.HTTPSOrigin(&url.URL{Scheme: "https", Host: site}), "https://")
}

// Work describes what the studio opens in its guide window.
type Work struct {
	Kind   string
	Site   string
	Name   string
	Recipe *guide.Recipe
	Values guide.Values

	failures      []workFailure
	base          *recipeBase
	baseNotice    *baseView
	recipeDigest  string
	guideHasDraft bool
}

// Window represents one site's session in the studio.
type Window interface {
	LoadOpening() bool
	Run(string, []byte, func([]byte, bool))
	Reload(*guide.Recipe, guide.Values)
	PanelChanged()
	DocumentRevision() uint64
	Address() string
	Closed() bool
	Close()
}

// Opener opens a work window. closed runs once, after the window closes.
type Opener func(work Work, closed func()) Window

type workView struct {
	Kind           string        `json:"kind"`
	Site           string        `json:"site"`
	Document       uint64        `json:"document"`
	Failures       []workFailure `json:"failures"`
	Runs           bool          `json:"runs"`
	FileChange     *fileChange   `json:"fileChange,omitempty"`
	OpenElsewhere  *siteOwner    `json:"openElsewhere,omitempty"`
	Base           *baseView     `json:"base,omitempty"`
	Handoff        string        `json:"handoff,omitempty"`
	HandoffDiffers bool          `json:"handoffDiffers,omitempty"`
	pageView
	*outline
}

type fileChange struct {
	Applied  bool          `json:"applied,omitempty"`
	Gone     bool          `json:"gone,omitempty"`
	Failures []workFailure `json:"failures,omitempty"`
}

type recipeBase struct {
	Version *int   `json:"version"`
	Digest  string `json:"digest"`
}

type baseView struct {
	Started  *int `json:"started"`
	Checkout *int `json:"checkout"`
	Same     bool `json:"same"`
	Gone     bool `json:"gone,omitempty"`
}

func recipeHandoffParts(site, name string) []string {
	return []string{".studio", "handoff", site, name}
}

func recipeHandoffPath(site, name string) string {
	return filepath.Join(append(recipeHandoffParts(site, name), "recipe.json")...)
}

type outline struct {
	Name          string   `json:"name"`
	Title         string   `json:"title,omitempty"`
	Service       string   `json:"service,omitempty"`
	Version       int      `json:"version,omitempty"`
	Interruptions []string `json:"interruptions,omitempty"`
	Steps         []string `json:"steps"`
	recipeSteps   []*guide.Step
	recipeStates  []*guide.State
}

type workFailure struct {
	Owner string `json:"owner"`
	Place string `json:"place"`
	Text  string `json:"text"`
	Step  int    `json:"step,omitempty"`
}

type workWindow struct {
	pageWatchState
	recipe         *guide.Recipe
	view           workView
	window         Window
	ready          chan struct{}
	closeRequested bool // protected by workWindows.mu
	stopWatch      context.CancelFunc
	watchDone      chan struct{}
	siteLock       *os.File
	writing        bool
	base           *recipeBase
	recipeDigest   string
	guideHasDraft  bool
}

type workWindows struct {
	mu           sync.Mutex
	open         Opener
	active       *workWindow
	after        func(time.Duration) <-chan time.Time
	clone, store string
}

// Called with mu held. A nil window reserves the site while open is running.
func (w *workWindows) current() *workWindow {
	if w.active != nil && w.active.window != nil && w.active.window.Closed() {
		w.clearCurrent()
	}
	return w.active
}

// The caller holds mu.
func (w *workWindows) clearCurrent() {
	if w.active.stopWatch != nil {
		w.active.stopWatch()
	}
	if !w.active.writing {
		w.active.releaseSite()
	}
	w.active = nil
}

// AppKit takes mu for Window-menu validation. Never hold it while waiting
// for another process's store lock, doing file I/O, or calling Reload.
func (w *workWindows) explored() *workWindow {
	w.mu.Lock()
	defer w.mu.Unlock()
	current := w.current()
	if current == nil || current.window == nil || current.closeRequested || current.view.Kind != "site" {
		return nil
	}
	return current
}

func (w *workWindows) show(work Work, outline *outline, watch func(<-chan struct{}, *workWindow)) error {
	current := &workWindow{
		recipe:        work.Recipe,
		base:          work.base,
		recipeDigest:  work.recipeDigest,
		guideHasDraft: work.guideHasDraft,
		view: workView{
			Kind: work.Kind, Site: work.Site, Failures: work.failures, Runs: work.Recipe != nil && len(work.Recipe.Steps) != 0, outline: outline,
		},
		ready: make(chan struct{}),
	}
	current.view.Base = work.baseNotice
	current.setPageValues(work.Values)
	if work.Site != "" && work.Name != "" {
		current.view.Handoff = recipeHandoffPath(work.Site, work.Name)
	}
	w.mu.Lock()
	if w.current() != nil {
		w.mu.Unlock()
		return errWorkOpen
	}
	var watchContext context.Context
	if watch != nil {
		watchContext, current.stopWatch = context.WithCancel(context.Background())
		current.watchDone = make(chan struct{})
	}
	w.active = current
	w.mu.Unlock()

	siteLock, owner, err := w.lockSite(work.Site, false)
	w.mu.Lock()
	if err != nil {
		w.clearCurrent()
		close(current.ready)
		w.mu.Unlock()
		return err
	}
	current.siteLock, current.view.OpenElsewhere = siteLock, owner
	w.mu.Unlock()

	window := w.open(work, func() {
		w.mu.Lock()
		defer w.mu.Unlock()
		// Keep the reservation until the opener returns. If native teardown
		// ran first, the returned window already reports Closed().
		if w.active == current && current.window != nil {
			w.clearCurrent()
		}
	})
	w.mu.Lock()
	current.window = window
	closeOnOpen := current.closeRequested
	if window.Closed() {
		w.clearCurrent()
	}
	close(current.ready)
	w.mu.Unlock()
	if watch != nil {
		go func() {
			defer close(current.watchDone)
			watch(watchContext.Done(), current)
		}()
	}
	if closeOnOpen && !window.Closed() {
		window.Close()
	}
	return nil
}

func (w *workWindows) describe(json.RawMessage) (any, error) {
	for {
		w.mu.Lock()
		current := w.current()
		if current == nil {
			w.mu.Unlock()
			return nil, nil
		}
		if current.window != nil {
			view := current.snapshot()
			w.mu.Unlock()
			return view, nil
		}
		w.mu.Unlock()
		<-current.ready
	}
}

// Called with workWindows.mu held, after the opener has published the window.
func (w *workWindow) snapshot() workView {
	view := w.view
	view.Document = w.window.DocumentRevision()
	view.pageView = w.pageAt(w.window.Address(), view.Document)
	return view
}

// The first close request takes the window if published. Otherwise the
// opener owns the close. Neither depends on how long a caller waits.
func (w *workWindows) currentSite(requestClose bool) (site *workWindow, toClose Window) {
	w.mu.Lock()
	defer w.mu.Unlock()
	current := w.current()
	if requestClose && current != nil && !current.closeRequested {
		current.closeRequested = true
		if current.stopWatch != nil {
			current.stopWatch()
		}
		return current, current.window
	}
	return current, nil
}

func (w *workWindows) backToHome(pressed bool) bool {
	current, toClose := w.currentSite(pressed)
	if pressed && current != nil {
		// AppKit must remain free to present and dismiss the guide.
		go w.closeWindow(current, toClose)
	}
	return current != nil
}

func (w *workWindows) closeSite(json.RawMessage) (any, error) {
	current, toClose := w.currentSite(true)
	if current == nil {
		return nil, nil
	}
	return nil, w.closeWindow(current, toClose)
}

func (w *workWindows) closeWindow(current *workWindow, toClose Window) error {
	deadline := w.after(10 * time.Second)
	if toClose != nil && !toClose.Closed() {
		toClose.Close()
	}
	select {
	case <-current.ready:
	case <-deadline:
		return errCloseTimeout
	}
	if current.window == nil {
		return nil
	}
	// Native teardown sets Closed before it schedules the Go callback.
	// Observe that flag even when the callback has not yet run.
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	for !current.window.Closed() {
		select {
		case <-tick.C:
		case <-deadline:
			if !current.window.Closed() {
				return errCloseTimeout
			}
		}
	}
	if current.watchDone != nil {
		select {
		case <-current.watchDone:
		case <-deadline:
			return errCloseTimeout
		}
	}
	w.mu.Lock()
	w.current()
	w.mu.Unlock()
	return nil
}

func testValues() guide.Values {
	today := time.Now()
	return guide.Values{
		TokenName: "guide-studio test " + today.Format(time.DateOnly), ExpiryDays: 7, Today: today,
		Contents: guide.AccessRead, Issues: guide.AccessRead, PullRequests: guide.AccessRead,
	}
}
