package guide

import (
	"encoding/json"
	"fmt"
	"log/slog"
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

func TestABlankRecipeReadsThePageAndTheStudioNamesItsNextAction(t *testing.T) {
	blank := &Recipe{Name: "blank", Title: "Blank", Version: 1, Origin: "https://guide.test", Routes: []string{"/settings"}, Languages: []string{"en"}, Open: "https://guide.test/settings"}
	for _, studio := range []bool{false, true} {
		h := NewHost(blank, testValues())
		if studio {
			h.NoRelay()
		}
		h.Navigated("https://guide.test/settings")
		call := h.Loaded().Call
		var input struct {
			Tables struct {
				Steps  []any `json:"steps"`
				States []any `json:"states"`
			} `json:"tables"`
		}
		// The page script iterates both lists; null would throw.
		if call == nil || !strings.Contains(string(call.Input), `"steps":[]`) || !strings.Contains(string(call.Input), `"states":[]`) || json.Unmarshal(call.Input, &input) != nil {
			t.Fatalf("read %s", call.Input)
		}
		h.Result(call.Seq, []byte(`{"page":"ok","lang":"en","states":[],"steps":{}}`), true)
		want := textNoStep
		if studio {
			want = textNoStepYet
		}
		if got := h.Strip().Status; got != want {
			t.Fatalf("studio %v: %q", studio, got)
		}
	}
	// With steps, none of which the page shows, the studio says to pick one.
	h := testHost(t, "form.json")
	h.NoRelay()
	reply(t, h, "https://guide.test/tokens/new", `{"page":"ok","lang":"en","states":[],"steps":{}}`)
	if got := h.Strip().Status; got != textStudioNoStep {
		t.Fatalf("strip %q", got)
	}
	// A recognized step whose Done holds is named, with what to add.
	blank.Steps = []*Step{{ID: "first", Label: "First", Recognize: &Matcher{Role: "heading", Text: "Settings"}}}
	h = NewHost(blank, testValues())
	h.NoRelay()
	reply(t, h, "https://guide.test/settings", `{"page":"ok","lang":"en","states":[],"steps":{"first":{}}}`)
	if strip := h.Strip(); strip.Number != 1 || strip.Title != "First" || strip.Status != textStudioDone {
		t.Fatalf("strip %+v", strip)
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
