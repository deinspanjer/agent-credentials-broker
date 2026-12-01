//go:build brokerdev

package daemon

import (
	"os"
	"testing"

	"github.com/deinspanjer/agent-credentials-broker/internal/devbuild"
)

// test/dev-config-app.test.js runs this with devbuild.StateEnv set.
func TestDevelopmentBuildUsesOnlyTheIsolatedStateDirectory(t *testing.T) {
	want := os.Getenv(devbuild.StateEnv)
	if got := StateDir(t.TempDir()); got != want || want == "" {
		t.Fatalf("StateDir = %q, want %q", got, want)
	}
}
