package guide

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"reflect"
	"strings"
	"testing"
	"time"
)

func testValues() Values {
	return Values{
		TokenName: "agent-credentials-broker 2026-12-01", ExpiryDays: 90,
		Today:    time.Date(2026, 12, 1, 0, 0, 0, 0, time.Local),
		Contents: AccessWrite, Issues: AccessWrite, PullRequests: AccessWrite,
		AllRepositories: true,
	}
}

func testHost(t *testing.T, name string) *Host {
	t.Helper()
	recipe, failures := Parse(readRecipe(t, name))
	if failures != nil {
		t.Fatal(failures)
	}
	return NewHost(recipe, testValues())
}

// reply answers the read call that h makes on a guide page.
func reply(t *testing.T, h *Host, address, output string) {
	t.Helper()
	h.Navigated(address)
	effect := h.Loaded()
	if effect.Call == nil {
		t.Fatal("no read on a guide page")
	}
	h.Result(effect.Call.Seq, []byte(output), true)
}

func TestOpenAddressEncodesValues(t *testing.T) {
	h := testHost(t, "form.json")
	want := "https://guide.test/tokens/new?name=agent-credentials-broker%202026-12-01&expires_in=90&contents=write&issues=write&pull_requests=write"
	if got := h.OpenAddress(); got != want {
		t.Fatalf("got %s", got)
	}
}

func TestAllowedOnlyOnTheRecipesOriginAndRoutes(t *testing.T) {
	h := testHost(t, "form.json")
	for address, want := range map[string]bool{
		"https://guide.test/tokens/new?x=1":       true,
		"https://guide.test/cases/two":            true,
		"https://guide.test/cases/two/more":       false,
		"https://guide.test/settings":             false,
		"http://guide.test/tokens/new":            false,
		"https://guide.test:8443/tokens/new":      false,
		"https://idp.test/tokens/new":             false,
		"https://user@guide.test/tokens/new":      false,
		"https://guide.test.evil.test/tokens/new": false,
	} {
		if got := h.Allowed(address); got != want {
			t.Errorf("%s: got %v", address, got)
		}
	}
}

const formRead = `{"page":"ok","lang":"en","states":[],"steps":{
 "name-expiry":{"named":true,"name":{"equal":true},"expiry":"90","expires":"2027-03-01"},
 "repository-access":{"access":""},
 "permissions":{"contents":"write","issues":"write","pull-requests":"write"},
 "generate":{"button":1}}}`

func TestCurrentStepIsTheFirstRecognizedStepNotDone(t *testing.T) {
	h := testHost(t, "form.json")
	reply(t, h, "https://guide.test/tokens/new", formRead)
	strip := h.Strip()
	if strip.Number != 2 || strip.Title != "Repository access" || strip.Button != ButtonFill {
		t.Fatalf("strip: %+v", strip)
	}
	var statuses []string
	for _, step := range h.Steps() {
		statuses = append(statuses, step.Status)
	}
	if got := strings.Join(statuses, " "); got != "done current done open open" {
		t.Fatalf("steps: %s", got)
	}
}

func TestAReplyOutsideTheRecipeIsDiscarded(t *testing.T) {
	for name, output := range map[string]string{
		"a reading of another step": strings.Replace(formRead, `"access":""`, `"access":"","contents":"write"`, 1),
		"a field's text":            strings.Replace(formRead, `"named":true`, `"named":"agent-credentials-broker"`, 1),
		"an unknown step":           strings.Replace(formRead, `"generate":{"button":1}`, `"other":{}`, 1),
		"an unknown key":            strings.Replace(formRead, `"lang":"en"`, `"lang":"en","text":"x"`, 1),
		"an option not listed":      strings.Replace(formRead, `"expiry":"90"`, `"expiry":"45"`, 1),
		"not JSON":                  formRead + "x",
		"a count that is text":      strings.Replace(formRead, `"button":1`, `"button":"one"`, 1),
	} {
		t.Run(name, func(t *testing.T) {
			h := testHost(t, "form.json")
			reply(t, h, "https://guide.test/tokens/new", output)
			strip := h.Strip()
			if strip.Status != textMismatch || strip.Button != "" {
				t.Fatalf("strip: %+v", strip)
			}
		})
	}
}

