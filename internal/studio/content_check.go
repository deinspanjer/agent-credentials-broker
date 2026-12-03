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
var encodedUnit = regexp.MustCompile("(?i)" + strings.TrimSpace(encodedUnitSource))
var parameter = regexp.MustCompile(`(?:^|[?#&;"'>\s])([^?#&;="'<>\s]+)=`)
var jsonMember = regexp.MustCompile(`("(?:[^"\\]|\\.)*")\s*:\s*`)
var jsonString = regexp.MustCompile(`"(?:[^"\\]|\\.)*"`)
var resetPath = regexp.MustCompile(`(?i)/password[_-]reset/([^/?#]+)`)
var markupStart = regexp.MustCompile(`(?i)<(?:[a-z][a-z0-9:-]*(?:[\s/>])|!--)`)
var tagName = regexp.MustCompile(`^<[^\s/>]+`)
var attribute = regexp.MustCompile(`([^\s=/>]+)(?:\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>]+)))?`)

const maxContentDepth = 8

func masked(s string) bool { return s == "" || s == "SCRUBBED" || s == "TOKEN_PLACEHOLDER" }

func sensitiveKey(key string) bool {
	if !strings.ContainsAny(key, "%&\\<") {
		return credentialKey.MatchString(key)
	}
	// Keys have no surrounding syntax after extraction. Decode their layers
	// before matching dotted/bracketed names and data markers.
	for depth := 0; depth <= maxContentDepth; depth++ {
		if credentialKey.MatchString(key) {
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
	hit      func(int, string)
}

func (c contentCheck) plain(text string, hit func(int, string)) {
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
}

func credentialText(text string, hit func(int, string)) {
	if strings.Contains(text, "=") {
		for _, m := range parameter.FindAllStringSubmatchIndex(text, -1) {
			if !sensitiveKey(text[m[2]:m[3]]) {
				continue
			}
			value := text[m[1]:]
			if end := strings.IndexAny(value, "&#"); end >= 0 {
				value = value[:end]
			}
			if !masked(value) {
				hit(m[2], "credential parameter")
			}
		}
	}
	if strings.Contains(text, "/") {
		for _, m := range resetPath.FindAllStringSubmatchIndex(text, -1) {
			if !masked(text[m[2]:m[3]]) {
				hit(m[2], "credential path")
			}
		}
	}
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

// Read string literals independently so a URL value ends at the JSON
// quote. A map unmarshal would discard earlier duplicate credential keys.
func (c contentCheck) json(text string, depth int, hit func(int, string)) bool {
	start := strings.TrimSpace(text)
	if start == "" || (start[0] != '{' && start[0] != '[') || !json.Valid([]byte(text)) {
		return false
	}
	for _, loc := range jsonString.FindAllStringIndex(text, -1) {
		raw := text[loc[0]+1 : loc[1]-1]
		literal, _ := (inspection{text: raw}).decode(decodings[2])
		rest := strings.TrimLeft(text[loc[1]:], " \t\r\n")
		if strings.HasPrefix(rest, ":") && sensitiveKey(literal.text) {
			rawValue := strings.TrimLeft(rest[1:], " \t\r\n")
			var value string
			if rawValue[0] != '"' || json.NewDecoder(strings.NewReader(rawValue)).Decode(&value) != nil || !masked(value) {
				hit(loc[0], "credential JSON field")
			}
		}
		child := c
		child.hit = func(i int, kind string) { hit(loc[0]+1+literal.original(i), kind) }
		child.value(literal.text, 0, depth+1)
	}
	return true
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
		c.plain(v.text, hit)
		if c.fields {
			if c.json(v.text, v.depth, hit) {
				continue
			}
			if (!alreadyParsed || v.depth != depth) && markupStart.MatchString(v.text) {
				nested := c
				nested.hit = hit
				nested.markup(v.text, 0, v.depth+1)
				continue
			}
			credentialText(v.text, hit)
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
		joined, changed := (inspection{text: v}).decode(decodings[3])
		if changed {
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
				c.hit(base+pos, "incomplete markup")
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
			if kind == html.CommentToken {
				content := strings.TrimPrefix(raw, "<!--")
				c.value(strings.TrimSuffix(content, "-->"), base+start+len(raw)-len(content), depth)
			} else {
				c.inspectValue(raw, base+start, depth, true)
			}
			continue
		}
		tag := z.Token()
		c.value(tag.Data, base+start+1, depth)
		credential := false
		for _, a := range tag.Attr {
			marker := sensitiveKey(a.Key)
			if marker || ((a.Key == "name" || a.Key == "id" || a.Key == "property" || a.Key == "http-equiv") && sensitiveKey(a.Val)) || (a.Key == "type" || a.Key == "autocomplete") && strings.Contains(strings.ToLower(a.Val), "password") {
				credential = true
			}
		}
		// Inspect original quoted/unquoted attribute bytes. The tokenizer's
		// decoded attributes above establish the carrier even if its name or
		// marker comes after the value. Offsets refer to the original line.
		skip := len(tagName.FindString(raw))
		for index, m := range attribute.FindAllStringSubmatchIndex(raw[skip:], -1) {
			name := strings.ToLower(raw[skip+m[2] : skip+m[3]])
			c.value(name, base+start+skip+m[2], depth)
			for j := 4; j < len(m); j += 2 {
				if m[j] < 0 {
					continue
				}
				at := skip + m[j]
				v := raw[at : skip+m[j+1]]
				control := tag.Data == "input" || tag.Data == "button" || tag.Data == "select" || tag.Data == "textarea" || tag.Data == "option"
				if !masked(v) && (sensitiveKey(name) || credential && ((control && name == "value") || (tag.Data == "meta" && name == "content")) || protected == "select" && tag.Data == "option" && name == "value") {
					c.hit(base+start+at, "credential field")
				}
				// The serializer escapes quotes and ampersands in attributes.
				// Interpret the field with those HTML delimiters removed.
				field, _ := (inspection{text: v}).decode(decodings[0])
				child := c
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
		if credential && (tag.Data == "textarea" || tag.Data == "select" || tag.Data == "option" && protected != "select") {
			protected = tag.Data
		}
	}
}
