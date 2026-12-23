//go:build studio

package studio

import (
	"net/url"
	"regexp"
	"strings"
	"unicode"
)

var addressScheme = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9+.-]*:`)
var addressPort = regexp.MustCompile(`^[0-9]+([/?#]|$)`)

// TypedAddress returns the HTTPS address meant by text from a studio field.
func TypedAddress(text string) (string, error) {
	text = strings.TrimSpace(text)
	if strings.ContainsRune(text, '\\') || strings.ContainsFunc(text, unicode.IsSpace) {
		return "", errHTTPS
	}
	scheme := addressScheme.FindString(text)
	if scheme == "" || addressPort.MatchString(text[len(scheme):]) {
		text = "https://" + text
	}
	address, err := url.Parse(text)
	if err != nil || address.Scheme != "https" || address.Hostname() == "" || !validSitePort(address) {
		return "", errHTTPS
	}
	return address.String(), nil
}
