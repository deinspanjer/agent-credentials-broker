package studio

import (
	_ "embed"
	"encoding/json"
	"strconv"
	"strings"

	"github.com/deinspanjer/agent-credentials-broker/internal/guide"
)

//go:embed page/listen.js
var listenScript string

//go:embed page/capture.js
var captureScript string

//go:embed page/decoded.js
var decodedScript string

//go:embed sites/github.com.json
var githubRules []byte

func StartScript() string { return listenScript + "\n;guideStudioListen();" }

//go:embed page/credential-key.txt
var credentialKeySource string

//go:embed page/encoded-unit.txt
var encodedUnitSource string

var callBody = "const credentialKey = new RegExp(" + strconv.Quote(strings.TrimSpace(credentialKeySource)) + ", 'iu');\n" +
	"const compoundAttribute = new RegExp(" + strconv.Quote(compoundAttributeSource) + ", 'i');\n" +
	"const parameter = new RegExp(" + strconv.Quote(parameterSource) + ", 'g');\n" +
	"const assignmentValue = new RegExp(" + strconv.Quote(textValueSource) + ", 's');\n" +
	"const embeddedURL = new RegExp(" + strconv.Quote(embeddedURLSource) + ", 'gid');\n" +
	"const encodedUnit = new RegExp(" + strconv.Quote(strings.TrimSpace(encodedUnitSource)) + ", 'gi');\n" +
	guide.MatcherScript() + "\n;" + listenScript + "\n;" + decodedScript + "\n;" + captureScript + "\n;return JSON.stringify(await guideStudioPage(JSON.parse(input)));"

func CallBody() string { return callBody }

func SiteRules(site string) []*guide.Collect {
	if site != "github.com" {
		return nil
	}
	var rules []*guide.Collect
	if err := json.Unmarshal(githubRules, &rules); err != nil {
		panic("invalid embedded GitHub rules")
	}
	return rules
}
