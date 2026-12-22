//go:build studio

package studio

import (
	"bytes"
	"encoding/json"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/deinspanjer/agent-credentials-broker/internal/guide"
)

type locatorPlace struct {
	path    []string
	control **guide.Matcher
	job     pointJob
	label   string
	effect  string
}

// The same places define both the jobs a click must serve and what it edits.
func locatorPlaces(step *guide.Step, old *guide.Matcher, values guide.Values) []locatorPlace {
	var places []locatorPlace
	key := matcherKey(old, false)
	add := func(control **guide.Matcher, job pointJob, label, effect string, path ...string) {
		if *control != nil && matcherKey(*control, false) == key {
			places = append(places, locatorPlace{path, control, job, label, effect})
		}
	}
	add(&step.Recognize, "", "the step's marker", "the step's marker", "recognize")
	for i, fill := range step.Fill {
		job := pointText
		switch fill.Set {
		case guide.SetCheck:
			job = pointCheck
		case guide.SetOption:
			job = pointChoose
		case guide.SetDate:
			job = pointDate
			if fill.Option != "" {
				job = pointDateOption
			}
		}
		add(&fill.Control, job, fill.Label, "the "+fill.Label+" fill", "fill", strconv.Itoa(i), "control")
	}
	for _, name := range slices.Sorted(maps.Keys(step.Read)) {
		reading := step.Read[name]
		label, job, effect := "the step's check", pointRead, "the "+name+" check"
		for _, item := range step.Added {
			if item.Reading == name {
				label = item.Label
				break
			}
		}
		switch reading.Kind {
		case guide.ReadSet:
			job = pointSet
		case guide.ReadSelection:
			job = pointChoose
		case guide.ReadCount:
			job, effect = "", "the "+name+" count"
		case guide.ReadMatch:
			if _, list := values.StudioValue(reading.App).([]string); list {
				job = ""
			}
		}
		add(&reading.Control, job, label, effect, "read", name, "control")
	}
	if step.Next != nil {
		add(&step.Next.Control, pointNext, step.Next.Label, "the "+step.Next.Label+" action", "next", "control")
	}
	add(&step.Token, pointToken, "the token field", "the token field", "token")
	return places
}

type matcherEdit struct {
	start, end, depth int
	oldFirst, oldLast int
	newFirst, newLast int
}

// replaceLocator parses an independent copy of the file, patches the byte
// spans, then compares the resulting recipe to the intended semantic edit.
func replaceLocator(data []byte, stepID string, old, chosen *guide.Matcher, values guide.Values) ([]byte, []matcherEdit, []string, error) {
	before, ok := parseRecipeFile(data)
	if !ok {
		return nil, nil, nil, errRepairSave
	}
	index := slices.IndexFunc(before.recipe.Steps, func(s *guide.Step) bool { return s.ID == stepID })
	if index < 0 {
		return nil, nil, nil, errRepairSave
	}
	places := locatorPlaces(before.recipe.Steps[index], old, values)
	if len(places) == 0 {
		return nil, nil, nil, errRepairSave
	}
	root := []string{"steps", strconv.Itoa(index)}
	seen := make([]bool, len(places))
	var edits []matcherEdit
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	err := walkRecipeJSON(decoder, data, nil, func(path []string, start, end int) error {
		if !slices.Equal(path[:min(len(path), len(root))], root) {
			return nil
		}
		for i, place := range places {
			if slices.Equal(path[len(root):], place.path) {
				if seen[i] {
					return errRepairSave
				}
				seen[i] = true
				edits = append(edits, matcherEdit{start: start, end: end, depth: len(path)})
				break
			}
		}
		return nil
	})
	if err != nil || len(edits) != len(places) {
		return nil, nil, nil, errRepairSave
	}
	var patched bytes.Buffer
	cursor, delta := 0, 0
	// Every value being replaced is at the same depth as its place in the
	// syntax tree, even when the file puts the whole recipe on one line.
	for i := range edits {
		edit := &edits[i]
		var replacement bytes.Buffer
		encoder := json.NewEncoder(&replacement)
		encoder.SetEscapeHTML(false)
		encoder.SetIndent(strings.Repeat("  ", edit.depth), "  ")
		if encoder.Encode(chosen) != nil {
			return nil, nil, nil, errRepairSave
		}
		next := bytes.TrimSuffix(replacement.Bytes(), []byte("\n"))
		patched.Write(data[cursor:edit.start])
		patched.Write(next)
		edit.oldFirst = 1 + bytes.Count(data[:edit.start], []byte("\n"))
		edit.oldLast = edit.oldFirst + bytes.Count(data[edit.start:edit.end], []byte("\n"))
		edit.newFirst = edit.oldFirst + delta
		edit.newLast = edit.newFirst + bytes.Count(next, []byte("\n"))
		delta = edit.newLast - edit.oldLast
		cursor = edit.end
	}
	patched.Write(data[cursor:])
	var effects []string
	for _, place := range places {
		*place.control = chosen
		effects = append(effects, place.effect)
	}
	after, ok := parseRecipeFile(patched.Bytes())
	if !ok || !reflect.DeepEqual(before.recipe, after.recipe) ||
		slices.ContainsFunc(after.failures, func(f guide.Failure) bool { return !slices.Contains(before.failures, f) }) {
		return nil, nil, nil, errRepairSave
	}
	return patched.Bytes(), edits, effects, nil
}

func walkRecipeJSON(dec *json.Decoder, data []byte, path []string, visit func([]string, int, int) error) error {
	start := int(dec.InputOffset())
	for start < len(data) && strings.ContainsRune(" \r\n\t,:", rune(data[start])) {
		start++
	}
	token, err := dec.Token()
	if err != nil {
		return err
	}
	if token == json.Delim('{') || token == json.Delim('[') {
		for i := 0; dec.More(); i++ {
			key := strconv.Itoa(i)
			if token == json.Delim('{') {
				member, err := dec.Token()
				if err != nil {
					return err
				}
				key = member.(string)
			}
			if err := walkRecipeJSON(dec, data, append(path, key), visit); err != nil {
				return err
			}
		}
		if _, err := dec.Token(); err != nil {
			return err
		}
	}
	return visit(path, start, int(dec.InputOffset()))
}

func beforeRepairLine(line int, edits []matcherEdit) int {
	delta := 0
	for _, edit := range edits {
		if line <= edit.newFirst {
			break
		}
		if line < edit.newLast {
			return edit.oldFirst
		}
		delta = edit.newLast - edit.oldLast
	}
	return line - delta
}
