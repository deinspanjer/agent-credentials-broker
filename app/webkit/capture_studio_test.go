//go:build studio

package webkit_test

import (
	"encoding/json"
	"fmt"
	"html"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/deinspanjer/agent-credentials-broker/app"
	"github.com/deinspanjer/agent-credentials-broker/app/webkit"
	"github.com/deinspanjer/agent-credentials-broker/internal/guide"
	"github.com/deinspanjer/agent-credentials-broker/internal/studio"
	"github.com/deinspanjer/agent-credentials-broker/testdata/captureprobes"
)

type source struct {
	From, Value string
	Parts       []string
}

func TestWebKitCaptureCorpus(t *testing.T) {
	w := pageWindow(t, "/cases/credential-contexts")
	captureprobes.Run(t, func(t *testing.T, r captureprobes.Row) {
		window := w
		if r.Fixture != "" {
			window = pageWindow(t, r.Address)
		} else {
			data, _ := json.Marshal(r)
			if webkit.EvalPage(w, `const r=`+string(data)+`;
				document.head.replaceChildren();
				document.title=r.Title;
				document.body.innerHTML=r.HTML;
				if(location.href!==location.origin+r.Address) history.replaceState(null,'',r.Address);
				return 'ready'`) != "ready" {
				t.Fatal("fixture load")
			}
		}
		webkit.WaitFor(t, "probe document revision", func() bool {
			return window.DocumentRevision() != 0 && window.Address() == "https://guide.test"+r.Address
		})
		known := collectCorpusValues(t, window, r.Known)
		reply := runPage(t, window, "capture", map[string]any{"personal": known, "collect": studio.SiteRules(r.Site)})
		if r.DenyPage {
			select {
			case out := <-reply:
				if len(out) != 0 {
					t.Error("page returned uninspected content")
				}
			case <-time.After(10 * time.Second):
				t.Fatal("capture did not finish")
			}
			return
		}
		p, _ := pageResult(t, reply)
		if r.Site != "" {
			got := map[string]string{}
			for _, value := range p.Collected {
				got[value.Value] = value.Kind
				found := false
				for _, replacement := range p.Report {
					if replacement.Placeholder == value.Placeholder && replacement.Kind == value.Kind && replacement.Count > 0 {
						found = true
					}
				}
				if !found {
					t.Errorf("no replacement of kind %s reported for %s", value.Kind, value.Placeholder)
				}
			}
			want := map[string]string{}
			for _, s := range r.Collected {
				kind, value := captureprobes.KnownValue(s)
				want[value] = kind
			}
			if !maps.Equal(got, want) {
				t.Errorf("site collected %v; want %v", got, want)
			}
			known = append(known, p.Collected...)
		}
		if r.SessionCount != nil {
			count := 0
			for _, item := range p.Report {
				if item.Kind == "session" {
					count += item.Count
				}
			}
			if count != *r.SessionCount {
				t.Errorf("report counted %d session replacements; want %d", count, *r.SessionCount)
			}
		}
		values := p.HTML + "\n" + p.Address + "\n" + p.Title
		for _, s := range r.Absent {
			if strings.Contains(values, s) {
				t.Errorf("page retained %q", s)
			}
		}
		for _, s := range r.Keep {
			if !strings.Contains(values, s) {
				t.Errorf("page lost %q", s)
			}
		}
		hits := studio.Leaks("capture", p.HTML, known)
		if r.DenyWriter {
			if len(hits) != 1 || hits[0].Kind != "nested encoding" {
				t.Errorf("expected field budget refusal: %v", hits)
			}
		} else if len(hits) > 0 {
			t.Errorf("writer refused page output: %v", hits)
		}
		meta := `<a href="` + html.EscapeString(p.Address) + `">` + html.EscapeString(p.Title) + `</a>`
		if hits := studio.Leaks("entry", meta, known); len(hits) > 0 {
			t.Errorf("writer refused metadata: %v", hits)
		}
	})
}

