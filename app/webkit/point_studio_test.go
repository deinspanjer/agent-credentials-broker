//go:build studio

package webkit_test

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/deinspanjer/agent-credentials-broker/app/webkit"
	"github.com/deinspanjer/agent-credentials-broker/internal/guide"
	"github.com/deinspanjer/agent-credentials-broker/internal/studio"
	"github.com/deinspanjer/agent-credentials-broker/testdata/captureprobes"
)

type pointCandidate struct {
	Shape, Held string
	Matcher     *guide.Matcher
	Count       int
	Ambiguous   bool
	Target      bool
}

type pointPageReply struct {
	Page, Refused string
	Cancelled     bool
	Element       struct{ Kind, Role, Name string }
	Candidates    []pointCandidate
	Choices       []struct{ Candidates []pointCandidate }
	Blocked       *int
	Rescan        bool
}

var pointPersonal = []studio.Personal{{Kind: "login", Value: "example-user", Placeholder: "login-placeholder"}}

func startPagePoint(t *testing.T, w *webkit.GuideWindow, jobs ...string) <-chan []byte {
	t.Helper()
	return startPagePointWith(t, w, map[string]any{"jobs": jobs, "personal": pointPersonal})
}

func startPagePointWith(t *testing.T, w *webkit.GuideWindow, input map[string]any) <-chan []byte {
	t.Helper()
	input["revision"] = fmt.Sprint(w.DocumentRevision())
	input["selectionId"] = "test-selection"
	input["approved"] = scanPagePoint(t, w, input)
	reply := runPage(t, w, "point", input)
	armed := make(chan string, 1)
	w.Run(`return String(!!globalThis.guideStudioState?.pick)`, nil, func(data []byte, _ bool) { armed <- string(data) })
	if <-armed != "true" {
		t.Fatal("point did not enter pick mode")
	}
	return reply
}

func scanPagePoint(t *testing.T, w *webkit.GuideWindow, input map[string]any) []bool {
	t.Helper()
	scan, _ := pointPageResult(t, runPage(t, w, "point.scan", input))
	approved := make([]bool, len(scan.Choices))
	for i, choice := range scan.Choices {
		for _, candidate := range choice.Candidates {
			approved[i] = approved[i] || candidate.Target && candidate.Count == 1 && !candidate.Ambiguous
		}
	}
	return approved
}

func pointPageResult(t *testing.T, reply <-chan []byte) (pointPageReply, string) {
	t.Helper()
	select {
	case data := <-reply:
		var got pointPageReply
		if err := json.Unmarshal(data, &got); err != nil || got.Page != "ok" {
			t.Fatalf("point did not return a page result: %s (%v)", data, err)
		}
		return got, string(data)
	case <-time.After(10 * time.Second):
		t.Fatal("point did not finish")
		return pointPageReply{}, ""
	}
}

func pointAt(t *testing.T, w *webkit.GuideWindow, selector string, jobs ...string) (pointPageReply, string) {
	t.Helper()
	reply := startPagePoint(t, w, jobs...)
	if got := webkit.EvalPage(w, fmt.Sprintf(`
		const el = document.querySelector(%q);
		for (const type of ["pointerdown", "mousedown", "pointerup", "mouseup"])
			el.dispatchEvent(new MouseEvent(type, {bubbles:true, cancelable:true}));
		el.click(); return "clicked"`, selector)); got != "clicked" {
		t.Fatalf("could not click fixture element %q", selector)
	}
	got, wire := pointPageResult(t, reply)
	pageResult(t, runPage(t, w, "cancel", nil))
	return got, wire
}

func TestAMenuSelectsTheSameLocatorThroughoutItsZone(t *testing.T) {
	w := pageWindow(t, "/cases/selection")
	for _, selector := range []string{"#token-expiry button", "#token-expiry .inside", "#token-expiry", "#expiry-label", "#expiry-hint"} {
		t.Run(selector, func(t *testing.T) {
			got, _ := pointAt(t, w, selector, "choose")
			if len(got.Candidates) == 0 || got.Candidates[0].Matcher == nil ||
				got.Candidates[0].Matcher.CSS != "#token-expiry" || !got.Candidates[0].Target || got.Candidates[0].Count != 1 {
				t.Fatalf("selection did not locate the expiry menu by #token-expiry: %+v", got)
			}
		})
	}
}

func selectionOverlays(t *testing.T, w *webkit.GuideWindow) func(string) string {
	t.Helper()
	isolated := func(script string) string {
		t.Helper()
		answer := make(chan string, 1)
		w.Run(script, nil, func(data []byte, _ bool) { answer <- string(data) })
		return <-answer
	}
	isolated(`const attach = Element.prototype.attachShadow;
		globalThis.fixtureOverlays = new Map();
		Element.prototype.attachShadow = function(options) {
			const root = attach.call(this, options);
			if (this.hasAttribute('data-guide-studio')) fixtureOverlays.set(this, root);
			return root;
		};
		return true;`)
	return isolated
}

