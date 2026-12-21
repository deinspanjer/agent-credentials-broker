package guide

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"math"
	"slices"
)

// A node is one JSON value with its object keys in file order, so that the
// decoder can name the path of a repeated or unknown key.
type node struct {
	object bool
	keys   []string
	values []*node
	array  []*node
	isArr  bool
	value  any // string, json.Number, bool, or nil
}

func readTree(data []byte) (*node, failures) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	var problems failures
	var read func(p path) (*node, error)
	read = func(p path) (*node, error) {
		token, err := decoder.Token()
		if err != nil {
			return nil, err
		}
		switch token {
		case json.Delim('{'):
			n := &node{object: true}
			for decoder.More() {
				key, err := decoder.Token()
				if err != nil {
					return nil, err
				}
				name := key.(string)
				if slices.Contains(n.keys, name) {
					problems.add(p.key(name), textDuplicate)
				}
				value, err := read(p.key(name))
				if err != nil {
					return nil, err
				}
				n.keys = append(n.keys, name)
				n.values = append(n.values, value)
			}
			_, err := decoder.Token()
			return n, err
		case json.Delim('['):
			n := &node{isArr: true}
			for decoder.More() {
				value, err := read(p.index(len(n.array)))
				if err != nil {
					return nil, err
				}
				n.array = append(n.array, value)
			}
			_, err := decoder.Token()
			return n, err
		default:
			return &node{value: token}, nil
		}
	}
	root, err := read(nil)
	if err == nil {
		if _, err = decoder.Token(); err == io.EOF {
			err = nil
		} else if err == nil {
			err = errors.New("trailing data")
		}
	}
	if err != nil || root == nil || !root.object {
		return nil, failures{{Path: ".", Text: textJSON}}
	}
	return root, problems
}

// shape decodes the tree into a recipe, reporting each unknown key, value
// of the wrong type, and missing required value at its path.
type shape struct {
	problems failures
	invalid  bool
}

func (s *shape) add(p path, text string) {
	s.problems.add(p, text)
	if text != textRequired {
		s.invalid = true
	}
}

// fields returns an object's values by key and reports every key that is
// not allowed. It returns nil when n is not an object.
func (s *shape) fields(n *node, p path, allowed ...string) map[string]*node {
	if n == nil || !n.object {
		s.add(p, textType)
		return nil
	}
	out := make(map[string]*node, len(n.keys))
	for i, key := range n.keys {
		if !slices.Contains(allowed, key) {
			s.add(p.key(key), textUnknown)
			continue
		}
		out[key] = n.values[i]
	}
	return out
}

func (s *shape) str(f map[string]*node, p path, key string, required bool) string {
	n, ok := f[key]
	if !ok {
		if required {
			s.add(p.key(key), textRequired)
		}
		return ""
	}
	text, ok := n.value.(string)
	if !ok || n.object || n.isArr {
		s.add(p.key(key), textType)
		return ""
	}
	if text == "" && required {
		s.add(p.key(key), textRequired)
	}
	return text
}

func (s *shape) integer(f map[string]*node, p path, key string, required bool) int {
	n, ok := f[key]
	if !ok {
		if required {
			s.add(p.key(key), textRequired)
		}
		return 0
	}
	number, ok := n.value.(json.Number)
	value, err := number.Int64()
	if !ok || err != nil || value < math.MinInt32 || value > math.MaxInt32 {
		s.add(p.key(key), textType)
		return 0
	}
	return int(value)
}

func (s *shape) boolean(f map[string]*node, p path, key string) bool {
	n, ok := f[key]
	if !ok {
		return false
	}
	value, ok := n.value.(bool)
	if !ok {
		s.add(p.key(key), textType)
	}
	return value
}

func (s *shape) list(f map[string]*node, p path, key string, required bool) []*node {
	n, ok := f[key]
	if !ok {
		if required {
			s.add(p.key(key), textRequired)
		}
		return nil
	}
	if !n.isArr {
		s.add(p.key(key), textType)
		return nil
	}
	if len(n.array) == 0 && required {
		s.add(p.key(key), textRequired)
	}
	return n.array
}

