//go:build studio

package studio

import (
	"encoding/json"
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/deinspanjer/agent-credentials-broker/internal/guide"
)

type pageDocument struct {
	address  string
	revision uint64
}

type pageSource struct {
	pageDocument
	recipe *guide.Recipe
	play   *playState
}

type pageWatchState struct {
	source      pageSource
	report      *pageReport
	markers     map[*guide.Step]playMarker
	play        *playState
	notified    *playView
	values      guide.Values
	startPage   chan struct{}
	pageStarted bool
	point       *pointSession
	handles     pointHandles
	repaired    map[pointKey]savedPoint
}

// Called under workWindows.mu by Take in and the guide's file watch.
func (w *workWindow) replaceRecipe(work Work, outline *outline, takenIn bool) {
	if w.point != nil {
		w.point.pending.finish(nil, false)
	}
	var before []*guide.Step
	if w.play != nil {
		if window, ok := w.window.(playWindow); ok {
			seen := window.Seen()
			w.play.readProgress(w.recipe, seen.Document, window.TakePlayReads(seen.Reads))
		}
		before = w.outlineSteps()
	}
	w.recipe = work.Recipe
	w.handles = pointHandles{}
	if len(w.repaired) != 0 {
		for key, repair := range w.repaired {
			i := slices.IndexFunc(w.recipe.Steps, func(step *guide.Step) bool { return step.ID == key.step })
			if i < 0 || len(locatorPlaces(w.recipe.Steps[i], repair.locator, work.Values)) == 0 {
				delete(w.repaired, key)
			}
		}
	}
	w.view.outline = outline
	w.view.Failures, w.view.Runs = work.failures, len(work.Recipe.Steps) != 0
	w.setPageValues(work.Values)
	if w.play != nil {
		steps := w.outlineSteps()
		if takenIn {
			w.play.recheckEdited(before, steps)
		}
		w.play.keep(steps)
		w.play.read = playObservation{}
		if window, ok := w.window.(playWindow); ok {
			w.expectStep(window)
		}
	}
}

func (w *workWindow) outlineSteps() []*guide.Step {
	if w.view.outline != nil && w.view.recipeSteps != nil {
		return w.view.recipeSteps
	}
	return w.recipe.Steps
}

func (w *workWindow) setPageValues(values guide.Values) {
	w.values = values
	if w.startPage == nil {
		w.startPage = make(chan struct{})
	}
	if !w.pageStarted && w.recipe != nil && len(w.recipe.Steps) > 0 {
		close(w.startPage)
		w.pageStarted = true
	}
}

// Called with workWindows.mu held, as the rest of the work view is copied.
func (w *workWindow) pageAt(address string) pageView {
	if !w.view.Runs {
		return pageView{}
	}
	doc := pageDocument{address, w.window.DocumentRevision()}
	source := pageSource{doc, w.recipe, w.play}
	view := pageView{Page: w.reportAt(source), Play: w.playAt(source)}
	if w.play != nil && w.play.read.source == source && w.play.read.line != "" && view.Page.Line != w.play.read.line {
		view.Page = &pageReport{Line: w.play.read.line, State: w.play.read.place}
	}
	return view
}

func (w *workWindow) reportAt(source pageSource) *pageReport {
	if source.revision == 0 {
		if window, ok := w.window.(pageWindow); ok && window.Seen().Place == "noDocument" {
			return &pageReport{Line: pageNotLoaded, State: "unavailable"}
		}
		return &pageReport{Line: pageLoading, State: "loading"}
	}
	if source.address != "" && !onPageOrigin(source.address, source.recipe.Origin) {
		return &pageReport{Line: pageOutside, State: "outside"}
	}
	if w.source.pageDocument == source.pageDocument && w.source.recipe == source.recipe && w.report != nil {
		return w.report
	}
	return &pageReport{Line: pageLoading, State: "loading"}
}

func (w *workWindow) playAt(source pageSource) *playView {
	if w.play == nil || !w.view.Runs {
		return nil
	}
	var read *playObservation
	if w.play.read.source == source {
		read = &w.play.read
	}
	var markers map[*guide.Step]playMarker
	if w.source == source {
		markers = w.markers
	}
	view := w.play.view(w.recipe, w.outlineSteps(), read, markers)
	if read != nil && read.onRoute {
		if view.Marker != nil {
			w.offerMarkerPoint(view.Marker)
		}
		for i := range view.PassedOver {
			w.offerMarkerPoint(&view.PassedOver[i])
		}
	}
	return view
}

