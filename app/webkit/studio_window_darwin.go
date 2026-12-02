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
	"strconv"
	"unsafe"
)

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

// Studio describes the studio window. Only its left view loads Page from
// Files or posts messages to Handle.
type Studio struct {
	Title      string
	Files      fs.FS
	Page       string
	Handle     func(message []byte) []byte
	BackToHome func(pressed bool) bool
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
func OpenGuideInStudio(g Guide) *GuideWindow {
	return openGuide(g, func(options C.guide_open_options) { C.OpenGuideInStudio(options) })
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
