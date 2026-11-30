package config

import (
	"encoding/json"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

const private = "EXAMPLE-PRIVATE-TEXT"

// draft builds a configuration from one Keeper isle that maps daily, other,
// sign, and more, plus the given top-level settings.
func draft(settings string) string {
	const stores = `"stores":{"keeper":{"isles":{"work":{"fields":{"daily":{"custom":"Daily"},"other":{"custom":"Other"},"sign":{"custom":"Signer"},"more":{"custom":"More"}}}}}}`
	if settings == "" {
		return "{" + stores + "}"
	}
	return "{" + stores + "," + settings + "}"
}

func isle(store, settings string) string {
	return `{"stores":{"` + store + `":{"isles":{"work":` + settings + `}}}}`
}

const app = `{"credential":"other","appId":1,"installationId":1,"repositories":["org/repo"],"permissionSets":{"default":{"metadata":"read"}},"commitIdentity":{"name":"Bot","email":"bot@example.test"}}`

// One draft per rule in the catalogue. Each breaks that rule alone.
var ruleFixtures = map[string]string{
	"invalid-config":               `{}]`,
	"duplicate-key":                isle("keeper", `{"fields":{"daily":{"custom":"A"},"daily":{"custom":"B"}}}`),
	"unknown-setting":              draft(`"EXAMPLE_KEY":"` + private + `"`),
	"setting-case":                 isle("keeper", `{"FIELDS":{"daily":{"custom":"A"}}}`),
	"stores-required":              `{}`,
	"stores-object":                `{"stores":[]}`,
	"unsupported-store":            `{"stores":{"keepass":{"isles":{"work":{}}}}}`,
	"store-settings":               isle("keeper", `[]`),
	"isles-required":               `{"stores":{"keeper":{"isles":{}}}}`,
	"isle-name":                    strings.Replace(isle("keeper", `{"fields":{"daily":{"custom":"A"}}}`), `"work"`, `"a/b"`, 1),
	"lease-hours":                  draft(`"leaseHours":0`),
	"keeper-mapping-required":      isle("keeper", `{"fields":{}}`),
	"keeper-mapping":               isle("keeper", `{"fields":{"daily":"A"}}`),
	"keychain-mapping-required":    isle("keychain", `{"fields":{}}`),
	"keychain-mapping":             isle("keychain", `{"fields":{"daily":"\u007f"}}`),
	"onepassword-account":          isle("onepassword", `{"account":"","fields":{"daily":"op://V/I/F"}}`),
	"onepassword-service-account":  isle("onepassword", `{"serviceAccount":0,"account":"Fixture","fields":{"daily":"op://V/I/F"}}`),
	"onepassword-method":           isle("onepassword", `{"serviceAccount":false,"fields":{"daily":"op://V/I/F"}}`),
	"onepassword-mapping-required": isle("onepassword", `{"serviceAccount":true,"fields":{}}`),
	"onepassword-mapping":          isle("onepassword", `{"serviceAccount":true,"fields":{"daily":"Fixture"}}`),
	"tool-path":                    draft(`"tools":{"gh":"relative"}`),
	"github-route":                 draft(`"githubIdentities":{"work":{"login":"owner"}}`),
	"github-grant":                 draft(`"githubIdentities":{"work":{"login":"owner","credential":"daily","gitRepositories":["*/*"]}}`),
	"github-upstream":              draft(`"githubIdentities":{"work":{"login":"owner","credential":"daily","gistGitCredential":true}}`),
	"github-app":                   draft(`"githubApps":{"bot":` + strings.Replace(app, `"appId":1`, `"appId":0`, 1) + `}`),
	"github-app-set":               draft(`"githubApps":{"bot":` + strings.Replace(app, `"metadata":"read"`, `"metadata":"write"`, 1) + `}`),
	"github-app-permission":        draft(`"githubApps":{"bot":` + strings.Replace(app, `"metadata":"read"`, `"metadata":"read","pages":"admin"`, 1) + `}`),
	"bitbucket-read":               draft(`"bitbucketRead":{"credential":"daily","email":"a@example.test"}`),
	"bitbucket-git":                draft(`"bitbucketGit":{"credential":"daily","repositories":[]}`),
	"signing-pair":                 draft(`"bitbucketGit":{"credential":"daily","repositories":["ws/*"],"signingKey":"~/k"}`),
	"mapping-duplicate":            `{"stores":{"keeper":{"isles":{"a":{"fields":{"daily":{"custom":"A"}}},"b":{"fields":{"daily":{"custom":"B"}}}}}}}`,
	"unmapped-credential":          draft(`"githubIdentities":{"work":{"login":"owner","credential":"missing"}}`),
	"grant-owner":                  draft(`"githubApps":{"bot":` + strings.Replace(app, `"org/repo"`, `"org/repo","another/repo"`, 1) + `}`),
	"github-identity-overlap":      draft(`"githubIdentities":{"one":{"login":"owner","credential":"daily","gitRepositories":["org/*"]},"two":{"login":"owner","credential":"daily","gitRepositories":["org/repo"]}}`),
	"github-upstream-grant":        draft(`"githubIdentities":{"work":{"login":"owner","credential":"daily","gitCredentialRepositories":["owner/*"],"upstreamCredential":"other","upstreamRepositories":["owner/tool"]}}`),
	"github-gist-overlap":          draft(`"githubIdentities":{"one":{"login":"owner","credential":"daily","upstreamCredential":"other","gistGitCredential":true},"two":{"login":"owner","credential":"daily","upstreamCredential":"more","gistGitCredential":true}}`),
	"github-app-overlap":           draft(`"githubApps":{"one":` + app + `,"two":` + strings.Replace(app, `"other"`, `"more"`, 1) + `}`),
	"github-app-identity-overlap":  draft(`"githubApps":{"bot":` + app + `},"githubIdentities":{"work":{"login":"owner","credential":"daily","gitCredentialRepositories":["org/repo"]}}`),
	"signing-pair-conflict":        draft(`"githubIdentities":{"one":{"login":"owner","credential":"daily","signingCredential":"sign","signingKey":"/k1"},"two":{"login":"owner","credential":"daily","signingCredential":"sign","signingKey":"/k2"}}`),
	"credential-role-conflict":     draft(`"githubIdentities":{"one":{"login":"owner","credential":"daily"},"two":{"login":"other","credential":"other","upstreamCredential":"daily"}}`),
	"locator-role-conflict":        strings.Replace(draft(`"githubIdentities":{"work":{"login":"owner","credential":"daily","upstreamCredential":"other"}}`), `"Other"`, `"Daily"`, 1),
	"account-home":                 draft(`"githubIdentities":{"work":{"login":"owner","credential":"daily","signingCredential":"sign","signingKey":"~/k"}}`),
	"config-open":                  "", // A directory in place of the file.
}

func rules(failures []Failure) []string {
	var out []string
	for _, f := range failures {
		out = append(out, f.Rule)
	}
	return out
}

func TestEachCatalogueRuleHasAFixtureThatBreaksItAlone(t *testing.T) {
	if len(catalogue) != 43 {
		t.Fatalf("catalogue holds %d rules; design.md lists 43", len(catalogue))
	}
	for rule := range catalogue {
		t.Run(rule, func(t *testing.T) {
			input, ok := ruleFixtures[rule]
			if !ok {
				t.Fatal("no fixture returns this rule")
			}
			var failures []Failure
			switch rule {
			case "config-open":
				read := Read(t.TempDir())
				if !read.Exists || read.Config != nil {
					t.Fatal("an unreadable file was not reported")
				}
				failures = read.Failures
			case "account-home":
				cfg, parsed := parse([]byte(input))
				if len(parsed) != 0 {
					t.Fatal(parsed)
				}
				failures = relations(cfg, func() (string, error) { return "", errors.New(private) })
			default:
				failures = Check([]byte(input))
			}
			if got := rules(failures); !slices.Equal(got, []string{rule}) {
				t.Fatalf("rules %v, want only %s", got, rule)
			}
			if failures[0].Text != catalogue[rule] || strings.Contains(failures[0].Line(), private) {
				t.Fatalf("failure %q", failures[0].Line())
			}
		})
	}
	for rule := range ruleFixtures {
		if _, ok := catalogue[rule]; !ok {
			t.Errorf("fixture for %s, which the catalogue does not hold", rule)
		}
	}
}

// Every rule that the code can return comes from a rule constant in Go or an
// x-rule annotation in a schema. Each must be in the catalogue.
func TestEveryReturnedRuleIsInTheCatalogue(t *testing.T) {
	returned := map[string]bool{}
	fset := token.NewFileSet()
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			if spec, ok := n.(*ast.ValueSpec); ok {
				for i, id := range spec.Names {
					if strings.HasPrefix(id.Name, "rule") && i < len(spec.Values) {
						value, err := strconv.Unquote(spec.Values[i].(*ast.BasicLit).Value)
						if err != nil {
							t.Fatal(err)
						}
						returned[value] = true
					}
				}
			}
			return true
		})
	}
	var walk func(any)
	walk = func(value any) {
		switch v := value.(type) {
		case map[string]any:
			if rule, ok := v["x-rule"].(string); ok {
				returned[rule] = true
			}
			if keywords, ok := v["x-rules"].(map[string]any); ok {
				for _, rule := range keywords {
					returned[rule.(string)] = true
				}
			}
			for _, child := range v {
				walk(child)
			}
		case []any:
			for _, child := range v {
				walk(child)
			}
		}
	}
	documents := [][]byte{baseSchema}
	err = fs.WalkDir(storeSchemas, "schemas", func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			data, _ := storeSchemas.ReadFile(path)
			documents = append(documents, data)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	// The store wrapper in compiledSchema names these rules in Go.
	returned["store-settings"], returned["isles-required"], returned["isle-name"], returned["stores-object"] = true, true, true, true
	for _, data := range documents {
		var doc any
		if err := json.Unmarshal(data, &doc); err != nil {
			t.Fatal(err)
		}
		walk(doc)
	}
	for _, rule := range slices.Sorted(maps.Keys(returned)) {
		if _, ok := catalogue[rule]; !ok {
			t.Errorf("the code can return %s, which the catalogue does not hold", rule)
		}
	}
}

