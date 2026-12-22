//go:build studio

package studio

import (
	"os"
	"path/filepath"
	"regexp"
	"time"

	"github.com/deinspanjer/agent-credentials-broker/app"
)

var moduleLine = regexp.MustCompile(`(?m)^module[ \t]+(\S+)[ \t\r]*$`)

// Controls serves the left view and the native Window menu from the same session.
type Controls struct {
	Actions map[string]app.Handler
	// BackToHome reports whether the site is open or opening. When pressed
	// is true it also requests closure of that particular site.
	BackToHome func(pressed bool) bool
}

func NewControls(dir, store string, selfCheck bool, after func(time.Duration) <-chan time.Time, open Opener) (*Controls, error) {
	data, err := os.ReadFile(filepath.Join(dir, "go.mod"))
	match := moduleLine.FindSubmatch(data)
	if err != nil || match == nil || string(match[1]) != module {
		return nil, app.Error("run the guide studio from a clone of agent-credentials-broker: the working directory's go.mod names another module or is missing")
	}
	if !filepath.IsAbs(store) {
		return nil, errStorePath
	}
	resolved, err := resolveOutsideClone(store, dir)
	if err != nil {
		return nil, err
	}
	if err := checkStore(resolved); err != nil {
		return nil, err
	}
	studio := library{clone: dir, store: store, selfCheck: selfCheck,
		windows: &workWindows{open: open, after: after, clone: dir, store: store},
		tools:   &pageTools{next: map[string]int{}}}
	actions := map[string]app.Handler{
		"studio.state":          studio.readState,
		"studio.explore":        studio.explore,
		"studio.draft.start":    studio.startDraft,
		"studio.guide.open":     studio.openGuide,
		"studio.draft.open":     studio.openDraft,
		"studio.handoff.write":  studio.writeRecipeOut,
		"studio.handoff.take":   studio.takeRecipeIn,
		"studio.captures.write": studio.writeCapturesOut,
		"studio.work":           studio.describe,
		"studio.play.start":     studio.startPlay,
		"studio.play.end":       studio.endPlay,
		"studio.page.collect":   studio.collect,
		"studio.page.capture":   studio.capturePage,
		"studio.mark.start":     studio.startMark,
		"studio.mark.result":    studio.markResult,
		"studio.mark.cancel":    studio.cancelMark,
		"studio.mark.take":      studio.takeMark,
		"studio.point.start":    studio.startPoint,
		"studio.point.result":   studio.pointResult,
		"studio.point.cancel":   studio.cancelPoint,
		"studio.values.forget":  studio.forget,
		"studio.work.close":     studio.windows.closeSite,
	}
	return &Controls{Actions: actions, BackToHome: studio.windows.backToHome}, nil
}
