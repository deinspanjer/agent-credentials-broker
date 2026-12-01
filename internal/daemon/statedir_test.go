//go:build !brokerdev

package daemon

import (
	"path/filepath"
	"testing"

	"github.com/deinspanjer/agent-credentials-broker/internal/devbuild"
)

func TestShippedBuildIgnoresTheDevelopmentStateVariable(t *testing.T) {
	t.Setenv(devbuild.StateEnv, t.TempDir())
	home := t.TempDir()
	if got, want := StateDir(home), filepath.Join(home, ".local", "state", "agent-credentials-broker"); got != want {
		t.Fatalf("StateDir = %q, want %q", got, want)
	}
}