// Obtain the same placeholders a guide's collect rules would use, including
// the shared sequence when several kinds have credential-shaped names.
func collectCorpusValues(t *testing.T, w *webkit.GuideWindow, known []string) []studio.Personal {
	t.Helper()
	var values []string
	var rules []guide.Collect
	for i, s := range known {
		kind, value := captureprobes.KnownValue(s)
		values = append(values, value)
		rules = append(rules, guide.Collect{Kind: kind, Control: &guide.Matcher{CSS: fmt.Sprintf("#probe-known-%d", i)}, Attribute: "content"})
	}
	data, _ := json.Marshal(values)
	webkit.EvalPage(w, `const values=`+string(data)+`;
        values.forEach((value,i)=>{ const el=document.createElement('meta');el.id='probe-known-'+i;el.content=value;document.head.append(el); });return 1`)
	p, _ := pageResult(t, runPage(t, w, "collect", map[string]any{"collect": rules}))
	webkit.EvalPage(w, `document.head.querySelectorAll('meta[id^="probe-known-"]').forEach(el=>el.remove());return 1`)
	if len(p.Collected) != len(known) {
		t.Fatalf("collected %d of %d fixture values", len(p.Collected), len(known))
	}
	for i, v := range p.Collected {
		if v.Kind != rules[i].Kind || v.Value != values[i] {
			t.Fatalf("wrong fixture value at %d", i)
		}
	}
	return p.Collected
}

type pageReply struct {
	HTML, Address, Title, Value string
	Sources                     []source
	Collected                   []studio.Personal
	Report                      []struct {
		Kind, Placeholder string
		Count             int
	}
}

func pageWindow(t *testing.T, path string) *webkit.GuideWindow {
	t.Helper()
	g := webkit.StudioGuide{Guide: fixtureWindow(t, "form.json"), StartScripts: []string{studio.StartScript()}}
	g.Recipe.Open = "https://guide.test" + path
	w := studioWindow(t, g, webkit.NewRecorder())
	webkit.WaitFor(t, "fixture document", func() bool {
		return webkit.EvalPage(w, `return location.href+"|"+document.readyState`) == g.Recipe.Open+"|complete"
	})
	return w
}

func runPage(t *testing.T, w *webkit.GuideWindow, call string, args map[string]any) <-chan []byte {
	t.Helper()
	if args == nil {
		args = map[string]any{}
	}
	args["call"], args["origin"] = call, "https://guide.test"
	input, err := json.Marshal(args)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan []byte, 1)
	w.Run(studio.CallBody(), input, func(out []byte, ok bool) {
		if !ok {
			out = nil
		}
		done <- out
	})
	return done
}

func pageResult(t *testing.T, ch <-chan []byte) (pageReply, string) {
	t.Helper()
	select {
	case buf := <-ch:
		var got pageReply
		if err := json.Unmarshal(buf, &got); err != nil {
			t.Fatalf("page call returned no JSON: %v", err)
		}
		return got, string(buf)
	case <-time.After(10 * time.Second):
		t.Fatal("no page reply")
	}
	return pageReply{}, ""
}

func TestTheCaptureScrubsEachKind(t *testing.T) {
	w := pageWindow(t, "/cases/scrub?user=example-user&mail=someone%40example.org&from=203.0.113.77&session=planted-session-address-0123")
	webkit.EvalPage(w, `const extras=document.createElement('section');
		extras.innerHTML='<input type="checkbox"><textarea></textarea><select><option>A</option><option>B</option></select><template><script>planted-template</script><input type="password" value="planted-password"></template>';
		document.body.append(extras); extras.querySelector('input').checked=true;
		extras.querySelector('textarea').value="live text"; extras.querySelector('select').selectedIndex=1;
		document.title="A report for example-user"; return 1`)
	got, wire := pageResult(t, runPage(t, w, "capture", map[string]any{"personal": []studio.Personal{
		{Kind: "login", Value: "example-user", Placeholder: "login-placeholder"}, {Kind: "name", Value: "Ada Lovelace", Placeholder: "name-placeholder"},
	}}))
	captureprobes.AssertFixtureAbsent(t, "scrub/wire-lowercase", strings.ToLower(wire))
	captureprobes.AssertFixtureAbsent(t, "scrub/html", got.HTML)
	for _, keep := range []string{"octocat@2x.png", "TOKEN_PLACEHOLDER", `value="SCRUBBED"`, "192.0.2.1", `value="name-placeholder"`, `type="checkbox" checked`, ">live text</textarea>", `<option selected="">B`} {
		if !strings.Contains(got.HTML, keep) {
			t.Errorf("capture missing %s", keep)
		}
	}
	counts := map[string]int{}
	for _, r := range got.Report {
		counts[r.Kind] = r.Count
	}
	if want := map[string]int{"token": 2, "email": 7, "session": 7, "ip": 2, "login": 9, "name": 4}; !reflect.DeepEqual(want, counts) {
		t.Errorf("tally %v, want %v", counts, want)
	}
	if got.Title != "A report for login-placeholder" || got.Address != "https://guide.test/cases/scrub?user=login-placeholder&mail=email-placeholder&from=192.0.2.1&session=SCRUBBED" {
		t.Errorf("metadata: %s %s", got.Title, got.Address)
	}
}

