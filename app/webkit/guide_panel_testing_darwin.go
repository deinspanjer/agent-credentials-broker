//go:build studio

package webkit

/*
#include <stdlib.h>
#include "guide_panel_darwin.h"
*/
import "C"

import "unsafe"

func evalPanel(w *GuideWindow, js string) chan string {
	token, done := evalWait()
	text := C.CString(js)
	defer C.free(unsafe.Pointer(text))
	C.guide_panel_test_eval(C.uint64_t(w.id), C.uint64_t(token), text)
	return done
}

func testNavigation(w *GuideWindow, address string, panel bool) chan string {
	token, done := evalWait()
	text := C.CString(address)
	defer C.free(unsafe.Pointer(text))
	var target C.int
	if panel {
		target = 1
	}
	C.guide_panel_test_navigation(C.uint64_t(w.id), C.uint64_t(token), text, target)
	return done
}

func panelSchemeRegistrations(w *GuideWindow) chan string {
	token, done := evalWait()
	C.guide_panel_test_schemes(C.uint64_t(w.id), C.uint64_t(token))
	return done
}

func resizePanelWindow(w *GuideWindow, width int) chan string {
	token, done := evalWait()
	C.guide_panel_test_resize(C.uint64_t(w.id), C.uint64_t(token), C.int(width))
	return done
}
