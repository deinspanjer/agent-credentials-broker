//go:build studio

package studio

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"

	"github.com/deinspanjer/agent-credentials-broker/app"
	"github.com/deinspanjer/agent-credentials-broker/internal/guide"
)

const (
	errPointRecipeChanged = app.Error("The recipe changed. Select again.")
	errPointOffSite       = app.Error("This page is not on the guide's site. Go to a page of the site first.")
	errPointHasDraft      = app.Error("This guide has a draft. Go back to Home and open the draft to repair it.")
	errPointUnread        = app.Error("The studio could not read this element. Select again.")
	errPointPrivate       = app.Error("The new selector contains a personal value from this session. Select again.")
	errRepairSave         = app.Error("The studio could not change the recipe. Nothing was saved.")
	pointCountAdvice      = "If the page still has this button, select it on the page."
	markerName            = "the step"
	markerAdvice          = "If this is the right page, select the step's form or heading."
)

type pointKey struct {
	step    string
	locator probeKey
}

type pointHandles struct {
	generation uint64
	byPart     map[pointKey]string
}

var pointGeneration atomic.Uint64

func (h *pointHandles) handle(step string, locator *guide.Matcher) string {
	if h.byPart == nil {
		h.generation = pointGeneration.Add(1)
		h.byPart = make(map[pointKey]string)
	}
	key := pointKey{step, matcherKey(locator, false)}
	if handle := h.byPart[key]; handle != "" {
		return handle
	}
	handle := strconv.FormatUint(h.generation, 10) + "." + strconv.Itoa(len(h.byPart)+1)
	h.byPart[key] = handle
	return handle
}

type pointPart struct {
	step       string
	locator    *guide.Matcher
	jobs       []pointJob
	name       string
	chooseFill bool
}

func pointingPart(step *guide.Step, locator *guide.Matcher, values guide.Values) pointPart {
	part := pointPart{step: step.ID, locator: locator, name: "the step's check"}
	jobs := map[pointJob]bool{}
	for _, place := range locatorPlaces(step, locator, values) {
		if place.job == "" {
			continue
		}
		jobs[place.job] = true
		if place.job == pointMarker {
			continue
		}
		if place.path[0] == "fill" {
			part.chooseFill = part.chooseFill || place.job == pointChoose
			if part.name == "the step's check" {
				part.name = place.label
			}
		} else if part.name == "the step's check" || place.job == pointToken {
			part.name = place.label
		}
	}
	for _, job := range pointJobOrder {
		if jobs[job] {
			part.jobs = append(part.jobs, job)
		}
	}
	if len(part.jobs) == 1 && part.jobs[0] == pointMarker {
		part.name = markerName
	}
	return part
}

func (w *workWindow) offerMarkerPoint(marker *playMarker) {
	if marker.partName == "" {
		return
	}
	if w.guideHasDraft {
		marker.Advice = string(errPointHasDraft)
		return
	}
	marker.Point = w.handles.handle(marker.target.ID, marker.target.Recognize)
	marker.Advice = markerAdvice
	if marker.partName != markerName {
		marker.Advice = fmt.Sprintf("If this is the right page, select %s.", marker.partName)
	}
}