func TestSelectionKeepsASharedWrapperInactiveAndShowsOnlySafeWords(t *testing.T) {
	w := pageWindow(t, "/cases/selection")
	isolated := selectionOverlays(t, w)
	in := map[string]any{"jobs": []string{"choose"}, "personal": pointPersonal, "name": "example-user"}
	pending := startPagePointWith(t, w, in)
	if got := isolated(`return String([...fixtureOverlays.keys()].some(el => el.isConnected && el.dataset.guideStudio === 'selection-escape'));`); got != "true" {
		t.Fatal("starting selection did not display the Escape hint")
	}
	webkit.EvalPage(w, `const wrapper = document.querySelector('#settings');
		let clicks = 0;
		wrapper.addEventListener('click', () => { window.fixtureClicks = ++clicks; }); wrapper.click(); return 1`)
	if got, _ := pointPageResult(t, pending); got.Refused != "choose" || got.Blocked == nil || *got.Blocked != 0 {
		t.Fatalf("the shared wrapper reserved a menu: %+v", got)
	}
	pending = runPage(t, w, "point.next", map[string]any{"selectionId": "test-selection"})
	for _, target := range []string{"#token-expiry .inside", "#expiry-label", "#expiry-hint"} {
		webkit.EvalPage(w, fmt.Sprintf(`document.querySelector(%q).dispatchEvent(new MouseEvent('mousemove', {bubbles:true,cancelable:true})); return 1`, target))
		got := isolated(`const [host, root] = [...fixtureOverlays].filter(([el]) => el.isConnected && el.dataset.guideStudio === 'pick').at(-1) ?? [];
			if (!host) return "";
			const box = root.querySelector('div').getBoundingClientRect();
			const label = root.querySelector('span').getBoundingClientRect();
			const button = document.querySelector('#token-expiry button').getBoundingClientRect();
			if (label.left < button.right && label.right > button.left &&
				label.top < button.bottom && label.bottom > button.top) return "label covers control";
			return (Math.abs(box.left - button.left + 3) < 1 && Math.abs(box.width - button.width - 6) < 1 ? "control|" : "wrapper|") + root.textContent;`)
		captureprobes.AssertFixtureAbsent(t, "point/selection-overlay", got)
		if got != "control|Use this menu" {
			t.Fatalf("hovering %s painted %q", target, got)
		}
	}
	webkit.EvalPage(w, `document.querySelector('#expiry-hint').click(); return 1`)
	got, _ := pointPageResult(t, pending)
	if got.Refused != "" || got.Blocked != nil || len(got.Candidates) == 0 || got.Candidates[0].Matcher.CSS != "#token-expiry" {
		t.Fatalf("the click after a refusal did not select the highlighted control: %+v", got)
	}
	if clicks := webkit.EvalPage(w, `return String(window.fixtureClicks ?? 0)`); clicks != "0" {
		t.Fatalf("selection sent %s clicks to the provider", clicks)
	}
}

func TestSelectionLabelLeavesTheNeighboringMenuAndItsLabelsClear(t *testing.T) {
	w := pageWindow(t, "/cases/selection")
	isolated := selectionOverlays(t, w)
	pending := startPagePointWith(t, w, map[string]any{"jobs": []string{"choose"}, "name": "Expiration"})
	webkit.EvalPage(w, `const wrapper = document.querySelector('#token-expiry .inside');
		const rect = wrapper.getBoundingClientRect();
		wrapper.dispatchEvent(new MouseEvent('mousemove', {bubbles: true,
			clientX: rect.left + rect.width * .8, clientY: rect.top + rect.height / 2})); return 1`)
	got := isolated(`const entry = [...fixtureOverlays].find(([el]) => el.isConnected && el.dataset.guideStudio === 'pick');
		const label = entry?.[1].querySelector('span');
		if (!label || label.textContent !== 'Use this menu for Expiration' ||
			getComputedStyle(label).visibility !== 'visible') return 'no visible selection label';
		const rect = label.getBoundingClientRect();
		const obstacles = document.querySelectorAll('#token-expiry button, #token-owner button, #expiry-label, #expiry-hint, #owner-label');
		for (const obstacle of obstacles) {
			const other = obstacle.getBoundingClientRect();
			if (rect.left < other.right && rect.right > other.left && rect.top < other.bottom && rect.bottom > other.top) {
				const hint = document.querySelector('#expiry-hint').getBoundingClientRect();
				return JSON.stringify({obstacle: obstacle.id || obstacle.parentElement.parentElement.id, label: rect, covered: other, hint});
			}
		}
		return 'clear';`)
	pageResult(t, runPage(t, w, "cancel", nil))
	pointPageResult(t, pending)
	if got != "clear" {
		t.Fatalf("selection label did not get a clear position: %s", got)
	}
}

