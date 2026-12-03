// Package studio serves the Guide studio interface from a developer's clone.
package studio

import (
	"os"
	"path/filepath"
	"regexp"
	"time"

	"github.com/deinspanjer/agent-credentials-broker/app"
)

const module = "github.com/deinspanjer/agent-credentials-broker"

var moduleLine = regexp.MustCompile(`(?m)^module[ \t]+(\S+)[ \t\r]*$`)

type state struct {
	Clone         string         `json:"clone"`
	SelfCheck     bool           `json:"selfCheck,omitempty"`
	Guides        []entry        `json:"guides"`
	Drafts        []entry        `json:"drafts"`
	Sites         []string       `json:"sites"`
	CaptureCounts map[string]int `json:"captureCounts"`
}

type library struct {
	clone     string
	store     string
	selfCheck bool
	windows   *workWindows
	tools     *pageTools
}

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
	studio := library{clone: dir, store: store, selfCheck: selfCheck, windows: &workWindows{open: open, after: after}, tools: &pageTools{next: map[string]int{}}}
	actions := map[string]app.Handler{
		"studio.state":         studio.readState,
		"studio.explore":       studio.explore,
		"studio.draft.start":   studio.startDraft,
		"studio.guide.open":    studio.openGuide,
		"studio.draft.open":    studio.openDraft,
		"studio.work":          studio.describe,
		"studio.page.collect":  studio.collect,
		"studio.page.capture":  studio.capturePage,
		"studio.mark.start":    studio.startMark,
		"studio.mark.result":   studio.markResult,
		"studio.mark.cancel":   studio.cancelMark,
		"studio.mark.take":     studio.takeMark,
		"studio.values.forget": studio.forget,
		"studio.work.close":    studio.windows.closeSite,
	}
	return &Controls{Actions: actions, BackToHome: studio.windows.backToHome}, nil
}
