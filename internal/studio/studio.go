// Package studio serves the Guide studio interface from a developer's clone.
package studio

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"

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
}

// Handlers serves the directory only when its go.mod names this project.
func Handlers(dir, store string, selfCheck bool) (map[string]app.Handler, error) {
	data, err := os.ReadFile(filepath.Join(dir, "go.mod"))
	match := moduleLine.FindSubmatch(data)
	if err != nil || match == nil || string(match[1]) != module {
		return nil, app.Error("run the guide studio from a clone of agent-credentials-broker: the working directory's go.mod names another module or is missing")
	}
	if !filepath.IsAbs(store) {
		return nil, errStorePath
	}
	if err := checkOutsideClone(store, dir); err != nil {
		return nil, err
	}
	if err := checkStore(store); err != nil {
		return nil, err
	}
	studio := library{clone: dir, store: store, selfCheck: selfCheck}
	return map[string]app.Handler{
		"studio.state": func(json.RawMessage) (any, error) {
			return studio.snapshot()
		},
		"studio.explore":     explore,
		"studio.draft.start": studio.startDraft,
		"studio.guide.open":  studio.openGuide,
		"studio.draft.open":  studio.openDraft,
	}, nil
}
