package webkit

import (
	"encoding/json"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/deinspanjer/agent-credentials-broker/internal/guide"
	"github.com/deinspanjer/agent-credentials-broker/internal/guidestudio"
)

// The guide studio's page tests: the studio's Go side with real guide
// windows on the test network. The studio's interface is replaced by calls
// of its actions.

// studioWindow adapts a guide window as cmd/guide-studio does, and records
// each output of the pick script.
type studioWindow struct {
	*GuideWindow
	rec *recorder
}

func (w studioWindow) Run(input []byte, done func([]byte, bool)) {
	w.GuideWindow.Run(guidestudio.CallBody(), input, func(output []byte, ok bool) {
		w.rec.observe("run-result", output)
		done(output, ok)
	})
}

func (w studioWindow) NextAction() int { return w.Host().NextAction() }

type studioSession struct {
	t      *testing.T
	root   string
	net    *testNetwork
	rec    *recorder
	studio *guidestudio.Studio
	mu     sync.Mutex
	win    *GuideWindow
}

func openStudio(t *testing.T) *studioSession {
	t.Helper()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module github.com/deinspanjer/agent-credentials-broker\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s := &studioSession{t: t, root: root, net: newTestNetwork(t), rec: &recorder{}}
	s.studio = guidestudio.New(root, func(recipe *guide.Recipe, values guide.Values, closed func()) guidestudio.Window {
		w := OpenGuide(Guide{
			Recipe: recipe, Values: values, Scripts: []string{guide.PageScript()}, NoRelay: true, StartScripts: []string{guidestudio.StartScript()},
			OnClose: func(guide.Outcome) { closed() },
			hidden:  true, anchor: s.net.certificate, proxy: s.net.proxyPort, observe: s.rec.observe,
		})
		s.mu.Lock()
		s.win = w
		s.mu.Unlock()
		return studioWindow{w, s.rec}
	})
	t.Cleanup(func() {
		s.do("studio.close", nil)
		if refused := s.net.refusedHosts(); len(refused) > 0 && !t.Failed() {
			t.Errorf("the page asked for other hosts: %v", refused)
		}
	})
	return s
}

func (s *studioSession) window() *GuideWindow {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.win
}

func (s *studioSession) do(action string, body any) (json.RawMessage, error) {
	data, _ := json.Marshal(body)
	result, err := s.studio.Handlers()[action](data)
	if err != nil {
		return nil, err
	}
	out, _ := json.Marshal(result)
	return out, nil
}

func (s *studioSession) must(action string, body any) json.RawMessage {
	s.t.Helper()
	out, err := s.do(action, body)
	if err != nil {
		s.t.Fatalf("%s: %v", action, err)
	}
	return out
}

type studioState struct {
	Recipe   *guide.Recipe                  `json:"recipe"`
	Counts   map[string]guidestudio.Count   `json:"counts"`
	Next     int                            `json:"next"`
	Picking  bool                           `json:"picking"`
	Picked   *picked                        `json:"picked"`
	Pending  *struct{ Report []reportItem } `json:"pending"`
	Exact    []bool                         `json:"exact"`
	Failures []guide.Failure                `json:"failures"`
	Leaks    []guidestudio.Finding          `json:"leaks"`
	Notice   string                         `json:"notice"`
	Personal []guidestudio.Personal         `json:"personal"`
	Disk     bool                           `json:"disk"`
	Snapshot *struct {
		File   string       `json:"file"`
		Report []reportItem `json:"report"`
	} `json:"snapshot"`
	Held []struct {
		ID   string `json:"id"`
		File string `json:"file"`
	} `json:"held"`
	// OpenAddress is the opening address with the studio's app values.
	OpenAddress string `json:"openAddress"`
}

type pickedValue struct {
	From  string `json:"from"`
	Value string `json:"value"`
}

type picked struct {
	Tag       string `json:"tag"`
	Proposals []struct {
		Matcher *guide.Matcher `json:"matcher"`
		Count   int            `json:"count"`
		One     bool           `json:"one"`
	} `json:"proposals"`
}

type reportItem struct {
	Kind        string `json:"kind"`
	Value       string `json:"value"`
	Placeholder string `json:"placeholder"`
	Count       int    `json:"count"`
}

func (s *studioSession) state() studioState {
	s.t.Helper()
	var st studioState
	if err := json.Unmarshal(s.must("studio.state", nil), &st); err != nil {
		s.t.Fatal(err)
	}
	return st
}

// waitState polls the studio, as its interface does, until ok holds.
func (s *studioSession) waitState(what string, ok func(studioState) bool) studioState {
	s.t.Helper()
	var last studioState
	waitFor(s.t, what, func() bool { last = s.state(); return ok(last) })
	return last
}

func (s *studioSession) eval(js string) string {
	s.t.Helper()
	return <-evalPage(s.window(), js)
}

// loaded waits until the window has loaded address.
func (s *studioSession) loaded(address string) {
	s.t.Helper()
	waitFor(s.t, "the page "+address, func() bool {
		return s.window() != nil && s.eval(`return location.href + "|" + document.readyState`) == address+"|complete"
	})
}

func (s *studioSession) visit(path string) {
	s.t.Helper()
	s.eval(`location.assign(` + quote("https://guide.test"+path) + `); return 1;`)
	waitFor(s.t, "the page "+path, func() bool {
		return s.eval(`return location.pathname + location.search + "|" + document.readyState`) == path+"|complete"
	})
}

// putRecipe writes a hand-made test recipe into the scratch clone as NAME.
func (s *studioSession) putRecipe(file, name string, change func(*guide.Recipe)) {
	s.t.Helper()
	recipe := testRecipe(s.t, file)
	recipe.Name = name
	if change != nil {
		change(recipe)
	}
	data, err := guide.Format(recipe)
	if err != nil {
		s.t.Fatal(err)
	}
	os.MkdirAll(filepath.Join(s.root, "guides"), 0o755)
	if err := os.WriteFile(filepath.Join(s.root, "guides", name+".json"), data, 0o644); err != nil {
		s.t.Fatal(err)
	}
}

// pick starts pick mode and clicks the element that selector finds, as the
// developer would.
func (s *studioSession) pick(body map[string]any, selector string) *picked {
	s.t.Helper()
	s.must("studio.pick", body)
	s.waitState("pick mode", func(st studioState) bool { return st.Picking })
	s.eval(`document.querySelector(` + quote(selector) + `).click(); return 1`)
	return s.waitState("the pick", func(st studioState) bool { return st.Picked != nil }).Picked
}

func (s *studioSession) stripOf() guide.Strip { return s.window().Host().Strip() }

// ---- 2.1: running a recipe ----

