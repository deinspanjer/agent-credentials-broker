package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"os/user"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	brokerconfig "github.com/deinspanjer/agent-credentials-broker/internal/config"
	"github.com/deinspanjer/agent-credentials-broker/internal/daemon"
	"github.com/deinspanjer/agent-credentials-broker/internal/devbuild"
	"github.com/deinspanjer/agent-credentials-broker/internal/keychain"
)

const timeout = daemon.CommandTimeout

func privateDir(dir string) error {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	return daemon.CheckDir(dir)
}

func (b *broker) ServeHTTP(w http.ResponseWriter, h *http.Request) {
	if h.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set(daemon.CredentialPolicyHeader, daemon.CredentialPolicy)
	if policy := h.Header.Values(daemon.CredentialPolicyHeader); len(policy) > 0 &&
		!daemon.ConfirmsCredentialPolicy(h.Header) {
		w.WriteHeader(http.StatusNotImplemented)
		return
	}
	switch h.URL.Path {
	case "/git-credential":
		b.serveGitCredential(w, h)
	case "/git-public-read":
		b.serveGitPublicRead(w, h)
	case "/cli-credential":
		b.serveCLICredential(w, h)
	case "/github-app/status", "/github-app/command":
		b.serveApp(w, h)
	case "/command":
		b.serveCommand(w, h)
	default:
		w.WriteHeader(http.StatusNotImplemented)
	}
}

func (b *broker) serveCommand(w http.ResponseWriter, h *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	respond := func(status int, r reply) {
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(r)
	}
	// Find the action before enforcing the schemas of the commands we know.
	// An unknown action can carry arguments this daemon has never seen.
	body, err := io.ReadAll(http.MaxBytesReader(w, h.Body, daemon.MaxCommandBytes))
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		// Clients without policy negotiation read command errors only on 200.
		respond(http.StatusOK, failure(64, invalidBrokerRequest))
		return
	}
	var envelope struct{ Action string }
	if err != nil || json.Unmarshal(body, &envelope) != nil || envelope.Action == "" {
		respond(http.StatusBadRequest, failure(64, invalidBrokerRequest))
		return
	}
	switch envelope.Action {
	case "input-key", "status", "signing-status", "signing-agent", "lock", "unlock",
		"identity", "remote-head", "bitbucket-read", "gh-upstream":
	default:
		respond(http.StatusNotImplemented, failure(64, unknownBrokerCommand))
		return
	}
	d := json.NewDecoder(bytes.NewReader(body))
	d.DisallowUnknownFields()
	var command request
	if d.Decode(&command) != nil {
		respond(http.StatusBadRequest, failure(64, invalidBrokerRequest))
		return
	}
	ctx, cancel := context.WithTimeout(h.Context(), timeout)
	defer cancel()
	r := b.handle(ctx, command)
	if r.Error == invalidBrokerRequest {
		respond(http.StatusBadRequest, r)
		return
	}
	respond(http.StatusOK, r)
}

