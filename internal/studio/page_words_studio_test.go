//go:build studio

package studio

import (
	"slices"
	"testing"
	"time"

	"github.com/deinspanjer/agent-credentials-broker/internal/guide"
)

func TestLocatorWords(t *testing.T) {
	form := &guide.Matcher{CSS: `form[action="/settings/tokens"]`}
	for _, tc := range []struct {
		locator guide.Matcher
		want    string
	}{
		{guide.Matcher{Named: "token_name"}, "the field named “token_name”"},
		{guide.Matcher{Named: "token_name", Within: form}, "the field named “token_name” in the form that posts to “/settings/tokens”"},
		{guide.Matcher{CSS: `input[name="access"][value='all']`}, "the choice “all” of the group named “access”"},
		{guide.Matcher{CSS: `[name='access'][value="all"]`}, "the choice “all” of the group named “access”"},
		{guide.Matcher{CSS: `#token-name`}, "the element with ID “token-name”"},
		{guide.Matcher{CSS: `[data-testid='token-form']`}, "the element with test ID “token-form”"},
		{guide.Matcher{CSS: `[data-test-id="token-form"]`}, "the element with test ID “token-form”"},
		{guide.Matcher{CSS: `[data-test="token-form"]`}, "the element with test ID “token-form”"},
		{guide.Matcher{CSS: `a[href='/settings/tokens']`}, "the link to “/settings/tokens”"},
		{guide.Matcher{CSS: `[href="/settings/tokens"]`}, "the link to “/settings/tokens”"},
		{guide.Matcher{CSS: `a[href^='/settings/']`}, "a link whose target starts with “/settings/”"},
		{*form, "the form that posts to “/settings/tokens”"},
		{guide.Matcher{CSS: `[type="submit"]`, Within: form}, "the submit button inside the form that posts to “/settings/tokens”"},
		{guide.Matcher{CSS: `form[action^="/settings/"]`}, "the form whose action starts with “/settings/”"},
		{guide.Matcher{Label: "Token name"}, "the field labelled “Token name”"},
		{guide.Matcher{Role: "heading", Text: "Name and expiry"}, "the heading “Name and expiry”"},
		{guide.Matcher{Role: "button", Text: "Generate token"}, "the button “Generate token”"},
		{guide.Matcher{Role: "menuitemradio", Text: "7 days"}, "the element with role menuitemradio “7 days”"},
		{guide.Matcher{CSS: `form > div:last-child`}, "elements matching the hand-written CSS selector “form > div:last-child”"},
		{guide.Matcher{Label: "Token name", Within: &guide.Matcher{CSS: "#edit", Within: form}},
			"the field labelled “Token name” inside the element with ID “edit” inside the form that posts to “/settings/tokens”"},
	} {
		if got := locatorWords(&tc.locator); got != tc.want {
			t.Errorf("%+v: %q, want %q", tc.locator, got, tc.want)
		}
	}
}

func TestLocatorNotes(t *testing.T) {
	for _, tc := range []struct {
		locator guide.Matcher
		note    string
	}{
		{guide.Matcher{CSS: `a[href="/tokens/12/details"]`}, numberLocatorNote},
		{guide.Matcher{CSS: `form[action="/tokens/12"]`}, numberLocatorNote},
		{guide.Matcher{CSS: `a[href^="/tokens/12/"]`}, numberLocatorNote},
		{guide.Matcher{CSS: `form[action^="/tokens/12"]`}, numberLocatorNote},
		{guide.Matcher{CSS: `a[href^="/tokens/"]`}, ""},
		{guide.Matcher{CSS: `#edit_user_1234`}, numberLocatorNote},
		{guide.Matcher{CSS: `[data-test="user-1234"]`}, numberLocatorNote},
		{guide.Matcher{Named: "account[1234]"}, numberLocatorNote},
		{guide.Matcher{CSS: `input[name="user_choice"][value="id-1234"]`}, numberLocatorNote},
		{guide.Matcher{CSS: `#step-2`}, ""},
		{guide.Matcher{Label: "Logged in as fixture-login"}, personalLocatorNote},
	} {
		got := locatorNotes(&tc.locator, []Personal{{Kind: "login", Value: "fixture-login"}})
		if tc.note == "" && len(got) > 0 || tc.note != "" && !slices.Contains(got, tc.note) {
			t.Errorf("%+v: %v, want %q", tc.locator, got, tc.note)
		}
	}
}

