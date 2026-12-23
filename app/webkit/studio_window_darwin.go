//go:build studio

package webkit

/*
#include <stdlib.h>
#include "studio_window_darwin.h"
*/
import "C"

import (
	"io/fs"
	"runtime/cgo"
	"unsafe"
)

// Studio describes the studio window. Only its left view loads Page from
// Files or posts messages to Handle.
type Studio struct {
	Title        string
	Files        fs.FS
	Page         string
	Handle       func(message []byte) []byte
	BackToHome   func(pressed bool) bool
	TypedAddress func(text string) (string, error)
}

//export goStudioTypedAddress
func goStudioTypedAddress(handle C.uintptr_t, text *C.char) *C.char {
	s := cgo.Handle(handle).Value().(Studio)
	if s.TypedAddress == nil {
		return nil
	}
	address, err := s.TypedAddress(C.GoString(text))
	if err != nil {
		return nil
	}
	return C.CString(address)
}

//export goStudioBackToHome
func goStudioBackToHome(handle C.uintptr_t, pressed C.int) C.int {
	s := cgo.Handle(handle).Value().(Studio)
	if s.BackToHome != nil && s.BackToHome(pressed != 0) {
		return 1
	}
	return 0
}

// RunStudio opens the studio window and runs the application until it quits.
// Call it once from the main goroutine.
func RunStudio(s Studio) {
	title, page := C.CString(s.Title), C.CString(s.Page)
	defer C.free(unsafe.Pointer(title))
	defer C.free(unsafe.Pointer(page))
	C.studio_run(C.uintptr_t(cgo.NewHandle(s)), title, page)
}

// OpenGuideInStudio shows g on the right side of the running studio.
func OpenGuideInStudio(g StudioGuide) *GuideWindow {
	return openStudioGuide(g, func(options C.guide_open_options, start *C.char) {
		C.OpenGuideInStudio(options, start)
	})
}

//export goStudioAsset
func goStudioAsset(handle C.uintptr_t, name *C.char, bytes *unsafe.Pointer, length *C.size_t, mimeType **C.char) C.int {
	s := cgo.Handle(handle).Value().(Studio)
	file := C.GoString(name)
	if s.Files == nil || !fs.ValidPath(file) {
		return 0
	}
	return readGuideAsset(s.Files, file, bytes, length, mimeType)
}

//export goStudioMessage
func goStudioMessage(handle C.uintptr_t, bytes unsafe.Pointer, length C.size_t, replyHandler unsafe.Pointer) {
	s := cgo.Handle(handle).Value().(Studio)
	message := C.GoBytes(bytes, C.int(length))
	go func() {
		var reply []byte
		if s.Handle != nil {
			reply = s.Handle(message)
		}
		C.studio_reply(replyHandler, unsafe.Pointer(unsafe.SliceData(reply)), C.size_t(len(reply)))
	}()
}

//export goStudioClosed
func goStudioClosed(handle C.uintptr_t) {
	cgo.Handle(handle).Delete()
}
