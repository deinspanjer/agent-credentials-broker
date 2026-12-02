//go:build studio

// Command guide-studio opens the developer's Guide studio window.
package main

import (
	"embed"
	"fmt"
	"io/fs"
	"os"
	"time"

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
	controls, err := studioControls(dir, store, selfCheck, webkit.OpenGuideInStudio)
	if err != nil {
		fmt.Fprintln(os.Stderr, "guide-studio:", err)
		os.Exit(1)
	}
	if selfCheck {
		startSelfCheck(controls.Actions, dir)
	}
	webkit.RunStudio(webkit.Studio{Title: "Guide studio", Page: "index.html", Files: ui,
		Handle: app.NewRouter(controls.Actions).Handle, BackToHome: controls.BackToHome})
}

func studioControls[W studio.Window](dir, store string, selfCheck bool, open func(webkit.Guide) W) (*studio.Controls, error) {
	return studio.NewControls(dir, store, selfCheck, time.After, func(work studio.Work, closed func()) studio.Window {
		g := app.GuideWindow(work.Recipe, work.Values, func(outcome guide.Outcome) {
			outcome.Token.Clear()
			closed()
		})
		g.NoRelay = true
		return open(g)
	})
}