func TestSelectionUsesTheNearestTextButDoesNotUseHelpLinksAsFields(t *testing.T) {
	w := pageWindow(t, "/cases/selection")
	webkit.EvalPage(w, `document.querySelector('form label').insertAdjacentHTML('beforeend',' <a id="field-help" href="/settings">Help</a>');
		document.body.insertAdjacentHTML('beforeend','<div id="outer-text"><span id="inner-text">Token</span></div>');
		document.querySelector('form').insertAdjacentHTML('afterbegin','<h2>Token settings</h2>'); return 1`)
	got, _ := pointAt(t, w, "#inner-text", "read")
	if len(got.Candidates) == 0 || got.Candidates[0].Matcher == nil || got.Candidates[0].Matcher.CSS != "#inner-text" {
		t.Errorf("selecting nested text did not pick the closest usable element: %+v", got)
	}
	got, _ = pointAt(t, w, "#field-help", "text")
	if got.Refused != "text" || got.Blocked == nil || *got.Blocked != 0 {
		t.Errorf("selecting a help link picked the field: %+v", got)
	}
	got, _ = pointAt(t, w, "form h2", "marker")
	if len(got.Candidates) != 1 || got.Candidates[0].Matcher == nil || got.Candidates[0].Matcher.Text != "Token settings" {
		t.Errorf("selecting a heading picked its form: %+v", got)
	}
}

func TestSelectionDropsItsLabelWhenItLearnsAPersonalValue(t *testing.T) {
	w := pageWindow(t, "/cases/selection")
	webkit.EvalPage(w, `document.body.insertAdjacentHTML('beforeend','<p id="account-owner">Different name</p>'); return 1`)
	isolated := selectionOverlays(t, w)
	input := map[string]any{"jobs": []string{"choose"}, "name": "fixture-new-login",
		"collect": []guide.Collect{{Kind: "login", Control: &guide.Matcher{CSS: "#account-owner"}}}}
	pending := startPagePointWith(t, w, input)
	webkit.EvalPage(w, `const menu = document.querySelector('#token-expiry button');
		menu.dispatchEvent(new MouseEvent('mousemove', {bubbles:true})); return 1`)
	text := `return [...fixtureOverlays].filter(([el]) => el.isConnected && el.dataset.guideStudio === 'pick')
		.map(([, root]) => root.textContent).join('');`
	if got := isolated(text); got != "Use this menu for fixture-new-login" {
		t.Fatalf("the fixture never showed the formerly safe label: %q", got)
	}
	webkit.EvalPage(w, `document.querySelector('#account-owner').textContent = 'fixture-new-login';
		document.querySelector('#token-expiry button').click(); return 1`)
	if got, _ := pointPageResult(t, pending); got.Refused != "" || got.Blocked != nil {
		t.Fatalf("click did not refresh the personal values: %+v", got)
	}
	webkit.EvalPage(w, `document.querySelector('#token-expiry button')
		.dispatchEvent(new MouseEvent('mousemove', {bubbles:true})); return 1`)
	got := isolated(text)
	captureprobes.AssertFixtureAbsent(t, "point/late-selection-overlay", got)
	if got != "Use this menu" {
		t.Fatalf("late collection did not leave a fixed label: %q", got)
	}
}

func TestSelectionRescanHidesAnAccountNameBeforeAnotherClick(t *testing.T) {
	w := pageWindow(t, "/cases/selection")
	webkit.EvalPage(w, `document.body.insertAdjacentHTML('beforeend','<p id="account-owner">Different name</p>'); return 1`)
	isolated := selectionOverlays(t, w)
	input := map[string]any{"jobs": []string{"choose"}, "name": "fixture-new-login",
		"collect": []guide.Collect{{Kind: "login", Control: &guide.Matcher{CSS: "#account-owner"}}}}
	pending := startPagePointWith(t, w, input)
	webkit.EvalPage(w, `document.querySelector('#account-owner').textContent = 'fixture-new-login'; return 1`)
	if got, _ := pointPageResult(t, pending); !got.Rescan {
		t.Fatalf("page change did not request a rescan: %+v", got)
	}
	approval := scanPagePoint(t, w, input)
	pending = runPage(t, w, "point.next", map[string]any{"selectionId": "test-selection", "approved": approval, "name": input["name"]})
	webkit.EvalPage(w, `document.querySelector('#token-expiry button')
		.dispatchEvent(new MouseEvent('mousemove', {bubbles:true})); return 1`)
	label := isolated(`return [...fixtureOverlays].filter(([el]) => el.isConnected && el.dataset.guideStudio === 'pick')
		.map(([, root]) => root.textContent).join('');`)
	captureprobes.AssertFixtureAbsent(t, "point/rescan-selection-overlay", label)
	if label != "Use this menu" {
		t.Fatalf("rescan did not leave a fixed label: %q", label)
	}
	pageResult(t, runPage(t, w, "cancel", nil))
	pointPageResult(t, pending)
}

func TestSelectionDoesNotMarkAFieldCrowdedPage(t *testing.T) {
	w := pageWindow(t, "/cases/selection")
	webkit.EvalPage(w, `for(let i=0;i<12;i++){
		const field=document.createElement('input'); field.name='extra-'+i; document.body.append(field);
	} return 1`)
	reply := startPagePoint(t, w, "text")
	if got := webkit.EvalPage(w, `return String(document.querySelectorAll('[data-guide-studio="select"]').length)`); got != "0" {
		t.Fatalf("selection added %s marks to a crowded page", got)
	}
	webkit.EvalPage(w, `document.querySelector('[name=token_name]').dispatchEvent(new MouseEvent('mousemove',{bubbles:true})); return 1`)
	if got := webkit.EvalPage(w, `return String(!!document.querySelector('[data-guide-studio="pick"]'))`); got != "true" {
		t.Fatal("a usable field did not highlight on hover")
	}
	pageResult(t, runPage(t, w, "cancel", nil))
	if got, _ := pointPageResult(t, reply); !got.Cancelled {
		t.Fatal("selection did not cancel")
	}
}

