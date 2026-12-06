package studio

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/deinspanjer/agent-credentials-broker/testdata/captureprobes"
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

func TestRawCaptureCorpus(t *testing.T) {
	captureprobes.Run(t, func(t *testing.T, r captureprobes.Row) {
		var known []Personal
		for _, s := range append(r.Known, r.Collected...) {
			kind, value := captureprobes.KnownValue(s)
			known = append(known, Personal{Kind: kind, Value: value})
		}
		p := cleanPage()
		p.HTML = "<html><body>" + r.HTML + "</body></html>"
		p.Title = r.Title
		p.Address = "https://example.org" + r.Address
		store := captureLibrary(t)
		_, hits, err := store.writeCapture("example.org", p, known)
		if err != nil || (len(hits) > 0) != (r.Kind == "leak") {
			t.Fatalf("raw writer: %v %v", hits, err)
		}
		if r.Kind == "leak" {
			if _, e := os.Stat(store.store); !os.IsNotExist(e) {
				t.Fatal("refusal created store")
			}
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

func fixtureHTML(t *testing.T, name string) string {
	t.Helper()
	b, e := os.ReadFile("../../testdata/guide-pages/sites/guide.test/cases/" + name + ".html")
	if e != nil {
		t.Fatal(e)
	}
	return string(b)
}
func TestCredentialCarriersRefusePublication(t *testing.T) {
	for _, line := range strings.Split(fixtureHTML(t, "credential-contexts"), "\n") {
		if !strings.Contains(line, "fixture-") {
			continue
		}
		t.Run(strings.Fields(line)[0], func(t *testing.T) {
			s := captureLibrary(t)
			p := cleanPage()
			p.HTML = line
			_, hits, e := s.writeCapture("example.org", p, nil)
			if e != nil || len(hits) == 0 {
				t.Errorf("accepted %s: %v", line, e)
			}
			if _, err := os.Stat(s.store); !os.IsNotExist(err) {
				t.Error("created store")
			}
		})
	}
	for _, suffix := range []string{"/cb#access_token=fixture-address", "/go?next=%2Fcb%23id_token%3Dfixture-address", "/password_reset/fixture-address"} {
		p := cleanPage()
		p.Address = "https://example.org" + suffix
		if _, hits, e := captureLibrary(t).writeCapture("example.org", p, nil); e != nil || len(hits) == 0 {
			t.Errorf("accepted address %s", suffix)
		}
	}
}
func TestJoinedLoginCaptures(t *testing.T) {
	for _, join := range []string{"-", "_"} {
		p := cleanPage()
		p.Address = "https://example.org/fixturelogin" + join + "site/settings"
		if _, hits, e := captureLibrary(t).writeCapture("example.org", p, []Personal{{Kind: "login", Value: "fixturelogin"}}); e != nil || len(hits) > 0 {
			t.Errorf("refused joined identifier: %v %v", hits, e)
		}
	}
}
func TestCodeReviewCapture(t *testing.T) {
	html := fixtureHTML(t, "code-review")
	before, rest, _ := strings.Cut(html, "<template>")
	row, after, _ := strings.Cut(rest, "</template>")
	after, _, _ = strings.Cut(after, "<script>")
	var page strings.Builder
	page.WriteString(before)
	for i := 1; i <= 2000; i++ {
		page.WriteString(strings.ReplaceAll(row, "ROW", fmt.Sprint(i)))
	}
	page.WriteString(after)
	s := captureLibrary(t)
	p := cleanPage()
	p.HTML = page.String()
	start := time.Now()
	c, hits, e := s.writeCapture("example.org", p, []Personal{{Kind: "login", Value: "fixturelogin"}})
	t.Logf("Go check and publication: %d bytes, %s, findings %d", len(p.HTML), time.Since(start), len(hits))
	if e != nil || len(hits) > 0 {
		t.Fatalf("refused code page: %v %v", hits, e)
	}
	b, e := os.ReadFile(filepath.Join(s.store, "sites", "example.org", c.File))
	if e != nil || string(b) != p.HTML || !strings.Contains(string(b), `data-line="2000"`) {
		t.Fatal("incomplete capture")
	}
}

func TestDeepEncodingRefusesOnlyThatCapture(t *testing.T) {
	p := cleanPage()
	p.HTML = `<a href="/cb%` + strings.Repeat("25", 12) + `23id_token=x">Callback</a>`
	s := captureLibrary(t)
	_, hits, e := s.writeCapture("example.org", p, nil)
	if e != nil || len(hits) == 0 {
		t.Fatal("uninspected field accepted")
	}
	if _, err := os.Stat(s.store); !os.IsNotExist(err) {
		t.Fatal("partial write")
	}
}

func TestWriterDistinguishesExamplesAndMarkup(t *testing.T) {
	for _, line := range strings.Split(fixtureHTML(t, "capture-fidelity"), "\n") {
		if line == "" {
			continue
		}
		html := strings.NewReplacer("fixture-prose'fixture-tail", "SCRUBBED", "fixture-css)fixture-tail", "SCRUBBED", "fixture-prose", "SCRUBBED", "fixture-css", "SCRUBBED").Replace(line)
		if hits := Leaks("capture", html, nil); len(hits) > 0 {
			t.Errorf("refused %s: %v", html, hits)
		}
	}
	p := []Personal{{Kind: "tokenname", Value: "class"}, {Kind: "tokenname", Value: "section"}}
	for _, tc := range []struct {
		html string
		want bool
	}{
		{`<section class="guide-panel">notes</section>`, false},
		{`<section title="class">notes</section>`, true},
		{`<div>section</div>`, true},
		{`<pre>Compare &lt;b with section</pre>`, true},
		{`<span data-part="&lt;section class=&quot;guide-panel&quot;&gt;ok&lt;/section&gt;"></span>`, true},
	} {
		if hits := Leaks("capture", tc.html, p); (len(hits) > 0) != tc.want {
			t.Errorf("findings %v for %s", hits, tc.html)
		}
	}
}

func TestWriterIgnoresItsOwnMarkupNames(t *testing.T) {
	p := cleanPage()
	p.HTML = `<!DOCTYPE html><html><head><title>Settings</title></head><body class="guide">OK</body></html>`
	for _, word := range []string{"title", "class", "html"} {
		if _, hits, err := captureLibrary(t).writeCapture("example.org", p, []Personal{{Kind: "tokenname", Value: word}}); len(hits) != 0 || err != nil {
			t.Errorf("%s: %v %v", word, hits, err)
		}
	}
}