func TestTheStudioShowsTheSameCurrentStepAsTheConfigurationApp(t *testing.T) {
	for _, c := range []struct {
		file  string
		pages []string
	}{
		{"form.json", []string{"", "/tokens/new", "/login"}},
		{"wizard.json", []string{"", "/wizard/2"}},
	} {
		t.Run(c.file, func(t *testing.T) {
			s := openStudio(t)
			s.putRecipe(c.file, "under-test", nil)
			s.must("studio.open", map[string]string{"name": "under-test"})
			app := open(t, testRecipe(t, c.file))
			for _, page := range c.pages {
				if page != "" {
					s.visit(page)
					app.visit(page)
				}
				waitFor(t, "both strips on "+page, func() bool {
					a, b := app.strip(), s.stripOf()
					return a.Status != "Reading the page…" && a.Number == b.Number && a.Title == b.Title
				})
			}
		})
	}
}

func TestTheStudioRelaysNoNextActionAndOutlinesItsButton(t *testing.T) {
	s := openStudio(t)
	s.putRecipe("form.json", "test-form", nil)
	s.must("studio.open", map[string]string{"name": "test-form"})
	waitFor(t, "the repository step", func() bool { return s.stripOf().Number == 2 && s.stripOf().Button == guide.ButtonFill })
	s.window().apply(s.window().host.Press())
	st := s.waitState("the next action", func(st studioState) bool { return st.Next == 3 && st.Counts["steps.3.next.control"].One })
	if strip := s.stripOf(); strip.Button != "" || !strings.HasPrefix(strip.Status, "Press Generate token on the page.") {
		t.Fatalf("strip: %+v", strip)
	}
	s.window().apply(s.window().host.Press())
	waitFor(t, "the outline", func() bool {
		return s.eval(`const box = document.querySelector('[data-guide-studio=next]'); const button = document.getElementById('generate').getBoundingClientRect();
			return box ? String(Math.abs(box.getBoundingClientRect().left + 3 - button.left) < 1) : 'none'`) == "true"
	})
	if got := s.eval(`return window.clicks.join(",") + "|" + location.pathname`); got != "|/tokens/new" {
		t.Fatalf("the page received %s", got)
	}
	if strings.Contains(strings.Join(s.rec.all("call"), "\n"), `"call":"relay"`) || st.Counts["steps.3.next.control"].Count != 1 {
		t.Fatal("a relay call, or a count other than one")
	}
}

func TestOnTheTokenPageNoMessageToGoHoldsTheToken(t *testing.T) {
	s := openStudio(t)
	s.putRecipe("form.json", "test-form", nil)
	s.must("studio.open", map[string]string{"name": "test-form"})
	s.visit("/tokens/created")
	waitFor(t, "the token step", func() bool { return s.stripOf().Number == 5 })
	token := s.eval(`return document.getElementById('token').value`)
	if !strings.HasPrefix(token, "github_pat_") {
		t.Fatalf("the page shows %q", token)
	}
	if strip := s.stripOf(); strip.Button != "" || strip.Copied {
		t.Fatalf("strip: %+v", strip)
	}
	s.waitState("the token field's count", func(st studioState) bool { return st.Counts["steps.4.token"].One })
	p := s.pick(map[string]any{"step": 4}, "#token")
	if len(p.Proposals) == 0 || !p.Proposals[0].One || p.Proposals[0].Matcher.Label != "New token" {
		t.Fatalf("proposals: %+v", p.Proposals)
	}
	s.waitState("the step's counts", func(st studioState) bool { return st.Exact[4] })
	s.must("studio.save", map[string]any{"fixture": true, "step": 4})
	st := s.state()
	if st.Pending == nil || !slices.ContainsFunc(st.Pending.Report, func(r reportItem) bool { return r.Kind == "token" && r.Count == 1 }) {
		t.Fatalf("pending: %+v", st.Pending)
	}
	for _, kind := range []string{"run", "run-result", "result", "call", "strip", "navigated"} {
		for _, data := range s.rec.all(kind) {
			if strings.Contains(data, token) || strings.Contains(data, strings.Repeat("Z", 20)) {
				t.Fatalf("a %s message holds the token", kind)
			}
		}
	}
}

// ---- 1.2 and 1.3 in the window ----

func TestAnEditReachesTheStripWithoutReloadingThePage(t *testing.T) {
	s := openStudio(t)
	s.putRecipe("form.json", "test-form", nil)
	s.must("studio.open", map[string]string{"name": "test-form"})
	waitFor(t, "the repository step", func() bool { return s.stripOf().Number == 2 })
	s.eval(`window.marker = 'kept'; return 1`)
	navigations := len(s.rec.all("navigated"))
	st := s.state()
	step := st.Recipe.Steps[1]
	s.must("studio.edit", map[string]any{"op": "setStep", "step": 1, "id": step.ID, "label": "Which repositories", "byHand": step.ByHand})
	waitFor(t, "the new label", func() bool { return s.stripOf().Title == "Which repositories" })
	if s.eval(`return window.marker`) != "kept" || len(s.rec.all("navigated")) != navigations {
		t.Fatal("the page reloaded")
	}
}

func TestANewRecipesFirstStepIsRecognizedBeforeAnyFileIsWritten(t *testing.T) {
	s := openStudio(t)
	s.must("studio.new", map[string]string{"name": "example-token", "address": "https://guide.test/wizard/1"})
	s.loaded("https://guide.test/wizard/1")
	s.must("studio.edit", map[string]any{"op": "addStep", "step": -1})
	p := s.pick(map[string]any{"step": 0}, "h1")
	s.must("studio.edit", map[string]any{"op": "answer", "step": 0, "matcher": p.Proposals[0].Matcher, "answer": map[string]string{"as": "recognize"}})
	s.waitState("the recognized step", func(st studioState) bool { return st.Counts["steps.0.recognize"].One })
	if _, err := os.Stat(filepath.Join(s.root, "guides")); !os.IsNotExist(err) {
		t.Fatalf("guides/ exists: %v", err)
	}
}

// ---- 2.2: a changed page ----

func TestAMatcherCountsZeroAfterThePageRenamesItsLabel(t *testing.T) {
	s := openStudio(t)
	s.putRecipe("form.json", "test-form", nil)
	s.must("studio.open", map[string]string{"name": "test-form"})
	s.waitState("the name field", func(st studioState) bool { return st.Counts["steps.0.fill.0.control"].One })
	s.eval(`document.querySelector('label[for=name]').textContent = 'Name of the token'; return 1`)
	s.waitState("a count of zero", func(st studioState) bool {
		c := st.Counts["steps.0.fill.0.control"]
		return c.Count == 0 && !c.One && !st.Exact[0]
	})
}

