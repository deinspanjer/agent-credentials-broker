//go:build studio

package studio

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/deinspanjer/agent-credentials-broker/internal/guide"
)

type pointJob string

const (
	pointDateOption pointJob = "dateOption"
	pointChoose     pointJob = "choose"
	pointCheck      pointJob = "check"
	pointText       pointJob = "text"
	pointDate       pointJob = "date"
	pointNext       pointJob = "next"
	pointToken      pointJob = "token"
	pointSet        pointJob = "set"
	pointRead       pointJob = "read"
	pointMarker     pointJob = "marker"
)

var pointJobOrder = []pointJob{
	pointDateOption, pointChoose, pointCheck, pointText, pointDate, pointNext, pointToken, pointSet, pointRead, pointMarker,
}

var pointKinds = map[pointJob]string{
	pointDateOption: "a menu that shows a date field",
	pointChoose:     "a menu or a group of choices",
	pointCheck:      "a checkbox or a choice",
	pointText:       "a text field",
	pointDate:       "a date field",
	pointNext:       "a button or a link",
	pointSet:        "a field, a checkbox, or a list",
	pointToken:      "a field or a piece of text",
	pointRead:       "a field or a piece of text",
	pointMarker:     "a form or a heading",
}

var shapeWords = map[string]string{
	"formField": "its name within its form", "field": "its name",
	"formNameValue": "its name and value within its form", "nameValue": "its name and value",
	"id": "its ID", "testId": "its test ID", "link": "its link target", "form": "its form's action", "submit": "its form's action",
	"label": "its label", "text": "its text",
}

const (
	noPointLocator   = "The guide has no reliable way to find that control."
	reasonPersonal   = "It contains a personal value from this session."
	reasonNumber     = "It names one account or token by its number."
	reasonBadShape   = "The studio does not write this kind of selector."
	reasonRecipeLeak = "It contains text that a recipe must not keep."
)

type pointCandidate struct {
	Shape     string         `json:"shape"`
	Held      string         `json:"held,omitempty"`
	Matcher   *guide.Matcher `json:"matcher,omitempty"`
	Count     *int           `json:"count,omitempty"`
	Ambiguous *bool          `json:"ambiguous,omitempty"`
	Target    *bool          `json:"target,omitempty"`
}

type pointElement struct {
	Kind string `json:"kind"`
	wordReply
}

type pointAnswer struct {
	Page       string           `json:"page"`
	Cancelled  bool             `json:"cancelled,omitempty"`
	Refused    pointJob         `json:"refused,omitempty"`
	Element    *pointElement    `json:"element,omitempty"`
	Candidates []pointCandidate `json:"candidates,omitempty"`
	Blocked    *int             `json:"blocked,omitempty"`
	Rescan     bool             `json:"rescan,omitempty"`
}

type pointSkip struct {
	Shape  string `json:"shape"`
	Reason string `json:"reason"`
}

func parsePointAnswer(data []byte, jobs []pointJob) (pointAnswer, bool) {
	var reply pointAnswer
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&reply) != nil || decoder.Decode(&struct{}{}) != io.EOF || reply.Page != "ok" {
		return pointAnswer{}, false
	}
	switch {
	case reply.Cancelled || reply.Rescan:
		return reply, reply.Refused == "" && reply.Element == nil && reply.Candidates == nil && reply.Blocked == nil
	case reply.Refused != "":
		return reply, slices.Contains(jobs, reply.Refused) &&
			reply.Element == nil && reply.Candidates == nil
	case reply.Element == nil || reply.Element.Role == nil || reply.Element.Name == nil ||
		utf8.RuneCountInString(*reply.Element.Name) > 80 || reply.Element.Hidden == nil || reply.Candidates == nil:
		return pointAnswer{}, false
	}
	switch reply.Element.Kind {
	case "text", "date", "checkbox", "radio", "select", "popup", "choices", "button", "link", "other":
	default:
		return pointAnswer{}, false
	}
	return reply, validPointCandidates(reply.Candidates)
}

func validPointCandidates(candidates []pointCandidate) bool {
	for _, c := range candidates {
		switch c.Held {
		case "value", "number":
			if c.Matcher != nil || c.Count != nil || c.Ambiguous != nil || c.Target != nil {
				return false
			}
		case "":
			if c.Count == nil || *c.Count < 0 || *c.Count > 100 || c.Ambiguous == nil || c.Target == nil {
				return false
			}
		default:
			return false
		}
	}
	return true
}

func pointAttribute(value string) bool {
	return value != "" && !pointBadQuote.MatchString(value)
}

func pointAddressCSS(css string, pattern *regexp.Regexp) bool {
	match := pattern.FindStringSubmatch(css)
	return len(match) == 3 && pointAttribute(cssArgument(match[2])) && !strings.ContainsAny(cssArgument(match[2]), "?#")
}

func pointCSSOnly(m *guide.Matcher) bool {
	return m.CSS != "" && m.Label == "" && m.Named == "" && m.Role == "" && m.Text == ""
}

