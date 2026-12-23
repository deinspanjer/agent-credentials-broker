package guide

import (
	"fmt"
	"slices"
)

// FillStopReason is a checked result of a fill or of the read that follows it.
type FillStopReason string

const (
	FillStopNone        FillStopReason = "none"
	FillStopMany        FillStopReason = "many"
	FillStopManyOptions FillStopReason = "many-options"
	FillStopOption      FillStopReason = "option"
	FillStopDisabled    FillStopReason = "disabled"
	FillStopKind        FillStopReason = "kind"
	FillStopInvalid     FillStopReason = "invalid"
	FillStopFailed      FillStopReason = "failed"
	FillStopStep        FillStopReason = "step"
	FillStopNavigated   FillStopReason = "navigated"
	FillStopNoMapping   FillStopReason = "no-mapping"
	FillStopNotKept     FillStopReason = "not-kept"
	FillStopUnread      FillStopReason = "unread"
)

// FillStop identifies a current failure for the studio. Step and Field are
// IDs, and Option is the configured label, never text read from the page.
type FillStop struct {
	Step   string
	Field  string
	Reason FillStopReason
	Option string
}

// Repairable says whether pointing at the field in the studio can help.
func (s *FillStop) Repairable() bool {
	return s != nil && (s.Reason == FillStopNone || s.Reason == FillStopMany ||
		s.Reason == FillStopKind || s.Reason == FillStopOption)
}

type fillRun struct {
	step     *Step
	open     []*Fill // fields open on the read that started the run
	applied  map[*Fill]bool
	now      *Fill
	attempt  int
	set      int
	failure  FillStopReason
	stopping bool
}

type stoppedFill struct {
	step      *Step
	field     *Fill
	cause     *FillStop
	value     string
	set       int
	total     int
	requested bool
}

func fillResult(output []byte, ok bool) FillStopReason {
	var reply struct {
		OK      bool           `json:"ok"`
		Stopped FillStopReason `json:"stopped"`
	}
	if !ok || !strict(output, &reply) {
		return FillStopFailed
	}
	if reply.OK {
		if reply.Stopped == "" {
			return ""
		}
		return FillStopFailed
	}
	switch reply.Stopped {
	case FillStopNone, FillStopMany, FillStopManyOptions, FillStopOption, FillStopDisabled, FillStopKind,
		FillStopInvalid, FillStopStep, FillStopNavigated:
		return reply.Stopped
	default:
		return FillStopFailed
	}
}

func (h *Host) finishFill(reason FillStopReason) {
	run := h.run
	if run == nil {
		return
	}
	stop := &stoppedFill{step: run.step, field: run.now, set: run.set, total: len(run.open), requested: run.stopping}
	if !run.stopping {
		stop.cause = &FillStop{Step: run.step.ID, Reason: reason}
		if run.now != nil {
			stop.cause.Field = run.now.Field
			stop.value = h.display(run.now)
			if reason == FillStopManyOptions || reason == FillStopOption {
				stop.cause.Option = stop.value
				if run.now.Set == SetDate {
					stop.cause.Option = run.now.Option // The choice that reveals the date field.
				}
			}
		}
	}
	h.stopped, h.run = stop, nil
}

func (h *Host) refreshStop(current int) {
	var step *Step
	if current >= 0 && !h.unsupported() {
		step = h.recipe.Steps[current]
	}
	if step == nil || h.failedRelay != step.ID {
		h.failedRelay = ""
	}
	if stop := h.stopped; stop != nil {
		if step != stop.step {
			h.stopped = nil
			return
		}
		left := h.pendingFills(step)
		switch {
		case len(left) == 0:
			h.stopped = nil
		case stop.cause != nil && stop.cause.Reason == FillStopUnread,
			stop.field != nil && !slices.Contains(left, stop.field):
			stop.cause = nil
		}
	}
}

// continueRun uses an accepted read to confirm writes before counting them
// or allowing another action.
func (h *Host) continueRun(current int) *Call {
	run := h.run
	if run == nil {
		return nil
	}
	step := run.step
	if _, shown := h.snap.steps[step.ID]; shown && !h.unsupported() && len(h.snap.states) == 0 {
		run.set = 0
		for fill := range run.applied {
			if h.fillIsOpen(step, fill) {
				continue
			}
			h.filled = true
			if slices.Contains(run.open, fill) {
				run.set++
			}
		}
	}
	if current < 0 || h.recipe.Steps[current] != step || h.unsupported() {
		h.run = nil
		return nil
	}
	left := h.pendingFills(step)
	if run.open == nil {
		run.open = left
	}
	if run.stopping || run.failure != "" {
		h.finishFill(run.failure)
		return nil
	}
	for i, fill := range left {
		if run.applied[fill] {
			// A fill can reveal a control for a later fill sharing the
			// same check (e.g. adding a permission before setting its level).
			if slices.ContainsFunc(left[i+1:], func(next *Fill) bool {
				return next.Reading == fill.Reading
			}) {
				continue
			}
			run.now = fill
			h.finishFill(FillStopNotKept)
			return nil
		}
		run.now = fill
		if _, ok := h.fillValue(fill); !ok {
			h.finishFill(FillStopNoMapping)
			return nil
		}
		run.attempt++
		return h.call("fill", step, fill)
	}
	h.run = nil
	return nil
}

func (s *stoppedFill) message(left int, repair bool) string {
	var parts string
	switch {
	case s.requested && s.set == 0:
		parts = "You stopped the guide before it set a field. "
	case s.requested:
		parts = fmt.Sprintf("You stopped the guide after %d of %d fields. ", s.set, s.total)
	case s.set > 0:
		parts = fmt.Sprintf("The guide set %d of %d fields. ", s.set, s.total)
	}
	if s.cause != nil {
		who := "The guide"
		if s.set > 0 {
			who = "It"
		}
		parts += s.explanation(who) + " "
	}
	switch {
	case repair:
		return parts + "Repair it in the panel."
	case left > 1:
		return parts + "Set the open fields on the page, or press Retry."
	case s.cause != nil && s.field != nil && s.cause.Reason != FillStopStep &&
		s.cause.Reason != FillStopNavigated && s.cause.Reason != FillStopUnread:
		return parts + "Set it on the page, or press Retry."
	default:
		return parts + "Set the open field on the page, or press Retry."
	}
}

func (s *stoppedFill) explanation(who string) string {
	switch s.cause.Reason {
	case FillStopStep, FillStopNavigated:
		return "The page changed while the guide was filling it."
	case FillStopUnread:
		return "The guide couldn't check the fields on this page."
	}
	label := s.field.Label
	switch s.cause.Reason {
	case FillStopNone:
		return who + " couldn't find " + label + "."
	case FillStopMany:
		return who + " found more than one " + label + "."
	case FillStopManyOptions:
		return who + " found more than one “" + s.cause.Option + "” in " + label + "."
	case FillStopOption:
		return who + " couldn't find “" + s.cause.Option + "” in " + label + "."
	case FillStopDisabled:
		return "The page doesn't allow a change to " + label + " now."
	case FillStopNoMapping:
		return who + " doesn't know which choice in " + label + " matches “" + s.value + "”."
	case FillStopNotKept:
		return who + " set " + label + ", but the page doesn't show the value."
	default:
		return who + " couldn't set " + label + "."
	}
}
