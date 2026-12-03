package studio

import (
	"bytes"
	"encoding/json"
	"os/exec"
	"regexp"
	"testing"
)

// The corpus checks behavior. This checks its other contract: the page
// receives the expressions, rather than maintaining lookalikes in JS.
func TestPageUsesSharedFieldExpressions(t *testing.T) {
	source := captureScript + "\n" + decodedScript
	for _, p := range pagePatterns {
		name := regexp.QuoteMeta(p.name)
		if !regexp.MustCompile(`\b` + name + `\b`).MatchString(source) {
			t.Errorf("page does not use %s", p.name)
		}
		if regexp.MustCompile(`\b(?:var|let|const|function)\s+` + name + `\b`).MatchString(source) {
			t.Errorf("page redefines %s", p.name)
		}
	}
	input, err := json.Marshal(map[string]string{"capture.js": captureScript, "decoded.js": decodedScript})
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("node", "../../test/studio-page-patterns.mjs")
	cmd.Stdin = bytes.NewReader(input)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("page expression guard: %v\n%s", err, out)
	}
}
