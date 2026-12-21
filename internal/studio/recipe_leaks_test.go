package studio

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

var recipePersonal = []Personal{{Kind: "login", Value: "fixturelogin"}, {Kind: "id", Value: "7654321"}}

func TestRecipesPassTheRecipeCheck(t *testing.T) {
	files, err := filepath.Glob("../../testdata/guide-pages/*.json")
	if err != nil || len(files) == 0 {
		t.Fatalf("recipe fixtures: %v, %v", files, err)
	}
	for _, path := range files {
		text, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if findings := RecipeLeaks(string(text), recipePersonal); len(findings) != 0 {
			t.Errorf("%s: %v", path, findings)
		}
	}
}

var recipeLeakCases = []struct{ field, kind string }{
	{`"steps":[{"byHand":"Use fixture\u006cogin here"}]`, "personal value (login)"},
	{`"title":"fixture-address@example.org"`, "email address"},
	{`"steps":[{"recognize":{"label":"ghp_fixtureSuffix"}}]`, "ghp_ value"},
	{`"open":"https://guide.test/?access_token=fixture-query-value"`, "credential parameter"},
	{`"version":7654321`, "personal value (id)"},
	{`"title":"{\"password\":\"fixture-nested-value\"}"`, "credential JSON field"},
}

func TestTheRecipeCheckFindsEachKind(t *testing.T) {
	for _, tc := range recipeLeakCases {
		t.Run(tc.kind, func(t *testing.T) {
			hits := RecipeLeaks("{\n  "+tc.field+"\n}", recipePersonal)
			if !slices.ContainsFunc(hits, func(f Finding) bool { return f.Kind == tc.kind && f.Line == 2 }) {
				t.Fatalf("missing %q on line 2: %v", tc.kind, hits)
			}
		})
	}
}

func TestOnlyFixedRecipeKeysAreExempt(t *testing.T) {
	for _, field := range []string{
		`"steps":[{"read":{"token":{"kind":"set"}}}]`,
		`"steps":[{"fill":[{"options":{"token":
		  "fixture-opaque-label"}}]}]`,
		`"steps":[{"read":{"kind":{"options":{"password":
		  "fixture-opaque-label"}}}}]`,
		`"wrong":{"credential":"fixture-opaque-label"}`,
	} {
		hits := RecipeLeaks("{\n  "+field+"\n}", nil)
		if !slices.ContainsFunc(hits, func(f Finding) bool { return f.Kind == "credential JSON field" }) {
			t.Errorf("credential-named member passed: %s", field)
		}
	}
}