func (s *shape) strings(f map[string]*node, p path, key string, required bool) []string {
	var out []string
	for i, n := range s.list(f, p, key, required) {
		text, ok := n.value.(string)
		if !ok || n.object || n.isArr {
			s.add(p.key(key).index(i), textType)
			continue
		}
		out = append(out, text)
	}
	return out
}

func (s *shape) labels(f map[string]*node, p path, key string) map[string]string {
	n, ok := f[key]
	if !ok {
		return nil
	}
	if !n.object {
		s.add(p.key(key), textType)
		return nil
	}
	out := make(map[string]string, len(n.keys))
	for i, name := range n.keys {
		text, ok := n.values[i].value.(string)
		if !ok {
			s.add(p.key(key, name), textType)
			continue
		}
		if text == "" {
			// Keep the strict diagnostic, but an empty label has the right shape.
			s.problems.add(p.key(key, name), textType)
			continue
		}
		out[name] = text
	}
	return out
}

func (s *shape) matcher(f map[string]*node, p path, key string, required bool) *Matcher {
	n, ok := f[key]
	if !ok {
		if required {
			s.add(p.key(key), textRequired)
		}
		return nil
	}
	return s.matcherNode(n, p.key(key))
}

func (s *shape) matcherNode(n *node, p path) *Matcher {
	f := s.fields(n, p, "label", "role", "text", "named", "css", "within")
	if f == nil {
		return nil
	}
	m := &Matcher{
		Label: s.str(f, p, "label", false),
		Role:  s.str(f, p, "role", false),
		Text:  s.str(f, p, "text", false),
		Named: s.str(f, p, "named", false),
		CSS:   s.str(f, p, "css", false),
	}
	if within, ok := f["within"]; ok {
		m.Within = s.matcherNode(within, p.key("within"))
	}
	return m
}

func (s *shape) conditions(f map[string]*node, p path, key string, required bool) []*Condition {
	var out []*Condition
	for i, n := range s.list(f, p, key, required) {
		at := p.key(key).index(i)
		c := s.fields(n, at, "reading", "op", "app", "value", "days", "not")
		if c == nil {
			continue
		}
		condition := &Condition{
			Reading: s.str(c, at, "reading", true),
			Op:      s.str(c, at, "op", true),
			App:     s.str(c, at, "app", false),
			Not:     s.boolean(c, at, "not"),
		}
		if _, ok := c["days"]; ok {
			days := s.integer(c, at, "days", false)
			condition.Days = &days
		}
		if v, ok := c["value"]; ok {
			switch value := v.value.(type) {
			case string:
				condition.Value = value
			case json.Number:
				whole, err := value.Int64()
				if err != nil || v.object || v.isArr {
					s.add(at.key("value"), textType)
				}
				condition.Value = int(whole)
			default:
				s.add(at.key("value"), textType)
			}
		}
		out = append(out, condition)
	}
	return out
}

// decode retains the recipe even if its shape has problems. A draft may
// keep missing required values but cannot keep a structural error.
func decode(data []byte) (recipe *Recipe, problems []Failure, completeShape bool) {
	root, problems := readTree(data)
	if root == nil {
		return nil, problems, false
	}
	s := &shape{problems: problems, invalid: len(problems) != 0}
	var p path
	f := s.fields(root, p, "name", "title", "version", "service", "credential", "origin", "routes",
		"languages", "open", "tokenForm", "states", "steps", "scrub")
	r := &Recipe{
		Name:       s.str(f, p, "name", true),
		Title:      s.str(f, p, "title", true),
		Version:    s.integer(f, p, "version", true),
		Service:    s.str(f, p, "service", true),
		Credential: s.str(f, p, "credential", true),
		Origin:     s.str(f, p, "origin", true),
		Routes:     s.strings(f, p, "routes", true),
		Languages:  s.strings(f, p, "languages", true),
		Open:       s.str(f, p, "open", true),
		TokenForm:  s.str(f, p, "tokenForm", false),
	}
	for i, n := range s.list(f, p, "states", false) {
		at := p.key("states").index(i)
		sf := s.fields(n, at, "id", "label", "recognize", "byHand")
		if sf == nil {
			continue
		}
		r.States = append(r.States, &State{
			ID:        s.str(sf, at, "id", true),
			Label:     s.str(sf, at, "label", true),
			Recognize: s.matcher(sf, at, "recognize", true),
			ByHand:    s.str(sf, at, "byHand", true),
		})
	}
	for i, n := range s.list(f, p, "steps", true) {
		if step := s.step(n, p.key("steps").index(i)); step != nil {
			r.Steps = append(r.Steps, step)
		}
	}
	if n, ok := f["scrub"]; ok {
		at := p.key("scrub")
		if sf := s.fields(n, at, "collect"); sf != nil {
			r.Scrub = &Scrub{}
			for i, c := range s.list(sf, at, "collect", true) {
				cat := at.key("collect").index(i)
				cf := s.fields(c, cat, "kind", "control", "attribute", "pattern")
				if cf == nil {
					continue
				}
				r.Scrub.Collect = append(r.Scrub.Collect, &Collect{
					Kind:      s.str(cf, cat, "kind", true),
					Control:   s.matcher(cf, cat, "control", true),
					Attribute: s.str(cf, cat, "attribute", false),
					Pattern:   s.str(cf, cat, "pattern", false),
				})
			}
		}
	}
	return r, s.problems, !s.invalid
}

