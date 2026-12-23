//go:build studio

package studio

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/deinspanjer/agent-credentials-broker/internal/guide"
	"github.com/deinspanjer/agent-credentials-broker/testdata/captureprobes"
)

func reportRecipe(t *testing.T, name string) *guide.Recipe {
	t.Helper()
	data, err := os.ReadFile("../../testdata/guide-pages/" + name + ".json")
	if err != nil {
		t.Fatal(err)
	}
	recipe, failures := guide.Parse(data)
	if len(failures) > 0 {
		t.Fatal(failures)
	}
	return recipe
}

func TestThePageReportsFirstLine(t *testing.T) {
	recipe := reportRecipe(t, "form")
	for _, tc := range []struct {
		seen guide.Seen
		want string
	}{
		{guide.Seen{Place: "loading"}, pageLoading},
		{guide.Seen{Place: "outside"}, pageOutside},
		{guide.Seen{Place: "elsewhere"}, "Open the token page."},
		{guide.Seen{Place: "page"}, "The page did not say what language it uses."},
		{guide.Seen{Place: "page", Lang: "fr"}, "This page is in French, which the recipe does not support."},
		{guide.Seen{Place: "page", Supported: true, States: []string{"sign-in"}}, "This page shows “Sign in”."},
		{guide.Seen{Place: "page", Supported: true, Current: 0}, "The guide above the page shows step 1 “Name and expiry”."},
		{guide.Seen{Place: "page", Supported: true, Current: -1}, "The guide above the page shows no open step."},
	} {
		if line, _ := pageLine(recipe, tc.seen); line != tc.want {
			t.Errorf("%+v: %q, want %q", tc.seen, line, tc.want)
		}
	}
	for _, tc := range []struct {
		reason int
		text   string
	}{
		{guide.DiscardShape, "The reply is not in the form that the guide reads."},
		{guide.DiscardFailed, "The page script failed on this page."},
		{guide.DiscardLanguage, "The page did not report a valid language."},
		{guide.DiscardState, "The reply names an interruption that the recipe lacks, or one twice."},
		{guide.DiscardStep, "The reply names a step that the recipe lacks."},
		{guide.DiscardReading, "The page reported a check that step 1 does not define."},
		{guide.DiscardValue, "The page reported a value of the wrong type for a check in step 1."},
	} {
		seen := guide.Seen{Place: "page", Discarded: &guide.Discard{Reason: tc.reason, Step: "name-expiry", Reading: "expiry"}}
		if line, _ := pageLine(recipe, seen); line != "The guide discarded the page's reply: "+tc.text {
			t.Errorf("reason %d: %q", tc.reason, line)
		}
	}
}

func TestThePagePathOmitsPrivateAddressParts(t *testing.T) {
	f := newPageFixture(t)
	r := reportRecipe(t, "wizard")
	f.studio.tools.values = []Personal{{Kind: "login", Value: "fixture-private-login"}}
	f.open(t, r)
	for _, tc := range []struct{ address, want string }{
		{"https://guide.test/settings?login=fixture-private-login#fixture-private-login", "/settings"},
		{"https://guide.test/user/%66ixture-private-login", "(hidden)"},
		{"https://idp.test/sso", "idp.test/sso"},
	} {
		f.change(func(d *scriptedDocument) { d.address = tc.address })
		result, err := f.studio.describe(nil)
		if err != nil {
			t.Fatal(err)
		}
		data, err := json.Marshal(result)
		if err != nil {
			t.Fatal(err)
		}
		var work pageView
		if err := json.Unmarshal(data, &work); err != nil {
			t.Fatal(err)
		}
		if work.PagePath != tc.want {
			t.Errorf("path %q, want %q", work.PagePath, tc.want)
		}
	}
}

func formSeen() guide.Seen {
	return guide.Seen{Reads: 1, Place: "page", Supported: true, Current: 0, Steps: map[string]guide.StepSeen{
		"name-expiry": {DoneHolds: []bool{true, true}, Readings: map[string]guide.ReadingSeen{
			"named": {Known: true, Set: true}, "name": {Known: true, Equal: true}, "expiry": {Known: true, Selection: "7"},
		}},
	}}
}