func TestPageEscapeCancelsMarking(t *testing.T) {
	w := pageWindow(t, "/cases/selection")
	reply := runPage(t, w, "pick", map[string]any{"revision": fmt.Sprint(w.DocumentRevision())})
	webkit.WaitFor(t, "Escape hint for marking", func() bool {
		return webkit.EvalPage(w, `return String(!!document.querySelector('[data-guide-studio="selection-escape"]'))`) == "true"
	})
	webkit.EvalPage(w, `window.dispatchEvent(new KeyboardEvent("keydown", {key:"Escape", cancelable:true})); return 1`)
	if got, _ := pointPageResult(t, reply); !got.Cancelled {
		t.Fatalf("marking did not cancel: %+v", got)
	}
	if got := webkit.EvalPage(w, `return String(!!document.querySelector('[data-guide-studio="selection-escape"]'))`); got != "false" {
		t.Fatal("Escape left the hint behind")
	}
}

func TestAPointKeepsTheClickFromThePage(t *testing.T) {
	w := pageWindow(t, "/cases/point")
	for _, selector := range []string{"#profile", "button[type=submit]"} {
		reply := startPagePoint(t, w, "next")
		hit := webkit.EvalPage(w, fmt.Sprintf(`
			const expected = document.querySelector(%q);
			const rect = expected.getBoundingClientRect();
			const clientX = rect.left + rect.width/2, clientY = rect.top + rect.height/2;
			const el = document.elementFromPoint(clientX, clientY);
			for (const type of ["pointerdown", "mousedown", "pointerup", "mouseup", "click"])
				el.dispatchEvent(new MouseEvent(type, {bubbles:true, cancelable:true, clientX, clientY}));
			return el.getAttribute('data-guide-studio')`, selector))
		if hit != "pick-shield" {
			t.Fatalf("the gesture hit %q instead of the pick shield", hit)
		}
		if got, _ := pointPageResult(t, reply); got.Refused != "" || len(got.Candidates) == 0 {
			t.Fatalf("point at %s: %+v", selector, got)
		}
		if got := webkit.EvalPage(w, `return [location.pathname, window.clicks, window.submits].join("|")`); got != "/cases/point||" {
			t.Fatalf("pick gesture reached the page: %q", got)
		}
	}
	reply := startPagePoint(t, w, "next")
	webkit.EvalPage(w, `window.dispatchEvent(new KeyboardEvent("keydown", {key:"Escape", cancelable:true})); return 1`)
	if got, _ := pointPageResult(t, reply); !got.Cancelled {
		t.Fatalf("Escape answered %+v", got)
	}
	if got := webkit.EvalPage(w, `document.querySelector("[type=submit]").click(); return [clicks,submits].join("|")`); got != "Save|/settings/tokens" {
		t.Fatalf("gesture after Escape: %q", got)
	}
}

func TestAPointKeepsClicksOutOfEmbeddedFrames(t *testing.T) {
	w := pageWindow(t, "/cases/point")
	webkit.EvalPage(w, `const frame = document.createElement("iframe");
		frame.srcdoc = "<button>Submit in frame</button>";
		frame.style.cssText = "width:200px;height:60px;pointer-events:auto !important";
		const component = document.createElement('div');
		component.id = "closed-component";
		component.attachShadow({mode:"closed"}).append(frame.cloneNode());
		document.body.prepend(frame, component); return 1`)
	const hit = `return ['iframe','#closed-component'].map(selector => {
		const el = document.querySelector(selector);
		const r = el.getBoundingClientRect();
		const hit = document.elementFromPoint(r.left+20, r.top+20);
		return hit?.getAttribute('data-guide-studio') || String(hit === el);
	}).join('|');`
	webkit.WaitFor(t, "both embedded fixtures to be hit-testable", func() bool {
		return webkit.EvalPage(w, hit) == "true|true"
	})
	pending := startPagePoint(t, w, "next")
	if got := webkit.EvalPage(w, hit); got != "pick-shield|pick-shield" {
		t.Fatalf("an embedded frame remained hit-testable during pointing: %q", got)
	}
	pageResult(t, runPage(t, w, "cancel", nil))
	if got, _ := pointPageResult(t, pending); !got.Cancelled {
		t.Fatal("the point did not cancel")
	}
	if got := webkit.EvalPage(w, hit); got != "true|true" {
		t.Fatalf("cancel left the embedded frame shielded: %q", got)
	}
}

