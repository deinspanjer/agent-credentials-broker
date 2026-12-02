package webkit_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/deinspanjer/agent-credentials-broker/app"
	"github.com/deinspanjer/agent-credentials-broker/app/webkit"
	"github.com/deinspanjer/agent-credentials-broker/internal/guide"
)

func TestTheConfigurationAppsWindowInjectsOnlyThePageScript(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "testdata", "guide-pages", "form.json"))
	if err != nil {
		t.Fatal(err)
	}
	recipe, failures := guide.Parse(data)
	if failures != nil {
		t.Fatal(failures)
	}
	description := app.GuideWindow(recipe, guide.Values{TokenName: "agent-credentials-broker 2026-12-01", ExpiryDays: 90}, nil)
	if !slices.Equal(description.Scripts, []string{guide.PageScript()}) {
		t.Fatal("the configuration app passes more than the page script")
	}
	recorder := webkit.NewRecorder()
	window := webkit.OpenForTest(description, webkit.NewTestNetwork(t), recorder)
	t.Cleanup(window.Close)
	webkit.WaitFor(t, "reads of the page", func() bool { return len(recorder.CallBodies()) >= 2 })

	want := guide.CallBody([]string{guide.PageScript()})
	for _, body := range recorder.CallBodies() {
		if body != want {
			t.Fatal("a call ran a script other than the page script")
		}
	}
	if got := webkit.PageConfiguration(window); !strings.HasPrefix(got, "persistent=0 userScripts=0 views=2 ") {
		t.Fatalf("page view: %s", got)
	}
	// The page's own world sees neither the page script nor a handler.
	if got := webkit.EvalPage(window, `return [typeof window.webkit, typeof guidePage, typeof guideMatcher].join(",")`); got != "undefined,undefined,undefined" {
		t.Fatalf("the page world sees %s", got)
	}
}
