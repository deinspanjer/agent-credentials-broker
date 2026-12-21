//go:build studio

package studio

import (
	"encoding/json"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/deinspanjer/agent-credentials-broker/app"
	"github.com/deinspanjer/agent-credentials-broker/internal/guide"
)

type toolFixture struct {
	t            *testing.T
	r            *app.Router
	rec          workRecorder
	clone, store string
	p            pageAnswer
	value        string
	observed     []pageRequest
}

func newTools(t *testing.T) *toolFixture {
	f := &toolFixture{t: t, clone: makeClone(t), store: filepath.Join(t.TempDir(), "store"), p: cleanPage(), value: "Fixture-Login"}
	f.r = routerWithOpener(t, f.clone, f.store, f.rec.open)
	f.site("example.org")
	return f
}
func (f *toolFixture) site(host string) {
	if f.rec.window != nil {
		f.rec.window.Close()
	}
	exploreTestSite(f.t, f.r, "https://"+host)
	f.attach(host)
}
func (f *toolFixture) attach(host string) {
	f.rec.window.address = "https://" + host + "/settings"
	f.rec.window.revision.Store(1)
	f.p.Address = f.rec.window.address
	f.rec.window.run = func(b []byte, done func([]byte, bool)) {
		var in pageRequest
		if err := json.Unmarshal(b, &in); err != nil {
			f.t.Fatal(err)
		}
		f.observed = append(f.observed, in)
		p := f.p
		switch in.Call {
		case "pick":
			p.Sources = []source{{From: "text", Value: "Displayed stand-in", Parts: []string{"Displayed", "stand-in"}}}
		case "take":
			p.Value = f.value
		}
		out, _ := json.Marshal(p)
		done(out, true)
	}
}
func (f *toolFixture) call(action string, body any) studioReply {
	return callStudio(f.t, f.r, "studio."+action, body)
}
func (f *toolFixture) take(value, kind string) studioReply {
	f.value = value
	assertOpened(f.t, f.call("mark.start", nil))
	picked := result[struct{ Sources []source }](f.t, f.call("mark.result", nil))
	if len(picked.Sources) == 0 {
		f.t.Fatal("no sources")
	}
	return f.call("mark.take", map[string]any{"source": 0, "part": 1, "kind": kind})
}

type listed struct {
	Values []struct {
		Personal
		NotUsed bool `json:"notUsed"`
	}
}

