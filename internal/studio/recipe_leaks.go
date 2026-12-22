package studio

import (
	"encoding/json"
	"errors"
	"io"
	"reflect"
	"slices"
	"strings"

	"github.com/deinspanjer/agent-credentials-broker/internal/guide"
)

// RecipeLeaks checks each decoded JSON scalar separately. Only a member
// declared by the recipe type at that position is exempt from the check
// for a credential-named JSON member.
func RecipeLeaks(text string, personal []Personal) []Finding {
	return recipeLeaks(text, personal, contentField)
}

func recipeLeaks(text string, personal []Personal, mode fieldMode) []Finding {
	const where = "recipe.json"
	decoder := json.NewDecoder(strings.NewReader(text))
	decoder.UseNumber()
	line := 1
	end := 0
	var results []Finding
	read := func() (json.Token, int, error) {
		from := end
		start := from
		for start < len(text) && strings.ContainsRune(" \r\n\t,:", rune(text[start])) {
			start++
		}
		line += strings.Count(text[from:start], "\n")
		token, err := decoder.Token()
		end = int(decoder.InputOffset())
		return token, line, err
	}
	inspect := func(value string, line int, mode fieldMode) {
		for _, f := range inspectText(where, value, personal, mode) {
			f.Line = line
			results = append(results, f)
		}
	}
	recipeType := reflect.TypeFor[guide.Recipe]()
	var value func(reflect.Type, bool, bool) error
	value = func(schema reflect.Type, sensitive, isName bool) error {
		token, line, err := read()
		if err != nil {
			return err
		}
		if sensitive {
			if text, ok := token.(string); !ok || !masked(text) {
				results = append(results, Finding{where, line, "credential JSON field"})
			}
		}
		if schema != nil && schema.Kind() == reflect.Pointer {
			schema = schema.Elem()
		}
		switch token := token.(type) {
		case string:
			start := len(results)
			inspect(token, line, mode)
			if isName {
				for _, finding := range draftNameFindings(where, line, token, personal) {
					if !slices.Contains(results[start:], finding) {
						results = append(results, finding)
					}
				}
			}
		case json.Number:
			inspect(string(token), line, filenameField)
		case json.Delim:
			switch token {
			case '{':
				for decoder.More() {
					key, line, err := read()
					if err != nil {
						return err
					}
					name := key.(string) // Token checks that an object key is a string.
					inspect(name, line, mode)
					field, fixed := recipeMember(schema, name)
					if err := value(field, !fixed && sensitiveKey(name), schema == recipeType && name == "name"); err != nil {
						return err
					}
				}
			case '[':
				var element reflect.Type
				if schema != nil && schema.Kind() == reflect.Slice {
					element = schema.Elem()
				}
				for decoder.More() {
					if err := value(element, false, false); err != nil {
						return err
					}
				}
			}
			_, _, err = read()
			return err
		}
		return nil
	}
	err := value(recipeType, false, false)
	if err == nil {
		_, _, err = read()
		if errors.Is(err, io.EOF) {
			return results
		}
	}
	return append(results, Finding{where, line, "unreadable recipe"})
}

func draftNameFindings(where string, line int, name string, personal []Personal) []Finding {
	var hits []Finding
	for _, p := range personal {
		if strings.Contains("-"+name+"-", "-"+strings.ToLower(p.Value)+"-") {
			hits = append(hits, Finding{where, line, "personal value (" + p.Kind + ")"})
		}
	}
	return hits
}

func recipeMember(schema reflect.Type, name string) (reflect.Type, bool) {
	if schema != nil {
		switch schema.Kind() {
		case reflect.Map:
			return schema.Elem(), false
		case reflect.Struct:
			for i := 0; i < schema.NumField(); i++ {
				field := schema.Field(i)
				key, _, _ := strings.Cut(field.Tag.Get("json"), ",")
				if key == name {
					return field.Type, true
				}
			}
		}
	}
	return nil, false
}
