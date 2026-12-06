//go:build studio

package studio

import (
	"github.com/deinspanjer/agent-credentials-broker/app"
	"github.com/deinspanjer/agent-credentials-broker/app/webkit"
	"github.com/deinspanjer/agent-credentials-broker/internal/guide"
)

// GuideOpener uses the app's guide and installs studio listeners only in
// its content world. Tests substitute a hidden host on the fixture network.
func GuideOpener[W Window](open func(webkit.StudioGuide) W) Opener {
	return func(work Work, closed func()) Window {
		g := app.GuideWindow(work.Recipe, work.Values, func(outcome guide.Outcome) {
			outcome.Token.Clear()
			closed()
		})
		return open(webkit.StudioGuide{Guide: g, StartScripts: []string{StartScript()}})
	}
}