func probeReplies(probes []*pageProbe, count func(*pageProbe) int) map[string]probeReply {
	result := make(map[string]probeReply, len(probes))
	for _, probe := range probes {
		n, ambiguous := count(probe), false
		result[probe.ID] = probeReply{Count: &n, Ambiguous: &ambiguous, Words: []wordReply{}}
	}
	return result
}

func reportPart(t *testing.T, report *pageReport, name string) pagePart {
	t.Helper()
	for _, part := range report.Parts {
		if part.Name == name {
			return part
		}
	}
	t.Fatalf("no %q part in %+v", name, report)
	return pagePart{}
}

func TestAPartsVerdict(t *testing.T) {
	recipe := reportRecipe(t, "form")
	for _, tc := range []struct {
		count int
		same  bool
		want  string
	}{
		{1, true, "ok"}, {1, false, "differs"}, {0, false, "none"}, {2, false, "many"},
	} {
		seen := formSeen()
		if !tc.same {
			step := seen.Steps["name-expiry"]
			step.Readings["expiry"] = guide.ReadingSeen{Known: true, Selection: "30"}
			step.DoneHolds[1] = false
		}
		plan := planPage(recipe, seen, testValues(), nil, nil)
		probe := plan.byLocator[matcherKey(recipe.Steps[0].Fill[1].Control, false)]
		parts := probeReplies(plan.probes, func(p *pageProbe) int {
			if p == probe {
				return tc.count
			}
			return 1
		})
		got := reportPart(t, plan.report(parts, nil), "Expiry")
		if got.Found == nil || *got.Found != tc.count || got.Verdict != tc.want || (got.LookedFor != "") != (tc.count != 1) {
			t.Errorf("count %d, same %t: %+v", tc.count, tc.same, got)
		}
		if tc.want == "differs" && (got.Read != "30 days" || got.Wants != "7 days") {
			t.Errorf("expiry options: %+v", got)
		}
		if tc.count == 2 && (!slices.Contains(plan.outline, probe.ID) || !probe.OutlineMany) {
			t.Error("the probe does not outline several matches")
		}
	}
}

func TestAnUnsetValueWithOneMatchIsPending(t *testing.T) {
	recipe := reportRecipe(t, "form")
	for _, tc := range []struct {
		name, read, row, verdict string
		count                    int
		entry                    guide.ReadingSeen
	}{
		{"opaque value", "name", "Name", "pending", 1, guide.ReadingSeen{Known: true}},
		{"unknown selection", "expiry", "Expiry", "pending", 1, guide.ReadingSeen{Known: true}},
		{"different selection", "expiry", "Expiry", "differs", 1, guide.ReadingSeen{Known: true, Selection: "30"}},
		{"missing field", "name", "Name", "none", 0, guide.ReadingSeen{Known: true}},
		{"duplicate field", "name", "Name", "many", 2, guide.ReadingSeen{Known: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			seen := formSeen()
			step := recipe.Steps[0]
			observed := seen.Steps[step.ID]
			observed.Readings[tc.read] = tc.entry
			for i, condition := range step.Done {
				if condition.Reading == tc.read {
					observed.DoneHolds[i] = false
				}
			}
			plan := planPage(recipe, seen, testValues(), nil, nil)
			locator := matcherKey(step.Read[tc.read].Control, false)
			probes := probeReplies(plan.probes, func(probe *pageProbe) int {
				if matcherKey(probe.Matcher, false) == locator {
					return tc.count
				}
				return 1
			})
			row := reportPart(t, plan.report(probes, nil), tc.row)
			if row.Verdict != tc.verdict || row.Wants == "" {
				t.Fatalf("expected %s with a wanted value, got %+v", tc.verdict, row)
			}
		})
	}
}

