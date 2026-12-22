package studio

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/deinspanjer/agent-credentials-broker/app"
	"github.com/deinspanjer/agent-credentials-broker/internal/guide"
)

const (
	errPageChanged = app.Error("The page changed. Try again.")
	errOffSite     = app.Error("This page is not on the open site. Capture a page of the site.")
	errValue       = app.Error("Choose a personal value of at least two characters that is not a token or a placeholder.")
	errHostLabel   = app.Error("The studio cannot scrub a part of the site's address.")
	errDuplicate   = app.Error("The session already has this value.")
)

type pageRequest struct {
	Call     string           `json:"call"`
	Origin   string           `json:"origin"`
	Personal []Personal       `json:"personal,omitempty"`
	Next     map[string]int   `json:"next,omitempty"`
	Ignored  []string         `json:"ignored,omitempty"`
	Collect  []*guide.Collect `json:"collect,omitempty"`
	Source   *int             `json:"source,omitempty"`
	Part     *int             `json:"part,omitempty"`
	Revision string           `json:"revision,omitempty"`
}

type pageTools struct {
	// Serializes collect, capture and take, including the page's choice of
	// placeholders. A pick releases it immediately after dispatch to WebKit.
	mu      sync.Mutex
	values  []Personal
	next    map[string]int
	ignored []string
	pick    *pendingPick
}

func hostLabel(site, value string) bool {
	host, _, _ := strings.Cut(site, ":")
	return slices.Contains(strings.Split(host, "."), strings.ToLower(value))
}

type valueView struct {
	Personal
	NotUsed bool `json:"notUsed,omitempty"`
}
type valuesReply struct {
	Values []valueView `json:"values"`
}

func (t *pageTools) list(site string) valuesReply {
	v := valuesReply{Values: make([]valueView, 0, len(t.values))}
	for _, p := range t.values {
		v.Values = append(v.Values, valueView{p, hostLabel(site, p.Value)})
	}
	return v
}

func (s library) describe(raw json.RawMessage) (any, error) {
	v, err := s.windows.describe(raw)
	if err != nil || v == nil {
		return v, err
	}
	return s.describeWork(v.(workView))
}

func (s library) describeWork(view workView) (any, error) {
	f, err := readFlow(nil)
	if view.Site != "" {
		f, err = siteFlow(s.store, view.Site)
	}
	if err != nil {
		return nil, err
	}
	s.tools.mu.Lock()
	defer s.tools.mu.Unlock()
	view.namePage(view.Address, view.Site, s.tools)
	return struct {
		workView
		valuesReply
		flow
	}{view, s.tools.list(view.Site), f}, nil
}

func (s library) page() (*workWindow, error) {
	w, _ := s.windows.currentSite(false)
	if w == nil {
		return nil, errOffSite
	}
	<-w.ready
	site, err := addressSite(w.window.Address())
	if err != nil || site != w.view.Site || w.window.Closed() {
		return nil, errOffSite
	}
	if w.window.DocumentRevision() == 0 {
		return nil, errPageChanged
	}
	return w, nil
}

func (t *pageTools) request(w *workWindow, call string) pageRequest {
	site := w.view.Site
	in := pageRequest{Call: call, Origin: "https://" + site, Next: t.next, Ignored: t.ignored, Collect: SiteRules(site)}
	in.Personal = t.personal(site)
	if w.recipe.Scrub != nil {
		in.Collect = append(in.Collect, w.recipe.Scrub.Collect...)
	}
	return in
}

func (t *pageTools) personal(site string) []Personal {
	var values []Personal
	for _, p := range t.values {
		if !hostLabel(site, p.Value) {
			values = append(values, p)
		}
	}
	return values
}

func dispatch(w Window, in pageRequest, done func(pageAnswer)) {
	buf, _ := json.Marshal(in)
	w.Run(CallBody(), buf, func(data []byte, ok bool) {
		var reply pageAnswer
		if !ok || json.Unmarshal(data, &reply) != nil {
			reply = pageAnswer{}
		}
		done(reply)
	})
}

func pageCall(w Window, in pageRequest) (pageAnswer, error) {
	address, revision := w.Address(), w.DocumentRevision()
	current := func() bool {
		return !w.Closed() && w.Address() == address && w.DocumentRevision() == revision
	}
	if revision == 0 || !current() {
		return pageAnswer{}, errPageChanged
	}
	done := make(chan pageAnswer, 1)
	dispatch(w, in, func(p pageAnswer) { done <- p })
	tick := time.NewTicker(50 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case p := <-done:
			if current() && p.Page == "ok" {
				return p, nil
			}
			return pageAnswer{}, errPageChanged
		case <-tick.C:
			if !current() {
				return pageAnswer{}, errPageChanged
			}
		}
	}
}

