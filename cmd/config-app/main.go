// Command config-app is the broker's configuration app for macOS.
package main

import (
	"github.com/deinspanjer/agent-credentials-broker/app"
	"github.com/deinspanjer/agent-credentials-broker/app/webkit"
)

func main() {
	router := app.NewRouter(map[string]app.Handler{})
	webkit.Run(webkit.Config{
		Title:  "Agent Credentials Broker",
		Files:  app.Interface(),
		Handle: router.Handle,
	})
}
