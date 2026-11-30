package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"

	brokerconfig "github.com/deinspanjer/agent-credentials-broker/internal/config"
)

const refusedMessage = "agent-credentials-broker: checkout refused; granted remotes need different signers"
const refusedRecovery = `Run node "$BROKER_BIN/checkout-route.mjs" exclude CHECKOUT with BROKER_BIN set to the installed bin directory.`

func refuseCheckout(out io.Writer) int {
	var remotes []struct {
		Name    string
		Targets []struct {
			Route          string
			Signing        bool
			CommitIdentity *brokerconfig.CommitIdentity
		}
	}
	var details []string
	if json.Unmarshal([]byte(os.Getenv("AGENT_CREDENTIALS_BROKER_REFUSED_REMOTES")), &remotes) == nil {
		for _, remote := range remotes {
			var routes []string
			seen := make(map[string]bool)
			for _, target := range remote.Targets {
				route := fmt.Sprintf("%q", target.Route)
				if target.CommitIdentity != nil {
					route += ": unsigned bot"
				} else if !target.Signing {
					route += ": no signer"
				}
				if !seen[route] {
					routes = append(routes, route)
					seen[route] = true
				}
			}
			details = append(details, fmt.Sprintf("%q (%s)", remote.Name, strings.Join(routes, ", ")))
		}
	}
	msg := refusedMessage
	if len(details) != 0 {
		msg += ": " + strings.Join(details, ", ")
	}
	fmt.Fprintln(out, msg+". "+refusedRecovery)
	return 77
}
