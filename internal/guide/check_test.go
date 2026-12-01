package guide

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func readRecipe(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "testdata", "guide-pages", name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// edit decodes a test recipe, changes it, and encodes it again.
func edit(t *testing.T, name string, change func(doc map[string]any)) []byte {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal(readRecipe(t, name), &doc); err != nil {
		t.Fatal(err)
	}
	change(doc)
	data, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func step(doc map[string]any, i int) map[string]any {
	return doc["steps"].([]any)[i].(map[string]any)
}

func TestTestRecipesPass(t *testing.T) {
	for _, name := range []string{"form.json", "wizard.json", "review.json"} {
		if failures := Check(readRecipe(t, name)); len(failures) > 0 {
			t.Errorf("%s: %v", name, failures)
		}
	}
}

func TestCheckNamesThePath(t *testing.T) {
	cases := []struct {
		name   string
		change func(doc map[string]any)
		want   Failure
	}{
		{"unknown key", func(doc map[string]any) { step(doc, 1)["colour"] = "red" },
			Failure{"steps.1.colour", textUnknown}},
		{"unknown key in a matcher", func(doc map[string]any) {
			step(doc, 0)["recognize"].(map[string]any)["xpath"] = "//h2"
		}, Failure{"steps.0.recognize.xpath", textUnknown}},
		{"no Recognize", func(doc map[string]any) { delete(step(doc, 2), "recognize") },
			Failure{"steps.2.recognize", textRequired}},
		{"no Read", func(doc map[string]any) { delete(step(doc, 3), "read") },
			Failure{"steps.3.read", textRequired}},
		{"empty Read", func(doc map[string]any) { step(doc, 3)["read"] = map[string]any{} },
			Failure{"steps.3.read", textRequired}},
		{"no Done", func(doc map[string]any) { delete(step(doc, 1), "done") },
			Failure{"steps.1.done", textRequired}},
		{"no By hand", func(doc map[string]any) { delete(step(doc, 4), "byHand") },
			Failure{"steps.4.byHand", textRequired}},
		{"empty By hand", func(doc map[string]any) { step(doc, 4)["byHand"] = "" },
			Failure{"steps.4.byHand", textRequired}},
		{"a fill of an unknown app value", func(doc map[string]any) {
			step(doc, 0)["fill"].([]any)[0].(map[string]any)["app"] = "password"
		}, Failure{"steps.0.fill.0.app", textAppValue}},
		{"a preset parameter the address lacks", func(doc map[string]any) {
			doc["open"] = strings.Replace(doc["open"].(string), "&issues=write", "", 1)
		}, Failure{"steps.2.preset.1.parameter", textPresetParam}},
		{"an http: route", func(doc map[string]any) {
			doc["routes"] = []any{"/tokens/new", "http://guide.test/tokens/created", "/login", "/cases/*"}
		}, Failure{"routes.1", textRoute}},
		{"an http: origin", func(doc map[string]any) { doc["origin"] = "http://guide.test" },
			Failure{"origin", textOrigin}},
		{"a token field before the last step", func(doc map[string]any) {
			step(doc, 3)["token"] = map[string]any{"label": "New token"}
		}, Failure{"steps.3.token", textTokenStep}},
		{"an opening address on another origin", func(doc map[string]any) { doc["open"] = "https://other.test/tokens/new" },
			Failure{"open", textOpen}},
		{"an opening address with an unknown value", func(doc map[string]any) {
			doc["open"] = "https://guide.test/tokens/new?name={password}"
		}, Failure{"open", textOpenValue}},
		{"a fill without a Done condition on its reading", func(doc map[string]any) {
			step(doc, 0)["done"] = []any{map[string]any{"reading": "name", "op": "equals"}}
		}, Failure{"steps.0.fill.1.reading", textFillReading}},
		{"a condition on another step's reading", func(doc map[string]any) {
			step(doc, 1)["done"] = []any{map[string]any{"reading": "contents", "op": "set"}}
		}, Failure{"steps.1.done.0.reading", textCondReading}},
		{"an operator that does not fit", func(doc map[string]any) {
			step(doc, 3)["done"] = []any{map[string]any{"reading": "button", "op": "before", "days": 7}}
		}, Failure{"steps.3.done.0.op", textCondOp}},
		{"a matcher of two kinds", func(doc map[string]any) {
			step(doc, 0)["recognize"] = map[string]any{"label": "Token name", "css": "#name"}
		}, Failure{"steps.0.recognize", textMatcher}},
		{"an option label for an unknown choice", func(doc map[string]any) {
			step(doc, 2)["fill"].([]any)[0].(map[string]any)["options"].(map[string]any)["admin"] = "Admin"
		}, Failure{"steps.2.fill.0.options.admin", textOptions}},
		{"a repeated id", func(doc map[string]any) { step(doc, 1)["id"] = "name-expiry" },
			Failure{"steps.1.id", textID}},
		{"a wrong type", func(doc map[string]any) { doc["version"] = "1" },
			Failure{"version", textType}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			failures := Check(edit(t, "form.json", c.change))
			if !slices.Contains(failures, c.want) {
				t.Fatalf("got %v, want %v", failures, c.want)
			}
			for _, f := range failures {
				if strings.Contains(f.Text, "password") || strings.Contains(f.Text, "admin") {
					t.Fatalf("a failure holds a value: %v", f)
				}
			}
		})
	}
}

func TestCheckRejectsARepeatedKeyAndTrailingData(t *testing.T) {
	data := readRecipe(t, "wizard.json")
	repeated := strings.Replace(string(data), `"version": 1,`, `"version": 1, "version": 2,`, 1)
	if got := Check([]byte(repeated)); !slices.Contains(got, Failure{"version", textDuplicate}) {
		t.Fatalf("repeated key: %v", got)
	}
	if got := Check(append(slices.Clone(data), "{}"...)); !slices.Equal(got, []Failure{{".", textJSON}}) {
		t.Fatalf("trailing data: %v", got)
	}
}

func TestFormatRoundTrips(t *testing.T) {
	recipe, failures := Parse(readRecipe(t, "form.json"))
	if failures != nil {
		t.Fatal(failures)
	}
	data, err := Format(recipe)
	if err != nil {
		t.Fatal(err)
	}
	again, failures := Parse(data)
	if failures != nil {
		t.Fatalf("formatted recipe fails: %v", failures)
	}
	second, _ := Format(again)
	if string(second) != string(data) {
		t.Fatal("formatting is not stable")
	}
}

func TestAppValuesAreTheFixedList(t *testing.T) {
	var names []string
	for _, v := range AppValues() {
		names = append(names, v.Name)
	}
	want := []string{"contentsAccess", "expiryDate", "expiryDays", "issuesAccess", "pullRequestsAccess", "repositories", "repositoryAccess", "tokenName"}
	if !slices.Equal(names, want) {
		t.Fatalf("got %v", names)
	}
}
