package guidestudio

import (
	"slices"
	"strconv"
	"testing"

	"github.com/deinspanjer/agent-credentials-broker/internal/guide"
)

// The studio's own rules pass the recipe check, start a new recipe on
// their site, and can be added to a recipe that lacks them.
func TestTheStudiosSiteRulesPassTheCheck(t *testing.T) {
	rules := SiteRules("https://github.com")
	if len(rules) == 0 {
		t.Fatal("no GitHub rules")
	}
	recipe := parse(t, readTestRecipe(t, "form.json"))
	recipe.Scrub = &guide.Scrub{Collect: rules}
	data, err := guide.Format(recipe)
	if err != nil {
		t.Fatal(err)
	}
	if failures := guide.Check(data); failures != nil {
		t.Fatal(failures)
	}
	for _, rule := range rules {
		if leaks := Leaks("rule", encode(rule), nil); leaks != nil {
			t.Fatalf("a rule holds %v", leaks)
		}
	}
}

func TestANewGitHubRecipeStartsWithTheStudiosRules(t *testing.T) {
	ts := newTestStudio(t)
	ts.address, ts.answer = "https://github.com/settings/tokens", pageAnswers
	ts.must(t, "studio.new", map[string]string{"name": "github-new-token", "address": "https://github.com/settings/tokens"})
	view := ts.view(t)
	if view.Recipe.Scrub == nil || encode(view.Recipe.Scrub.Collect) != encode(SiteRules("https://github.com")) || view.SiteRules != 0 {
		t.Fatalf("scrub %+v, missing %d", view.Recipe.Scrub, view.SiteRules)
	}
	// A recipe that lost some gets them back, after its own.
	own := &guide.Collect{Kind: "name", Control: &guide.Matcher{CSS: "#user-name"}}
	ts.must(t, "studio.edit", Edit{Op: "setCollect", Collect: []*guide.Collect{own, SiteRules("https://github.com")[0]}})
	if got := ts.view(t).SiteRules; got != len(SiteRules("https://github.com"))-1 {
		t.Fatalf("missing %d", got)
	}
	ts.must(t, "studio.edit", Edit{Op: "addSiteRules"})
	view = ts.view(t)
	if len(view.Recipe.Scrub.Collect) != len(SiteRules("https://github.com"))+1 || encode(view.Recipe.Scrub.Collect[0]) != encode(own) || view.SiteRules != 0 {
		t.Fatalf("rules %s", encode(view.Recipe.Scrub.Collect))
	}
}

func TestASiteWithoutRulesStartsWithNone(t *testing.T) {
	ts := newTestStudio(t)
	ts.answer = pageAnswers
	ts.must(t, "studio.new", map[string]string{"name": "example-token", "address": "https://guide.test/settings"})
	if view := ts.view(t); view.Recipe.Scrub != nil {
		t.Fatalf("scrub %+v", view.Recipe.Scrub)
	}
	if _, err := ts.do(t, "studio.edit", Edit{Op: "addSiteRules"}); err != errNoSiteRules {
		t.Fatalf("add: %v", err)
	}
}

// A pick that belongs to no step or page state marks a personal value or
// adds a scrub rule, with a pattern that takes part of an attribute.
func TestAPickWithoutAStepAddsAScrubRuleOrAPersonalValue(t *testing.T) {
	ts := blankStudio(t, "https://guide.test/settings", func(input map[string]any) (string, bool) {
		switch input["call"] {
		case "pick":
			if input["scopes"] != nil {
				return `{"page":"ok"}`, false
			}
			return `{"page":"ok","picked":{"tag":"a","role":"link","proposals":[{"matcher":{"css":"#token"},"count":1,"one":true}],"options":[]}}`, true
		case "personal":
			return `{"page":"ok","value":"ada-lovelace"}`, true
		}
		return pageAnswers(input)
	})
	ts.must(t, "studio.pick", map[string]any{"step": -1})
	waitUntil(t, "the pick", func() bool { return ts.view(t).Picked != nil })
	rule := Answer{As: "collect", Kind: "other", Attribute: "href", Pattern: `/tokens/(\d+)$`}
	ts.must(t, "studio.edit", Edit{Op: "answer", Step: -1, Matcher: &guide.Matcher{CSS: "#token"}, Answer: &rule})
	view := ts.view(t)
	want := guide.Collect{Kind: "other", Control: &guide.Matcher{CSS: "#token"}, Attribute: "href", Pattern: `/tokens/(\d+)$`}
	if view.Recipe.Scrub == nil || encode(view.Recipe.Scrub.Collect) != encode([]guide.Collect{want}) {
		t.Fatalf("scrub %+v", view.Recipe.Scrub)
	}
	bad := Answer{As: "collect", Kind: "other", Attribute: "href", Pattern: `(\d+)/(\d+)`}
	if _, err := ts.do(t, "studio.edit", Edit{Op: "answer", Step: -1, Matcher: &guide.Matcher{CSS: "#token"}, Answer: &bad}); err != errCollect {
		t.Fatalf("two groups: %v", err)
	}
	ts.must(t, "studio.markPersonal", map[string]any{"kind": "name", "matcher": guide.Matcher{CSS: "#user"}})
	if !slices.Contains(ts.view(t).Personal, Personal{Kind: "name", Value: "ada-lovelace"}) {
		t.Fatalf("personal %+v", ts.view(t).Personal)
	}
}