var placeholderPattern = regexp.MustCompile(`(?i)[a-z]+-placeholder(?:-\d+)?|TOKEN_PLACEHOLDER|SCRUBBED|192\.0\.2\.1`)
var valueKind = regexp.MustCompile(`^[a-z]+$`)

func allowedValue(p Personal, site string, known []Personal) error {
	if !valueKind.MatchString(p.Kind) || utf8.RuneCountInString(p.Value) < 2 || placeholderPattern.MatchString(p.Value) {
		return errValue
	}
	for _, form := range tokenForms {
		if form.pattern.MatchString(p.Value) {
			return errValue
		}
	}
	if hostLabel(site, p.Value) {
		return errHostLabel
	}
	if slices.ContainsFunc(known, func(old Personal) bool { return strings.EqualFold(old.Value, p.Value) }) {
		return errDuplicate
	}
	return nil
}

func placeholder(kind string, next map[string]int) string {
	// The label may appear in a control name or a JSON key. Number by
	// the rendered stem so different credential-shaped kinds stay distinct.
	if sensitiveKey(kind + "-placeholder") {
		kind = "label"
	}
	n := max(1, next[kind])
	next[kind] = n + 1
	if n == 1 {
		return kind + "-placeholder"
	}
	return kind + "-placeholder-" + strconv.Itoa(n)
}

func ignoredDigest(value string) string {
	sum := sha256.Sum256([]byte(strings.ToLower(value)))
	return hex.EncodeToString(sum[:])
}

// Validate the entire batch on a copy before accepting any of it.
func (t *pageTools) merge(site string, found []Personal) error {
	if len(found) == 0 {
		return nil
	}
	values := slices.Clone(t.values)
	next := maps.Clone(t.next)
	for _, p := range found {
		if slices.Contains(t.ignored, ignoredDigest(p.Value)) {
			continue
		}
		if err := allowedValue(p, site, values); err != nil {
			if err == errDuplicate && slices.ContainsFunc(values, func(v Personal) bool {
				return strings.EqualFold(v.Value, p.Value) && v.Kind == p.Kind && v.Placeholder == p.Placeholder
			}) {
				continue
			}
			return errPageChanged
		}
		if p.Placeholder != placeholder(p.Kind, next) {
			return errPageChanged
		}
		p.Collected = true
		values = append(values, p)
	}
	t.values, t.next = values, next
	return nil
}

func (s library) collect(json.RawMessage) (any, error) {
	t := s.tools
	t.mu.Lock()
	defer t.mu.Unlock()
	w, err := s.page()
	if err != nil {
		site := ""
		if active, _ := s.windows.currentSite(false); active != nil {
			site = active.view.Site
		}
		return t.list(site), nil
	}
	p, err := pageCall(w.window, t.request(w, "collect"))
	if err == nil {
		if err := t.merge(w.view.Site, p.Collected); err != nil {
			return nil, err
		}
	}
	return t.list(w.view.Site), nil
}

func (s library) capturePage(json.RawMessage) (any, error) {
	t := s.tools
	t.mu.Lock()
	defer t.mu.Unlock()
	w, err := s.page()
	if err != nil {
		return nil, err
	}
	end, err := s.windows.beginWrite(w)
	if err != nil {
		return nil, err
	}
	defer end()
	p, err := pageCall(w.window, t.request(w, "capture"))
	if err != nil {
		return nil, err
	}
	if err := t.merge(w.view.Site, p.Collected); err != nil {
		return nil, err
	}
	c, findings, err := s.storeCapture(w.view.Site, p, t.personal(w.view.Site), func() (*lockedStore, error) {
		return s.windows.storeForWrite(w)
	})
	if err != nil {
		return nil, err
	}
	if len(findings) > 0 {
		return map[string]any{"findings": findings}, nil
	}
	return map[string]any{"capture": c}, nil
}

func (s library) forget(body json.RawMessage) (any, error) {
	var req struct{ Placeholder string }
	if json.Unmarshal(body, &req) != nil {
		return nil, errValue
	}
	t := s.tools
	t.mu.Lock()
	defer t.mu.Unlock()
	w, _ := s.windows.currentSite(false)
	if w == nil {
		return nil, errOffSite
	}
	for i, p := range t.values {
		if p.Placeholder != req.Placeholder {
			continue
		}
		if p.Collected {
			t.ignored = append(t.ignored, ignoredDigest(p.Value))
		}
		t.values = slices.Delete(t.values, i, i+1)
		return t.list(w.view.Site), nil
	}
	return nil, errValue
}

