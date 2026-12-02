package studio

import (
	"encoding/json"
	"html"
	"net/url"
	"regexp"
	"sort"
	"strings"

	xhtml "golang.org/x/net/html"
)

// Personal is a value that identifies the developer or their account on
// the provider, such as their login: one that the developer marks
// on the page for the session, or one that a recipe's scrub rule collected
// from the page. The studio keeps it in memory and never saves it.
type Personal struct {
	Placeholder string `json:"placeholder"`
	Kind        string `json:"kind"`
	Value       string `json:"value"`
	// Collected is set on a value that a recipe's scrub rule found.
	Collected bool `json:"collected,omitempty"`
}

// Finding is a value that must not be written: its kind and the line it is
// on, never the value.
type Finding struct {
	Where string `json:"where"`
	Line  int    `json:"line"`
	Kind  string `json:"kind"`
}

// The token forms that no fixture or recipe may hold: GitHub's fine-grained
// and classic personal access tokens, its other token kinds, and
// Atlassian's API, app password, and access tokens. The page's scrub
// replaces the same forms (page/capture.js).
var tokenForms = []struct {
	kind    string
	pattern *regexp.Regexp
}{
	{"github_pat_ value", regexp.MustCompile(`github_pat_[A-Za-z0-9_]`)},
	{"ghp_ value", regexp.MustCompile(`ghp_[A-Za-z0-9]`)},
	{"GitHub token value", regexp.MustCompile(`(?:gh[ousr]_|GHSAT)[A-Za-z0-9_]`)},
	{"Atlassian token value", regexp.MustCompile(`AT(?:ATT|BB|CTT)[A-Za-z0-9_=-]{20,}`)},
}

// An email's @ may also be written %40, &#64;, &#x40;, or \u0040.
var at = regexp.MustCompile(`[@＠]`)

// assetNames are the extensions that make name@2x.png an asset, not an
// address.
var assetNames = regexp.MustCompile(`(?i)^(?:png|jpe?g|gif|svg|webp|avif|ico|m?js|css|map|json|html?|woff2?|ttf)\b`)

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

func allDigits(s string) bool {
	return s != "" && !strings.ContainsFunc(s, func(r rune) bool { return r < '0' || r > '9' })
}

// Keep offsets into the original bytes while interpreting nested encodings.
// Decoding for inspection never changes the bytes that would be written.
type inspection struct {
	text    string
	offsets []int
}

func (v inspection) original(i int) int {
	if v.offsets == nil {
		return i
	}
	return v.offsets[i]
}

type decoding struct {
	unit *regexp.Regexp
	read func(string) string
}

var decodings = []decoding{
	{regexp.MustCompile(`(?i)&(?:#[0-9]+|#x[0-9a-f]+|[a-z][a-z0-9]+);`), html.UnescapeString},
	{regexp.MustCompile(`(?i)%[0-9a-f]{2}`), func(raw string) string { s, _ := url.PathUnescape(raw); return s }},
	{regexp.MustCompile(`\\u[dD][89aAbB][[:xdigit:]]{2}\\u[dD][c-fC-F][[:xdigit:]]{2}|\\u[[:xdigit:]]{4}|\\["\\/bfnrt]`), func(raw string) string {
		var s string
		if json.Unmarshal([]byte(`"`+raw+`"`), &s) != nil {
			return raw
		}
		return s
	}},
	{regexp.MustCompile(`(?i)<wbr\s*/?>`), func(string) string { return "" }},
}

func (v inspection) decode(d decoding) (inspection, bool) {
	var b strings.Builder
	var offsets []int
	end := 0
	copyRaw := func(start, end int) {
		b.WriteString(v.text[start:end])
		for i := start; i < end; i++ {
			offsets = append(offsets, v.original(i))
		}
	}
	for _, m := range d.unit.FindAllStringIndex(v.text, -1) {
		raw := v.text[m[0]:m[1]]
		decoded := d.read(raw)
		if raw == decoded {
			continue
		}
		copyRaw(end, m[0])
		b.WriteString(decoded)
		for i := 0; i < len(decoded); i++ {
			offsets = append(offsets, v.original(m[0]))
		}
		end = m[1]
	}
	if end == 0 {
		return v, false
	}
	copyRaw(end, len(v.text))
	return inspection{b.String(), offsets}, true
}

var credentialKey = regexp.MustCompile(`(?i)(?:token|secret|nonce|csrf|authenticity|session|visitor|hmac|password)|^(?:code|jwt|signature|sig|key|api[_-]?key|access[_-]?key|sid|credential|authorization|timestamp)$`)
var queryKey = regexp.MustCompile(`(?:^|[?&;"'>\s])([a-zA-Z0-9_.%-]+)=`)

func credentialValue(key, value string) bool {
	return value != "" && value != "SCRUBBED" && credentialKey.MatchString(key)
}

func addressHasCredential(address string) bool {
	u, err := url.Parse(address)
	if err != nil {
		return false
	} // The text scanner still checks malformed URLs.
	for field := range strings.SplitSeq(u.RawQuery, "&") {
		rawKey, rawValue, ok := strings.Cut(field, "=")
		key, _ := url.QueryUnescape(rawKey)
		if ok && credentialValue(key, rawValue) {
			return true
		}
	}
	return false
}