func (s *shape) step(n *node, p path) *Step {
	f := s.fields(n, p, "id", "label", "recognize", "read", "fill", "preset", "done", "next", "added", "token", "byHand")
	if f == nil {
		return nil
	}
	// Read and Done may be missing on an action step; the check requires
	// them on any other.
	step := &Step{
		ID:        s.str(f, p, "id", true),
		Label:     s.str(f, p, "label", true),
		Recognize: s.matcher(f, p, "recognize", true),
		Token:     s.matcher(f, p, "token", false),
		ByHand:    s.str(f, p, "byHand", true),
		Done:      s.conditions(f, p, "done", false),
	}
	if read, ok := f["read"]; ok && read.object {
		step.Read = make(map[string]*Reading, len(read.keys))
		for i, name := range read.keys {
			at := p.key("read", name)
			rf := s.fields(read.values[i], at, "kind", "control", "options", "app")
			if rf == nil {
				continue
			}
			step.Read[name] = &Reading{
				Kind:    s.str(rf, at, "kind", true),
				Control: s.matcher(rf, at, "control", true),
				Options: s.labels(rf, at, "options"),
				App:     s.str(rf, at, "app", false),
			}
		}
	} else if ok {
		s.add(p.key("read"), textType)
	}
	for i, n := range s.list(f, p, "fill", false) {
		at := p.key("fill").index(i)
		ff := s.fields(n, at, "field", "label", "control", "set", "app", "option", "options", "reading")
		if ff == nil {
			continue
		}
		step.Fill = append(step.Fill, &Fill{
			Field:   s.str(ff, at, "field", true),
			Label:   s.str(ff, at, "label", true),
			Control: s.matcher(ff, at, "control", true),
			Set:     s.str(ff, at, "set", true),
			App:     s.str(ff, at, "app", false),
			Option:  s.str(ff, at, "option", false),
			Options: s.labels(ff, at, "options"),
			Reading: s.str(ff, at, "reading", true),
		})
	}
	for i, n := range s.list(f, p, "preset", false) {
		at := p.key("preset").index(i)
		pf := s.fields(n, at, "fill", "parameter")
		if pf == nil {
			continue
		}
		step.Preset = append(step.Preset, &Preset{
			Fill:      s.str(pf, at, "fill", true),
			Parameter: s.str(pf, at, "parameter", true),
		})
	}
	if n, ok := f["next"]; ok {
		at := p.key("next")
		if nf := s.fields(n, at, "label", "control", "submits", "when", "afterFill"); nf != nil {
			step.Next = &Next{
				Label:     s.str(nf, at, "label", true),
				Control:   s.matcher(nf, at, "control", true),
				Submits:   s.boolean(nf, at, "submits"),
				When:      s.conditions(nf, at, "when", false),
				AfterFill: s.boolean(nf, at, "afterFill"),
			}
		}
	}
	for i, n := range s.list(f, p, "added", false) {
		at := p.key("added").index(i)
		af := s.fields(n, at, "label", "reading")
		if af == nil {
			continue
		}
		step.Added = append(step.Added, &Added{Label: s.str(af, at, "label", true), Reading: s.str(af, at, "reading", true)})
	}
	return step
}
