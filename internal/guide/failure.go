package guide

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// A Failure is one broken rule of a recipe: the path of keys to the place in
// the recipe and the rule's fixed text. It never holds a value from the file.
type Failure struct {
	Path string `json:"path"`
	Text string `json:"text"`
}

func (f Failure) Error() string { return f.Path + ": " + f.Text }

// The fixed texts of the recipe check.
const (
	textJSON         = "the recipe is not one JSON object"
	textDuplicate    = "the recipe repeats a key"
	textUnknown      = "the recipe has an unknown key"
	textType         = "the value has the wrong type"
	textRequired     = "a required value is missing"
	textName         = "a name has lowercase letters, digits, and hyphens"
	textVersion      = "the version is a whole number from 1"
	textOrigin       = "the origin is an HTTPS origin without a path"
	textRoute        = "a route is a path on the recipe's origin, with * for a whole segment"
	textRouteTwice   = "a route is listed twice"
	textOpen         = "the opening address is HTTPS on the recipe's origin and one of its routes"
	textOpenValue    = "the opening address names a value that the app does not provide"
	textLanguage     = "a language is a lowercase primary language subtag, listed once"
	textTokenForm    = "the token form is a prefix of letters, digits, and underscores"
	textTokenFormed  = "a recipe with a token field needs a token form"
	textID           = "an id has lowercase letters, digits, and hyphens and is unique"
	textMatcher      = "a matcher has exactly one of label, role, named, or css"
	textRole         = "the role is not one that the page script knows"
	textRoleText     = "a role matcher needs its text, and only a role matcher has one"
	textReadKind     = "the reading kind is not one of set, count, date, selection, or match"
	textReadShape    = "this reading kind does not take this key"
	textOptions      = "options map each value to a label on the page"
	textAppValue     = "the app does not provide this value"
	textAppKind      = "this app value does not fit here"
	textFillKind     = "the fill kind is not one of text, option, check, or date"
	textFillShape    = "this fill kind does not take this key"
	textFillValue    = "a fill sets an app value or a fixed option label"
	textFillTwice    = "a step names a field twice"
	textFillReading  = "a fill names a reading of its step that a Done condition checks"
	textPresetFill   = "a preset names a fill of its step"
	textPresetParam  = "the opening address lacks the preset's parameter"
	textCondReading  = "a condition names a reading of its step"
	textCondOp       = "the operator does not apply to this reading"
	textCondValue    = "the condition's value does not fit its reading and operator"
	textTokenStep    = "only the last step can have a token field"
	textScrubKind    = "a scrub kind has lowercase letters"
	textScrubPattern = "a pattern is a regular expression with one group, without flags, named groups, or escapes that the page does not read"
	textAddedReading = "an added item names a set, count, selection, or date reading of its step"
)

// A path is the keys from the top of the recipe to a value.
type path []string

func (p path) key(keys ...string) path { return append(slices.Clip(p), keys...) }

func (p path) index(i int) path { return p.key(strconv.Itoa(i)) }

// String joins the keys with ".". A key of anything other than ASCII
// letters, digits, "_" and "-" is a JSON string with spaces and controls
// escaped.
func (p path) String() string {
	if len(p) == 0 {
		return "."
	}
	parts := make([]string, len(p))
	for i, key := range p {
		parts[i] = segment(key)
	}
	return strings.Join(parts, ".")
}

func segment(key string) string {
	plain := key != "" && !strings.ContainsFunc(key, func(r rune) bool {
		return !(r < 0x80 && (r == '_' || r == '-' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z'))
	})
	if plain {
		return key
	}
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range key {
		switch {
		case r == '"' || r == '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case unicode.IsSpace(r) || unicode.IsControl(r):
			fmt.Fprintf(&b, `\u%04x`, r)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

type failures []Failure

func (f *failures) add(p path, text string) {
	*f = append(*f, Failure{Path: p.String(), Text: text})
}
