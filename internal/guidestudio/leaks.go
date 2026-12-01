package guidestudio

import (
	"bytes"
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// Personal is a value that identifies the developer or their account on
// the provider, such as their login: one that the developer types or marks
// on the page for the session, or one that a recipe's scrub rule collected
// from the page. The studio keeps it in memory and never saves it.
type Personal struct {
	Kind  string `json:"kind"`
	Value string `json:"value"`
	// Collected is set on a value that a recipe's scrub rule found.
	Collected bool `json:"collected,omitempty"`
}

// Finding is a value that must not be written: its kind and the line it is
// on, never the value.
type Finding struct {
	// Where is "fixture", "address", or "recipe".
	Where string `json:"where"`
	Line  int    `json:"line"`
	Kind  string `json:"kind"`
}

// The token forms that no fixture or recipe may hold: GitHub's fine-grained
// and classic personal access tokens, its other token kinds, and
// Atlassian's API, app password, and access tokens. The page's scrub
// replaces the same forms (pick.js).
var tokenForms = []struct {
	kind    string
	pattern *regexp.Regexp
}{
	{"github_pat_ value", regexp.MustCompile(`github_pat_[A-Za-z0-9]`)},
	{"ghp_ value", regexp.MustCompile(`ghp_[A-Za-z0-9]`)},
	{"GitHub token value", regexp.MustCompile(`gh[ousr]_[A-Za-z0-9]{20,}`)},
	{"Atlassian token value", regexp.MustCompile(`AT(?:ATT|BB|CTT)[A-Za-z0-9_=-]{20,}`)},
}

// An email's @ may also be written %40, &#64;, &#x40;, or \u0040.
var at = regexp.MustCompile(`@|%40|&#0*64;|&#x0*40;|\\u0040`)

// assetNames are the extensions that make name@2x.png an asset, not an
// address.
var assetNames = regexp.MustCompile(`^(?:png|jpe?g|gif|svg|webp|avif|ico|m?js|css|map|json|html?|woff2?|ttf)\b`)

const emailKind = "email address"

func isLocal(b byte) bool {
	return b >= 'A' && b <= 'Z' || b >= 'a' && b <= 'z' || b >= '0' && b <= '9' || strings.IndexByte("._%+-", b) >= 0
}

func isLabel(b byte) bool {
	return b >= 'A' && b <= 'Z' || b >= 'a' && b <= 'z' || b >= '0' && b <= '9' || b == '-'
}

func isLetter(b byte) bool { return b >= 'A' && b <= 'Z' || b >= 'a' && b <= 'z' }

// emails returns the offset of each email address in text, by the page
// scrub's rule: a local part, an @ in any of its forms, and a domain of
// labels whose last dot is followed by two letters that do not start an
// asset extension.
func emails(text string) []int {
	var out []int
	for _, loc := range at.FindAllStringIndex(text, -1) {
		start := loc[0]
		for start > 0 && isLocal(text[start-1]) {
			start--
		}
		if start == loc[0] || !emailDomain(text[loc[1]:]) {
			continue
		}
		if len(out) == 0 || out[len(out)-1] != start {
			out = append(out, start)
		}
	}
	return out
}

// emailDomain reports whether rest starts with LABEL(.LABEL)*.TLD, where
// TLD is two letters or more that do not start an asset extension.
func emailDomain(rest string) bool {
	i := 0
	for i < len(rest) && isLabel(rest[i]) {
		i++
	}
	if i == 0 {
		return false
	}
	for i < len(rest) && rest[i] == '.' {
		after := rest[i+1:]
		if len(after) >= 2 && isLetter(after[0]) && isLetter(after[1]) && !assetNames.MatchString(after) {
			return true
		}
		j := 0
		for j < len(after) && isLabel(after[j]) {
			j++
		}
		if j == 0 {
			return false
		}
		i += 1 + j
	}
	return false
}

// variants are the forms in which a page carries a value: as written, in
// HTML, in a URL, and in a JSON string, which may itself sit in an HTML
// attribute.
func variants(value string) []string {
	var b bytes.Buffer
	encoder := json.NewEncoder(&b)
	encoder.SetEscapeHTML(false)
	encoder.Encode(value)
	jsonForm := strings.TrimSuffix(strings.TrimSpace(b.String()), `"`)[1:]
	url := encodeURIComponent(value)
	out := []string{value, escapeHTML(value), url, strings.ReplaceAll(url, "%20", "+"), jsonForm, escapeHTML(jsonForm)}
	slices.Sort(out)
	out = slices.Compact(out)
	slices.SortStableFunc(out, func(a, b string) int { return len(b) - len(a) })
	return slices.DeleteFunc(out, func(s string) bool { return s == "" })
}

func escapeHTML(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&#39;").Replace(s)
}

// encodeURIComponent escapes as JavaScript's function of that name does.
func encodeURIComponent(s string) string {
	const unreserved = "-_.!~*'()"
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || strings.IndexByte(unreserved, c) >= 0 {
			b.WriteByte(c)
		} else {
			b.WriteString("%" + strings.ToUpper(string("0123456789abcdef"[c>>4])+string("0123456789abcdef"[c&15])))
		}
	}
	return b.String()
}

func allDigits(s string) bool {
	return s != "" && !strings.ContainsFunc(s, func(r rune) bool { return r < '0' || r > '9' })
}

// personalAt returns the offset of each whole occurrence of a personal
// value, in any case and any of its forms: a number not inside a longer
// number, any other value not inside a longer word, class name, or URL
// segment. It is the page scrub's rule.
func personalAt(text string, value string) []int {
	number := allDigits(value)
	inWord := func(b byte) bool {
		if number {
			return b >= '0' && b <= '9'
		}
		return isLabel(b) || b == '_'
	}
	var out []int
	for _, form := range variants(value) {
		pattern := regexp.MustCompile(`(?i)` + regexp.QuoteMeta(form))
		for pos := 0; pos < len(text); {
			loc := pattern.FindStringIndex(text[pos:])
			if loc == nil {
				break
			}
			start, end := pos+loc[0], pos+loc[1]
			if (start == 0 || !inWord(text[start-1])) && (end == len(text) || !inWord(text[end])) {
				out = append(out, start)
			}
			_, size := utf8.DecodeRuneInString(text[start:])
			pos = start + size
		}
	}
	return out
}

// Leaks returns each token form, email address, and personal value that
// text holds, by its kind and line. where names the text in each finding.
func Leaks(where, text string, personal []Personal) []Finding {
	var out []Finding
	line := func(offset int) int { return strings.Count(text[:offset], "\n") + 1 }
	for _, form := range tokenForms {
		for _, loc := range form.pattern.FindAllStringIndex(text, -1) {
			out = append(out, Finding{Where: where, Line: line(loc[0]), Kind: form.kind})
		}
	}
	for _, offset := range emails(text) {
		out = append(out, Finding{Where: where, Line: line(offset), Kind: emailKind})
	}
	for _, p := range personal {
		for _, offset := range personalAt(text, p.Value) {
			out = append(out, Finding{Where: where, Line: line(offset), Kind: "personal value (" + p.Kind + ")"})
		}
	}
	return out
}
