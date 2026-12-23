//go:build studio

package studio

import (
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/deinspanjer/agent-credentials-broker/internal/guide"
)

const (
	numberLocatorNote   = "This locator names one account or token by its number. To match others, match the part before the number in the recipe file, then press Take in."
	personalLocatorNote = "This locator contains a personal value from this session."
	fileEdit            = "To change this, edit the recipe file, then press Take in."
	locatorEditAdvice   = "To fix it, change this locator in the recipe file, then press Take in."
)

// The fixed shapes describe the whole selector. Other selectors remain
// hand-written CSS, even if they contain one of these shapes.
const quotedCSS = `("[^"]*"|'[^']*')`
const cssSubmit = `[type="submit"]`

var (
	cssChoice = regexp.MustCompile(`^(?:input)?\[name=` + quotedCSS + `\]\[value=` + quotedCSS + `\]$`)
	cssID     = regexp.MustCompile(`^#((?:[a-zA-Z0-9_-]|\\[.:])+)$`)
	cssTestID = regexp.MustCompile(`^\[data-(?:testid|test-id|test)=` + quotedCSS + `\]$`)
	cssLink   = regexp.MustCompile(`^(?:a)?\[href(=|\^=)` + quotedCSS + `\]$`)
	cssForm   = regexp.MustCompile(`^form\[action(=|\^=)` + quotedCSS + `\]$`)
)

func cssArgument(match string) string { return match[1 : len(match)-1] }

func literal(s string) string { return "“" + s + "”" }

func locatorWords(m *guide.Matcher) string {
	var words string
	switch {
	case m.Named != "":
		words = "the field named " + literal(m.Named)
		if m.Within != nil && m.Within.Within == nil {
			if form := cssForm.FindStringSubmatch(m.Within.CSS); form != nil && form[1] == "=" {
				return words + " in the form that posts to " + literal(cssArgument(form[2]))
			}
		}
	case m.Label != "":
		words = "the field labelled “" + m.Label + "”"
	case m.Role != "":
		role := locatorRole(m.Role)
		words = "the " + role + " “" + m.Text + "”"
	default:
		words, _, _, _ = cssWords(m.CSS)
	}
	if m.Within != nil {
		words += " inside " + locatorWords(m.Within)
	}
	return words
}

func locatorRole(role string) string {
	switch role {
	case "textbox":
		return "field"
	case "combobox", "menu":
		return "menu"
	case "list", "listbox":
		return "list"
	case "option", "radio":
		return "choice"
	case "checkbox", "button", "link", "heading", "group", "form", "dialog":
		return role
	default:
		return "element with role " + role
	}
}

func locatorRepair(locator string, missing bool) string {
	found := "Looked for " + locator
	if missing {
		found = "Found no match for " + locator
		if strings.HasPrefix(locator, "the ") || strings.HasPrefix(locator, "a ") {
			_, words, _ := strings.Cut(locator, " ")
			found = "Found no " + words
		}
	}
	return found + ". " + locatorEditAdvice
}

func containerRepair(missing bool) string {
	if missing {
		return "To fix it, check this locator and narrow its container in the recipe file, then press Take in."
	}
	return "To fix it, narrow this locator's container in the recipe file, then press Take in."
}

// cssWords also identifies the arguments with meanings in D17. Numeric
// diagnosis uses those meanings instead of guessing from arbitrary CSS.
func cssWords(css string) (words, path string, ids []string, manual bool) {
	switch {
	case cssChoice.MatchString(css):
		m := cssChoice.FindStringSubmatch(css)
		name, value := cssArgument(m[1]), cssArgument(m[2])
		return "the choice " + literal(value) + " of the group named " + literal(name), "", []string{name, value}, false
	case cssID.MatchString(css):
		id := strings.NewReplacer(`\.`, ".", `\:`, ":").Replace(css[1:])
		return "the element with ID " + literal(id), "", []string{id}, false
	case cssTestID.MatchString(css):
		id := cssArgument(cssTestID.FindStringSubmatch(css)[1])
		return "the element with test ID " + literal(id), "", []string{id}, false
	case cssLink.MatchString(css):
		m := cssLink.FindStringSubmatch(css)
		path = cssArgument(m[2])
		if m[1] == "^=" {
			return "a link whose target starts with " + literal(path), path, nil, false
		}
		return "the link to " + literal(path), path, nil, false
	case cssForm.MatchString(css):
		m := cssForm.FindStringSubmatch(css)
		path = cssArgument(m[2])
		if m[1] == "^=" {
			return "the form whose action starts with " + literal(path), path, nil, false
		}
		return "the form that posts to " + literal(path), path, nil, false
	case css == cssSubmit || css == `[type='submit']`:
		return "the submit button", "", nil, false
	default:
		return "elements matching the hand-written CSS selector " + literal(css), "", nil, true
	}
}

