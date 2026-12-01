// Command config-app is the broker's configuration app for macOS.
package main

import (
	"os"
	"os/user"
	"time"

	"github.com/deinspanjer/agent-credentials-broker/app"
	"github.com/deinspanjer/agent-credentials-broker/app/webkit"
	"github.com/deinspanjer/agent-credentials-broker/internal/daemon"
)

func main() {
	info := readBuild()
	var home, state string
	if u, err := user.Current(); err == nil && u.HomeDir != "" {
		home, state = u.HomeDir, daemon.StateDir(u.HomeDir)
	}
	starter := app.Starter{
		Daemon:    app.Daemon{Dir: state},
		Prefix:    info.Prefix,
		BundleID:  info.BrokerBundleID,
		Home:      home,
		UID:       os.Getuid(),
		Launchctl: "/bin/launchctl",
		Wait:      10 * time.Second,
	}
	router := app.NewRouter(starter.Handlers())
	webkit.Run(webkit.Config{
		Title:  "Agent Credentials Broker",
		Files:  app.Interface(),
		Handle: router.Handle,
	})
}
