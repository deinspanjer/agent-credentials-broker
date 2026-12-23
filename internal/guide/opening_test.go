package guide

import (
	"reflect"
	"strings"
	"testing"
)

const noGuideSteps = `{"page":"ok","lang":"en","states":[],"steps":{}}`

func TestThePageAtTheOpeningAddress(t *testing.T) {
	const opening = "https://guide.test/tokens/new?name=Demo+name&expires_in=90"
	for _, tc := range []struct {
		address string
		same    bool
	}{
		{opening, true},
		{"https://guide.test/tokens/new", true},
		{"https://guide.test/tokens/new?name=Demo%20name", true},
		{"https://guide.test/tokens/new?expires_in=30", false},
		{"https://guide.test/tokens/new?unknown=setting", false},
		{"https://guide.test/tokens/new?step=2", false},
		{"https://guide.test/tokens/list", false},
		{"https://idp.test/tokens/new", false},
		{"https://guide.test/tokens/new#confirm", false},
		{"https://guide.test/tokens/%6eew", true},
		{"https://guide.test/tokens%2fnew", false},
		{"https://guide.test:443/tokens/new", true},
	} {
		if got := pageAtOpeningAddress(tc.address, opening); got != tc.same {
			t.Errorf("%s: same page = %v, want %v", tc.address, got, tc.same)
		}
	}
}

func TestTheStripOnAPageWithoutAStep(t *testing.T) {
	const settings = "https://guide.test/settings"
	const other = "https://idp.test/login"
	const opening = "https://guide.test/tokens/new"
	const next = "Next is step 2, “Repository access”"
	for _, tc := range []struct {
		name, address, text, failed string
		seen, unknown, sent         bool
		button, link                bool
	}{
		{name: "before opening", address: settings, text: "If this page asks you to sign in or confirm that it's you, do that first. " + signInAndOpen, link: true},
		{name: "after opening", address: settings, text: next + ", on the token page.", failed: openRetry, seen: true, button: true},
		{name: "unknown step after opening", address: settings, text: next + ". Go on to the page that has Repository access.", seen: true, unknown: true},
		{name: "other site", address: other, text: "The guide does nothing on this site. " + signInFirst + " " + signInAndOpen, link: true},
		{name: "other site unknown", address: other, text: "The guide does nothing on this site. It goes on when you are back on guide.test.", seen: true, unknown: true},
		{name: "at opening", address: opening, text: "The guide sees none of its steps on this page. " + signInFirst},
		{name: "at opening unknown", address: opening, text: "The guide can't find step 2, “Repository access”, on this page. Choose All repositories under Repository access on the page.", seen: true, unknown: true},
		{name: "nothing loaded", text: openRetry, failed: openRetry, button: true},
		{name: "nothing loaded unknown", text: "The page didn't open. Check your connection.", failed: "The page didn't open. Check your connection.", unknown: true},
		{name: "sent", address: settings, text: stayAfterForm + " " + reopenForm, seen: true, sent: true, link: true},
		{name: "sent unknown step", address: settings, text: next + ". " + stayAfterForm + " " + reopenForm, seen: true, unknown: true, sent: true, link: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := testHost(t, "form.json")
			if tc.seen {
				reply(t, h, opening, formRead)
			}
			if tc.unknown {
				if tc.seen {
					delete(h.opening.steps, "repository-access")
					if tc.address == opening {
						h.form = lastForm{}
					}
				} else {
					h.recipe.Open = ""
				}
			}
			if tc.sent {
				h.FormSubmitted(opening)
			}
			check := func(want string) {
				t.Helper()
				s := h.Strip()
				if s.Status != want || (s.Button == ButtonOpenPage) != tc.button || s.OpenLink != tc.link {
					t.Errorf("strip: %+v, want %q (button %t, link %t)", s, want, tc.button, tc.link)
				}
				if h.Press().Open != tc.button || h.OpenTokenPage().Open != tc.link {
					t.Error("commands did not match the live offer")
				}
			}
			read := func() {
				if call := h.Tick().Call; call != nil {
					answer(t, h, call, noGuideSteps)
				}
			}
			h.Navigated(tc.address, 2)
			read()
			check(tc.text)
			h.Loading()
			if s := h.Strip(); s.Status != textLoading || s.Button != "" || s.OpenLink {
				t.Errorf("loading strip: %+v", s)
			}
			h.OpeningFailed(tc.address, 2)
			read()
			failed := tc.failed
			if failed == "" {
				failed = openFailed + " " + tc.text
			}
			check(failed)
		})
	}
	h := testHost(t, "form.json")
	reply(t, h, opening, `{"unexpected":true}`)
	if s := h.Strip(); s.Status != textMismatch || s.Button != "" || s.OpenLink {
		t.Errorf("discarded read strip: %+v", s)
	}
	for _, tc := range []struct {
		size int
		want string
	}{
		{1, "First"}, {3, "First, Second, Third"}, {4, "First, Second, Third"},
	} {
		step := &Step{}
		for _, label := range []string{"First", "Second", "Third", "Fourth"}[:tc.size] {
			step.Fill = append(step.Fill, &Fill{Label: label})
		}
		if got := stepPageAdvice(step); got != "Go on to the page that has "+tc.want+"." {
			t.Errorf("advice for %d fields: %q", tc.size, got)
		}
	}
	if got := stepPageAdvice(&Step{Next: &Next{Label: "Generate token"}}); got != "Go on to the page that has the Generate token button." {
		t.Errorf("advice for an action: %q", got)
	}
	if got := stepPageAdvice(&Step{}); got != "Go on to the page that shows it." {
		t.Errorf("advice without a field or action: %q", got)
	}
}

