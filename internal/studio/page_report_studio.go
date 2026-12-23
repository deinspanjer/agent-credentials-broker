//go:build studio

package studio

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/deinspanjer/agent-credentials-broker/internal/guide"
	"golang.org/x/text/language"
	"golang.org/x/text/language/display"
)

type pageWindow interface {
	Window
	Seen() guide.Seen
}

type playWindow interface {
	pageWindow
	TrackPlay(bool)
	TakePlayReads(uint64) []guide.PlayRead
	Expect(string)
	OfferStepRepair(revision uint64, step string, available bool)
}

type pageView struct {
	Page     *pageReport `json:"page,omitempty"`
	Play     *playView   `json:"play,omitempty"`
	PagePath string      `json:"pagePath,omitempty"`
}

func (v *pageView) namePage(address, site string, tools *pageTools) {
	if v.Page == nil {
		return
	}
	u, err := url.Parse(address)
	if err != nil || u.Host == "" {
		return
	}
	path := u.EscapedPath()
	if path == "" {
		path = "/"
	}
	if pageSite, err := addressSite(address); err == nil && pageSite != site {
		path = u.Host + path
	}
	personal := tools.personal(site)
	if placeholderPattern.MatchString(path) || len(inspectText("", path, personal, addressField)) != 0 ||
		len(inspectText("", path, personal, locatorField)) != 0 {
		path = "(hidden)"
	}
	v.PagePath = path
}

type pageReport struct {
	Line      string     `json:"line"`
	State     string     `json:"state,omitempty"`
	Step      int        `json:"step,omitempty"`
	Title     string     `json:"title,omitempty"`
	ByHand    string     `json:"byHand,omitempty"`
	Done      bool       `json:"done,omitempty"`
	CanFill   bool       `json:"canFill,omitempty"`
	Stopped   bool       `json:"stopped,omitempty"`
	Parts     []pagePart `json:"parts,omitempty"`
	Discarded bool       `json:"discarded,omitempty"`
	Notice    string     `json:"notice,omitempty"`
	step      *guide.Step
}

type pagePart struct {
	Name         string         `json:"name"`
	Kind         string         `json:"kind"`
	Roles        []string       `json:"roles,omitempty"`
	Hidden       string         `json:"hidden,omitempty"`
	Found        *int           `json:"found,omitempty"`
	Scope        *int           `json:"scope,omitempty"`
	Read         string         `json:"read,omitempty"`
	Wants        string         `json:"wants,omitempty"`
	Verdict      string         `json:"verdict,omitempty"`
	LookedFor    string         `json:"lookedFor,omitempty"`
	Notes        []string       `json:"notes,omitempty"`
	Action       string         `json:"action,omitempty"`
	Names        []string       `json:"names,omitempty"`
	Point        string         `json:"point,omitempty"`
	Repaired     bool           `json:"repaired,omitempty"`
	PointAdvice  string         `json:"pointAdvice,omitempty"`
	Selector     string         `json:"selector,omitempty"`
	Choice       string         `json:"choice,omitempty"`
	NextCount    bool           `json:"nextCount,omitempty"`
	Unnamed      bool           `json:"unnamed,omitempty"`
	Set          bool           `json:"set,omitempty"`
	FillIssue    *fillIssue     `json:"fillIssue,omitempty"`
	Repair       *repairDetails `json:"repair,omitempty"`
	Ambiguous    bool           `json:"ambiguous,omitempty"`
	Outlined     bool           `json:"outlined,omitempty"`
	LocatorIssue string         `json:"locatorIssue,omitempty"`
	locator      *guide.Matcher
}

type fillIssue struct {
	Reason guide.FillStopReason `json:"reason"`
	Option string               `json:"option,omitempty"`
}

type inspectRequest struct {
	Call     string       `json:"call"`
	Origin   string       `json:"origin"`
	Address  string       `json:"address"`
	Revision string       `json:"revision"`
	Personal []Personal   `json:"personal,omitempty"`
	Probes   []*pageProbe `json:"probes"`
	Outline  []string     `json:"outline"`
}

