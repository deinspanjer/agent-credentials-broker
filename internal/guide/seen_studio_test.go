//go:build studio

package guide

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/deinspanjer/agent-credentials-broker/testdata/captureprobes"
)

func TestSeenAgreesWithTheStrip(t *testing.T) {
	for _, tc := range stripFixtures {
		t.Run(tc.name, func(t *testing.T) {
			h := testHost(t, tc.recipe)
			h.NoRelay()
			reply(t, h, "https://guide.test"+tc.path, tc.reading)
			assertSeenMatchesStrip(t, h)
		})
	}
	t.Run("review", func(t *testing.T) {
		h := testHost(t, "review.json")
		reply(t, h, h.OpenAddress(), `{"page":"ok","lang":"en","states":[],"steps":{"repositories":{"listed":{"missing":[]}}}}`)
		assertSeenMatchesStrip(t, h)
	})
}

func assertSeenMatchesStrip(t *testing.T, h *Host) {
	t.Helper()
	seen := h.Seen()
	strip, steps := h.Strip(), h.Steps()
	if seen.Reads != 1 || seen.Discarded != nil || seen.Current != strip.Number-1 || seen.Offers != (h.NextAction() >= 0) {
		t.Fatalf("seen %+v disagrees with strip %+v", seen, strip)
	}
	for i, step := range h.recipe.Steps {
		if got, ok := seen.Steps[step.ID]; ok && got.Done != (steps[i].Status == StatusDone) {
			t.Errorf("%s: Seen.Done = %t, step status %s", step.ID, got.Done, steps[i].Status)
		}
	}
}

func TestSeenHoldsEachConditionResult(t *testing.T) {
	h := testHost(t, "form.json")
	step := h.recipe.Steps[0]
	step.Read = map[string]*Reading{
		"set": {Kind: ReadSet}, "count": {Kind: ReadCount}, "date": {Kind: ReadDate},
		"choice": {Kind: ReadSelection, Options: map[string]string{"choice-a": "Choice A"}},
		"text":   {Kind: ReadMatch, App: "tokenName"}, "list": {Kind: ReadMatch, App: "repositories"},
	}
	tomorrow, twoDays := 1, 2
	step.Done = []*Condition{
		{Reading: "set", Op: OpSet}, {Reading: "count", Op: OpAtLeast, Value: 3},
		{Reading: "date", Op: OpBefore, Days: &twoDays}, {Reading: "choice", Op: OpEquals, Value: "choice-a", Not: true},
		{Reading: "text", Op: OpEquals, App: "tokenName"}, {Reading: "list", Op: OpIncludesAll},
	}
	step.Next = &Next{When: []*Condition{
		{Reading: "set", Op: OpSet, Not: true}, {Reading: "count", Op: OpAtLeast, Value: 2},
		{Reading: "date", Op: OpBefore, Days: &tomorrow, Not: true},
	}}
	h = NewHost(h.recipe, testValues())
	reply(t, h, "https://guide.test/tokens/new", `{"page":"ok","lang":"en","states":[],"steps":{"name-expiry":{
		"set":true,"count":2,"date":"2026-12-02","choice":"choice-a","text":{"equal":true},"list":{"missing":[]}}}}`)
	got := h.Seen().Steps[step.ID]
	if !slices.Equal(got.DoneHolds, []bool{true, false, true, false, true, true}) ||
		!slices.Equal(got.WhenHolds, []bool{false, true, true}) {
		t.Fatalf("condition results: %+v", got)
	}
	if !got.Readings["set"].Set || got.Readings["count"].Count != 2 || got.Readings["date"].Date != "2026-12-02" ||
		got.Readings["choice"].Selection != "choice-a" || !got.Readings["text"].Equal || !got.Readings["list"].Known {
		t.Fatalf("readings: %+v", got.Readings)
	}
}

func TestEachDiscardHasItsReason(t *testing.T) {
	h := testHost(t, "form.json")
	for i, tc := range []struct {
		from, to      string
		reason        int
		step, reading string
	}{
		{`"lang":"en"`, `"lang":"en","extra":true`, DiscardShape, "", ""},
		{`"lang":"en"`, `"lang":"en_US"`, DiscardLanguage, "", ""},
		{`"states":[]`, `"states":["unknown"]`, DiscardState, "", ""},
		{`"states":[]`, `"states":["sign-in","sign-in"]`, DiscardState, "", ""},
		{`"generate"`, `"unknown"`, DiscardStep, "", ""},
		{`"button":1`, `"other":1`, DiscardReading, "generate", ""},
		{`"named":true`, `"named":42`, DiscardValue, "name-expiry", "named"},
		{`"button":1`, `"button":true`, DiscardValue, "generate", "button"},
		{`"expires":"2027-03-01"`, `"expires":"March 1"`, DiscardValue, "name-expiry", "expires"},
		{`"expiry":"90"`, `"expiry":"unknown"`, DiscardValue, "name-expiry", "expiry"},
		{`"name":{"equal":true}`, `"name":"fixture-studio-text"`, DiscardValue, "name-expiry", "name"},
		{"", "", DiscardFailed, "", ""},
	} {
		h.Navigated("https://guide.test/tokens/new", 1)
		call := h.Tick().Call
		h.Result(call.Seq, []byte(strings.Replace(formRead, tc.from, tc.to, 1)), tc.reason != DiscardFailed)
		got := h.Seen()
		if got.Reads != uint64(i+1) || got.Discarded == nil || got.Discarded.Reason != tc.reason ||
			got.Discarded.Step != tc.step || got.Discarded.Reading != tc.reading {
			t.Errorf("%s → %s: read %d discarded %+v", tc.from, tc.to, got.Reads, got.Discarded)
		}
	}
	reply(t, h, "https://guide.test/tokens/new", formRead)
	if got := h.Seen(); got.Discarded != nil || got.Reads != 13 {
		t.Fatalf("valid read after discards: %+v", got)
	}
}

func TestSeenHoldsNoText(t *testing.T) {
	h := testHost(t, "form.json")
	reply(t, h, "https://guide.test/tokens/new", strings.Replace(formRead, `"name":{"equal":true}`, `"name":"fixture-studio-text"`, 1))
	rejected, err := json.Marshal(h.Seen())
	if err != nil {
		t.Fatal(err)
	}
	reply(t, h, "https://guide.test/tokens/new", strings.Replace(formRead, `"button":1`, `"fixture-marked-login":1`, 1))
	unknown, err := json.Marshal(h.Seen())
	if err != nil {
		t.Fatal(err)
	}
	reply(t, h, "https://guide.test/tokens/created", `{"page":"ok","lang":"en","states":[],"steps":{"use-token":{"shown":1}}}`)
	token := h.Press().Call
	h.Result(token.Seq, []byte(`{"token":"github_pat_`+strings.Repeat("A", 82)+`"}`), true)
	if !h.Held() {
		t.Fatal("fixture did not hold a token")
	}
	t.Cleanup(h.Discard)
	got, err := json.Marshal(h.Seen())
	if err != nil {
		t.Fatal(err)
	}
	captureprobes.AssertFixtureAbsent(t, "inspect/seen", string(rejected)+string(unknown)+string(got))
}
