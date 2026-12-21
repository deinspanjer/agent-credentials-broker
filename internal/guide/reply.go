package guide

import (
	"bytes"
	"encoding/json"
	"io"
	"regexp"
	"slices"
	"time"
)

// A snapshot is one accepted reading of the page: the states and steps
// whose Recognize marker the page shows, and each recognized step's
// readings.
type snapshot struct {
	outside bool
	lang    string
	states  []string
	steps   map[string]map[string]reading
}

// reading is one value that the page script returned. known is false when
// the control did not match exactly once.
type reading struct {
	known     bool
	set       bool
	count     int
	date      time.Time
	selection string
	equal     bool
	missing   []string
}

var langPattern = regexp.MustCompile(`^[a-z]{0,8}$`)

const (
	discardShape = iota + 1
	discardLanguage
	discardState
	discardStep
	discardReading
	discardValue
	discardFailed
)

type readDiscard struct {
	Reason  int
	Step    string
	Reading string
}

func strict(data []byte, v any) bool {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	return decoder.Decode(v) == nil && decoder.Decode(&struct{}{}) == io.EOF
}

// parseRead checks a read reply against the recipe: every state and step
// must be the recipe's, every reading one that its step allows, and every
// value of its reading's kind. Any other reply is discarded whole.
func (h *Host) parseRead(data []byte) (*snapshot, readDiscard) {
	var reply struct {
		Page   string                                `json:"page"`
		Lang   *string                               `json:"lang"`
		States []string                              `json:"states"`
		Steps  map[string]map[string]json.RawMessage `json:"steps"`
	}
	if !strict(data, &reply) {
		return nil, readDiscard{Reason: discardShape}
	}
	if reply.Page == "outside" && reply.Lang == nil && reply.States == nil && reply.Steps == nil {
		return &snapshot{outside: true}, readDiscard{}
	}
	if reply.Page != "ok" || reply.States == nil || reply.Steps == nil {
		return nil, readDiscard{Reason: discardShape}
	}
	if reply.Lang == nil || !langPattern.MatchString(*reply.Lang) {
		return nil, readDiscard{Reason: discardLanguage}
	}
	s := &snapshot{lang: *reply.Lang, steps: map[string]map[string]reading{}}
	for _, id := range reply.States {
		if !slices.ContainsFunc(h.recipe.States, func(state *State) bool { return state.ID == id }) || slices.Contains(s.states, id) {
			return nil, readDiscard{Reason: discardState}
		}
		s.states = append(s.states, id)
	}
	for id, values := range reply.Steps {
		step := h.recipe.Step(id)
		if step == nil {
			return nil, readDiscard{Reason: discardStep}
		}
		readings := map[string]reading{}
		for name, raw := range values {
			r, ok := step.Read[name]
			if !ok {
				return nil, readDiscard{Reason: discardReading, Step: step.ID}
			}
			value, ok := h.parseReading(r, raw)
			if !ok {
				return nil, readDiscard{Reason: discardValue, Step: step.ID, Reading: name}
			}
			readings[name] = value
		}
		s.steps[id] = readings
	}
	return s, readDiscard{}
}

func (h *Host) parseReading(r *Reading, raw json.RawMessage) (reading, bool) {
	if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return reading{}, true
	}
	switch r.Kind {
	case ReadSet:
		var set bool
		if !strict(raw, &set) {
			return reading{}, false
		}
		return reading{known: true, set: set}, true
	case ReadCount:
		var count int
		if !strict(raw, &count) || count < 0 || count > 100000 {
			return reading{}, false
		}
		return reading{known: true, count: count}, true
	case ReadDate:
		var text string
		if !strict(raw, &text) {
			return reading{}, false
		}
		date, err := time.Parse(time.DateOnly, text)
		return reading{known: true, date: date}, err == nil
	case ReadSelection:
		var key string
		if !strict(raw, &key) || (key != "" && r.Options[key] == "") {
			return reading{}, false
		}
		return reading{known: true, selection: key}, true
	case ReadMatch:
		if want, ok := h.values.list(r.App); ok {
			var reply struct {
				Missing []string `json:"missing"`
			}
			if !strict(raw, &reply) || reply.Missing == nil {
				return reading{}, false
			}
			for i, item := range reply.Missing {
				if !slices.Contains(want, item) || slices.Index(reply.Missing, item) < i {
					return reading{}, false
				}
			}
			return reading{known: true, missing: reply.Missing}, true
		}
		var reply struct {
			Equal *bool `json:"equal"`
		}
		if !strict(raw, &reply) || reply.Equal == nil {
			return reading{}, false
		}
		return reading{known: true, equal: *reply.Equal}, true
	}
	return reading{}, false
}

// holds reports whether a condition holds for a reading. An unknown
// reading holds no condition, negated or not.
func (h *Host) holds(step *Step, c *Condition, readings map[string]reading) bool {
	r, ok := readings[c.Reading]
	if !ok || !r.known {
		return false
	}
	kind := step.Read[c.Reading].Kind
	var result bool
	switch c.Op {
	case OpSet:
		switch kind {
		case ReadSet:
			result = r.set
		case ReadCount:
			result = r.count > 0
		case ReadDate:
			result = true
		case ReadSelection:
			result = r.selection != ""
		}
	case OpEquals:
		switch kind {
		case ReadMatch:
			result = r.equal
		case ReadSelection:
			want, _ := c.Value.(string)
			if c.App != "" {
				want, _ = h.values.text(c.App)
			}
			result = r.selection == want
		case ReadDate:
			want, _ := c.Value.(string)
			if c.App != "" {
				want, _ = h.values.text(c.App)
			}
			result = r.date.Format(time.DateOnly) == want
		case ReadCount:
			want, _ := c.Value.(int)
			if c.App != "" {
				want, _ = h.values.number(c.App)
			}
			result = r.count == want
		}
	case OpIncludesAll:
		result = len(r.missing) == 0
	case OpAtLeast:
		want, _ := c.Value.(int)
		if c.App != "" {
			want, _ = h.values.number(c.App)
		}
		result = r.count >= want
	case OpBefore:
		days := 0
		if c.Days != nil {
			days = *c.Days
		} else {
			days, _ = h.values.number(c.App)
		}
		result = r.date.Before(day(h.values.Today).AddDate(0, 0, days))
	}
	return result != c.Not
}

func (h *Host) allHold(step *Step, conditions []*Condition, readings map[string]reading) bool {
	for _, c := range conditions {
		if !h.holds(step, c, readings) {
			return false
		}
	}
	return true
}
