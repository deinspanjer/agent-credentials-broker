package studio

import (
	"os"
	"strings"
	"testing"
)

// Give the writer the original fixture bytes, as if the page scrub were bypassed.
func TestCaptureRefusesRawPrivacyLayers(t *testing.T) {
	personal := []Personal{{Kind: "login", Value: "fixturelogin"}, {Kind: "id", Value: "7654321"}, {Kind: "name", Value: "Ada Lovelace"}, {Kind: "name", Value: "Renée"}}
	check := func(t *testing.T, p pageAnswer) {
		t.Helper()
		s := captureLibrary(t)
		_, hits, err := s.writeCapture("example.org", p, personal)
		if err != nil || len(hits) == 0 {
			t.Errorf("expected a finding, got %v %v", hits, err)
		}
		if _, e := os.Stat(s.store); !os.IsNotExist(e) {
			t.Error("refusal created the store")
		}
	}
	for group, values := range map[string][]string{
		"escapes":     {"/pulls?q=is%3Aopen+author%3Afixturelogin", "?return_to=%2Ffixturelogin%2Frepo", "?q=%40fixturelogin", "by%20fixturelogin", `{"name":"\u003efixturelogin"}`, `{"msg":"hi\nfixturelogin"}`, "%227654321%22", `<a href="?q=&#37;253Afixturelogin">`, `Ren\u00e9e`, "fixture<wbr>login"},
		"credentials": {`<input value="fixture-value" type=hidden name=atl_token>`, `<input name=_token type=hidden value=fixture-value>`, "GHSAT" + "FixtureRawValue", "ghs_" + "short", "fixturemail＠example.org"},
		"whitespace":  {"Ada\n   Lovelace", "Ada&nbsp;Lovelace", "Ada  Lovelace", "Ada\u00a0Lovelace"},
	} {
		t.Run(group, func(t *testing.T) {
			for _, v := range values {
				t.Run(v, func(t *testing.T) { p := cleanPage(); p.HTML = v; check(t, p) })
			}
		})
	}
	for _, key := range strings.Fields("token access_token code jwt signature key sid api_key refresh_token client_secret") {
		t.Run("query/"+key, func(t *testing.T) { p := cleanPage(); p.Address += "?" + key + "=fixture-value"; check(t, p) })
	}
	t.Run("encoded path", func(t *testing.T) {
		p := cleanPage()
		p.Address = "https://example.org/a%2Ffixturelogin/x"
		check(t, p)
	})
	t.Run("generated filename", func(t *testing.T) {
		c := capture{File: "003-a-fixturelogin-x.html"}
		if len(c.findings(personal)) == 0 {
			t.Error("filename passed")
		}
	})
}

func TestCaptureKeepsCleanQueryNeighbors(t *testing.T) {
	s := captureLibrary(t)
	p := cleanPage()
	p.Address += "?token=SCRUBBED&tab=kept"
	p.HTML = `<a href="?token=SCRUBBED&amp;tab=kept">feed</a>`
	saveClean(t, s, p)
}
