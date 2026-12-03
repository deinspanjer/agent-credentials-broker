package studio

import (
	"encoding/json"
	"strings"
	"unicode/utf8"

	"golang.org/x/net/html"
)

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

func wholeKey(s string) bool { return s != "" && wholeCredentialKey.MatchString(s) }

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
		suffix := key[strings.LastIndexAny(key, "-_")+1:]
		return wholeKey(s) || wholeKey(key) || wholeKey(suffix)
	})
}

func decodedKeyMatches(key string, matches func(string) bool) bool {
	if !encodingStart.MatchString(key) {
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
	for _, m := range jsonString.FindAllStringIndex(text, -1) {
		start := m[0] + 1
		credentialText(text[start:m[1]-1], false, func(i int, k string) { hit(start+i, k) })
	}
}

func credentialText(text string, address bool, hit func(int, string)) {
	var urls [][2]int
	if !address {
		for _, m := range embeddedURL.FindAllStringSubmatchIndex(text, -1) {
			for i := 2; i < len(m); i += 2 {
				if m[i] >= 0 {
					urls = append(urls, [2]int{m[i], m[i+1]})
					break
				}
			}
		}
	}
	urlEnd := func(start int) int {
		if address {
			return len(text)
		}
		for _, span := range urls {
			if span[0] <= start && start <= span[1] {
				return span[1]
			}
		}
		return -1
	}
	valueAt := func(start, endOfURL int, path bool) string {
		if endOfURL >= 0 {
			rest := text[start:endOfURL]
			if path {
				return urlPathValue.FindString(rest)
			}
			return urlParameterValue.FindString(rest)
		}
		rest := text[start:]
		if path {
			return textPathValue.FindString(rest)
		}
		return assignmentValue.FindString(rest)
	}
	for _, m := range parameter.FindAllStringSubmatchIndex(text, -1) {
		if sensitiveKey(text[m[2]:m[3]]) {
			start := m[1]
			end := urlEnd(start)
			if end < 0 && parameterOperator.MatchString(text[start-2:min(start+1, len(text))]) {
				continue
			}
			value := valueAt(start, end, false)
			if !maskedAssignment(value) {
				hit(m[2], "credential parameter")
			}
		}
	}
	for _, m := range resetPath.FindAllStringIndex(text, -1) {
		if !masked(valueAt(m[1], urlEnd(m[1]), true)) {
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
		case '"': // Inspect the string below.
		default:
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
			if !jsonField && (!alreadyParsed || v.depth != depth) && markupStart.MatchString(v.text) {
				nested := c
				nested.hit = hit
				nested.markup(v.text, 0, v.depth+1)
			}
		}
		if !encodingStart.MatchString(v.text) {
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

type carrierMode int

const (
	noPayload carrierMode = iota
	allValues
	opaqueChoices
)

func (mode carrierMode) protects(value string) bool {
	return mode == allValues || mode == opaqueChoices && !plainChoice.MatchString(value)
}

func credentialCarrier(tag html.Token, selectMode carrierMode) carrierMode {
	if tag.Data == "clipboard-copy" {
		return allValues
	}
	var marked bool
	var name, id, inputType, property, equiv, autocomplete string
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
			if credentialAttribute(a.Key) {
				marked = true
			}
		}
	}
	if tag.Data == "option" {
		if selectMode == noPayload && marked {
			return opaqueChoices
		}
		return selectMode
	}
	if tag.Data == "select" || tag.Data == "input" && (inputType == "checkbox" || inputType == "radio") {
		if matchesKey(name, true) {
			return allValues
		}
		if marked {
			return opaqueChoices
		}
		return noPayload
	}
	if tag.Data == "input" && (inputType == "hidden" || inputType == "password" || strings.Contains(strings.ToLower(autocomplete), "password")) {
		return allValues
	}
	if marked && (tag.Data == "input" || tag.Data == "textarea" || tag.Data == "button") ||
		sensitiveKey(name) || sensitiveKey(id) || sensitiveKey(property) || sensitiveKey(equiv) {
		return allValues
	}
	return noPayload
}

func protectedAttribute(tag, name, value string, carrier carrierMode) bool {
	if credentialAttribute(name) {
		return true
	}
	if !carrier.protects(value) {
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
	var selectMode, textMode carrierMode
	// With no explicit value the browser submits the joined option text,
	// even when markup or comments separate individually plain fragments.
	var implicitOption bool
	var optionText strings.Builder
	var optionStart int
	finishOption := func() {
		if implicitOption {
			value := strings.Trim(optionText.String(), " \t\r\n\f")
			if !masked(value) && opaqueChoices.protects(value) {
				c.hit(base+optionStart, "credential field")
			}
			optionText.Reset()
			implicitOption = false
		}
	}
	flush := func() {
		if textStart == pos {
			return
		}
		v := text[textStart:pos]
		label := strings.Trim(html.UnescapeString(v), " \t\r\n\f")
		if textMode == allValues && !masked(label) {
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
			finishOption()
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
			if implicitOption && kind == html.TextToken {
				optionText.Write(z.Text())
			}
			pos += len(raw)
			continue
		}
		flush()
		pos += len(raw)
		textStart = pos
		if kind == html.EndTagToken {
			switch z.Token().Data {
			case "select":
				selectMode = noPayload
				fallthrough
			case "option", "optgroup", "textarea":
				finishOption()
				textMode = noPayload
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
		credential := credentialCarrier(tag, selectMode)
		switch tag.Data {
		case "select":
			finishOption()
			selectMode = credential
			textMode = noPayload
		case "textarea", "option":
			finishOption()
			textMode = credential
			if tag.Data == "option" && credential == opaqueChoices {
				optionStart = start
				implicitOption = true
				for _, a := range tag.Attr {
					if a.Key == "value" {
						implicitOption = false
						break
					}
				}
			}
		case "optgroup":
			finishOption()
			textMode = noPayload
		}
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
				value := html.UnescapeString(v)
				if !masked(value) && protectedAttribute(tag.Data, name, value, credential) {
					c.hit(base+start+at, "credential field")
				}
				// The serializer escapes quotes and ampersands in attributes.
				// Interpret the field with those HTML delimiters removed.
				field, _ := (inspection{text: v}).decode(decodings[0])
				child := c
				if addressAttribute.MatchString(name) {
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
	}
}
