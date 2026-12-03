package studio

import (
	"regexp"
	"strings"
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
	// Catch inline expressions and renamed copies in the field scanner too.
	// Ignore slash characters in JS strings, comments and division.
	_, scanner, ok := strings.Cut(captureScript, "function matchesKey(")
	scanner, _, end := strings.Cut(scanner, "function collectRules(")
	if !ok || !end {
		t.Fatal("field scanner not found")
	}
	quotedOrComment := regexp.MustCompile(`"(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*'|//[^\n]*|(?s:/\*.*?\*/)`)
	code := quotedOrComment.ReplaceAllString(scanner+"\n"+decodedScript, "")
	if regexp.MustCompile(`(?:^|[=(:,?!\[]|=>|\breturn)\s*/|\bRegExp\s*\(`).MatchString(code) {
		t.Fatal("field scanner defines a local expression; supply it in pagePatterns")
	}
}
