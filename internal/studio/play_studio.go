//go:build studio

package studio

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"

	"github.com/deinspanjer/agent-credentials-broker/app"
	"github.com/deinspanjer/agent-credentials-broker/internal/guide"
)

const (
	playSeenStep = "seen"
	playPassed   = "passed"
	playSkipped  = "passedOver"
	playExpected = "expected"
)

type playState struct {
	progress map[string]string
	read     playObservation
}

type playObservation struct {
	source  pageSource
	reads   uint64
	place   string
	line    string
	shown   bool
	ahead   bool
	earlier bool
	hint    bool
	skipped []*guide.Step
}

type playView struct {
	Expects    int          `json:"expects"`
	Shown      bool         `json:"shown"`
	Steps      []string     `json:"steps"`
	Line       string       `json:"line"`
	Earlier    string       `json:"earlier,omitempty"`
	PassedOver []playMarker `json:"passedOver,omitempty"`
	Marker     *playMarker  `json:"marker,omitempty"`
}

type playMarker struct {
	Step      int    `json:"step,omitempty"`
	Label     string `json:"label,omitempty"`
	LookedFor string `json:"lookedFor"`
	Found     *int   `json:"found,omitempty"`
	OffRoute  bool   `json:"offRoute,omitempty"`
	CheckOnly bool   `json:"checkOnly,omitempty"`
	ambiguous bool
}

func newPlay() *playState {
	return &playState{progress: make(map[string]string)}
}

func (p *playState) expected(recipe *guide.Recipe) int {
	return slices.IndexFunc(recipe.Steps, func(step *guide.Step) bool {
		mark := p.progress[step.ID]
		return mark != playPassed && mark != playSkipped
	})
}

func (p *playState) keep(steps []*guide.Step) {
	ids := make(map[string]bool, len(steps))
	for _, step := range steps {
		ids[step.ID] = true
	}
	maps.DeleteFunc(p.progress, func(id, _ string) bool { return !ids[id] })
}

func (p *playState) walk(recipe *guide.Recipe, seen guide.Seen) []*guide.Step {
	if seen.Place != "page" || !seen.Supported || seen.Discarded != nil || len(seen.States) != 0 {
		return nil
	}
	done := make(map[string]bool, len(seen.Steps))
	for id, step := range seen.Steps {
		done[id] = step.Done
	}
	return p.advance(recipe, done)
}

func (p *playState) advance(recipe *guide.Recipe, done map[string]bool) []*guide.Step {
	last := -1
	for i, step := range recipe.Steps {
		if _, shown := done[step.ID]; shown {
			last = i
			if p.progress[step.ID] == "" {
				p.progress[step.ID] = playSeenStep
			}
		}
	}
	var skipped []*guide.Step
	for i := p.expected(recipe); i >= 0 && i <= last; i++ {
		step := recipe.Steps[i]
		mark := p.progress[step.ID]
		if mark == playPassed || mark == playSkipped {
			continue
		}
		if complete, shown := done[step.ID]; shown && !complete {
			break
		}
		if mark == playSeenStep {
			p.progress[step.ID] = playPassed
		} else {
			p.progress[step.ID] = playSkipped
			skipped = append(skipped, step)
		}
	}
	return skipped
}

func (p *playState) observe(source pageSource, seen guide.Seen, reads []guide.PlayRead) {
	if p.read.source == source && p.read.reads == seen.Reads {
		return
	}
	line, shown := pageLine(source.recipe, seen)
	p.read = playObservation{source: source, reads: seen.Reads, place: seen.Place}
	for _, read := range reads {
		if read.Recipe != source.recipe {
			continue
		}
		skipped := p.advance(read.Recipe, read.Done)
		if read.Number == seen.Reads && shown >= 0 {
			p.read.skipped = skipped
		}
	}
	if source.revision == 0 || seen.Place == "loading" {
		p.read.place = ""
		return
	}
	p.read.line = line
	p.read.hint = seen.Place == "elsewhere" ||
		seen.Place == "page" && seen.Supported && seen.Discarded == nil && len(seen.States) == 0 && shown < 0
	recipe := source.recipe
	p.read.skipped = append(p.read.skipped, p.walk(recipe, seen)...)
	if shown >= 0 {
		expected := p.expected(recipe)
		if expected >= 0 {
			p.read.shown = shown == expected
			_, recognized := seen.Steps[recipe.Steps[expected].ID]
			p.read.ahead = recognized && shown < expected
			p.read.earlier = !p.read.shown && shown < expected && p.progress[recipe.Steps[shown].ID] == playPassed
		}
	}
}

func (p *playState) view(recipe *guide.Recipe, outline []*guide.Step, read *playObservation, markers map[*guide.Step]playMarker) *playView {
	expected := p.expected(recipe)
	var next *guide.Step
	if expected >= 0 {
		next = recipe.Steps[expected]
	}
	v := &playView{Steps: make([]string, len(outline))}
	skipped := false
	for i, step := range outline {
		switch p.progress[step.ID] {
		case playPassed:
			v.Steps[i] = playPassed
		case playSkipped:
			v.Steps[i] = playSkipped
			skipped = true
		}
		if step == next {
			v.Steps[i], v.Expects = playExpected, i+1
		}
	}
	if next == nil {
		switch {
		case skipped:
			v.Line = "The play reached the end of the guide."
		case len(recipe.Steps) != len(outline):
			v.Line = "The play has seen every runnable step pass."
		default:
			v.Line = "The play has seen every step pass."
		}
	} else {
		v.Line = fmt.Sprintf("The play expects step %d “%s”.", v.Expects, next.Label)
	}
	if read == nil {
		return v
	}
	if next != nil && read.place != "" {
		v.Shown = read.shown
		switch {
		case v.Shown:
			v.Line += " This page shows it."
		case read.ahead:
			v.Line += " Its marker is here, but the guide shows an earlier step."
		default:
			v.Line += " This page does not show it."
			if marker, ok := markers[next]; ok {
				marker.OffRoute = read.place == "elsewhere" && marker.Found != nil && *marker.Found == 1 && !marker.ambiguous
				marker.CheckOnly = !read.hint
				v.Marker = &marker
			}
		}
		if read.earlier {
			v.Earlier = "The play has already seen the step on this page pass."
		}
	}
	for _, step := range read.skipped {
		marker := markers[step]
		marker.Step, marker.Label = slices.Index(outline, step)+1, step.Label
		v.PassedOver = append(v.PassedOver, marker)
	}
	return v
}

func (s library) startPlay(json.RawMessage) (any, error) { return s.setPlay(true) }
func (s library) endPlay(json.RawMessage) (any, error)   { return s.setPlay(false) }

func (s library) setPlay(start bool) (any, error) {
	w, _ := s.windows.currentSite(false)
	if w == nil {
		return nil, errOpenRecipe
	}
	<-w.ready
	s.tools.mu.Lock()
	s.windows.mu.Lock()
	if s.windows.current() != w || w.closeRequested || w.view.Kind == "site" || w.recipe == nil {
		s.windows.mu.Unlock()
		s.tools.mu.Unlock()
		return nil, errOpenRecipe
	}
	if start && !w.view.Runs {
		s.windows.mu.Unlock()
		s.tools.mu.Unlock()
		return nil, app.Error("No step of this guide runs yet.")
	}
	w.play = nil
	w.notified = nil
	if start {
		w.play = newPlay()
	}
	if window, ok := w.window.(playWindow); ok {
		window.TrackPlay(start)
	}
	view := w.snapshot()
	s.windows.mu.Unlock()
	s.tools.mu.Unlock()
	return s.describeWork(view)
}