func TestTheStepListStaysOnAPageWithoutAStep(t *testing.T) {
	h := testHost(t, "wizard.json")
	reply(t, h, "https://guide.test/wizard/2", `{"page":"ok","lang":"en","states":[],"steps":{"access":{"access":"read","create":1}}}`)
	want := h.Steps()
	if want[0].Status != StatusDone || want[1].Status != StatusCurrent {
		t.Fatalf("wizard fixture did not reach the second step: %+v", want)
	}
	reply(t, h, h.OpenAddress(), noGuideSteps)
	if got := h.Steps(); !reflect.DeepEqual(got, want) {
		t.Errorf("steps = %+v, want %+v", got, want)
	}
}

func TestWhenTheOpeningPageWasReached(t *testing.T) {
	h := testHost(t, "form.json")
	const opening = "https://guide.test/tokens/new"
	reply(t, h, opening, noGuideSteps)
	if h.opening.reached {
		t.Fatal("a document without a step counted as reaching the form")
	}
	reply(t, h, opening+"?step=2", formRead)
	if h.opening.reached {
		t.Fatal("a step at another address counted as reaching the form")
	}
	reply(t, h, opening, formRead)
	if !h.opening.reached || !h.opening.steps["repository-access"] {
		t.Fatal("the reading did not record the opening page and its steps")
	}
	h.Loading()
	if !h.opening.reached {
		t.Fatal("a provisional load forgot the last visit")
	}
	h.OpeningArrived("https://idp.test/login", 2)
	if h.opening.reached || !h.opening.steps["repository-access"] {
		t.Fatal("a new arrival should reset the visit but keep the known step addresses")
	}
}

func TestWhenTheFormMayHaveBeenSent(t *testing.T) {
	const form = "https://guide.test/tokens/new"
	const settings = "https://guide.test/settings"
	const created = "https://guide.test/tokens/created"
	for _, tc := range []struct {
		name, before, after string
		submit, stop, relay bool
		sent                bool
	}{
		{name: "held open field off routes", before: formRead, after: settings},
		{name: "held open field on route", before: formRead, after: created, sent: true},
		{name: "reported submission", before: formRead, after: settings, submit: true, sent: true},
		{name: "relayed action", before: generateRead, after: settings, relay: true, sent: true},
		{name: "fields set", before: generateRead, after: settings, sent: true},
		{name: "stopped fill", before: formRead, after: settings, stop: true, sent: true},
		{name: "token page", before: `{"page":"ok","lang":"en","states":[],"steps":{"use-token":{"shown":1}}}`, after: settings, sent: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := testHost(t, "form.json")
			address := form
			if tc.name == "token page" {
				address = created
			}
			reply(t, h, address, tc.before)
			if tc.submit {
				h.FormSubmitted(address)
			}
			if tc.relay && h.Press().Call == nil {
				t.Fatal("fixture did not relay the next action")
			}
			if tc.stop {
				h.stopped = &stoppedFill{step: h.recipe.Steps[1]}
				answer(t, h, h.Tick().Call, tc.before)
			}
			h.Navigated(tc.after, 2)
			if h.formMayHaveBeenSent() != tc.sent {
				t.Errorf("form may have been sent = %t, want %t", h.formMayHaveBeenSent(), tc.sent)
			}
			h.Loading()
			if !h.form.hasAction {
				t.Fatal("starting navigation discarded the form")
			}
			h.OpeningArrived(settings, 3)
			if h.formMayHaveBeenSent() {
				t.Fatal("an arrived opening load kept the form")
			}
		})
	}
	h := testHost(t, "review.json")
	reply(t, h, h.OpenAddress(), `{"page":"ok","lang":"en","states":[],"steps":{"expiry":{"expires":"2026-12-02"}}}`)
	if h.Strip().Button != "Regenerate" || h.Press().Call == nil {
		t.Fatal("the review did not relay its action without a submits flag")
	}
	h.Navigated(settings, 2)
	if !h.formMayHaveBeenSent() || !h.Strip().OpenLink {
		t.Fatal("a relay without a submits flag did not leave a link")
	}
	h = testHost(t, "wizard.json")
	// An instructional page has no applicable field, page action, or token.
	first := h.recipe.Steps[0]
	first.Fill, first.Next, first.Token = nil, nil, nil
	reply(t, h, h.OpenAddress(), `{"page":"ok","lang":"en","states":[],"steps":{"`+first.ID+`":{}}}`)
	h.Navigated(settings, 2)
	if h.formMayHaveBeenSent() || strings.Contains(h.Strip().Status, stayAfterForm) {
		t.Fatal("an instruction counted as a form")
	}
}
