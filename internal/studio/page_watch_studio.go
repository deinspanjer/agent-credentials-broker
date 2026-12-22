//go:build studio

package studio

import (
	"encoding/json"
	"net/url"
	"reflect"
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
}

type pageWatchState struct {
	source      pageSource
	report      *pageReport
	values      guide.Values
	startPage   chan struct{}
	pageStarted bool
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
	if w.source == (pageSource{doc, w.recipe}) && w.report != nil {
		return pageView{Page: w.report}
	}
	line := pageLoading
	if address != "" && !onPageOrigin(address, w.recipe.Origin) {
		line = pageOutside
	}
	return pageView{Page: &pageReport{Line: line}}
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
	return pageSample{
		source: pageSource{doc, current.recipe}, seen: seen, values: current.values,
		personal: s.tools.personal(current.view.Site),
	}, true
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
			if flight != nil && flight.pageChanged(source) {
				flight = nil // WebKit may never answer on a replaced document.
			}
			if flight != nil && flight.ready {
				if source == flight.source {
					probes := inspectReply(flight.data, flight.plan.probes, sample.personal)
					s.publishPage(current, source, flight.plan.report(probes, sample.personal))
				}
				flight = nil
			}
			if flight == nil && (source != last || sample.seen.Reads != reads) {
				var sent bool
				flight, sent = s.inspectPage(current, window, sample)
				if sent {
					last, reads = source, sample.seen.Reads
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
	if source.address != "" && !onPageOrigin(source.address, source.recipe.Origin) {
		s.publishPage(current, source, &pageReport{Line: pageOutside})
		return nil, true
	}
	if source.revision == 0 {
		s.publishPage(current, source, &pageReport{Line: pageLoading})
		return nil, true
	}
	plan := planPage(source.recipe, sample.seen, sample.values, sample.personal)
	input, _ := json.Marshal(inspectRequest{
		Call: "inspect", Origin: source.recipe.Origin, Address: source.address,
		Revision: strconv.FormatUint(source.revision, 10), Personal: sample.personal, Probes: plan.probes, Outline: plan.outline,
	})
	// Enqueue under the same lock as Reload. A sample taken before a
	// reload must not enqueue a call after that reload clears its outlines.
	if !s.tools.mu.TryLock() {
		return nil, false
	}
	defer s.tools.mu.Unlock()
	s.windows.mu.Lock()
	active := s.windows.current() == current && !current.closeRequested && current.recipe == source.recipe &&
		window.DocumentRevision() == source.revision && window.Address() == source.address
	s.windows.mu.Unlock()
	if !active {
		return nil, false
	}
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

func (s library) publishPage(current *workWindow, source pageSource, report *pageReport) {
	s.windows.mu.Lock()
	if s.windows.current() != current || current.closeRequested || current.recipe != source.recipe ||
		current.window.DocumentRevision() != source.revision || current.window.Address() != source.address {
		s.windows.mu.Unlock()
		return
	}
	before := current.pageAt(source.address).Page
	current.source, current.report = source, report
	s.windows.mu.Unlock()
	if !reflect.DeepEqual(before, report) {
		current.window.PanelChanged()
	}
}
