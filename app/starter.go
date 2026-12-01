package app

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"time"
)

// The install records one of these in PREFIX/starter.
const (
	StarterHarness     = "harness"      // a harness starts and stops the daemon
	StarterLaunchAgent = "launch-agent" // the app's launch agent starts it
)

const (
	errNoLaunchAgent Error = "This installation does not start the broker from the app."
	errStartFailed   Error = "The broker did not start."
)

var bundleIDPattern = regexp.MustCompile(`^[A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)+$`)

// Starter knows how this installation starts the daemon, and starts it
// through the launch agent when that is the installation's starter.
type Starter struct {
	Daemon    Daemon
	Prefix    string // the installation's PREFIX, recorded in the app at build
	BundleID  string // BROKER_BUNDLE_ID, the broker's bundle ID
	Home      string // the account's home directory
	UID       int
	Launchctl string        // /bin/launchctl
	Wait      time.Duration // how long Start waits for the daemon to answer
}

// DaemonState is what the interface shows about the daemon.
type DaemonState struct {
	Running bool   `json:"running"`
	Starter string `json:"starter"` // a Starter constant, or "" when the installation records none
}

// Kind reads the installation's starter from PREFIX/starter, or returns ""
// when the app has no installation or the file holds no starter.
func (s Starter) Kind() string {
	if !filepath.IsAbs(s.Prefix) || !bundleIDPattern.MatchString(s.BundleID) {
		return ""
	}
	f, err := os.Open(filepath.Join(s.Prefix, "starter"))
	if err != nil {
		return ""
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, 64))
	if err != nil {
		return ""
	}
	switch kind := string(bytes.TrimSuffix(data, []byte("\n"))); kind {
	case StarterHarness, StarterLaunchAgent:
		return kind
	}
	return ""
}

// State reports whether the daemon runs and how this installation starts it.
func (s Starter) State() (DaemonState, error) {
	running, err := s.Daemon.Running()
	if err != nil {
		return DaemonState{}, err
	}
	return DaemonState{Running: running, Starter: s.Kind()}, nil
}

func (s Starter) label() string { return s.BundleID + ".daemon" }

// LaunchAgentPath is ~/Library/LaunchAgents/BROKER_BUNDLE_ID.daemon.plist.
func (s Starter) LaunchAgentPath() string {
	return filepath.Join(s.Home, "Library", "LaunchAgents", s.label()+".plist")
}

// Start registers and starts the launch agent, and waits until the daemon
// answers. It refuses unless the installation's starter is the launch agent.
func (s Starter) Start() (DaemonState, error) {
	if s.Kind() != StarterLaunchAgent || !filepath.IsAbs(s.Home) {
		return DaemonState{}, errNoLaunchAgent
	}
	if running, err := s.Daemon.Running(); err != nil || running {
		return DaemonState{Running: running, Starter: StarterLaunchAgent}, err
	}
	if err := s.load(); err != nil {
		return DaemonState{}, errStartFailed
	}
	deadline := time.Now().Add(s.Wait)
	for {
		running, err := s.Daemon.Running()
		if err != nil {
			return DaemonState{}, err
		}
		if running {
			return DaemonState{Running: true, Starter: StarterLaunchAgent}, nil
		}
		if time.Now().After(deadline) {
			return DaemonState{}, errStartFailed
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// load writes the launch agent and loads or starts it. A loaded agent whose
// file changed is unloaded first, so launchd runs the definition on disk.
func (s Starter) load() error {
	changed, err := s.writeLaunchAgent()
	if err != nil {
		return err
	}
	domain := fmt.Sprintf("gui/%d", s.UID)
	service := domain + "/" + s.label()
	loaded := s.launchctl("print", service) == nil
	if loaded && changed {
		if err := s.launchctl("bootout", service); err != nil {
			return err
		}
		loaded = false
	}
	if loaded {
		return s.launchctl("kickstart", service)
	}
	return s.launchctl("bootstrap", domain, s.LaunchAgentPath())
}

// launchctl runs launchctl with an empty environment and discards its output.
func (s Starter) launchctl(args ...string) error {
	cmd := exec.Command(s.Launchctl, args...)
	cmd.Env = []string{}
	return cmd.Run()
}

// launchAgent is the plist: the installation's stable current path, run at
// load and not kept alive.
func (s Starter) launchAgent() []byte {
	var b bytes.Buffer
	text := func(v string) string {
		var e bytes.Buffer
		_ = xml.EscapeText(&e, []byte(v))
		return e.String()
	}
	fmt.Fprintf(&b, `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key>
	<string>%s</string>
	<key>ProgramArguments</key>
	<array>
		<string>%s</string>
		<string>serve</string>
	</array>
	<key>RunAtLoad</key>
	<true/>
	<key>KeepAlive</key>
	<false/>
</dict>
</plist>
`, text(s.label()), text(filepath.Join(s.Prefix, "current", "bin", "agent-credentials-broker")))
	return b.Bytes()
}

// writeLaunchAgent replaces the plist when its content differs and reports
// whether it did.
func (s Starter) writeLaunchAgent() (bool, error) {
	path := s.LaunchAgentPath()
	want := s.launchAgent()
	if have, err := os.ReadFile(path); err == nil && bytes.Equal(have, want) {
		return false, nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return false, err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".agent-credentials-broker-*.plist")
	if err != nil {
		return false, err
	}
	temp := f.Name()
	_, err = f.Write(want)
	if err == nil {
		err = f.Chmod(0644)
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(temp, path)
	}
	if err != nil {
		_ = os.Remove(temp)
		return false, err
	}
	return true, nil
}

// Handlers are the interface's daemon actions. Neither takes a body.
func (s Starter) Handlers() map[string]Handler {
	return map[string]Handler{
		"daemon.state": func(json.RawMessage) (any, error) { return s.State() },
		"daemon.start": func(json.RawMessage) (any, error) { return s.Start() },
	}
}
