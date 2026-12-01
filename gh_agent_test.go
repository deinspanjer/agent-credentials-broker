package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"path/filepath"
	"testing"
)

func TestOperationClientsDistinguishLockedIsleFromMissingDaemon(t *testing.T) {
	stub := fixtureSocket(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var cmd request
		_ = json.NewDecoder(r.Body).Decode(&cmd)
		denied := reply{Code: 75, Isle: "keeper/personal", Operation: cmd.Action, Output: "fixture-credential-value"}
		if cmd.Repository == "owner/ungranted" {
			denied = failure(77, "repository not enabled for Git remote HEAD")
		}
		if len(cmd.GHArgs) > 1 && cmd.GHArgs[1] == "create" {
			denied.Error = writeUncertainMessage
		}
		_ = json.NewEncoder(w).Encode(denied)
	}))
	clients := []struct {
		name string
		run  func(string, *bytes.Buffer, *bytes.Buffer) int
	}{
		{"gh-agent", func(dir string, out, errOut *bytes.Buffer) int {
			return runGHAgent(dir, []string{"issue", "comment", "1", "--repo", "other/repo", "--body", "text"}, out, errOut)
		}},
		{"remote-head", func(dir string, out, errOut *bytes.Buffer) int {
			return runBrokerCommand(dir, request{Action: "remote-head", Repository: "owner/repo"}, out, errOut)
		}},
		{"identity", func(dir string, out, errOut *bytes.Buffer) int {
			return runBrokerCommand(dir, request{Action: "identity"}, out, errOut)
		}},
	}
	for _, client := range clients {
		t.Run(client.name, func(t *testing.T) {
			for _, tc := range []struct {
				dir, line string
				code      int
			}{
				{stub, "agent-credentials-broker: keeper/personal is locked. Unlock it in Work Status or the configuration app, then run the command again.", 75},
				{filepath.Join(t.TempDir(), "absent"), "agent-credentials-broker: the broker is not running.", 69},
			} {
				var out, errOut bytes.Buffer
				if code := client.run(tc.dir, &out, &errOut); code != tc.code || out.Len() != 0 || errOut.String() != tc.line+"\n" {
					t.Fatalf("exit %d: %q %q", code, out.String(), errOut.String())
				}
			}
		})
	}
	var out, errOut bytes.Buffer
	if code := runBrokerCommand(stub, request{Action: "remote-head", Repository: "owner/ungranted"}, &out, &errOut); code != 77 ||
		out.Len() != 0 || errOut.String() != "repository not enabled for Git remote HEAD\n" {
		t.Fatal("not-granted remote changed")
	}
	errOut.Reset()
	if code := runGHAgent(stub, []string{"issue", "create"}, &out, &errOut); code != 75 || out.Len() != 0 ||
		errOut.String() != "agent-credentials-broker: keeper/personal is locked. Unlock it in Work Status or the configuration app, then check GitHub before retrying the write.\n" {
		t.Fatal("an uncertain write lost its warning")
	}
}
