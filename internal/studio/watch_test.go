//go:build studio

package studio

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/deinspanjer/agent-credentials-broker/app"
	"github.com/deinspanjer/agent-credentials-broker/internal/guide"
)

type watchWindow struct {
	fakeWindow
	reloads []string
	changes int
}

func (w *watchWindow) Reload(r *guide.Recipe, v guide.Values) {
	w.fakeWindow.Reload(r, v)
	w.reloads = append(w.reloads, r.Steps[0].Label)
}

func (w *watchWindow) PanelChanged() { w.changes++ }

type watchFixture struct {
	t       *testing.T
	path    string
	data    string
	router  *app.Router
	window  *watchWindow
	waiting chan chan time.Time
	tick    chan time.Time
}

type watchedWork struct {
	workReply
	FileChange *fileChange
}

func newWatchFixture(t *testing.T) *watchFixture {
	t.Helper()
	clone, store := makeClone(t), filepath.Join(t.TempDir(), "store")
	t.Setenv("GUIDE_STUDIO_STATE", store)
	f := &watchFixture{t: t, path: filepath.Join(clone, "guides", "test-form.json"), data: guideFixture(t),
		waiting: make(chan chan time.Time, 1), window: &watchWindow{}}
	writeFixture(t, f.path, f.data)
	controls, err := NewControls(clone, store, false, func(delay time.Duration) <-chan time.Time {
		if delay != 500*time.Millisecond {
			return time.After(delay)
		}
		tick := make(chan time.Time, 1)
		f.waiting <- tick
		return tick
	}, func(Work, func()) Window { return f.window })
	if err != nil {
		t.Fatal(err)
	}
	f.router = app.NewRouter(controls.Actions)
	t.Cleanup(func() { callStudio(t, f.router, "studio.work.close", nil) })
	openTestGuide(t, f.router)
	f.tick = f.waitForPoll()
	return f
}

func (f *watchFixture) waitForPoll() chan time.Time {
	f.t.Helper()
	select {
	case tick := <-f.waiting:
		return tick
	case <-time.After(3 * time.Second):
		f.t.Fatal("the open guide is not waiting on the file poll")
		return nil
	}
}

func (f *watchFixture) poll() {
	f.tick <- time.Now()
	f.tick = f.waitForPoll()
}

func (f *watchFixture) recipe(label string) string {
	return strings.Replace(f.data, `"label":"Name and expiry"`, `"label":"`+label+`"`, 1)
}

func TestASavedGuideIsApplied(t *testing.T) {
	f := newWatchFixture(t)
	writeFixture(t, f.path+".tmp", f.recipe("Save by rename"))
	if err := os.Rename(f.path+".tmp", f.path); err != nil {
		t.Fatal(err)
	}
	f.poll()
	if got := strings.Join(f.window.reloads, "|"); got != "Save by rename" || f.window.changes != 1 {
		t.Fatalf("after rename: reloads %q, notices %d", got, f.window.changes)
	}
	writeFixture(t, f.path, f.recipe("Save in place"))
	f.poll()
	f.poll()
	if got := strings.Join(f.window.reloads, "|"); got != "Save by rename|Save in place" || f.window.changes != 2 {
		t.Fatalf("after save and unchanged poll: reloads %q, notices %d", got, f.window.changes)
	}
	view := result[watchedWork](t, callStudio(t, f.router, "studio.work", nil))
	if view.FileChange == nil || !view.FileChange.Applied || view.Steps[0] != "Save in place" {
		t.Fatalf("panel did not follow the renamed step: %+v", view)
	}
}

