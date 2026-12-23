package webkit

/*
#cgo CFLAGS: -fobjc-arc
#cgo LDFLAGS: -framework AppKit -framework WebKit -framework Network -framework Security
#include <stdlib.h>
#include <string.h>
#include "guide_darwin.h"
*/
import "C"

import (
	"embed"
	"encoding/json"
	"io/fs"
	"mime"
	"path"
	"sync"
	"unsafe"

	"github.com/deinspanjer/agent-credentials-broker/internal/guide"
)

//go:embed strip
var stripFiles embed.FS

// Guide describes one guide window: a strip of the broker's own above the
// provider's page.
type Guide struct {
	// Recipe is the parsed recipe that the guide runs.
	Recipe *guide.Recipe
	// Values are the app's values that the guide fills in.
	Values guide.Values
	// Scripts run in the guide's content world, in order, before each call
	// of the page script, and only on the recipe's pages. The configuration
	// app passes only guide.PageScript.
	Scripts []string
	// OnClose runs once, on its own goroutine, after the window closed.
	OnClose func(guide.Outcome)
	// For tests.
	hidden  bool
	anchor  []byte                         // the one server certificate (DER) to trust
	proxy   int                            // an HTTP CONNECT proxy port on 127.0.0.1
	observe func(kind string, data []byte) // each call, result, and strip state
}

// GuideWindow is an open guide window.
type GuideWindow struct {
	id     uint64
	host   *guide.Host
	guide  Guide
	body   string
	mu     sync.Mutex
	url    string
	page   uint64 // the active document's revision; zero when unavailable
	closed bool
}

var (
	guidesMu sync.Mutex
	guides   = map[uint64]*GuideWindow{}
	lastID   uint64
)

// OpenGuide opens a guide window on the recipe's opening address. The app's
// event loop must be running.
func OpenGuide(g Guide) *GuideWindow {
	return openGuide(g, guide.NewHost(g.Recipe, g.Values), func(options C.guide_open_options) {
		C.guide_open(options)
	})
}

func openGuide(g Guide, host *guide.Host, open func(C.guide_open_options)) *GuideWindow {
	guidesMu.Lock()
	lastID++
	w := &GuideWindow{id: lastID, guide: g, host: host, body: guide.CallBody(g.Scripts)}
	guides[w.id] = w
	guidesMu.Unlock()

	title := C.CString(g.Recipe.Title)
	defer C.free(unsafe.Pointer(title))
	address := C.CString(w.host.OpenAddress())
	defer C.free(unsafe.Pointer(address))
	var anchor unsafe.Pointer
	if len(g.anchor) > 0 {
		anchor = C.CBytes(g.anchor)
		defer C.free(anchor)
	}
	visible := C.int(1)
	if g.hidden {
		visible = 0
	}
	open(C.guide_open_options{
		id: C.uint64_t(w.id), title: title, url: address, visible: visible,
		anchor: anchor, anchorLength: C.size_t(len(g.anchor)), proxyPort: C.int(g.proxy),
	})
	return w
}

// Host returns the window's host.
func (w *GuideWindow) Host() *guide.Host { return w.host }

// Address returns the page's address as last reported.
func (w *GuideWindow) Address() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.url
}

// Close closes the window. A call in flight is discarded.
func (w *GuideWindow) Close() {
	C.guide_close(C.uint64_t(w.id))
}

// Closed reports whether the guide's native views have been closed.
func (w *GuideWindow) Closed() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.closed
}

func guideWindow(id C.uint64_t) *GuideWindow {
	guidesMu.Lock()
	defer guidesMu.Unlock()
	return guides[uint64(id)]
}

func (w *GuideWindow) observe(kind string, data []byte) {
	if w.guide.observe != nil {
		w.guide.observe(kind, data)
	}
}

// apply runs an effect of the host, then shows the strip.
func (w *GuideWindow) apply(effect guide.Effect) {
	if w.Closed() {
		return
	}
	if effect.Close {
		w.Close()
		return
	}
	if effect.Open {
		w.loadOpening(w.host.OpenAddress())
		return
	}
	if call := effect.Call; call != nil {
		body := C.CString(w.body)
		input := C.CString(string(call.Input))
		C.guide_call(C.uint64_t(w.id), C.uint64_t(call.Seq), body, input)
		C.free(unsafe.Pointer(body))
		C.free(unsafe.Pointer(input))
	}
	w.showStrip()
}

func (w *GuideWindow) loadOpening(address string) bool {
	text := C.CString(address)
	defer C.free(unsafe.Pointer(text))
	return C.guide_load_opening(C.uint64_t(w.id), text) != 0
}

//export goGuideCanCall
func goGuideCanCall(id, seq C.uint64_t, address *C.char, input *C.char) C.int {
	w := guideWindow(id)
	url := C.GoString(address)
	if w == nil || !w.host.CanCall(uint64(seq), url) {
		return 0
	}
	if w.guide.observe != nil {
		w.observe("call", []byte(w.body+"\n"+C.GoString(input)))
		w.observe("call-at", []byte(url))
	}
	return 1
}