// ---- 3.1: pick mode ----

func TestAPickedButtonOrLinkChangesNothingOnThePage(t *testing.T) {
	s := openStudio(t)
	s.putRecipe("form.json", "test-form", nil)
	s.must("studio.open", map[string]string{"name": "test-form"})
	waitFor(t, "the form", func() bool { return s.stripOf().Number == 2 })
	p := s.pick(map[string]any{"step": 3}, "#generate")
	if first := p.Proposals[0]; first.Matcher.Role != "button" || first.Matcher.Text != "Generate token" || first.Count != 1 || !first.One {
		t.Fatalf("proposals: %+v", p.Proposals)
	}
	s.pick(map[string]any{"step": 3}, "a[href='/settings']")
	if got := s.eval(`return window.clicks.join(",") + "|" + location.pathname`); got != "|/tokens/new" {
		t.Fatalf("the page received %s", got)
	}
}

func TestEscEndsPickModeAndTheNextClickReachesThePage(t *testing.T) {
	s := openStudio(t)
	s.putRecipe("form.json", "test-form", nil)
	s.must("studio.open", map[string]string{"name": "test-form"})
	waitFor(t, "the form", func() bool { return s.stripOf().Number == 2 })
	s.must("studio.pick", map[string]any{"step": 0})
	s.waitState("pick mode", func(st studioState) bool { return st.Picking })
	s.eval(`window.dispatchEvent(new KeyboardEvent('keydown', {key: 'Escape', bubbles: true})); return 1`)
	st := s.waitState("the end of pick mode", func(st studioState) bool { return !st.Picking })
	if st.Picked != nil {
		t.Fatalf("Esc picked %+v", st.Picked)
	}
	s.eval(`[...document.querySelectorAll('button')].find(b => b.textContent === 'Copy').click(); return 1`)
	if got := s.eval(`return window.clicks.join(",")`); got != "Copy" {
		t.Fatalf("the page received %q", got)
	}
}

func TestASharedLabelCountsTwoAndAScopedProposalCountsOne(t *testing.T) {
	s := openStudio(t)
	s.putRecipe("form.json", "test-form", nil)
	s.must("studio.open", map[string]string{"name": "test-form"})
	s.visit("/cases/shared")
	container := s.pick(map[string]any{"step": 0, "container": true}, "#account-access")
	scope := container.Proposals[0]
	if scope.Matcher.Role != "region" || !scope.One {
		t.Fatalf("container proposals: %+v", container.Proposals)
	}
	p := s.pick(map[string]any{"step": 0, "scope": scope.Matcher}, "#account-access")
	label := p.Proposals[0]
	if label.Matcher.Label != "Access" || label.Matcher.Within != nil || label.Count != 2 || label.One {
		t.Fatalf("label proposal: %+v", label)
	}
	i := slices.IndexFunc(p.Proposals, func(q struct {
		Matcher *guide.Matcher `json:"matcher"`
		Count   int            `json:"count"`
		One     bool           `json:"one"`
	}) bool {
		return q.One
	})
	if i < 0 || p.Proposals[i].Matcher.Within == nil || p.Proposals[i].Matcher.Label != "Access" || p.Proposals[i].Count != 1 {
		t.Fatalf("no scoped proposal: %+v", p.Proposals)
	}
}

func TestAStepOnAPageThatNoRouteCoversSavesWithAProposedRoute(t *testing.T) {
	s := openStudio(t)
	s.must("studio.new", map[string]string{"name": "example-wizard", "address": "https://guide.test/wizard/1"})
	s.loaded("https://guide.test/wizard/1")
	s.visit("/wizard/2")
	s.must("studio.edit", map[string]any{"op": "addStep", "step": -1})
	recognize := s.pick(map[string]any{"step": 0}, "h1").Proposals[0].Matcher
	s.must("studio.edit", map[string]any{"op": "answer", "step": 0, "matcher": recognize, "answer": map[string]string{"as": "recognize"}})
	create := s.pick(map[string]any{"step": 0}, "button").Proposals[0].Matcher
	s.must("studio.edit", map[string]any{"op": "answer", "step": 0, "matcher": create, "answer": map[string]any{"as": "read", "name": "create", "kind": "count"}})
	s.must("studio.edit", map[string]any{"op": "answer", "step": 0, "matcher": create, "answer": map[string]any{"as": "next", "label": "Create", "submits": true}})
	s.must("studio.edit", map[string]any{"op": "setDone", "step": 0, "done": []map[string]any{{"reading": "create", "op": "equals", "value": 0}}})
	s.must("studio.edit", map[string]any{"op": "setStep", "step": 0, "id": "access", "label": "Choose access", "byHand": "Choose the access and press Create."})
	s.waitState("the step's counts", func(st studioState) bool { return len(st.Exact) == 1 && st.Exact[0] })

	var asked struct {
		NeedRoute string `json:"needRoute"`
	}
	json.Unmarshal(s.must("studio.save", map[string]any{"fixture": true, "step": 0}), &asked)
	if asked.NeedRoute != "/wizard/*" {
		t.Fatalf("proposed route %q", asked.NeedRoute)
	}
	s.must("studio.save", map[string]any{"fixture": true, "step": 0, "route": asked.NeedRoute})
	s.must("studio.write", nil)
	data, err := os.ReadFile(filepath.Join(s.root, "guides", "example-wizard.json"))
	if err != nil {
		t.Fatal(err)
	}
	recipe, failures := guide.Parse(data)
	if failures != nil || !slices.Equal(recipe.Routes, []string{"/wizard/1", "/wizard/*"}) {
		t.Fatalf("routes %v, failures %v", recipe.Routes, failures)
	}
	if _, err := os.Stat(filepath.Join(s.root, "testdata", "guides", "example-wizard", "access.html")); err != nil {
		t.Fatal(err)
	}
	if got := s.eval(`return String(window.created)`); got != "undefined" {
		t.Fatalf("the page's Create was pressed: %s", got)
	}
}

// ---- 4.1: the fixture ----

