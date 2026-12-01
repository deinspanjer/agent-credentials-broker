package guidestudio

import (
	_ "embed"

	"github.com/deinspanjer/agent-credentials-broker/internal/guide"
)

//go:embed pick.js
var pickScript string

//go:embed listen.js
var listenScript string

// StartScript returns the script that the studio's window runs in the
// guide's content world when each document starts: it registers pick
// mode's listeners before the page's own scripts run.
func StartScript() string { return listenScript + "\n;\nguideStudioListen();\n" }

// CallBody returns the body of the async function that the guide window
// runs, with the argument named input, for each call of the pick script:
// the page script's matcher code, the listeners, the pick script, and a call of
// guideStudio. It returns the script's output as JSON text.
func CallBody() string {
	return guide.MatcherScript() + "\n;\n" + listenScript + "\n;\n" + pickScript + "\n;\nreturn JSON.stringify(await guideStudio(JSON.parse(input)));\n"
}
