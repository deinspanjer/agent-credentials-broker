package app

import (
	"io/fs"
	"strings"
	"testing"
)

func TestInterfaceServesTheUIAndTheSetupSteps(t *testing.T) {
	for _, name := range []string{"index.html", "app.js", "markdown.js", "setup/keeper.md", "setup/onepassword.md"} {
		if _, err := fs.ReadFile(Interface(), name); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	for _, name := range []string{"ui/index.html", "setup/../ui/app.js", "../app.go"} {
		if _, err := fs.ReadFile(Interface(), name); err == nil {
			t.Errorf("%s was served", name)
		}
	}
	// Each store's steps end with a link to the vendor's official page.
	for _, store := range []string{"keeper", "onepassword"} {
		data, _ := fs.ReadFile(Interface(), "setup/"+store+".md")
		lines := strings.Split(strings.TrimSpace(string(data)), "\n")
		last := lines[len(lines)-1]
		if !strings.HasPrefix(last, "[") || !strings.Contains(last, "](https://") || !strings.HasSuffix(last, ")") {
			t.Errorf("%s.md ends with %q", store, last)
		}
	}
}