type pageProbe struct {
	ID             string         `json:"id"`
	Matcher        *guide.Matcher `json:"matcher"`
	Words          bool           `json:"words"`
	Whole          bool           `json:"whole,omitempty"`
	OutlineMany    bool           `json:"outlineMany,omitempty"`
	PrivateSources []string       `json:"privateSources,omitempty"`
}

type partPlan struct {
	probe   *pageProbe
	view    pagePart
	one     bool
	token   bool
	offered bool
	read    bool
}

type probeKey struct {
	json  string
	whole bool
}

type pagePlan struct {
	line      string
	state     string
	title     string
	number    int
	stepDone  bool
	canFill   bool
	fillStop  guide.FillStop
	discarded bool
	probes    []*pageProbe
	byLocator map[probeKey]*pageProbe
	outline   []string
	parts     []*partPlan
	step      *guide.Step
}

const (
	pageLoading   = "Reading the page…"
	pageNotLoaded = "No page has loaded yet."
	pageOutside   = "This page is on another site. The guide reads nothing here."
	pageUnread    = "The studio could not read this page."
)

func pageLine(recipe *guide.Recipe, seen guide.Seen) (string, int) {
	switch {
	case seen.Place == "outside":
		return pageOutside, -1
	case seen.Place == "elsewhere":
		return "", -1
	case seen.Place == "noDocument":
		return pageNotLoaded, -1
	case seen.Discarded != nil:
		return "The guide discarded the page's reply: " + discardWords(recipe, seen.Discarded), -1
	case seen.Place != "page":
		return pageLoading, -1
	case !seen.Supported:
		if seen.Lang == "" {
			return "The page did not say what language it uses.", -1
		}
		if tag, err := language.Parse(seen.Lang); err == nil && tag != language.Und {
			if name := display.English.Languages().Name(tag); name != "" {
				return "This page is in " + name + ", which the recipe does not support.", -1
			}
		}
		return "The recipe does not support this page’s language.", -1
	}
	for _, state := range recipe.States {
		if slices.Contains(seen.States, state.ID) {
			return "This page shows “" + state.Label + "”.", -1
		}
	}
	if i := seen.Current; i >= 0 && i < len(recipe.Steps) {
		return fmt.Sprintf("The guide above the page shows step %d “%s”.", i+1, recipe.Steps[i].Label), i
	}
	for i := len(recipe.Steps) - 1; i >= 0; i-- {
		if _, recognized := seen.Steps[recipe.Steps[i].ID]; recognized {
			return fmt.Sprintf("Step %d “%s” is done on this page.", i+1, recipe.Steps[i].Label), i
		}
	}
	return "The guide above the page shows no open step.", -1
}

func discardWords(recipe *guide.Recipe, discard *guide.Discard) string {
	switch discard.Reason {
	case guide.DiscardFailed:
		return "The page script failed on this page."
	case guide.DiscardLanguage:
		return "The page did not report a valid language."
	case guide.DiscardState:
		return "The reply names an interruption that the recipe lacks, or one twice."
	case guide.DiscardStep:
		return "The reply names a step that the recipe lacks."
	case guide.DiscardReading, guide.DiscardValue:
		i := slices.IndexFunc(recipe.Steps, func(step *guide.Step) bool { return step.ID == discard.Step })
		if i >= 0 {
			if discard.Reason == guide.DiscardReading {
				return fmt.Sprintf("The page reported a check that step %d does not define.", i+1)
			}
			if _, known := recipe.Steps[i].Read[discard.Reading]; known {
				return fmt.Sprintf("The page reported a value of the wrong type for a check in step %d.", i+1)
			}
		}
	}
	return "The reply is not in the form that the guide reads."
}

func matcherKey(m *guide.Matcher, whole bool) probeKey {
	data, _ := json.Marshal(m)
	return probeKey{string(data), whole}
}

