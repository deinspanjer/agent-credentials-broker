//go:build studio

package studio

import (
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/deinspanjer/agent-credentials-broker/internal/guide"
)

func editFixture(t *testing.T, change func(map[string]any, []any)) string {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal([]byte(guideFixture(t)), &doc); err != nil {
		t.Fatal(err)
	}
	change(doc, doc["steps"].([]any))
	data, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

type reportedFailure = workFailure

func stepLabels(recipe *guide.Recipe) []string {
	var labels []string
	for _, step := range recipe.Steps {
		labels = append(labels, step.Label)
	}
	return labels
}

func TestWhereARecipeOpens(t *testing.T) {
	t.Setenv("GUIDE_STUDIO_STATE", t.TempDir())
	const root = "https://guide.test/"
	const form = root + "tokens/new"
	preset := strings.ReplaceAll(url.QueryEscape(testValues().TokenName), "+", "%20")
	for _, kind := range []string{"draft", "guide"} {
		for _, tc := range []struct {
			name, open, want  string
			noRoutes, noSteps bool
		}{
			{name: "valid", open: form, want: form},
			{name: "preset", open: form + "?name={tokenName}", want: form + "?name=" + preset},
			{name: "none", want: root},
			{name: "another origin", open: "https://idp.test/tokens/new", want: root},
			{name: "off routes", open: root + "settings", want: root},
			{name: "unknown preset", open: form + "?name={unknown}", want: root},
			{name: "no routes", open: form + "?name={tokenName}", want: root, noRoutes: true},
			{name: "no steps", open: form + "?name={tokenName}", want: form + "?name=" + preset, noSteps: true},
		} {
			t.Run(kind+"/"+tc.name, func(t *testing.T) {
				data := editFixture(t, func(doc map[string]any, _ []any) {
					doc["open"] = tc.open
					if tc.noRoutes {
						delete(doc, "routes")
					}
					if tc.noSteps {
						doc["steps"] = []any{}
					}
				})
				file, ok := parseRecipeFile([]byte(data))
				if !ok {
					t.Fatal("could not parse fixture")
				}
				work, _ := file.work(kind, file.recipe.Name)
				host := guide.NewHost(work.Recipe, work.Values)
				host.NoRelay()
				if got := host.OpenAddress(); got != tc.want {
					t.Errorf("opening address = %q, want %q", got, tc.want)
				}
				if want := tc.open; tc.want == root {
					if work.Recipe.Open != "" {
						t.Errorf("missing or unusable opening address became %q", work.Recipe.Open)
					}
				} else if work.Recipe.Open != want {
					t.Errorf("recipe open = %q, want %q", work.Recipe.Open, want)
				}
			})
		}
	}
}

func TestAFailingDraftRunsItsCompleteSteps(t *testing.T) {
	clone, store := makeClone(t), filepath.Join(t.TempDir(), "store")
	t.Setenv("GUIDE_STUDIO_STATE", store)
	data := editFixture(t, func(doc map[string]any, steps []any) {
		doc["origin"], doc["open"], doc["name"] = "https://example.com", "https://example.com/tokens/new?name=x&expires_in=7&contents=write&issues=write&pull_requests=write", "example-token"
		delete(steps[1].(map[string]any), "byHand")
	})
	writeFixture(t, filepath.Join(store, "drafts", "example.com", "example-token", "recipe.json"), data)
	rec := new(workRecorder)
	home := routerWithOpener(t, clone, store, rec.open)
	openTestDraft(t, home)
	view := result[workReply](t, callStudio(t, home, "studio.work", nil))
	want := []reportedFailure{{"Step 2 “Repository access”", "by-hand sentence", "a required value is missing", 2}}
	if !view.Runs || !slices.Equal(view.Failures, want) {
		t.Errorf("work=%+v; want failure %v and running steps", view, want)
	}
	if got := stepLabels(rec.work.Recipe); !slices.Equal(got, []string{"Name and expiry", "Permissions"}) {
		t.Errorf("running steps = %v", got)
	}
	if rec.work.Recipe.Open != "https://example.com/tokens/new?name=x&expires_in=7&contents=write&issues=write&pull_requests=write" {
		t.Errorf("draft address = %q", rec.work.Recipe.Open)
	}
}

func TestADraftWithoutRoutesRunsNoStep(t *testing.T) {
	for _, missing := range []string{"routes", "languages"} {
		t.Run(missing, func(t *testing.T) {
			clone, store := makeClone(t), filepath.Join(t.TempDir(), "store")
			t.Setenv("GUIDE_STUDIO_STATE", store)
			data := editFixture(t, func(doc map[string]any, _ []any) {
				doc["origin"], doc["name"] = "https://example.com", "example-token"
				delete(doc, missing)
			})
			writeFixture(t, filepath.Join(store, "drafts", "example.com", "example-token", "recipe.json"), data)
			rec := new(workRecorder)
			home := routerWithOpener(t, clone, store, rec.open)
			openTestDraft(t, home)
			view := result[workReply](t, callStudio(t, home, "studio.work", nil))
			want := reportedFailure{"The recipe", missing, "a required value is missing", 0}
			if view.Runs || len(rec.work.Recipe.Steps) != 0 || !slices.Contains(view.Failures, want) {
				t.Errorf("work=%+v, running=%v; want no running steps and %v", view, stepLabels(rec.work.Recipe), want)
			}
		})
	}
}

func TestAFailingScrubRuleReachesNoPage(t *testing.T) {
	f := newTools(t)
	f.t.Setenv("GUIDE_STUDIO_STATE", f.store)
	assertOpened(t, f.call("work.close", nil))
	writeFixture(t, filepath.Join(f.store, "drafts", "example.com", "example-token", "recipe.json"),
		`{"name":"example-token","origin":"https://example.com","steps":[],"scrub":{"collect":[`+
			`{"kind":"login","control":{"css":"#login"},"pattern":"@(.*)"},`+
			`{"kind":"id","control":{"css":"#id"},"pattern":"("}]}}`)
	openTestDraft(t, f.r)
	f.attach("example.com")
	result[any](t, f.call("page.capture", nil))
	got := f.observed[len(f.observed)-1].Collect
	want := []*guide.Collect{{Kind: "login", Control: &guide.Matcher{CSS: "#login"}, Pattern: "@(.*)"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("page got %d scrub rules, want only the valid rule", len(got))
	}
}

func TestFailuresReadInWords(t *testing.T) {
	clone, store := makeClone(t), filepath.Join(t.TempDir(), "store")
	t.Setenv("GUIDE_STUDIO_STATE", store)
	data := editFixture(t, func(doc map[string]any, steps []any) {
		doc["origin"], doc["name"] = "https://example.com", "example-token"
		delete(doc["states"].([]any)[0].(map[string]any), "label")
		delete(steps[0].(map[string]any)["fill"].([]any)[0].(map[string]any), "control")
		steps[0].(map[string]any)["recognize"].(map[string]any)["within"] = map[string]any{"role": "nonexistent", "text": "Invalid role"}
		doc["tokenForm"] = "not a prefix"
	})
	writeFixture(t, filepath.Join(store, "drafts", "example.com", "example-token", "recipe.json"), data)
	rec := new(workRecorder)
	home := routerWithOpener(t, clone, store, rec.open)
	openTestDraft(t, home)
	view := result[workReply](t, callStudio(t, home, "studio.work", nil))
	if !slices.ContainsFunc(view.Failures, func(f reportedFailure) bool {
		return f.Owner == "Step 1 “Name and expiry”" && f.Place == "page element selector within role"
	}) {
		t.Errorf("work failures do not name the nested selector problem: %v", view.Failures)
	}
	for _, want := range []reportedFailure{
		{"Interruption 1 (no label)", "label", "a required value is missing", 0},
		{"Step 1 “Name and expiry”", "fill 1 control", "a required value is missing", 1},
		{"The recipe", "token form", "the token form is a prefix of letters, digits, and underscores", 0},
	} {
		if !slices.Contains(view.Failures, want) {
			t.Errorf("work failures %v omit %v", view.Failures, want)
		}
	}
}

func TestAFailingGuideOpens(t *testing.T) {
	clone, store := makeClone(t), filepath.Join(t.TempDir(), "store")
	t.Setenv("GUIDE_STUDIO_STATE", store)
	data := editFixture(t, func(_ map[string]any, steps []any) { delete(steps[1].(map[string]any), "recognize") })
	writeFixture(t, filepath.Join(clone, "guides", "test-form.json"), data)
	rec := new(workRecorder)
	home := routerWithOpener(t, clone, store, rec.open)
	openTestGuide(t, home)
	view := result[workReply](t, callStudio(t, home, "studio.work", nil))
	want := []reportedFailure{{"Step 2 “Repository access”", "page element selector", "a required value is missing", 2}}
	if !view.Runs || !slices.Equal(view.Failures, want) || !slices.Equal(stepLabels(rec.work.Recipe), []string{"Name and expiry", "Permissions"}) {
		t.Errorf("work=%+v, running=%v", view, stepLabels(rec.work.Recipe))
	}
	if rec.work.Recipe.Open == "https://guide.test/" {
		t.Errorf("an unrelated failure changed the opening address: %q", rec.work.Recipe.Open)
	}
}

func TestAFailingOpeningAddressOpensTheRoot(t *testing.T) {
	clone, store := makeClone(t), filepath.Join(t.TempDir(), "store")
	t.Setenv("GUIDE_STUDIO_STATE", store)
	data := editFixture(t, func(doc map[string]any, _ []any) { doc["open"] = "https://other.test/tokens/new" })
	writeFixture(t, filepath.Join(clone, "guides", "test-form.json"), data)
	rec := new(workRecorder)
	home := routerWithOpener(t, clone, store, rec.open)
	openTestGuide(t, home)
	host := guide.NewHost(rec.work.Recipe, rec.work.Values)
	host.NoRelay()
	if address := host.OpenAddress(); address != "https://guide.test/" || len(rec.work.Recipe.Steps) != 3 {
		t.Errorf("opening address=%q, running=%v", address, stepLabels(rec.work.Recipe))
	}
}

func TestARecipeWithoutAnOriginOpensWithoutASite(t *testing.T) {
	for _, tc := range []struct {
		name    string
		origin  any
		isDraft bool
	}{
		{"guide missing origin", nil, false},
		{"guide HTTP origin", "http://guide.test", false},
		{"guide port out of range", "https://guide.test:84433", false},
		{"draft unparseable origin", "https://%invalid", true},
		{"draft port out of range", "https://example.com:84433", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			clone, store := makeClone(t), filepath.Join(t.TempDir(), "store")
			t.Setenv("GUIDE_STUDIO_STATE", store)
			file := filepath.Join(clone, "guides", "test-form.json")
			if tc.isDraft {
				file = filepath.Join(store, "drafts", "example.com", "example-token", "recipe.json")
			}
			data := editFixture(t, func(doc map[string]any, _ []any) {
				if tc.origin == nil {
					delete(doc, "origin")
				} else {
					doc["origin"] = tc.origin
				}
				if tc.isDraft {
					doc["name"] = "example-token"
				}
				delete(doc, "title")
			})
			writeFixture(t, file, data)
			var before map[string]pathSnapshot
			if tc.isDraft {
				before = cloneContents(t, store)
			}
			rec := new(workRecorder)
			home := routerWithOpener(t, clone, store, rec.open)
			if tc.isDraft {
				openTestDraft(t, home)
			} else {
				openTestGuide(t, home)
			}
			view := result[workReply](t, callStudio(t, home, "studio.work", nil))
			if rec.work.Site != "" || rec.work.Recipe.Open != "" || view.Document != 0 || view.Runs ||
				len(view.Steps) != 3 || len(view.Failures) == 0 || view.Failures[0].Place != "origin" {
				t.Errorf("no-site work = %+v; opener = %+v", view, rec.work)
			}
			assertRefusal(t, callStudio(t, home, "studio.page.capture", nil), string(errOffSite))
			assertOpened(t, callStudio(t, home, "studio.work.close", nil))
			if tc.isDraft {
				if !reflect.DeepEqual(cloneContents(t, store), before) {
					t.Error("opening or capturing changed the store")
				}
			} else if _, err := os.Stat(store); !os.IsNotExist(err) {
				t.Errorf("opening or capturing made a store: %v", err)
			}
		})
	}
}