func TestTheFixtureIsScrubbedInThePage(t *testing.T) {
	s := openStudio(t)
	s.putRecipe("form.json", "test-form", nil)
	s.must("studio.personal", map[string]any{"values": []guidestudio.Personal{{Kind: "login", Value: "example-user"}, {Kind: "name", Value: "Ada Lovelace"}}})
	s.must("studio.open", map[string]string{"name": "test-form"})
	s.visit("/cases/scrub?user=example-user&mail=someone%40example.org&from=203.0.113.77&session=planted-session-address-0123")
	fine := s.eval(`return document.getElementById('new-token').value`)
	classic := s.eval(`return document.getElementById('classic').dataset.token`)
	if !strings.HasPrefix(fine, "github_pat_") || !strings.HasPrefix(classic, "ghp_") {
		t.Fatalf("the page shows %q and %q", fine, classic)
	}
	// A page state that the scrub page shows, so that its fixture saves.
	s.must("studio.edit", map[string]any{"op": "addState"})
	s.must("studio.edit", map[string]any{"op": "answer", "state": true, "step": 1, "matcher": map[string]string{"role": "heading", "text": "Values to scrub"},
		"answer": map[string]string{"as": "recognize"}})
	s.must("studio.edit", map[string]any{"op": "setStep", "state": true, "step": 1, "id": "scrub-page", "label": "Scrub page", "byHand": "Nothing to do."})
	s.waitState("the state's count", func(st studioState) bool { return st.Counts["states.1.recognize"].One })
	result := s.must("studio.save", map[string]any{"fixture": true, "step": 1, "state": true, "route": "/cases/scrub"})
	st := s.state()
	if st.Pending == nil {
		t.Fatalf("not pending: %s %+v %+v", result, st.Failures, st.Leaks)
	}
	counts := map[string]int{}
	for _, item := range st.Pending.Report {
		counts[item.Kind+":"+item.Value] = item.Count
	}
	want := map[string]int{
		"token:": 2, "email:": 7, "session:": 7, "ip:": 2,
		"login:example-user": 7, "name:Ada Lovelace": 4,
	}
	for key, n := range want {
		if counts[key] != n {
			t.Errorf("%s replaced %d times, want %d (report %+v)", key, counts[key], n, st.Pending.Report)
		}
	}
	s.must("studio.write", nil)
	html, err := os.ReadFile(filepath.Join(s.root, "testdata", "guides", "test-form", "scrub-page.html"))
	if err != nil {
		t.Fatal(err)
	}
	var manifest guidestudio.Manifest
	data, _ := os.ReadFile(filepath.Join(s.root, "testdata", "guides", "test-form", "manifest.json"))
	json.Unmarshal(data, &manifest)
	planted := []string{fine, classic, "someone", "other%40", "json\\u0040", "planted-csrf", "planted-session", "planted-password", "203.0.113.77",
		"example-user", "Example-User", "Ada Lovelace", "Ada%20Lovelace", "Ada+Lovelace"}
	for _, value := range append(slices.Clone(planted), "<script", "<iframe", "onsubmit", "onclick") {
		if strings.Contains(string(html), value) || strings.Contains(string(data), value) {
			t.Errorf("the fixture or manifest holds %q", value)
		}
	}
	for _, kept := range []string{"octocat@2x.png", "TOKEN_PLACEHOLDER", "login-placeholder", "name-placeholder", "email-placeholder", `value="SCRUBBED"`, "192.0.2.1"} {
		if !strings.Contains(string(html), kept) {
			t.Errorf("the fixture lacks %q", kept)
		}
	}
	if address := manifest.Fixtures[0].Address; address != "https://guide.test/cases/scrub?user=login-placeholder&mail=email-placeholder&from=192.0.2.1&session=SCRUBBED" {
		t.Errorf("address %s", address)
	}
	// The page's messages to Go hold no original value, not even the
	// developer's own: the report names those by their index.
	for _, data := range s.rec.all("run-result") {
		for _, value := range planted {
			if strings.Contains(data, value) {
				t.Errorf("a message to Go holds %q", value)
			}
		}
	}
}