func (p *pagePlan) probe(m *guide.Matcher, words, whole bool) *pageProbe {
	key := matcherKey(m, whole)
	if probe := p.byLocator[key]; probe != nil {
		probe.Words = probe.Words && words
		return probe
	}
	probe := &pageProbe{ID: "p" + strconv.Itoa(len(p.probes)+1), Matcher: m, Words: words, Whole: whole}
	p.probes = append(p.probes, probe)
	p.byLocator[key] = probe
	if m.Within != nil && !whole {
		p.probe(m.Within, true, false)
	}
	return probe
}

func (p *pagePlan) protect(rule *guide.Collect) {
	probe := p.probe(rule.Control, false, true)
	attribute := strings.ToLower(rule.Attribute)
	if !slices.Contains(probe.PrivateSources, attribute) {
		probe.PrivateSources = append(probe.PrivateSources, attribute)
	}
}

func planPage(recipe *guide.Recipe, seen guide.Seen, values guide.Values, personal []Personal, expected *guide.Step) pagePlan {
	line, index := pageLine(recipe, seen)
	p := pagePlan{line: line, state: seen.Place, canFill: seen.CanFill, discarded: seen.Discarded != nil, byLocator: make(map[probeKey]*pageProbe)}
	if seen.FillStop != nil {
		p.fillStop = *seen.FillStop
	}
	if seen.Place == "page" {
		switch {
		case p.discarded || !seen.Supported:
			p.state = "unavailable"
		case index < 0:
			p.state = "between"
			for _, state := range recipe.States {
				if slices.Contains(seen.States, state.ID) {
					p.state, p.title = "interruption", state.Label
					break
				}
			}
		}
	}
	for _, state := range recipe.States {
		p.probe(state.Recognize, true, false)
	}
	for _, step := range recipe.Steps {
		p.probe(step.Recognize, true, false)
		if step.Token != nil {
			p.probe(step.Token, false, false)
		}
	}
	for _, rule := range SiteRules(strings.TrimPrefix(recipe.Origin, "https://")) {
		p.protect(rule)
	}
	if recipe.Scrub != nil {
		for _, rule := range recipe.Scrub.Collect {
			p.protect(rule)
		}
	}
	if expected != nil && (index < 0 || recipe.Steps[index] != expected) {
		for _, fill := range expected.Fill {
			p.probe(fill.Control, true, false)
		}
		for _, key := range slices.Sorted(maps.Keys(expected.Read)) {
			p.probe(expected.Read[key].Control, true, false)
		}
		if expected.Next != nil {
			p.probe(expected.Next.Control, true, false)
		}
	}
	if index < 0 {
		return p
	}

	step := recipe.Steps[index]
	p.step, p.number, p.title, p.state = step, index+1, step.Label, "step"
	seenStep := seen.Steps[step.ID]
	p.stepDone = seenStep.Done || seen.Current != index
	type partKey struct {
		id  string
		one bool
	}
	parts := map[partKey]*partPlan{}
	add := func(locator *guide.Matcher, name, kind, role string, one, whole bool) *partPlan {
		probe := p.probe(locator, true, whole)
		// A count can read any number of elements even when a fill or a
		// next action on the same locator needs exactly one.
		key := partKey{probe.ID, one}
		part := parts[key]
		if part == nil {
			part = &partPlan{probe: probe, one: one, view: pagePart{
				Name: name, Kind: kind, Unnamed: name == "", Notes: locatorNotes(locator, personal),
			}}
			parts[key] = part
			p.parts = append(p.parts, part)
		} else if name != "" && !strings.EqualFold(name, part.view.Name) && !slices.Contains(part.view.Names, name) {
			part.view.Names = append(part.view.Names, name)
		}
		if !slices.Contains(part.view.Roles, role) {
			part.view.Roles = append(part.view.Roles, role)
		}
		return part
	}
	alreadyRead := map[string]bool{}
	readingNeedsOne := func(rule *guide.Reading) bool {
		_, list := values.StudioValue(rule.App).([]string)
		return rule.Kind != guide.ReadCount && !list
	}
	addReading := func(part *partPlan, name string) {
		if alreadyRead[name] {
			return
		}
		alreadyRead[name] = true
		if !slices.Contains(part.view.Roles, "Reads") {
			part.view.Roles = append(part.view.Roles, "Reads")
		}
		rule := step.Read[name]
		read := seenStep.Readings[name]
		nextCount := rule.Kind == guide.ReadCount && step.Next != nil &&
			matcherKey(rule.Control, false) == matcherKey(step.Next.Control, false)
		part.view.NextCount = nextCount && (!part.read || part.view.NextCount)
		part.read = true
		part.view.Read = joinParts(part.view.Read, readingWords(rule, read, values))
		for i, condition := range step.Done {
			if condition.Reading != name {
				continue
			}
			wanted := conditionWords(rule, condition, values)
			part.view.Wants = joinParts(part.view.Wants, wanted)
			holds := i < len(seenStep.DoneHolds) && seenStep.DoneHolds[i]
			if !holds && part.view.Verdict != "differs" {
				if awaitsValue(rule, read, condition, values) {
					part.view.Verdict = "pending"
				} else {
					part.view.Verdict = "differs"
				}
			}
			if condition.Value != nil && condition.Op == guide.OpEquals && !condition.Not && rule.Kind != guide.ReadCount {
				part.view.Notes = append(part.view.Notes, "To change when the step is done, edit the recipe file, then press Take in.")
			} else if condition.Value != nil || rule.Kind == guide.ReadCount {
				part.view.Notes = append(part.view.Notes, "Completion check: "+wanted+" ("+holdsWords(holds)+"). "+fileEdit)
			}
		}
	}
	add(step.Recognize, step.Label, matcherKind(step.Recognize, "element"), "Marker", true, false)
	for _, fill := range step.Fill {
		kind := "field"
		switch fill.Set {
		case guide.SetOption:
			kind = "menu"
		case guide.SetCheck:
			kind = "checkbox"
		}
		part := add(fill.Control, fill.Label, matcherKind(fill.Control, kind), "Fills", true, false)
		reading := step.Read[fill.Reading]
		if p.fillStop.Step == step.ID && p.fillStop.Field == fill.Field && (&p.fillStop).Repairable() {
			part.view.FillIssue = &fillIssue{Reason: p.fillStop.Reason, Option: p.fillStop.Option}
		}
		read := seenStep.Readings[fill.Reading]
		part.view.Choice = reading.Options[read.Selection]
		part.view.Set = fillMatchesReading(fill, reading, read, values, part.view.Choice)
		if readingNeedsOne(reading) && matcherKey(fill.Control, false) == matcherKey(reading.Control, false) {
			addReading(part, fill.Reading)
		}
		if fill.Set == guide.SetDate && fill.Option != "" {
			part.view.Notes = append(part.view.Notes, "Chooses “"+fill.Option+"”, then types the date. "+fileEdit)
		}
		for _, preset := range step.Preset {
			if preset.Fill == fill.Field {
				part.view.Notes = append(part.view.Notes, fmt.Sprintf("The guide can set this field from %s in the opening address. The page cannot confirm where the value came from. %s",
					literal(preset.Parameter), fileEdit))
			}
		}
	}
	added := map[string]bool{}
	for _, item := range step.Added {
		added[item.Reading] = true
	}
	for _, name := range slices.Sorted(maps.Keys(step.Read)) {
		if alreadyRead[name] || added[name] {
			continue
		}
		rule := step.Read[name]
		part := add(rule.Control, "", "", "Reads", readingNeedsOne(rule), false)
		addReading(part, name)
	}
	for _, item := range step.Added {
		rule := step.Read[item.Reading]
		part := add(rule.Control, item.Label, matcherKind(rule.Control, "field"), "Reads", readingNeedsOne(rule), false)
		addReading(part, item.Reading)
		label := strings.TrimSuffix(item.Label, ", added by the page")
		part.view.Notes = append(part.view.Notes, "The page adds "+label+" by itself. "+fileEdit)
	}

	var offered string
	if next := step.Next; next != nil {
		open := seen.Current == index
		part := add(next.Control, next.Label, matcherKind(next.Control, "button"), "Next", open, false)
		for i, condition := range next.When {
			reading := step.Read[condition.Reading]
			want := conditionWords(reading, condition, values)
			holds := i < len(seenStep.WhenHolds) && seenStep.WhenHolds[i]
			control := safePointText(locatorWords(reading.Control), personal)
			part.view.Notes = append(part.view.Notes, "The guide offers this action only if "+control+" meets this check: "+want+" ("+holdsWords(holds)+"). "+fileEdit)
		}
		if next.AfterFill {
			part.view.Notes = append(part.view.Notes, "The guide offers this action only after it fills a field on this page. The page cannot confirm who filled the field. "+fileEdit)
		}
		switch {
		case seen.Offers && open:
			offered = part.probe.ID
			part.offered = true
		case open && len(next.When) == 0 && !next.AfterFill:
			part.view.Action = "The guide offers this action after the step's fields are done."
		}
	}
	if step.Token != nil {
		part := add(step.Token, "Token field", "field", "Token", true, false)
		part.probe.Words = false
		part.token = true
		part.view = pagePart{Name: "Token field", Kind: "field", Roles: []string{"Token"}, Action: "The studio reads no token."}
	}
	if recipe.Scrub != nil {
		for i, rule := range recipe.Scrub.Collect {
			part := add(rule.Control, fmt.Sprintf("Scrub rule %d", i+1), "element", "Scrub", false, true)
			from := safePointText(locatorWords(rule.Control), personal)
			pattern := ""
			if rule.Pattern != "" {
				pattern = " with a pattern"
			}
			part.view.Notes = []string{fmt.Sprintf("Scrub rule %d collects %s from %s%s. %s",
				i+1, kindWords(rule.Kind), from, pattern, fileEdit)}
		}
	}
	for _, part := range p.parts {
		if part.probe.ID == offered || part.one {
			part.probe.OutlineMany = part.probe.ID != offered
			if !slices.Contains(p.outline, part.probe.ID) {
				p.outline = append(p.outline, part.probe.ID)
			}
		}
	}
	return p
}

