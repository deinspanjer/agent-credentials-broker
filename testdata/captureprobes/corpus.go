// Package captureprobes supplies the same review examples to both processes.
package captureprobes

import (
	_ "embed"
	"encoding/json"
	"strings"
	"testing"
)

//go:embed corpus.jsonl
var table string

type Row struct {
	Name, Kind, HTML, Address, Title string
	Absent, Keep, Known              []string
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
		if r.Address == "" {
			r.Address = "/cases/corpus"
		}
		r.Known = append(r.Known, "fixturelogin", "7654321", "Ada Lovelace", "Renée")
		t.Run(r.Kind+"/"+r.Name, func(t *testing.T) { check(t, r) })
	}
}
