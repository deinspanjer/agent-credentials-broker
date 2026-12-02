//go:build studio

// Command guide-studio opens the developer's Guide studio window.
package main

import (
	"embed"
	"fmt"
	"io/fs"
	"os"

	"github.com/deinspanjer/agent-credentials-broker/app"
	"github.com/deinspanjer/agent-credentials-broker/app/webkit"
	"github.com/deinspanjer/agent-credentials-broker/internal/studio"
)

//go:embed ui
var files embed.FS

func main() {
	if len(os.Args) != 1 {
		fmt.Fprintln(os.Stderr, "guide-studio: takes no arguments")
		os.Exit(2)
	}
	dir, err := os.Getwd()
	if err != nil {
		fmt.Fprintln(os.Stderr, "guide-studio: could not read the working directory")
		os.Exit(1)
	}
	selfCheck := os.Getenv("GUIDE_STUDIO_SELF_CHECK") == "1"
	store, err := studio.ResolveStore()
	if err != nil {
		fmt.Fprintln(os.Stderr, "guide-studio:", err)
		os.Exit(1)
	}
	handlers, err := studio.Handlers(dir, store, selfCheck)
	if err != nil {
		fmt.Fprintln(os.Stderr, "guide-studio:", err)
		os.Exit(1)
	}
	ui, err := fs.Sub(files, "ui")
	if err != nil {
		panic(err)
	}
	if selfCheck {
		startSelfCheck(handlers, dir)
	}
	webkit.Run(webkit.Config{Title: "Guide studio", Files: ui, Handle: app.NewRouter(handlers).Handle})
}
