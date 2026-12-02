package webkit

import (
	"os/exec"
	"slices"
	"strings"
	"testing"
)

func TestTheStudioWindowIsOnlyInTheStudioBuild(t *testing.T) {
	for _, tags := range []string{"", "studio"} {
		t.Run("tags="+tags, func(t *testing.T) {
			const format = "{{range .CgoFiles}}{{println .}}{{end}}{{range .MFiles}}{{println .}}{{end}}{{range .HFiles}}{{println .}}{{end}}"
			out, err := exec.Command("go", "list", "-tags="+tags, "-f", format, ".").CombinedOutput()
			if err != nil {
				t.Fatalf("go list: %v\n%s", err, out)
			}
			files := strings.Fields(string(out))
			for _, name := range []string{
				"guide_panel_darwin.go", "guide_panel_darwin.m", "guide_panel_darwin.h",
				"guide_panel_testing_darwin.go", "guide_panel_testing_darwin.m",
				"studio_window_darwin.go", "studio_window_darwin.h", "studio_window_darwin.m",
				"studio_window_testing_darwin.go", "studio_window_testing_darwin.m",
			} {
				if slices.Contains(files, name) != (tags == "studio") {
					t.Errorf("go list selected the wrong files for %s: %v", name, files)
				}
			}
		})
	}
}
