package studio

import (
	"regexp"
	"strconv"
	"strings"
)

// ECMAScript WhiteSpace and LineTerminator. RE2's \s excludes even vertical tab.
const fieldSpace = "\t\n\v\f\r \u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000\ufeff"

func fieldPattern(source string) *regexp.Regexp {
	return regexp.MustCompile(strings.ReplaceAll(source, "{space}", fieldSpace))
}

const quotedString = `"((?:[^"\\]|\\.)*)"`
const memberColon = `[{space}]*:[{space}]*`

// A prose URL ends at whitespace or its opening quote's mate. An
// apostrophe inside an unquoted or double-quoted URL remains URL data.
func proseURL(quote string) string {
	return `((?:https?://|/[^=?#{space}` + quote + `]*[?#])[^{space}` + quote + `]+)`
}

func providerTokenPattern() *regexp.Regexp {
	var forms []string
	for _, form := range tokenForms {
		forms = append(forms, form.pattern.String())
	}
	return fieldPattern(strings.Join(forms, "|"))
}

var (
	credentialKey      = fieldPattern("(?i)" + strings.TrimSpace(credentialKeySource))
	wholeCredentialKey = fieldPattern("(?i)^(?:" + strings.TrimSpace(credentialKeySource) + ")$")
	plainChoice        = fieldPattern(`^(?:[a-zA-Z][a-zA-Z_:]{0,23}|[0-9]{1,8})$`)
	encodedUnit        = fieldPattern("(?i)" + strings.TrimSpace(encodedUnitSource))
	parameter          = fieldPattern(`(?:^|[,?#&;"'>{space}])([^,?#&;="'<>{space}]+)=`)
	// Inspect the characters on either side of a candidate '=' in text.
	// In a URL it is a separator, even if the parameter value starts with '='.
	parameterOperator = fieldPattern(`^[!<>=]=|=[=>]$`)
	assignmentValue   = fieldPattern(`(?s)^(?:"(?:\\.|[^"\\])*(?:"[^{space}]*|\\?$)|'(?:\\.|[^'\\])*(?:'[^{space}]*|\\?$)|[^{space}]*)`)
	unquotedValue     = fieldPattern(`^[^{space}]*`)
	urlParameterValue = fieldPattern(`^[^&#]*`)
	urlPathValue      = fieldPattern(`^[^/?#]*`)
	textPathValue     = fieldPattern(`^[^/?#{space}]*`)
	// Bare #key=, ?key= and /key= in prose are assignments, not URLs.
	embeddedURL      = fieldPattern(`(?i)\burl\([{space}]*(?:"((?:\\.|[^"\\])*)"|'((?:\\.|[^'\\])*)'|((?:\\.|[^){space}\\])+))[{space}]*\)|@import[{space}]+(?:"((?:\\.|[^"\\])*)"|'((?:\\.|[^'\\])*)')|"` + proseURL(`"`) + `|'` + proseURL(`'`) + `|(?:^|[{space}])` + proseURL(""))
	bearer           = fieldPattern(`(?i)\bBearer[ \t]+([A-Za-z0-9._~+/-]+=*)`)
	resetPath        = fieldPattern(`(?i)/(?:password[_-]reset|reset[_-]password)/`)
	jsonString       = fieldPattern(quotedString)
	jsonStringStart  = fieldPattern("^" + quotedString)
	jsonMember       = fieldPattern("(" + quotedString + ")" + memberColon)
	jsonColon        = fieldPattern("^" + memberColon)
	jsonToken        = fieldPattern(quotedString + `|[-\d][\d.eE+-]*|null|true|false|[{}\[\]]`)
	markupStart      = fieldPattern(`(?i)<(?:[a-z][a-z0-9:-]*(?:[ \t\r\n\f/>]|$)|!--)`)
	addressAttribute = fieldPattern(`(?i)^(?:href|src|action|formaction|poster|cite)$`)
	encodingStart    = fieldPattern(`[%&\\<]`)
	pointID          = fieldPattern(`^[A-Za-z][A-Za-z_-]*$`)
	pointTestID      = fieldPattern(`^[A-Za-z0-9_-]+$`)
	pointBadQuote    = fieldPattern(`["'\\\x00-\x1f\x7f-\x9f]`)
	numberedPart     = fieldPattern(`(?:^|[/_.:\[\]-])[0-9]{4,}(?:$|[/_.:\[\]-])`)
	digitSegment     = fieldPattern(`^[0-9]+$`)
	// Raw attribute bytes in Go and the page's unfinished-tag scanner both
	// use HTML whitespace. Only the latter needs to walk JSX expressions.
	tagName   = fieldPattern(`^<[^ \t\r\n\f/>]+`)
	attribute = fieldPattern(`([^ \t\r\n\f=/>]+)(?:[ \t\r\n\f]*=[ \t\r\n\f]*(?:"([^"]*)"|'([^']*)'|([^ \t\r\n\f>]+)))?`)
)