func TestLocatorsWrittenByPointingNeedNoManualScopeNote(t *testing.T) {
	for _, scope := range []string{`form[action="/settings/tokens"]`, `form[action^="/settings/"]`, "#another-container"} {
		for _, locator := range []guide.Matcher{{Named: "name"}, {CSS: `input[name="access"][value="all"]`}, {CSS: `[type="submit"]`}} {
			locator.Within = &guide.Matcher{CSS: scope}
			got := locatorNotes(&locator, nil)
			if want := scope == "#another-container"; (len(got) != 0) != want {
				t.Errorf("%+v scoped to %s: %v", locator, scope, got)
			}
			locator.Within.CSS = `form[action^="/fixture-login/1234/"]`
			got = locatorNotes(&locator, []Personal{{Kind: "login", Value: "fixture-login"}})
			if !slices.Contains(got, numberLocatorNote) || !slices.Contains(got, personalLocatorNote) {
				t.Errorf("missing locator warnings: %v", got)
			}
		}
	}
}

func TestReadingWords(t *testing.T) {
	values := guide.Values{
		TokenName: "guide-studio test 2026-12-21", ExpiryDays: 7, Today: time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC),
		Repositories: []string{"example/tools", "example/docs"},
	}
	choice := guide.Reading{Kind: guide.ReadSelection, Options: map[string]string{"7": "7 days", "30": "30 days"}}
	text := guide.Reading{Kind: guide.ReadMatch, App: "tokenName"}
	list := guide.Reading{Kind: guide.ReadMatch, App: "repositories"}
	for _, tc := range []struct {
		reading guide.Reading
		got     guide.ReadingSeen
		want    string
	}{
		{guide.Reading{Kind: guide.ReadSet}, guide.ReadingSeen{Known: true, Set: true}, "set"},
		{guide.Reading{Kind: guide.ReadSet}, guide.ReadingSeen{Known: true}, "not set"},
		{guide.Reading{Kind: guide.ReadCount}, guide.ReadingSeen{Known: true, Count: 4}, "4"},
		{guide.Reading{Kind: guide.ReadCount}, guide.ReadingSeen{Known: true}, "none"},
		{guide.Reading{Kind: guide.ReadDate}, guide.ReadingSeen{Known: true, Date: "2026-12-28"}, "2026-12-28"},
		{choice, guide.ReadingSeen{Known: true, Selection: "7"}, "7 days"},
		{choice, guide.ReadingSeen{Known: true}, "no recognized option"},
		{text, guide.ReadingSeen{Known: true, Equal: true}, "the value that the guide wants"},
		{text, guide.ReadingSeen{Known: true}, "a blank or different value"},
		{list, guide.ReadingSeen{Known: true}, "all of them"},
		{list, guide.ReadingSeen{Known: true, Missing: []string{"example/tools", "example/docs"}}, "missing example/tools, example/docs"},
	} {
		if got := readingWords(&tc.reading, tc.got, values); got != tc.want {
			t.Errorf("%s %+v: %q, want %q", tc.reading.Kind, tc.got, got, tc.want)
		}
		if got := readingWords(&tc.reading, guide.ReadingSeen{}, values); got != "" {
			t.Errorf("%s unknown: %q", tc.reading.Kind, got)
		}
	}
	days := 7
	for _, tc := range []struct {
		reading   guide.Reading
		condition guide.Condition
		want      string
	}{
		{guide.Reading{Kind: guide.ReadSet}, guide.Condition{Op: guide.OpSet}, "set"},
		{text, guide.Condition{Op: guide.OpEquals}, "guide-studio test 2026-12-21"},
		{choice, guide.Condition{Op: guide.OpEquals, App: "expiryDays"}, "7 days"},
		{choice, guide.Condition{Op: guide.OpEquals, Value: "30"}, "30 days"},
		{guide.Reading{Kind: guide.ReadCount}, guide.Condition{Op: guide.OpEquals, Value: 2}, "2"},
		{list, guide.Condition{Op: guide.OpIncludesAll}, "all of example/tools, example/docs"},
		{guide.Reading{Kind: guide.ReadCount}, guide.Condition{Op: guide.OpAtLeast, Value: 2}, "at least 2"},
		{guide.Reading{Kind: guide.ReadDate}, guide.Condition{Op: guide.OpBefore, Days: &days}, "before 2026-12-28"},
	} {
		if got := conditionWords(&tc.reading, &tc.condition, values); got != tc.want {
			t.Errorf("%s: %q, want %q", tc.condition.Op, got, tc.want)
		}
		tc.condition.Not = true
		if got := conditionWords(&tc.reading, &tc.condition, values); got != "not "+tc.want {
			t.Errorf("negated %s: %q, want %q", tc.condition.Op, got, "not "+tc.want)
		}
	}
}
