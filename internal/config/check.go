package config

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"unicode"
)

//go:embed diagnostics.json
var catalogueData []byte

// The catalogue maps each rule identifier to its fixed text.
var catalogue = func() map[string]string {
	var c map[string]string
	if err := json.Unmarshal(catalogueData, &c); err != nil {
		panic("invalid configuration diagnostic catalogue")
	}
	return c
}()

// The rules that Go code returns. Schema rules come from x-rule annotations.
const (
	ruleConfigOpen     = "config-open"
	ruleAccountHome    = "account-home"
	ruleInvalidConfig  = "invalid-config"
	ruleDuplicateKey   = "duplicate-key"
	ruleUnknownSetting = "unknown-setting"
	ruleSettingCase    = "setting-case"
	ruleLeaseHours     = "lease-hours"
	ruleGitHubApp      = "github-app"
	ruleMappingDup     = "mapping-duplicate"
	ruleUnmapped       = "unmapped-credential"
	ruleGrantOwner     = "grant-owner"
	ruleRouteOverlap   = "github-identity-overlap"
	ruleUpstreamGrant  = "github-upstream-grant"
	ruleGistOverlap    = "github-gist-overlap"
	ruleAppOverlap     = "github-app-overlap"
	ruleAppRoute       = "github-app-identity-overlap"
	ruleSignerConflict = "signing-pair-conflict"
	ruleCredentialRole = "credential-role-conflict"
	ruleLocatorRole    = "locator-role-conflict"
)

// A Failure is one broken rule: a stable identifier, the path of keys to the
// setting, and the rule's fixed text. It never holds a value from the file.
type Failure struct {
	Rule string `json:"rule"`
	Path string `json:"path"`
	Text string `json:"text"`
}

func (f Failure) Error() string { return f.Text }

// Line is the failure as config-check prints it.
func (f Failure) Line() string { return f.Rule + " " + f.Path + " " + f.Text }

func failure(rule string, p path) Failure {
	text, ok := catalogue[rule]
	if !ok {
		rule, text = ruleInvalidConfig, catalogue[ruleInvalidConfig]
	}
	return Failure{rule, p.String(), text}
}

// A path is the keys from the top of the file to a setting.
type path []string

func (p path) with(keys ...string) path { return append(slices.Clip(p), keys...) }

// String joins the keys with ".". A key of anything other than ASCII letters,
// digits, "_" and "-" is a JSON string with spaces and controls escaped, so a
// path is one field of a config-check line.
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
		case unicode.IsSpace(r) || unicode.IsControl(r) || r == ' ' || r == ' ':
			fmt.Fprintf(&b, `\u%04x`, r)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// Check returns every failure of a draft, in file order; none for a draft the
// daemon would accept. It opens no store, contacts no provider, and writes
// nothing.
func Check(data []byte) []Failure {
	_, failures := parse(data)
	return failures
}

// parse runs the tiers in order. A tier runs only when every tier before it
// passed, because its rules assume the shape that the earlier tiers check.
func parse(data []byte) (*Config, []Failure) {
	if json.Unmarshal(data, new(any)) != nil {
		return nil, []Failure{failure(ruleInvalidConfig, nil)}
	}
	doc, failures := readDocument(data)
	if len(failures) > 0 {
		return nil, failures
	}
	schema, err := compiledSchema()
	if err != nil {
		return nil, []Failure{failure(ruleInvalidConfig, nil)}
	}
	if failures := schema.check(doc.value); len(failures) > 0 {
		return nil, doc.sorted(failures)
	}
	cfg, failures := decode(data, doc)
	if len(failures) > 0 {
		return nil, failures
	}
	return cfg, doc.sorted(relations(cfg, userHome))
}

// A document is the file's value with the position of each key in the file.
type document struct {
	value    any
	position map[string]int
}