// Tokenize actual elements; attribute order, quoting and embedded '>' do not
// determine whether an input carries a credential.
func checkControls(text string, hit func(int, string)) {
	if !strings.Contains(text, "<") {
		return
	}
	z := xhtml.NewTokenizer(strings.NewReader(text))
	protected := ""
	for pos := 0; ; {
		kind := z.Next()
		if kind == xhtml.ErrorToken {
			return
		}
		start := pos
		pos += len(z.Raw())
		if protected != "" {
			switch kind {
			case xhtml.EndTagToken:
				if z.Token().Data == protected {
					protected = ""
				}
				continue
			case xhtml.TextToken:
				if v := strings.TrimSpace(string(z.Text())); v != "" && v != "SCRUBBED" {
					hit(start, "credential field")
				}
				continue
			}
		}
		if kind != xhtml.StartTagToken && kind != xhtml.SelfClosingTagToken {
			continue
		}
		tag := z.Token()
		var name, value, typ, autocomplete string
		for _, a := range tag.Attr {
			switch a.Key {
			case "href", "src", "action", "formaction", "poster", "cite":
				if addressHasCredential(a.Val) {
					hit(start, "credential parameter")
				}
			case "name":
				name = a.Val
			case "value":
				value = a.Val
			case "type":
				typ = a.Val
			case "autocomplete":
				autocomplete = a.Val
			}
		}
		switch tag.Data {
		case "select", "textarea":
			if credentialKey.MatchString(name) {
				protected = tag.Data
			}
		case "option":
			if protected == "select" && value != "" && value != "SCRUBBED" {
				hit(start, "credential field")
			}
		case "input":
			if credentialValue(name, value) || value != "" && value != "SCRUBBED" && (strings.EqualFold(typ, "password") || strings.Contains(strings.ToLower(autocomplete), "password")) {
				hit(start, "credential field")
			}
		}
	}
}

type personalPattern struct {
	kind   string
	number bool
	re     *regexp.Regexp
}

func makePersonalPattern(p Personal) personalPattern {
	words := strings.Fields(p.Value)
	for i := range words {
		words[i] = regexp.QuoteMeta(words[i])
	}
	return personalPattern{p.Kind, allDigits(p.Value), regexp.MustCompile(`(?i)` + strings.Join(words, `[\s\p{Z}\x{85}\x{b}\x{feff}+]+`))}
}

func (p personalPattern) check(text string, hit func(int, string)) {
	word := func(b byte) bool {
		if p.number {
			return b >= '0' && b <= '9'
		}
		return isLabel(b) || b == '_'
	}
	for _, m := range p.re.FindAllStringIndex(text, -1) {
		left, right := text[:m[0]], text[m[1]:]
		if (left == "" || !word(left[len(left)-1]) || strings.HasSuffix(left, "<!--")) && (right == "" || !word(right[0]) || strings.HasPrefix(right, "-->")) {
			hit(m[0], "personal value ("+p.kind+")")
		}
	}
}

// Leaks checks the actual text and successively decoded views. It needs no
// catalogue of spellings that a particular page-side scrubber can produce.
func Leaks(where, text string, personal []Personal) []Finding {
	return inspectText(where, text, personal, true)
}

func inspectText(where, text string, personal []Personal, checkFields bool) []Finding {
	var out []Finding
	type occurrence struct {
		pos  int
		kind string
	}
	seen := map[occurrence]bool{}
	var lines []int
	for i, c := range text {
		if c == '\n' {
			lines = append(lines, i)
		}
	}
	var patterns []personalPattern
	for _, p := range personal {
		if len(strings.Fields(p.Value)) != 0 {
			patterns = append(patterns, makePersonalPattern(p))
		}
	}
	queue := []inspection{{text: text}}
	visited := map[string]bool{text: true}
	for len(queue) > 0 {
		v := queue[0]
		queue = queue[1:]
		hit := func(i int, kind string) {
			pos := v.original(i)
			key := occurrence{pos, kind}
			if !seen[key] {
				seen[key] = true
				out = append(out, Finding{where, 1 + sort.SearchInts(lines, pos), kind})
			}
		}
		for _, form := range tokenForms {
			for _, m := range form.pattern.FindAllStringIndex(v.text, -1) {
				hit(m[0], form.kind)
			}
		}
		for _, i := range emails(v.text) {
			hit(i, emailKind)
		}
		for _, p := range patterns {
			p.check(v.text, hit)
		}
		if checkFields {
			for _, m := range queryKey.FindAllStringSubmatchIndex(v.text, -1) {
				key, _ := url.QueryUnescape(v.text[m[2]:m[3]])
				value := v.text[m[1]:]
				if end := strings.IndexAny(value, "&#\"' \t\n\r<>"); end >= 0 {
					value = value[:end]
				}
				if credentialValue(key, value) {
					hit(m[2], "credential parameter")
				}
			}
			checkControls(v.text, hit)
		}
		for _, d := range decodings {
			next, changed := v.decode(d)
			if !changed || visited[next.text] {
				continue
			}
			// Bound the number of distinct interpretations. Never accept a
			// page if doing so would require skipping an interpretation.
			if len(visited) >= 64 {
				hit(0, "nested encoding")
				return out
			}
			visited[next.text] = true
			queue = append(queue, next)
		}
	}
	return out
}
