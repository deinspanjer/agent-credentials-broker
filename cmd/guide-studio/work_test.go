//go:build studio

package main

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/deinspanjer/agent-credentials-broker/app"
	"github.com/deinspanjer/agent-credentials-broker/app/webkit"
	"github.com/deinspanjer/agent-credentials-broker/internal/guide"
	"github.com/deinspanjer/agent-credentials-broker/internal/studio"
)

type workWindow struct {
	address string
	closed  bool
}

func (w *workWindow) Address() string                                 { return w.address }
func (w *workWindow) LoadOpening() bool                               { return !w.closed }
func (w *workWindow) Close()                                          { w.closed = true }
func (w *workWindow) Closed() bool                                    { return w.closed }
func (w *workWindow) DocumentRevision() uint64                        { return 1 }
func (w *workWindow) Run(_ string, _ []byte, done func([]byte, bool)) { done(nil, false) }
func (w *workWindow) Reload(*guide.Recipe, guide.Values)              {}
func (w *workWindow) PanelChanged()                                   {}

func TestTheStudioOpensTheConfigurationAppsGuide(t *testing.T) {
	dir, store := t.TempDir(), filepath.Join(t.TempDir(), "store")
	writeModule(t, dir, "github.com/deinspanjer/agent-credentials-broker")
	var window *workWindow
	var description webkit.StudioGuide
	controls, err := studioControls(dir, store, false, func(g webkit.StudioGuide) studio.Window {
		window = &workWindow{}
		description = g
		return window
	})
	if err != nil {
		t.Fatal(err)
	}
	home := app.NewRouter(controls.Actions)
	home.Handle([]byte(`{"action":"studio.explore","body":{"address":"https://example.com/settings"}}`))
	started := home.Handle([]byte(`{"action":"studio.draft.start","body":{"name":"example-token"}}`))
	if !bytes.HasPrefix(started, []byte(`{"result":`)) {
		t.Fatalf("starting the draft: %s", started)
	}
	home.Handle([]byte(`{"action":"studio.work.close"}`))
	open := []byte(`{"action":"studio.draft.open","body":{"site":"example.com","name":"example-token"}}`)
	if got := string(home.Handle(open)); got != `{"result":null}` {
		t.Fatalf("opening the draft: %s", got)
	}
	wantRecipe := &guide.Recipe{Name: "example-token", Title: "example-token", Origin: "https://example.com"}
	if !reflect.DeepEqual(description.Recipe, wantRecipe) || description.Values.ExpiryDays != 7 {
		t.Fatalf("the window got recipe %+v and values %+v", description.Recipe, description.Values)
	}
	host := guide.NewHost(description.Recipe, description.Values)
	host.NoRelay()
	if got := host.OpenAddress(); got != "https://example.com/" {
		t.Fatalf("the draft opens at %q, want its site root", got)
	}
	if !slices.Equal(description.Scripts, []string{guide.PageScript()}) || !slices.Equal(description.StartScripts, []string{studio.StartScript()}) {
		t.Fatal("the work window must run the guide page script and add the studio listeners at document start")
	}
	if got := home.Handle([]byte(`{"action":"studio.state"}`)); !bytes.Contains(got, []byte(dir)) {
		t.Fatalf("state: %s", got)
	}
	message := []byte(`{"action":"studio.work"}`)
	for _, address := range []string{"", "https://example.com/", "https://example.com/settings"} {
		window.address = address
		var reply struct {
			Result struct {
				Kind, Site, Name string
				Document         uint64
				Steps            []string
			}
			Error string
		}
		body := home.Handle(message)
		if err := json.Unmarshal(body, &reply); err != nil || reply.Error != "" {
			t.Fatalf("the panel did not answer: %s (%v)", body, err)
		}
		work := reply.Result
		if work.Kind != "draft" || work.Site != "example.com" || work.Name != "example-token" ||
			work.Document != 1 || work.Steps == nil || len(work.Steps) != 0 {
			t.Fatalf("panel answer for address %q: %s", address, body)
		}
	}
	if got := string(home.Handle([]byte(`{"action":"studio.work.close"}`))); got != `{"result":null}` || !window.Closed() {
		t.Fatalf("close: %s", got)
	}
	token, ok := guide.Hold("fixture_abcdefghijklmnopqrst", "fixture_")
	if !ok {
		t.Fatal("invalid fixture token")
	}
	description.OnClose(guide.Outcome{Token: token})
	if token.Use(func([]byte) error { return nil }) == nil {
		t.Fatal("the studio kept the outcome's token after close")
	}
	if got := string(home.Handle(message)); got != `{"result":null}` {
		t.Fatalf("after close: %s", got)
	}
	if got := string(home.Handle(open)); got != `{"result":null}` {
		t.Fatalf("reopening the draft: %s", got)
	}
}
