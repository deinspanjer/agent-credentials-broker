//go:build studio

package studio

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/deinspanjer/agent-credentials-broker/internal/guide"
	"github.com/deinspanjer/agent-credentials-broker/testdata/captureprobes"
)

func candidate(shape string, matcher guide.Matcher, count int, ambiguous, target bool) pointCandidate {
	return pointCandidate{Shape: shape, Matcher: &matcher, Count: &count, Ambiguous: &ambiguous, Target: &target}
}

func TestTheChooserTakesTheFirstThatPasses(t *testing.T) {
	form := &guide.Matcher{CSS: `form[action="/settings/tokens"]`}
	preferred := guide.Matcher{Named: "token_name", Within: form}
	replies := []pointCandidate{
		{Shape: "link", Held: "value"},
		candidate("testId", guide.Matcher{CSS: `[data-test="account-1234"]`}, 0, false, false),
		candidate("label", guide.Matcher{Label: "fixture@example.org"}, 2, false, false),
		candidate("formField", guide.Matcher{Named: "token_name", Within: form}, 1, true, true),
		candidate("field", guide.Matcher{Named: "another"}, 1, false, false),
		candidate("formField", preferred, 1, false, true),
		candidate("id", guide.Matcher{CSS: "#token-name"}, 1, false, true),
	}
	chosen, skipped := choosePoint(replies, nil, nil, nil)
	want := []pointSkip{
		{"its link target", reasonPersonal}, {"its test ID", reasonNumber},
		{"its label", reasonRecipeLeak}, {"its name within its form", "Its container matches several elements here."},
		{"its name", "It finds another element here."},
	}
	if chosen != replies[5].Matcher || !slices.Equal(skipped, want) {
		t.Fatalf("chosen %+v, skipped %+v", chosen, skipped)
	}
}

func TestTheChooserNamesTheSkippedFormScope(t *testing.T) {
	for _, tc := range []struct {
		held, fallback, words string
		matcher               guide.Matcher
	}{
		{"formField", "field", "its name within its form", guide.Matcher{Named: "token_name"}},
		{"formNameValue", "nameValue", "its name and value within its form", guide.Matcher{CSS: `input[name="access"][value="all"]`}},
	} {
		candidates := []pointCandidate{{Shape: tc.held, Held: "value"}, candidate(tc.fallback, tc.matcher, 1, false, true)}
		got, skipped := choosePoint(candidates, nil, nil, nil)
		if got != candidates[1].Matcher || !slices.Equal(skipped, []pointSkip{{tc.words, reasonPersonal}}) {
			t.Fatalf("%s: picked %+v, skipped %+v", tc.held, got, skipped)
		}
	}
}

func TestTheChooserAnswersWhenNothingPasses(t *testing.T) {
	for _, tc := range []struct {
		candidates []pointCandidate
		skipped    []pointSkip
	}{
		{},
		{[]pointCandidate{
			{Shape: "submit", Held: "number"},
			candidate("id", guide.Matcher{CSS: "#name"}, 0, false, false),
			candidate("text", guide.Matcher{Role: "button", Text: "More"}, 2, false, false),
		}, []pointSkip{{"its form's action", reasonNumber}, {"its ID", "It finds no element here."}, {"its text", "It finds 2 elements here."}}},
	} {
		if got, reasons := choosePoint(tc.candidates, nil, nil, nil); got != nil || !slices.Equal(reasons, tc.skipped) {
			t.Fatalf("chosen %+v, skipped %+v", got, reasons)
		}
	}
}

func TestTheChooserKeepsTheRecipeValid(t *testing.T) {
	for _, bad := range []pointCandidate{
		candidate("text", guide.Matcher{Role: "invented", Text: "Button"}, 1, false, true),
		candidate("text", guide.Matcher{Role: "button"}, 1, false, true),
		candidate("formField", guide.Matcher{Named: "name"}, 1, false, true),
		candidate("formField", guide.Matcher{Named: "name", Within: &guide.Matcher{CSS: `form[action="/tokens"]`, Label: "Injected"}}, 1, false, true),
		candidate("link", guide.Matcher{CSS: `a[href="/tokens"] , a`}, 1, false, true),
	} {
		got, skipped := choosePoint([]pointCandidate{bad}, nil, nil, nil)
		if got != nil || len(skipped) != 1 || skipped[0].Reason != reasonBadShape {
			t.Errorf("bad candidate %+v: %+v, %+v", bad, got, skipped)
		}
	}
}

func TestTheChooserShowsNoSessionValue(t *testing.T) {
	personal := []Personal{{Kind: "login", Value: "fixture-marked-login", Placeholder: "login-placeholder"}}
	candidates := []pointCandidate{
		candidate("id", guide.Matcher{CSS: "#fixture-marked-login"}, 1, false, true),
		candidate("testId", guide.Matcher{CSS: `[data-testid="owner_fixture-marked-login"]`}, 1, false, true),
		candidate("label", guide.Matcher{Label: "fixture@example.org"}, 1, false, true),
		candidate("text", guide.Matcher{Role: "button", Text: "ghp_" + "abcdefghijabcdefghijabcdefghijabcdefghij"}, 1, false, true),
	}
	got, skipped := choosePoint(candidates, personal, nil, nil)
	want := []pointSkip{{"its ID", reasonPersonal}, {"its test ID", reasonPersonal}, {"its label", reasonRecipeLeak}, {"its text", reasonRecipeLeak}}
	wire, _ := json.Marshal(skipped)
	captureprobes.AssertFixtureAbsent(t, "point/chooser", string(wire))
	if got != nil || !slices.Equal(skipped, want) {
		t.Fatalf("chosen %+v, skipped %+v", got, skipped)
	}
}

func TestAMarkerIsNotShared(t *testing.T) {
	recipe := playRecipe("first", "second")
	form := &guide.Matcher{CSS: `form[action="/settings/tokens"]`}
	field := &guide.Matcher{Named: "token_name", Within: form}
	fallback := guide.Matcher{Named: "token_name"}
	recipe.Steps[1].Recognize = form
	recipe.States = []*guide.State{{Label: "Sign in", Recognize: field}}
	for _, tc := range []struct {
		jobs    []pointJob
		first   pointCandidate
		skipped pointSkip
	}{
		{[]pointJob{pointMarker}, candidate("form", *form, 1, false, true),
			pointSkip{"its form's action", "Step 2 “second” already uses this selector."}},
		{[]pointJob{pointText, pointMarker}, candidate("formField", *field, 1, false, true),
			pointSkip{"its name within its form", "The interruption “Sign in” uses it."}},
	} {
		candidates := []pointCandidate{tc.first, candidate("field", fallback, 1, false, true)}
		picked, skipped := choosePoint(candidates, nil, tc.jobs, otherMarkers(recipe.Steps, recipe.States, "first", nil))
		if picked != candidates[1].Matcher || !slices.Equal(skipped, []pointSkip{tc.skipped}) {
			t.Fatalf("%v: chose %+v, skipped %+v", tc.jobs, picked, skipped)
		}
	}
}
