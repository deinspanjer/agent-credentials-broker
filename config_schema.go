package main

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/santhosh-tekuri/jsonschema/v6/kind"
)

//go:embed config.schema.json
var baseConfigSchema []byte

//go:embed service/config-diagnostics.json
var configDiagnosticData []byte

type configDiagnostic string

const (
	invalidConfig               configDiagnostic = "invalid-config"
	incompatibleCredentialRoles configDiagnostic = "credential-role-conflict"
	incompatibleStoreLocators   configDiagnostic = "locator-role-conflict"
)

var configDiagnostics = func() map[configDiagnostic]string {
	var catalog map[configDiagnostic]string
	if err := json.Unmarshal(configDiagnosticData, &catalog); err != nil {
		panic("invalid configuration diagnostic catalog")
	}
	return catalog
}()

func (e configDiagnostic) Error() string {
	if text, ok := configDiagnostics[e]; ok {
		return text
	}
	return configDiagnostics[invalidConfig]
}

func configProblem(err error) configDiagnostic {
	var diagnostic configDiagnostic
	if errors.As(err, &diagnostic) && configDiagnostics[diagnostic] != "" {
		return diagnostic
	}
	return invalidConfig
}

func configMessage(err error) string { return configProblem(err).Error() }

type storeType struct {
	construct storeConstructor
	schema    string
}

type brokerSchema struct {
	document map[string]any
	schema   *jsonschema.Schema
	rules    map[string]schemaRules
}

type schemaRules struct {
	rule     configDiagnostic
	keywords map[string]configDiagnostic
}

var defaultBrokerSchema = sync.OnceValues(func() (*brokerSchema, error) {
	return compileConfigSchema(storeTypes)
})

func schemaFor(constructors map[string]storeType) (*brokerSchema, error) {
	if maps.EqualFunc(constructors, storeTypes, func(a, b storeType) bool { return a.schema == b.schema }) {
		return defaultBrokerSchema()
	}
	return compileConfigSchema(constructors)
}

func compileConfigSchema(constructors map[string]storeType) (*brokerSchema, error) {
	raw, err := jsonschema.UnmarshalJSON(bytes.NewReader(baseConfigSchema))
	if err != nil {
		return nil, invalidConfig
	}
	document := raw.(map[string]any)
	properties := document["properties"].(map[string]any)["stores"].(map[string]any)["properties"].(map[string]any)
	for name, store := range constructors {
		data, err := jsonschema.UnmarshalJSON(strings.NewReader(store.schema))
		if err != nil {
			return nil, invalidConfig
		}
		isle := data.(map[string]any)
		isle["properties"].(map[string]any)["leaseHours"] = map[string]any{"$ref": "#/$defs/leaseHours"}
		properties[name] = map[string]any{
			"title": isle["title"], "description": isle["description"],
			"type": "object", "additionalProperties": false, "required": []any{"isles"},
			"x-rule": "store-settings", "x-rules": map[string]any{"required": "isles-required"},
			"properties": map[string]any{
				"isles": map[string]any{
					"title": "Isles", "description": "Groups of credentials that unlock together.",
					"type": "object", "minProperties": json.Number("1"),
					"propertyNames":        map[string]any{"$ref": "#/$defs/isleName", "x-rule": "isle-name"},
					"additionalProperties": isle, "x-rules": map[string]any{"minProperties": "isles-required", "type": "stores-object"},
				},
			},
		}
	}
	c := jsonschema.NewCompiler()
	c.AssertFormat()
	bad := errors.New("invalid format")
	c.RegisterFormat(&jsonschema.Format{Name: "broker-bitbucket-email", Validate: func(v any) error {
		if s, ok := v.(string); ok && !validBitbucketEmail(s) {
			return bad
		}
		return nil
	}})
	c.RegisterFormat(&jsonschema.Format{Name: "broker-integer", Validate: func(v any) error {
		if n, ok := v.(json.Number); ok {
			if _, err := n.Int64(); err != nil {
				return bad
			}
		}
		return nil
	}})
	const resource = "https://agent-credentials-broker.invalid/config.schema.json"
	if err := c.AddResource(resource, document); err != nil {
		return nil, invalidConfig
	}
	sch, err := c.Compile(resource)
	if err != nil {
		return nil, invalidConfig
	}
	rules := map[string]schemaRules{}
	var index func(location string, value any)
	index = func(location string, value any) {
		switch v := value.(type) {
		case map[string]any:
			id, _ := v["x-rule"].(string)
			r := schemaRules{configDiagnostic(id), map[string]configDiagnostic{}}
			if keywords, ok := v["x-rules"].(map[string]any); ok {
				for keyword, id := range keywords {
					r.keywords[keyword] = configDiagnostic(id.(string))
				}
			}
			if r.rule != "" || len(r.keywords) != 0 {
				rules[location] = r
			}
			for key, child := range v {
				index(location+"/"+strings.NewReplacer("~", "~0", "/", "~1").Replace(key), child)
			}
		case []any:
			for i, child := range v {
				index(location+"/"+strconv.Itoa(i), child)
			}
		}
	}
	index("", document)
	return &brokerSchema{document, sch, rules}, nil
}