type pendingPick struct {
	work     *workWindow
	purpose  string
	address  string
	revision uint64
	done     chan struct{}
	once     sync.Once
	data     []byte
}

func newPick(w *workWindow, purpose string) *pendingPick {
	return &pendingPick{work: w, purpose: purpose, address: w.window.Address(), revision: w.window.DocumentRevision(), done: make(chan struct{})}
}

func (p *pendingPick) finish(data []byte, ok bool) {
	p.once.Do(func() {
		if ok {
			p.data = data
		}
		close(p.done)
	})
}

func (p *pendingPick) current() bool {
	w := p.work.window
	return p.revision != 0 && !w.Closed() && p.revision == w.DocumentRevision() && p.address == w.Address()
}

// A document can be replaced without WebKit answering its pending promise.
func (p *pendingPick) wait() {
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	for p.current() {
		select {
		case <-p.done:
			return
		case <-tick.C:
		}
	}
}

func (p *pendingPick) markAnswer() (pageAnswer, bool) {
	var answer pageAnswer
	err := json.Unmarshal(p.data, &answer)
	return answer, err == nil && answer.Page == "ok" && !answer.Cancelled
}

func (t *pageTools) clearPick() {
	if p := t.pick; p != nil {
		t.pick = nil
		p.finish(nil, false)
		if p.current() {
			dispatch(p.work.window, pageRequest{Call: "cancel", Origin: "https://" + p.work.view.Site}, func(pageAnswer) {})
		}
	}
}

func (s library) startMark(json.RawMessage) (any, error) {
	t := s.tools
	t.mu.Lock()
	defer t.mu.Unlock()
	t.clearPick()
	w, err := s.page()
	if err != nil {
		return nil, err
	}
	m := newPick(w, "mark")
	p, err := pageCall(w.window, t.request(w, "collect"))
	if err != nil {
		return nil, err
	}
	if err := t.merge(w.view.Site, p.Collected); err != nil {
		return nil, err
	}
	if !m.current() {
		return nil, errPageChanged
	}
	t.pick = m
	in := t.request(w, "pick")
	in.Revision = strconv.FormatUint(m.revision, 10)
	data, _ := json.Marshal(in)
	w.window.Run(CallBody(), data, m.finish)
	return nil, nil
}

func (s library) cancelMark(json.RawMessage) (any, error) {
	t := s.tools
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.pick != nil && t.pick.purpose == "mark" {
		t.clearPick()
	}
	return nil, nil
}

func (s library) markResult(json.RawMessage) (any, error) {
	t := s.tools
	t.mu.Lock()
	m := t.pick
	t.mu.Unlock()
	cancelled := map[string]any{"cancelled": true}
	if m == nil || m.purpose != "mark" {
		return cancelled, nil
	}
	m.wait()
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.pick == m {
		if m.current() {
			// Reading the answer requires the promise to have completed.
			select {
			case <-m.done:
				if answer, ok := m.markAnswer(); ok {
					return map[string]any{"sources": answer.Sources}, nil
				}
			default:
			}
		}
		t.clearPick()
	}
	return cancelled, nil
}

func (s library) takeMark(body json.RawMessage) (any, error) {
	var req struct {
		Source, Part *int
		Kind         string
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if dec.Decode(&req) != nil || req.Source == nil || *req.Source < 0 || req.Part != nil && *req.Part < 0 ||
		!slices.Contains([]string{"login", "name", "org", "id", "other"}, req.Kind) {
		return nil, errValue
	}
	t := s.tools
	t.mu.Lock()
	defer t.mu.Unlock()
	w, err := s.page()
	if err != nil {
		return nil, err
	}
	m := t.pick
	if m == nil || m.purpose != "mark" || m.work != w || !m.current() {
		return nil, errPageChanged
	}
	select {
	case <-m.done:
	default:
		return nil, errPageChanged
	}
	if _, ok := m.markAnswer(); !ok {
		return nil, errPageChanged
	}
	in := t.request(w, "take")
	in.Source, in.Part = req.Source, req.Part
	p, err := pageCall(w.window, in)
	if err != nil {
		return nil, err
	}
	if err := t.merge(w.view.Site, p.Collected); err != nil {
		return nil, err
	}
	v := Personal{Kind: req.Kind, Value: strings.TrimSpace(p.Value)}
	if err := allowedValue(v, w.view.Site, t.values); err != nil {
		return nil, err
	}
	v.Placeholder = placeholder(v.Kind, t.next)
	t.values = append(t.values, v)
	t.clearPick()
	return t.list(w.view.Site), nil
}
