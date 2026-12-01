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
	"github.com/deinspanjer/agent-credentials-broker/internal/keychain"
)

func main() {
	info := readBuild()
	var home, state string
	if u, err := user.Current(); err == nil && u.HomeDir != "" {
		home, state = u.HomeDir, daemon.StateDir(u.HomeDir)
	}
	configPath := filepath.Join(state, "config.json")
	broker := app.Daemon{Dir: state}
	starter := app.Starter{
		Daemon:    broker,
		Prefix:    info.Prefix,
		BundleID:  info.BrokerBundleID,
		Home:      home,
		UID:       os.Getuid(),
		Launchctl: "/bin/launchctl",
		Wait:      10 * time.Second,
	}
	setup := &app.Setup{
		Version:    info.Version,
		ConfigPath: configPath,
		Home:       home,
		// Detection reports the Keychain usable only when this program's one
		// access group is the one that the signed build recorded.
		Detect: func(ctx context.Context) detect.Report {
			return detect.Detect(ctx, detect.System(configPath, info.AccessGroup))
		},
		Keychain: keychain.Native{},
		Stores:   app.SystemStores(),
		Daemon:   broker,
		Timeout:  2 * time.Minute, // a store's own prompt waits for the user
	}
	handlers := starter.Handlers()
	maps.Copy(handlers, setup.Handlers())
	maps.Copy(handlers, app.Home{ConfigPath: configPath, Daemon: broker}.Handlers())
	router := app.NewRouter(handlers)
	webkit.Run(webkit.Config{
		Title:  "Agent Credentials Broker",
		Files:  app.Interface(),
		Handle: router.Handle,
	})
}
