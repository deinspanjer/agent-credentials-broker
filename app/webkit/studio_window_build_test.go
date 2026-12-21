package webkit

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestStudioFilesAreOnlyInTheStudioBuild(t *testing.T) {
	// The explicit list catches missing files and removed build constraints.
	for _, pkg := range []struct {
		name, dir string
		studio    []string
		app       []string
	}{
		{
			name: "webkit",
			dir:  ".",
			studio: []string{
				"studio_window_darwin.go", "studio_window_darwin.h", "studio_window_darwin.m",
				"studio_window_testing_darwin.go", "studio_window_testing_darwin.m",
				"guide_studio_darwin.go",
			},
		},
		{
			name:   "guide",
			dir:    "../../internal/guide",
			studio: []string{"host_studio.go", "parse_studio.go", "seen_studio.go"},
			app:    []string{"host_unstudio.go"},
		},
	} {
		t.Run(pkg.name, func(t *testing.T) {
			entries, err := os.ReadDir(pkg.dir)
			if err != nil {
				t.Fatal(err)
			}
			// Check new studio files even if they have not been added to the list.
			for _, entry := range entries {
				name := entry.Name()
				if !entry.Type().IsRegular() || strings.HasSuffix(name, "_test.go") || slices.Contains(pkg.studio, name) {
					continue
				}
				data, err := os.ReadFile(filepath.Join(pkg.dir, name))
				if err != nil {
					t.Fatal(err)
				}
				if first, _, _ := strings.Cut(string(data), "\n"); first == "//go:build studio" {
					pkg.studio = append(pkg.studio, name)
				}
			}

			for _, tags := range []string{"", "studio"} {
				t.Run("tags="+tags, func(t *testing.T) {
					const format = `{{join .GoFiles " "}} {{join .CgoFiles " "}} {{join .MFiles " "}} {{join .HFiles " "}}`
					out, err := exec.Command("go", "list", "-tags="+tags, "-f", format, pkg.dir).CombinedOutput()
					if err != nil {
						t.Fatalf("go list: %v\n%s", err, out)
					}
					files := strings.Fields(string(out))
					for _, name := range pkg.studio {
						if got, want := slices.Contains(files, name), tags == "studio"; got != want {
							t.Errorf("%s selected with -tags=%s: %t, want %t", name, tags, got, want)
						}
					}
					for _, name := range pkg.app {
						if got, want := slices.Contains(files, name), tags == ""; got != want {
							t.Errorf("%s selected with -tags=%s: %t, want %t", name, tags, got, want)
						}
					}
				})
			}
		})
	}
}
