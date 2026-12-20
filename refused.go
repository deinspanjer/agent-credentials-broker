package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
)

const refusedMessage = "agent-credentials-broker: checkout refused; granted remotes need different signers"
const refusedRecovery = `Run "$BROKER_BIN/agent-credentials-broker" checkout-route exclude CHECKOUT with BROKER_BIN set to the installed bin directory.`

func refusalDetails(remotes []routeRemote) string {
	var details []string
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
	return strings.Join(details, ", ")
}

func refuseCheckout(out io.Writer) int {
	var remotes []routeRemote
	msg := refusedMessage
	if json.Unmarshal([]byte(os.Getenv("AGENT_CREDENTIALS_BROKER_REFUSED_REMOTES")), &remotes) == nil && len(remotes) > 0 {
		msg += ": " + refusalDetails(remotes)
	}
	fmt.Fprintln(out, msg+". "+refusedRecovery)
	return 77
}
