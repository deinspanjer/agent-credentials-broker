package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// starterFixture is a scratch HOME and PREFIX, a stub daemon that answers
// only once the recording launchctl stub has started it, and the stub.
type starterFixture struct {
	Starter
	calls, started string
}

func newStarterFixture(t *testing.T, starter string) *starterFixture {
	t.Helper()
	root := t.TempDir()
	home, prefix, stubs := filepath.Join(root, "home"), filepath.Join(root, "prefix"), filepath.Join(root, "stubs")
	for _, dir := range []string{home, prefix, stubs} {
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if starter != "" {
		if err := os.WriteFile(filepath.Join(prefix, "starter"), []byte(starter+"\n"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	f := &starterFixture{calls: filepath.Join(stubs, "calls"), started: filepath.Join(stubs, "started")}
	loaded := filepath.Join(stubs, "loaded")
	// launchctl runs with an empty environment, so the stub names every path.
	script := fmt.Sprintf(`#!/bin/sh
printf '%%s\n' "$*" >> '%s'
case "$1" in
print) [ -e '%s' ] ;;
bootstrap) : > '%s'; : > '%s' ;;
kickstart) : > '%s' ;;
bootout) /bin/rm -f '%s' ;;
*) exit 64 ;;
esac
`, f.calls, loaded, loaded, f.started, f.started, loaded)
	launchctl := filepath.Join(stubs, "launchctl")
	if err := os.WriteFile(launchctl, []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	stub := newStubDaemon(t)
	state := filepath.Join(stub.dir, "state")
	if err := os.Mkdir(state, 0700); err != nil {
		t.Fatal(err)
	}
	f.Starter = Starter{
		Daemon: Daemon{Dir: state}, Prefix: prefix, BundleID: "com.example.broker",
		Home: home, UID: 501, Launchctl: launchctl, Wait: 5 * time.Second,
	}
	return f
}

// daemonStarts makes a daemon answer in the fixture's state directory once
// the launchctl stub has started one.
func (f *starterFixture) daemonStarts(t *testing.T) {
	t.Helper()
	stop := make(chan struct{})
	done := make(chan struct{})
	t.Cleanup(func() { close(stop); <-done })
	go func() {
		defer close(done)
		for {
			select {
			case <-stop:
				return
			case <-time.After(20 * time.Millisecond):
			}
			if _, err := os.Stat(f.started); err == nil {
				stub := &stubDaemon{dir: f.Daemon.Dir, reply: func(daemonRequest) any { return map[string]string{"state": "locked"} }}
				stub.listen(t)
				return
			}
		}
	}()
}

// stopDaemon simulates the daemon exiting: its socket goes away.
func (f *starterFixture) stopDaemon(t *testing.T) {
	t.Helper()
	if err := os.Remove(filepath.Join(f.Daemon.Dir, "broker.sock")); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(f.started); err != nil {
		t.Fatal(err)
	}
}

func (f *starterFixture) takeCalls(t *testing.T) []string {
	t.Helper()
	data, err := os.ReadFile(f.calls)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	_ = os.Remove(f.calls)
	return strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
}

func readPlist(t *testing.T, path string) map[string]any {
	t.Helper()
	out, err := exec.Command("/usr/bin/plutil", "-convert", "json", "-o", "-", path).Output()
	if err != nil {
		t.Fatalf("plutil: %v", err)
	}
	var plist map[string]any
	if err := json.Unmarshal(out, &plist); err != nil {
		t.Fatal(err)
	}
	return plist
}

func TestStartRegistersTheLaunchAgentAndStartsTheDaemon(t *testing.T) {
	f := newStarterFixture(t, StarterLaunchAgent)
	f.daemonStarts(t)
	if state, err := f.State(); err != nil || state != (DaemonState{Running: false, Starter: StarterLaunchAgent}) {
		t.Fatalf("before Start: %+v %v", state, err)
	}
	state, err := f.Start()
	if err != nil || state != (DaemonState{Running: true, Starter: StarterLaunchAgent}) {
		t.Fatalf("Start: %+v %v", state, err)
	}
	path := filepath.Join(f.Home, "Library/LaunchAgents/com.example.broker.daemon.plist")
	if f.LaunchAgentPath() != path {
		t.Fatalf("plist path %s", f.LaunchAgentPath())
	}
	want := []string{
		"print gui/501/com.example.broker.daemon",
		"bootstrap gui/501 " + path,
	}
	if got := f.takeCalls(t); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("launchctl calls %q, want %q", got, want)
	}
	plist := readPlist(t, path)
	program := []any{filepath.Join(f.Prefix, "current/bin/agent-credentials-broker"), "serve"}
	if fmt.Sprint(plist) != fmt.Sprint(map[string]any{
		"Label": "com.example.broker.daemon", "ProgramArguments": program, "RunAtLoad": true, "KeepAlive": false,
	}) {
		t.Fatalf("plist %v", plist)
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0644 {
		t.Fatalf("plist mode: %v %v", info, err)
	}

	// A running daemon needs no launchctl call.
	if state, err := f.Start(); err != nil || !state.Running || f.takeCalls(t) != nil {
		t.Fatalf("Start while running: %+v %v", state, err)
	}

	// After the daemon exits, the loaded agent starts it again.
	f.stopDaemon(t)
	f.daemonStarts(t)
	if state, err := f.Start(); err != nil || !state.Running {
		t.Fatalf("Start after exit: %+v %v", state, err)
	}
	want = []string{"print gui/501/com.example.broker.daemon", "kickstart gui/501/com.example.broker.daemon"}
	if got := f.takeCalls(t); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("launchctl calls %q, want %q", got, want)
	}

	// A loaded agent with another definition is unloaded and loaded again.
	f.stopDaemon(t)
	f.daemonStarts(t)
	if err := os.WriteFile(path, []byte("stale"), 0644); err != nil {
		t.Fatal(err)
	}
	if state, err := f.Start(); err != nil || !state.Running {
		t.Fatalf("Start with a stale plist: %+v %v", state, err)
	}
	want = []string{"print gui/501/com.example.broker.daemon", "bootout gui/501/com.example.broker.daemon", "bootstrap gui/501 " + path}
	if got := f.takeCalls(t); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("launchctl calls %q, want %q", got, want)
	}
	if plist := readPlist(t, path); plist["Label"] != "com.example.broker.daemon" {
		t.Fatalf("plist %v", plist)
	}
}

func TestStartIsOnlyForTheLaunchAgentStarter(t *testing.T) {
	for _, starter := range []string{StarterHarness, "", "systemd"} {
		f := newStarterFixture(t, starter)
		want := starter
		if starter != StarterHarness {
			want = ""
		}
		if state, err := f.State(); err != nil || state != (DaemonState{Starter: want}) {
			t.Errorf("%q: state %+v %v", starter, state, err)
		}
		if _, err := f.Start(); err != errNoLaunchAgent {
			t.Errorf("%q: Start %v", starter, err)
		}
		if calls := f.takeCalls(t); calls != nil {
			t.Errorf("%q: launchctl calls %q", starter, calls)
		}
		if _, err := os.Stat(f.LaunchAgentPath()); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%q: plist written: %v", starter, err)
		}
	}
	// An app without a recorded installation has no starter.
	f := newStarterFixture(t, StarterLaunchAgent)
	f.Prefix = ""
	if f.Kind() != "" {
		t.Fatal("an app without a PREFIX has a starter")
	}
}

func TestStartFailsWhenTheDaemonDoesNotAnswer(t *testing.T) {
	f := newStarterFixture(t, StarterLaunchAgent)
	f.Wait = 200 * time.Millisecond
	if _, err := f.Start(); err != errStartFailed {
		t.Fatalf("Start: %v", err)
	}
	if calls := f.takeCalls(t); len(calls) != 2 || !strings.HasPrefix(calls[1], "bootstrap ") {
		t.Fatalf("launchctl calls %q", calls)
	}
}

func TestDaemonActionsThroughTheRouter(t *testing.T) {
	f := newStarterFixture(t, StarterHarness)
	router := NewRouter(f.Handlers())
	if got := string(router.Handle([]byte(`{"action":"daemon.state"}`))); got != `{"result":{"running":false,"starter":"harness"}}` {
		t.Fatalf("daemon.state: %s", got)
	}
	if got := string(router.Handle([]byte(`{"action":"daemon.start"}`))); got != `{"error":"This installation does not start the broker from the app."}` {
		t.Fatalf("daemon.start: %s", got)
	}
}
