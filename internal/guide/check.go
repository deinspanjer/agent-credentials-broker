package guide

import (
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

var (
	namePattern     = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	languagePattern = regexp.MustCompile(`^[a-z]{2,3}$`)
	tokenPattern    = regexp.MustCompile(`^[A-Za-z0-9_]+$`)
	scrubPattern    = regexp.MustCompile(`^[a-z]+$`)
	placeholder     = regexp.MustCompile(`\{([^{}]*)\}`)
)

// roles are the accessible roles that the page script computes.
var roles = []string{
	"button", "link", "heading", "checkbox", "radio", "textbox", "combobox", "listbox", "option",
	"radiogroup", "group", "region", "row", "cell", "list", "listitem", "dialog", "alertdialog", "tab", "menu",
	"menuitem", "menuitemradio", "menuitemcheckbox", "form",
}

// Roles returns the accessible roles that a role matcher can name.
func Roles() []string { return slices.Clone(roles) }

// check runs the rules that need the whole recipe. decode has already
// checked each key and type.
func check(r *Recipe) []Failure {
	var f failures
	var p path
	if !namePattern.MatchString(r.Name) {
		f.add(p.key("name"), textName)
	}
	if r.Version < 1 {
		f.add(p.key("version"), textVersion)
	}
	for _, key := range []string{"service", "credential"} {
		value := map[string]string{"service": r.Service, "credential": r.Credential}[key]
		if !namePattern.MatchString(value) {
			f.add(p.key(key), textName)
		}
	}
	origin, originOK := checkOrigin(r.Origin)
	if !originOK {
		f.add(p.key("origin"), textOrigin)
	}
	for i, route := range r.Routes {
		if !validRoute(route) {
			f.add(p.key("routes").index(i), textRoute)
		} else if slices.Index(r.Routes, route) < i {
			f.add(p.key("routes").index(i), textRouteTwice)
		}
	}
	for i, language := range r.Languages {
		if !languagePattern.MatchString(language) || slices.Index(r.Languages, language) < i {
			f.add(p.key("languages").index(i), textLanguage)
		}
	}
	open, openOK := checkOpen(r, origin, originOK, &f)
	if r.TokenForm != "" && !tokenPattern.MatchString(r.TokenForm) {
		f.add(p.key("tokenForm"), textTokenForm)
	}

	ids := map[string]bool{}
	id := func(at path, value string) {
		if !namePattern.MatchString(value) || ids[value] {
			f.add(at.key("id"), textID)
		}
		ids[value] = true
	}
	for i, state := range r.States {
		at := p.key("states").index(i)
		id(at, state.ID)
		checkMatcher(state.Recognize, at.key("recognize"), &f)
	}
	for i, step := range r.Steps {
		at := p.key("steps").index(i)
		id(at, step.ID)
		checkStep(step, at, open, openOK, &f)
		if step.Token != nil {
			checkMatcher(step.Token, at.key("token"), &f)
			if i != len(r.Steps)-1 {
				f.add(at.key("token"), textTokenStep)
			}
			if r.TokenForm == "" {
				f.add(p.key("tokenForm"), textTokenFormed)
			}
		}
	}
	if r.Scrub != nil {
		for i, c := range r.Scrub.Collect {
			at := p.key("scrub", "collect").index(i)
			if !scrubPattern.MatchString(c.Kind) {
				f.add(at.key("kind"), textScrubKind)
			}
			checkMatcher(c.Control, at.key("control"), &f)
			if c.Pattern != "" && !ValidPattern(c.Pattern) {
				f.add(at.key("pattern"), textScrubPattern)
			}
		}
	}
	return f
}

// ValidPattern reports whether a scrub rule's pattern is a regular
// expression with exactly one group that reads the same in Go, which
// checks it, and in the page's JavaScript, which runs it: no flags or named
// groups, and after a backslash only an escape that both read alike, such
// as \d, \., \/, or \x41. \x{41} and \1 lost: Go reads a character, and
// JavaScript an x repeated 41 times and a back-reference.
func ValidPattern(pattern string) bool {
	re, err := regexp.Compile(pattern)
	if err != nil || re.NumSubexp() != 1 {
		return false
	}
	if strings.Contains(strings.ReplaceAll(pattern, "(?:", ""), "(?") || strings.Contains(pattern, "[[:") {
		return false
	}
	for i := 0; i < len(pattern); i++ {
		if pattern[i] != '\\' {
			continue
		}
		if i+1 == len(pattern) {
			return false
		}
		next := pattern[i+1]
		switch {
		case strings.IndexByte(`dDwWsSbBtnrfv.^$|?*+()[]{}/\-`, next) >= 0:
		case next == 'x' && i+3 < len(pattern) && isHex(pattern[i+2]) && isHex(pattern[i+3]):
		default:
			return false
		}
		i++
	}
	return true
}

func isHex(b byte) bool {
	return b >= '0' && b <= '9' || b >= 'a' && b <= 'f' || b >= 'A' && b <= 'F'
}

func checkOrigin(origin string) (*url.URL, bool) {
	u, err := url.Parse(origin)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.Opaque != "" ||
		u.Path != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.Scheme+"://"+u.Host != origin ||
		strings.ToLower(u.Host) != u.Host {
		return nil, false
	}
	return u, true
}

func validRoute(route string) bool {
	if !strings.HasPrefix(route, "/") || strings.ContainsAny(route, "?#%\\ ") {
		return false
	}
	if route == "/" {
		return true
	}
	for _, part := range strings.Split(route[1:], "/") {
		if part == "" || part == "." || part == ".." || (strings.Contains(part, "*") && part != "*") {
			return false
		}
	}
	return true
}

// routeMatches reports whether a path is one of the routes. "*" stands for
// one whole segment.
func routeMatches(routes []string, requestPath string) bool {
	for _, route := range routes {
		if route == requestPath {
			return true
		}
		want, got := strings.Split(route, "/"), strings.Split(requestPath, "/")
		if len(want) != len(got) {
			continue
		}
		match := true
		for i := range want {
			if want[i] != got[i] && !(want[i] == "*" && got[i] != "") {
				match = false
				break
			}
		}
		if match {
			return true
		}
	}
	return false
}

// checkOpen checks the opening address and returns it with each app value
// replaced by a stand-in, for the preset check.
func checkOpen(r *Recipe, origin *url.URL, originOK bool, f *failures) (*url.URL, bool) {
	at := path{"open"}
	ok := true
	stand := placeholder.ReplaceAllStringFunc(r.Open, func(match string) string {
		name := match[1 : len(match)-1]
		value, known := appValues[name]
		if !known || value.kind == kindList {
			ok = false
		}
		return "x"
	})
	if !ok {
		f.add(at, textOpenValue)
	}
	u, err := url.Parse(stand)
	if err != nil || strings.ContainsAny(stand, "{}") || !originOK || u.Scheme != "https" || u.User != nil ||
		u.Scheme+"://"+u.Host != origin.String() || u.Fragment != "" || !routeMatches(r.Routes, u.Path) {
		f.add(at, textOpen)
		return nil, false
	}
	return u, true
}

func checkMatcher(m *Matcher, at path, f *failures) {
	if m == nil {
		return
	}
	kinds := 0
	for _, value := range []string{m.Label, m.Role, m.Named, m.CSS} {
		if value != "" {
			kinds++
		}
	}
	if kinds != 1 {
		f.add(at, textMatcher)
	}
	if m.Role != "" && !slices.Contains(roles, m.Role) {
		f.add(at.key("role"), textRole)
	}
	if (m.Role != "") != (m.Text != "") {
		f.add(at.key("text"), textRoleText)
	}
	if m.Within != nil {
		checkMatcher(m.Within, at.key("within"), f)
	}
}

func checkStep(step *Step, at path, open *url.URL, openOK bool, f *failures) {
	checkMatcher(step.Recognize, at.key("recognize"), f)
	// A step without a Done condition stays open while the page shows it,
	// which a step with a fill must not: its fills would never be done.
	if len(step.Fill) > 0 && len(step.Done) == 0 {
		f.add(at.key("done"), textRequired)
	}
	for i, added := range step.Added {
		reading := step.Read[added.Reading]
		if reading == nil || reading.Kind == ReadMatch {
			f.add(at.key("added").index(i).key("reading"), textAddedReading)
		}
	}
	for name, reading := range step.Read {
		checkReading(name, reading, at.key("read", name), f)
	}
	checked := map[string]bool{}
	for i, c := range step.Done {
		checkCondition(step, c, at.key("done").index(i), f)
		checked[c.Reading] = true
	}
	fields := map[string]bool{}
	for i, fill := range step.Fill {
		fat := at.key("fill").index(i)
		if !namePattern.MatchString(fill.Field) || fields[fill.Field] {
			f.add(fat.key("field"), textFillTwice)
		}
		fields[fill.Field] = true
		checkMatcher(fill.Control, fat.key("control"), f)
		checkFill(fill, fat, f)
		if step.Read[fill.Reading] == nil || !checked[fill.Reading] {
			f.add(fat.key("reading"), textFillReading)
		}
	}
	for i, preset := range step.Preset {
		pat := at.key("preset").index(i)
		if step.fill(preset.Fill) == nil {
			f.add(pat.key("fill"), textPresetFill)
		}
		if openOK && !open.Query().Has(preset.Parameter) {
			f.add(pat.key("parameter"), textPresetParam)
		}
	}
	if step.Next != nil {
		checkMatcher(step.Next.Control, at.key("next", "control"), f)
		for i, c := range step.Next.When {
			checkCondition(step, c, at.key("next", "when").index(i), f)
		}
	}
}

func checkReading(name string, r *Reading, at path, f *failures) {
	if !namePattern.MatchString(name) {
		f.add(at, textName)
	}
	checkMatcher(r.Control, at.key("control"), f)
	switch r.Kind {
	case ReadSet, ReadCount, ReadDate:
		if r.Options != nil {
			f.add(at.key("options"), textReadShape)
		}
		if r.App != "" {
			f.add(at.key("app"), textReadShape)
		}
	case ReadSelection:
		if len(r.Options) == 0 {
			f.add(at.key("options"), textOptions)
		}
		if r.App != "" {
			f.add(at.key("app"), textReadShape)
		}
	case ReadMatch:
		if r.Options != nil {
			f.add(at.key("options"), textReadShape)
		}
		if r.App == "" {
			f.add(at.key("app"), textRequired)
		} else if _, ok := appValues[r.App]; !ok {
			f.add(at.key("app"), textAppValue)
		}
	default:
		f.add(at.key("kind"), textReadKind)
	}
}

func checkFill(fill *Fill, at path, f *failures) {
	value, known := appValues[fill.App]
	if fill.App != "" && !known {
		f.add(at.key("app"), textAppValue)
	}
	switch fill.Set {
	case SetText:
		if fill.Option != "" || fill.Options != nil {
			f.add(at, textFillShape)
		}
		if fill.App == "" {
			f.add(at.key("app"), textFillValue)
		} else if known && value.kind != kindText && value.kind != kindNumber {
			f.add(at.key("app"), textAppKind)
		}
	case SetOption:
		if (fill.App == "") == (fill.Option == "") {
			f.add(at, textFillValue)
		}
		if fill.Option != "" && fill.Options != nil {
			f.add(at.key("options"), textFillShape)
		}
		if fill.App != "" && known {
			switch {
			case value.kind != kindChoice && value.kind != kindNumber:
				f.add(at.key("app"), textAppKind)
			case len(fill.Options) == 0:
				f.add(at.key("options"), textOptions)
			}
			for key := range fill.Options {
				_, err := strconv.Atoi(key)
				if value.kind == kindChoice && !slices.Contains(value.choices, key) || value.kind == kindNumber && err != nil {
					f.add(at.key("options", key), textOptions)
				}
			}
		}
	case SetCheck:
		if fill.App != "" || fill.Option != "" || fill.Options != nil {
			f.add(at, textFillShape)
		}
	case SetDate:
		if fill.Options != nil {
			f.add(at.key("options"), textFillShape)
		}
		if fill.App == "" {
			f.add(at.key("app"), textFillValue)
		} else if known && value.kind != kindDate {
			f.add(at.key("app"), textAppKind)
		}
	default:
		f.add(at.key("set"), textFillKind)
	}
}

func checkCondition(step *Step, c *Condition, at path, f *failures) {
	reading := step.Read[c.Reading]
	if reading == nil {
		f.add(at.key("reading"), textCondReading)
		return
	}
	app, known := appValues[c.App]
	if c.App != "" && !known {
		f.add(at.key("app"), textAppValue)
		return
	}
	bad := func() { f.add(at, textCondValue) }
	none := c.App == "" && c.Value == nil && c.Days == nil
	switch c.Op {
	case OpSet:
		if reading.Kind == ReadMatch {
			f.add(at.key("op"), textCondOp)
		} else if !none {
			bad()
		}
	case OpEquals:
		switch reading.Kind {
		case ReadMatch:
			if appValues[reading.App].kind == kindList {
				f.add(at.key("op"), textCondOp)
			} else if !none {
				bad()
			}
		case ReadSelection:
			text, isText := c.Value.(string)
			switch {
			case c.Days != nil || (c.App == "") == (c.Value == nil):
				bad()
			case c.App != "" && app.kind != kindChoice && app.kind != kindNumber:
				f.add(at.key("app"), textAppKind)
			case c.Value != nil && (!isText || reading.Options[text] == ""):
				bad()
			}
		case ReadDate:
			text, isText := c.Value.(string)
			_, err := time.Parse(time.DateOnly, text)
			switch {
			case c.Days != nil || (c.App == "") == (c.Value == nil):
				bad()
			case c.App != "" && app.kind != kindDate:
				f.add(at.key("app"), textAppKind)
			case c.Value != nil && (!isText || err != nil):
				bad()
			}
		case ReadCount:
			_, isNumber := c.Value.(int)
			switch {
			case c.Days != nil || (c.App == "") == (c.Value == nil):
				bad()
			case c.App != "" && app.kind != kindNumber:
				f.add(at.key("app"), textAppKind)
			case c.Value != nil && !isNumber:
				bad()
			}
		default:
			f.add(at.key("op"), textCondOp)
		}
	case OpIncludesAll:
		if reading.Kind != ReadMatch || appValues[reading.App].kind != kindList {
			f.add(at.key("op"), textCondOp)
		} else if !none {
			bad()
		}
	case OpAtLeast:
		_, isNumber := c.Value.(int)
		switch {
		case reading.Kind != ReadCount:
			f.add(at.key("op"), textCondOp)
		case c.Days != nil || (c.App == "") == (c.Value == nil):
			bad()
		case c.App != "" && app.kind != kindNumber:
			f.add(at.key("app"), textAppKind)
		case c.Value != nil && !isNumber:
			bad()
		}
	case OpBefore:
		switch {
		case reading.Kind != ReadDate:
			f.add(at.key("op"), textCondOp)
		case c.Value != nil || (c.Days != nil && *c.Days < 0) || (c.App != "") == (c.Days != nil):
			bad()
		case c.App != "" && app.kind != kindNumber:
			f.add(at.key("app"), textAppKind)
		}
	default:
		f.add(at.key("op"), textCondOp)
	}
}