func TestAPointKeepsClicksOutOfAnEmbeddedFrameInsideAModal(t *testing.T) {
	w := pageWindow(t, "/cases/point")
	webkit.EvalPage(w, `document.body.insertAdjacentHTML('beforeend','<dialog><iframe srcdoc="<button>Submit in frame</button>"></iframe></dialog>'); return 1`)
	const hit = `const frame = document.querySelector('dialog iframe');
		const r = frame.getBoundingClientRect();
		const el = document.elementFromPoint(r.left + 20, r.top + 20);
		return el?.getAttribute('data-guide-studio') || String(el === frame);`
	// Cover a dialog shown after the studio arms, and an already open one.
	pending := startPagePoint(t, w, "next")
	webkit.EvalPage(w, `document.querySelector('dialog').showModal(); return 1`)
	webkit.WaitFor(t, "the point to shield the newly opened dialog", func() bool {
		return webkit.EvalPage(w, hit) == "pick-shield"
	})
	pageResult(t, runPage(t, w, "cancel", nil))
	pointPageResult(t, pending)
	if got := webkit.EvalPage(w, hit); got != "true" {
		t.Fatalf("the frame did not regain the dialog's input surface: %q", got)
	}
	pending = startPagePoint(t, w, "next")
	if got := webkit.EvalPage(w, hit); got != "pick-shield" {
		t.Fatalf("an already shown dialog's frame was not shielded: %q", got)
	}
	pageResult(t, runPage(t, w, "cancel", nil))
	pointPageResult(t, pending)
}
func TestAPointTakesTheContainer(t *testing.T) {
	w := pageWindow(t, "/cases/menus")
	for _, tc := range []struct{ selector, job string }{
		{"#expiry-button", "choose"}, {"#expiry-button", "dateOption"}, {"#custom-date", "dateOption"},
	} {
		got, _ := pointAt(t, w, tc.selector, tc.job)
		want := []pointCandidate{matchedPoint("id", &guide.Matcher{CSS: "#token-expiration"})}
		if tc.job == "choose" {
			want = append([]pointCandidate{matchedPoint("id", &guide.Matcher{CSS: "#expiry-button"})}, want...)
		}
		if !reflect.DeepEqual(got.Candidates, want) {
			t.Errorf("%s on %s: got %+v, want %+v", tc.job, tc.selector, got, want)
		}
	}
}

func TestAPointRefusesWhatTheGuideCannotUse(t *testing.T) {
	w := pageWindow(t, "/cases/point")
	for _, tc := range []struct {
		selector string
		jobs     []string
	}{
		{"h1", []string{"text"}},
		{"[role=checkbox]", []string{"check"}},
		{"[name=enabled]", []string{"choose"}},
		{"h1", []string{"set"}},
		{"[name=ends_on]", []string{"dateOption"}},
		{"h1", []string{"text", "marker"}},
	} {
		if got, _ := pointAt(t, w, tc.selector, tc.jobs...); got.Refused != tc.jobs[0] || len(got.Candidates) != 0 {
			t.Errorf("%s %v: %+v", tc.selector, tc.jobs, got)
		}
	}
}

func matchedPoint(shape string, m *guide.Matcher) pointCandidate {
	return pointCandidate{Shape: shape, Matcher: m, Count: 1, Target: true}
}

func TestPointCandidatesForAMarker(t *testing.T) {
	form := &guide.Matcher{CSS: `form[action="/settings/tokens"]`}
	for _, tc := range []struct {
		path, selector string
		jobs           []string
		want           []pointCandidate
	}{
		{"/tokens/new", "#name", []string{"marker"}, []pointCandidate{
			matchedPoint("form", form),
		}},
		{"/cases/point", "[name=note]", []string{"marker"}, []pointCandidate{
			matchedPoint("form", &guide.Matcher{CSS: `form[action^="/settings/tokens/"]`}),
		}},
		{"/cases/point", "h1", []string{"marker"}, []pointCandidate{
			matchedPoint("text", &guide.Matcher{Role: "heading", Text: "Test controls"}),
		}},
		{"/cases/point", "time", []string{"marker"}, []pointCandidate{
			matchedPoint("testId", &guide.Matcher{CSS: `[data-testid="expires"]`}),
		}},
		{"/tokens/new", "#name", []string{"text", "marker"}, []pointCandidate{
			matchedPoint("formField", &guide.Matcher{Named: "token_name", Within: form}),
			matchedPoint("field", &guide.Matcher{Named: "token_name"}),
			matchedPoint("id", &guide.Matcher{CSS: "#name"}),
			matchedPoint("label", &guide.Matcher{Label: "Token name"}),
		}},
	} {
		t.Run(tc.path+"/"+tc.selector+"/"+strings.Join(tc.jobs, ","), func(t *testing.T) {
			got, wire := pointAt(t, pageWindow(t, tc.path), tc.selector, tc.jobs...)
			if !reflect.DeepEqual(got.Candidates, tc.want) {
				want, _ := json.Marshal(tc.want)
				t.Errorf("point returned %s; want candidates %s", wire, want)
			}
		})
	}
}

func TestAMarkerCanUseTheClickedElementsTestID(t *testing.T) {
	w := pageWindow(t, "/cases/point")
	webkit.EvalPage(w, `document.body.insertAdjacentHTML('beforeend',
		'<button><span data-testid="target">Marker</span></button>'); return 1`)
	got, _ := pointAt(t, w, "[data-testid=target]", "marker")
	want := []pointCandidate{matchedPoint("testId", &guide.Matcher{CSS: `[data-testid="target"]`})}
	if !reflect.DeepEqual(got.Candidates, want) {
		t.Fatalf("marker pick retargeted the surrounding button: %+v", got)
	}
}

