//go:build studio

package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/deinspanjer/agent-credentials-broker/app"
)

func startSelfCheck(handlers map[string]app.Handler, clone string) {
	shown := make(chan string, 1)
	handlers["studio.shown"] = func(body json.RawMessage) (any, error) {
		var text string
		if json.Unmarshal(body, &text) != nil || text != clone {
			return nil, app.Error("The window did not show the clone.")
		}
		select {
		case shown <- text:
		default:
		}
		return nil, nil
	}
	// The native window runs on the main thread. A self-check ends the
	// process once the window reports what it drew or the deadline expires.
	go func() { os.Exit(waitForClone(shown, time.After, os.Stdout, os.Stderr)) }()
}

func waitForClone(shown <-chan string, after func(time.Duration) <-chan time.Time, stdout, stderr io.Writer) int {
	deadline := after(20 * time.Second)
	select {
	case text := <-shown:
		fmt.Fprintln(stdout, text)
		return 0
	case <-deadline:
		fmt.Fprintln(stderr, "guide-studio: the window showed nothing within 20 seconds")
		return 1
	}
}
