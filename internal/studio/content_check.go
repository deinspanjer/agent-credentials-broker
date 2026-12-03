package studio

import (
	"encoding/json"
	"regexp"
	"strings"
	"unicode/utf8"

	"golang.org/x/net/html"
)

// Share the key vocabulary and the units decoded in each pass. The writer
// interprets the surrounding carrier independently.
var credentialKey = regexp.MustCompile("(?i)" + strings.TrimSpace(credentialKeySource))

// Attribute names are schema, not prose. Keep the actual compound key
// names and provider data markers without treating data-code-marker as code.
const compoundAttributeSource = `^(?:(?:data-)?(?:(?:access|refresh|id|csrf|authenticity|atl)[_-]token|(?:api|private|access)[_-]key|session[_-]id|client[_-]secret|_token)|data-(?:(?:hydro|csrf|authenticity|session|visitor|octolytics|analytics)(?:[-_].*)?|.+[-_](?:token|password|secret|signature|hmac)))$`

var compoundAttribute = regexp.MustCompile("(?i)" + compoundAttributeSource)
var encodedUnit = regexp.MustCompile("(?i)" + strings.TrimSpace(encodedUnitSource))

// ECMAScript WhiteSpace and LineTerminator. The page compiles the same
// expression sources; RE2's \s alone excludes even vertical tab.
const fieldSpace = "\t\n\v\f\r \u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000\ufeff"

func fieldPattern(pattern string) string { return strings.ReplaceAll(pattern, "{space}", fieldSpace) }

var parameterSource = fieldPattern(`(?:^|[?#&;"'>{space}])([^?#&;="'<>{space}]+)=`)
var textValueSource = fieldPattern(`^(?:"(?:\\.|[^"\\])*(?:"[^{space}]*|\\?$)|'(?:\\.|[^'\\])*(?:'[^{space}]*|\\?$)|[^{space}]*)`)

// A bare #key=, ?key= or /key= in text is an assignment. A URL needs
// an actual carrier, scheme, or path followed by a query or fragment.
var embeddedURLSource = fieldPattern(`\burl\([{space}]*(?:"((?:\\.|[^"\\])*)"|'((?:\\.|[^'\\])*)'|((?:\\.|[^){space}\\])+))[{space}]*\)|@import[{space}]+(?:"((?:\\.|[^"\\])*)"|'((?:\\.|[^'\\])*)')|(?:^|[{space}])((?:https?://|/[^=?#{space}]*[?#])[^{space}]+)`)
var parameter = regexp.MustCompile(parameterSource)
var textParameterValue = regexp.MustCompile("(?s)" + textValueSource)
var jsonMember = regexp.MustCompile(`("(?:[^"\\]|\\.)*")\s*:\s*`)
var jsonToken = regexp.MustCompile(`"(?:[^"\\]|\\.)*"|[{}]`)
var resetPath = regexp.MustCompile(`(?i)/(?:password[_-]reset|reset[_-]password)/`)
var bearer = regexp.MustCompile(`(?i)\bBearer[ \t]+([A-Za-z0-9._~+/-]+=*)`)
var embeddedURL = regexp.MustCompile("(?i)" + embeddedURLSource)
var markupStart = regexp.MustCompile(`(?i)<(?:[a-z][a-z0-9:-]*(?:[\s/>]|$)|!--)`)
var tagName = regexp.MustCompile(`^<[^\s/>]+`)
var attribute = regexp.MustCompile(`([^\s=/>]+)(?:\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>]+)))?`)

const maxContentDepth = 8

func masked(s string) bool { return s == "" || s == "SCRUBBED" || s == "TOKEN_PLACEHOLDER" }

func maskedAssignment(s string) bool {
	if len(s) >= 2 && (s[0] == '"' || s[0] == '\'') && s[len(s)-1] == s[0] {
		s = s[1 : len(s)-1]
	}
	return s != "" && masked(s)
}

func sensitiveKey(key string) bool {
	return matchesKey(key, false)
}

func matchesKey(key string, whole bool) bool {
	return decodedKeyMatches(key, func(s string) bool {
		if whole {
			return s != "" && credentialKey.FindString(s) == s
		}
		return credentialKey.MatchString(s)
	})
}

func credentialAttribute(name string) bool {
	return decodedKeyMatches(name, func(s string) bool {
		if s == "" {
			return false
		}
		key := strings.TrimPrefix(strings.ToLower(s), "data-")
		return compoundAttribute.MatchString(s) || key != "" && credentialKey.FindString(key) == key
	})
}