func pointShape(c pointCandidate) bool {
	m := c.Matcher
	if m == nil {
		return false
	}
	if w := m.Within; w != nil {
		if w.Within != nil || !pointCSSOnly(w) || !pointAddressCSS(w.CSS, cssForm) {
			return false
		}
	}
	switch c.Shape {
	case "field", "formField":
		return (c.Shape == "formField") == (m.Within != nil) && pointAttribute(m.Named) &&
			m.CSS == "" && m.Role == "" && m.Text == "" && m.Label == ""
	case "nameValue", "formNameValue":
		match := cssChoice.FindStringSubmatch(m.CSS)
		return (c.Shape == "formNameValue") == (m.Within != nil) &&
			pointCSSOnly(m) && strings.HasPrefix(m.CSS, "input") && len(match) == 3 &&
			pointAttribute(cssArgument(match[1])) && pointAttribute(cssArgument(match[2]))
	case "submit":
		return pointCSSOnly(m) && m.CSS == cssSubmit && m.Within != nil
	}
	if m.Within != nil {
		return false
	}
	switch c.Shape {
	case "id":
		return pointCSSOnly(m) && strings.HasPrefix(m.CSS, "#") && pointID.MatchString(m.CSS[1:])
	case "testId":
		match := cssTestID.FindStringSubmatch(m.CSS)
		return pointCSSOnly(m) && len(match) == 2 && pointTestID.MatchString(cssArgument(match[1]))
	case "link":
		return pointCSSOnly(m) && strings.HasPrefix(m.CSS, "a[") && pointAddressCSS(m.CSS, cssLink)
	case "form":
		return pointCSSOnly(m) && pointAddressCSS(m.CSS, cssForm)
	case "label":
		return strings.TrimSpace(m.Label) != "" && utf8.RuneCountInString(m.Label) <= 80 &&
			m.CSS == "" && m.Role == "" && m.Text == "" && m.Named == ""
	case "text":
		return slices.Contains(guide.Roles(), m.Role) && strings.TrimSpace(m.Text) != "" &&
			utf8.RuneCountInString(m.Text) <= 80 && m.CSS == "" && m.Label == "" && m.Named == ""
	}
	return false
}

func choosePoint(candidates []pointCandidate, personal []Personal, jobs []pointJob, markerConflicts map[probeKey]string) (*guide.Matcher, []pointSkip) {
	var skipped []pointSkip
	for _, candidate := range candidates {
		reason := skipPoint(candidate, personal, jobs, markerConflicts)
		if reason == "" {
			return candidate.Matcher, skipped
		}
		shape := shapeWords[candidate.Shape]
		if shape == "" {
			shape = "a selector"
		}
		skipped = append(skipped, pointSkip{shape, reason})
	}
	return nil, skipped
}

func skipPoint(c pointCandidate, personal []Personal, jobs []pointJob, markerConflicts map[probeKey]string) string {
	switch {
	case c.Held == "value":
		return reasonPersonal
	case c.Held == "number":
		return reasonNumber
	case !pointShape(c),
		c.Shape == "form" && (len(jobs) == 0 || jobs[0] != pointMarker),
		slices.Contains(jobs, pointToken) && (c.Shape == "label" || c.Shape == "text"):
		return reasonBadShape
	case locatorNamesNumber(c.Matcher):
		return reasonNumber
	case locatorHasPersonal(c.Matcher, personal):
		return reasonPersonal
	}
	data, _ := json.Marshal(c.Matcher)
	if len(RecipeLeaks(string(data), personal)) != 0 {
		return reasonRecipeLeak
	}
	if reason := markerConflicts[matcherKey(c.Matcher, false)]; reason != "" {
		return reason
	}
	switch {
	case *c.Ambiguous && *c.Count < 2:
		return "Its container matches several elements here."
	case *c.Count == 0:
		return "It finds no element here."
	case *c.Count > 1:
		return fmt.Sprintf("It finds %d elements here.", *c.Count)
	case !*c.Target:
		return "It finds another element here."
	}
	return ""
}

func otherMarkers(steps []*guide.Step, states []*guide.State, stepID string, personal []Personal) map[probeKey]string {
	conflicts := make(map[probeKey]string)
	repairing := slices.IndexFunc(steps, func(step *guide.Step) bool { return step.ID == stepID })
	for i, step := range steps {
		if i != repairing && step.Recognize != nil {
			key := matcherKey(step.Recognize, false)
			if conflicts[key] == "" {
				conflicts[key] = fmt.Sprintf("Step %d %s already uses this selector.", i+1, literal(safePointText(step.Label, personal)))
			}
		}
	}
	for _, state := range states {
		if state.Recognize == nil {
			continue
		}
		key := matcherKey(state.Recognize, false)
		if conflicts[key] == "" {
			conflicts[key] = "The interruption " + literal(safePointText(state.Label, personal)) + " uses it."
		}
	}
	return conflicts
}
