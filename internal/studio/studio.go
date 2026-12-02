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
	Clone     string `json:"clone"`
	SelfCheck bool   `json:"selfCheck,omitempty"`
}

// Handlers serves the directory only when its go.mod names this project.
func Handlers(dir string, selfCheck bool) (map[string]app.Handler, error) {
	data, err := os.ReadFile(filepath.Join(dir, "go.mod"))
	match := moduleLine.FindSubmatch(data)
	if err != nil || match == nil || string(match[1]) != module {
		return nil, app.Error("run the guide studio from a clone of agent-credentials-broker: the working directory's go.mod names another module or is missing")
	}
	return map[string]app.Handler{
		"studio.state": func(json.RawMessage) (any, error) {
			return state{Clone: dir, SelfCheck: selfCheck}, nil
		},
	}, nil
}
