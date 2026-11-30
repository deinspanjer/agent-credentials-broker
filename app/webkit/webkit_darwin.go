// Package webkit is the configuration app's native layer: an AppKit window
// with one WKWebView that loads files from Go and passes each script message
// to Go.
package webkit

/*
#cgo CFLAGS: -fobjc-arc
#cgo LDFLAGS: -framework AppKit -framework WebKit
#include <stdlib.h>
#include <string.h>
#include "webkit_darwin.h"
*/
import "C"

import (
	"io/fs"
	"mime"
	"path"
	"runtime"
	"unsafe"
)

func init() {
	// AppKit runs on the main thread, which is the thread that runs init.
	runtime.LockOSThread()
}

// Config describes the window.
type Config struct {
	// Title names the window and the app's menu items.
	Title string
	// Files holds the interface. The view loads index.html.
	Files fs.FS
	// Handle answers one message that the interface posted to
	// window.webkit.messageHandlers.broker. It runs on its own goroutine, and
	// the interface receives its return value as the message's reply.
	Handle func(message []byte) []byte
}

var config Config

// Run opens the window and runs the app until it quits. Call it once, from
// the main goroutine.
func Run(c Config) {
	config = c
	title := C.CString(c.Title)
	defer C.free(unsafe.Pointer(title))
	C.webkit_run(title)
}

//export goWebkitMessage
func goWebkitMessage(id C.uint64_t, bytes unsafe.Pointer, length C.size_t) {
	message := C.GoBytes(bytes, C.int(length))
	go func() {
		reply := config.Handle(message)
		copied := C.CBytes(reply)
		defer C.free(copied)
		C.webkit_reply(id, copied, C.size_t(len(reply)))
	}()
}

// goWebkitAsset reads one interface file. The caller frees *bytes and *mime.
//
//export goWebkitAsset
func goWebkitAsset(name *C.char, bytes *unsafe.Pointer, length *C.size_t, mimeType **C.char) C.int {
	file := C.GoString(name)
	if !fs.ValidPath(file) {
		return 0
	}
	data, err := fs.ReadFile(config.Files, file)
	if err != nil {
		return 0
	}
	kind := mime.TypeByExtension(path.Ext(file))
	if kind == "" {
		kind = "application/octet-stream"
	}
	*bytes = C.malloc(C.size_t(len(data)) + 1) // malloc(0) may return NULL.
	if len(data) > 0 {
		C.memcpy(*bytes, unsafe.Pointer(&data[0]), C.size_t(len(data)))
	}
	*length = C.size_t(len(data))
	*mimeType = C.CString(kind)
	return 1
}