func TestABrokenSaveKeepsTheGuide(t *testing.T) {
	f := newWatchFixture(t)
	for _, input := range []struct{ data, want string }{
		{"{", "the recipe is not one JSON object"},
		{strings.Replace(f.data, `"name":"test-form"`, `"name":"another-guide"`, 1), "The file names another guide or site."},
		{strings.Replace(f.data, "https://guide.test", "https://other.test", 2), "The file names another guide or site."},
	} {
		writeFixture(t, f.path, input.data)
		f.poll()
		view := result[watchedWork](t, callStudio(t, f.router, "studio.work", nil))
		if len(f.window.reloads) != 0 || view.Steps[0] != "Name and expiry" ||
			view.FileChange == nil || len(view.FileChange.Failures) != 1 || view.FileChange.Failures[0].Text != input.want {
			t.Fatalf("a refused save: reloads %v, notice %+v, outline %+v", f.window.reloads, view.FileChange, view.Steps)
		}
	}
	writeFixture(t, f.path, f.recipe("Repaired"))
	f.poll()
	if got := strings.Join(f.window.reloads, "|"); got != "Repaired" || f.window.changes != 4 {
		t.Fatalf("repair: reloads %q, notices %d", got, f.window.changes)
	}
}

func TestARemovedGuideFileKeepsTheGuide(t *testing.T) {
	f := newWatchFixture(t)
	if err := os.Remove(f.path); err != nil {
		t.Fatal(err)
	}
	f.poll()
	f.poll()
	view := result[watchedWork](t, callStudio(t, f.router, "studio.work", nil))
	if len(f.window.reloads) != 0 || f.window.changes != 1 || view.Steps[0] != "Name and expiry" ||
		view.FileChange == nil || !view.FileChange.Gone {
		t.Fatalf("removed file: reloads %v, %d notices, last notice %+v, outline %+v", f.window.reloads, f.window.changes, view.FileChange, view.Steps)
	}
}

func TestTheWatchEndsWithTheWork(t *testing.T) {
	clone, store := makeClone(t), filepath.Join(t.TempDir(), "store")
	t.Setenv("GUIDE_STUDIO_STATE", store)
	path := filepath.Join(clone, "guides", "test-form.json")
	data := guideFixture(t)
	writeFixture(t, path, data)
	window := &watchWindow{}
	waiting, tick := make(chan struct{}, 1), make(chan time.Time, 1)
	s := library{clone: clone, store: store, tools: &pageTools{}, windows: &workWindows{
		open: func(Work, func()) Window { return window },
		after: func(delay time.Duration) <-chan time.Time {
			if delay == 500*time.Millisecond {
				waiting <- struct{}{}
				return tick
			}
			return time.After(delay)
		},
	}}
	if _, err := s.openGuide([]byte(`{"name":"test-form"}`)); err != nil {
		t.Fatal(err)
	}
	select {
	case <-waiting:
	case <-time.After(3 * time.Second):
		t.Fatal("the file poll did not start")
	}
	current, _ := s.windows.currentSite(false)
	if _, err := s.windows.closeSite(nil); err != nil {
		t.Fatal(err)
	}
	select {
	case <-current.watchDone:
	default:
		t.Fatal("the file poll survived closing the work")
	}
	writeFixture(t, path, strings.Replace(data, "Name and expiry", "Saved after close", 1))
	tick <- time.Now()
	if len(window.reloads) != 0 || window.changes != 0 {
		t.Fatalf("closed work received reloads %v or %d notices", window.reloads, window.changes)
	}
}

func TestABusyCaptureDoesNotHoldTheWatchOpen(t *testing.T) {
	f := newWatchFixture(t)
	f.window.address = "https://guide.test/settings"
	f.window.revision.Store(1)
	started := make(chan func([]byte, bool), 1)
	f.window.run = func(_ []byte, done func([]byte, bool)) { started <- done }

	captured := make(chan studioReply, 1)
	go func() { captured <- callStudio(t, f.router, "studio.page.capture", nil) }()
	select {
	case finish := <-started:
		defer func() {
			finish(nil, false)
			assertRefusal(t, <-captured, string(errPageChanged))
		}()
	case <-time.After(3 * time.Second):
		t.Fatal("capture did not call the page")
	}

	writeFixture(t, f.path, f.recipe("Save during capture"))
	f.poll() // The watch must get back to its cancellable wait.
	assertOpened(t, callStudio(t, f.router, "studio.work.close", nil))
	if len(f.window.reloads) != 0 || f.window.changes != 0 {
		t.Fatalf("the pending save reached the closed window: reloads %v, notices %d", f.window.reloads, f.window.changes)
	}
}
