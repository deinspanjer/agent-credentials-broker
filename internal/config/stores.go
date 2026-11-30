package config

import (
	"encoding/json"
	"maps"
	"slices"
)

// A store type is its name, its isle schema in schemas/NAME.json, and where
// its locators live. The daemon keys its store constructors by the same names.
type storeType struct {
	scope func(*Isle) (kind, scope string)
}

var storeTypes = map[string]storeType{
	"keeper": {func(i *Isle) (string, string) {
		var s struct{ Record string }
		_ = json.Unmarshal(i.Settings, &s) // The schema passed.
		if s.Record == "" {
			return "keeper-share", i.ID() // A share returns its own record UID.
		}
		return "keeper", s.Record
	}},
	"keychain":    {func(i *Isle) (string, string) { return "keychain", i.ID() }},
	"onepassword": {func(*Isle) (string, string) { return "onepassword", "" }},
}

// StoreTypes returns the registered store type names, sorted.
func StoreTypes() []string { return slices.Sorted(maps.Keys(storeTypes)) }