func (w *GuideWindow) showStrip() {
	state, err := json.Marshal(w.host.Strip())
	if err != nil {
		return
	}
	w.observe("strip", state)
	text := C.CString(string(state))
	defer C.free(unsafe.Pointer(text))
	C.guide_strip(C.uint64_t(w.id), text)
}

//export goGuideNavigated
func goGuideNavigated(id C.uint64_t, bytes unsafe.Pointer, length C.size_t) {
	if w := guideWindow(id); w != nil {
		address := C.GoStringN((*C.char)(bytes), C.int(length))
		w.mu.Lock()
		w.url = address
		w.page = 0
		w.mu.Unlock()
		w.observe("navigated", []byte(address))
		w.host.Loading()
		w.showStrip()
	}
}

//export goGuideLoading
func goGuideLoading(id C.uint64_t) {
	if w := guideWindow(id); w != nil {
		w.mu.Lock()
		w.page = 0
		w.mu.Unlock()
		w.host.Loading()
		w.showStrip()
	}
}

//export goGuideDocument
func goGuideDocument(id, page, document C.uint64_t, address *C.char, event C.guide_document_event) {
	if w := guideWindow(id); w != nil {
		url := C.GoString(address)
		w.mu.Lock()
		changed := w.page != uint64(page) || w.url != url
		w.url, w.page = url, uint64(page)
		w.mu.Unlock()
		if changed || page == 0 {
			w.observe("document", []byte(url))
			switch event {
			case C.GuideOpeningArrived:
				w.host.OpeningArrived(url, uint64(document))
			case C.GuideOpeningFailed:
				w.host.OpeningFailed(url, uint64(document))
			default:
				w.host.Navigated(url, uint64(document))
			}
		}
		w.apply(w.host.Tick())
	}
}

//export goGuideFormSubmitted
func goGuideFormSubmitted(id C.uint64_t, address *C.char) {
	if w := guideWindow(id); w != nil {
		w.host.FormSubmitted(C.GoString(address))
	}
}

//export goGuideTick
func goGuideTick(id C.uint64_t) {
	if w := guideWindow(id); w != nil {
		w.apply(w.host.Tick())
		w.observe("tick", nil)
	}
}

//export goGuideResult
func goGuideResult(id C.uint64_t, seq C.uint64_t, bytes unsafe.Pointer, length C.size_t, ok C.int) {
	w := guideWindow(id)
	if w == nil {
		return
	}
	var output []byte
	if bytes != nil {
		output = C.GoBytes(bytes, C.int(length))
	}
	effect := w.host.Result(uint64(seq), output, ok != 0)
	if w.guide.observe != nil && !w.host.Held() {
		w.observe("result", output)
	}
	clear(output)
	w.apply(effect)
}

// goGuideStrip takes a command from the guide's strip.
//
//export goGuideStrip
func goGuideStrip(id C.uint64_t, bytes unsafe.Pointer, length C.size_t) {
	w := guideWindow(id)
	if w == nil {
		return
	}
	var message struct {
		Command string `json:"command"`
	}
	if !strictJSON(C.GoBytes(bytes, C.int(length)), &message) {
		return
	}
	switch message.Command {
	case "ready":
		w.showStrip()
	case "press":
		w.apply(w.host.Press())
	case "open":
		w.apply(w.host.OpenTokenPage())
	case "copied":
		w.apply(w.host.Copied())
	}
}

//export goGuideClosed
func goGuideClosed(id C.uint64_t) {
	w := guideWindow(id)
	if w == nil {
		return
	}
	guidesMu.Lock()
	delete(guides, w.id)
	guidesMu.Unlock()
	w.mu.Lock()
	w.closed = true
	w.mu.Unlock()
	outcome := w.host.End()
	if w.guide.OnClose != nil {
		go w.guide.OnClose(outcome)
	} else {
		outcome.Token.Clear()
	}
}

// goGuideAsset reads one strip file. The caller frees *bytes and *mime.
//
//export goGuideAsset
func goGuideAsset(name *C.char, bytes *unsafe.Pointer, length *C.size_t, mimeType **C.char) C.int {
	file := C.GoString(name)
	if !fs.ValidPath(file) {
		return 0
	}
	return readGuideAsset(stripFiles, path.Join("strip", file), bytes, length, mimeType)
}

func readGuideAsset(files fs.FS, file string, bytes *unsafe.Pointer, length *C.size_t, mimeType **C.char) C.int {
	data, err := fs.ReadFile(files, file)
	if err != nil {
		return 0
	}
	kind := mime.TypeByExtension(path.Ext(file))
	if kind == "" {
		kind = "application/octet-stream"
	}
	*bytes = C.malloc(C.size_t(len(data)) + 1)
	if len(data) > 0 {
		C.memcpy(*bytes, unsafe.Pointer(&data[0]), C.size_t(len(data)))
	}
	*length = C.size_t(len(data))
	*mimeType = C.CString(kind)
	return 1
}
