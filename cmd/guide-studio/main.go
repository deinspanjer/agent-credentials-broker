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
	"github.com/deinspanjer/agent-credentials-broker/internal/guide"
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
	ui, err := fs.Sub(files, "ui")
	if err != nil {
		panic(err)
	}
	handlers, err := studioHandlers(dir, store, selfCheck, ui, func(g webkit.Guide, p webkit.Panel) studio.Window {
		return webkit.OpenGuideWithPanel(g, p)
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "guide-studio:", err)
		os.Exit(1)
	}
	if selfCheck {
		startSelfCheck(handlers, dir)
	}
	webkit.Run(webkit.Config{Title: "Guide studio", Files: ui, Handle: app.NewRouter(handlers).Handle})
}

func studioHandlers(dir, store string, selfCheck bool, ui fs.FS, open func(webkit.Guide, webkit.Panel) studio.Window) (map[string]app.Handler, error) {
	var panelRouter *app.Router
	home, panel, err := studio.Handlers(dir, store, selfCheck, func(work studio.Work, closed func()) studio.Window {
		g := app.GuideWindow(work.Recipe, work.Values, func(outcome guide.Outcome) {
			outcome.Token.Clear()
			closed()
		})
		g.NoRelay = true
		return open(g, webkit.Panel{
			Page:  "panel.html",
			Files: ui,
			Handle: func(message []byte) []byte {
				return panelRouter.Handle(message)
			},
		})
	})
	if err != nil {
		return nil, err
	}
	panelRouter = app.NewRouter(panel)
	return home, nil
}
