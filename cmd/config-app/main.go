// Command config-app is the broker's configuration app for macOS.
package main

import (
	"context"
	"maps"
	"os"
	"os/user"
	"path/filepath"
	"time"

	"github.com/deinspanjer/agent-credentials-broker/app"
	"github.com/deinspanjer/agent-credentials-broker/app/webkit"
	"github.com/deinspanjer/agent-credentials-broker/internal/daemon"
	"github.com/deinspanjer/agent-credentials-broker/internal/detect"
	"github.com/deinspanjer/agent-credentials-broker/internal/devbuild"
	"github.com/deinspanjer/agent-credentials-broker/internal/keychain"
)

// paths is everything outside the app that it reads, writes, or runs.
type paths struct {
	Config      string // STATE/config.json
	Daemon      string // the directory of the daemon's socket
	Home        string // the account's home, where a store program keeps its login
	StarterHome string // the home whose ~/Library/LaunchAgents the launch agent goes in
	Prefix      string // the installation's PREFIX
	BundleID    string // BROKER_BUNDLE_ID
	AccessGroup string // the broker's Keychain access group
	Launchctl   string
}

// resolve takes the paths from the account's home, the state directory, and
// the build's Info.plist values. An isolated run (a development build) uses
// only its state directory: it has no installation, no launch agent, and no
// Keychain access group, so Start refuses and detection reports the Keychain
// unavailable. Store programs still use the account's home.
func resolve(home, state string, isolated bool, info build) paths {
	p := paths{Config: filepath.Join(state, "config.json"), Daemon: state, Home: home}
	if !isolated {
		p.StarterHome, p.Prefix, p.BundleID, p.AccessGroup, p.Launchctl = home, info.Prefix, info.BrokerBundleID, info.AccessGroup, "/bin/launchctl"
	}
	return p
}

// system is what the app opens beyond its paths.
type system struct {
	Keychain keychain.Store
	Stores   app.Stores
	Probes   func(configPath, accessGroup string) detect.Probes
}

func handlers(p paths, version string, sys system) map[string]app.Handler {
	broker := app.Daemon{Dir: p.Daemon}
	starter := app.Starter{
		Daemon:    broker,
		Prefix:    p.Prefix,
		BundleID:  p.BundleID,
		Home:      p.StarterHome,
		UID:       os.Getuid(),
		Launchctl: p.Launchctl,
		Wait:      10 * time.Second,
	}
	setup := &app.Setup{
		Version:    version,
		ConfigPath: p.Config,
		Home:       p.Home,
		// Detection reports the Keychain usable only when this program's one
		// access group is the one that the signed build recorded.
		Detect: func(ctx context.Context) detect.Report {
			return detect.Detect(ctx, sys.Probes(p.Config, p.AccessGroup))
		},
		Keychain: sys.Keychain,
		Stores:   sys.Stores,
		Daemon:   broker,
		Timeout:  2 * time.Minute, // a store's own prompt waits for the user
	}
	out := starter.Handlers()
	maps.Copy(out, setup.Handlers())
	maps.Copy(out, app.Home{ConfigPath: p.Config, Daemon: broker}.Handlers())
	return out
}

func main() {
	devbuild.WatchParent(func() { os.Exit(0) })
	info := readBuild()
	var home, state string
	if u, err := user.Current(); err == nil && u.HomeDir != "" {
		home, state = u.HomeDir, daemon.StateDir(u.HomeDir)
	}
	p := resolve(home, state, devbuild.Enabled, info)
	router := app.NewRouter(handlers(p, info.Version, system{Keychain: keychain.Native{}, Stores: app.SystemStores(), Probes: detect.System}))
	webkit.Run(webkit.Config{
		Title:  "Agent Credentials Broker",
		Files:  app.Interface(),
		Handle: router.Handle,
	})
}