func decodedKeyMatches(key string, matches func(string) bool) bool {
	if !strings.ContainsAny(key, "%&\\<") {
		return matches(key)
	}
	// Keys have no surrounding syntax after extraction. Decode their layers
	// before matching dotted/bracketed names and data markers.
	for depth := 0; depth <= maxContentDepth; depth++ {
		if matches(key) {
			return true
		}
		next := encodedUnit.ReplaceAllStringFunc(key, func(unit string) string {
			switch unit[0] {
			case '&':
				return decodings[0].read(unit)
			case '%':
				if value := decodings[1].read(unit); utf8.ValidString(value) {
					return value
				}
				return unit
			case '\\':
				return decodings[2].read(unit)
			default:
				return ""
			}
		})
		if next == key {
			return false
		}
		key = next
	}
	return true
}

type contentCheck struct {
	personal []personalPattern
	fields   bool
	address  bool
	hit      func(int, string)
}

func (c contentCheck) plain(text string, jsonField bool, hit func(int, string)) {
	for _, form := range tokenForms {
		for _, loc := range form.pattern.FindAllStringIndex(text, -1) {
			hit(loc[0], form.kind)
		}
	}
	for _, pos := range emails(text) {
		hit(pos, emailKind)
	}
	for _, p := range c.personal {
		p.check(text, hit)
	}
	if !c.fields {
		return
	}
	if !jsonField {
		credentialText(text, c.address, hit)
		return
	}
	// JSON quotes delimit an assignment inside a string. The token, email
	// and personal patterns above still see the complete original view.
	for _, m := range jsonToken.FindAllStringIndex(text, -1) {
		if text[m[0]] == '"' {
			start := m[0] + 1
			credentialText(text[start:m[1]-1], false, func(i int, k string) { hit(start+i, k) })
		}
	}
}

func credentialText(text string, address bool, hit func(int, string)) {
	var urls [][2]int
	if !address && strings.ContainsAny(text, "/?#(") {
		for _, m := range embeddedURL.FindAllStringSubmatchIndex(text, -1) {
			for i := 2; i < len(m); i += 2 {
				if m[i] >= 0 {
					urls = append(urls, [2]int{m[i], m[i+1]})
					break
				}
			}
		}
	}
	valueAt := func(start int, path bool) string {
		end := len(text)
		inURL := address
		for _, span := range urls {
			if span[0] <= start && start <= span[1] {
				end = span[1]
				inURL = true
				break
			}
		}
		rest := text[start:end]
		delimiters := "&#"
		if path {
			delimiters = "/?#"
			if !inURL {
				delimiters += fieldSpace
			}
		} else if !inURL {
			return textParameterValue.FindString(rest)
		}
		if n := strings.IndexAny(rest, delimiters); n >= 0 {
			return rest[:n]
		}
		return rest
	}
	for _, m := range parameter.FindAllStringSubmatchIndex(text, -1) {
		if sensitiveKey(text[m[2]:m[3]]) {
			value := valueAt(m[1], false)
			if !maskedAssignment(value) {
				hit(m[2], "credential parameter")
			}
		}
	}
	for _, m := range resetPath.FindAllStringIndex(text, -1) {
		if !masked(valueAt(m[1], true)) {
			hit(m[1], "credential path")
		}
	}
	for _, m := range bearer.FindAllStringSubmatchIndex(text, -1) {
		if !masked(text[m[2]:m[3]]) {
			hit(m[2], "bearer credential")
		}
	}
}

func checkJSONMembers(text string, hit func(int, string)) {
	if strings.Contains(text, `"`) && strings.Contains(text, ":") {
		for _, m := range jsonMember.FindAllStringSubmatchIndex(text, -1) {
			var key string
			if json.Unmarshal([]byte(text[m[2]:m[3]]), &key) != nil || !sensitiveKey(key) {
				continue
			}
			var value string
			d := json.NewDecoder(strings.NewReader(text[m[1]:]))
			if text[m[1]:] == "" || text[m[1]] != '"' || d.Decode(&value) != nil || !masked(value) {
				hit(m[0], "credential JSON field")
			}
		}
	}
}

// Decode each scalar in isolation. Different fields cannot multiply each
// other's interpretations. The depth and work limits fail closed per field.
func (c contentCheck) value(text string, base, depth int) {
	c.inspectValue(text, base, depth, false)
}

func isJSON(text string) bool {
	start := strings.TrimSpace(text)
	return start != "" && (start[0] == '{' || start[0] == '[') && json.Valid([]byte(text))
}

