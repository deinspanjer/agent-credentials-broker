//go:build studio

package webkit

/*
#include <stdlib.h>
#include "studio_window_darwin.h"
*/
import "C"

import (
	"slices"
	"strconv"
	"strings"
	"sync"
	"unsafe"

	"github.com/deinspanjer/agent-credentials-broker/internal/guide"
)

// StudioGuide describes a guide that relays no next action and reads no token.
type StudioGuide struct {
	Guide
	// StartScripts run in the guide's content world when each document of
	// the main frame starts, before the page's own scripts.
	StartScripts []string
}

// The same guide script runs with the outlines detached: even a
// layout-free element would otherwise change selectors like :last-child.
const guideStudioGuideCall = `
	const runGuidePage = guidePage;
	guidePage = async input => {
		const studio = globalThis.guideStudioState;
		if (!studio) return runGuidePage(input);
		studio.guideCalls = (studio.guideCalls ?? 0) + 1;
		studio.playOutline?.detach();
		studio.pickOutline?.detach();
		studio.selectOutline?.detach();
		for (const note of studio.pickNotes ?? []) note.detach();
		try {
			// A guide call starts synchronously. Leave the barrier off the
			// document for that lookup, never for an asynchronous fill.
			const shield = studio.pick?.shield;
			shield?.detach();
			let result;
			try {
				result = runGuidePage(input);
			} finally {
				if (shield && studio.pick?.shield === shield && !shield.attach()) studio.pick.finish(null);
			}
			return await result;
		} finally {
			if (--studio.guideCalls === 0) {
				studio.playOutline?.attach();
				studio.pickOutline?.attach();
				studio.selectOutline?.attach();
				for (const note of studio.pickNotes ?? []) note.attach();
			}
		}
	};
`

func openStudioGuide(g StudioGuide, open func(C.guide_open_options, *C.char)) *GuideWindow {
	host := guide.NewHost(g.Recipe, g.Values)
	host.NoRelay()
	var start *C.char
	if len(g.StartScripts) > 0 {
		start = C.CString(strings.Join(g.StartScripts, "\n;\n"))
		defer C.free(unsafe.Pointer(start))
	}
	g.Scripts = append(slices.Clone(g.Scripts), guideStudioGuideCall)
	return openGuide(g.Guide, host, func(options C.guide_open_options) {
		open(options, start)
	})
}

// Reload runs another version of the recipe, with the app's values, on the
// page that is loaded. The page does not navigate: the host reads it again
// with the new recipe's tables.
func (w *GuideWindow) Reload(recipe *guide.Recipe, values guide.Values) {
	w.apply(w.host.Reload(recipe, values))
	w.Run(`const state = globalThis.guideStudioState;
		if (state) {
			state.inspectEpoch = (state.inspectEpoch ?? 0) + 1;
			state.playOutline?.clear();
			if (state.pick?.purpose === "point") state.pick.finish(null);
		}
		return "";`, nil, func([]byte, bool) {})
}

func (w *GuideWindow) Seen() guide.Seen { return w.host.Seen() }

// LoadOpening starts the opening request in the current site's session.
func (w *GuideWindow) LoadOpening() bool {
	address := w.host.OpenAddress()
	return w.host.OnOrigin(address) && w.loadOpening(address)
}

func (w *GuideWindow) TrackPlay(playing bool) {
	w.host.TrackPlay(playing)
	w.showStrip()
}

func (w *GuideWindow) Expect(step string) {
	if w.host.Expect(step) {
		w.showStrip()
	}
}

func (w *GuideWindow) OfferStepRepair(revision uint64, step string, available bool) {
	w.mu.Lock()
	changed := !w.closed && w.page == revision && w.host.OfferStepRepair(step, available)
	w.mu.Unlock()
	if changed {
		w.showStrip()
	}
}

func (w *GuideWindow) TakePlayReads(through uint64) []guide.PlayRead {
	return w.host.TakePlayReads(through)
}

// PanelChanged asks the studio's left column to refresh its work.
func (w *GuideWindow) PanelChanged() {
	C.studio_panel_changed(C.uint64_t(w.id))
}

var (
	runsMu   sync.Mutex
	runsLast uint64
	runs     = map[uint64]func([]byte, bool){}
)

// Run runs body as an async function with the argument input in the
// guide's content world of the page view, for the guide studio. It runs
// only on a committed page whose address is HTTPS on the recipe's origin, on any
// path. done receives the function's result, which must be a string, or
// ok false.
func (w *GuideWindow) Run(body string, input []byte, done func(output []byte, ok bool)) {
	w.mu.Lock()
	closed, address, page := w.closed, w.url, w.page
	w.mu.Unlock()
	if closed || page == 0 || !w.host.OnOrigin(address) {
		done(nil, false)
		return
	}
	runsMu.Lock()
	runsLast++
	token := runsLast
	runs[token] = done
	runsMu.Unlock()
	w.observe("run", input)
	cBody := C.CString(body)
	cInput := C.CString(string(input))
	C.guide_run(C.uint64_t(w.id), C.uint64_t(token), C.uint64_t(page), cBody, cInput)
	C.free(unsafe.Pointer(cBody))
	C.free(unsafe.Pointer(cInput))
}

//export goGuideRun
func goGuideRun(token C.uint64_t, bytes unsafe.Pointer, length C.size_t, ok C.int) {
	runsMu.Lock()
	done := runs[uint64(token)]
	delete(runs, uint64(token))
	runsMu.Unlock()
	if done == nil {
		return
	}
	var output []byte
	if bytes != nil {
		output = C.GoBytes(bytes, C.int(length))
	}
	done(output, ok != 0)
}

// DocumentRevision identifies the committed page for a studio mark, including
// same-document navigation. Zero means no document is available to Run.
func (w *GuideWindow) DocumentRevision() uint64 {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.page
}

//export goStudioDocumentActivated
func goStudioDocumentActivated(id C.uint64_t) {
	if w := guideWindow(id); w != nil {
		// A provisional navigation temporarily prevents Run, so cancelling the
		// Go waiter alone cannot disarm a listener on a retained document.
		// Pass the revision so a new pick on this document is not cancelled.
		w.Run(`globalThis.guideStudioState?.activated?.(input); return "";`,
			[]byte(strconv.FormatUint(w.DocumentRevision(), 10)), func([]byte, bool) {})
	}
}