func (w *workWindow) offerPoints(report *pageReport) {
	if report.step == nil {
		return
	}
	for i := range report.Parts {
		row := &report.Parts[i]
		if row.locator == nil || len(pointingPart(report.step, row.locator, w.values).jobs) == 0 {
			continue
		}
		countsNext := false
		if row.Found != nil && *row.Found == 0 && slices.Contains(row.Roles, "Next") {
			for r := range maps.Values(report.step.Read) {
				if r.Kind == guide.ReadCount && matcherKey(r.Control, false) == matcherKey(row.locator, false) {
					countsNext = true
					break
				}
			}
		}
		_, row.Repaired = w.repaired[pointKey{report.step.ID, matcherKey(row.locator, false)}]
		if !row.Repaired && row.Verdict != "none" && row.Verdict != "many" && row.FillIssue == nil && !countsNext &&
			!slices.Contains(row.Notes, numberLocatorNote) && !slices.Contains(row.Notes, personalLocatorNote) {
			continue
		}
		if countsNext {
			row.PointAdvice = pointCountAdvice
		}
		if w.guideHasDraft {
			row.PointAdvice = string(errPointHasDraft)
		} else {
			row.Point = w.handles.handle(report.step.ID, row.locator)
		}
		for _, advice := range []string{locatorEditAdvice, containerRepair(true), containerRepair(false)} {
			row.LookedFor = strings.TrimSuffix(row.LookedFor, " "+advice)
		}
		for j, note := range row.Notes {
			if note == numberLocatorNote {
				row.Notes[j] = "This selector names one account or token by its number."
			} else if strings.HasPrefix(note, "Looks for ") {
				row.Notes[j] = strings.TrimSuffix(note, " "+fileEdit)
			}
		}
	}
}

type pointSession struct {
	pointPart
	pending  *pendingPick
	recipe   *guide.Recipe
	request  pointRequest
	prompt   string
	refusals [][]pointSkip
	again    bool
}

type pointRequest struct {
	pageRequest
	Address    string           `json:"address"`
	Jobs       []pointJob       `json:"jobs"`
	ChooseFill bool             `json:"chooseFill,omitempty"`
	Tokens     []*guide.Matcher `json:"tokens,omitempty"`
	Selection  string           `json:"selectionId,omitempty"`
	Name       string           `json:"name,omitempty"`
	Approved   []bool           `json:"approved"`
}

type pointPreview struct {
	Kind       string           `json:"kind"`
	Mark       bool             `json:"mark"`
	Candidates []pointCandidate `json:"candidates"`
}

func pointConflict(w *workWindow, part pointPart, personal []Personal) map[probeKey]string {
	if !slices.Contains(part.jobs, pointMarker) {
		return nil
	}
	states := w.recipe.States
	if w.view.outline != nil {
		states = w.view.recipeStates
	}
	return otherMarkers(w.outlineSteps(), states, part.step, personal)
}

func previewPoint(w *workWindow, in pointRequest) ([]pointPreview, error) {
	discovery := newPick(w, "point.scan")
	in.Call = "point.scan"
	data, _ := json.Marshal(in)
	w.window.Run(CallBody(), data, discovery.finish)
	discovery.wait()
	if !discovery.current() {
		return nil, errPageChanged
	}
	var result struct {
		Page    string         `json:"page"`
		Choices []pointPreview `json:"choices"`
	}
	d := json.NewDecoder(bytes.NewReader(discovery.data))
	d.DisallowUnknownFields()
	if d.Decode(&result) != nil || d.Decode(&struct{}{}) != io.EOF || result.Page != "ok" || result.Choices == nil {
		return nil, errPointUnread
	}
	for _, choice := range result.Choices {
		if !validPointCandidates(choice.Candidates) {
			return nil, errPointUnread
		}
	}
	return result.Choices, nil
}

func pointPrompt(name string, job pointJob, count, marked, forms int) string {
	prompt := fmt.Sprintf("Click %s on the page.", name)
	switch job {
	case pointText:
		prompt = fmt.Sprintf("Click the %s field on the page.", name)
	case pointMarker:
		if forms == 1 {
			return fmt.Sprintf("Click anywhere in the form for “%s”.", name)
		}
		return "Click something that only this step’s page has, such as its form or its heading."
	case pointToken:
		prompt = "Click the field or text that holds the token."
	case pointRead:
		prompt = fmt.Sprintf("Click the field or the text on the page that holds %s.", name)
		if name == "the step's check" {
			prompt = "Click the field or text this step reads."
		}
	}
	if count > 12 {
		return prompt + " Move the pointer over the page: what can be used lights up."
	}
	if marked == 0 {
		return prompt
	}
	kind := "control"
	if job == pointText || job == pointDate {
		kind = "field"
	}
	if marked != 1 {
		kind += "s"
	}
	return fmt.Sprintf("%s The page marks %d %s that can be used.", prompt, marked, kind)
}