// The answers for GitHub's controls: a date behind a menu choice, what the
// page adds by itself, and a next action offered after a fill.
func TestTheAnswersForCustomControlsBuildARecipeThatPassesTheCheck(t *testing.T) {
	r := parse(t, readTestRecipe(t, "form.json"))
	expiry := &guide.Matcher{CSS: "#token-expiration"}
	if err := answer(r, 0, Answer{As: "fill", Field: "expiry", Label: "Expiry", Set: guide.SetDate, App: "expiryDate", Option: "Custom"}, expiry); err != nil {
		t.Fatal(err)
	}
	if err := answer(r, 2, Answer{As: "added", Name: "metadata", Label: "Metadata: Read-only, added by GitHub"}, &guide.Matcher{Role: "listitem", Text: "Metadata"}); err != nil {
		t.Fatal(err)
	}
	if err := answer(r, 3, Answer{As: "next", Label: "Update", Submits: true, AfterFill: true}, &guide.Matcher{Role: "button", Text: "Update"}); err != nil {
		t.Fatal(err)
	}
	if err := answer(r, 2, Answer{As: "added", Name: "metadata"}, &guide.Matcher{Role: "listitem", Text: "Metadata"}); err != errAddedLabel {
		t.Fatalf("an added item without a label: %v", err)
	}
	if err := answer(r, 0, Answer{As: "fill", Field: "expiry", Set: guide.SetDate, App: "expiryDays"}, expiry); err != errFillValue {
		t.Fatalf("a date fill of a number: %v", err)
	}
	r.Steps[0].Preset = slices.DeleteFunc(r.Steps[0].Preset, func(p *guide.Preset) bool { return p.Fill == "expiry" })
	r.Steps[0].Preset = append(r.Steps[0].Preset, &guide.Preset{Fill: "expiry", Parameter: "expires_in"})
	data, err := guide.Format(r)
	if err != nil {
		t.Fatal(err)
	}
	if failures := guide.Check(data); failures != nil {
		t.Fatal(failures)
	}
	fill := r.Steps[0].Fill[1]
	if fill.Set != guide.SetDate || fill.Option != "Custom" || r.Steps[0].Read["expiry"].Kind != guide.ReadDate || !r.Steps[3].Next.AfterFill ||
		len(r.Steps[2].Added) != 1 || r.Steps[2].Read["metadata"].Kind != guide.ReadCount {
		t.Fatalf("recipe %s", data)
	}
}

// A fill that prepares another, such as choosing Issues under Add
// permissions, follows the other's reading and comes before it.
func TestAFillThatSharesAReadingComesBeforeTheFillItPrepares(t *testing.T) {
	r := parse(t, readTestRecipe(t, "form.json"))
	add := &guide.Matcher{Role: "button", Text: "Add permissions"}
	if err := answer(r, 2, Answer{As: "fill", Field: "add-issues", Label: "Issues added", Set: guide.SetOption, Option: "Issues", Reading: "issues"}, add); err != nil {
		t.Fatal(err)
	}
	var fields []string
	for _, fill := range r.Steps[2].Fill {
		fields = append(fields, fill.Field+":"+fill.Reading)
	}
	if !slices.Equal(fields, []string{"contents:contents", "add-issues:issues", "issues:issues", "pull-requests:pull-requests"}) {
		t.Fatalf("fills %v", fields)
	}
	if _, ok := r.Steps[2].Read["add-issues"]; ok {
		t.Fatal("the fill got a reading of its own")
	}
	if err := answer(r, 2, Answer{As: "fill", Field: "add-x", Set: guide.SetOption, Option: "X", Reading: "nothing"}, add); err != errFillReading {
		t.Fatalf("an unknown reading: %v", err)
	}
	data, _ := guide.Format(r)
	if failures := guide.Check(data); failures != nil {
		t.Fatal(failures)
	}
}

// On GitHub's form opened without presets a permission has no row until Add
// permissions chooses it: the row's matchers may find none where the step
// is saved, but never two.
func TestAStepCanBeSavedWhereAnEarlierFillHasNotPreparedItsControlYet(t *testing.T) {
	r := parse(t, readTestRecipe(t, "form.json"))
	if err := answer(r, 2, Answer{As: "fill", Field: "add-issues", Set: guide.SetOption, Option: "Issues", Reading: "issues"}, &guide.Matcher{Role: "button", Text: "Add permissions"}); err != nil {
		t.Fatal(err)
	}
	counts := map[string]Count{}
	for _, key := range exactKeys(r, 2, false) {
		counts[key] = Count{Count: 1, One: true}
	}
	s := &session{counts: counts}
	if !s.exact(r, 2, false) {
		t.Fatal("not exact with every matcher at one")
	}
	issues := slices.IndexFunc(r.Steps[2].Fill, func(f *guide.Fill) bool { return f.Field == "issues" })
	row, reading := path("steps", 2, "fill."+strconv.Itoa(issues)+".control"), path("steps", 2, "read.issues.control")
	counts[row], counts[reading] = Count{}, Count{}
	if !s.exact(r, 2, false) {
		t.Fatal("the row that Add permissions prepares must be allowed to find none")
	}
	counts[row] = Count{Count: 2}
	if s.exact(r, 2, false) {
		t.Fatal("two rows must stop the save")
	}
	counts[row] = Count{Count: 1, One: true}
	adds := path("steps", 2, "fill."+strconv.Itoa(issues-1)+".control")
	counts[adds] = Count{}
	if s.exact(r, 2, false) {
		t.Fatal("the fill that prepares must find its control")
	}
}