func onPageOrigin(address, origin string) bool {
	u, err := url.Parse(address)
	return err == nil && guide.HTTPSOrigin(u) == origin
}

func (s library) show(work Work, outline *outline, watchFile func(<-chan struct{}, *workWindow)) error {
	return s.windows.show(work, outline, func(stop <-chan struct{}, current *workWindow) {
		var file sync.WaitGroup
		if watchFile != nil {
			file.Add(1)
			go func() {
				defer file.Done()
				watchFile(stop, current)
			}()
		}
		if window, ok := current.window.(pageWindow); ok {
			s.watchPage(stop, current, window)
		}
		file.Wait()
	})
}

type pageSample struct {
	source   pageSource
	seen     guide.Seen
	values   guide.Values
	personal []Personal
	expected *guide.Step
}

// A reload holds tools.mu while applying the recipe to the host. A sample
// must pair that recipe with a reading from that same host.
func (s library) samplePage(current *workWindow, window pageWindow) (pageSample, bool) {
	if !s.tools.mu.TryLock() {
		return pageSample{}, false
	}
	defer s.tools.mu.Unlock()
	s.windows.mu.Lock()
	defer s.windows.mu.Unlock()
	if s.windows.current() != current || current.closeRequested {
		return pageSample{}, false
	}
	doc := pageDocument{revision: window.DocumentRevision(), address: window.Address()}
	seen := window.Seen()
	if doc.revision != window.DocumentRevision() || doc.address != window.Address() {
		return pageSample{}, false
	}
	sample := pageSample{
		source: pageSource{doc, current.recipe, current.play}, seen: seen, values: current.values,
		personal: s.tools.personal(current.view.Site),
	}
	if current.play != nil {
		var reads []guide.PlayRead
		if window, ok := window.(playWindow); ok {
			reads = window.TakePlayReads(seen.Reads)
		}
		playSeen := seen
		if doc.revision != 0 && doc.address != "" && !onPageOrigin(doc.address, current.recipe.Origin) {
			afterForm := playSeen.AfterForm
			playSeen = guide.Seen{Reads: seen.Reads, Document: seen.Document, Place: "outside", Current: -1}
			playSeen.AfterForm = afterForm
		}
		current.play.observe(sample.source, playSeen, reads)
		if window, ok := window.(playWindow); ok {
			current.expectStep(window)
		}
		if index := current.play.expected(current.recipe); index >= 0 {
			sample.expected = current.recipe.Steps[index]
		}
	}
	return sample, true
}

type pageFlight struct {
	source pageSource
	plan   pagePlan
	done   chan []byte
	data   []byte
	ready  bool
}

func (s library) watchPage(stop <-chan struct{}, current *workWindow, window pageWindow) {
	select {
	case <-stop:
		return
	case <-current.startPage:
	}
	var last pageSource
	var reads uint64
	var place string
	var lastStop guide.FillStop
	var lastCanFill bool
	var flight *pageFlight
	tick := s.windows.after(500 * time.Millisecond)
	for {
		var done <-chan []byte
		if flight != nil && !flight.ready {
			done = flight.done
		}
		select {
		case <-stop:
			return
		case data := <-done:
			flight.data, flight.ready = data, true
		case <-tick:
			tick = nil
		}
		sample, sampled := s.samplePage(current, window)
		if sampled {
			source := sample.source
			var stop guide.FillStop
			if sample.seen.FillStop != nil {
				stop = *sample.seen.FillStop
			}
			if flight != nil && flight.pageChanged(source) {
				flight = nil // WebKit may never answer on a replaced document.
			}
			if flight != nil && flight.ready {
				if source == flight.source && stop == flight.plan.fillStop && sample.seen.CanFill == flight.plan.canFill {
					probes := inspectReply(flight.data, flight.plan.probes, sample.personal)
					var markers map[*guide.Step]playMarker
					if source.play != nil {
						markers = flight.plan.playMarkers(source.recipe, probes, sample.personal, sample.values)
					}
					s.publishPage(current, source, flight.plan.report(probes, sample.personal), markers, sample.personal)
				}
				flight = nil
			}
			if flight == nil && (source != last || sample.seen.Reads != reads || sample.seen.Place != place || stop != lastStop || sample.seen.CanFill != lastCanFill) {
				var sent bool
				flight, sent = s.inspectPage(current, window, sample)
				if sent {
					last, reads, place, lastStop, lastCanFill = source, sample.seen.Reads, sample.seen.Place, stop, sample.seen.CanFill
				}
			}
		}
		if tick == nil {
			tick = s.windows.after(500 * time.Millisecond)
		}
	}
}