func TestEachStoreTypeHasASchema(t *testing.T) {
	entries, err := storeSchemas.ReadDir("schemas")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, strings.TrimSuffix(e.Name(), ".json"))
	}
	if !slices.Equal(names, StoreTypes()) {
		t.Fatalf("schemas %v, store types %v", names, StoreTypes())
	}
}

func lines(failures []Failure) []string {
	var out []string
	for _, f := range failures {
		out = append(out, f.Rule+" "+f.Path)
	}
	return out
}

func TestParseTierStopsTheCheck(t *testing.T) {
	for _, tc := range []struct {
		name, input string
		want        []string
	}{
		{"invalid JSON", `{"stores":`, []string{"invalid-config ."}},
		{"trailing text", draft("") + `}`, []string{"invalid-config ."}},
		{"two repeated keys beside an unknown key", `{"leaseHours":1,"leaseHours":2,"stores":{"keeper":{"isles":{"work":{"record":"A","record":"B","fields":{"daily":{"custom":"A"}}}}}},"EXAMPLE_KEY":1}`,
			[]string{"duplicate-key leaseHours", "duplicate-key stores.keeper.isles.work.record"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := lines(Check([]byte(tc.input))); !slices.Equal(got, tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestSchemaTierReportsEveryFailure(t *testing.T) {
	input := `{"stores":{"keeper":{"isles":{"work":{"leaseHours":0,"fields":{"daily":{"custom":"A"}}}}}},"tools":{"gh":"gh"},"EXAMPLE_KEY":"` + private + `"}`
	want := []string{"lease-hours stores.keeper.isles.work.leaseHours", "tool-path tools.gh", "unknown-setting EXAMPLE_KEY"}
	if got := lines(Check([]byte(input))); !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestRelationsRunOnlyAfterTheSchemaPasses(t *testing.T) {
	for _, tc := range []struct {
		name, input string
		want        []string
	}{
		{"a schema failure and a relation failure", draft(`"leaseHours":0,"githubIdentities":{"work":{"login":"owner","credential":"missing"}}`),
			[]string{"lease-hours leaseHours"}},
		{"two relation failures", draft(`"githubIdentities":{"one":{"login":"owner","credential":"missing","gitRepositories":["EXAMPLE-ORG/REPO"]},"two":{"login":"owner","credential":"daily","gitRepositories":["EXAMPLE-ORG/REPO"]}}`),
			[]string{"unmapped-credential githubIdentities.one.credential", "github-identity-overlap githubIdentities.two.gitRepositories.0"}},
		{"two unmapped credentials on different routes", draft(`"githubIdentities":{"work":{"login":"owner","credential":"missing"}},"bitbucketGit":{"credential":"absent","repositories":["ws/*"]}`),
			[]string{"unmapped-credential githubIdentities.work.credential", "unmapped-credential bitbucketGit.credential"}},
		{"an unmapped credential beside a locator conflict", strings.Replace(draft(`"githubIdentities":{"one":{"login":"owner","credential":"daily","upstreamCredential":"other"},"two":{"login":"owner","credential":"missing"}}`), `"Other"`, `"Daily"`, 1),
			[]string{"locator-role-conflict githubIdentities.one.upstreamCredential", "unmapped-credential githubIdentities.two.credential"}},
		{"a shared name reports the name only", draft(`"githubIdentities":{"one":{"login":"owner","credential":"daily"},"two":{"login":"other","credential":"other","upstreamCredential":"daily"}}`),
			[]string{"credential-role-conflict githubIdentities.two.upstreamCredential"}},
		{"a valid draft", draft(`"githubIdentities":{"work":{"login":"owner","credential":"daily"}}`), nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := lines(Check([]byte(tc.input))); !slices.Equal(got, tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestKeeperMappingsAreObjects(t *testing.T) {
	const at = "stores.keeper.isles.work.fields.\"github.daily\""
	for _, tc := range []struct {
		name, mapping string
		want          []string // config-check lines; none for a valid mapping
	}{
		{"custom", `{"custom":"EXAMPLE LABEL "}`, nil},
		{"standard", `{"standard":"password"}`, nil},
		{"string", `"EXAMPLE LABEL"`, []string{"keeper-mapping " + at}},
		{"both keys", `{"custom":"EXAMPLE LABEL","standard":"password"}`, []string{"keeper-mapping " + at}},
		{"unknown key", `{"label":"EXAMPLE LABEL"}`, []string{"keeper-mapping " + at + ".label"}},
		{"custom and an unknown key", `{"custom":"EXAMPLE LABEL","EXAMPLE_KEY":"x"}`,
			[]string{"keeper-mapping " + at, "keeper-mapping " + at + ".EXAMPLE_KEY"}},
		{"no key", `{}`, []string{"keeper-mapping " + at}},
		{"empty label", `{"custom":""}`, []string{"keeper-mapping " + at + ".custom"}},
		{"standard type with a space", `{"standard":"password "}`, []string{"keeper-mapping " + at + ".standard"}},
		{"label not a string", `{"custom":["EXAMPLE LABEL"]}`, []string{"keeper-mapping " + at + ".custom"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := isle("keeper", `{"record":"AAAAAAAAAAAAAAAAAAAAAA","fields":{"github.daily":`+tc.mapping+`}}`)
			if got := lines(Check([]byte(input))); !slices.Equal(got, tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

// A rejected key keeps its own path when a sibling object is checked after
// it. The JSON Schema library's location for such a failure can be changed by
// a later sibling, in whatever order it walks the map, so check many times.
func TestRejectedKeysKeepTheirPaths(t *testing.T) {
	for _, tc := range []struct{ input, want string }{
		{`{"stores":{"keeper":{"isles":{"a/b":{"fields":{"x":{"custom":"A"}}}}},"keychain":{"isles":{"k":{"fields":{"y":"Y"}}}}}}`,
			`isle-name stores.keeper.isles."a/b"`},
		{isle("keeper", `{"record":"A","fields":{"daily":{"custom":"A","EXAMPLE_KEY":"x"}}}`),
			"keeper-mapping stores.keeper.isles.work.fields.daily.EXAMPLE_KEY"},
		{isle("keychain", `{"touchID":true,"fields":{" ":"A"}}`), `keychain-mapping stores.keychain.isles.work.fields."\u0020"`},
	} {
		for range 50 {
			if got := lines(Check([]byte(tc.input))); !slices.Contains(got, tc.want) {
				t.Fatalf("got %v, want %s", got, tc.want)
			}
		}
	}
}

func TestKeeperMappingLocatorsTellStandardFromCustom(t *testing.T) {
	cfg, failures := parse([]byte(isle("keeper", `{"record":"AAAAAAAAAAAAAAAAAAAAAA","fields":{
		"a":{"custom":"Password"},"b":{"standard":"password"},"c":{ "custom" : "Password" }}}`)))
	if len(failures) != 0 {
		t.Fatal(failures)
	}
	work := cfg.Isles[0]
	a, b, c := work.Locator("a"), work.Locator("b"), work.Locator("c")
	if a == b || a != c || a.Field != `{"custom":"Password"}` || b.Field != `{"standard":"password"}` {
		t.Fatalf("locators %v %v %v", a, b, c)
	}
}

func TestWholeNumbersFailUnderTheirOwnRule(t *testing.T) {
	for _, tc := range []struct{ input, want string }{
		{isle("keeper", `{"leaseHours":8.0,"fields":{"daily":{"custom":"A"}}}`), "lease-hours stores.keeper.isles.work.leaseHours"},
		{isle("keeper", `{"leaseHours":8e0,"fields":{"daily":{"custom":"A"}}}`), "lease-hours stores.keeper.isles.work.leaseHours"},
		{isle("keeper", `{"leaseHours":8.5,"fields":{"daily":{"custom":"A"}}}`), "lease-hours stores.keeper.isles.work.leaseHours"},
		{draft(`"leaseHours":8.5`), "lease-hours leaseHours"},
		{draft(`"githubApps":{"bot":` + strings.Replace(app, `"appId":1`, `"appId":1e5`, 1) + `}`), "github-app githubApps.bot.appId"},
		{draft(`"githubApps":{"bot":` + strings.Replace(app, `"installationId":1`, `"installationId":2.0`, 1) + `}`), "github-app githubApps.bot.installationId"},
	} {
		t.Run(tc.input, func(t *testing.T) {
			failures := Check([]byte(tc.input))
			if got := lines(failures); !slices.Equal(got, []string{tc.want}) {
				t.Fatalf("got %v, want %s", got, tc.want)
			}
			for _, number := range []string{"8.0", "8e0", "8.5", "1e5", "2.0", "100000"} {
				if strings.Contains(failures[0].Line(), number) {
					t.Fatalf("failure holds the number: %s", failures[0].Line())
				}
			}
		})
	}
}

func TestPathFormat(t *testing.T) {
	for _, tc := range []struct{ name, input, want string }{
		{"a key with a dot", isle("keychain", `{"fields":{"github.daily":""}}`), `keychain-mapping stores.keychain.isles.work.fields."github.daily"`},
		{"a list index", draft(`"bitbucketGit":{"credential":"daily","repositories":["ws/ok","*/*"]}`), "bitbucket-git bitbucketGit.repositories.1"},
		{"an unknown key", draft(`"EXAMPLE_KEY":"` + private + `"`), "unknown-setting EXAMPLE_KEY"},
		{"a key with a space and a quote", draft(`"a \"b\"\t":1`), `unknown-setting "a` + `\u0020\"b\"\u0009"`},
		{"the whole file", `[]`, "invalid-config ."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := lines(Check([]byte(tc.input))); !slices.Equal(got, []string{tc.want}) {
				t.Fatalf("got %v, want %s", got, tc.want)
			}
		})
	}
}

func TestNoFailureHoldsAValue(t *testing.T) {
	for _, input := range []string{
		draft(`"EXAMPLE_KEY":"` + private + `"`),
		draft(`"leaseHours":"` + private + `"`),
		draft(`"tools":{"gh":"` + private + `"}`),
		draft(`"githubIdentities":{"work":{"login":"owner","credential":"` + private + `"}}`),
		draft(`"bitbucketRead":{"credential":"daily","email":"","repository":"` + private + `"}`),
		isle("onepassword", `{"account":"Fixture","fields":{"daily":"`+private+`"}}`),
		isle("keeper", `{"fields":{"daily":{"custom":"A"},"daily":{"custom":"`+private+`"}}}`),
	} {
		failures := Check([]byte(input))
		if len(failures) == 0 {
			t.Fatalf("no failure for %s", input)
		}
		for _, f := range failures {
			if strings.Contains(f.Line(), private) {
				t.Fatalf("failure holds a value: %s", f.Line())
			}
		}
	}
}

func TestPublishedExamplesPass(t *testing.T) {
	files, err := filepath.Glob("../../testdata/*/config.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range append(files, "../../config.example.json") {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if failures := Check(data); len(failures) != 0 {
			t.Errorf("%s: %v", path, lines(failures))
		}
	}
}