func serve(ctx context.Context, dir string, b *broker) error {
	if err := privateDir(dir); err != nil {
		return err
	}
	guard, err := os.OpenFile(filepath.Join(dir, "daemon.lock"), os.O_RDWR|os.O_CREATE|syscall.O_NOFOLLOW, 0600)
	if err != nil {
		return err
	}
	defer guard.Close()
	if err := syscall.Flock(int(guard.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return errors.New("another broker holds the daemon lock")
	}
	path := filepath.Join(dir, "broker.sock")
	if info, err := os.Lstat(path); err == nil {
		if info.Mode()&os.ModeSocket == 0 {
			return errors.New("broker socket path occupied by another file")
		}
		if err := os.Remove(path); err != nil {
			return err
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	l, err := net.Listen("unix", path)
	if err != nil {
		return err
	}
	defer l.Close()
	if err := os.Chmod(path, 0600); err != nil {
		return err
	}
	server := &http.Server{Handler: b, ReadTimeout: 5 * time.Second, WriteTimeout: timeout + 5*time.Second, IdleTimeout: 5 * time.Second, MaxHeaderBytes: 4096,
		BaseContext: func(net.Listener) context.Context { return ctx }}
	stop := context.AfterFunc(ctx, func() { _ = server.Close() })
	defer stop()
	err = server.Serve(l)
	b.mu.Lock()
	b.appStopping = true
	b.mu.Unlock()
	b.handle(context.Background(), request{Action: "lock"})
	wait := make(chan struct{})
	go func() { b.appWork.Wait(); close(wait) }()
	timer := time.NewTimer(10 * time.Second)
	defer timer.Stop()
	select {
	case <-wait:
	case <-timer.C:
	}
	if err != http.ErrServerClosed {
		return err
	}
	return nil
}

func call(dir string, r request) reply {
	var result reply
	limit := int64(4096)
	switch r.Action {
	case "status", "lock":
		limit = 2 << 20
	case "gh-upstream":
		limit = 8 << 20 // a 1 MiB job log can grow sixfold as JSON
	}
	signing := r.Action == "signing-agent"
	confirmed, err := daemon.Command(dir, r, limit, &result, signing)
	switch err {
	case nil:
		if signing && result.Code == 0 && !confirmed {
			return failure(69, daemon.VersionMismatch)
		}
		return result
	case daemon.ErrResponse:
		return failure(69, "invalid broker response")
	case daemon.ErrUnsupported:
		return failure(69, daemon.VersionMismatch)
	case daemon.ErrRequestTooLarge:
		return failure(64, daemon.ErrRequestTooLarge.Error())
	default:
		return unavailableBroker()
	}
}

const brokerNotRunning = "agent-credentials-broker: the broker is not running."
const writeUncertainMessage = "lease ended; check GitHub before retrying the write"

func unavailableBroker() reply {
	return failure(69, brokerNotRunning)
}

func validIsleID(id string) bool {
	kind, name, ok := strings.Cut(id, "/")
	return ok && brokerconfig.ValidName(kind) && brokerconfig.ValidName(name)
}

func operationError(result reply) string {
	if result.Code == 75 && validIsleID(result.Isle) {
		prefix := "agent-credentials-broker: " + result.Isle + " is locked. Unlock it in Work Status or the configuration app, then "
		if result.Error == writeUncertainMessage {
			return prefix + "check GitHub before retrying the write."
		}
		return prefix + "run the command again."
	}
	return result.Error
}

func runGHAgent(dir string, args []string, out, errOut io.Writer) int {
	result := call(dir, request{Action: "gh-upstream", GHArgs: args})
	if result.Code == 77 && legacyUnsupportedUpstreamForm(args, result.Error) {
		result = failure(69, daemon.VersionMismatch)
	}
	if result.Code != 0 {
		fmt.Fprintln(errOut, operationError(result))
		return result.Code
	}
	if _, err := fmt.Fprint(out, result.Output); err != nil {
		return 74
	}
	if result.Notice != "" {
		fmt.Fprintln(errOut, result.Notice)
	}
	return 0
}

func runBrokerCommand(dir string, r request, out, errOut io.Writer) int {
	result := call(dir, r)
	if result.Code != 0 {
		fmt.Fprintln(errOut, operationError(result))
		return result.Code
	}
	_ = json.NewEncoder(out).Encode(result)
	return 0
}

// runConfigCheck prints every failure as RULE-ID PATH TEXT, or that the file
// is valid. It opens no store and contacts neither the daemon nor a provider.
func runConfigCheck(path string, out, errOut io.Writer) int {
	read := brokerconfig.Read(path)
	failures := read.Failures
	if !read.Exists {
		failures = []brokerconfig.Failure{brokerconfig.OpenFailure()}
	}
	if len(failures) > 0 {
		for _, f := range failures {
			fmt.Fprintln(errOut, f.Line())
		}
		return 69
	}
	if _, err := fmt.Fprintln(out, "config.json is valid"); err != nil {
		return 74
	}
	return 0
}

func dispatchGHAgent(args []string, publicBaseURL string, currentUser func() (*user.User, error), out, errOut io.Writer) int {
	if len(args) > 0 && args[0] == "public" {
		return runGitHubPublic(args[1:], publicBaseURL, out, errOut)
	}
	if len(args) < 2 || args[0] != "upstream" {
		fmt.Fprintln(errOut, githubUpstreamUsage)
		fmt.Fprintln(errOut, githubPublicUsage)
		return 64
	}
	u, err := currentUser()
	if err != nil {
		return 78
	}
	return runGHAgent(daemon.StateDir(u.HomeDir), args[1:], out, errOut)
}

func run() int {
	switch tool := filepath.Base(os.Args[0]); tool {
	case "gh", "bkt":
		u, err := user.Current()
		if err != nil {
			fmt.Fprintln(os.Stderr, "cannot locate account home")
			return 78
		}
		return runProviderCLI(daemon.StateDir(u.HomeDir), tool, os.Args[1:], os.Stderr)
	}
	if filepath.Base(os.Args[0]) == "git-remote-agent-credentials-broker-refused" {
		if len(os.Args) == 3 {
			switch os.Args[2] {
			case "public-read/credentialed-push":
				fmt.Fprintln(os.Stderr, "agent-credentials-broker: the implicit push URL contains credentials. Push to the granted fork instead.")
				return 77
			case "public-read/ambiguous":
				fmt.Fprintln(os.Stderr, "agent-credentials-broker: no unique GitHub route authorizes this public upstream read.")
				return 77
			}
		}
		return refuseCheckout(os.Stderr)
	}
	if filepath.Base(os.Args[0]) == "broker-ssh-keygen" {
		return runSigningProgram(os.Args[1:])
	}
	if filepath.Base(os.Args[0]) == "gh-agent" {
		return dispatchGHAgent(os.Args[1:], "https://api.github.com", user.Current, os.Stdout, os.Stderr)
	}
	if pass, ok := os.LookupEnv(signingPassEnv); ok {
		return answerSigningPrompt(pass)
	}
	if len(os.Args) == 2 && os.Args[1] == onePasswordTokenWorker {
		return runOnePasswordTokenWorker(os.Stdin, os.Stdout)
	}
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "checkout-route":
			return checkoutRoute(os.Args[2:])
		case "build-route":
			if len(os.Args) != 8 || buildRoute(os.Args[2], os.Args[3], os.Args[4], os.Args[5], os.Args[6], os.Args[7]) != nil {
				fmt.Fprintln(os.Stderr, "agent-credentials-broker: could not build the checkout route.")
				return 1
			}
			return 0
		case "keychain-set", "keychain-delete", "keychain-check", "keychain-touchid":
			cli := keychainCLI{
				store: keychain.Native{}, input: stdinTerminal{os.Stdin, os.Stderr},
				out: os.Stdout, errOut: os.Stderr, mapped: readKeychainMappings,
			}
			return cli.run(os.Args[1:])
		}
	}
	if len(os.Args) == 3 && os.Args[1] == "credential" {
		u, err := user.Current()
		if err != nil {
			return 78
		}
		return runGitHelper(daemon.StateDir(u.HomeDir), os.Args[2])
	}
	if len(os.Args) == 4 && os.Args[1] == "credential" && os.Args[2] == "--github-app-command" {
		return runAppGitCommandHelper(os.Args[3])
	}
	if len(os.Args) == 7 && os.Args[1] == "credential" && os.Args[2] == "--public-read" {
		u, err := user.Current()
		if err != nil {
			fmt.Print("quit=true\n\n")
			return 0
		}
		return runGitPublicRead(daemon.StateDir(u.HomeDir), os.Args[3], os.Args[4], os.Args[5], os.Args[6])
	}
	if len(os.Args) == 6 && os.Args[1] == "credential" && os.Args[2] == "--github-app" {
		u, err := user.Current()
		if err != nil {
			return 78
		}
		return runGitHelperAt(daemon.StateDir(u.HomeDir), os.Args[5], os.Args[3], os.Args[4])
	}
	if len(os.Args) >= 2 && os.Args[1] == "github-app" {
		u, err := user.Current()
		if err != nil {
			fmt.Fprintln(os.Stderr, "cannot locate account home")
			return 78
		}
		return runAppCLI(daemon.StateDir(u.HomeDir), os.Args[2:])
	}
	return runDaemonCLI(os.Args[1:], user.Current)
}

func runDaemonCLI(args []string, account func() (*user.User, error)) int {
	if len(args) == 0 || len(args) > 2 || (args[0] == "remote-head" || args[0] == "signing-agent") && len(args) != 2 ||
		len(args) == 2 && (args[1] == "" || args[0] != "remote-head" && args[0] != "lock" &&
			args[0] != "identity" && args[0] != "signing-agent" && args[0] != "config-check") {
		return printUsage()
	}
	switch args[0] {
	case "config-check":
		if len(args) == 2 {
			return runConfigCheck(args[1], os.Stdout, os.Stderr)
		}
	case "serve", "status", "identity", "bitbucket-read", "lock", "remote-head", "signing-status", "signing-agent":
	default:
		return printUsage()
	}
	u, err := account()
	if err != nil {
		fmt.Fprintln(os.Stderr, "cannot locate account home")
		return 78
	}
	dir := daemon.StateDir(u.HomeDir)
	r := request{Action: args[0]}
	switch r.Action {
	case "config-check":
		return runConfigCheck(filepath.Join(dir, "config.json"), os.Stdout, os.Stderr)
	case "serve":
		ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer cancel()
		devbuild.WatchParent(cancel)
		configPath := filepath.Join(dir, "config.json")
		input, err := newInputOpener()
		if err != nil {
			fmt.Fprintln(os.Stderr, "cannot initialize sealed input")
			return 69
		}
		b := broker{home: u.HomeDir, now: time.Now, input: input, check: identity, remoteHead: gitRemoteHead, bitbucketRead: readBitbucket,
			loadStores: func() (storeConfig, error) { return loadConfig(configPath, storeTypes) }}
		b.startSigner = newSigner(dir)
		b.upstream = upstreamWithClient(&http.Client{})
		defer b.handle(context.Background(), request{Action: "lock"})
		if err := serve(ctx, dir, &b); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 69
		}
		return 0
	case "lock":
		if len(args) == 2 {
			r.Isle = args[1]
		}
	case "identity":
		if len(args) == 2 {
			r.Identity = args[1]
		}
	case "signing-agent":
		if len(args) == 2 {
			r.PublicKeyPath = args[1]
		}
	case "remote-head":
		r.Repository = args[1]
	}
	return runBrokerCommand(dir, r, os.Stdout, os.Stderr)
}

func printUsage() int {
	fmt.Fprintln(os.Stderr, "usage: agent-credentials-broker serve|status|config-check [FILE]|checkout-route (show|include|exclude) CHECKOUT|identity [NAME]|bitbucket-read|lock [TYPE/NAME]|remote-head OWNER/REPO|signing-status|signing-agent PUBLIC_KEY")
	fmt.Fprintln(os.Stderr, keychainUsage)
	fmt.Fprintln(os.Stderr, appUsage)
	return 64
}

func main() { os.Exit(run()) }