func TestCapturePrivacyLayers(t *testing.T) {
	w := pageWindow(t, "/cases/privacy")
	webkit.EvalPage(w, `history.replaceState(null,'','/a%2Ffixturelogin/x?access_token=fixture-query-value');return 1`)
	webkit.WaitFor(t, "the updated address to become readable", func() bool {
		return w.DocumentRevision() != 0 && strings.Contains(w.Address(), "/a%2Ffixturelogin/x")
	})
	got, _ := pageResult(t, runPage(t, w, "capture", map[string]any{"personal": []studio.Personal{
		{Value: "fixturelogin", Kind: "login", Placeholder: "login-placeholder"},
		{Value: "7654321", Kind: "id", Placeholder: "id-placeholder"},
		{Value: "Ada Lovelace", Kind: "name", Placeholder: "name-placeholder"},
		{Value: "Renée", Kind: "name", Placeholder: "name-placeholder-2"},
	}}))
	t.Run("escapes", func(t *testing.T) {
		captureprobes.AssertFixtureAbsent(t, "privacy/escapes", got.HTML)
		if !strings.Contains(got.Address, "/a%2Flogin-placeholder/x") {
			t.Errorf("address: %s", got.Address)
		}
	})
	t.Run("credentials", func(t *testing.T) {
		captureprobes.AssertFixtureAbsent(t, "privacy/credentials", got.HTML+got.Address)
	})
	t.Run("whitespace", func(t *testing.T) {
		captureprobes.AssertFixtureAbsent(t, "privacy/whitespace", got.HTML)
		if strings.Count(got.HTML, "<p>name-placeholder</p>") != 3 {
			t.Error("not all three whitespace runs were replaced")
		}
	})
}