func TestAResultAfterANavigationIsDiscarded(t *testing.T) {
	h := testHost(t, "form.json")
	h.Navigated("https://guide.test/tokens/new")
	read := h.Loaded().Call
	h.Navigated("https://guide.test/tokens/new")
	if effect := h.Result(read.Seq, []byte(formRead), true); effect.Call != nil {
		t.Fatal("a stale result made a call")
	}
	if h.Strip().Status != textLoading {
		t.Fatalf("strip: %+v", h.Strip())
	}
}

func TestStripLabelFollowsTheRecipe(t *testing.T) {
	recipe, failures := Parse(edit(t, "form.json", func(doc map[string]any) {
		step(doc, 1)["label"] = "Which repositories"
	}))
	if failures != nil {
		t.Fatal(failures)
	}
	h := NewHost(recipe, testValues())
	reply(t, h, "https://guide.test/tokens/new", formRead)
	if got := h.Strip().Title; got != "Which repositories" {
		t.Fatalf("strip title %q", got)
	}
	if got := h.Steps()[1].Label; got != "Which repositories" {
		t.Fatalf("step list label %q", got)
	}
}

func TestTokenPrintsNoValue(t *testing.T) {
	value := "github_pat_" + strings.Repeat("A", 22) + "_" + strings.Repeat("b", 59)
	token, ok := Hold(value, "github_pat_")
	if !ok {
		t.Fatal("a token of the form was refused")
	}
	var out strings.Builder
	for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%q", "%x", "%X", "%d"} {
		fmt.Fprintf(&out, verb+"\n", token)
		fmt.Fprintf(&out, verb+"\n", *token)
	}
	fmt.Fprintln(&out, token, []*Token{token}, map[string]*Token{"t": token}, struct{ T *Token }{token}, struct{ T Token }{*token})
	slog.New(slog.NewTextHandler(&out, nil)).Info("held", "token", token)
	if strings.Contains(out.String(), "bbbb") || strings.Contains(out.String(), "62626262") {
		t.Fatalf("a format printed the value: %s", out.String())
	}
	if _, err := json.Marshal(token); err == nil {
		t.Fatal("json encoded a token")
	}
	if _, err := json.Marshal(struct{ T *Token }{token}); err == nil {
		t.Fatal("json encoded a struct with a token")
	}
	var used string
	token.Use(func(b []byte) error { used = string(b); return nil })
	if used != value {
		t.Fatal("Use did not pass the value")
	}
	token.Clear()
	if token.Use(func([]byte) error { return nil }) == nil {
		t.Fatal("a cleared token is still usable")
	}
}

func TestHoldAcceptsOnlyTheTokenForm(t *testing.T) {
	for _, value := range []string{"", "not a token", "github_pat_short", "ghp_" + strings.Repeat("a", 36),
		"github_pat_" + strings.Repeat("a", 30) + " ", "github_pat_" + strings.Repeat("a", 300)} {
		if _, ok := Hold(value, "github_pat_"); ok {
			t.Errorf("held %q", value)
		}
	}
}

const generateRead = `{"page":"ok","lang":"en","states":[],"steps":{
 "name-expiry":{"named":true,"name":{"equal":true},"expiry":"90","expires":"2027-03-01"},
 "repository-access":{"access":"all"},
 "permissions":{"contents":"write","issues":"write","pull-requests":"write"},
 "generate":{"button":1}}}`

