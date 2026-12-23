//go:build studio

package guide

import (
	"slices"
	"time"
)

type Seen struct {
	Reads         uint64
	Document      uint64
	Place         string
	Discarded     *Discard
	Lang          string
	Supported     bool
	States        []string
	Steps         map[string]StepSeen
	Current       int
	Offers        bool
	CanFill       bool
	FillStop      *FillStop
	AfterForm     []string
	UnseenOpening bool
}

type StepSeen struct {
	Done      bool
	Readings  map[string]ReadingSeen
	DoneHolds []bool
	WhenHolds []bool
}

type ReadingSeen struct {
	Known     bool
	Set       bool
	Count     int
	Date      string
	Selection string
	Equal     bool
	Missing   []string
}

type Discard readDiscard

const (
	DiscardShape    = discardShape
	DiscardLanguage = discardLanguage
	DiscardState    = discardState
	DiscardStep     = discardStep
	DiscardReading  = discardReading
	DiscardValue    = discardValue
	DiscardFailed   = discardFailed
)

// StudioValue returns a recipe's app value in the same form the host uses.
func (v Values) StudioValue(name string) any {
	if value, ok := v.list(name); ok {
		return value
	}
	if value, ok := v.text(name); ok {
		return value
	}
	return nil
}

// Seen copies what the host read for the studio. It holds neither the
// contents of a field nor the token.
func (h *Host) Seen() Seen {
	h.mu.Lock()
	defer h.mu.Unlock()

	seen := Seen{Reads: h.reads, Document: h.document, Place: h.place, Current: -1}
	if h.place != placeLoading && h.address == "" {
		seen.Place = "noDocument"
	}
	if h.place != placePage {
		if h.place != placeLoading && h.address != "" && h.formMayHaveBeenSent() {
			seen.AfterForm = slices.Clone(h.form.steps)
		}
		return seen
	}
	if h.mismatch {
		discard := Discard(h.discarded)
		seen.Discarded = &discard
		return seen
	}
	if h.snap == nil {
		seen.Place = placeLoading
		return seen
	}
	seen.UnseenOpening = len(h.snap.steps) == 0 && !h.opening.reached && h.atOpeningPage()

	seen.Lang, seen.Supported = h.snap.lang, !h.unsupported()
	seen.States = slices.Clone(h.snap.states)
	if seen.Supported && len(seen.States) == 0 && len(h.snap.steps) == 0 && h.formMayHaveBeenSent() {
		seen.AfterForm = slices.Clone(h.form.steps)
	}
	seen.Current = h.current()
	if h.stopped != nil && h.stopped.cause != nil {
		stop := *h.stopped.cause
		seen.FillStop = &stop
	}
	strip, offer := h.guideStrip()
	seen.Offers = offer == offerNext
	seen.CanFill = strip.Button == ButtonFill
	seen.Steps = make(map[string]StepSeen, len(h.snap.steps))
	for _, step := range h.recipe.Steps {
		readings, recognized := h.snap.steps[step.ID]
		if !recognized {
			continue
		}
		view := StepSeen{
			Done:     h.done(step, readings),
			Readings: make(map[string]ReadingSeen, len(step.Read)),
		}
		for name, rule := range step.Read {
			read := readings[name]
			value := ReadingSeen{
				Known: read.known, Set: read.set, Count: read.count, Selection: read.selection,
				Equal: read.equal, Missing: slices.Clone(read.missing),
			}
			if rule.Kind == ReadDate && read.known {
				value.Date = read.date.Format(time.DateOnly)
			}
			view.Readings[name] = value
		}
		for _, condition := range step.Done {
			view.DoneHolds = append(view.DoneHolds, h.holds(step, condition, readings))
		}
		if step.Next != nil {
			for _, condition := range step.Next.When {
				view.WhenHolds = append(view.WhenHolds, h.holds(step, condition, readings))
			}
		}
		seen.Steps[step.ID] = view
	}
	return seen
}