// Read string literals independently so a URL value ends at the JSON
// quote. A map unmarshal would discard earlier duplicate credential keys.
func (c contentCheck) json(text string, depth int, hit func(int, string)) {
	type pair struct {
		sensitive bool
		values    []int
	}
	var objects []pair
	checkValue := func(pos int) {
		var value string
		if text[pos] != '"' || json.NewDecoder(strings.NewReader(text[pos:])).Decode(&value) != nil || !masked(value) {
			hit(pos, "credential JSON field")
		}
	}
	for _, loc := range jsonToken.FindAllStringIndex(text, -1) {
		switch text[loc[0]] {
		case '{':
			objects = append(objects, pair{})
			continue
		case '}':
			object := objects[len(objects)-1]
			if object.sensitive {
				for _, pos := range object.values {
					checkValue(pos)
				}
			}
			objects = objects[:len(objects)-1]
			continue
		}
		raw := text[loc[0]+1 : loc[1]-1]
		literal, _ := (inspection{text: raw}).decode(decodings[2])
		rest := strings.TrimLeft(text[loc[1]:], " \t\r\n")
		if strings.HasPrefix(rest, ":") {
			rawValue := strings.TrimLeft(rest[1:], " \t\r\n")
			pos := len(text) - len(rawValue)
			if sensitiveKey(literal.text) {
				checkValue(pos)
			}
			object := &objects[len(objects)-1]
			switch literal.text {
			case "name":
				var name string
				if rawValue[0] == '"' && json.NewDecoder(strings.NewReader(rawValue)).Decode(&name) == nil && sensitiveKey(name) {
					object.sensitive = true
				}
			case "value":
				object.values = append(object.values, pos)
			}
		}
		child := c
		child.hit = func(i int, kind string) { hit(loc[0]+1+literal.original(i), kind) }
		child.value(literal.text, 0, depth+1)
	}
}

func (c contentCheck) inspectValue(text string, base, depth int, alreadyParsed bool) {
	if text == "" {
		return
	}
	if depth > maxContentDepth {
		c.hit(base, "nested encoding")
		return
	}
	type layer struct {
		inspection
		depth int
	}
	queue := []layer{{inspection{text: text}, depth}}
	var seen map[string]bool
	for len(queue) > 0 {
		v := queue[0]
		queue = queue[1:]
		hit := func(i int, kind string) { c.hit(base+v.original(i), kind) }
		jsonField := c.fields && isJSON(v.text)
		c.plain(v.text, jsonField, hit)
		// Parsing a decoded field can only add findings. It never replaces
		// the plain pass or terminates traversal of the remaining views.
		if c.fields {
			if jsonField {
				c.json(v.text, v.depth, hit)
			} else {
				checkJSONMembers(v.text, hit)
			}
			if (!alreadyParsed || v.depth != depth) && markupStart.MatchString(v.text) {
				nested := c
				nested.hit = hit
				nested.markup(v.text, 0, v.depth+1)
			}
		}
		if !strings.ContainsAny(v.text, "%&\\<") {
			continue
		}
		for _, d := range decodings {
			next, changed := v.decode(d)
			if !changed || seen[next.text] {
				continue
			}
			if v.depth >= maxContentDepth || len(seen) >= 64 {
				hit(0, "nested encoding")
				return
			}
			if seen == nil {
				seen = map[string]bool{}
			}
			seen[next.text] = true
			queue = append(queue, layer{next, v.depth + 1})
		}
	}
}

func credentialCarrier(tag html.Token, protectedSelect bool) bool {
	if tag.Data == "option" {
		return protectedSelect
	}
	if tag.Data == "clipboard-copy" {
		return true
	}
	var name, id, inputType, property, equiv, autocomplete string
	var marker bool
	for _, a := range tag.Attr {
		switch a.Key {
		case "name":
			name = a.Val
		case "id":
			id = a.Val
		case "type":
			inputType = strings.ToLower(a.Val)
		case "property":
			property = a.Val
		case "http-equiv":
			equiv = a.Val
		case "autocomplete":
			autocomplete = a.Val
		default:
			if strings.HasPrefix(a.Key, "data-") && credentialAttribute(a.Key) {
				marker = true
			}
		}
	}
	if marker {
		return true
	}
	if tag.Data == "select" || tag.Data == "input" && (inputType == "checkbox" || inputType == "radio") {
		return matchesKey(name, true)
	}
	if tag.Data == "input" && (inputType == "hidden" || inputType == "password" || strings.Contains(strings.ToLower(autocomplete), "password")) {
		return true
	}
	return sensitiveKey(name) || sensitiveKey(id) || sensitiveKey(property) || sensitiveKey(equiv)
}

