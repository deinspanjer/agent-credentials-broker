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
	Clone     string   `json:"clone"`
	SelfCheck bool     `json:"selfCheck,omitempty"`
	Guides    []entry  `json:"guides"`
	Drafts    []entry  `json:"drafts"`
	Sites     []string `json:"sites"`
}

type library struct {
	clone     string
	store     string
	selfCheck bool
	windows   *workWindows
}

// Handlers serves the studio's left view only in a checkout of this project.
func Handlers(dir, store string, selfCheck bool, open Opener) (map[string]app.Handler, error) {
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
	studio := library{clone: dir, store: store, selfCheck: selfCheck, windows: &workWindows{open: open, after: time.After}}
	return map[string]app.Handler{
		"studio.state":       studio.readState,
		"studio.explore":     studio.explore,
		"studio.draft.start": studio.startDraft,
		"studio.guide.open":  studio.openGuide,
		"studio.draft.open":  studio.openDraft,
		"studio.work":        studio.windows.describe,
		"studio.work.close":  studio.windows.closeSite,
	}, nil
}
