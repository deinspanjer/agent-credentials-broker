//go:build studio

package webkit

/*
#include <stdlib.h>
#include "guide_panel_darwin.h"
*/
import "C"

import (
	"io/fs"
	"runtime/cgo"
	"unsafe"
)

// Panel describes a view beside the guide's strip and page. Its files and
// message handler are available only to the panel's view.
type Panel struct {
	Files  fs.FS
	Page   string
	Handle func(message []byte) []byte
}

// OpenGuideWithPanel opens a guide window with a panel. The app's event
// loop must be running. Each panel message is handled on its own goroutine.
func OpenGuideWithPanel(g Guide, p Panel) *GuideWindow {
	return openGuide(g, func(options C.guide_open_options) {
		page := C.CString(p.Page)
		defer C.free(unsafe.Pointer(page))
		C.guide_panel_open(options, C.uintptr_t(cgo.NewHandle(p)), page)
	})
}

//export goGuidePanelAsset
func goGuidePanelAsset(handle C.uintptr_t, name *C.char, bytes *unsafe.Pointer, length *C.size_t, mimeType **C.char) C.int {
	panel := cgo.Handle(handle).Value().(Panel)
	file := C.GoString(name)
	if panel.Files == nil || !fs.ValidPath(file) {
		return 0
	}
	return readGuideAsset(panel.Files, file, bytes, length, mimeType)
}

//export goGuidePanelMessage
func goGuidePanelMessage(handle C.uintptr_t, bytes unsafe.Pointer, length C.size_t, replyHandler unsafe.Pointer) {
	panel := cgo.Handle(handle).Value().(Panel)
	message := C.GoBytes(bytes, C.int(length))
	go func() {
		var reply []byte
		if panel.Handle != nil {
			reply = panel.Handle(message)
		}
		C.guide_panel_reply(replyHandler, unsafe.Pointer(unsafe.SliceData(reply)), C.size_t(len(reply)))
	}()
}

//export goGuidePanelClosed
func goGuidePanelClosed(handle C.uintptr_t) {
	cgo.Handle(handle).Delete()
}
