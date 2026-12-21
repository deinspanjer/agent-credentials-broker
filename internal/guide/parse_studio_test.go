//go:build studio

package guide

import (
	"encoding/json"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func TestParseDraftAgreesWithParse(t *testing.T) {
	files, err := filepath.Glob("../../testdata/guide-pages/*.json")
	if err != nil || len(files) == 0 {
		t.Fatalf("guide fixtures: %v, %v", files, err)
	}
	for _, file := range files {
		t.Run(filepath.Base(file), func(t *testing.T) {
			data := readRecipe(t, filepath.Base(file))
			want, strict := Parse(data)
			got, draft, ok := ParseDraft(data)
			if strict != nil || draft != nil || !ok || !reflect.DeepEqual(got, want) {
				t.Fatalf("draft: %v, %t; strict: %v; recipes equal: %t", draft, ok, strict, reflect.DeepEqual(got, want))
			}
		})
	}
}

func recipeValue(doc any, keys []string) any {
	for _, key := range keys {
		switch value := doc.(type) {
		case map[string]any:
			doc = value[key]
		case []any:
			i, _ := strconv.Atoi(key)
			doc = value[i]
		default:
			return nil
		}
	}
	return doc
}

func TestParseDraftKeepsWhatIsMissing(t *testing.T) {
	for _, field := range strings.Fields(`
		name title version service credential origin routes languages open steps
		states.0.id states.0.label states.0.recognize states.0.byHand
		steps.0.id steps.0.label steps.0.recognize steps.0.byHand steps.0.done
		steps.0.read.name.kind steps.0.read.name.control steps.0.read.name.app
		steps.0.read.expiry.options
		steps.0.fill.0.field steps.0.fill.0.label steps.0.fill.0.control steps.0.fill.0.set
		steps.0.fill.0.reading steps.0.fill.0.app steps.0.fill.1.options
		steps.0.preset.0.fill steps.0.preset.0.parameter
		steps.0.done.0.reading steps.0.done.0.op
		steps.3.next.label steps.3.next.control steps.3.next.when.0.reading steps.3.next.when.0.op
		steps.0.added.0.label steps.0.added.0.reading
		scrub.collect scrub.collect.0.kind scrub.collect.0.control
	`) {
		t.Run(field, func(t *testing.T) {
			keys := strings.Split(field, ".")
			parent := keys[:len(keys)-1]
			last := keys[len(keys)-1]
			data := edit(t, "form.json", func(doc map[string]any) {
				doc["scrub"] = map[string]any{"collect": []any{map[string]any{
					"kind": "login", "control": map[string]any{"css": "#login"},
				}}}
				step(doc, 0)["added"] = []any{map[string]any{"label": "Name added", "reading": "named"}}
				step(doc, 3)["next"].(map[string]any)["when"] = []any{map[string]any{"reading": "button", "op": "equals", "value": 0}}
				delete(recipeValue(doc, parent).(map[string]any), last)
			})
			r, failures, ok := ParseDraft(data)
			atPath := slices.DeleteFunc(slices.Clone(failures), func(f Failure) bool { return f.Path != field })
			if !ok || r == nil || len(atPath) != 1 {
				t.Fatalf("wanted a draft with one failure at %s, got ok=%t, %v", field, ok, failures)
			}
			if strict, _ := Parse(data); strict != nil {
				t.Fatal("strict parse kept the recipe")
			}
			encoded, err := json.Marshal(r)
			if err != nil {
				t.Fatal(err)
			}
			var partial map[string]any
			if err := json.Unmarshal(encoded, &partial); err != nil {
				t.Fatal(err)
			}
			if recipeValue(partial, parent) == nil {
				t.Fatalf("removed the part containing %s", field)
			}
		})
	}
}

func TestParseDraftRefusesWhatIsNotARecipe(t *testing.T) {
	for name, data := range map[string]string{
		"unknown key":         `{"name":"test","unexpected":4}`,
		"repeated key":        `{"name":"first","name":"second"}`,
		"wrong type":          `{"steps":[{"read":{"name":{"options":{"7":7}}}}]}`,
		"wrong version":       `{"version":"1"}`,
		"a step as a string":  `{"steps":["Not a step"]}`,
		"a state as a string": `{"states":["Not a state"]}`,
		"half a file":         `{"name":"test","steps":[`,
		"two objects":         `{} {}`,
	} {
		t.Run(name, func(t *testing.T) {
			r, got, ok := ParseDraft([]byte(data))
			_, want := Parse([]byte(data))
			if r != nil || ok || len(want) == 0 || !slices.Equal(got, want) {
				t.Fatalf("draft: %v, %t; strict: %v", got, ok, want)
			}
		})
	}
}

func TestAStageTwoDraftParses(t *testing.T) {
	r, failures, ok := ParseDraft([]byte(`{"name":"example-token","origin":"https://example.org","steps":[]}`))
	if !ok || r == nil || r.Name != "example-token" || r.Origin != "https://example.org" || len(r.Steps) != 0 {
		t.Fatalf("draft: %+v, failures: %v, ok: %t", r, failures, ok)
	}
	for _, f := range failures {
		if strings.HasPrefix(f.Path, "steps.") {
			t.Errorf("no step owns %v", f)
		}
	}
}

func TestAnEmptyOptionLabelIsAFailure(t *testing.T) {
	data := edit(t, "form.json", func(doc map[string]any) {
		step(doc, 0)["fill"].([]any)[1].(map[string]any)["options"].(map[string]any)["7"] = ""
	})
	r, failures, ok := ParseDraft(data)
	want := []Failure{{"steps.0.fill.1.options.7", textType}}
	if !ok || r == nil || !slices.Equal(failures, want) {
		t.Fatalf("draft: got %v (ok=%t); want %v (ok=true)", failures, ok, want)
	}
	if strict, failures := Parse(data); strict != nil || !slices.Equal(failures, want) {
		t.Fatalf("strict: got %v; want %v", failures, want)
	}
}