func (f *pageFlight) pageChanged(source pageSource) bool {
	return f.source.pageDocument != source.pageDocument
}

func (s library) inspectPage(current *workWindow, window pageWindow, sample pageSample) (*pageFlight, bool) {
	source := sample.source
	if len(source.recipe.Steps) == 0 {
		return nil, true
	}
	if source.revision == 0 {
		line, state := pageLoading, "loading"
		if sample.seen.Place == "noDocument" {
			line, state = pageNotLoaded, "unavailable"
		}
		s.publishPage(current, source, &pageReport{Line: line, State: state}, nil, nil)
		return nil, true
	}
	if source.address != "" && !onPageOrigin(source.address, source.recipe.Origin) {
		s.publishPage(current, source, &pageReport{Line: pageOutside, State: "outside"}, nil, nil)
		return nil, true
	}
	plan := planPage(source.recipe, sample.seen, sample.values, sample.personal, sample.expected)
	// Enqueue under the same lock as Reload. A sample taken before a
	// reload must not enqueue a call after that reload clears its outlines.
	if !s.tools.mu.TryLock() {
		return nil, false
	}
	defer s.tools.mu.Unlock()
	s.windows.mu.Lock()
	active := s.windows.current() == current && !current.closeRequested && current.recipe == source.recipe && current.play == source.play &&
		window.DocumentRevision() == source.revision && window.Address() == source.address
	s.windows.mu.Unlock()
	if !active {
		return nil, false
	}
	outline := plan.outline
	if pick := s.tools.pick; pick != nil && pick.work == current && pick.current() {
		select {
		case <-pick.done:
		default:
			outline = []string{}
		}
	}
	input, _ := json.Marshal(inspectRequest{
		Call: "inspect", Origin: source.recipe.Origin, Address: source.address,
		Revision: strconv.FormatUint(source.revision, 10), Personal: sample.personal, Probes: plan.probes, Outline: outline,
	})
	f := &pageFlight{source: source, plan: plan, done: make(chan []byte, 1)}
	done := f.done
	window.Run(CallBody(), input, func(data []byte, ok bool) {
		if !ok {
			data = nil
		}
		done <- data
	})
	return f, true
}

func (s library) publishPage(current *workWindow, source pageSource, report *pageReport, markers map[*guide.Step]playMarker, personal []Personal) {
	s.windows.mu.Lock()
	if s.windows.current() != current || current.closeRequested || current.recipe != source.recipe || current.play != source.play ||
		current.window.DocumentRevision() != source.revision || current.window.Address() != source.address {
		s.windows.mu.Unlock()
		return
	}
	// A later host read can change the shown step while an inspect of the
	// same document is in flight. Keep its old parts out of the new view.
	if current.play != nil && current.play.read.line != "" && report.Line != current.play.read.line {
		s.windows.mu.Unlock()
		return
	}
	before := current.reportAt(source)
	if report.step != nil {
		report.Step = slices.IndexFunc(current.outlineSteps(), func(step *guide.Step) bool { return step.ID == report.step.ID }) + 1
	}
	current.offerPoints(report)
	current.showRepairDetails(report, personal)
	current.source, current.report, current.markers = source, report, markers
	play := current.playAt(source)
	if window, ok := current.window.(playWindow); ok && play != nil {
		id, offered := "", false
		if marker := play.Marker; marker != nil && marker.Step == play.Expects && marker.target != nil {
			id, offered = marker.target.ID, marker.Point != ""
		}
		window.OfferStepRepair(source.revision, id, offered)
	}
	changed := !reflect.DeepEqual(before, report) || !reflect.DeepEqual(current.notified, play)
	current.notified = play
	s.windows.mu.Unlock()
	if changed {
		current.window.PanelChanged()
	}
}
