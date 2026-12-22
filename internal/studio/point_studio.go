//go:build studio

package studio

import (
	"bytes"
	"encoding/json"
	"errors"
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
	errPointRecipeChanged = app.Error("The recipe changed. Point again.")
	errPointOffSite       = app.Error("This page is not on the guide's site. Go to a page of the site first.")
	errPointHasDraft      = app.Error("This guide has a draft. Go back to Home and open the draft to repair it.")
	errPointUnread        = app.Error("The studio could not read this element. Point again.")
	errPointPrivate       = app.Error("The new locator contains a personal value from this session. Point again.")
	errRepairSave         = app.Error("The studio could not change the recipe. Nothing was saved.")
	pointAdvice           = "To fix it, press Point at it and click the element on the page."
	pointCountAdvice      = "If the page still has this button, point at it."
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
	if matcherKey(step.Recognize, false) == matcherKey(locator, false) {
		return part // Marker pointing, including shared locators, is stage 9's second PR.
	}
	jobs := map[pointJob]bool{}
	for _, place := range locatorPlaces(step, locator, values) {
		if place.job == "" {
			continue
		}
		jobs[place.job] = true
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
	return part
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
		if row.Verdict != "none" && row.Verdict != "many" && !countsNext &&
			!slices.Contains(row.Notes, numberLocatorNote) && !slices.Contains(row.Notes, personalLocatorNote) {
			continue
		}
		row.PointAdvice = pointAdvice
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
				row.Notes[j] = "This locator names one account or token by its number."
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
	personal []Personal
}

type pointRequest struct {
	pageRequest
	Address    string           `json:"address"`
	Jobs       []pointJob       `json:"jobs"`
	ChooseFill bool             `json:"chooseFill,omitempty"`
	Tokens     []*guide.Matcher `json:"tokens,omitempty"`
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
	report := w.pageAt(pending.address).Page
	var part pointPart
	if report != nil && report.step != nil {
		for _, row := range report.Parts {
			if row.Point == request.Point {
				part = pointingPart(report.step, row.locator, w.values)
				break
			}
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
	in := pointRequest{pageRequest: t.request(w, "point"), Address: pending.address, Jobs: part.jobs, ChooseFill: part.chooseFill}
	in.Revision = strconv.FormatUint(pending.revision, 10)
	for _, step := range w.recipe.Steps {
		if step.Token != nil {
			in.Tokens = append(in.Tokens, step.Token)
		}
	}
	w.point = &pointSession{pointPart: part, pending: pending, recipe: w.recipe, personal: in.Personal}
	t.pick = pending
	data, _ := json.Marshal(in)
	w.window.Run(CallBody(), data, pending.finish)
	return map[string]string{"name": safePointText(part.name, in.Personal)}, nil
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
	t.pick = nil
	w := pending.work
	point := w.point
	w.point = nil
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
	if answer.Refused != "" {
		return map[string]string{"unusable": "Nothing changed. " + pointRefusals[answer.Refused]}, nil
	}
	token := slices.Contains(point.jobs, pointToken)
	locator, skipped := choosePoint(answer.Candidates, point.personal, token)
	if locator == nil {
		return map[string]any{"unusable": noPointLocator, "skipped": skipped}, nil
	}
	return s.repairPoint(w, point, locator, answer.Element, skipped, token)
}

type repairView struct {
	Step     int         `json:"step"`
	Label    string      `json:"label"`
	Name     string      `json:"name"`
	Locator  string      `json:"locator"`
	Previous string      `json:"previous"`
	Role     string      `json:"role,omitempty"`
	PageName string      `json:"pageName,omitempty"`
	Changed  []string    `json:"changed,omitempty"`
	Skipped  []pointSkip `json:"skipped,omitempty"`
}

func (s library) repairPoint(w *workWindow, point *pointSession, chosen *guide.Matcher, element *pointElement, skipped []pointSkip, token bool) (any, error) {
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
				lead = "Guide not repaired. Remove the values below from the open guide’s file under guides/, then point again."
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
	if w.play != nil {
		w.play.progress[point.step] = playRecheck
	}
	w.view.Kind, w.view.FileChange, w.view.Base, w.view.HandoffDiffers = work.Kind, nil, notice, differs
	reply := w.snapshot()
	reply.namePage(reply.Address, reply.Site, s.tools)
	reply.Address = "" // A repair result does not need the live URL.
	s.windows.mu.Unlock()
	w.window.Reload(work.Recipe, work.Values)
	stepNumber := slices.IndexFunc(work.Recipe.Steps, func(step *guide.Step) bool { return step.ID == point.step })
	result := repairView{Step: stepNumber + 1, Label: safePointText(work.Recipe.Steps[stepNumber].Label, personal),
		Name: safePointText(point.name, personal), Locator: safePointText(locatorWords(chosen), personal),
		Previous: safePointText(locatorWords(point.locator), personal), Skipped: skipped}
	for _, effect := range changed {
		result.Changed = append(result.Changed, safePointText(effect, personal))
	}
	if !token {
		result.Role = roleKind(*element.Role)
		result.PageName = safePointText(*element.Name, personal)
		if len(element.Hidden) != 0 || placeholderPattern.MatchString(result.PageName) {
			result.PageName = "(hidden)"
		}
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
