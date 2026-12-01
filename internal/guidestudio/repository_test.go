package guidestudio

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The recipes in guides/ and their fixtures in testdata/guides/, as they
// are in this clone.
func TestTheRepositorysRecipesAndFixturesAgree(t *testing.T) {
	for _, problem := range (Store{Root: filepath.Join("..", "..")}).CheckRepository() {
		t.Error(problem)
	}
}

func TestTheRepositoryCheckFailsOnAStrayAMissingOrALeakingFixture(t *testing.T) {
	for name, change := range map[string]func(dir string){
		"a stray fixture": func(dir string) {
			os.WriteFile(filepath.Join(dir, "stray.html"), []byte("<p>stray</p>"), 0o644)
		},
		"a removed fixture": func(dir string) {
			os.Remove(filepath.Join(dir, "permissions.html"))
		},
		"a token value": func(dir string) {
			os.WriteFile(filepath.Join(dir, "generate.html"), []byte("<p>\n"+testToken+"</p>"), 0o644)
		},
		"an email address": func(dir string) {
			os.WriteFile(filepath.Join(dir, "generate.html"), []byte("<p>someone@example.org</p>"), 0o644)
		},
	} {
		t.Run(name, func(t *testing.T) {
			ts := saveStudio(t)
			if problems := ts.store.CheckRepository(); problems != nil {
				t.Fatalf("before the change: %v", problems)
			}
			change(filepath.Join(ts.root, "testdata", "guides", "test-form"))
			problems := ts.store.CheckRepository()
			if len(problems) == 0 {
				t.Fatal("the check passes")
			}
			for _, p := range problems {
				if strings.Contains(p.String(), "someone") || strings.Contains(p.String(), "QQQQ") {
					t.Fatalf("a problem names the value: %s", p)
				}
			}
		})
	}
}