func TestPageScrubsCredentialCarriers(t *testing.T) {
	w := pageWindow(t, "/cases/credential-contexts#access_token=fixture-address")
	got, _ := pageResult(t, runPage(t, w, "capture", nil))
	captureprobes.AssertFixtureAbsent(t, "credential-contexts/address", got.Address)
	captureprobes.AssertFixtureAbsent(t, "credential-contexts/html", got.HTML)
	if !strings.Contains(got.HTML, "Continue") || !strings.Contains(got.Address, "#access_token=SCRUBBED") {
		t.Fatal("capture lost the page or its fragment structure")
	}
	if !strings.Contains(got.HTML, "9007199254740993") {
		t.Fatal("scrubbing the nested link changed its neighboring JSON integer")
	}
	if !strings.Contains(got.HTML, "kept-pair") {
		t.Fatal("scrubbing a credential pair changed a neighboring object")
	}
	webkit.EvalPage(w, `document.body.dataset.deep = '/cb%'+'25'.repeat(12)+'23id_token=x';return 1`)
	select {
	case reply := <-runPage(t, w, "capture", nil):
		if len(reply) != 0 {
			t.Fatal("returned a capture with uninspected layers")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("capture did not complete")
	}
}
func TestPageCapturesCodeReview(t *testing.T) {
	w := pageWindow(t, "/cases/code-review")
	start := time.Now()
	got, _ := pageResult(t, runPage(t, w, "capture", nil))
	t.Logf("WebKit capture+reply: %d bytes, %s", len(got.HTML), time.Since(start))
	if !strings.Contains(got.HTML, `data-line="2000"`) || !strings.Contains(got.HTML, "End of diff") {
		t.Fatal("incomplete capture")
	}
}

func TestCapturePreservesGuideMarkup(t *testing.T) {
	w := pageWindow(t, "/cases/capture-fidelity")
	for _, known := range []string{"class", "section"} {
		t.Run(known, func(t *testing.T) {
			p := studio.Personal{Value: known, Kind: "tokenname", Placeholder: "label-placeholder"}
			got, _ := pageResult(t, runPage(t, w, "capture", map[string]any{"personal": []studio.Personal{p}}))
			for _, want := range []string{`<section class="guide-panel"`, "Visit /cb?token=SCRUBBED now", "Read /cb?token=SCRUBBED next", `url('/cb?token=SCRUBBED'); color: red;`, `src:url("/cb?token=SCRUBBED");mask:url(/cb?otp=SCRUBBED);color:blue`, `value="30" selected`, `>30 days</option>`, `value="90"`, `value="admin:public_key" checked`, `value="secrets"`} {
				if !strings.Contains(got.HTML, want) {
					t.Errorf("lost %s", want)
				}
			}
			captureprobes.AssertFixtureAbsent(t, "capture-fidelity/html", got.HTML)
			if !strings.Contains(got.HTML, p.Placeholder) {
				t.Error("missed value in text or attribute")
			}
			if hits := studio.Leaks("capture", got.HTML, []studio.Personal{p}); len(hits) > 0 {
				t.Errorf("writer refused scrubbed page: %v", hits)
			}
		})
	}
	got, _ := pageResult(t, runPage(t, w, "capture", map[string]any{"collect": studio.SiteRules("github.com")}))
	html, _ := json.Marshal(got.HTML)
	state := webkit.EvalPage(w, `const page = new DOMParser().parseFromString(`+string(html)+`, 'text/html');
		const select = page.querySelector('#token-expiration label').control;
		return JSON.stringify([page.querySelector('[id^="access-token-"] h3 a').textContent, select.id, select.value,
			[...select.options].map(o=>o.label), page.getElementById('scope_admin:public_key').checked, page.getElementById('scope_secrets').checked])`)
	if state != `["label-placeholder","token_expiration","30",["30 days","90 days"],true,false]` {
		t.Fatalf("saved guide controls: %s", state)
	}
}

func TestTheGitHubRulesCollectOnTheTokenList(t *testing.T) {
	w := pageWindow(t, "/cases/tokens")
	rules := append(studio.SiteRules("github.com"), &guide.Collect{Kind: "name", Control: &guide.Matcher{CSS: "#host-label"}})
	webkit.EvalPage(w, `document.body.insertAdjacentHTML("beforeend","<p id='host-label'>Guide</p>");return 1`)
	got, _ := pageResult(t, runPage(t, w, "capture", map[string]any{"collect": rules, "next": map[string]int{"login": 3}}))
	values := map[string]string{}
	captureprobes.AssertFixtureAbsent(t, "tokens/html", got.HTML)
	for _, p := range got.Collected {
		values[p.Value] = p.Placeholder
		if strings.Contains(got.HTML, p.Value) || !strings.Contains(got.HTML, p.Placeholder) {
			t.Errorf("capture did not replace %s", p.Kind)
		}
	}
	for _, value := range []string{"example-user", "1234567", "7654321", "7654322", "laptop-token-of-ada", "desk-token-of-ada"} {
		if values[value] == "" {
			t.Errorf("missing fixture value %s", value)
		}
	}
	if values["example-user"] != "login-placeholder-3" || values["Guide"] != "" || got.Address != "https://guide.test/cases/tokens" {
		t.Errorf("host or numbering: %v %s", values, got.Address)
	}
}

func TestThePageScrubsWebKitEscapesAndShortSessionIDsBeforeReturning(t *testing.T) {
	w := pageWindow(t, "/cases/scrub")
	webkit.EvalPage(w, `const a=document.createElement('a');a.textContent="O'Brien & Sons";
		a.title="O'Brien & Sons";a.href="/settings?session_id=7654321";
		const url=new URL(a.href); url.searchParams.set("org",a.title); a.href=url.href;
		a.dataset.props='{"org":"R\\u0026D","session_id":"6543210","visitor_id":5432109}';document.body.append(a);return 1`)
	got, wire := pageResult(t, runPage(t, w, "capture", map[string]any{"personal": []studio.Personal{{Kind: "org", Value: "O'Brien & Sons", Placeholder: "org-placeholder"}, {Kind: "org", Value: "R&D", Placeholder: "org-placeholder-2"}}}))
	captureprobes.AssertFixtureAbsent(t, "scrub/escaped-wire", wire)
	if !strings.Contains(got.HTML, "org-placeholder") {
		t.Fatal("a known organization or a short session ID crossed the page boundary")
	}
}

func pickElement(t *testing.T, w *webkit.GuideWindow, selector string, args map[string]any) pageReply {
	t.Helper()
	ch := runPage(t, w, "pick", args)
	// Run is dispatched to the main queue before the following page evaluation.
	webkit.EvalPage(w, fmt.Sprintf(`const el=document.querySelector(%q);
		for(const type of ["pointerdown","mousedown","click"]) el.dispatchEvent(new MouseEvent(type,{bubbles:true,cancelable:true}));return 1`, selector))
	got, _ := pageResult(t, ch)
	return got
}

func TestAMarkKeepsTheClickFromThePage(t *testing.T) {
	for _, tc := range []struct{ path, el string }{{"/cases/shared", "button"}, {"/cases/tokens", "a.btn"}, {"/cases/tokens", "button[type=submit]"}} {
		t.Run(tc.path+tc.el, func(t *testing.T) {
			w := pageWindow(t, tc.path)
			webkit.EvalPage(w, `window.clicks ??= [];window.submissions=0;addEventListener("click",()=>clicks.push("click"),true);addEventListener("submit",e=>{submissions++;e.preventDefault()});return 1`)
			got := pickElement(t, w, tc.el, nil)
			if len(got.Sources) == 0 || webkit.EvalPage(w, `return [location.pathname,window.pageEvents??[],window.clicks,submissions].join("|")`) != tc.path+"|||0" {
				t.Error("pick did not consume the gesture")
			}
		})
	}
}

func TestAMarkOffersPartsAndAttributes(t *testing.T) {
	w := pageWindow(t, "/cases/tokens")
	p := pickElement(t, w, "#owner", nil)
	if len(p.Sources) == 0 || p.Sources[0].Value != "Signed in as example-user · example-user/dotfiles" {
		t.Fatalf("picked %v", p)
	}
	idx := slices.Index(p.Sources[0].Parts, "example-user")
	if idx < 0 {
		t.Fatal("no login part")
	}
	got, _ := pageResult(t, runPage(t, w, "take", map[string]any{"source": 0, "part": idx}))
	if got.Value != "example-user" {
		t.Errorf("take answered %q", got.Value)
	}
	args := map[string]any{"personal": []studio.Personal{{Kind: "login", Value: got.Value, Placeholder: "login-placeholder"}}}
	got, _ = pageResult(t, runPage(t, w, "capture", args))
	captureprobes.AssertFixtureAbsent(t, "tokens/picked-html", got.HTML)
	if !strings.Contains(got.HTML, "login-placeholder/dotfiles") {
		t.Fatal("capture lost the rest of the path or kept the login")
	}
	avatar := pickElement(t, w, "header img", args)
	if !slices.ContainsFunc(avatar.Sources, func(s source) bool { return s.From == "alt" && s.Value == "@login-placeholder" }) {
		t.Error("no scrubbed alt")
	}
	w = pageWindow(t, "/cases/scrub")
	for _, el := range []string{"#secret", "input[name=session_id]"} {
		if len(pickElement(t, w, el, nil).Sources) != 0 {
			t.Errorf("offered %s", el)
		}
	}
}

func TestThePageFindsNothingOfTheStudio(t *testing.T) {
	w := pageWindow(t, "/cases/tokens")
	got, _ := pageResult(t, runPage(t, w, "capture", nil))
	if got.HTML == "" {
		t.Fatal("no capture")
	}
	if len(pickElement(t, w, "#owner", nil).Sources) == 0 {
		t.Fatal("no mark")
	}
	inspectPage(t, w, []inspectProbe{{ID: "owner", Matcher: guide.Matcher{CSS: "#owner"}, Words: true}}, "owner")
	point := startPagePoint(t, w, "read")
	if got := webkit.EvalPage(w, `return [typeof guideStudioPage,typeof guideStudioListen,typeof window.webkit,typeof guideStudioState].join("|")`); got != "undefined|undefined|undefined|undefined" {
		t.Errorf("visible in the page: %s", got)
	}
	pageResult(t, runPage(t, w, "cancel", nil))
	if got, _ := pointPageResult(t, point); !got.Cancelled {
		t.Fatal("cancel left the point pending")
	}
}

func TestActivatingARetainedDocumentReleasesItsMark(t *testing.T) {
	w := pageWindow(t, "/cases/shared")
	revision := w.DocumentRevision()
	pick := runPage(t, w, "pick", map[string]any{"revision": fmt.Sprint(revision)})
	armed := make(chan string, 1)
	w.Run(`return String(!!globalThis.guideStudioState?.pick)`, nil, func(b []byte, _ bool) { armed <- string(b) })
	if <-armed != "true" {
		t.Fatal("mark did not arm")
	}
	webkit.EvalPage(w, `location.hash="same-document";return 1`)
	webkit.WaitFor(t, "reactivation of the same document", func() bool { r := w.DocumentRevision(); return r != 0 && r != revision })
	// No column, result waiter or collect call is needed to release the page.
	if got := webkit.EvalPage(w, `document.querySelector("button").click();return window.pageEvents.join(",")`); got != "click" {
		t.Fatalf("page received %q after reactivation", got)
	}
	select {
	case <-pick:
	case <-time.After(5 * time.Second):
		t.Fatal("old pick did not finish")
	}
}

func TestCollectWaitsForTheDocument(t *testing.T) {
	release := make(chan struct{})
	defer close(release)
	deliver := make(chan struct{})
	defer close(deliver)
	host := webkit.OpenStudioWithResponse(webkit.Studio{Page: "index.html", Files: fstest.MapFS{"index.html": {Data: []byte("<title>Left</title>")}}}, t, func(w http.ResponseWriter, r *http.Request) bool {
		if r.URL.Path != "/held" {
			return false
		}
		fmt.Fprint(w, "<!doctype html><title>Held</title><body><h1>First bytes</h1>")
		w.(http.Flusher).Flush()
		select {
		case <-release:
		case <-deliver:
		}
		fmt.Fprint(w, `<p id="late">Late fixture value</p></body>`)
		return true
	})
	g := webkit.StudioGuide{Guide: fixtureWindow(t, "form.json"), StartScripts: []string{studio.StartScript()}}
	g.Recipe.Open = "https://guide.test/held"
	w := host.Open(g, webkit.NewRecorder())
	t.Cleanup(w.Close)
	webkit.WaitFor(t, "committed partial response", func() bool {
		return w.DocumentRevision() != 0 && webkit.EvalPage(w, `return document.readyState+"|"+document.querySelector("h1")?.textContent`) == "loading|First bytes"
	})
	got := make(chan []byte, 1)
	w.Run("globalThis.collectEntered=true;\n"+studio.CallBody(), []byte(`{"call":"collect","origin":"https://guide.test","collect":[{"kind":"name","control":{"css":"#late"}}]}`), func(out []byte, ok bool) { got <- out })
	webkit.WaitFor(t, "collect started in the loading document", func() bool {
		ch := make(chan string, 1)
		w.Run("return String(globalThis.collectEntered)", nil, func(b []byte, _ bool) { ch <- string(b) })
		return <-ch == "true"
	})
	deliver <- struct{}{}
	out, _ := pageResult(t, got)
	if len(out.Collected) != 1 || out.Collected[0].Value != "Late fixture value" {
		t.Fatal("did not collect the late element")
	}
}

func TestActivationCollectsTheNewDocument(t *testing.T) {
	store := filepath.Join(t.TempDir(), "store")
	hostReady := make(chan *webkit.TestStudio, 1)
	opened := make(chan *webkit.GuideWindow, 1)
	controls, e := studio.NewControls(studioClone(t), store, false, time.After, studio.GuideOpener(func(g webkit.StudioGuide) *webkit.GuideWindow {
		// Inject the site's rules for the fixture host only.
		g.Recipe.Scrub = &guide.Scrub{Collect: studio.SiteRules("github.com")}
		w := (<-hostReady).Open(g, webkit.NewRecorder())
		opened <- w
		return w
	}))
	if e != nil {
		t.Fatal(e)
	}
	host := webkit.OpenStudioForTest(webkit.Studio{Page: "index.html", Files: fstest.MapFS{"index.html": {Data: []byte(`<title>Column</title><script>
	const send=async(action,body)=>JSON.parse(await webkit.messageHandlers.broker.postMessage(JSON.stringify({action,body})));
	window.guidePanel={async navigated(){
		const answer=await send('studio.page.collect');
		const found=answer.result?.values.map(v=>v.value) ?? [];
		if (['example-user','1234567','7654321','7654322','laptop-token-of-ada','desk-token-of-ada'].every(v=>found.includes(v))) window.collected=true;
	}};
	</script>`)}}, Handle: app.NewRouter(controls.Actions).Handle}, t)
	hostReady <- host
	webkit.WaitFor(t, "fixture column", func() bool { return host.Left("return typeof send") == "function" })
	if got := host.Left(`return JSON.stringify(await send("studio.explore",{address:"https://guide.test/cases/scrub"}))`); !strings.Contains(got, `"site":"guide.test"`) {
		t.Fatal(got)
	}
	w := <-opened
	webkit.WaitFor(t, "scrub document", func() bool {
		return w.DocumentRevision() != 0 && webkit.EvalPage(w, "return document.readyState") == "complete"
	})
	b := host.Left(`return JSON.stringify(await send("studio.page.capture"))`)
	var saved struct {
		Result struct {
			Capture struct {
				File   string
				Report []struct {
					Kind  string
					Count int
				}
			}
		}
	}
	if json.Unmarshal([]byte(b), &saved) != nil || saved.Result.Capture.File != "001-cases-scrub.html" || len(saved.Result.Capture.Report) == 0 {
		t.Fatalf("capture %s", b)
	}
	dir := filepath.Join(store, "sites", "guide.test")
	var manifest struct {
		Captures []json.RawMessage `json:"captures"`
	}
	data, e := os.ReadFile(filepath.Join(dir, "captures.json"))
	if e != nil || json.Unmarshal(data, &manifest) != nil || len(manifest.Captures) != 1 {
		t.Fatal("missing capture in the site's manifest")
	}
	var entry struct{ Report json.RawMessage }
	if json.Unmarshal(manifest.Captures[0], &entry) != nil || !strings.Contains(string(entry.Report), `"TOKEN_PLACEHOLDER"`) {
		t.Fatal("the saved capture has no token replacement report")
	}
	html, e := os.ReadFile(filepath.Join(dir, saved.Result.Capture.File))
	captureprobes.AssertFixtureAbsent(t, "scrub/saved-html", string(html))
	if e != nil || !strings.Contains(string(html), "TOKEN_PLACEHOLDER") {
		t.Fatal("missing or unscrubbed capture")
	}
	webkit.EvalPage(w, `location.assign('/cases/tokens');return 1`)
	webkit.WaitFor(t, "the activation callback to collect from the committed token list", func() bool { return host.Left("return window.collected===true") == "1" })
	files, e := os.ReadDir(dir)
	manifestAfter, manifestErr := os.ReadFile(filepath.Join(dir, "captures.json"))
	htmlAfter, htmlErr := os.ReadFile(filepath.Join(dir, saved.Result.Capture.File))
	if e != nil || len(files) != 3 || files[2].Name() != "open" ||
		manifestErr != nil || string(manifestAfter) != string(data) || htmlErr != nil || string(htmlAfter) != string(html) {
		t.Fatal("collect changed the flow")
	}
	webkit.EvalPage(w, `location.assign('/cases/privacy');return 1`)
	webkit.WaitFor(t, "privacy fixture", func() bool { return webkit.EvalPage(w, "return document.title") == "Capture privacy fixtures" })
	webkit.EvalPage(w, `history.replaceState(null,'','/a%2Ffixturelogin/x?token=fixture-feed-value&tab=kept');return 1`)
	webkit.WaitFor(t, "capture address", func() bool { return w.DocumentRevision() != 0 && strings.Contains(w.Address(), "/a%2Ffixturelogin/") })
	reply := host.Left(`return JSON.stringify(await send("studio.page.capture"))`)
	if json.Unmarshal([]byte(reply), &saved) != nil || saved.Result.Capture.File != "002-a-login-placeholder-2-x.html" {
		t.Fatalf("privacy fixture capture: %s", reply)
	}
	for _, file := range []string{saved.Result.Capture.File, "captures.json"} {
		b, err := os.ReadFile(filepath.Join(dir, file))
		captureprobes.AssertFixtureAbsent(t, "privacy/saved-files", string(b))
		if err != nil {
			t.Fatalf("privacy capture not clean: %s", file)
		}
	}
	for _, tc := range []struct{ path, needle string }{
		{"/cases/code-review", `data-line="2000"`},
		{"/cases/code-review?view=readme", `data-line="2000"`},
		{"/cases/code-review?view=file", `data-line="2000"`},
		{"/cases/credential-contexts#id_token=fixture-address", "Continue"},
	} {
		webkit.EvalPage(w, fmt.Sprintf("location.assign(%q);return 1", tc.path))
		webkit.WaitFor(t, "committed fixture", func() bool {
			return w.DocumentRevision() != 0 && webkit.EvalPage(w, `return location.pathname+location.search+location.hash+'|'+document.readyState`) == tc.path+"|complete"
		})
		start := time.Now()
		reply := host.Left(`return JSON.stringify(await send("studio.page.capture"))`)
		elapsed := time.Since(start)
		var r struct {
			Result struct{ Capture struct{ File string } }
		}
		if json.Unmarshal([]byte(reply), &r) != nil || r.Result.Capture.File == "" {
			t.Errorf("capture %s in %s: %s", tc.path, elapsed, reply)
			continue
		}
		data, e := os.ReadFile(filepath.Join(dir, r.Result.Capture.File))
		captureprobes.AssertFixtureAbsent(t, "guide/saved-html", string(data))
		if e != nil || !strings.Contains(string(data), tc.needle) {
			t.Fatalf("incomplete or unsanitized %s", r.Result.Capture.File)
		}
		flow, e := os.ReadFile(filepath.Join(dir, "captures.json"))
		captureprobes.AssertFixtureAbsent(t, "guide/saved-manifest", string(flow))
		if e != nil || !strings.Contains(string(flow), r.Result.Capture.File) {
			t.Fatal("invalid capture manifest")
		}
		t.Logf("studio.page.capture %s: %d saved bytes, %s", tc.path, len(data), elapsed)
	}
}

func TestStartGuideKeepsTheOpenDocument(t *testing.T) {
	var window *webkit.GuideWindow
	controls, err := studio.NewControls(studioClone(t), filepath.Join(t.TempDir(), "store"), false, time.After, studio.GuideOpener(func(g webkit.StudioGuide) *webkit.GuideWindow {
		window = studioWindow(t, g, webkit.NewRecorder())
		return window
	}))
	if err != nil {
		t.Fatal(err)
	}
	router := app.NewRouter(controls.Actions)
	const address = "https://guide.test/cases/tokens"
	if got := string(router.Handle([]byte(`{"action":"studio.explore","body":{"address":"` + address + `"}}`))); !strings.Contains(got, `"site":"guide.test"`) {
		t.Fatal(got)
	}
	webkit.WaitFor(t, "cookie on explored document", func() bool {
		return window.Address() == address && webkit.EvalPage(window, `document.cookie="fixture=session; path=/"; return document.cookie`) == "fixture=session"
	})
	if got := string(router.Handle([]byte(`{"action":"studio.mark.start"}`))); got != `{"result":null}` {
		t.Fatal(got)
	}
	revision := window.DocumentRevision()
	if got := string(router.Handle([]byte(`{"action":"studio.draft.start","body":{"name":"sample-guide"}}`))); got != `{"result":null}` {
		t.Fatal(got)
	}
	webkit.WaitFor(t, "draft strip", func() bool {
		return webkit.EvalStrip(window, `return document.querySelector('h1').textContent+'|'+document.querySelector('#status').textContent`) == "sample-guide|This guide has no steps yet."
	})
	if got := webkit.EvalPage(window, `let clicked=false;document.body.addEventListener('click',()=>clicked=true,{once:true});document.body.click();return String(clicked)`); got != "true" {
		t.Fatal("an invisible mark consumed the first click after Start guide", got)
	}
	if window.Address() != address || window.DocumentRevision() != revision || webkit.EvalPage(window, `return document.cookie`) != "fixture=session" {
		t.Fatal("start replaced the explored document or session")
	}
}
