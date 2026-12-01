//go:build brokerdev

package devbuild

import (
	"io"
	"os"
	"path/filepath"
)

// Enabled is true in a development build.
const Enabled = true

// State is the isolated state directory. Without an absolute, clean path in
// StateEnv it exits 78, so a development build never falls back to the
// account's state directory. It is read on first use, not at start, so that
// the daemon's own helper runs, such as the 1Password token worker and the
// signing prompt, work without the variable: they read no state.
func State() string {
	dir := os.Getenv(StateEnv)
	if !filepath.IsAbs(dir) || filepath.Clean(dir) != dir {
		_, _ = os.Stderr.WriteString("agent-credentials-broker: a development build needs " + StateEnv + " set to an absolute directory. Run it with tools/dev-config-app.mjs.\n")
		os.Exit(78)
	}
	return dir
}

// WatchParent calls stop once standard input reaches end of file. The runner
// holds the other end of that pipe, so the program stops however the runner
// ends.
func WatchParent(stop func()) {
	go func() {
		_, _ = io.Copy(io.Discard, os.Stdin)
		stop()
	}()
}
