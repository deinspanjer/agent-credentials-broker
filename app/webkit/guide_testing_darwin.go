package webkit

/*
#include <stdlib.h>
#include "guide_darwin.h"
*/
import "C"

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"io"
	"os"
	"sync"
	"unsafe"
)

// The helpers in this file serve the package's tests. cgo is not allowed in
// test files, so they live here; the app calls none of them.

func strictJSON(data []byte, v any) bool {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	return decoder.Decode(v) == nil && decoder.Decode(&struct{}{}) == io.EOF
}

// runForTests runs the tests on another goroutine while the main thread
// runs the AppKit event loop, then exits with their code.
func runForTests(run func() int) {
	go func() { os.Exit(run()) }()
	C.guide_test_loop()
}

var (
	evalMu    sync.Mutex
	evalLast  uint64
	evalWaits = map[uint64]chan string{}
)

func evalWait() (uint64, chan string) {
	evalMu.Lock()
	defer evalMu.Unlock()
	evalLast++
	done := make(chan string, 1)
	evalWaits[evalLast] = done
	return evalLast, done
}

//export goGuideEval
func goGuideEval(token C.uint64_t, bytes unsafe.Pointer, length C.size_t) {
	evalMu.Lock()
	done := evalWaits[uint64(token)]
	delete(evalWaits, uint64(token))
	evalMu.Unlock()
	if done != nil {
		done <- C.GoStringN((*C.char)(bytes), C.int(length))
	}
}

// evalPage runs js as an async function body in the page world of the
// window's page view and returns its result as text.
func evalPage(w *GuideWindow, js string) chan string { return evalView(w, js, 0) }

// evalStrip does the same in the strip view.
func evalStrip(w *GuideWindow, js string) chan string { return evalView(w, js, 1) }

func evalView(w *GuideWindow, js string, strip C.int) chan string {
	token, done := evalWait()
	text := C.CString(js)
	defer C.free(unsafe.Pointer(text))
	C.guide_test_eval(C.uint64_t(w.id), C.uint64_t(token), text, strip)
	return done
}

// pageConfiguration describes the page view's data store and user scripts.
func pageConfiguration(w *GuideWindow) chan string {
	token, done := evalWait()
	C.guide_test_page(C.uint64_t(w.id), C.uint64_t(token))
	return done
}

func pasteboardChanges() int { return int(C.guide_test_pasteboard()) }

func closeAndCheckPage(w *GuideWindow) chan string {
	token, done := evalWait()
	C.guide_test_close_and_check_page(C.uint64_t(w.id), C.uint64_t(token))
	return done
}

func terminateGuidePage(w *GuideWindow) chan string {
	token, done := evalWait()
	C.guide_test_terminate_page(C.uint64_t(w.id), C.uint64_t(token))
	return done
}

func snapshotGuide(w *GuideWindow) ([]byte, error) {
	token, done := evalWait()
	C.guide_test_snapshot(C.uint64_t(w.id), C.uint64_t(token))
	return base64.StdEncoding.DecodeString(<-done)
}

func setGuideTestAppearance(w *GuideWindow, dark bool) {
	var mode C.int
	if dark {
		mode = 1
	}
	C.guide_test_appearance(C.uint64_t(w.id), mode)
}
