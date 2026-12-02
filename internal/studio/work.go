package studio

import (
	"encoding/json"
	"sync"
	"time"

	"github.com/deinspanjer/agent-credentials-broker/app"
	"github.com/deinspanjer/agent-credentials-broker/internal/guide"
)

const (
	errWorkOpen     = app.Error("A site is open. Go back to Home before you open another.")
	errCloseTimeout = app.Error("The page did not close.")
)

// Work describes what the studio opens in its guide window.
type Work struct {
	Kind   string
	Site   string
	Name   string
	Recipe *guide.Recipe
	Values guide.Values
}

// Window represents one site's session in the studio.
type Window interface {
	Address() string
	Closed() bool
	Close()
}

// Opener opens a work window. closed runs once, after the window closes.
type Opener func(work Work, closed func()) Window

type workView struct {
	Kind    string `json:"kind"`
	Site    string `json:"site"`
	Address string `json:"address"`
	*outline
}

type workWindow struct {
	view      workView
	window    Window
	ready     chan struct{}
	closeOnce sync.Once
}

type workWindows struct {
	mu     sync.Mutex
	open   Opener
	active *workWindow
	after  func(time.Duration) <-chan time.Time
}

// Called with mu held. A nil window reserves the site while open is running.
func (w *workWindows) current() *workWindow {
	if w.active != nil && w.active.window != nil && w.active.window.Closed() {
		w.active = nil
	}
	return w.active
}

func (w *workWindows) show(work Work, outline *outline) error {
	current := &workWindow{
		view:  workView{Kind: work.Kind, Site: work.Site, outline: outline},
		ready: make(chan struct{}),
	}
	w.mu.Lock()
	if w.current() != nil {
		w.mu.Unlock()
		return errWorkOpen
	}
	w.active = current
	w.mu.Unlock()

	window := w.open(work, func() {
		w.mu.Lock()
		defer w.mu.Unlock()
		// Keep the reservation until the opener returns. If native teardown
		// ran first, the returned window already reports Closed().
		if w.active == current && current.window != nil {
			w.active = nil
		}
	})
	w.mu.Lock()
	current.window = window
	close(current.ready)
	w.mu.Unlock()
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
			view := current.view
			view.Address = current.window.Address()
			w.mu.Unlock()
			return view, nil
		}
		w.mu.Unlock()
		<-current.ready
	}
}

func (w *workWindows) currentSite() *workWindow {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.current()
}

func (w *workWindows) backToHome(pressed bool) bool {
	current := w.currentSite()
	if pressed && current != nil {
		// AppKit must remain free to present and dismiss the guide.
		go w.closeWindow(current)
	}
	return current != nil
}

func (w *workWindows) closeSite(json.RawMessage) (any, error) {
	current := w.currentSite()
	if current == nil {
		return nil, nil
	}
	return nil, w.closeWindow(current)
}

func (w *workWindows) closeWindow(current *workWindow) error {
	deadline := w.after(10 * time.Second)
	select {
	case <-current.ready:
	case <-deadline:
		return errCloseTimeout
	}
	if current.window.Closed() {
		return nil
	}
	current.closeOnce.Do(current.window.Close)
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
	return nil
}

func testValues() guide.Values {
	today := time.Now()
	return guide.Values{
		TokenName: "guide-studio test " + today.Format(time.DateOnly), ExpiryDays: 7, Today: today,
		Contents: guide.AccessRead, Issues: guide.AccessRead, PullRequests: guide.AccessRead,
	}
}