func printConfigSchema(out, stderr io.Writer) int {
	schema, err := defaultBrokerSchema()
	if err != nil {
		io.WriteString(stderr, invalidConfig.Error()+"\n")
		return 69
	}
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	if enc.Encode(schema.document) != nil {
		return 74
	}
	return 0
}

func (s *brokerSchema) validate(raw []byte) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	value, err := readConfigValue(d)
	if err != nil {
		return configProblem(err)
	}
	if _, err := d.Token(); err != io.EOF {
		return invalidConfig
	}
	if hasSettingCaseError(s.schema, value) {
		return configDiagnostic("setting-case")
	}
	if err := s.schema.Validate(value); err != nil {
		if validation, ok := err.(*jsonschema.ValidationError); ok {
			return s.schemaDiagnostic(validation)
		}
		return invalidConfig
	}
	return nil
}

// Read keys before JSON object decoding can overwrite them.
func readConfigValue(d *json.Decoder) (any, error) {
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
			if _, exists := obj[name]; exists {
				return nil, configDiagnostic("duplicate-key")
			}
			obj[name], err = readConfigValue(d)
			if err != nil {
				return nil, err
			}
		}
		_, err := d.Token()
		return obj, err
	case json.Delim('['):
		arr := []any{}
		for d.More() {
			item, err := readConfigValue(d)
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

func hasSettingCaseError(s *jsonschema.Schema, data any) bool {
	if s == nil {
		return false
	}
	if s.Ref != nil && hasSettingCaseError(s.Ref, data) {
		return true
	}
	switch v := data.(type) {
	case map[string]any:
		for name, value := range v {
			setting := s.Properties[name]
			if setting == nil {
				additional, _ := s.AdditionalProperties.(*jsonschema.Schema)
				for key := range s.Properties {
					_, present := v[key]
					// A user-named map may have both the fixed default and
					// a separately named entry with a different case.
					if strings.EqualFold(key, name) && (additional == nil || !present) {
						return true
					}
				}
				setting = additional
			}
			if hasSettingCaseError(setting, value) {
				return true
			}
		}
	case []any:
		return slices.ContainsFunc(v, func(item any) bool { return hasSettingCaseError(s.Items2020, item) })
	}
	return false
}

func (s *brokerSchema) schemaDiagnostic(root *jsonschema.ValidationError) configDiagnostic {
	best, score := invalidConfig, -1
	var visit func(*jsonschema.ValidationError, configDiagnostic)
	visit = func(e *jsonschema.ValidationError, inherited configDiagnostic) {
		_, pointer, _ := strings.Cut(e.SchemaURL, "#")
		for path := pointer; ; {
			if entry := s.rules[path]; entry.rule != "" {
				inherited = entry.rule
				break
			}
			last := strings.LastIndexByte(path, '/')
			if last < 0 {
				break
			}
			path = path[:last]
		}
		keyword := strings.Join(e.ErrorKind.KeywordPath(), "/")
		rule := s.rules[pointer].keywords[keyword]
		priority := 0
		if rule != "" {
			priority = 2
		} else {
			rule = inherited
		}
		if _, ok := e.ErrorKind.(*kind.AdditionalProperties); ok {
			priority = 4
			if s.rules[pointer].keywords["additionalProperties"] == "" && rule != "github-app-permission" {
				rule = "unknown-setting"
			}
		}
		if rule == "" {
			rule = invalidConfig
		}
		if len(e.Causes) == 0 || priority > 0 {
			if priority > score || priority == score && rule < best {
				best, score = rule, priority
			}
		}
		for _, child := range e.Causes {
			visit(child, inherited)
		}
	}
	visit(root, "")
	return best
}