func TestCountsThatAreNoFailure(t *testing.T) {
	for _, tc := range []struct {
		recipe, step, name string
		count              int
		reading            string
	}{
		{"review", "repositories", "elements matching the CSS selector “li” inside the list “Selected repositories”", 3, "listed"},
		{"menus", "permissions", "Metadata: Read-only, added by the page", 0, "metadata"},
	} {
		recipe := reportRecipe(t, tc.recipe)
		i := slices.IndexFunc(recipe.Steps, func(step *guide.Step) bool { return step.ID == tc.step })
		if i < 0 {
			t.Fatalf("no %s step on %s", tc.step, tc.recipe)
		}
		step := recipe.Steps[i]
		recipe.Scrub = &guide.Scrub{Collect: []*guide.Collect{
			{Kind: "login", Control: &guide.Matcher{CSS: "meta[name=user]"}, Pattern: "(.*)"},
			{Kind: "name", Control: &guide.Matcher{CSS: "meta[name=display]"}},
		}}
		seen := guide.Seen{Place: "page", Supported: true, Current: i, Steps: map[string]guide.StepSeen{
			step.ID: {Readings: map[string]guide.ReadingSeen{tc.reading: {Known: true, Count: tc.count}}, DoneHolds: []bool{true, true, true}},
		}}
		p := planPage(recipe, seen, testValues(), nil, nil)
		probe := p.byLocator[matcherKey(step.Read[tc.reading].Control, false)]
		reply := probeReplies(p.probes, func(n *pageProbe) int {
			switch {
			case n == probe:
				return tc.count
			case n.Matcher.CSS == "meta[name=display]":
				return 0
			default:
				return 1
			}
		})
		report := p.report(reply, nil)
		if got := reportPart(t, report, tc.name); got.Verdict != "ok" || got.LookedFor != "" || slices.Contains(p.outline, probe.ID) {
			t.Errorf("count reading treated as an exact match: %+v", got)
		}
		for i, rule := range recipe.Scrub.Collect {
			probe := p.byLocator[matcherKey(rule.Control, true)]
			part := reportPart(t, report, []string{"Scrub rule 1", "Scrub rule 2"}[i])
			if !probe.Whole || probe.Words || *part.Found != 1-i || part.LookedFor != "" || part.Verdict != "ok" {
				t.Errorf("scrub rule count: %+v", part)
			}
		}
	}
}

func TestTheShownStepWhenAllAreDone(t *testing.T) {
	recipe := reportRecipe(t, "form")
	seen := formSeen()
	seen.Current = -1
	seen.Steps["name-expiry"] = guide.StepSeen{Done: true}
	seen.Steps["permissions"] = guide.StepSeen{Done: true}
	p := planPage(recipe, seen, testValues(), nil, nil)
	got := p.report(probeReplies(p.probes, func(*pageProbe) int { return 1 }), nil)
	if got.Line != "Step 3 “Permissions” is done on this page." || len(got.Parts) < 2 || got.Parts[0].Name != "Permissions" {
		t.Fatalf("wrong completed step: %+v", got)
	}
}

func TestTheNextActionIsOutlinedWhenOffered(t *testing.T) {
	recipe := reportRecipe(t, "form")
	for _, offers := range []bool{false, true} {
		seen := guide.Seen{Place: "page", Supported: true, Current: 3, Offers: offers}
		p := planPage(recipe, seen, testValues(), nil, nil)
		probe := p.byLocator[matcherKey(recipe.Steps[3].Next.Control, false)]
		got := p.report(probeReplies(p.probes, func(*pageProbe) int { return 1 }), nil)
		index := slices.IndexFunc(got.Parts, func(part pagePart) bool { return slices.Contains(part.Roles, "Next") })
		if index < 0 {
			t.Fatalf("no next action: %+v", got)
		}
		part := got.Parts[index]
		want := "The guide offers this action after the step's fields are done."
		if offers {
			want = "Press this on the page."
		}
		if !slices.Contains(p.outline, probe.ID) || probe.OutlineMany == offers ||
			part.Name != "Generate token" || part.Found == nil || *part.Found != 1 || part.Action != want {
			t.Errorf("offers %t: probe %+v, part %+v", offers, probe, part)
		}
	}
}

