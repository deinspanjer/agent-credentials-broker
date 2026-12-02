package guide

import (
	"net/url"
	"strings"
)

// HTTPSOrigin returns an HTTPS origin with a lowercase host and no default
// port. Addresses without an HTTPS host or with user info have no origin here.
func HTTPSOrigin(address *url.URL) string {
	if address == nil || address.Scheme != "https" || address.Hostname() == "" || address.User != nil {
		return ""
	}
	host := strings.ToLower(address.Host)
	port := address.Port()
	if strings.TrimLeft(port, "0") == "443" {
		host = strings.TrimSuffix(host, ":"+port)
	}
	return "https://" + host
}