func TestAMarkerThatIsAFieldRefusesADisabledInput(t *testing.T) {
	w := pageWindow(t, "/cases/point")
	webkit.EvalPage(w, `document.querySelector('[name=description]').disabled = true; return 1`)
	pending := startPagePoint(t, w, "text", "marker")
	webkit.EvalPage(w, `const field = document.querySelector('[name=description]');
		const rect = field.getBoundingClientRect();
		const clientX = rect.left + rect.width/2, clientY = rect.top + rect.height/2;
		document.elementFromPoint(clientX, clientY).dispatchEvent(new MouseEvent("click",
			{bubbles:true, cancelable:true, clientX, clientY})); return 1`)
	got, _ := pointPageResult(t, pending)
	if got.Refused != "text" || len(got.Candidates) != 0 {
		t.Fatalf("a disabled input was accepted as a fill target: %+v", got)
	}
}

func TestAMarkerThatIsADateRefusesAReadOnlyField(t *testing.T) {
	w := pageWindow(t, "/cases/point")
	webkit.EvalPage(w, `const field = document.querySelector('[name=ends_on]');
		field.readOnly = true;
		const box = document.createElement('section');
		box.setAttribute('data-testid', 'date-wrapper');
		field.parentElement.before(box);
		box.append(field.parentElement); return 1`)
	for _, selector := range []string{"[name=ends_on]", "[data-testid=date-wrapper]"} {
		got, _ := pointAt(t, w, selector, "date", "marker")
		if got.Refused != "date" || len(got.Candidates) != 0 {
			t.Errorf("%s accepted an unfillable date: %+v", selector, got)
		}
	}
}

func TestPointCandidatesFollowD17(t *testing.T) {
	form := &guide.Matcher{CSS: `form[action="/settings/tokens"]`}
	css := func(s string) *guide.Matcher { return &guide.Matcher{CSS: s} }
	label := func(s string) *guide.Matcher { return &guide.Matcher{Label: s} }
	radio := `input[name="repositories"][value="all"]`
	for _, tc := range []struct {
		path, selector, job string
		want                []pointCandidate
	}{
		{"/tokens/new", "#name", "text", []pointCandidate{
			matchedPoint("formField", &guide.Matcher{Named: "token_name", Within: form}),
			matchedPoint("field", &guide.Matcher{Named: "token_name"}),
			matchedPoint("id", css("#name")), matchedPoint("label", label("Token name")),
		}},
		{"/tokens/new", "[value=all]", "check", []pointCandidate{
			matchedPoint("formNameValue", &guide.Matcher{CSS: radio, Within: form}),
			matchedPoint("nameValue", css(radio)), matchedPoint("label", label("All repositories")),
		}},
		{"/tokens/new", "[value=all]", "choose", []pointCandidate{
			matchedPoint("text", &guide.Matcher{Role: "group", Text: "Repository access"}),
		}},
		{"/tokens/new", "#expiry", "choose", []pointCandidate{
			matchedPoint("formField", &guide.Matcher{Named: "expires_in", Within: form}),
			matchedPoint("field", &guide.Matcher{Named: "expires_in"}),
			matchedPoint("id", css("#expiry")), matchedPoint("label", label("Expiration")),
		}},
		{"/cases/point", "[type=submit]", "next", []pointCandidate{
			matchedPoint("submit", &guide.Matcher{CSS: `[type="submit"]`, Within: form}),
			matchedPoint("text", &guide.Matcher{Role: "button", Text: "Save"}),
		}},
		{"/cases/point", "#profile", "next", []pointCandidate{
			{Shape: "link", Held: "value"}, matchedPoint("id", css("#profile")), {Shape: "text", Held: "value"},
		}},
		{"/cases/point", "[name=note]", "text", []pointCandidate{
			matchedPoint("formField", &guide.Matcher{Named: "note", Within: css(`form[action^="/settings/tokens/"]`)}),
			matchedPoint("field", &guide.Matcher{Named: "note"}), matchedPoint("label", label("Note")),
		}},
		{"/cases/point", "[aria-haspopup]", "choose", []pointCandidate{
			matchedPoint("testId", css(`[data-testid="expiry"]`)),
		}},
		{"/cases/point", "time", "read", []pointCandidate{
			matchedPoint("testId", css(`[data-testid="expires"]`)),
		}},
		{"/cases/point", "[aria-label='']", "next", []pointCandidate{}},
		{"/cases/point", "[aria-label=''] ~ button:not([aria-label])", "next", []pointCandidate{
			{Shape: "text", Matcher: &guide.Matcher{Role: "button", Text: "More"}, Count: 2},
		}},
	} {
		t.Run(tc.path+"/"+tc.selector+"/"+tc.job, func(t *testing.T) {
			got, _ := pointAt(t, pageWindow(t, tc.path), tc.selector, tc.job)
			if !reflect.DeepEqual(got.Candidates, tc.want) {
				actual, _ := json.Marshal(got.Candidates)
				want, _ := json.Marshal(tc.want)
				t.Errorf("candidates:\n got %s\nwant %s", actual, want)
			}
		})
	}
}