func TestASelectionMustMatchTheFillToBeSetCorrectly(t *testing.T) {
	recipe := reportRecipe(t, "form")
	for _, choice := range []string{"selected", "all"} {
		seen := guide.Seen{Place: "page", Supported: true, Current: -1, Steps: map[string]guide.StepSeen{
			"repository-access": {Done: true, DoneHolds: []bool{true}, Readings: map[string]guide.ReadingSeen{
				"access": {Known: true, Selection: choice},
			}},
		}}
		plan := planPage(recipe, seen, testValues(), nil, nil)
		report := plan.report(probeReplies(plan.probes, func(*pageProbe) int { return 1 }), nil)
		i := slices.IndexFunc(report.Parts, func(part pagePart) bool { return slices.Contains(part.Roles, "Fills") })
		if i < 0 {
			t.Fatal("no Repository access fill")
		}
		part := report.Parts[i]
		if part.Set != (choice == "all") || part.Choice == "" {
			t.Errorf("choice %q: %+v", choice, part)
		}
	}
}

func TestCountingTheNextButtonDoesNotRequireOneMatch(t *testing.T) {
	recipe := reportRecipe(t, "form")
	step := recipe.Steps[3]
	for _, count := range []int{0, 2} {
		done := count == 0
		seen := guide.Seen{Place: "page", Supported: true, Current: 3, Offers: !done, Steps: map[string]guide.StepSeen{
			step.ID: {Done: done, DoneHolds: []bool{done}, Readings: map[string]guide.ReadingSeen{
				"button": {Known: true, Count: count},
			}},
		}}
		if done {
			seen.Current = -1
		}
		plan := planPage(recipe, seen, testValues(), nil, nil)
		probe := plan.byLocator[matcherKey(step.Next.Control, false)]
		reply := probeReplies(plan.probes, func(p *pageProbe) int {
			if p == probe {
				return count
			}
			return 1
		})
		got := plan.report(reply, nil)
		read := false
		for _, part := range got.Parts {
			if slices.Contains(part.Roles, "Reads") {
				read = true
				if part.Found == nil || *part.Found != count || part.Read == "" ||
					part.Verdict == "none" || part.Verdict == "many" || part.LookedFor != "" {
					t.Errorf("a valid count of %d was reported as a broken locator: %+v", count, part)
				}
			}
			if done && slices.Contains(part.Roles, "Next") && part.LookedFor != "" {
				t.Errorf("the done step still requires a button: %+v", part)
			}
		}
		if !read {
			t.Errorf("missing reading for a count of %d", count)
		}
	}
}

func TestCountingAFillControlDoesNotRequireOneMatch(t *testing.T) {
	recipe := reportRecipe(t, "wizard")
	step := recipe.Steps[0]
	control := step.Fill[0].Control
	step.Read["name"] = &guide.Reading{Kind: guide.ReadCount, Control: control}
	step.Done = []*guide.Condition{{Reading: "name", Op: guide.OpEquals, Value: 1}}
	seen := guide.Seen{Place: "page", Supported: true, Current: 0, Steps: map[string]guide.StepSeen{
		step.ID: {DoneHolds: []bool{false}, Readings: map[string]guide.ReadingSeen{"name": {Known: true, Count: 2}}},
	}}
	plan := planPage(recipe, seen, testValues(), nil, nil)
	probe := plan.byLocator[matcherKey(control, false)]
	got := plan.report(probeReplies(plan.probes, func(p *pageProbe) int {
		if p == probe {
			return 2
		}
		return 1
	}), nil)
	fill := reportPart(t, got, "Name")
	read := reportPart(t, got, locatorWords(control))
	if fill.Verdict != "many" || fill.Read != "" || fill.LookedFor == "" ||
		read.Verdict != "differs" || read.Read != "2" || read.LookedFor != "" {
		t.Fatalf("a successful count and an ambiguous fill were conflated: %+v", got)
	}
}

