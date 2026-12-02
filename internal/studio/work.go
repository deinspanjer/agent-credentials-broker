package studio

import (
	"encoding/json"
	"sync"
	"time"

	"github.com/deinspanjer/agent-credentials-broker/app"
	"github.com/deinspanjer/agent-credentials-broker/internal/guide"
)

const (
	errWorkOpen = app.Error("A work window is open. Close it before you open another.")
	errNoWork   = app.Error("No work window is open.")
)

// Work describes what the studio opens in its guide window.
type Work struct {
	Kind   string
	Site   string
	Name   string
	Recipe *guide.Recipe
	Values guide.Values
}

// Window reports the address of the page it shows.
type Window interface{ Address() string }

// Opener opens a work window. closed runs once, after the window closes.
type Opener func(work Work, closed func()) Window

type workView struct {
	Kind    string `json:"kind"`
	Site    string `json:"site"`
	Address string `json:"address"`
	*outline
}

type workWindow struct {
	view   workView
	window Window
	ready  chan struct{}
}

type workWindows struct {
	mu     sync.Mutex
	open   Opener
	active *workWindow
}

func (w *workWindows) show(work Work, outline *outline) error {
	current := &workWindow{
		view:  workView{Kind: work.Kind, Site: work.Site, outline: outline},
		ready: make(chan struct{}),
	}
	w.mu.Lock()
	if w.active != nil {
		w.mu.Unlock()
		return errWorkOpen
	}
	w.active = current
	w.mu.Unlock()

	current.window = w.open(work, func() {
		w.mu.Lock()
		defer w.mu.Unlock()
		if w.active == current {
			w.active = nil
		}
	})
	close(current.ready)
	return nil
}

func (w *workWindows) describe(json.RawMessage) (any, error) {
	w.mu.Lock()
	current := w.active
	w.mu.Unlock()
	if current == nil {
		return nil, errNoWork
	}

	// The panel may ask before the opener returns the window. Wait for
	// that window so an early address notification is not lost.
	<-current.ready
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.active != current {
		return nil, errNoWork
	}
	view := current.view
	view.Address = current.window.Address()
	return view, nil
}

func testValues() guide.Values {
	today := time.Now()
	return guide.Values{
		TokenName: "guide-studio test " + today.Format(time.DateOnly), ExpiryDays: 7, Today: today,
		Contents: guide.AccessRead, Issues: guide.AccessRead, PullRequests: guide.AccessRead,
	}
}
