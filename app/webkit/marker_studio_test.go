//go:build studio

package webkit_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/deinspanjer/agent-credentials-broker/app/webkit"
)

func TestPointingAMarkerShowsTheExpectedStep(t *testing.T) {
	testPointingAMarker(t, "/wizard/1", "wizard", "Choose a name", "Choose the name",
		"the field named “token_name”", false)
}

func TestPointingAMarkerBringsBackAStepPassedOver(t *testing.T) {
	testPointingAMarker(t, "/tokens/new", "form", "Name and expiry", "Name and expiration",
		"the form that posts to “/settings/tokens”", true)
}

func testPointingAMarker(t *testing.T, path, fixture, previous, broken, locator string, passedOver bool) {
	t.Helper()
	window, send, takeIn, recipe := pageReportDraft(t, path, fixture, time.After)
	if passedOver {
		recipe = formBeforeFilling(recipe)
	}
	takeIn(strings.Replace(recipe, fmt.Sprintf(`"text": %q`, previous), fmt.Sprintf(`"text": %q`, broken), 1))
	if reply := send(`{"action":"studio.play.start"}`); !strings.Contains(string(reply), `"play":`) {
		t.Fatalf("could not start play: %s", reply)
	}
	type marker struct {
		Step  int
		Point string
		Found *int
	}
	type work struct {
		Play struct {
			Expects    int
			Shown      bool
			PassedOver []marker
			Marker     *marker
		}
		Page struct{ Parts []struct{ Name string } }
	}
	read := func() work {
		t.Helper()
		var response struct{ Result work }
		if err := json.Unmarshal(send(`{"action":"studio.work"}`), &response); err != nil {
			t.Fatal(err)
		}
		return response.Result
	}
	var handle string
	offered := func() bool {
		play := read().Play
		brokenMarker := play.Marker
		if passedOver {
			brokenMarker = nil
			for _, skipped := range play.PassedOver {
				if skipped.Step == 1 {
					brokenMarker = &skipped
					break
				}
			}
			if play.Expects != 2 || !play.Shown {
				return false
			}
		} else if play.Expects != 1 || play.Shown {
			return false
		}
		if brokenMarker == nil || brokenMarker.Found == nil || *brokenMarker.Found != 0 {
			return false
		}
		handle = brokenMarker.Point
		return handle != ""
	}
	webkit.WaitFor(t, "pointing offered for the broken marker", offered)
	if passedOver {
		before := window.DocumentRevision()
		webkit.EvalPage(window, `location.hash = 'details'; return 1`)
		webkit.WaitFor(t, "the same page to activate with a fragment", func() bool {
			return strings.HasSuffix(window.Address(), "#details") &&
				window.DocumentRevision() != 0 && window.DocumentRevision() != before
		})
		webkit.WaitFor(t, "the passed-over marker to survive fragment navigation", offered)
	}
	address, revision := window.Address(), window.DocumentRevision()
	reply := send(fmt.Sprintf(`{"action":"studio.point.start","body":{"point":%q}}`, handle))
	if !strings.Contains(string(reply), fmt.Sprintf(`"name":%q`, previous)) {
		t.Fatalf("could not point at marker: %s", reply)
	}
	webkit.EvalPage(window, `document.querySelector('[name=token_name]').click(); return 1`)
	reply = send(`{"action":"studio.point.result"}`)
	if !strings.Contains(string(reply), `"locator":"`+locator+`"`) {
		t.Fatalf("unexpected locator: %s", reply)
	}
	webkit.WaitFor(t, "the play to show the expected first step and its parts", func() bool {
		got := read()
		if got.Play.Expects != 1 || !got.Play.Shown {
			return false
		}
		for _, part := range got.Page.Parts {
			if part.Name == "Name" {
				return true
			}
		}
		return false
	})
	if window.Address() != address || window.DocumentRevision() != revision {
		t.Fatal("repair navigated instead of applying to the open page")
	}
}