func TestTheTokenRowHasNoWords(t *testing.T) {
	recipe := reportRecipe(t, "form")
	seen := guide.Seen{Place: "page", Supported: true, Current: 4}
	p := planPage(recipe, seen, testValues(), nil, nil)
	tokenProbe := p.byLocator[matcherKey(recipe.Steps[4].Token, false)]
	report := p.report(probeReplies(p.probes, func(*pageProbe) int { return 1 }), nil)
	token := reportPart(t, report, "Token field")
	if tokenProbe.Words || *token.Found != 1 || token.Action != "The studio reads no token." || token.Read != "" || token.Wants != "" {
		t.Fatalf("token probe %+v, part %+v", tokenProbe, token)
	}
}

func TestAHiddenName(t *testing.T) {
	personal := []Personal{{Kind: "login", Value: "fixture-marked-login", Placeholder: "login-placeholder"}}
	p := planPage(reportRecipe(t, "form"), formSeen(), testValues(), personal, nil)
	for _, tc := range []struct {
		name, want string
		hidden     []string
	}{
		{"fixture-marked-login", "(hidden)", nil},
		{"fixture@example.org", "(hidden)", nil},
		{"ghp_" + strings.Repeat("0", 36), "(hidden)", nil},
		{"Signed in as login-placeholder", "(hidden: login)", []string{"login"}},
		{"login-placeholder", "(hidden)", nil},
		{"Renamed field", "Renamed field", nil},
	} {
		probe := p.byLocator[matcherKey(&guide.Matcher{Label: "Token name"}, false)]
		reply := probeReplies(p.probes, func(*pageProbe) int { return 1 })
		found := reply[probe.ID]
		role := "textbox"
		found.Words = []wordReply{{Role: &role, Name: &tc.name, Hidden: tc.hidden}}
		reply[probe.ID] = found
		data, _ := json.Marshal(map[string]any{"page": "ok", "probes": reply})
		checked := inspectReply(data, p.probes, personal)
		got := p.report(checked, personal)
		if strings.HasPrefix(tc.want, "(hidden") {
			if part := reportPart(t, got, "Name"); part.Hidden != tc.want {
				t.Errorf("redaction status %q, want %q", part.Hidden, tc.want)
			}
		} else {
			part := reportPart(t, got, "Name")
			if part.Hidden != "" || strings.Contains(part.Name, tc.want) {
				t.Errorf("the page name replaced the recipe label: %+v", part)
			}
		}
		encoded, _ := json.Marshal(got)
		captureprobes.AssertFixtureAbsent(t, "inspect/panel-name", string(encoded))
	}
}

func TestFileOnlyConstructs(t *testing.T) {
	for _, tc := range []struct {
		recipe, step string
		notes        []string
	}{
		{"review", "expiry", []string{"the element with ID “expires” meets this check: before", "does not pass"}},
		{"review", "repositories", []string{"inside the list", "CSS selector"}},
		{"menus", "expiry", []string{"Chooses “Custom”, then types the date"}},
		{"menus", "permissions", []string{"The page adds Metadata: Read-only by itself"}},
		{"form", "name-expiry", []string{"can set this field from “name” in the opening address", "The page cannot confirm where the value came from"}},
	} {
		r := reportRecipe(t, tc.recipe)
		i := slices.IndexFunc(r.Steps, func(step *guide.Step) bool { return step.ID == tc.step })
		step := r.Steps[i]
		var readings []string
		for name, rule := range step.Read {
			if rule.Kind == guide.ReadCount {
				readings = append(readings, name)
			}
		}
		if len(readings) > 0 {
			slices.Sort(readings)
			step.Done = append(step.Done, &guide.Condition{Reading: readings[0], Op: guide.OpAtLeast, Value: 1})
			tc.notes = append(tc.notes, "at least 1")
		}
		p := planPage(r, guide.Seen{Place: "page", Supported: true, Current: i}, testValues(), nil, nil)
		report := p.report(probeReplies(p.probes, func(*pageProbe) int { return 1 }), nil)
		var notes []string
		for _, part := range report.Parts {
			notes = append(notes, part.Notes...)
		}
		for _, want := range tc.notes {
			if !slices.ContainsFunc(notes, func(note string) bool { return strings.Contains(note, want) && strings.Contains(note, fileEdit) }) {
				t.Errorf("%s/%s: no %q in %v", tc.recipe, tc.step, want, notes)
			}
		}
	}
}
