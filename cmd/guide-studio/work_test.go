//go:build studio

package main

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/deinspanjer/agent-credentials-broker/app"
	"github.com/deinspanjer/agent-credentials-broker/app/webkit"
	"github.com/deinspanjer/agent-credentials-broker/internal/guide"
	"github.com/deinspanjer/agent-credentials-broker/internal/studio"
)

type workWindow struct{ address string }

func (w *workWindow) Address() string { return w.address }

func TestTheWorkWindowIsTheConfigurationAppsGuideWindow(t *testing.T) {
	dir, store := t.TempDir(), filepath.Join(t.TempDir(), "store")
	writeModule(t, dir, "github.com/deinspanjer/agent-credentials-broker")
	ui, err := fs.Sub(files, "ui")
	if err != nil {
		t.Fatal(err)
	}
	window := &workWindow{}
	var description webkit.Guide
	var panel webkit.Panel
	handlers, err := studioHandlers(dir, store, false, ui, func(g webkit.Guide, p webkit.Panel) studio.Window {
		description, panel = g, p
		return window
	})
	if err != nil {
		t.Fatal(err)
	}
	home := app.NewRouter(handlers)
	started := home.Handle([]byte(`{"action":"studio.draft.start","body":{"address":"https://example.com/settings","name":"example-token"}}`))
	if !bytes.HasPrefix(started, []byte(`{"result":`)) {
		t.Fatalf("starting the draft: %s", started)
	}
	open := []byte(`{"action":"studio.draft.open","body":{"site":"example.com","name":"example-token"}}`)
	if got := string(home.Handle(open)); got != `{"result":null}` {
		t.Fatalf("opening the draft: %s", got)
	}
	wantRecipe := &guide.Recipe{Name: "example-token", Title: "example-token", Origin: "https://example.com", Open: "https://example.com/"}
	if !reflect.DeepEqual(description.Recipe, wantRecipe) || !reflect.DeepEqual(description.Values, guide.Values{}) {
		t.Fatalf("the window got recipe %+v and values %+v", description.Recipe, description.Values)
	}
	if !description.NoRelay || !slices.Equal(description.Scripts, []string{guide.PageScript()}) || len(description.StartScripts) != 0 {
		t.Fatal("the work window must run only the configuration app's page script, with NoRelay")
	}
	wantHTML, err := files.ReadFile("ui/panel.html")
	if err != nil {
		t.Fatal(err)
	}
	if panel.Page != "panel.html" {
		t.Fatalf("the panel opens %q", panel.Page)
	}
	if got, err := fs.ReadFile(panel.Files, panel.Page); err != nil || !bytes.Equal(got, wantHTML) {
		t.Fatalf("the panel does not serve the embedded page: %v", err)
	}
	message := []byte(`{"action":"studio.work"}`)
	for _, address := range []string{"", "https://example.com/", "https://example.com/settings"} {
		window.address = address
		var reply struct {
			Result struct {
				Kind, Site, Name, Address string
				Steps                     []string
			}
			Error string
		}
		body := panel.Handle(message)
		if err := json.Unmarshal(body, &reply); err != nil || reply.Error != "" {
			t.Fatalf("the panel did not answer: %s (%v)", body, err)
		}
		work := reply.Result
		if work.Kind != "draft" || work.Site != "example.com" || work.Name != "example-token" ||
			work.Address != address || work.Steps == nil || len(work.Steps) != 0 {
			t.Fatalf("panel answer for address %q: %s", address, body)
		}
	}
	description.OnClose(guide.Outcome{})
	if got := string(panel.Handle(message)); got != `{"error":"No work window is open."}` {
		t.Fatalf("the closed panel replied %s", got)
	}
	if got := string(home.Handle(open)); got != `{"result":null}` {
		t.Fatalf("reopening the draft: %s", got)
	}
}
