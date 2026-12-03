package captureprobes

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

//go:embed absent.golden
var golden string

type Expectation struct{ Scope, Value string }

// Each line adds a pair; a third field retires it with an owner-visible
// reason. Restoring a retired expectation appends the pair again.
func RequiredAbsent(text string) (map[Expectation]bool, error) {
	active := make(map[Expectation]bool)
	for n, line := range strings.Split(strings.TrimSuffix(text, "\n"), "\n") {
		var fields []string
		if err := json.Unmarshal([]byte(line), &fields); err != nil || len(fields) < 2 || len(fields) > 3 || fields[0] == "" || fields[1] == "" {
			return nil, fmt.Errorf("absent.golden:%d: expected [scope, value] or [scope, value, retirement reason]", n+1)
		}
		key := Expectation{fields[0], fields[1]}
		if len(fields) == 3 {
			if !active[key] || strings.TrimSpace(fields[2]) == "" {
				return nil, fmt.Errorf("absent.golden:%d: retirement needs an active pair and a reason", n+1)
			}
			delete(active, key)
		} else {
			if active[key] {
				return nil, fmt.Errorf("absent.golden:%d: duplicate active pair", n+1)
			}
			active[key] = true
		}
	}
	return active, nil
}

// AssertFixtureAbsent checks the actual fixture output against its golden
// values. Scope distinguishes outputs (for example, the HTML and the wire).
func AssertFixtureAbsent(t *testing.T, scope, output string) {
	t.Helper()
	active, err := RequiredAbsent(golden)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for pair := range active {
		if pair.Scope != "fixture/"+scope {
			continue
		}
		found = true
		if strings.Contains(output, pair.Value) {
			t.Errorf("%s retained %q", scope, pair.Value)
		}
	}
	if !found {
		t.Fatalf("no active absence assertions for fixture/%s", scope)
	}
}