func TestPointKeepsValuesInThePage(t *testing.T) {
	w := pageWindow(t, "/cases/point")
	got, wire := pointAt(t, w, "#profile", "next")
	captureprobes.AssertFixtureAbsent(t, "point/link-wire", wire)
	if len(got.Candidates) != 3 || got.Candidates[0].Held != "value" || got.Candidates[2].Held != "value" {
		t.Fatalf("link and text candidates: %+v", got)
	}
	webkit.EvalPage(w, `document.querySelector("[name=description]").value = "fixture-private-form-value"; return 1`)
	_, wire = pointAt(t, w, "[name=description]", "text")
	captureprobes.AssertFixtureAbsent(t, "point/field-wire", wire)

	w = pageWindow(t, "/cases/tokens")
	got, wire = pointAt(t, w, "textarea", "text")
	captureprobes.AssertFixtureAbsent(t, "point/form-wire", wire)
	if len(got.Candidates) < 2 || got.Candidates[0].Matcher.Within.CSS != `form[action^="/settings/personal-access-tokens/"]` ||
		!got.Candidates[0].Ambiguous || !got.Candidates[0].Target {
		t.Fatalf("edit form's candidate: %+v", got)
	}

	w = pageWindow(t, "/tokens/created")
	got, wire = pointAt(t, w, "#token", "token")
	captureprobes.AssertFixtureAbsent(t, "inspect/token-wire", wire)
	if got.Element.Name != "" {
		t.Fatal("point reported a token field's name")
	}
	for _, c := range got.Candidates {
		if c.Shape == "text" || c.Shape == "label" {
			t.Fatal("point used a token field's words")
		}
	}
}

func TestPointDistinguishesAHeldFormScopeFromTheBareControl(t *testing.T) {
	w := pageWindow(t, "/tokens/new")
	webkit.EvalPage(w, `document.querySelector('form').setAttribute('action', '/example-user/access'); return 1`)
	for _, tc := range []struct{ selector, job, scoped, bare string }{
		{"#name", "text", "formField", "field"},
		{"[value=all]", "check", "formNameValue", "nameValue"},
	} {
		got, _ := pointAt(t, w, tc.selector, tc.job)
		if len(got.Candidates) < 2 || got.Candidates[0] != (pointCandidate{Shape: tc.scoped, Held: "value"}) ||
			got.Candidates[1].Shape != tc.bare || got.Candidates[1].Count != 1 || !got.Candidates[1].Target {
			t.Fatalf("could not distinguish the held form scope from the usable %s: %+v", tc.bare, got.Candidates)
		}
	}
}

func TestPointKeepsACompositeSessionValueInThePage(t *testing.T) {
	w := pageWindow(t, "/cases/point")
	webkit.EvalPage(w, `document.body.insertAdjacentHTML('beforeend',
		'<button id="profile-example-user" aria-label="Account_example-user"></button>'); return 1`)
	got, wire := pointAt(t, w, "#profile-example-user", "next")
	captureprobes.AssertFixtureAbsent(t, "point/composite-wire", wire)
	if len(got.Candidates) != 2 || got.Candidates[0].Held != "value" || got.Candidates[1].Held != "value" {
		t.Fatalf("composite ID and text were not held: %+v", got.Candidates)
	}
	webkit.EvalPage(w, `document.querySelector('#profile-example-user').textContent = "Account_fixture-marked-login";
		document.querySelector('#profile-example-user').removeAttribute("aria-label"); return 1`)
	_, wire = inspectPage(t, w, []inspectProbe{{ID: "account",
		Matcher: guide.Matcher{CSS: "#profile-example-user"}, Words: true}})
	captureprobes.AssertFixtureAbsent(t, "point/inspect-composite-wire", wire)
}

func TestPointHonorsAnIgnoredValueAndScrubsANewOne(t *testing.T) {
	w := pageWindow(t, "/cases/point")
	webkit.EvalPage(w, `document.body.insertAdjacentHTML('beforeend',
		'<p class="point-owner">Save</p><p class="point-owner">fixture-new-login</p><button>fixture-new-login</button>'); return 1`)
	digest := sha256.Sum256([]byte("save"))
	reply := startPagePointWith(t, w, map[string]any{"jobs": []string{"next"}, "ignored": []string{fmt.Sprintf("%x", digest)},
		"collect": []guide.Collect{{Kind: "login", Control: &guide.Matcher{CSS: ".point-owner"}}}})
	webkit.EvalPage(w, `document.querySelector("[type=submit]").click(); return 1`)
	got, _ := pointPageResult(t, reply)
	if len(got.Candidates) != 2 || got.Candidates[1].Matcher == nil || got.Candidates[1].Matcher.Text != "Save" {
		t.Fatalf("ignored text was withheld: %+v", got)
	}
	reply = startPagePointWith(t, w, map[string]any{"jobs": []string{"next"},
		"collect": []guide.Collect{{Kind: "login", Control: &guide.Matcher{CSS: ".point-owner"}}}})
	webkit.EvalPage(w, `document.querySelector("body > button:last-child").click(); return 1`)
	got, wire := pointPageResult(t, reply)
	captureprobes.AssertFixtureAbsent(t, "point/new-value-wire", wire)
	if len(got.Candidates) != 1 || got.Candidates[0].Held != "value" {
		t.Fatalf("a newly rendered scrub value was not held: %+v", got)
	}
}