func TestANextActionIsRelayedOncePerPress(t *testing.T) {
	h := testHost(t, "form.json")
	reply(t, h, "https://guide.test/tokens/new", generateRead)
	if got := h.Strip().Button; got != "Generate token" {
		t.Fatalf("button %q", got)
	}
	relay := h.Press().Call
	if relay == nil || !strings.Contains(string(relay.Input), `"call":"relay"`) {
		t.Fatal("no relay")
	}
	if again := h.Press(); again.Call != nil {
		t.Fatal("a second press while the relay is in flight made a call")
	}
	read := h.Result(relay.Seq, []byte(`{"ok":true}`), true).Call
	h.Result(read.Seq, []byte(generateRead), true)
	if strip := h.Strip(); strip.Button != "" || strip.Status != textRelayed {
		t.Fatalf("after the relay, before the page moved on: %+v", strip)
	}
	if again := h.Press(); again.Call != nil {
		t.Fatal("a press before the page moved on made a call")
	}
}

func TestAFailedRelayStopsTheStep(t *testing.T) {
	h := testHost(t, "form.json")
	reply(t, h, "https://guide.test/tokens/new", generateRead)
	relay := h.Press().Call
	read := h.Result(relay.Seq, []byte(`{"stopped":"disabled"}`), true).Call
	h.Result(read.Seq, []byte(generateRead), true)
	strip := h.Strip()
	if strip.Button != ButtonRetry || strip.ByHand != "Press Generate token on the page." {
		t.Fatalf("strip: %+v", strip)
	}
	// Retry starts from the page: no field is open, so the button is the
	// page's action again.
	read = h.Press().Call
	h.Result(read.Seq, []byte(generateRead), true)
	if got := h.Strip().Button; got != "Generate token" {
		t.Fatalf("after Retry: %q", got)
	}
}

func TestANoRelayHostRelaysNoClickAndReadsNoToken(t *testing.T) {
	h := testHost(t, "form.json")
	h.NoRelay()
	reply(t, h, "https://guide.test/tokens/new", generateRead)
	if got := h.NextAction(); got != 3 {
		t.Fatalf("next action of step %d", got)
	}
	if strip := h.Strip(); strip.Button != "" || strip.Status != "Press Generate token on the page. "+textNoRelay {
		t.Fatalf("strip: %+v", strip)
	}
	if effect := h.Press(); effect.Call != nil {
		t.Fatal("a press made a call")
	}
	reply(t, h, "https://guide.test/tokens/created", `{"page":"ok","lang":"en","states":[],"steps":{"use-token":{"shown":1}}}`)
	if strip := h.Strip(); strip.Button != "" || strip.Copied || strip.Status != textNoToken {
		t.Fatalf("token strip: %+v", strip)
	}
	if effect := h.Press(); effect.Call != nil {
		t.Fatal("a press on the token step made a call")
	}
}

func TestTheStudiosStripShowsTheGuidesTexts(t *testing.T) {
	for _, tc := range []struct {
		name, recipe, path, reading, button, studioStatus string
	}{
		{"form fill", "form.json", "/tokens/new", formRead, ButtonFill, ""},
		{"form submit", "form.json", "/tokens/new", generateRead, "Generate token", "Press Generate token on the page. The studio relays no click."},
		{"form token", "form.json", "/tokens/created", `{"page":"ok","lang":"en","states":[],"steps":{"use-token":{"shown":1}}}`, ButtonToken, textNoToken},
		{"form no step", "form.json", "/tokens/new", `{"page":"ok","lang":"en","states":[],"steps":{}}`, "", ""},
		{"wizard next", "wizard.json", "/wizard/1", `{"page":"ok","lang":"en","states":[],"steps":{"name":{"name":{"equal":true},"next":1}}}`, "Next", "Press Next on the page. The studio relays no click."},
		{"menus fill", "menus.json", "/cases/menus", `{"page":"ok","lang":"en","states":[],"steps":{"expiry":{"expires":"2026-12-02"}}}`, ButtonFill, ""},
		{"menus no step", "menus.json", "/cases/menus", `{"page":"ok","lang":"en","states":[],"steps":{}}`, "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app, studio := testHost(t, tc.recipe), testHost(t, tc.recipe)
			studio.NoRelay()
			for _, h := range []*Host{app, studio} {
				reply(t, h, "https://guide.test"+tc.path, tc.reading)
			}
			want := app.Strip()
			if want.Button != tc.button || want.Status == textMismatch {
				t.Fatalf("fixture did not reach the expected app strip: %+v", want)
			}
			if tc.studioStatus != "" {
				want.Status, want.Button, want.Copied = tc.studioStatus, "", false
			}
			if got := studio.Strip(); !reflect.DeepEqual(got, want) {
				t.Fatalf("studio strip %+v, want %+v", got, want)
			}
		})
	}
}