func (p *pointSession) approve(w *workWindow) (any, error) {
	choices, err := previewPoint(w, p.request)
	if err != nil {
		return nil, err
	}
	conflicts := pointConflict(w, p.pointPart, p.request.Personal)
	count, marked, forms := 0, 0, 0
	p.request.Approved = make([]bool, len(choices))
	p.refusals = make([][]pointSkip, len(choices))
	for i, choice := range choices {
		locator, skipped := p.choose(choice.Candidates, p.request.Personal, conflicts)
		if locator == nil {
			p.refusals[i] = skipped
			continue
		}
		p.request.Approved[i] = true
		count++
		if choice.Mark {
			marked++
		}
		if choice.Kind == "form" {
			forms++
		}
	}
	if count == 0 {
		kind := pointKinds[p.jobs[0]]
		if len(choices) == 0 {
			button := "Select on page"
			if p.again {
				button = "Select again"
			}
			return map[string]string{"unusable": fmt.Sprintf("This page does not show %s. If it appears after another action, do that on the page, then press %s.", kind, button)}, nil
		}
		var skipped []pointSkip
		for _, reasons := range p.refusals {
			for _, reason := range reasons {
				if !slices.Contains(skipped, reason) {
					skipped = append(skipped, reason)
				}
			}
		}
		reason := fmt.Sprintf("The guide can’t reliably find %s on this page.", kind)
		next := fmt.Sprintf("To repair %s, edit the recipe file, then press Take in.", p.request.Name)
		return map[string]any{"unusable": reason + " " + next, "skipped": skipped}, nil
	}
	p.prompt = pointPrompt(p.request.Name, p.jobs[0], count, marked, forms)
	return nil, nil
}

func (p *pointSession) choose(candidates []pointCandidate, personal []Personal, conflicts map[probeKey]string) (*guide.Matcher, []pointSkip) {
	if p.jobs[0] == pointMarker {
		for _, candidate := range candidates {
			if candidate.Shape == "form" && candidate.Matcher != nil {
				if reason := conflicts[matcherKey(candidate.Matcher, false)]; reason != "" {
					return nil, []pointSkip{{Shape: shapeWords["form"], Reason: reason}}
				}
			}
		}
	}
	return choosePoint(candidates, personal, p.jobs, conflicts)
}

func (p *pointSession) next(t *pageTools, refresh bool) {
	w := p.pending.work
	p.pending = &pendingPick{work: w, purpose: "point", address: p.pending.address,
		revision: p.pending.revision, done: make(chan struct{})}
	t.pick = p.pending
	in := pointRequest{pageRequest: pageRequest{Call: "point.next", Origin: p.request.Origin}, Selection: p.request.Selection}
	if refresh {
		in.Approved = p.request.Approved
	}
	data, _ := json.Marshal(in)
	w.window.Run(CallBody(), data, p.pending.finish)
}

