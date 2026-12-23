//go:build studio

package guide

import "slices"

type studioMode struct {
	noRelay   bool
	reads     uint64
	discarded readDiscard
	playing   bool
	expected  string
	repair    bool
	playReads []PlayRead
}

func (h *Host) noteRead(discard readDiscard) {
	h.reads++
	h.discarded = discard
	h.keepPlayRead()
}

// PlayRead is the progress evidence an accepted read leaves behind, even
// when a navigation replaces the host's snapshot before the panel polls it.
type PlayRead struct {
	Number   uint64
	Document uint64
	Recipe   *Recipe
	Done     map[string]bool
}

func (h *Host) keepPlayRead() {
	if !h.playing || h.place != placePage || h.snap == nil || h.unsupported() || len(h.snap.states) != 0 {
		return
	}
	read := PlayRead{Number: h.reads, Document: h.document, Recipe: h.recipe, Done: make(map[string]bool, len(h.snap.steps))}
	for _, step := range h.recipe.Steps {
		if values, shown := h.snap.steps[step.ID]; shown {
			read.Done[step.ID] = h.done(step, values)
		}
	}
	h.playReads = append(h.playReads, read)
}

func (h *Host) TrackPlay(playing bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.playing, h.playReads = playing, nil
	h.expected = ""
	h.repair = false
	if playing && len(h.recipe.Steps) > 0 {
		h.expected = h.recipe.Steps[0].ID
	}
	if playing {
		clear(h.observedDone)
		if h.snap != nil {
			h.noteCompletion()
		}
	}
	h.keepPlayRead()
}

// Expect names the step that the active play expects. An empty ID means that
// the play has reached the end.
func (h *Host) Expect(id string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.expected == id {
		return false
	}
	h.expected = id
	h.repair = false
	return true
}

// OfferStepRepair tells the strip when the panel offers selection for
// the step the play expects on the active document.
func (h *Host) OfferStepRepair(id string, available bool) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	offer := h.playing && id == h.expected && available
	if offer == h.repair {
		return false
	}
	h.repair = offer
	return true
}

func (h *Host) clearStudioStepRepair() { h.repair = false }

func (h *Host) studioOffersStepRepair(id string) bool {
	return h.noRelay && h.playing && h.expected == id && h.repair
}

func (h *Host) studioExpected() (int, bool) {
	return slices.IndexFunc(h.recipe.Steps, func(step *Step) bool { return step.ID == h.expected }), h.playing
}

func (h *Host) TakePlayReads(through uint64) []PlayRead {
	h.mu.Lock()
	defer h.mu.Unlock()
	n := 0
	for n < len(h.playReads) && h.playReads[n].Number <= through {
		n++
	}
	reads := h.playReads[:n:n]
	if n == len(h.playReads) {
		h.playReads = nil
	} else {
		h.playReads = h.playReads[n:]
	}
	return reads
}

// NoRelay puts the host in the guide studio's mode: the strip relays no
// next action and reads no token. Where the guide would offer either, the
// strip tells the developer to act on the page.
func (h *Host) NoRelay() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.noRelay = true
}

// Reload runs another version of the recipe, with the app's values, on the
// page that is loaded, for the guide studio's live reload. The host
// forgets what it read and what was in flight, and reads the page again;
// the page does not navigate.
func (h *Host) Reload(recipe *Recipe, values Values) Effect {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.values = values
	h.clearStudioStepRepair()
	h.setRecipe(recipe)
	h.pending, h.run, h.snap = nil, nil, nil
	h.stopped, h.failedRelay, h.relayed, h.mismatch, h.tokenFailed = nil, "", "", false, false
	if h.address != "" {
		h.place = h.placeOf(h.address)
	}
	if h.place != placePage || h.held != nil {
		return Effect{}
	}
	return Effect{Call: h.call("read", nil, nil)}
}

// NextAction returns the index of the current step when the guide would
// offer its next action now, or -1.
func (h *Host) NextAction() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, offer := h.guideStrip(); offer == offerNext {
		return h.current()
	}
	return -1
}

// OnOrigin reports whether address is on the recipe's HTTPS origin,
// including paths outside its routes.
func (h *Host) OnOrigin(address string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.placeOf(address) != placeOutside
}

func (h *Host) studioOpenAddress() (string, bool) {
	if h.noRelay && h.recipe.Open == "" && h.origin != "" {
		return h.origin + "/", true
	}
	return h.recipe.Open, h.noRelay && len(h.recipe.Routes) == 0
}

func (h *Host) studioRepairsFill(stop *FillStop) bool { return h.noRelay && stop.Repairable() }

func (h *Host) studioEmptyStrip() (Strip, bool) {
	if !h.noRelay || len(h.recipe.Steps) != 0 || (h.place != placeElsewhere && h.place != placePage) {
		return Strip{}, false
	}
	if h.place == placePage && len(h.recipe.States) != 0 {
		return Strip{}, false // The page can still show a complete interruption.
	}
	status := "This guide has no steps yet."
	if h.recipe.Name == "" {
		status = "No guide yet."
	}
	return Strip{Title: h.recipe.Title, Status: status}, true
}

const (
	textNoRelay = "The studio leaves this click to you."
	textNoToken = "The studio reads no token. Delete the token at the provider when the recipe is saved."
)

func (h *Host) studioRelayStrip(s Strip, offer int) Strip {
	if h.noRelay && offer != offerNone {
		// The studio leaves the click, or the copy, to the developer.
		if offer == offerNext {
			s.Status = "Press " + s.Button + " on the page. " + textNoRelay
		} else {
			s.Status = textNoToken
		}
		s.Button, s.Copied = "", false
	}
	return s
}