func TestARecipeWithoutStepsSaysSo(t *testing.T) {
	for _, tc := range []struct{ name, title, status string }{
		{"draft", "draft", "This guide has no steps yet."},
		{"", "guide.test", "No guide yet."},
	} {
		t.Run(tc.title, func(t *testing.T) {
			h := NewHost(&Recipe{Name: tc.name, Title: tc.title, Origin: "https://guide.test"}, testValues())
			h.NoRelay()
			for _, page := range []struct{ address, status string }{
				{"https://guide.test/settings", tc.status},
				{"https://idp.test/sign-in", "The guide runs nothing on this page. It continues when the page returns to guide.test."},
			} {
				h.Navigated(page.address)
				if h.Allowed(page.address) || h.Loaded().Call != nil || h.Tick().Call != nil || h.Press().Call != nil {
					t.Fatalf("a recipe without routes ran a script on %s", page.address)
				}
				want := Strip{Title: tc.title, Status: page.status}
				if got := h.Strip(); !reflect.DeepEqual(got, want) {
					t.Errorf("strip %+v, want %+v", got, want)
				}
			}
		})
	}
}

func TestReloadReadsTheSamePageWithTheNewRecipe(t *testing.T) {
	h := testHost(t, "form.json")
	reply(t, h, "https://guide.test/tokens/new", formRead)
	recipe, failures := Parse(edit(t, "form.json", func(doc map[string]any) {
		step(doc, 1)["label"] = "Which repositories"
	}))
	if failures != nil {
		t.Fatal(failures)
	}
	read := h.Reload(recipe, h.values).Call
	if read == nil || !strings.Contains(string(read.Input), `"call":"read"`) {
		t.Fatal("a reload did not read the page")
	}
	h.Result(read.Seq, []byte(formRead), true)
	if got := h.Strip().Title; got != "Which repositories" {
		t.Fatalf("strip title %q", got)
	}
}

func hostOf(t *testing.T, data []byte) *Host {
	t.Helper()
	recipe, failures := Parse(data)
	if failures != nil {
		t.Fatal(failures)
	}
	return NewHost(recipe, testValues())
}

// An action step, a next action without a Done condition, stays open while
// the page shows it, and offers its action.
func TestAnActionStepStaysOpenWhileThePageShowsIt(t *testing.T) {
	h := hostOf(t, edit(t, "form.json", func(doc map[string]any) {
		delete(step(doc, 3), "read")
		delete(step(doc, 3), "done")
	}))
	reply(t, h, "https://guide.test/tokens/new", strings.Replace(generateRead, `"generate":{"button":1}`, `"generate":{}`, 1))
	if strip := h.Strip(); strip.Number != 4 || strip.Button != "Generate token" {
		t.Fatalf("strip: %+v", strip)
	}
	if steps := h.Steps(); steps[3].Status != StatusCurrent {
		t.Fatalf("steps: %+v", steps)
	}
}