// Go supplies the grammar. Flags here control JavaScript iteration and match
// indices; case folding and dot-all mode come from the Go expression itself.
var pagePatterns = []struct {
	name    string
	pattern *regexp.Regexp
	flags   string
}{
	{"credentialKey", credentialKey, "u"}, {"wholeCredentialKey", wholeCredentialKey, "u"},
	{"plainChoice", plainChoice, ""},
	{"providerToken", providerTokenPattern(), "g"},
	{"encodedUnit", encodedUnit, "g"}, {"encodingStart", encodingStart, ""},
	{"parameter", parameter, "g"}, {"assignmentValue", assignmentValue, ""},
	{"parameterOperator", parameterOperator, ""},
	{"unquotedValue", unquotedValue, ""}, {"urlParameterValue", urlParameterValue, ""},
	{"urlPathValue", urlPathValue, ""}, {"textPathValue", textPathValue, ""},
	{"embeddedURL", embeddedURL, "gd"}, {"bearer", bearer, "g"}, {"resetPath", resetPath, "g"},
	{"jsonString", jsonString, "g"}, {"jsonStringStart", jsonStringStart, ""},
	{"jsonMember", jsonMember, "g"}, {"jsonColon", jsonColon, ""}, {"jsonToken", jsonToken, "g"},
	{"markupStart", markupStart, ""}, {"addressAttribute", addressAttribute, ""},
	{"placeholderPattern", placeholderPattern, ""},
	{"pointID", pointID, ""}, {"pointTestID", pointTestID, ""}, {"pointBadQuote", pointBadQuote, ""},
	{"numberedPart", numberedPart, ""}, {"digitSegment", digitSegment, ""},
	{"pointAuthority", fieldPattern(`(?i)^(?:[a-z][a-z0-9+.-]*:)?//[^/]*`), ""},
	{"exampleStart", fieldPattern(`(?i)<[a-z][^ \t\r\n\f/>]*`), "g"},
	{"exampleAttribute", fieldPattern(`[ \t\r\n\f]+|/|([^ \t\r\n\f/>=]+)([ \t\r\n\f]*=[ \t\r\n\f]*)?|=`), "gy"},
	{"exampleUnquoted", fieldPattern(`[^ \t\r\n\f>]*`), "y"},
	{"exampleHandler", fieldPattern(`(?i)^on[a-z]`), ""},
	{"jsxToken", fieldPattern(`"(?:\\[\s\S]|[^"\\])*(?:"|$)|'(?:\\[\s\S]|[^'\\])*(?:'|$)|` + "`(?:\\\\[\\s\\S]|[^`\\\\])*(?:`|$)" + `|//[^\r\n]*|/\*[\s\S]*?(?:\*/|$)|[{}]`), "g"},
}

func pagePatternScript() string {
	var script strings.Builder
	for _, p := range pagePatterns {
		source, flags := p.pattern.String(), p.flags
		for _, flag := range []string{"i", "s"} {
			if rest, ok := strings.CutPrefix(source, "(?"+flag+")"); ok {
				source, flags = rest, flags+flag
			}
		}
		script.WriteString("const " + p.name + " = new RegExp(" + strconv.Quote(source) + ", " + strconv.Quote(flags) + ");\n")
	}
	return script.String()
}
