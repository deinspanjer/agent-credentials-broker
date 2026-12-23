//go:build studio

package webkit

/*
#include <stdlib.h>
#include "studio_window_darwin.h"
*/
import "C"

import (
	"runtime/cgo"
	"unsafe"
)

func openTestStudio(s Studio, proxyPort int) uintptr {
	id := cgo.NewHandle(s)
	title, page := C.CString(s.Title), C.CString(s.Page)
	defer C.free(unsafe.Pointer(title))
	defer C.free(unsafe.Pointer(page))
	C.studio_test_open(C.uintptr_t(id), title, page, C.int(proxyPort))
	return uintptr(id)
}

func openTestStudioGuide(id uintptr, g StudioGuide) *GuideWindow {
	return openStudioGuide(g, func(options C.guide_open_options, start *C.char) {
		C.studio_test_guide(C.uintptr_t(id), options, start)
	})
}

func evalStudioLeft(id uintptr, js string) chan string {
	token, done := evalWait()
	text := C.CString(js)
	defer C.free(unsafe.Pointer(text))
	C.studio_test_eval(C.uintptr_t(id), C.uint64_t(token), text)
	return done
}

func testStudioAction(id uintptr, action string) chan string {
	token, done := evalWait()
	text := C.CString(action)
	defer C.free(unsafe.Pointer(text))
	C.studio_test_action(C.uintptr_t(id), C.uint64_t(token), text)
	return done
}

func resizeStudio(id uintptr, width int) chan string {
	token, done := evalWait()
	C.studio_test_resize(C.uintptr_t(id), C.uint64_t(token), C.int(width))
	return done
}

func studioKey(id uintptr, characters string, key uint16, replace bool) chan string {
	token, done := evalWait()
	text := C.CString(characters)
	defer C.free(unsafe.Pointer(text))
	var selectAll C.int
	if replace {
		selectAll = 1
	}
	C.studio_test_key(C.uintptr_t(id), C.uint64_t(token), text, C.ushort(key), selectAll)
	return done
}