func (s library) startPoint(body json.RawMessage) (any, error) {
	var request struct {
		Point string `json:"point"`
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if dec.Decode(&request) != nil || dec.Decode(&struct{}{}) != io.EOF || request.Point == "" {
		return nil, errPointRecipeChanged
	}
	t := s.tools
	t.mu.Lock()
	defer t.mu.Unlock()
	w, err := s.page()
	if err == errOffSite {
		return nil, errPointOffSite
	}
	if err != nil {
		return nil, err
	}
	pending := newPick(w, "point")
	s.windows.mu.Lock()
	if s.windows.current() != w || w.closeRequested {
		s.windows.mu.Unlock()
		return nil, errPointRecipeChanged
	}
	if w.guideHasDraft {
		s.windows.mu.Unlock()
		return nil, errPointHasDraft
	}
	page := w.pageAt(pending.address)
	var part pointPart
	var again bool
	if report := page.Page; report != nil && report.step != nil {
		for _, row := range report.Parts {
			if row.Point == request.Point {
				part = pointingPart(report.step, row.locator, w.values)
				again = row.Repaired
				break
			}
		}
	}
	if len(part.jobs) == 0 && page.Play != nil {
		marker := page.Play.Marker
		if marker == nil || marker.Point != request.Point {
			marker = nil
			for i := range page.Play.PassedOver {
				if page.Play.PassedOver[i].Point == request.Point {
					marker = &page.Play.PassedOver[i]
					break
				}
			}
		}
		if marker != nil {
			part = pointingPart(marker.target, marker.target.Recognize, w.values)
		}
	}
	s.windows.mu.Unlock()
	if len(part.jobs) == 0 {
		return nil, errPointRecipeChanged
	}
	if err := s.windows.ensureSite(w, false); err != nil {
		return nil, err
	}
	t.clearPick()
	collected, err := pageCall(w.window, t.request(w, "collect"))
	if err != nil {
		return nil, err
	}
	if !pending.current() {
		return nil, errPageChanged
	}
	if err := t.merge(w.view.Site, collected.Collected); err != nil {
		return nil, err
	}
	in := pointRequest{pageRequest: t.request(w, "point"), Address: pending.address, Jobs: part.jobs, ChooseFill: part.chooseFill,
		Selection: strconv.FormatUint(pointGeneration.Add(1), 10)}
	in.Revision = strconv.FormatUint(pending.revision, 10)
	in.Name = safePointText(part.name, in.Personal)
	if part.jobs[0] == pointMarker {
		for _, step := range w.recipe.Steps {
			if step.ID == part.step {
				in.Name = safePointText(step.Label, in.Personal)
				break
			}
		}
	}
	for _, step := range w.recipe.Steps {
		if step.Token != nil {
			in.Tokens = append(in.Tokens, step.Token)
		}
	}
	session := &pointSession{pointPart: part, pending: pending, recipe: w.recipe, request: in, again: again}
	refusal, err := session.approve(w)
	if err != nil {
		return nil, err
	}
	if refusal != nil {
		dispatch(w.window, pageRequest{Call: "cancel", Origin: in.Origin}, func(pageAnswer) {})
		return refusal, nil
	}
	w.point = session
	t.pick = pending
	data, _ := json.Marshal(session.request)
	w.window.Run(CallBody(), data, pending.finish)
	return map[string]string{"name": in.Name, "prompt": session.prompt}, nil
}

func (s library) cancelPoint(json.RawMessage) (any, error) {
	t := s.tools
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.pick != nil && t.pick.purpose == "point" {
		t.clearPick()
	}
	return nil, nil
}

func (s library) pointResult(json.RawMessage) (any, error) {
	t := s.tools
	t.mu.Lock()
	pending := t.pick
	t.mu.Unlock()
	cancelled := map[string]bool{"cancelled": true}
	if pending == nil || pending.purpose != "point" {
		return cancelled, nil
	}
	pending.wait()
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.pick != pending {
		return cancelled, nil
	}
	w := pending.work
	point := w.point
	continuing := false
	defer func() {
		if !continuing {
			t.clearPick()
			w.point = nil
		}
	}()
	if w.recipe != point.recipe {
		return nil, errPointRecipeChanged
	}
	if !pending.current() {
		return cancelled, nil
	}
	select {
	case <-pending.done:
	default:
		return cancelled, nil
	}
	answer, ok := parsePointAnswer(pending.data, point.jobs)
	if !ok {
		return nil, errPointUnread
	}
	if answer.Cancelled {
		return cancelled, nil
	}
	if answer.Rescan {
		point.request.Personal = t.personal(w.view.Site)
		point.request.Name = safePointText(point.request.Name, point.request.Personal)
		refusal, err := point.approve(w)
		if err != nil || refusal != nil {
			return refusal, err
		}
		point.next(t, true)
		continuing = true
		return map[string]any{"pending": true, "prompt": point.prompt}, nil
	}
	personal := s.tools.personal(w.view.Site)
	locator, skipped := point.choose(answer.Candidates, personal, pointConflict(w, point.pointPart, personal))
	if locator == nil || answer.Blocked != nil || answer.Refused != "" {
		reason := noPointLocator
		form := slices.ContainsFunc(answer.Candidates, func(candidate pointCandidate) bool { return candidate.Shape == "form" })
		if answer.Blocked != nil && *answer.Blocked > 0 && *answer.Blocked <= len(point.refusals) && len(skipped) == 0 {
			skipped = point.refusals[*answer.Blocked-1]
		}
		for _, detail := range skipped {
			switch {
			case detail.Reason == reasonPersonal:
				reason = "That control’s selector contains a personal value."
			case detail.Reason == reasonNumber:
				reason = "That selector may name one account or token."
			case form && strings.HasPrefix(detail.Reason, "Step "):
				reason = strings.Replace(detail.Reason, " already uses this selector.", " already uses this form.", 1)
			case strings.HasPrefix(detail.Reason, "Step ") || strings.HasPrefix(detail.Reason, "The interruption "):
				reason = detail.Reason
			}
		}
		name := point.request.Name
		next := fmt.Sprintf("If that is %s, edit the recipe file; otherwise select %s.", name, name)
		if point.jobs[0] == pointMarker {
			next = fmt.Sprintf("Select a heading unique to “%s”, or edit the recipe file.", name)
		}
		if answer.Refused != "" && (answer.Blocked == nil || *answer.Blocked == 0) {
			reason = "That is not " + pointKinds[answer.Refused] + "."
			next = point.prompt
		}
		point.next(t, false)
		continuing = true
		return map[string]any{"pending": true, "unusable": reason, "prompt": next, "skipped": skipped}, nil
	}
	return s.repairPoint(w, point, locator, skipped)
}

type repairView struct {
	Step     int         `json:"step"`
	Label    string      `json:"label"`
	Name     string      `json:"name"`
	Point    string      `json:"point"`
	Locator  string      `json:"locator"`
	Previous string      `json:"previous"`
	Changed  []string    `json:"changed,omitempty"`
	Skipped  []pointSkip `json:"skipped,omitempty"`
}

type savedPoint struct {
	locator  *guide.Matcher
	previous *guide.Matcher
	changed  []string
	skipped  []pointSkip
}

type repairDetails struct {
	Previous string      `json:"previous"`
	Changed  []string    `json:"changed,omitempty"`
	Skipped  []pointSkip `json:"skipped,omitempty"`
}

func (w *workWindow) showRepairDetails(report *pageReport, personal []Personal) {
	if report.step == nil {
		return
	}
	for i := range report.Parts {
		row := &report.Parts[i]
		if !row.Repaired {
			continue
		}
		saved := w.repaired[pointKey{report.step.ID, matcherKey(row.locator, false)}]
		details := &repairDetails{
			Previous: safePointText(locatorWords(saved.previous), personal),
			Changed:  safePartTexts(saved.changed, personal),
			Skipped:  slices.Clone(saved.skipped),
		}
		for j := range details.Skipped {
			details.Skipped[j].Reason = safePointText(details.Skipped[j].Reason, personal)
		}
		row.Repair = details
	}
}

func (s library) repairPoint(w *workWindow, point *pointSession, chosen *guide.Matcher, skipped []pointSkip) (any, error) {
	end, err := s.windows.beginWrite(w)
	if err != nil {
		return nil, err
	}
	defer end()
	lock, err := s.windows.storeForWrite(w)
	if err != nil {
		return nil, err
	}
	defer lock.close()
	view := w.view
	source, err := s.readWorkRecipe(view)
	if err != nil || recipeDigest(source) != w.recipeDigest {
		return nil, errPointRecipeChanged
	}
	patched, edits, changed, err := replaceLocator(source, point.step, point.locator, chosen, w.values)
	if err != nil || len(patched) > maxRecipeSize {
		return nil, errRepairSave
	}
	personal := s.tools.personal(view.Site)
	matcher, _ := json.Marshal(chosen)
	if len(recipeLeaks(string(matcher), personal, locatorField)) != 0 {
		return nil, errPointPrivate
	}
	file, refusal, err := checkHandoffRecipe(view, patched, personal, locatorField)
	if err != nil {
		return nil, errRepairSave
	}
	if refusal != nil {
		if findings, ok := refusal.(map[string]any)["findings"].([]Finding); ok {
			lead := "Draft not repaired. Remove the values below in an edited copy at the path under Recipe file, then press Take in."
			if view.Kind == "guide" {
				lead = "Guide not repaired. Remove the values below from the open guide’s file under guides/, then select again."
			}
			for i := range findings {
				findings[i].Line = beforeRepairLine(findings[i].Line, edits)
				if view.Kind == "guide" {
					findings[i].Where = safePointText("guides/"+view.Name+".json", personal)
				}
			}
			return map[string]any{"findings": findings, "lead": lead}, nil
		}
		return nil, errRepairSave
	}
	base := w.base
	guideData, guideErr := s.readOpenGuide(view.Name)
	if view.Kind == "guide" {
		if guideErr != nil || !bytes.Equal(guideData, source) {
			return nil, errPointRecipeChanged
		}
		base = &recipeBase{Digest: w.recipeDigest}
		if version := file.recipe.Version; version > 0 {
			base.Version = &version
		}
	}
	if !point.pending.current() {
		return map[string]bool{"cancelled": true}, nil
	}
	s.windows.mu.Lock()
	active := s.windows.current() == w && !w.closeRequested && w.recipe == point.recipe
	s.windows.mu.Unlock()
	if !active {
		return nil, errPointRecipeChanged
	}
	if _, err := s.saveHandoff(lock, view, patched, base, w.recipeDigest); err != nil {
		switch err {
		case errGuideHasDraft:
			return nil, errPointHasDraft
		case errNameInUse, errPointRecipeChanged:
			return nil, err
		default:
			return nil, errRepairSave
		}
	}
	differs := s.syncRepairCopy(view, source, patched, personal)
	work, outline := file.work("draft", view.Name)
	notice := compareBase(base, guideData, guideErr)
	s.windows.mu.Lock()
	if s.windows.current() != w || w.closeRequested {
		s.windows.mu.Unlock()
		return nil, nil
	}
	w.base, w.recipeDigest = base, recipeDigest(patched)
	w.replaceRecipe(work, outline, false)
	if w.repaired == nil {
		w.repaired = make(map[pointKey]savedPoint)
	}
	w.repaired[pointKey{point.step, matcherKey(chosen, false)}] = savedPoint{
		locator: chosen, previous: point.locator, changed: changed, skipped: skipped,
	}
	if w.play != nil {
		w.play.progress[point.step] = playRecheck
	}
	w.view.Kind, w.view.FileChange, w.view.Base, w.view.HandoffDiffers = work.Kind, nil, notice, differs
	handle := w.handles.handle(point.step, chosen)
	reply := w.snapshot()
	reply.namePage(reply.Address, reply.Site, s.tools)
	reply.Address = "" // A repair result does not need the live URL.
	s.windows.mu.Unlock()
	w.window.Reload(work.Recipe, work.Values)
	stepNumber := slices.IndexFunc(work.Recipe.Steps, func(step *guide.Step) bool { return step.ID == point.step })
	result := repairView{Step: stepNumber + 1, Label: safePointText(work.Recipe.Steps[stepNumber].Label, personal),
		Name: safePointText(point.request.Name, personal), Point: handle, Locator: safePointText(locatorWords(chosen), personal),
		Previous: safePointText(locatorWords(point.locator), personal), Skipped: skipped}
	for _, effect := range changed {
		result.Changed = append(result.Changed, safePointText(effect, personal))
	}
	return struct {
		workView
		Repair repairView `json:"repair"`
	}{reply, result}, nil
}

func (s library) guideHasDraft(site, name string) (bool, error) {
	store, err := os.OpenRoot(s.store)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, errDrafts
	}
	defer store.Close()
	drafts, err := listDrafts(store)
	return slices.ContainsFunc(drafts, func(d entry) bool {
		return canonicalSite(d.Site) == site && strings.EqualFold(d.Name, name)
	}), err
}
