package studio

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/deinspanjer/agent-credentials-broker/testdata/captureprobes"
)

func captureLibrary(t *testing.T) library {
	return library{clone: makeClone(t), store: filepath.Join(t.TempDir(), "store")}
}
func cleanPage() pageAnswer {
	return pageAnswer{Page: "ok", HTML: "<h1>Page</h1>", Address: "https://example.org/settings/42", Title: "Settings", Report: []replacement{}}
}
func saveClean(t *testing.T, s library, p pageAnswer) capture {
	t.Helper()
	c, f, e := s.writeCapture("example.org", p, nil)
	if e != nil || len(f) > 0 || c.Number < 1 {
		t.Fatalf("capture %v findings=%v err=%v", c, f, e)
	}
	return c
}
func TestCapturesNumberInOrder(t *testing.T) {
	s := captureLibrary(t)
	for i, name := range []string{"001-settings-id.html", "002-settings-id.html", "003-settings-id.html"} {
		c := saveClean(t, s, cleanPage())
		if c.File != name || c.Number != i+1 {
			t.Fatal(c)
		}
	}
	orphan := filepath.Join(s.store, "sites", "example.org", "010-before-crash.html")
	writeFixture(t, orphan, "original")
	if c := saveClean(t, s, cleanPage()); c.Number != 11 {
		t.Fatal(c)
	}
	data, _ := os.ReadFile(orphan)
	if string(data) != "original" {
		t.Fatal("orphan replaced")
	}
}

func TestACaptureThatHoldsAValueWritesNothing(t *testing.T) {
	s := captureLibrary(t)
	saveClean(t, s, cleanPage())
	before := cloneContents(t, s.store)
	for _, in := range []struct {
		field, value, kind string
		line               int
	}{
		{"html", "first\n<i title='ghp_" + "fixture'>", "ghp_ value", 2}, {"html", "first\nsomeone@example.org", "email address", 2},
		{"html", "first\nFIXTURE-USER", "personal value (login)", 2}, {"title", "Fixture-User", "personal value (login)", 0}, {"report", "fixture-user", "personal value (login)", 0},
	} {
		p := cleanPage()
		switch in.field {
		case "html":
			p.HTML = in.value
		case "title":
			p.Title = in.value
		case "report":
			p.Report = []replacement{{Kind: "login", Placeholder: in.value, Count: 1}}
		}
		_, f, e := s.writeCapture("example.org", p, []Personal{{Kind: "login", Value: "fixture-user"}})
		if e != nil || len(f) == 0 || f[0].Kind != in.kind || f[0].Line < 1 || in.line > 0 && f[0].Line != in.line {
			t.Errorf("%s: findings %v error %v", in.field, f, e)
		}
		if !reflect.DeepEqual(before, cloneContents(t, s.store)) {
			t.Fatal("refusal changed the store")
		}
	}
}
func TestALoginInThePathNamesNoFile(t *testing.T) {
	s := captureLibrary(t)
	p := cleanPage()
	p.Address = "https://example.org/u/login-placeholder"
	c, fs, e := s.writeCapture("example.org", p, []Personal{{Value: "fixture-user", Kind: "login"}})
	b, _ := json.Marshal(c)
	captureprobes.AssertFixtureAbsent(t, "login/capture-entry", string(b))
	if c.File != "001-u-login-placeholder.html" || len(fs) > 0 || e != nil {
		t.Fatal(c, fs, e)
	}
}

func TestFirstCaptureChecksItsCompleteEntryBeforeCreatingTheStore(t *testing.T) {
	for _, tc := range []struct{ field, value string }{{"title", "Fixture & Co"}, {"file", "001"}} {
		t.Run(tc.field, func(t *testing.T) {
			s := captureLibrary(t)
			p := cleanPage()
			if tc.field == "title" {
				p.Title = tc.value
			}
			_, hits, e := s.writeCapture("example.org", p, []Personal{{Kind: "name", Value: tc.value}})
			if e != nil || len(hits) == 0 {
				t.Errorf("expected a finding, got %v (%v)", hits, e)
			}
			if _, e := os.Stat(s.store); !os.IsNotExist(e) {
				t.Error("a finding created the store")
			}
		})
	}
}
func TestCapturesArePrivate(t *testing.T) {
	s := captureLibrary(t)
	c := saveClean(t, s, cleanPage())
	for _, rel := range []string{".", "sites", "sites/example.org", "sites/example.org/captures.json", "sites/example.org/" + c.File} {
		st, e := os.Stat(filepath.Join(s.store, rel))
		if e != nil {
			t.Fatal(e)
		}
		want := os.FileMode(0600)
		if st.IsDir() {
			want = 0700
		}
		if st.Mode().Perm() != want {
			t.Errorf("%s: %v", rel, st.Mode())
		}
	}
}
func TestCapturesOutliveTheClone(t *testing.T) {
	s := captureLibrary(t)
	c1 := saveClean(t, s, cleanPage())
	c2 := saveClean(t, s, cleanPage())
	if err := os.RemoveAll(s.clone); err != nil {
		t.Fatal(err)
	}
	r := studioRouter(t, makeClone(t), s.store)
	exploreTestSite(t, r, "https://example.org/")
	got := result[struct{ Captures []capture }](t, callStudio(t, r, "studio.work", nil))
	if !reflect.DeepEqual(got.Captures, []capture{c1, c2}) {
		t.Fatal(got)
	}
}
func TestTheHomeScreenCountsCaptures(t *testing.T) {
	s := captureLibrary(t)
	saveClean(t, s, cleanPage())
	saveClean(t, s, cleanPage())
	r := studioRouter(t, s.clone, s.store)
	result[state](t, startAt(t, r, "https://another.test", "another-guide"))
	got := result[struct {
		Sites         []string
		CaptureCounts map[string]int
	}](t, callStudio(t, r, "studio.state", nil))
	if !reflect.DeepEqual(got.Sites, []string{"another.test", "example.org"}) || got.CaptureCounts["example.org"] != 2 {
		t.Fatal(got)
	}
}
