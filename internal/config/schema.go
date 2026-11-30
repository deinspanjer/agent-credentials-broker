package config

import (
	"bytes"
	"embed"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"sync"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/santhosh-tekuri/jsonschema/v6/kind"
)

//go:embed config.schema.json
var baseSchema []byte

//go:embed schemas
var storeSchemas embed.FS

// The schema is internal to the check. Each node may name the rule that its
// failures break ("x-rule", inherited by the nodes below it) and rules for
// single keywords ("x-rules").
type brokerSchema struct {
	schema *jsonschema.Schema
	rules  map[string]schemaRules // by JSON pointer into the document
}

type schemaRules struct {
	rule     string
	keywords map[string]string
}

var compiledSchema = sync.OnceValues(func() (*brokerSchema, error) {
	raw, err := jsonschema.UnmarshalJSON(bytes.NewReader(baseSchema))
	if err != nil {
		return nil, err
	}
	document := raw.(map[string]any)
	stores := document["properties"].(map[string]any)["stores"].(map[string]any)["properties"].(map[string]any)
	for _, name := range StoreTypes() {
		data, err := storeSchemas.ReadFile("schemas/" + name + ".json")
		if err != nil {
			return nil, err
		}
		fragment, err := jsonschema.UnmarshalJSON(bytes.NewReader(data))
		if err != nil {
			return nil, err
		}
		isle := fragment.(map[string]any)
		isle["properties"].(map[string]any)["leaseHours"] = map[string]any{"$ref": "#/$defs/leaseHours"}
		stores[name] = map[string]any{
			"type": "object", "additionalProperties": false, "required": []any{"isles"},
			"x-rule": "store-settings", "x-rules": map[string]any{"required": "isles-required"},
			"properties": map[string]any{
				"isles": map[string]any{
					"type": "object", "minProperties": json.Number("1"),
					"propertyNames":        map[string]any{"$ref": "#/$defs/name", "x-rule": "isle-name"},
					"additionalProperties": isle,
					"x-rules":              map[string]any{"minProperties": "isles-required", "type": "stores-object"},
				},
			},
		}
	}
	c := jsonschema.NewCompiler()
	const resource = "https://agent-credentials-broker.invalid/config.schema.json"
	if err := c.AddResource(resource, document); err != nil {
		return nil, err
	}
	sch, err := c.Compile(resource)
	if err != nil {
		return nil, err
	}
	rules := map[string]schemaRules{}
	var index func(pointer string, value any)
	index = func(pointer string, value any) {
		switch v := value.(type) {
		case map[string]any:
			r := schemaRules{keywords: map[string]string{}}
			r.rule, _ = v["x-rule"].(string)
			if keywords, ok := v["x-rules"].(map[string]any); ok {
				for keyword, rule := range keywords {
					r.keywords[keyword] = rule.(string)
				}
			}
			rules[pointer] = r
			for key, child := range v {
				index(pointer+"/"+strings.NewReplacer("~", "~0", "/", "~1").Replace(key), child)
			}
		case []any:
			for i, child := range v {
				index(pointer+"/"+strconv.Itoa(i), child)
			}
		}
	}
	index("", document)
	return &brokerSchema{sch, rules}, nil
})

type candidate struct {
	rule     string
	priority int
}

// check returns every schema failure, one per path. Where one value breaks
// several keywords, the most specific rule names the failure.
func (s *brokerSchema) check(value any) []Failure {
	found := map[string]candidate{}
	add := func(p path, rule string, priority int) {
		if rule == "" {
			rule = ruleInvalidConfig
		}
		key := p.String()
		if old, ok := found[key]; ok && (old.priority > priority || old.priority == priority && old.rule <= rule) {
			return
		}
		found[key] = candidate{rule, priority}
	}
	settingCase(s.schema, value, nil, add)
	s.propertyNames(s.schema, value, nil, add)
	var verr *jsonschema.ValidationError
	if err := s.schema.Validate(value); errors.As(err, &verr) {
		s.collect(verr, "", value, add)
	} else if err != nil {
		return []Failure{failure(ruleInvalidConfig, nil)}
	}
	failures := make([]Failure, 0, len(found))
	for p, c := range found {
		f := failure(c.rule, nil)
		f.Path = p
		failures = append(failures, f)
	}
	return failures
}