func TestARecipesScrubRuleCollectsAPersonalValueFromAnElementThatIsNotRendered(t *testing.T) {
	s := openStudio(t)
	s.putRecipe("form.json", "test-form", func(r *guide.Recipe) {
		r.Routes = append(r.Routes, "/cases/scrub")
		r.States = append(r.States, &guide.State{ID: "scrub-page", Label: "Scrub page", ByHand: "Nothing to do.",
			Recognize: &guide.Matcher{Role: "heading", Text: "Values to scrub"}})
		r.Scrub = &guide.Scrub{Collect: []*guide.Collect{{Kind: "login", Control: &guide.Matcher{CSS: "meta[name=user-login]"}, Attribute: "content"}}}
	})
	s.must("studio.open", map[string]string{"name": "test-form"})
	s.visit("/cases/scrub")
	// The rule runs as the page loads: the login joins the personal values,
	// marked as collected, before any save.
	s.waitState("the collected login", func(st studioState) bool {
		return slices.Contains(st.Personal, guidestudio.Personal{Kind: "login", Value: "example-user", Collected: true})
	})
	s.waitState("the state's count", func(st studioState) bool { return st.Counts["states.1.recognize"].One })
	s.must("studio.save", map[string]any{"fixture": true, "step": 1, "state": true})
	st := s.state()
	if st.Pending == nil || !slices.Contains(st.Pending.Report, reportItem{Kind: "login", Value: "example-user", Placeholder: "login-placeholder", Count: 6}) {
		t.Fatalf("pending: %+v, failures %+v, leaks %+v", st.Pending, st.Failures, st.Leaks)
	}
	s.must("studio.write", nil)
	html, err := os.ReadFile(filepath.Join(s.root, "testdata", "guides", "test-form", "scrub-page.html"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.ToLower(string(html)), "example-user") {
		t.Fatal("the fixture holds the collected login")
	}
}

// tree returns every file under root with its content.
func tree(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	filepath.WalkDir(root, func(file string, entry fs.DirEntry, err error) error {
		if err == nil && !entry.IsDir() {
			data, _ := os.ReadFile(file)
			out[file] = string(data)
		}
		return nil
	})
	return out
}

func TestAValueMarkedOnThePageIsScrubbedFromTheNextFixtureAndNeverWritten(t *testing.T) {
	s := openStudio(t)
	s.putRecipe("form.json", "test-form", func(r *guide.Recipe) {
		r.Routes = append(r.Routes, "/cases/scrub")
		r.States = append(r.States, &guide.State{ID: "scrub-page", Label: "Scrub page", ByHand: "Nothing to do.",
			Recognize: &guide.Matcher{Role: "heading", Text: "Values to scrub"}})
	})
	s.must("studio.open", map[string]string{"name": "test-form"})
	s.visit("/cases/scrub")
	p := s.pick(map[string]any{"step": 1, "state": true}, "#classic a")
	i := slices.IndexFunc(p.Proposals, func(q struct {
		Matcher *guide.Matcher `json:"matcher"`
		Count   int            `json:"count"`
		One     bool           `json:"one"`
	}) bool {
		return q.One
	})
	if i < 0 {
		t.Fatalf("proposals %+v", p.Proposals)
	}
	s.must("studio.markPersonal", map[string]any{"kind": "login", "matcher": p.Proposals[i].Matcher})
	if st := s.state(); !slices.Equal(st.Personal, []guidestudio.Personal{{Kind: "login", Value: "example-user"}}) || st.Picked != nil {
		t.Fatalf("personal %+v, picked %+v", st.Personal, st.Picked)
	}
	s.waitState("the state's count", func(st studioState) bool { return st.Counts["states.1.recognize"].One })
	s.must("studio.save", map[string]any{"fixture": true, "step": 1, "state": true})
	st := s.state()
	if st.Pending == nil || !slices.Contains(st.Pending.Report, reportItem{Kind: "login", Value: "example-user", Placeholder: "login-placeholder", Count: 6}) {
		t.Fatalf("pending: %+v, failures %+v, leaks %+v", st.Pending, st.Failures, st.Leaks)
	}
	s.must("studio.write", nil)
	files := tree(t, s.root)
	if html := files[filepath.Join(s.root, "testdata", "guides", "test-form", "scrub-page.html")]; !strings.Contains(html, "login-placeholder") {
		t.Fatalf("the fixture: %q", html)
	}
	for file, content := range files {
		if strings.Contains(strings.ToLower(content), "example-user") {
			t.Errorf("%s holds the marked value", file)
		}
	}
}

func TestOpenWithPresetsLoadsTheOpeningAddressThatTheStudioBuilt(t *testing.T) {
	s := openStudio(t)
	s.must("studio.values", map[string]any{"tokenName": "studio name", "expiryDays": 30, "contents": "read", "issues": "write",
		"pullRequests": "write", "allRepositories": true, "repositories": []string{}})
	// The starting address is any page of the origin.
	s.must("studio.new", map[string]string{"name": "example-token", "address": "https://guide.test/settings"})
	s.loaded("https://guide.test/settings")
	s.visit("/tokens/new")
	s.must("studio.edit", map[string]any{"op": "addStep", "step": -1})
	name := s.pick(map[string]any{"step": 0}, "#name").Proposals[0].Matcher
	s.must("studio.edit", map[string]any{"op": "answer", "step": 0, "matcher": name,
		"answer": map[string]string{"as": "fill", "field": "name", "set": "text", "app": "tokenName"}})
	expiry := s.pick(map[string]any{"step": 0}, "#expiry").Proposals[0].Matcher
	s.must("studio.edit", map[string]any{"op": "answer", "step": 0, "matcher": expiry,
		"answer": map[string]any{"as": "fill", "field": "expiry", "set": "option", "app": "expiryDays", "options": map[string]string{"30": "30 days", "90": "90 days"}}})
	s.must("studio.edit", map[string]any{"op": "setPreset", "step": 0, "fill": "name", "parameter": "name"})
	s.must("studio.edit", map[string]any{"op": "setPreset", "step": 0, "fill": "expiry", "parameter": "expires_in", "value": "90"})
	st := s.state()
	if want := "https://guide.test/tokens/new?name={tokenName}&expires_in=90"; st.Recipe.Open != want {
		t.Fatalf("open %s, want %s", st.Recipe.Open, want)
	}
	want := "https://guide.test/tokens/new?name=studio%20name&expires_in=90"
	if st.OpenAddress != want {
		t.Fatalf("shown %s, want %s", st.OpenAddress, want)
	}
	s.visit("/settings")
	s.must("studio.openPresets", nil)
	s.loaded(want)
	if got := s.eval(`return document.getElementById('name').value + '|' + document.getElementById('expiry').value`); got != "studio name|90" {
		t.Fatalf("the form shows %s", got)
	}
}

func TestAPickReachesNoListenerOfThePageNotEvenOneOnTheWindow(t *testing.T) {
	s := openStudio(t)
	s.putRecipe("form.json", "test-form", nil)
	s.must("studio.open", map[string]string{"name": "test-form"})
	s.visit("/cases/shared")
	s.pick(map[string]any{"step": 0}, "#account-access")
	if got := s.eval(`return window.pageEvents.join(",")`); got != "" {
		t.Fatalf("the page's window listeners received %s", got)
	}
	s.eval(`document.getElementById('account-access').click(); return 1`)
	if got := s.eval(`return window.pageEvents.join(",")`); got != "click" {
		t.Fatalf("after the pick, the page received %q", got)
	}
}

func TestABlankRecipeReadsThePageAndTheStripNamesTheStudiosNextAction(t *testing.T) {
	s := openStudio(t)
	s.must("studio.new", map[string]string{"name": "example-token", "address": "https://guide.test/settings"})
	s.loaded("https://guide.test/settings")
	waitFor(t, "the strip's next action", func() bool {
		return strings.HasPrefix(s.stripOf().Status, "The recipe has no step yet. In the Guide studio window, press Add the first step, then Pick")
	})
	if results := s.rec.all("result"); len(results) == 0 || !strings.Contains(results[len(results)-1], `"page":"ok"`) {
		t.Fatalf("the read failed: %v", results)
	}
	// The next action, as the strip names it, reaches a recognized step.
	s.must("studio.edit", map[string]any{"op": "addStep", "step": -1})
	waitFor(t, "a strip for a step", func() bool { return strings.HasPrefix(s.stripOf().Status, "No step of the recipe matches this page.") })
	p := s.pick(map[string]any{"step": 0}, "h1")
	s.must("studio.edit", map[string]any{"op": "answer", "step": 0, "matcher": p.Proposals[0].Matcher, "answer": map[string]string{"as": "recognize"}})
	s.waitState("the recognized step", func(st studioState) bool { return st.Counts["steps.0.recognize"].One })
	waitFor(t, "the strip's step", func() bool {
		strip := s.stripOf()
		return strip.Number == 1 && strings.HasPrefix(strip.Status, "The page shows this step. In the Guide studio window, pick")
	})
}

// ---- 8: before the GitHub recipes ----

func TestASnapshotOfAPageOutsideTheRoutesFromARecipeWithoutSteps(t *testing.T) {
	s := openStudio(t)
	s.must("studio.personal", map[string]any{"values": []guidestudio.Personal{{Kind: "login", Value: "example-user"}, {Kind: "name", Value: "Ada Lovelace"}}})
	s.must("studio.new", map[string]string{"name": "example-token", "address": "https://guide.test/settings"})
	s.loaded("https://guide.test/settings")
	s.visit("/cases/scrub?user=example-user&mail=someone%40example.org&from=203.0.113.77&session=planted-session-address-0123")
	fine := s.eval(`return document.getElementById('new-token').value`)
	classic := s.eval(`return document.getElementById('classic').dataset.token`)
	if !strings.HasPrefix(fine, "github_pat_") || !strings.HasPrefix(classic, "ghp_") {
		t.Fatalf("the page shows %q and %q", fine, classic)
	}
	s.must("studio.snapshot", map[string]string{})
	st := s.state()
	if st.Snapshot == nil || st.Snapshot.File != ".studio-snapshots/example-token/cases-scrub.html" {
		t.Fatalf("snapshot %+v, leaks %+v", st.Snapshot, st.Leaks)
	}
	counts := map[string]int{}
	for _, item := range st.Snapshot.Report {
		counts[item.Kind+":"+item.Value] = item.Count
	}
	for key, n := range map[string]int{"token:": 2, "email:": 7, "session:": 7, "ip:": 2, "login:example-user": 7, "name:Ada Lovelace": 4} {
		if counts[key] != n {
			t.Errorf("%s replaced %d times, want %d (report %+v)", key, counts[key], n, st.Snapshot.Report)
		}
	}
	s.must("studio.writeSnapshot", nil)
	files := tree(t, s.root)
	html := files[filepath.Join(s.root, ".studio-snapshots", "example-token", "cases-scrub.html")]
	if !strings.Contains(html, "login-placeholder") || !strings.Contains(html, "TOKEN_PLACEHOLDER") {
		t.Fatalf("the snapshot: %q", html)
	}
	planted := []string{fine, classic, "someone", "other%40", "json\\u0040", "planted-csrf", "planted-session", "planted-password", "203.0.113.77",
		"example-user", "Example-User", "Ada Lovelace", "Ada%20Lovelace", "Ada+Lovelace"}
	for file, content := range files {
		rel, _ := filepath.Rel(s.root, file)
		if rel != "go.mod" && !strings.HasPrefix(rel, ".studio-snapshots"+string(filepath.Separator)) {
			t.Errorf("the snapshot wrote %s", rel)
		}
		for _, value := range planted {
			if strings.Contains(content, value) {
				t.Errorf("%s holds %q", rel, value)
			}
		}
	}
	for _, data := range s.rec.all("run-result") {
		for _, value := range planted {
			if strings.Contains(data, value) {
				t.Errorf("a message to Go holds %q", value)
			}
		}
	}
}

func TestASignInStateIsHeldUntilTheFirstStepIsWritten(t *testing.T) {
	s := openStudio(t)
	s.must("studio.new", map[string]string{"name": "example-wizard", "address": "https://guide.test/login"})
	s.loaded("https://guide.test/login")
	s.eval(`document.getElementById('login').value = 'example-user'; document.getElementById('password').value = 'planted-password'; return 1`)
	s.must("studio.personal", map[string]any{"values": []guidestudio.Personal{{Kind: "login", Value: "example-user"}}})
	s.must("studio.edit", map[string]any{"op": "addState"})
	heading := s.pick(map[string]any{"step": 0, "state": true}, "h1").Proposals[0].Matcher
	s.must("studio.edit", map[string]any{"op": "answer", "state": true, "step": 0, "matcher": heading, "answer": map[string]string{"as": "recognize"}})
	s.must("studio.edit", map[string]any{"op": "setStep", "state": true, "step": 0, "id": "sign-in", "label": "Sign in", "byHand": "Sign in on the page."})
	s.waitState("the state's count", func(st studioState) bool { return st.Counts["states.0.recognize"].One })
	s.must("studio.save", map[string]any{"fixture": true, "step": 0, "state": true})
	s.must("studio.write", nil)
	if st := s.state(); len(st.Held) != 1 || st.Held[0].File != "sign-in.html" {
		t.Fatalf("held %+v, failures %+v, leaks %+v", st.Held, st.Failures, st.Leaks)
	}
	if files := tree(t, s.root); len(files) != 1 {
		t.Fatalf("a held state wrote %v", files)
	}

	// The first step, on the wizard's second page, writes the state with it.
	s.visit("/wizard/2")
	s.must("studio.edit", map[string]any{"op": "addStep", "step": -1})
	recognize := s.pick(map[string]any{"step": 0}, "h1").Proposals[0].Matcher
	s.must("studio.edit", map[string]any{"op": "answer", "step": 0, "matcher": recognize, "answer": map[string]string{"as": "recognize"}})
	create := s.pick(map[string]any{"step": 0}, "button").Proposals[0].Matcher
	s.must("studio.edit", map[string]any{"op": "answer", "step": 0, "matcher": create, "answer": map[string]any{"as": "read", "name": "create", "kind": "count"}})
	s.must("studio.edit", map[string]any{"op": "setDone", "step": 0, "done": []map[string]any{{"reading": "create", "op": "equals", "value": 0}}})
	s.must("studio.edit", map[string]any{"op": "setStep", "step": 0, "id": "access", "label": "Choose access", "byHand": "Choose the access and press Create."})
	s.waitState("the step's counts", func(st studioState) bool { return len(st.Exact) == 1 && st.Exact[0] })
	s.must("studio.save", map[string]any{"fixture": true, "step": 0, "route": "/wizard/*"})
	s.must("studio.write", nil)
	recipe, failures := guide.Parse([]byte(tree(t, s.root)[filepath.Join(s.root, "guides", "example-wizard.json")]))
	if failures != nil || len(recipe.States) != 1 || recipe.States[0].ID != "sign-in" {
		t.Fatalf("recipe %+v, failures %v", recipe, failures)
	}
	files := tree(t, s.root)
	signIn := files[filepath.Join(s.root, "testdata", "guides", "example-wizard", "sign-in.html")]
	if !strings.Contains(signIn, "Sign in to Guide test") || !strings.Contains(signIn, "login-placeholder") || files[filepath.Join(s.root, "testdata", "guides", "example-wizard", "access.html")] == "" {
		t.Fatalf("fixtures %v", slices.Collect(maps.Keys(files)))
	}
	for file, content := range files {
		if strings.Contains(content, "planted-password") || strings.Contains(content, "example-user") {
			t.Errorf("%s holds the password or the login", file)
		}
	}
	if problems := (guidestudio.Store{Root: s.root}).CheckRepository(); len(problems) != 0 {
		t.Fatalf("problems %v", problems)
	}
}

func TestAScrubRuleAnsweredOnThePageCollectsItsValue(t *testing.T) {
	s := openStudio(t)
	s.putRecipe("form.json", "test-form", func(r *guide.Recipe) { r.Routes = append(r.Routes, "/cases/scrub") })
	s.must("studio.open", map[string]string{"name": "test-form"})
	s.visit("/cases/scrub")
	p := s.pick(map[string]any{"step": 0}, "#classic a")
	i := slices.IndexFunc(p.Proposals, func(q struct {
		Matcher *guide.Matcher `json:"matcher"`
		Count   int            `json:"count"`
		One     bool           `json:"one"`
	}) bool {
		return q.One
	})
	if i < 0 {
		t.Fatalf("proposals %+v", p.Proposals)
	}
	s.must("studio.edit", map[string]any{"op": "answer", "step": 0, "matcher": p.Proposals[i].Matcher, "answer": map[string]string{"as": "collect", "kind": "login"}})
	s.must("studio.edit", map[string]any{"op": "setCollect", "collect": []map[string]any{
		{"kind": "login", "control": p.Proposals[i].Matcher},
		{"kind": "org", "control": map[string]string{"css": "meta[name=csrf-token]"}, "attribute": "content"},
	}})
	st := s.waitState("the collected values", func(st studioState) bool {
		return slices.Contains(st.Personal, guidestudio.Personal{Kind: "login", Value: "example-user", Collected: true}) &&
			slices.Contains(st.Personal, guidestudio.Personal{Kind: "org", Value: "planted-csrf-meta-0123456789", Collected: true})
	})
	if len(st.Recipe.Scrub.Collect) != 2 {
		t.Fatalf("scrub %+v", st.Recipe.Scrub)
	}
}

func TestTheRepositoriesValueDecidesAReviewStepOnTheOpenPage(t *testing.T) {
	s := openStudio(t)
	s.putRecipe("review.json", "test-review", nil)
	s.must("studio.open", map[string]string{"name": "test-review"})
	s.loaded("https://guide.test/review/1")
	// An expiry that is soon keeps the second step open.
	s.visit("/review/1?expires=" + time.Now().AddDate(0, 0, 3).Format(time.DateOnly))
	navigations := len(s.rec.all("navigated"))
	values := map[string]any{"tokenName": "studio name", "expiryDays": 30, "contents": "write", "issues": "write", "pullRequests": "write", "allRepositories": false}
	for _, c := range []struct {
		repositories []string
		number       int
	}{
		{[]string{"octo/one", "octo/three"}, 1},
		{[]string{"octo/two"}, 2},
	} {
		values["repositories"] = c.repositories
		s.must("studio.values", values)
		waitFor(t, "step "+strconv.Itoa(c.number), func() bool { return s.stripOf().Number == c.number })
	}
	if len(s.rec.all("navigated")) != navigations {
		t.Fatal("new values navigated the page")
	}
}

func TestANextActionsConditionSetInTheStudioDecidesItsOutline(t *testing.T) {
	s := openStudio(t)
	s.putRecipe("review.json", "test-review", func(r *guide.Recipe) { r.Steps[1].Next.When = nil })
	soon := time.Now().AddDate(0, 0, 3).Format(time.DateOnly)
	s.must("studio.open", map[string]string{"name": "test-review"})
	s.visit("/review/1?expires=" + soon)
	s.waitState("the next action without a condition", func(st studioState) bool { return st.Next == 1 })
	s.must("studio.edit", map[string]any{"op": "setWhen", "step": 1, "when": []map[string]any{{"reading": "expires", "op": "before", "days": 1}}})
	s.waitState("no next action", func(st studioState) bool { return st.Next == -1 })
	s.must("studio.edit", map[string]any{"op": "setWhen", "step": 1, "when": []map[string]any{{"reading": "expires", "op": "before", "days": 7}}})
	s.waitState("the next action", func(st studioState) bool { return st.Next == 1 && st.Counts["steps.1.next.control"].One })
}

func TestAHandEditDuringUnsavedWorkKeepsTheRunningWorkingCopy(t *testing.T) {
	s := openStudio(t)
	s.putRecipe("form.json", "test-form", nil)
	s.must("studio.open", map[string]string{"name": "test-form"})
	waitFor(t, "the repository step", func() bool { return s.stripOf().Number == 2 })
	st := s.state()
	s.must("studio.edit", map[string]any{"op": "setStep", "step": 1, "id": st.Recipe.Steps[1].ID, "label": "Mine", "byHand": st.Recipe.Steps[1].ByHand})
	waitFor(t, "the working copy's label", func() bool { return s.stripOf().Title == "Mine" })
	s.putRecipe("form.json", "test-form", func(r *guide.Recipe) { r.Steps[1].Label = "Theirs" })
	s.waitState("the choice", func(st studioState) bool { return st.Disk })
	if title := s.stripOf().Title; title != "Mine" {
		t.Fatalf("the strip shows %q", title)
	}
	s.must("studio.reloadDisk", nil)
	waitFor(t, "the file's label", func() bool { return s.stripOf().Title == "Theirs" })
}

// The studio's own GitHub rules collect the login, the user ID, and each
// token's ID and name, the IDs out of part of a link, an id, and an
// avatar's address, with no value typed; a snapshot then holds none.
func TestTheStudiosGitHubRulesCollectValuesOutOfPartsOfAttributes(t *testing.T) {
	s := openStudio(t)
	s.must("studio.new", map[string]string{"name": "example-token", "address": "https://guide.test/settings"})
	s.loaded("https://guide.test/settings")
	s.must("studio.edit", map[string]any{"op": "setCollect", "collect": guidestudio.SiteRules("https://github.com")})
	s.visit("/cases/tokens")
	want := []guidestudio.Personal{
		{Kind: "login", Value: "example-user", Collected: true}, {Kind: "other", Value: "1234567", Collected: true},
		{Kind: "other", Value: "7654321", Collected: true}, {Kind: "other", Value: "7654322", Collected: true},
		{Kind: "tokenname", Value: "laptop-token-of-ada", Collected: true}, {Kind: "tokenname", Value: "desk-token-of-ada", Collected: true},
	}
	st := s.waitState("the collected values", func(st studioState) bool {
		for _, p := range want {
			if !slices.Contains(st.Personal, p) {
				return false
			}
		}
		return true
	})
	// The description, edited on the page, is collected as it shows now.
	s.eval(`document.querySelector('textarea').value = 'edited-description-of-ada'; return 1`)
	st = s.waitState("the edited description", func(st studioState) bool {
		return slices.Contains(st.Personal, guidestudio.Personal{Kind: "other", Value: "edited-description-of-ada", Collected: true})
	})
	if len(st.Personal) != len(want)+2 {
		t.Fatalf("collected %+v", st.Personal)
	}
	s.must("studio.snapshot", map[string]string{})
	s.must("studio.writeSnapshot", nil)
	html := tree(t, s.root)[filepath.Join(s.root, ".studio-snapshots", "example-token", "cases-tokens.html")]
	for _, value := range []string{"example-user", "1234567", "7654321", "7654322", "laptop-token-of-ada", "desk-token-of-ada", "laptop-of-ada-description", "edited-description-of-ada"} {
		if strings.Contains(html, value) {
			t.Errorf("the snapshot holds %s", value)
		}
	}
	if !strings.Contains(html, "/settings/personal-access-tokens/new") || !strings.Contains(html, "New tokens appear") {
		t.Fatal("the scrub took more than the values")
	}
}

// Pick a container on GitHub's custom controls proposes a matcher that
// holds whatever the control shows: the expiry's own element by its id,
// past the menu's generated ids, and a permission's row by its name.
func TestPickAContainerProposesMatchersThatOutliveTheControlsValue(t *testing.T) {
	s := openStudio(t)
	s.putRecipe("menus.json", "test-menus", nil)
	s.must("studio.open", map[string]string{"name": "test-menus"})
	s.loaded("https://guide.test/cases/menus?expires_in=90&contents=write&issues=write&pull_requests=write")
	s.eval(`document.getElementById('expiry-button').id = 'action-menu-2e9d0d30-7f41-481a-bc41-e38a81728159-button'; return 1`)
	p := s.pick(map[string]any{"step": 0, "container": true}, "#token-expiration button")
	if !slices.ContainsFunc(p.Proposals, func(q struct {
		Matcher *guide.Matcher `json:"matcher"`
		Count   int            `json:"count"`
		One     bool           `json:"one"`
	}) bool {
		return q.One && q.Matcher.CSS == "#token-expiration"
	}) {
		t.Fatalf("proposals %+v", p.Proposals)
	}
	s.must("studio.cancelPick", nil)
	p = s.pick(map[string]any{"step": 1, "container": true}, "[data-permission=Issues] button")
	if len(p.Proposals) == 0 || !p.Proposals[0].One || *p.Proposals[0].Matcher != (guide.Matcher{Role: "listitem", Text: "Issues. More information available below."}) {
		t.Fatalf("proposals %+v", p.Proposals)
	}
}

// A personal value that is part of an element's text: the developer marks
// the part, and every other place the page shows it is scrubbed too.
func TestAMarkedPartOfATextIsScrubbedEverywhere(t *testing.T) {
	s := openStudio(t)
	s.must("studio.new", map[string]string{"name": "example-token", "address": "https://guide.test/settings"})
	s.loaded("https://guide.test/settings")
	s.visit("/cases/tokens")
	// The answer reads the element's whole text, its children's included.
	p := s.pick(map[string]any{"step": -1}, "#owner")
	owner := p.Proposals[len(p.Proposals)-1].Matcher
	if values := s.values(owner); len(values) == 0 || values[0] != (pickedValue{From: "text", Value: "Signed in as example-user · example-user/dotfiles"}) {
		t.Fatalf("values %+v", values)
	}
	if _, err := s.do("studio.markPersonal", map[string]any{"kind": "login", "matcher": owner, "value": "someone-else"}); err == nil {
		t.Fatal("a part that the element does not hold was taken")
	}
	s.must("studio.markPersonal", map[string]any{"kind": "login", "matcher": owner, "value": "EXAMPLE-USER"})
	// An element that holds the value only in an attribute: the avatar.
	s.must("studio.cancelPick", nil)
	p = s.pick(map[string]any{"step": -1}, "header img")
	if values := s.values(p.Proposals[len(p.Proposals)-1].Matcher); !slices.Contains(values, pickedValue{From: "alt", Value: "@login-placeholder"}) {
		// The login is a personal value of the session by now: it comes
		// back as its placeholder.
		t.Fatalf("values %+v", values)
	}
	s.must("studio.markPersonal", map[string]any{"kind": "other", "matcher": p.Proposals[len(p.Proposals)-1].Matcher, "value": "1234567"})
	if st := s.state(); !slices.Contains(st.Personal, guidestudio.Personal{Kind: "login", Value: "example-user"}) ||
		!slices.Contains(st.Personal, guidestudio.Personal{Kind: "other", Value: "1234567"}) {
		t.Fatalf("personal %+v", st.Personal)
	}
	s.must("studio.snapshot", map[string]string{})
	if st := s.state(); st.Snapshot == nil {
		t.Fatalf("no snapshot: leaks %+v", st.Leaks)
	}
	s.must("studio.writeSnapshot", nil)
	html := tree(t, s.root)[filepath.Join(s.root, ".studio-snapshots", "example-token", "cases-tokens.html")]
	if html == "" || strings.Contains(html, "example-user") || strings.Contains(html, "1234567") {
		t.Fatalf("the snapshot holds the login or the user ID, or is missing: %d bytes", len(html))
	}
	if !strings.Contains(html, "login-placeholder/dotfiles") {
		t.Fatal("the rest of the text went with the login")
	}
}

// values reads where the element that matcher finds holds a value, as the
// answer A personal value asks.
func (s *studioSession) values(matcher *guide.Matcher) []pickedValue {
	s.t.Helper()
	var reply struct {
		Values []pickedValue `json:"values"`
	}
	if err := json.Unmarshal(s.must("studio.pickValues", map[string]any{"matcher": matcher}), &reply); err != nil {
		s.t.Fatal(err)
	}
	return reply.Values
}

// An ordinary pick sends no element's text or attributes; the values that
// the answer A personal value reads hold no password, session value, or
// personal value that the session knows, and the page script sends none of
// them to Go.
func TestTheValuesOfAPickedElementHoldNoSecretOrKnownValue(t *testing.T) {
	s := openStudio(t)
	s.must("studio.personal", map[string]any{"values": []guidestudio.Personal{{Kind: "name", Value: "Example-User"}}})
	s.must("studio.new", map[string]string{"name": "example-token", "address": "https://guide.test/settings"})
	s.loaded("https://guide.test/settings")
	s.visit("/cases/scrub")
	before := len(s.rec.all("run-result"))
	p := s.pick(map[string]any{"step": -1}, "#classic")
	if v := s.values(p.Proposals[len(p.Proposals)-1].Matcher); len(v) == 0 || strings.Contains(strings.ToLower(v[0].Value), "example-user") {
		t.Fatalf("text values %+v", v)
	}
	for matcher, planted := range map[string]string{"#secret": "planted-password", "a[href*=session_id]": "planted-session-link"} {
		for _, v := range s.values(&guide.Matcher{CSS: matcher}) {
			if strings.Contains(v.Value, planted) {
				t.Errorf("%s offers %q", matcher, v.Value)
			}
		}
	}
	for _, out := range s.rec.all("run-result")[before:] {
		for _, planted := range []string{"planted-password", "planted-session-link", "Example-User", "example-user"} {
			if strings.Contains(out, planted) {
				t.Errorf("a message to Go holds %q: %.120s", planted, out)
			}
		}
	}
}