func TestPlaceholdersFollowTheSession(t *testing.T) {
	f := newTools(t)
	v := result[listed](t, f.take("Fixture-Login", "login"))
	if len(v.Values) != 1 || v.Values[0].Placeholder != "login-placeholder" {
		t.Fatal(v)
	}
	for range 3 {
		result[any](t, f.call("page.capture", nil))
		in := f.observed[len(f.observed)-1]
		if len(in.Personal) != 1 || in.Personal[0].Placeholder != "login-placeholder" {
			t.Fatal(in)
		}
	}
	f.p.Collected = []Personal{{Kind: "login", Value: "Second-Login", Placeholder: "login-placeholder-2"}}
	before := len(f.observed)
	start := make(chan struct{})
	replies := make(chan studioReply, 2)
	for _, action := range []string{"page.capture", "page.collect"} {
		go func() { <-start; replies <- f.call(action, nil) }()
	}
	close(start)
	for range 2 {
		result[any](t, <-replies)
	}
	if len(f.observed) != before+2 || len(f.observed[before].Personal) != 1 || len(f.observed[before+1].Personal) != 2 {
		t.Fatal("overlapping page calls did not see committed values")
	}
}
func TestTheStudioRefusesSomeValues(t *testing.T) {
	f := newTools(t)
	result[listed](t, f.take("Fixture-Login", "login"))
	for _, tc := range []struct{ value, text string }{{"x", string(errValue)}, {"ghp_" + "fixture", string(errValue)}, {"EXAMPLE", string(errHostLabel)}, {"fixture-login", string(errDuplicate)}, {"login-placeholder", string(errValue)}} {
		assertRefusal(t, f.take(tc.value, "other"), tc.text)
	}
}
func TestForgettingAndIgnoring(t *testing.T) {
	f := newTools(t)
	result[listed](t, f.take("Fixture-Login", "login"))
	f.p.Collected = []Personal{{Kind: "repository", Value: "docs", Placeholder: "repository-placeholder"}}
	got := result[struct{ Capture capture }](t, f.call("page.capture", nil))
	path := filepath.Join(f.store, "sites", "example.org", got.Capture.File)
	before, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	for _, p := range []string{"login-placeholder", "repository-placeholder"} {
		result[listed](t, f.call("values.forget", map[string]string{"placeholder": p}))
	}
	result[any](t, f.call("page.capture", nil))
	in := f.observed[len(f.observed)-1]
	wire, _ := json.Marshal(in)
	if len(in.Personal) != 0 || strings.Contains(strings.ToLower(string(wire)), "docs") {
		t.Fatal(in)
	}
	if v := result[listed](t, f.call("work", nil)); len(v.Values) != 0 {
		t.Fatal(v)
	}
	after, e := os.ReadFile(path)
	if e != nil || string(after) != string(before) {
		t.Fatal("previous capture changed")
	}
}
func TestValuesApplyOnEverySite(t *testing.T) {
	f := newTools(t)
	f.site("elsewhere.test")
	result[listed](t, f.take("Fixture Name", "name"))
	result[listed](t, f.take("example", "login"))
	f.site("example.net")
	f.p.HTML = "<p>Fixture Name</p>"
	got := result[struct{ Findings []Finding }](t, f.call("page.capture", nil))
	if len(got.Findings) != 1 {
		t.Fatal(got)
	}
	in := f.observed[len(f.observed)-1]
	if len(in.Personal) != 1 || in.Personal[0].Value != "Fixture Name" {
		t.Fatal(in)
	}
	f.p.HTML = "<p>example</p>"
	if got := result[struct{ Capture capture }](t, f.call("page.capture", nil)); got.Capture.Number != 1 {
		t.Fatal(got)
	}
	v := result[listed](t, f.call("work", nil))
	if len(v.Values) != 2 || v.Values[0].NotUsed || !v.Values[1].NotUsed {
		t.Fatal(v)
	}
}
func TestAMismatchedPlaceholderIsRefused(t *testing.T) {
	f := newTools(t)
	f.p.Collected = []Personal{{Kind: "login", Value: "First", Placeholder: "login-placeholder"}, {Kind: "login", Value: "Second", Placeholder: "login-placeholder-3"}}
	assertRefusal(t, f.call("page.capture", nil), string(errPageChanged))
	if _, e := os.Stat(f.store); !os.IsNotExist(e) {
		t.Fatal("refusal created store")
	}
	if got := result[listed](t, f.call("work", nil)); len(got.Values) != 0 {
		t.Fatal("partial merge")
	}
}
func TestCredentialKindsShareNeutralLabels(t *testing.T) {
	f := newTools(t)
	f.p.Collected = []Personal{
		{Kind: "tokenname", Value: "deploy", Placeholder: "label-placeholder"},
		{Kind: "secretname", Value: "package", Placeholder: "label-placeholder-2"},
		{Kind: "label", Value: "release", Placeholder: "label-placeholder-3"},
	}
	got := result[listed](t, f.call("page.collect", nil))
	if len(got.Values) != len(f.p.Collected) {
		t.Fatal("writer did not accept the page's neutral labels")
	}
}
func TestAFailedCollectIsQuiet(t *testing.T) {
	f := newTools(t)
	before := result[listed](t, f.take("Fixture-Login", "login"))
	f.rec.window.run = nil
	if after := result[listed](t, f.call("page.collect", nil)); !reflect.DeepEqual(before, after) {
		t.Fatal(after)
	}
}
func TestACaptureOffTheSiteIsRefused(t *testing.T) {
	f := newTools(t)
	for _, addr := range []string{"", "https://elsewhere.test/page"} {
		f.rec.window.address = addr
		assertRefusal(t, f.call("page.capture", nil), string(errOffSite))
	}
	if len(f.observed) != 0 {
		t.Fatal("called page")
	}
}
func TestAFailedPageCallIsRefused(t *testing.T) {
	f := newTools(t)
	f.rec.window.run = nil
	assertRefusal(t, f.call("page.capture", nil), string(errPageChanged))
	if _, err := os.Stat(f.store); !os.IsNotExist(err) {
		t.Fatal("created store")
	}
}
func TestNoValueReachesAFile(t *testing.T) {
	f := newTools(t)
	const marked, collected = `Fixture "One"`, `Fixture & Two`
	result[listed](t, f.take(marked, "name"))
	f.p.Collected = []Personal{{Kind: "org", Value: collected, Placeholder: "org-placeholder"}}
	f.p.Report = []replacement{{"name", "name-placeholder", 1}, {"org", "org-placeholder", 1}}
	f.p.HTML = "<p>name-placeholder / org-placeholder</p>"
	saved := result[struct{ Capture capture }](t, f.call("page.capture", nil))
	dir := filepath.Join(f.store, "sites", "example.org")
	var manifest flow
	data, e := os.ReadFile(filepath.Join(dir, "captures.json"))
	if e != nil || json.Unmarshal(data, &manifest) != nil || len(manifest.Captures) != 1 || !reflect.DeepEqual(manifest.Captures[0].Report, f.p.Report) {
		t.Fatal("the capture's replacement report was not saved")
	}
	content, e := os.ReadFile(filepath.Join(dir, saved.Capture.File))
	if e != nil || string(content) != f.p.HTML {
		t.Fatal("the scrubbed page was not saved")
	}
	for _, root := range []string{f.store, f.clone} {
		if err := fs.WalkDir(os.DirFS(root), ".", func(path string, row fs.DirEntry, e error) error {
			if e != nil || row.IsDir() {
				return e
			}
			b, e := os.ReadFile(filepath.Join(root, path))
			if e != nil {
				return e
			}
			for _, form := range []string{marked, `Fixture &quot;One&quot;`, `Fixture \"One\"`, `Fixture%20%22One%22`, `Fixture+%22One%22`,
				collected, `Fixture &amp; Two`, `Fixture \u0026 Two`, `Fixture%20%26%20Two`, `Fixture+%26+Two`} {
				if strings.Contains(path+string(b), form) {
					t.Errorf("%s contains personal value", path)
				}
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
}
func TestCapturingWritesNothingInTheClone(t *testing.T) {
	f := newTools(t)
	home := t.TempDir()
	git := func(args ...string) string {
		cmd := exec.Command("/usr/bin/git", args...)
		cmd.Dir = f.clone
		cmd.Env = []string{"HOME=" + home, "PATH=/usr/bin:/bin", "GIT_CONFIG_NOSYSTEM=1"}
		b, e := cmd.CombinedOutput()
		if e != nil {
			t.Fatal(e)
		}
		return string(b)
	}
	git("init", "--template=")
	before := git("--no-optional-locks", "status", "--porcelain", "--ignored")
	tree := cloneContents(t, f.clone)
	result[listed](t, f.take("Fixture-Login", "login"))
	result[listed](t, f.call("page.collect", nil))
	result[any](t, f.call("page.capture", nil))
	if after := git("--no-optional-locks", "status", "--porcelain", "--ignored"); before != after || !reflect.DeepEqual(tree, cloneContents(t, f.clone)) {
		t.Fatal("clone changed")
	}
}
func TestAMarkEndsWithItsSite(t *testing.T) {
	for _, mode := range []string{"cancel", "closed", "document", "second"} {
		t.Run(mode, func(t *testing.T) {
			f := newTools(t)
			normal := f.rec.window.run
			f.rec.window.run = func(b []byte, done func([]byte, bool)) {
				var in pageRequest
				json.Unmarshal(b, &in)
				if in.Call != "pick" {
					normal(b, done)
				}
			}
			assertOpened(t, f.call("mark.start", nil))
			ready := make(chan struct{})
			ch := make(chan studioReply, 1)
			// Bind this waiter to the first mark before a second one is started.
			// All other cancellation causes leave its completed result available.
			f.rec.window.onRevision = sync.OnceFunc(func() { close(ready) })
			go func() { ch <- f.call("mark.result", nil) }()
			<-ready
			result[any](t, f.call("page.capture", nil))
			switch mode {
			case "cancel":
				assertOpened(t, f.call("mark.cancel", nil))
			case "closed":
				f.rec.window.Close()
			case "document":
				f.rec.window.revision.Add(1)
			case "second":
				assertOpened(t, f.call("mark.start", nil))
			}
			select {
			case ans := <-ch:
				if v := result[struct{ Cancelled bool }](t, ans); !v.Cancelled {
					t.Fatal("did not cancel")
				}
			case <-time.After(3 * time.Second):
				t.Fatal("mark.result still waiting")
			}
		})
	}
	f := newTools(t)
	v := result[listed](t, f.take("From the page", "name"))
	if len(v.Values) != 1 || v.Values[0].Value != "From the page" {
		t.Fatal(v)
	}
	assertOpened(t, f.call("mark.start", nil))
	result[any](t, f.call("mark.result", nil))
	for _, body := range []any{map[string]any{"source": "from column", "kind": "name"}, map[string]any{"source": 0, "part": "from column", "kind": "name"}, map[string]any{"source": 0, "part": 0, "value": "from column", "kind": "name"}} {
		before := len(f.observed)
		if ans := f.call("mark.take", body); ans.Error == "" || len(f.observed) != before {
			t.Fatal("accepted text from column")
		}
	}
}
func TestSiteRulesApplyBesideGuideRules(t *testing.T) {
	rules := SiteRules("github.com")
	if len(rules) == 0 {
		t.Fatal("no GitHub rules")
	}
	recipe, failures := guide.Parse([]byte(guideFixture(t)))
	if len(failures) != 0 {
		t.Fatal(failures)
	}
	recipe.Scrub = &guide.Scrub{Collect: rules}
	b, e := guide.Format(recipe)
	if e != nil || len(guide.Check(b)) != 0 {
		t.Fatal("invalid rules")
	}
	f := newTools(t)
	f.site("github.com")
	check := func(n int) {
		t.Helper()
		for _, a := range []string{"page.collect", "page.capture"} {
			result[any](t, f.call(a, nil))
			if len(f.observed[len(f.observed)-1].Collect) != n {
				t.Fatal("wrong rules for " + a)
			}
		}
	}
	check(len(rules))
	f.rec.window.Close()
	result[state](t, startAt(t, f.r, "https://github.com", "fixture-guide"))
	assertOpened(t, f.call("draft.open", map[string]string{"site": "github.com", "name": "fixture-guide"}))
	f.attach("github.com")
	check(len(rules))
	recipe.Scrub.Collect = rules[:1]
	b, _ = guide.Format(recipe)
	writeFixture(t, filepath.Join(f.clone, "guides", recipe.Name+".json"), string(b))
	f.rec.window.Close()
	openTestGuide(t, f.r)
	f.attach("guide.test")
	check(1)
	f.rec.window.Close()
	writeFixture(t, filepath.Join(f.clone, "guides", recipe.Name+".json"), strings.ReplaceAll(string(b), "https://guide.test", "https://github.com"))
	openTestGuide(t, f.r)
	f.attach("github.com")
	check(len(rules) + 1)
}

func TestStartGuideOnExploredSite(t *testing.T) {
	f := newTools(t)
	result[listed](t, f.take("private-name", "name"))
	start := func(name string) studioReply { return f.call("draft.start", map[string]string{"name": name}) }
	for _, name := range []string{"private-name", "example-private-name-review"} {
		denied := result[struct{ Findings []Finding }](t, start(name))
		if len(denied.Findings) != 1 || denied.Findings[0].Kind != "personal value (name)" {
			t.Fatal(name, denied)
		}
	}
	if _, err := os.Stat(f.store); !os.IsNotExist(err) {
		t.Fatal("refused start created store", err)
	}
	assertOpened(t, start("test-guide"))
	got := result[workReply](t, f.call("work", nil))
	if got.Kind != "draft" || got.Name != "test-guide" || got.Address != "https://example.org/settings" || f.rec.count != 1 {
		t.Fatal(got)
	}
	if want := (guide.Recipe{Name: "test-guide", Title: "test-guide", Origin: "https://example.org", Open: "https://example.org/"}); !reflect.DeepEqual(f.rec.window.reloaded, &want) || f.rec.window.reloadValues.ExpiryDays != 7 {
		t.Fatal("wrong reload recipe or test values")
	}
	if start("second").Error == "" {
		t.Fatal("started from draft")
	}
	assertOpened(t, f.call("work.close", nil))
	if start("second").Error == "" {
		t.Fatal("started from home")
	}
	writeFixture(t, filepath.Join(f.clone, "guides", "test-form.json"), guideFixture(t))
	openTestGuide(t, f.r)
	if start("second").Error == "" {
		t.Fatal("started from guide")
	}
}

func TestDraftNameUsesTheValuesActiveOnItsSite(t *testing.T) {
	f := newTools(t)
	result[listed](t, f.take("bitbucket", "login"))
	name := map[string]string{"name": "bitbucket-token"}
	denied := result[struct{ Findings []Finding }](t, f.call("draft.start", name))
	if len(denied.Findings) != 1 || denied.Findings[0].Kind != "personal value (login)" {
		t.Fatal(denied)
	}
	f.site("bitbucket.org")
	work := result[listed](t, f.call("work", nil))
	if len(work.Values) != 1 || !work.Values[0].NotUsed {
		t.Fatal(work)
	}
	assertOpened(t, f.call("draft.start", name))
}
