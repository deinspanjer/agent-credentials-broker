package guidestudio

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/deinspanjer/agent-credentials-broker/internal/guide"
)

// fakeWindow stands in for a guide window. It records each reload and
// answers each call of the pick script with answer.
type fakeWindow struct {
	mu       sync.Mutex
	address  string
	reloads  []*guide.Recipe
	calls    []map[string]any
	answer   func(input map[string]any) (string, bool)
	closed   bool
	onClosed func()
}

func (w *fakeWindow) Address() string { w.mu.Lock(); defer w.mu.Unlock(); return w.address }
func (w *fakeWindow) NextAction() int { return -1 }
func (w *fakeWindow) Close()          { w.mu.Lock(); w.closed = true; w.mu.Unlock() }

func (w *fakeWindow) Reload(r *guide.Recipe, _ guide.Values) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.reloads = append(w.reloads, r)
}

func (w *fakeWindow) Run(input []byte, done func([]byte, bool)) {
	var call map[string]any
	json.Unmarshal(input, &call)
	w.mu.Lock()
	w.calls = append(w.calls, call)
	answer := w.answer
	w.mu.Unlock()
	if answer == nil {
		done(nil, false)
		return
	}
	output, ok := answer(call)
	done([]byte(output), ok)
}

func (w *fakeWindow) lastReload() *guide.Recipe {
	w.mu.Lock()
	defer w.mu.Unlock()
	if len(w.reloads) == 0 {
		return nil
	}
	return w.reloads[len(w.reloads)-1]
}

// testStudio is a studio on a scratch clone whose opener hands out fake
// windows.
type testStudio struct {
	*Studio
	root    string
	mu      sync.Mutex
	windows []*fakeWindow
	opened  []*guide.Recipe
	address string
	answer  func(input map[string]any) (string, bool)
}

func newTestStudio(t *testing.T) *testStudio {
	t.Helper()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module "+module+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	ts := &testStudio{root: root, address: "https://guide.test/tokens/new"}
	ts.Studio = New(root, func(r *guide.Recipe, _ guide.Values, closed func()) Window {
		ts.mu.Lock()
		defer ts.mu.Unlock()
		w := &fakeWindow{address: ts.address, answer: ts.answer, onClosed: closed}
		ts.windows = append(ts.windows, w)
		ts.opened = append(ts.opened, r)
		return w
	})
	ts.every = 10 * time.Millisecond
	ts.wait = 2 * time.Second
	ts.now = func() time.Time { return time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC) }
	t.Cleanup(func() { ts.closeRecipe(nil) })
	return ts
}

func (ts *testStudio) window(t *testing.T) *fakeWindow {
	t.Helper()
	ts.mu.Lock()
	defer ts.mu.Unlock()
	if len(ts.windows) == 0 {
		t.Fatal("no window opened")
	}
	return ts.windows[len(ts.windows)-1]
}

func (ts *testStudio) do(t *testing.T, action string, body any) (any, error) {
	t.Helper()
	data, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	return ts.Handlers()[action](data)
}

func (ts *testStudio) must(t *testing.T, action string, body any) any {
	t.Helper()
	result, err := ts.do(t, action, body)
	if err != nil {
		t.Fatalf("%s: %v", action, err)
	}
	return result
}

// readTestRecipe returns a hand-made test recipe of add-token-guide.
func readTestRecipe(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "testdata", "guide-pages", name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// putRecipe writes a recipe into the scratch clone under name.
func (ts *testStudio) putRecipe(t *testing.T, name string, recipe *guide.Recipe) []byte {
	t.Helper()
	recipe.Name = name
	data, err := guide.Format(recipe)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(ts.root, "guides"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ts.root, "guides", name+".json"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	return data
}

func parse(t *testing.T, data []byte) *guide.Recipe {
	t.Helper()
	recipe, failures := guide.Parse(data)
	if failures != nil {
		t.Fatal(failures)
	}
	return recipe
}

func waitUntil(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}
