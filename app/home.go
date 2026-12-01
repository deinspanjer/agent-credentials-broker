package app

import (
	"encoding/json"
	"slices"

	"github.com/deinspanjer/agent-credentials-broker/internal/config"
)

// Home answers the home screen's actions: the configuration's state from
// the configuration package, and the daemon's lease, unlock, and lock.
type Home struct {
	ConfigPath string
	Daemon     Daemon
}

// ConfigState is config.json as the app sees it: absent, failing with every
// failure, or valid with its isles in file order.
type ConfigState struct {
	Exists   bool             `json:"exists"`
	Failures []config.Failure `json:"failures,omitempty"`
	Isles    []string         `json:"isles,omitempty"`
	Logins   []string         `json:"logins,omitempty"` // of the GitHub routes, sorted
}

func (h Home) config() ConfigState {
	read := config.Read(h.ConfigPath)
	state := ConfigState{Exists: read.Exists, Failures: read.Failures}
	if read.Config != nil {
		for _, isle := range read.Config.Isles {
			state.Isles = append(state.Isles, isle.ID())
		}
		for _, route := range read.Config.GitHubIdentities {
			state.Logins = append(state.Logins, route.Login)
		}
		slices.Sort(state.Logins)
		state.Logins = slices.Compact(state.Logins)
	}
	return state
}

type homeUnlock struct {
	Isle   string  `json:"isle"`
	Method string  `json:"method"`
	Input  *string `json:"input"` // only for an input method
}

// Handlers are the home screen's actions.
func (h Home) Handlers() map[string]Handler {
	return map[string]Handler{
		"config.state":  func(json.RawMessage) (any, error) { return h.config(), nil },
		"daemon.status": func(json.RawMessage) (any, error) { return h.Daemon.Status() },
		"daemon.unlock": func(body json.RawMessage) (any, error) {
			r, err := decode[homeUnlock](body)
			if err != nil {
				return nil, err
			}
			var input []byte
			if r.Input != nil {
				input = []byte(*r.Input)
			}
			return h.Daemon.Unlock(r.Isle, r.Method, input)
		},
		"daemon.lock": func(body json.RawMessage) (any, error) {
			r, err := decode[struct {
				Isle string `json:"isle"`
			}](body)
			if err != nil {
				return nil, err
			}
			return h.Daemon.Lock(r.Isle)
		},
	}
}
