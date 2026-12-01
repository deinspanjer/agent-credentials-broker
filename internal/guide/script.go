package guide

import (
	_ "embed"
	"strings"
)

//go:embed script/matcher.js
var matcherScript string

//go:embed script/page.js
var pageScript string

// MatcherScript returns the page script's matcher code, which defines
// guideMatcher. The guide studio's pick script carries it.
func MatcherScript() string { return matcherScript }

// PageScript returns the page script: the matchers and guidePage, which
// answers one call of the host.
func PageScript() string { return matcherScript + "\n" + pageScript }

// CallBody returns the body of the async function that the window runs in
// the guide's content world for each call: the scripts, then a call of
// guidePage with the argument named input, a Call's Input. It returns the
// page script's output as JSON text.
func CallBody(scripts []string) string {
	return strings.Join(scripts, "\n;\n") + "\n;\nreturn JSON.stringify(await guidePage(JSON.parse(input)));\n"
}
