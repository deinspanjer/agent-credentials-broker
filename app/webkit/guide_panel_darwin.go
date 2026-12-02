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
		s := Studio{Files: p.Files, Page: p.Page, Handle: p.Handle}
		C.guide_panel_open(options, C.uintptr_t(cgo.NewHandle(s)), page)
	})
}