func protectedAttribute(tag, name string, carrier bool) bool {
	if credentialAttribute(name) {
		return true
	}
	if !carrier {
		return false
	}
	switch tag {
	case "meta":
		return name == "content"
	case "input", "textarea", "option", "select", "button", "clipboard-copy":
		return name == "value"
	}
	return false
}

func (c contentCheck) markup(text string, base, depth int) {
	if depth > maxContentDepth {
		c.hit(base, "nested encoding")
		return
	}
	z := html.NewTokenizer(strings.NewReader(text))
	pos := 0
	textStart := 0
	protected := ""
	flush := func() {
		if textStart == pos {
			return
		}
		v := text[textStart:pos]
		if protected != "" && !masked(strings.TrimSpace(v)) {
			c.hit(base+textStart, "credential field")
		}
		// The tokenizer can return the entire input as one text node. Still
		// inspect its decoded forms, but do not parse that same node again.
		joined, joinedBreak := (inspection{text: v}).decode(decodings[3])
		joined, decoded := joined.decode(decodings[0])
		if joinedBreak || decoded {
			nested := c
			nested.hit = func(i int, k string) { c.hit(base+textStart+joined.original(i), k) }
			nested.inspectValue(joined.text, 0, depth, false)
		} else {
			c.inspectValue(v, base+textStart, depth, len(v) == len(text))
		}
		textStart = pos
	}
	for {
		kind := z.Next()
		if kind == html.ErrorToken {
			flush()
			if pos < len(text) {
				tail := text[pos:]
				c.inspectValue(tail, base+pos, depth, true)
				// The tokenizer exposes its incomplete final tag as raw bytes.
				// Ask it which minimal terminator completes that actual tag.
				for _, suffix := range []string{">", `">`, "'>"} {
					complete := tail + suffix
					probe := html.NewTokenizer(strings.NewReader(complete))
					kind := probe.Next()
					if (kind == html.StartTagToken || kind == html.SelfClosingTagToken) && len(probe.Raw()) == len(complete) {
						c.markup(complete, base+pos, depth+1)
						break
					}
				}
			}
			return
		}
		raw := string(z.Raw())
		start := pos
		if kind == html.TextToken || strings.EqualFold(raw, "<wbr>") || strings.EqualFold(raw, "<wbr/>") {
			pos += len(raw)
			continue
		}
		flush()
		pos += len(raw)
		textStart = pos
		if kind == html.EndTagToken {
			if z.Token().Data == protected {
				protected = ""
			}
			continue
		}
		if kind != html.StartTagToken && kind != html.SelfClosingTagToken {
			if kind == html.DoctypeToken {
				for _, a := range z.Token().Attr {
					c.value(a.Val, base+start, depth)
				}
			} else if kind == html.CommentToken {
				content := strings.TrimPrefix(raw, "<!--")
				c.value(strings.TrimSuffix(content, "-->"), base+start+len(raw)-len(content), depth)
			} else {
				c.inspectValue(raw, base+start, depth, true)
			}
			continue
		}
		tag := z.Token()
		credential := credentialCarrier(tag, protected == "select")
		// Inspect original quoted/unquoted attribute bytes. The tokenizer's
		// decoded attributes above establish the carrier even if its name or
		// marker comes after the value. Offsets refer to the original line.
		skip := len(tagName.FindString(raw))
		for index, m := range attribute.FindAllStringSubmatchIndex(raw[skip:], -1) {
			name := strings.ToLower(raw[skip+m[2] : skip+m[3]])
			for j := 4; j < len(m); j += 2 {
				if m[j] < 0 {
					continue
				}
				at := skip + m[j]
				v := raw[at : skip+m[j+1]]
				if !masked(v) && protectedAttribute(tag.Data, name, credential) {
					c.hit(base+start+at, "credential field")
				}
				// The serializer escapes quotes and ampersands in attributes.
				// Interpret the field with those HTML delimiters removed.
				field, _ := (inspection{text: v}).decode(decodings[0])
				child := c
				switch name {
				case "href", "src", "action", "formaction", "poster", "cite":
					child.address = true
				}
				child.hit = func(i int, k string) { c.hit(base+start+at+field.original(i), k) }
				child.value(field.text, 0, depth)
				// HTML also accepts some character references without ';'.
				// Check what a browser reads when that differs from our
				// offset-preserving decode of the serialized field.
				if index < len(tag.Attr) && tag.Attr[index].Val != field.text {
					c.value(tag.Attr[index].Val, base+start+at, depth)
				}
				break
			}
		}
		if credential && (tag.Data == "textarea" || tag.Data == "select") {
			protected = tag.Data
		}
	}
}
