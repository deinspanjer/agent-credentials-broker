// Package captureprobes supplies the same review examples to both processes.
package captureprobes

import (
	_ "embed"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

//go:embed corpus.jsonl
var table string

type Row struct {
	Name, Kind, HTML, Address, Title string
	Absent, Keep, Known              []string
	Sample                           string
	Copies                           int
	DenyPage, DenyWriter             bool
	Fixture                          string
	Site                             string
	// Values the site rules must discover, never seeded into the page.
	Collected    []string
	SessionCount *int
}

// Known values without an explicit kind use the default fixture kind.
func KnownValue(s string) (kind, value string) {
	if kind, value, ok := strings.Cut(s, "::"); ok {
		return kind, value
	}
	return "other", s
}

func Run(t *testing.T, check func(*testing.T, Row)) {
	t.Helper()
	names := map[string]bool{}
	for line := range strings.Lines(table) {
		var r Row
		if err := json.Unmarshal([]byte(line), &r); err != nil {
			t.Fatal(err)
		}
		if r.Name == "" || names[r.Name] || (r.Kind != "leak" && r.Kind != "clean") || len(r.Absent)+len(r.Keep) == 0 {
			t.Fatalf("invalid probe %q", r.Name)
		}
		names[r.Name] = true
		if r.Fixture != "" {
			data, err := os.ReadFile(filepath.Join("../../testdata/guide-pages/sites/guide.test/cases", r.Fixture+".html"))
			if err != nil {
				t.Fatal(err)
			}
			r.HTML = string(data)
			if r.Address == "" {
				r.Address = "/cases/" + r.Fixture
			}
		}
		if r.Copies > 0 {
			if r.Sample == "" || !strings.Contains(r.HTML, "{sample}") {
				t.Fatalf("invalid repeated sample in %s", r.Name)
			}
			r.HTML = strings.Replace(r.HTML, "{sample}", strings.Repeat(r.Sample, r.Copies), 1)
		}
		if r.Address == "" {
			r.Address = "/cases/corpus"
		}
		r.Known = append(r.Known, "fixturelogin", "7654321", "Ada Lovelace", "Renée")
		t.Run(r.Kind+"/"+r.Name, func(t *testing.T) { check(t, r) })
	}
}
