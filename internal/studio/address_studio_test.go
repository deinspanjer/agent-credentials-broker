//go:build studio

package studio

import "testing"

func TestTheAddressThatTypedTextMeans(t *testing.T) {
	for _, test := range []struct{ input, want string }{
		{"https://example.com", "https://example.com"},
		{"HTTPS://example.com", "https://example.com"},
		{"  example.com/settings  ", "https://example.com/settings"},
		{"example.com", "https://example.com"},
		{"example.com:8443", "https://example.com:8443"},
		{"example.com:8443/settings", "https://example.com:8443/settings"},
		{"localhost:8443", "https://localhost:8443"},
		{"http://example.com", ""},
		{"ftp://example.com", ""},
		{"javascript:alert(1)", ""},
		{"file:///example", ""},
		{"about:blank", ""},
		{"mailto:author@example.com", ""},
		{"https://", ""},
		{"//example.com", ""},
		{"two words", ""},
		{"", ""},
	} {
		t.Run(test.input, func(t *testing.T) {
			got, err := TypedAddress(test.input)
			if got != test.want || (err != nil) != (test.want == "") {
				t.Fatalf("TypedAddress: %q, %v; want %q", got, err, test.want)
			}
		})
	}
}
