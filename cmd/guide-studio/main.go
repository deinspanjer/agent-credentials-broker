// Command guide-studio is the developer program that authors and repairs a
// token guide's recipes on the provider's live page and saves a scrubbed
// fixture of the page for each step. Run it from a clone with
// `go run ./cmd/guide-studio`. It is never built into the signed app.
package main

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"

	"github.com/deinspanjer/agent-credentials-broker/app"
	"github.com/deinspanjer/agent-credentials-broker/app/webkit"
	"github.com/deinspanjer/agent-credentials-broker/internal/guide"
	"github.com/deinspanjer/agent-credentials-broker/internal/guidestudio"
)

//go:embed ui
var files embed.FS

// window runs the studio's calls in a guide window.
type window struct{ *webkit.GuideWindow }

func (w window) Run(input []byte, done func([]byte, bool)) {
	w.GuideWindow.Run(guidestudio.CallBody(), input, done)
}

func (w window) NextAction() int { return w.Host().NextAction() }

func open(recipe *guide.Recipe, values guide.Values, closed func()) guidestudio.Window {
	return window{webkit.OpenGuide(webkit.Guide{
		Recipe: recipe, Values: values, Scripts: []string{guide.PageScript()}, NoRelay: true, StartScripts: []string{guidestudio.StartScript()},
		OnClose: func(outcome guide.Outcome) {
			outcome.Token.Clear() // The studio reads no token; nothing is held.
			closed()
		},
	})}
}

func main() {
	dir, err := os.Getwd()
	if err == nil {
		dir, err = guidestudio.FindRoot(dir)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "guide-studio:", err)
		os.Exit(1)
	}
	studio := guidestudio.New(dir, open)
	handlers := map[string]app.Handler{}
	for name, handle := range studio.Handlers() {
		handlers[name] = func(body json.RawMessage) (any, error) {
			result, err := handle(body)
			if fixed := guidestudio.Error(""); errors.As(err, &fixed) {
				return result, app.Error(fixed)
			}
			return result, err
		}
	}
	ui, err := fs.Sub(files, "ui")
	if err != nil {
		panic(err)
	}
	webkit.Run(webkit.Config{Title: "Guide studio", Files: ui, Handle: app.NewRouter(handlers).Handle})
}
