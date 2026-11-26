package main

import (
	"os/exec"
	"slices"
	"testing"
	"time"
)

// The reported samples cover the launch check and HTTP settings only, not
// token acquisition, the capability probe, or the requested Git subcommand.
func BenchmarkAppGitLaunchCheck(b *testing.B) {
	const path = "/usr/bin/git"
	for _, scenario := range []struct {
		name        string
		remotes     []string
		rewrite     bool
		pushDefault bool
	}{
		{"outside", nil, false, false},
		{"one_remote", []string{"origin"}, false, false},
		{"two_remotes", []string{"origin", "upstream"}, false, false},
		{"one_remote_with_argument_rewrite", []string{"origin"}, true, false},
		{"one_remote_with_default_rewrite", []string{"origin"}, false, true},
	} {
		b.Run(scenario.name, func(b *testing.B) {
			dir := b.TempDir()
			b.Chdir(dir)
			env := []string{"HOME=" + dir, "PATH=/usr/bin:/bin", "GIT_CONFIG_SYSTEM=/dev/null", "GIT_CONFIG_GLOBAL=/dev/null"}
			git := func(args ...string) {
				cmd := exec.CommandContext(b.Context(), path, args...)
				cmd.Env = env
				if err := cmd.Run(); err != nil {
					b.Fatal("could not set up the Git fixture")
				}
			}
			if len(scenario.remotes) > 0 {
				git("init", "--quiet", "--template=")
				for _, remote := range scenario.remotes {
					git("remote", "add", remote, "https://github.com/owner/repo.git")
				}
			}
			args := []string{"status"}
			if scenario.rewrite || scenario.pushDefault {
				git("config", "url.https://github.com/owner/repo.git.pushInsteadOf", "fixture-shortcut")
			}
			if scenario.rewrite {
				args = []string{"push", "--dry-run", "fixture-shortcut"}
			}
			if scenario.pushDefault {
				git("config", "remote.pushDefault", "fixture-shortcut")
			}
			grants := []string{"owner/repo"}
			samples := make([]time.Duration, b.N)
			b.ResetTimer()
			for i := range samples {
				start := time.Now()
				_, ok := checkedAppGitEnv(b.Context(), path, env, args, grants)
				samples[i] = time.Since(start)
				if !ok {
					b.Fatal("the clean Git fixture was refused")
				}
			}
			b.StopTimer()
			slices.Sort(samples)
			b.ReportMetric(float64(samples[(len(samples)-1)/2])/float64(time.Millisecond), "ms-p50")
			b.ReportMetric(float64(samples[(95*len(samples)-1)/100])/float64(time.Millisecond), "ms-p95")
		})
	}
}
