package guide

import (
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"strings"
)

const (
	ButtonOpenPage = "Open the token page"
	stayAfterForm  = "If this page shows your new token or asks you to confirm something, stay on it."
	signInFirst    = "If you are asked to sign in or confirm that it's you, do that first."
	signInAndOpen  = "If the token page doesn't open after that, open it here:"
	reopenForm     = "To start again with a new form, open the token page:"
	openFailed     = "The token page didn't open. Check your connection."
	openRetry      = "The token page didn't open. Check your connection, then try again."
)

type openingPage struct {
	reached bool
	steps   map[string]bool
}

type lastForm struct {
	address   string
	document  uint64
	steps     []string
	hasAction bool
	openField bool
	stopped   bool
	sent      bool
	relayed   bool
}

func (h *Host) keepOpeningSteps(recipe *Recipe) {
	if h.recipe == nil {
		return
	}
	if h.recipe.Open != recipe.Open {
		h.opening = openingPage{}
		return
	}
	for _, old := range h.recipe.Steps {
		i := slices.IndexFunc(recipe.Steps, func(step *Step) bool { return step.ID == old.ID })
		if i < 0 || !reflect.DeepEqual(recipe.Steps[i].Recognize, old.Recognize) {
			delete(h.opening.steps, old.ID)
		}
	}
}

func (h *Host) atOpeningPage() bool {
	return pageAtOpeningAddress(h.address, h.recipeOpenAddress())
}

func pageAtOpeningAddress(address, opening string) bool {
	page, err := url.Parse(address)
	if err != nil || strings.Contains(address, "#") {
		return false
	}
	start, err := url.Parse(opening)
	if origin := HTTPSOrigin(page); err != nil || origin == "" || origin != HTTPSOrigin(start) {
		return false
	}
	// Compare path segments so different spellings of an escape can match
	// without equating an escaped slash with a path separator.
	path := func(u *url.URL) []string {
		escaped := u.EscapedPath()
		if escaped == "" {
			escaped = "/"
		}
		segments := strings.Split(escaped, "/")
		for i, part := range segments {
			segments[i], _ = url.PathUnescape(part)
		}
		return segments
	}
	if !slices.Equal(path(page), path(start)) {
		return false
	}
	query, err := url.ParseQuery(page.RawQuery)
	if err != nil {
		return false
	}
	presets := start.Query()
	for key, values := range query {
		if !slices.Equal(values, presets[key]) {
			return false
		}
	}
	return true
}

func (h *Host) noteStepPage() {
	if len(h.snap.steps) == 0 || len(h.snap.states) != 0 || h.unsupported() {
		return
	}
	atOpening := h.atOpeningPage()
	if atOpening {
		h.opening.reached = true
		if h.opening.steps == nil {
			h.opening.steps = make(map[string]bool)
		}
	}
	form := lastForm{address: h.address, document: h.document}
	for _, step := range h.recipe.Steps {
		if _, shown := h.snap.steps[step.ID]; !shown {
			continue
		}
		form.steps = append(form.steps, step.ID)
		form.hasAction = form.hasAction || len(step.Fill) > 0 || step.Next != nil || step.Token != nil
		form.openField = form.openField || len(h.pendingFills(step)) > 0
		form.relayed = form.relayed || h.relayed == step.ID
		if atOpening {
			h.opening.steps[step.ID] = true
		}
	}
	form.stopped = h.stopped != nil
	h.form = form
}

// FormSubmitted records WebKit's main-frame submission while a step's
// document is still active.
func (h *Host) FormSubmitted(address string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if address != "" && h.form.address == address {
		h.form.sent = true
	}
}

func (h *Host) formMayHaveBeenSent() bool {
	moved := h.form.document != h.document || h.form.address != h.address
	return h.form.hasAction && (h.form.sent || h.form.relayed ||
		moved && (!h.form.openField || h.form.stopped || h.place == placePage))
}

func (h *Host) nextStep() int {
	if next, playing := h.studioExpected(); playing {
		return next
	}
	return slices.IndexFunc(h.steps, func(step StepView) bool { return step.Status != StatusDone })
}

func (h *Host) offerOpeningPage(s *Strip) {
	next := h.nextStep()
	if next < 0 {
		switch {
		case h.address == "":
			s.Status = "The page didn't open. Check your connection."
		case len(h.recipe.Steps) == 0 && h.place == placeOutside:
			s.Status = "The guide does nothing on this site. It goes on when you are back on " + strings.TrimPrefix(h.origin, "https://") + "."
		case len(h.recipe.Steps) == 0:
			s.Status = textNoStep
		case !slices.Contains(h.observedDone, false):
			s.Status = "Every step of this guide is done."
		default:
			s.Status = "The guide's last step is done."
		}
		return
	}
	step := h.recipe.Steps[next]
	hasOpening := h.recipe.Open != ""
	known := hasOpening && (next == 0 || h.opening.steps[step.ID])
	nextLine := "Next is step " + strconv.Itoa(next+1) + ", “" + step.Label + "”"
	switch {
	case h.address == "":
		s.Status = "The page didn't open. Check your connection."
		s.OpenButton = known
	case h.formMayHaveBeenSent():
		s.Status = stayAfterForm
		if !known {
			s.Status = nextLine + ". " + s.Status
		}
		if hasOpening {
			s.Status += " " + reopenForm
			s.OpenLink = true
		}
	case h.place == placeOutside:
		s.Status = "The guide does nothing on this site."
		if known {
			s.Status += " " + signInFirst + " " + signInAndOpen
			s.OpenLink = true
		} else {
			s.Status += " It goes on when you are back on " + strings.TrimPrefix(h.origin, "https://") + "."
		}
	case h.atOpeningPage():
		if !h.opening.reached {
			s.Status = "The guide sees none of its steps on this page. " + signInFirst
			break
		}
		s.Status = "The guide can't find step " + strconv.Itoa(next+1) + ", “" + step.Label + "”, on this page."
		switch {
		case h.studioOffersStepRepair(step.ID):
			s.Status += " Repair it in the panel."
		case step.ByHand != "":
			s.Status += " " + step.ByHand
		}
	case known && !h.opening.reached:
		s.Status = "If this page asks you to sign in or confirm that it's you, do that first. " + signInAndOpen
		s.OpenLink = true
	case known:
		s.Status = nextLine + ", on the token page."
		s.OpenButton = true
	default:
		s.Status = nextLine + ". " + stepPageAdvice(step)
	}
	if s.OpenButton {
		s.Button = ButtonOpenPage
		if h.loadFailed || h.address == "" {
			s.Status = openRetry
		}
	} else if h.loadFailed && h.address != "" {
		s.Status = openFailed + " " + s.Status
	}
}

func stepPageAdvice(step *Step) string {
	var names []string
	for _, field := range step.Fill[:min(3, len(step.Fill))] {
		names = append(names, field.Label)
	}
	if len(names) != 0 {
		return "Go on to the page that has " + strings.Join(names, ", ") + "."
	}
	if step.Next != nil {
		return "Go on to the page that has the " + step.Next.Label + " button."
	}
	return "Go on to the page that shows it."
}