// ruleAt returns the rule that a failure of the schema at location breaks:
// the nearest x-rule at or above it, else inherited, and the rule for
// keyword, if the schema names one, with its priority.
func (s *brokerSchema) ruleAt(location, inherited, keyword string) (rule, own string, priority int) {
	_, pointer, _ := strings.Cut(location, "#")
	rule = inherited
	for p := pointer; ; {
		if r := s.rules[p].rule; r != "" {
			rule = r
			break
		}
		i := strings.LastIndexByte(p, '/')
		if i < 0 {
			break
		}
		p = p[:i]
	}
	if r := s.rules[pointer].keywords[keyword]; keyword != "" && r != "" {
		return rule, r, 2
	}
	return rule, rule, 0
}

func (s *brokerSchema) collect(e *jsonschema.ValidationError, inherited string, value any, add func(path, string, int)) {
	keyword := ""
	if keywords := e.ErrorKind.KeywordPath(); len(keywords) > 0 {
		keyword = keywords[0]
	}
	rule, own, priority := s.ruleAt(e.SchemaURL, inherited, keyword)
	at := path(e.InstanceLocation)
	switch k := e.ErrorKind.(type) {
	case *kind.AdditionalProperties:
		// An unknown key is its own failure, except a permission that the
		// App's set does not know.
		if priority == 0 && rule != "github-app-permission" {
			own = ruleUnknownSetting
		}
		for _, key := range k.Properties {
			add(at.with(key), own, 4)
		}
		return
	case *kind.PropertyNames:
		// propertyNames reports these at their own paths: this error's
		// location can hold another sibling's keys.
		return
	case *kind.Required:
		// A key written with another case is reported as setting-case.
		obj, _ := lookup(value, at).(map[string]any)
		for _, missing := range k.Missing {
			if !hasFold(obj, missing) {
				add(at, own, priority)
				break
			}
		}
		return
	case *kind.AnyOf, *kind.OneOf, *kind.Not:
		// The alternatives' own failures would only repeat this one.
		add(at, own, priority)
		return
	}
	if len(e.Causes) == 0 || priority > 0 {
		add(at, own, priority)
	}
	for _, cause := range e.Causes {
		s.collect(cause, rule, value, add)
	}
}

func lookup(value any, p path) any {
	for _, key := range p {
		switch v := value.(type) {
		case map[string]any:
			value = v[key]
		case []any:
			i, err := strconv.Atoi(key)
			if err != nil || i < 0 || i >= len(v) {
				return nil
			}
			value = v[i]
		default:
			return nil
		}
	}
	return value
}

func hasFold(obj map[string]any, name string) bool {
	for key := range obj {
		if strings.EqualFold(key, name) {
			return true
		}
	}
	return false
}

// propertyNames reports each key that its object's propertyNames schema
// rejects, at the key's path. jsonschema v6.0.3 gives such a failure the
// validator's location slice without a copy (validator.go, objValidate), so
// a later sibling's key can overwrite it, and collect skips those failures.
// Every propertyNames in the broker's schema lies under properties,
// additionalProperties, items, or $ref, which this walk follows.
func (s *brokerSchema) propertyNames(sch *jsonschema.Schema, value any, p path, add func(path, string, int)) {
	if sch == nil {
		return
	}
	s.propertyNames(sch.Ref, value, p, add)
	switch v := value.(type) {
	case map[string]any:
		for name, child := range v {
			if names := sch.PropertyNames; names != nil && names.Validate(name) != nil {
				_, own, priority := s.ruleAt(names.Location, "", "propertyNames")
				if own == "" {
					own = ruleInvalidConfig
				}
				add(p.with(name), own, priority)
			}
			setting := sch.Properties[name]
			if setting == nil {
				setting, _ = sch.AdditionalProperties.(*jsonschema.Schema)
			}
			s.propertyNames(setting, child, p.with(name), add)
		}
	case []any:
		for i, item := range v {
			s.propertyNames(sch.Items2020, item, p.with(strconv.Itoa(i)), add)
		}
	}
}

// settingCase reports a key that differs from a fixed setting only in case.
// A map of user-chosen names may hold a fixed name and another entry that
// differs from it in case, such as permission sets "default" and "Default".
func settingCase(s *jsonschema.Schema, value any, p path, add func(path, string, int)) {
	if s == nil {
		return
	}
	settingCase(s.Ref, value, p, add)
	switch v := value.(type) {
	case map[string]any:
		for name, child := range v {
			setting := s.Properties[name]
			if setting == nil {
				additional, _ := s.AdditionalProperties.(*jsonschema.Schema)
				for key := range s.Properties {
					if _, present := v[key]; strings.EqualFold(key, name) && (additional == nil || !present) {
						add(p.with(name), ruleSettingCase, 5)
					}
				}
				setting = additional
			}
			settingCase(setting, child, p.with(name), add)
		}
	case []any:
		for i, item := range v {
			settingCase(s.Items2020, item, p.with(strconv.Itoa(i)), add)
		}
	}
}