// A completion check can accept any set value. Only a reading that
// confirms the fill's actual value justifies saying it is set correctly.
func fillMatchesReading(fill *guide.Fill, reading *guide.Reading, read guide.ReadingSeen, values guide.Values, choice string) bool {
	if !read.Known {
		return false
	}
	switch fill.Set {
	case guide.SetText:
		return reading.Kind == guide.ReadMatch && reading.App == fill.App && read.Equal
	case guide.SetOption:
		expected := fill.Option
		if expected == "" {
			key, _ := values.StudioValue(fill.App).(string)
			expected = fill.Options[key]
		}
		return reading.Kind == guide.ReadSelection && choice != "" && choice == expected
	case guide.SetCheck:
		return reading.Kind == guide.ReadSet && read.Set
	case guide.SetDate:
		expected, _ := values.StudioValue(fill.App).(string)
		return reading.Kind == guide.ReadDate && read.Date != "" && read.Date == expected
	}
	return false
}

func (p pagePlan) playMarkers(recipe *guide.Recipe, probes map[string]probeReply, personal []Personal, values guide.Values) map[*guide.Step]playMarker {
	markers := make(map[*guide.Step]playMarker, len(recipe.Steps))
	for _, step := range recipe.Steps {
		probe := p.byLocator[matcherKey(step.Recognize, false)]
		result := probes[probe.ID]
		scope := p.scopeCount(step.Recognize, probes)
		markers[step] = playMarker{
			LookedFor: safePointText(locatorWords(step.Recognize), personal),
			Found:     result.Count,
			Scope:     scope,
			Ambiguous: scope != nil && *scope > 1 || result.Ambiguous != nil && *result.Ambiguous,
			partName:  safePointText(pointingPart(step, step.Recognize, values).name, personal),
		}
	}
	return markers
}