// readDocument reads keys before object decoding can overwrite them, and
// reports every repeated key with its path.
func readDocument(data []byte) (document, []Failure) {
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	doc := document{position: map[string]int{".": 0}}
	var failures []Failure
	var read func(p path) (any, error)
	read = func(p path) (any, error) {
		token, err := d.Token()
		if err != nil {
			return nil, err
		}
		switch token {
		case json.Delim('{'):
			obj := map[string]any{}
			for d.More() {
				key, err := d.Token()
				if err != nil {
					return nil, err
				}
				name := key.(string)
				at := p.with(name)
				_, repeated := obj[name]
				if repeated {
					failures = append(failures, failure(ruleDuplicateKey, at))
				} else {
					doc.position[at.String()] = len(doc.position)
				}
				value, err := read(at)
				if err != nil {
					return nil, err
				}
				if !repeated {
					obj[name] = value
				}
			}
			_, err := d.Token()
			return obj, err
		case json.Delim('['):
			arr := []any{}
			for d.More() {
				at := p.with(fmt.Sprint(len(arr)))
				doc.position[at.String()] = len(doc.position)
				item, err := read(at)
				if err != nil {
					return nil, err
				}
				arr = append(arr, item)
			}
			_, err := d.Token()
			return arr, err
		}
		return token, nil
	}
	value, err := read(nil)
	if err != nil {
		return document{}, []Failure{failure(ruleInvalidConfig, nil)}
	}
	if _, err := d.Token(); err != io.EOF {
		return document{}, []Failure{failure(ruleInvalidConfig, nil)}
	}
	doc.value = value
	return doc, failures
}

// sorted puts failures in file order: by the position of the failing key, or
// of its nearest key in the file.
func (doc document) sorted(failures []Failure) []Failure {
	at := func(f Failure) int {
		p := f.Path
		for {
			if n, ok := doc.position[p]; ok {
				return n
			}
			i := lastSeparator(p)
			if i < 0 {
				return 0
			}
			p = p[:i]
		}
	}
	slices.SortStableFunc(failures, func(a, b Failure) int {
		if n := at(a) - at(b); n != 0 {
			return n
		}
		return strings.Compare(a.Rule, b.Rule)
	})
	return slices.CompactFunc(failures, func(a, b Failure) bool { return a == b })
}

// lastSeparator finds the last "." outside a quoted segment.
func lastSeparator(p string) int {
	last, quoted := -1, false
	for i := 0; i < len(p); i++ {
		switch {
		case quoted && p[i] == '\\':
			i++
		case p[i] == '"':
			quoted = !quoted
		case !quoted && p[i] == '.':
			last = i
		}
	}
	return last
}

// decode runs the daemon's typed decode. Whole-number settings are plain Go
// integers, so a number with a fraction or an exponent fails here, under the
// setting's own rule, even where JSON Schema's integer accepted it.
func decode(data []byte, doc document) (*Config, []Failure) {
	var typed struct {
		Config
		Stores map[string]struct {
			Isles map[string]*Isle `json:"isles"`
		} `json:"stores"`
	}
	if err := json.Unmarshal(data, &typed); err != nil {
		var mismatch *json.UnmarshalTypeError
		if !errors.As(err, &mismatch) {
			return nil, []Failure{failure(ruleInvalidConfig, nil)}
		}
		// Field holds the keys from the root; Value holds the number, which
		// stays unprinted.
		p, ok := resolveField(doc.value, mismatch.Field)
		if !ok {
			return nil, []Failure{failure(ruleInvalidConfig, nil)}
		}
		rule := ruleInvalidConfig
		switch p[len(p)-1] {
		case "leaseHours":
			rule = ruleLeaseHours
		case "appId", "installationId":
			rule = ruleGitHubApp
		}
		return nil, []Failure{failure(rule, p)}
	}
	var raw struct {
		Stores map[string]struct {
			Isles map[string]json.RawMessage `json:"isles"`
		} `json:"stores"`
	}
	if json.Unmarshal(data, &raw) != nil {
		return nil, []Failure{failure(ruleInvalidConfig, nil)}
	}
	cfg := typed.Config
	for store, s := range typed.Stores {
		for name, isle := range s.Isles {
			isle.Store, isle.Name, isle.Settings = store, name, raw.Stores[store].Isles[name]
			cfg.Isles = append(cfg.Isles, isle)
		}
	}
	slices.SortFunc(cfg.Isles, func(a, b *Isle) int {
		return doc.position[path{"stores", a.Store, "isles", a.Name}.String()] -
			doc.position[path{"stores", b.Store, "isles", b.Name}.String()]
	})
	return &cfg, nil
}

// resolveField splits a decoder field path into the file's keys. A key may
// itself hold a ".", so try each key that the field starts with.
func resolveField(value any, field string) (path, bool) {
	obj, ok := value.(map[string]any)
	if !ok || field == "" {
		return nil, false
	}
	for key, child := range obj {
		if field == key {
			return path{key}, true
		}
		if rest, ok := strings.CutPrefix(field, key+"."); ok {
			if p, ok := resolveField(child, rest); ok {
				return append(path{key}, p...), true
			}
		}
	}
	return nil, false
}