func locatorNamesNumber(m *guide.Matcher) bool {
	for at := m; at != nil; at = at.Within {
		var path string
		var ids []string
		if at.CSS != "" {
			_, path, ids, _ = cssWords(at.CSS)
		} else if at.Named != "" {
			ids = []string{at.Named}
		}
		if u, err := url.Parse(path); err == nil {
			for _, part := range strings.Split(u.Path, "/") {
				if digitSegment.MatchString(part) {
					return true
				}
			}
		}
		for _, id := range ids {
			if numberedPart.MatchString(id) {
				return true
			}
		}
	}
	return false
}

func locatorHasPersonal(m *guide.Matcher, personal []Personal) bool {
	if len(personal) == 0 {
		return false
	}
	for at := m; at != nil; at = at.Within {
		for _, value := range []string{at.CSS, at.Named, at.Label, at.Text, at.Role} {
			for _, hit := range inspectText("", value, personal, locatorField) {
				if strings.HasPrefix(hit.Kind, "personal value (") {
					return true
				}
			}
		}
	}
	return false
}

func locatorNotes(m *guide.Matcher, personal []Personal) []string {
	var notes []string
	for at := m; at != nil; at = at.Within {
		if _, _, _, manual := cssWords(at.CSS); at.CSS != "" && manual {
			notes = append(notes, "Looks for "+safePointText(locatorWords(&guide.Matcher{CSS: at.CSS}), personal)+". "+fileEdit)
		}
	}
	if scope := m.Within; scope != nil && !(scope.Within == nil && cssForm.MatchString(scope.CSS) &&
		(m.Named != "" || cssChoice.MatchString(m.CSS) || m.CSS == cssSubmit || m.CSS == `[type='submit']`)) {
		notes = append(notes, "Looks for "+safePointText(locatorWords(m), personal)+". "+fileEdit)
	}
	if locatorNamesNumber(m) {
		notes = append(notes, numberLocatorNote)
	}
	if locatorHasPersonal(m, personal) {
		notes = append(notes, personalLocatorNote)
	}
	return notes
}

func readingWords(rule *guide.Reading, read guide.ReadingSeen, values guide.Values) string {
	if !read.Known {
		return ""
	}
	switch rule.Kind {
	case guide.ReadSet:
		if read.Set {
			return "set"
		}
		return "not set"
	case guide.ReadCount:
		if read.Count == 0 {
			return "none"
		}
		return strconv.Itoa(read.Count)
	case guide.ReadDate:
		return read.Date
	case guide.ReadSelection:
		if read.Selection == "" {
			return "no recognized option"
		}
		return rule.Options[read.Selection]
	case guide.ReadMatch:
		if _, list := values.StudioValue(rule.App).([]string); list {
			if len(read.Missing) == 0 {
				return "all of them"
			}
			return "missing " + strings.Join(read.Missing, ", ")
		}
		if read.Equal {
			return "the value that the guide wants"
		}
		return "a blank or different value"
	}
	return ""
}

// A known mismatch of an opaque value is progress, not a locator fault.
func awaitsValue(rule *guide.Reading, read guide.ReadingSeen, condition *guide.Condition, values guide.Values) bool {
	if !read.Known || condition.Not {
		return false
	}
	switch rule.Kind {
	case guide.ReadMatch:
		_, list := values.StudioValue(rule.App).([]string)
		return !list && condition.Op == guide.OpEquals && !read.Equal
	case guide.ReadSet:
		return condition.Op == guide.OpSet && !read.Set
	case guide.ReadSelection:
		return (condition.Op == guide.OpSet || condition.Op == guide.OpEquals) && read.Selection == ""
	}
	return false
}

func conditionWords(rule *guide.Reading, condition *guide.Condition, values guide.Values) string {
	var words string
	value := condition.Value
	if condition.App != "" {
		value = values.StudioValue(condition.App)
	}
	switch condition.Op {
	case guide.OpSet:
		words = "set"
	case guide.OpEquals:
		if rule.Kind == guide.ReadMatch {
			value = values.StudioValue(rule.App)
		}
		words = fmt.Sprint(value)
		if rule.Kind == guide.ReadSelection {
			words = rule.Options[words]
		}
	case guide.OpIncludesAll:
		list, _ := values.StudioValue(rule.App).([]string)
		words = "all of them"
		if len(list) > 0 {
			words = "all of " + strings.Join(list, ", ")
		}
	case guide.OpAtLeast:
		words = fmt.Sprintf("at least %v", value)
	case guide.OpBefore:
		days, _ := strconv.Atoi(fmt.Sprint(value))
		if condition.Days != nil {
			days = *condition.Days
		}
		today := values.Today
		if today.IsZero() {
			today = time.Now()
		}
		words = "before " + today.AddDate(0, 0, days).Format(time.DateOnly)
	}
	if condition.Not {
		return "not " + words
	}
	return words
}

func safePageText(text string, personal []Personal) string {
	if len(inspectText("", text, personal, contentField)) != 0 {
		return "(hidden)"
	}
	return text
}

func safePointText(text string, personal []Personal) string {
	if len(inspectText("", text, personal, locatorField)) != 0 {
		return "(hidden)"
	}
	return text
}