func (p pagePlan) scopeCount(m *guide.Matcher, probes map[string]probeReply) *int {
	var missing *int
	for scope := m.Within; scope != nil; scope = scope.Within {
		if probe := p.byLocator[matcherKey(scope, false)]; probe != nil {
			result := probes[probe.ID]
			if result.Count != nil {
				if *result.Count > 1 {
					return result.Count
				}
				if *result.Count == 0 {
					missing = result.Count
				}
			}
		}
	}
	return missing
}

func joinParts(first, next string) string {
	if first == "" {
		return next
	}
	return first + "; " + next
}

func holdsWords(holds bool) string {
	if holds {
		return "passes"
	}
	return "does not pass"
}

func matcherKind(m *guide.Matcher, fallback string) string {
	if kind := roleKind(m.Role); kind != "element" {
		return kind
	}
	return fallback
}

func roleKind(role string) string {
	switch role {
	case "textbox":
		return "field"
	case "combobox", "menu":
		return "menu"
	case "list", "listbox":
		return "list"
	case "option", "radio", "menuitemradio", "menuitem", "tab":
		return "choice"
	case "checkbox", "switch", "menuitemcheckbox":
		return "checkbox"
	case "button", "link", "heading", "group", "form":
		return role
	case "dialog", "alertdialog", "region", "radiogroup":
		return "group"
	}
	return "element"
}

