// Package app holds the configuration app's interface and the router that
// answers the interface's messages. The native window lives in app/webkit.
package app

import (
	"embed"
	"io/fs"
)

//go:embed ui
var ui embed.FS

// Interface returns the files that the web view loads, rooted at the ui
// directory, so that ui/index.html is index.html.
func Interface() fs.FS {
	files, err := fs.Sub(ui, "ui")
	if err != nil {
		panic(err) // The embedded directory always exists.
	}
	return files
}
