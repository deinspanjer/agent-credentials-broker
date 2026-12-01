// Package app holds the configuration app's interface and the router that
// answers the interface's messages. The native window lives in app/webkit.
package app

import (
	"embed"
	"io/fs"
	"strings"
)

// The interface, and the stores' setup steps as Markdown.
//
//go:embed ui setup
var files embed.FS

// interfaceFS serves ui/NAME as NAME and setup/NAME as setup/NAME.
type interfaceFS struct{}

func (interfaceFS) Open(name string) (fs.File, error) {
	if strings.HasPrefix(name, "setup/") {
		return files.Open(name)
	}
	if name == "." {
		return files.Open("ui")
	}
	return files.Open("ui/" + name)
}

// Interface returns the files that the web view loads: ui/index.html is
// index.html, and the setup steps are under setup/.
func Interface() fs.FS { return interfaceFS{} }