func kindWords(kind string) string {
	switch kind {
	case "login", "name", "repository", "token":
		return kind
	case "org":
		return "organization"
	case "id":
		return "ID"
	case "tokenname":
		return "token name"
	case "tokendescription":
		return "token description"
	case "email":
		return "email address"
	case "ip":
		return "IP address"
	case "session":
		return "session value"
	default:
		return "personal value"
	}
}

type probeReply struct {
	Count     *int        `json:"count"`
	Ambiguous *bool       `json:"ambiguous"`
	Words     []wordReply `json:"words"`
}

type wordReply struct {
	Role      *string  `json:"role"`
	Name      *string  `json:"name"`
	Hidden    []string `json:"hidden"`
	redaction string
}

func inspectReply(data []byte, probes []*pageProbe, personal []Personal) map[string]probeReply {
	var reply struct {
		Page   string                `json:"page"`
		Probes map[string]probeReply `json:"probes"`
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if dec.Decode(&reply) != nil || dec.Decode(&struct{}{}) != io.EOF || reply.Page != "ok" || len(reply.Probes) != len(probes) {
		return nil
	}
	for _, probe := range probes {
		result := reply.Probes[probe.ID]
		if result.Count == nil || *result.Count < 0 || *result.Count > 100 || result.Ambiguous == nil ||
			result.Words == nil || len(result.Words) > min(3, *result.Count) || !probe.Words && len(result.Words) > 0 {
			return nil
		}
		for i := range result.Words {
			word := &result.Words[i]
			if word.Name == nil || word.Role == nil || utf8.RuneCountInString(*word.Name) > 80 {
				return nil
			}
			if len(inspectText("", *word.Name, personal, locatorField)) > 0 {
				word.redaction = "(hidden)"
			} else if len(word.Hidden) > 0 {
				var kinds []string
				for _, kind := range word.Hidden {
					label := kindWords(kind)
					if !slices.Contains(kinds, label) {
						kinds = append(kinds, label)
					}
				}
				word.redaction = "(hidden: " + strings.Join(kinds, ", ") + ")"
			} else if placeholderPattern.MatchString(*word.Name) {
				word.redaction = "(hidden)"
			}
			if word.redaction != "" {
				*word.Name = ""
			}
		}
	}
	return reply.Probes
}

func (p pagePlan) report(probes map[string]probeReply, personal []Personal) *pageReport {
	report := &pageReport{Line: p.line, State: p.state, Step: p.number, Title: safePointText(p.title, personal),
		Done: p.stepDone, Discarded: p.discarded, step: p.step}
	if p.step != nil {
		report.ByHand = safePointText(p.step.ByHand, personal)
		report.CanFill = p.canFill && !p.stepDone && probes != nil
		report.Stopped = p.fillStop.Step == p.step.ID
	}
	if probes == nil && p.step != nil {
		report.Notice = pageUnread
	}
	for _, part := range p.parts {
		view := part.view
		view.Selector = safePointText(locatorWords(part.probe.Matcher), personal)
		switch {
		case slices.Contains(view.Notes, personalLocatorNote):
			view.LocatorIssue = "personal"
		case slices.Contains(view.Notes, numberLocatorNote):
			view.LocatorIssue = "account"
		}
		if !part.probe.Whole && (part.one || slices.Contains(view.Roles, "Next")) {
			view.locator = part.probe.Matcher
		}
		if probes == nil {
			if view.Verdict == "pending" {
				view.Verdict = "differs"
			}
			if view.Read != "" && view.Verdict == "" {
				view.Verdict = "ok"
			}
		} else {
			found := probes[part.probe.ID]
			view.Found = found.Count
			view.Scope = p.scopeCount(part.probe.Matcher, probes)
			ambiguous := *found.Ambiguous || view.Scope != nil && *view.Scope > 1
			view.Ambiguous = ambiguous
			view.Outlined = part.one && *found.Count > 1
			if *found.Count == 1 && !ambiguous && len(found.Words) > 0 && !part.token {
				word := found.Words[0]
				view.Hidden = word.redaction
				if view.Unnamed && *word.Name != "" {
					view.Name = strings.TrimSuffix(*word.Name, " *")
				}
				view.Kind = roleKind(*word.Role)
			}
			switch {
			case part.one && (ambiguous || *found.Count > 1):
				view.Verdict = "many"
			case part.one && *found.Count == 0:
				view.Verdict = "none"
			case view.Verdict == "pending" && (!part.one || *found.Count != 1):
				view.Verdict = "differs"
			case view.Verdict == "":
				view.Verdict = "ok"
			}
			if part.offered && *found.Count == 1 && !ambiguous {
				view.Action = "Press this on the page."
			}
			if view.Verdict == "none" || view.Verdict == "many" {
				locator := "the token field"
				if !part.token {
					locator = safePointText(locatorWords(part.probe.Matcher), personal)
				}
				if ambiguous {
					view.LookedFor = "Looked for " + locator + ". " + containerRepair(*found.Count == 0)
				} else {
					view.LookedFor = locatorRepair(locator, view.Verdict == "none")
				}
				if slices.Contains(view.Roles, "Next") && !part.probe.OutlineMany && part.one {
					view.Action = "The guide needs exactly one match for this action."
				}
			}
		}
		// Already-scrubbed page names are checked by inspectReply. The
		// fallback words can come from a file opened directly from guides/.
		if view.Name == "" {
			view.Name = view.Selector
		}
		view.Name = safePointText(view.Name, personal)
		view.Read = safePointText(view.Read, personal)
		view.Wants = safePointText(view.Wants, personal)
		view.Action = safePointText(view.Action, personal)
		view.Names = safePartTexts(view.Names, personal)
		view.Notes = safePartTexts(view.Notes, personal)
		view.Choice = safePointText(view.Choice, personal)
		if view.FillIssue != nil {
			issue := *view.FillIssue
			issue.Option = safePointText(issue.Option, personal)
			view.FillIssue = &issue
		}
		report.Parts = append(report.Parts, view)
	}
	return report
}

func safePartTexts(texts []string, personal []Personal) []string {
	result := slices.Clone(texts)
	for i, text := range result {
		result[i] = safePointText(text, personal)
	}
	return result
}