func TestPointCanLocateANamedRadioGroupWithoutAnID(t *testing.T) {
	w := pageWindow(t, "/tokens/new")
	webkit.EvalPage(w, `document.querySelector('fieldset').setAttribute('role', 'radiogroup'); return 1`)
	got, _ := pointAt(t, w, "[value=all]", "choose")
	want := []pointCandidate{matchedPoint("text", &guide.Matcher{Role: "radiogroup", Text: "Repository access"})}
	if !reflect.DeepEqual(got.Candidates, want) {
		t.Fatalf("choice group candidates: %+v", got)
	}
}

func TestAPointedPartWorksInTheGuide(t *testing.T) {
	now := time.Now()
	date := now.AddDate(0, 0, 90).Format(time.DateOnly)
	for _, tc := range []struct {
		path, selector, job string
		fill                guide.Fill
		read                guide.Reading
		done                guide.Condition
		check, want         string
	}{
		{"/tokens/new", "#name", "text", guide.Fill{Set: guide.SetText, App: "tokenName"}, guide.Reading{Kind: guide.ReadMatch, App: "tokenName"},
			guide.Condition{Op: guide.OpEquals}, `return document.querySelector("#name").value`, "guide-studio test 2026-12-01"},
		{"/tokens/new", "[value=all]", "check", guide.Fill{Set: guide.SetCheck}, guide.Reading{Kind: guide.ReadSet},
			guide.Condition{Op: guide.OpSet}, `return String(document.querySelector("[value=all]").checked)`, "true"},
		{"/tokens/new", "#expiry", "choose", guide.Fill{Set: guide.SetOption, Option: "7 days"}, guide.Reading{Kind: guide.ReadSelection, Options: map[string]string{"7": "7 days"}},
			guide.Condition{Op: guide.OpEquals, Value: "7"}, `return document.querySelector("#expiry").value`, "7"},
		{"/tokens/new", "[value=all]", "choose", guide.Fill{Set: guide.SetOption, Option: "All repositories"}, guide.Reading{Kind: guide.ReadSelection, Options: map[string]string{"all": "All repositories"}},
			guide.Condition{Op: guide.OpEquals, Value: "all"}, `return String(document.querySelector("[value=all]").checked)`, "true"},
		{"/cases/menus", "#expiry-button", "choose", guide.Fill{Set: guide.SetOption, Option: "Custom"}, guide.Reading{Kind: guide.ReadSelection, Options: map[string]string{"custom": "Custom"}},
			guide.Condition{Op: guide.OpEquals, Value: "custom"}, `return document.querySelector("#expiry-button .label").textContent`, "Custom"},
		{"/cases/menus", "#expiry-button", "dateOption", guide.Fill{Set: guide.SetDate, App: "expiryDate", Option: "Custom"}, guide.Reading{Kind: guide.ReadDate},
			guide.Condition{Op: guide.OpEquals, App: "expiryDate"}, `return document.querySelector("#custom-date").value`, date},
		{"/cases/point", "[name=ends_on]", "date", guide.Fill{Set: guide.SetDate, App: "expiryDate"}, guide.Reading{Kind: guide.ReadDate},
			guide.Condition{Op: guide.OpEquals, App: "expiryDate"}, `return document.querySelector("[name=ends_on]").value`, date},
	} {
		t.Run(tc.path+"/"+tc.selector+"/"+tc.job, func(t *testing.T) {
			pickWindow := pageWindow(t, tc.path)
			got, _ := pointAt(t, pickWindow, tc.selector, tc.job)
			var matcher *guide.Matcher
			for _, candidate := range got.Candidates {
				if candidate.Count == 1 && !candidate.Ambiguous && candidate.Target {
					matcher = candidate.Matcher
					break
				}
			}
			if matcher == nil {
				t.Fatal("the point did not find a candidate that matches the picked element")
			}
			pickWindow.Close()
			g := fixtureWindow(t, "form.json")
			g.Values.Today = now
			g.Recipe.Open, g.Recipe.Routes, g.Recipe.States = "https://guide.test"+tc.path, []string{tc.path}, nil
			tc.fill.Field, tc.fill.Reading, tc.fill.Label, tc.fill.Control = "part", "part", "Part", matcher
			tc.read.Control, tc.done.Reading = matcher, "part"
			g.Recipe.Steps = []*guide.Step{{ID: "part", Label: "Fixture part", Recognize: &guide.Matcher{CSS: "h1"},
				Fill: []*guide.Fill{&tc.fill}, Read: map[string]*guide.Reading{"part": &tc.read},
				Done: []*guide.Condition{&tc.done}, ByHand: "Set the fixture part."}}
			fresh := studioWindow(t, webkit.StudioGuide{Guide: g}, webkit.NewRecorder())
			waitForStrip(t, fresh, "1. Fixture part|Fill this step")
			webkit.PressStripForTest(fresh)
			webkit.WaitFor(t, "the guide to fill the new matcher on a fresh page", func() bool {
				return webkit.EvalPage(fresh, tc.check) == tc.want
			})
		})
	}
}
