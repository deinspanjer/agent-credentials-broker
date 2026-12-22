package studio

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/deinspanjer/agent-credentials-broker/testdata/captureprobes"
)

func TestCaptureAbsentGolden(t *testing.T) {
	const root = "../.."
	const golden = "testdata/captureprobes/absent.golden"
	const corpus = "testdata/captureprobes/corpus.jsonl"
	fixtureTests := []string{
		"app/webkit/capture_studio_test.go", "app/webkit/inspect_studio_test.go", "app/webkit/point_studio_test.go",
		"internal/guide/seen_studio_test.go", "internal/studio/captures_test.go", "internal/studio/handoff_test.go",
		"internal/studio/page_report_studio_test.go", "internal/studio/page_watch_studio_test.go",
		"internal/studio/play_studio_test.go", "internal/studio/point_choice_studio_test.go", "internal/studio/point_studio_test.go",
	}
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %s: %v: %s", args[0], err, out)
		}
		return string(out)
	}

	// Check each change since this ledger was introduced, then the working
	// tree. Checking only HEAD's parent would forget an earlier deletion as
	// soon as another commit landed, or allow a reason in a later commit.
	var revisions []string
	if _, err := os.Stat(filepath.Join(root, ".git")); err == nil {
		changes := strings.Fields(git("log", "--first-parent", "--reverse", "--format=%H", "--", golden))
		if len(changes) > 0 {
			first := changes[0]
			paths := append([]string{"log", "--first-parent", "--reverse", "--format=%H", first + "..HEAD", "--", golden, corpus}, fixtureTests...)
			revisions = append([]string{first}, strings.Fields(git(paths...))...)
		}
	} else if !os.IsNotExist(err) {
		t.Fatal(err)
	}

	var previous string
	for _, rev := range append(revisions, "worktree") {
		read := func(path string) string {
			t.Helper()
			if rev != "worktree" {
				return git("show", rev+":"+path)
			}
			data, err := os.ReadFile(filepath.Join(root, path))
			if err != nil {
				t.Fatal(err)
			}
			return string(data)
		}
		text := read(golden)
		if !strings.HasPrefix(text, previous) {
			old, next := strings.Split(previous, "\n"), strings.Split(text, "\n")
			for i, line := range old {
				if i >= len(next) || line != next[i] {
					t.Fatalf("%s: %s is append-only; append a retirement with a reason instead:\n- %s", rev, golden, line)
				}
			}
		}
		for line := range strings.Lines(strings.TrimPrefix(text, previous)) {
			var record []string
			if json.Unmarshal([]byte(line), &record) == nil && len(record) == 3 {
				t.Logf("%s: - [%q, %q] — %s", rev, record[0], record[1], record[2])
			}
		}
		previous = text
		want, err := captureprobes.RequiredAbsent(text)
		if err != nil {
			t.Fatalf("%s: %v", rev, err)
		}
		actual := map[captureprobes.Expectation]bool{}
		for line := range strings.Lines(read(corpus)) {
			var row captureprobes.Row
			if err := json.Unmarshal([]byte(line), &row); err != nil {
				t.Fatal(err)
			}
			for _, v := range row.Absent {
				actual[captureprobes.Expectation{Scope: row.Kind + "/" + row.Name, Value: v}] = true
			}
		}
		// A fixture asserts its golden values directly on its output. Verify
		// the call sites too, so deleting a whole assertion isn't silent.
		for _, path := range fixtureTests {
			if rev != "worktree" && git("ls-tree", rev, "--", path) == "" {
				continue
			}
			f, err := parser.ParseFile(token.NewFileSet(), path, read(path), 0)
			if err != nil {
				t.Fatal(err)
			}
			ast.Inspect(f, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				fn, ok := call.Fun.(*ast.SelectorExpr)
				if !ok || fn.Sel.Name != "AssertFixtureAbsent" {
					return true
				}
				scope, ok := call.Args[1].(*ast.BasicLit)
				if !ok || scope.Kind != token.STRING {
					t.Fatalf("%s: fixture assertion needs a literal scope", path)
				}
				name, err := strconv.Unquote(scope.Value)
				if err != nil {
					t.Fatal(err)
				}
				for pair := range want {
					if pair.Scope == "fixture/"+name {
						actual[pair] = true
					}
				}
				return true
			})
		}
		var diff []string
		for pair := range want {
			if !actual[pair] {
				diff = append(diff, fmt.Sprintf("- [%q, %q]", pair.Scope, pair.Value))
			}
		}
		for pair := range actual {
			if !want[pair] {
				diff = append(diff, fmt.Sprintf("+ [%q, %q]", pair.Scope, pair.Value))
			}
		}
		if len(diff) > 0 {
			slices.Sort(diff)
			t.Fatalf("%s: required absent values (golden → assertions):\n%s\nRecord additions in %s; retiring a pair requires its reason in the same commit.", rev, strings.Join(diff, "\n"), golden)
		}
	}
}