// A next action that comes after a fill, such as Update on a page that
// edits in place, is offered only once a fill set a field on the page,
// and no longer after the page loads again.
func TestANextActionAfterAFillWaitsForAFill(t *testing.T) {
	h := hostOf(t, edit(t, "form.json", func(doc map[string]any) {
		delete(step(doc, 3), "read")
		delete(step(doc, 3), "done")
		step(doc, 3)["next"].(map[string]any)["afterFill"] = true
	}))
	open := strings.Replace(formRead, `"generate":{"button":1}`, `"generate":{}`, 1)
	filled := strings.Replace(open, `"access":""`, `"access":"all"`, 1)
	reply(t, h, "https://guide.test/tokens/new", strings.Replace(filled, `"access":"all"`, `"access":"all"`, 1))
	if strip := h.Strip(); strip.Number != 4 || strip.Button != "" || strip.ByHand != "Press Generate token on the page." {
		t.Fatalf("before a fill: %+v", strip)
	}
	reply(t, h, "https://guide.test/tokens/new", open)
	read := h.Press().Call
	fill := h.Result(read.Seq, []byte(open), true).Call
	if fill == nil || !strings.Contains(string(fill.Input), `"call":"fill"`) {
		t.Fatal("no fill")
	}
	read = h.Result(fill.Seq, []byte(`{"ok":true}`), true).Call
	h.Result(read.Seq, []byte(filled), true)
	if strip := h.Strip(); strip.Number != 4 || strip.Button != "Generate token" {
		t.Fatalf("after the fill: %+v", strip)
	}
	reply(t, h, "https://guide.test/tokens/new", filled)
	if strip := h.Strip(); strip.Button != "" {
		t.Fatalf("after the page loaded again: %+v", strip)
	}
}

// What the page adds by itself is listed as added, never as a difference.
func TestThePagesOwnAdditionIsListedAsAdded(t *testing.T) {
	h := hostOf(t, edit(t, "form.json", func(doc map[string]any) {
		step(doc, 2)["read"].(map[string]any)["metadata"] = map[string]any{"kind": "count", "control": map[string]any{"label": "Metadata"}}
		step(doc, 2)["added"] = []any{map[string]any{"label": "Metadata: read, added by the page", "reading": "metadata"}}
	}))
	read := strings.Replace(formRead, `"pull-requests":"write"}`, `"pull-requests":"none","metadata":1}`, 1)
	read = strings.Replace(read, `"access":""`, `"access":"all"`, 1)
	reply(t, h, "https://guide.test/tokens/new", read)
	strip := h.Strip()
	if strip.Number != 3 {
		t.Fatalf("strip: %+v", strip)
	}
	want := []Item{{Label: "Contents", Value: "Read and write", Same: true}, {Label: "Issues", Value: "Read and write", Same: true},
		{Label: "Pull requests", Value: "Read and write"}, {Label: "Metadata: read, added by the page", Same: true, Added: true}}
	if fmt.Sprint(strip.Items) != fmt.Sprint(want) {
		t.Fatalf("items: %+v", strip.Items)
	}
	reply(t, h, "https://guide.test/tokens/new", strings.Replace(read, `"metadata":1`, `"metadata":0`, 1))
	if items := h.Strip().Items; len(items) != 3 {
		t.Fatalf("items without Metadata: %+v", items)
	}
}

// A date fill sends the date and the option that shows the date field.
func TestADateFillSendsTheDateAndItsOption(t *testing.T) {
	h := hostOf(t, edit(t, "form.json", func(doc map[string]any) {
		s := step(doc, 0)
		s["read"].(map[string]any)["expires"] = map[string]any{"kind": "date", "control": map[string]any{"css": "#expires-on"}}
		s["fill"] = []any{map[string]any{"field": "expiry", "label": "Expiry", "control": map[string]any{"css": "#expiry"},
			"set": "date", "app": "expiryDate", "option": "Custom", "reading": "expires"}}
		s["preset"] = []any{}
		s["done"] = []any{map[string]any{"reading": "expires", "op": "equals", "app": "expiryDate"}}
	}))
	read := strings.Replace(formRead, `"expires":"2027-03-01"`, `"expires":"2026-12-02"`, 1)
	reply(t, h, "https://guide.test/tokens/new", read)
	if strip := h.Strip(); strip.Number != 1 || strip.Button != ButtonFill || strip.Items[0].Value != "2027-03-01" {
		t.Fatalf("strip: %+v", strip)
	}
	call := h.Press().Call
	fill := h.Result(call.Seq, []byte(read), true).Call
	if fill == nil || !strings.Contains(string(fill.Input), `"value":"2027-03-01"`) || !strings.Contains(string(fill.Input), `"set":"date","option":"Custom"`) {
		t.Fatalf("fill: %s", fill.Input)
	}
}
