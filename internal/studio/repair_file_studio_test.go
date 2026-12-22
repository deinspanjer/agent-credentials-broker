//go:build studio

package studio

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/deinspanjer/agent-credentials-broker/internal/guide"
)

func TestARepairChangesOnlyTheMatcher(t *testing.T) {
	files, err := filepath.Glob("../../testdata/guide-pages/*.json")
	if err != nil || len(files) == 0 {
		t.Fatalf("fixture recipes: %v %v", files, err)
	}
	seen := map[string]bool{}
	next := &guide.Matcher{CSS: "#fixture-chosen"}
	for _, name := range files {
		data := readFixtureBytes(t, name)
		recipe, failures := guide.Parse(data)
		if recipe == nil {
			t.Fatalf("%s: %v", name, failures)
		}
		for _, step := range recipe.Steps {
			var controls []*guide.Matcher
			controls = append(controls, step.Recognize)
			for _, fill := range step.Fill {
				controls = append(controls, fill.Control)
			}
			for _, reading := range step.Read {
				controls = append(controls, reading.Control)
			}
			if step.Next != nil {
				controls = append(controls, step.Next.Control)
			}
			if step.Token != nil {
				controls = append(controls, step.Token)
			}
			for _, control := range controls {
				edited, spans, _, err := replaceLocator(data, step.ID, control, next, testValues())
				if err != nil {
					t.Fatalf("%s step %s: %v", name, step.ID, err)
				}
				spelling := regexp.MustCompile(`\{\s*"css": "#fixture-chosen"\s*\}`).FindAllIndex(edited, -1)
				if len(spelling) != len(spans) {
					t.Fatalf("%s: %d matchers written, %d original spans", name, len(spelling), len(spans))
				}
				before, after := 0, 0
				for i, span := range spans {
					var original guide.Matcher
					if err := json.Unmarshal(data[span.start:span.end], &original); err != nil || !reflect.DeepEqual(control, &original) {
						t.Fatalf("%s: changed something other than the selected matcher", name)
					}
					if !bytes.Equal(data[before:span.start], edited[after:spelling[i][0]]) {
						t.Fatalf("%s: a byte outside a locator changed", name)
					}
					before, after = span.end, spelling[i][1]
				}
				if !bytes.Equal(data[before:], edited[after:]) {
					t.Fatalf("%s: the file suffix changed", name)
				}
				afterRecipe, failures := guide.Parse(edited)
				if afterRecipe == nil {
					t.Fatalf("%s became invalid: %v", name, failures)
				}
				for _, place := range locatorPlaces(afterRecipe.Step(step.ID), next, testValues()) {
					seen[place.path[0]] = true
				}
			}
		}
	}
	for _, kind := range []string{"recognize", "fill", "read", "next", "token"} {
		if !seen[kind] {
			t.Errorf("no repair fixture exercised the %s location", kind)
		}
	}
}

func TestARepairKeepsADraftsFailures(t *testing.T) {
	source := string(readFixtureBytes(t, "../../testdata/guide-pages/wizard.json"))
	recipe, failures := guide.Parse([]byte(source))
	if len(failures) != 0 {
		t.Fatal(failures)
	}
	step := recipe.Steps[0]
	step.Next.When = append(step.Next.When, &guide.Condition{Reading: step.Fill[0].Reading, Op: guide.OpEquals})
	recipe.Steps[1].ByHand = ""
	data, _ := guide.Format(recipe)
	before, why, ok := guide.ParseDraft(data)
	if !ok || len(why) != 1 || before.Steps[1].ByHand != "" {
		t.Fatalf("fixture must keep exactly one unfinished step: %v", why)
	}
	edited, _, _, err := replaceLocator(data, step.ID, step.Fill[0].Control, &guide.Matcher{Named: "token_name"}, testValues())
	if err != nil {
		t.Fatal(err)
	}
	after, next, ok := guide.ParseDraft(edited)
	if !ok || !reflect.DeepEqual(why, next) || after.Steps[1].ByHand != "" ||
		!reflect.DeepEqual(before.Steps[0].Next.When, after.Steps[0].Next.When) {
		t.Fatalf("repair changed the draft's existing failures or action condition: %v", next)
	}
}

func TestARepairKeepsTheFilesLayout(t *testing.T) {
	for _, indent := range []string{"  ", "\t"} {
		// A small recipe whose file order differs from guide.Format.
		data := []byte("{\n" + indent + `"steps":[{"byHand":"Keep this","label":"Name","id":"name","recognize":{ "named" : "old" }}],` +
			"\n" + indent + `"origin":"https://guide.test","routes":["/tokens/new"],"languages":["en"],"name":"fixture"` + "\n}\n")
		edited, _, _, err := replaceLocator(data, "name", &guide.Matcher{Named: "old"},
			&guide.Matcher{Named: "new"}, testValues())
		if err != nil {
			t.Fatal(err)
		}
		const old = `{ "named" : "old" }`
		const newValue = "{\n        \"named\": \"new\"\n      }"
		want := bytes.Replace(data, []byte(old), []byte(newValue), 1)
		if !bytes.Equal(edited, want) {
			t.Fatalf("layout changed outside the matcher:\n%s", strings.TrimSpace(string(edited)))
		}
	}
}
