package app

import (
	"errors"
	"regexp"

	"github.com/deinspanjer/agent-credentials-broker/internal/config"
	"github.com/deinspanjer/agent-credentials-broker/internal/daemon"
)

const (
	errNotRunning      Error = "The broker is not running."
	errUnsafeDirectory Error = "The broker socket directory must be owned by this user with mode 0700 and must not be a symbolic link."
	errBrokerReply     Error = "The broker sent a reply that the app cannot read."
	errBrokerVersion   Error = daemon.VersionMismatch
	errUnlockFailed    Error = "Could not unlock the isle. Check the configuration and try again."
	errInputEmpty      Error = "Enter the input first."
	errInputTooLong    Error = "This input is too long."
	errLockFailed      Error = "Could not lock the isle. Check the broker and try again."
	errTokenRejected   Error = "GitHub rejected the token."
	errOtherAccount    Error = "This token belongs to a different GitHub account than the one you entered."
	errIdentityFailed  Error = "GitHub did not confirm the token. Try again."
)

// Daemon reaches the broker daemon over its socket in Dir with the client
// that the CLI uses, which applies the directory rule before each connection.
type Daemon struct {
	Dir string
}

// IsleLease is one unlocked isle and its deadline.
type IsleLease struct {
	Isle    string `json:"isle"`
	Expires string `json:"expires"`
}

// Lease is the daemon's lease state after a command.
type Lease struct {
	State   string      `json:"state"`
	Expires string      `json:"expires,omitempty"`
	Isles   []IsleLease `json:"isles,omitempty"`
}

// Method is one unlock method of a configured isle, as the daemon lists it.
type Method struct {
	Isle   string `json:"isle"`
	ID     string `json:"id"`
	Label  string `json:"label"`
	Input  bool   `json:"input"`
	Prompt string `json:"prompt"`
}

// Status is the daemon's lease state and the unlock methods of the current
// configuration. ConfigErrors is set only when the daemon cannot use
// config.json.
type Status struct {
	Lease
	Methods       []Method         `json:"methods"`
	ConfigErrors  []config.Failure `json:"configErrors,omitempty"`
	ConfigMissing bool             `json:"configMissing,omitempty"`
}

// Identity is what GitHub confirmed for a route's token.
type Identity struct {
	Login        string `json:"login"`
	TokenExpires string `json:"tokenExpires,omitempty"` // "" when GitHub reported no expiry
}

type daemonRequest struct {
	Action   string `json:"action"`
	Isle     string `json:"isle,omitempty"`
	Method   string `json:"method,omitempty"`
	Sealed   string `json:"sealed,omitempty"`
	Identity string `json:"identity,omitempty"`
}

type daemonReply struct {
	Status
	Identity
	Code          int    `json:"code"`
	Error         string `json:"error"`
	PublicKey     string `json:"publicKey"`
	UnlockFailure bool   `json:"unlockFailure"`
	ConfigError   string `json:"configError"`
}

// fixedText is a daemon diagnostic that may reach the interface: short, one
// line, and marked by the daemon as fixed text.
var fixedText = regexp.MustCompile(`^[^\x00-\x1f\x7f]{1,256}$`)

func (d Daemon) command(r daemonRequest, limit int64) (daemonReply, error) {
	var reply daemonReply
	switch _, err := daemon.Command(d.Dir, r, limit, &reply, false); {
	case err == nil:
		return reply, nil
	case errors.Is(err, daemon.ErrDirectory):
		return reply, errUnsafeDirectory
	case errors.Is(err, daemon.ErrUnavailable):
		return reply, errNotRunning
	case errors.Is(err, daemon.ErrUnsupported):
		return reply, errBrokerVersion
	default:
		return reply, errBrokerReply
	}
}

// Status reads the daemon's lease state and unlock methods.
func (d Daemon) Status() (Status, error) {
	reply, err := d.command(daemonRequest{Action: "status"}, 2<<20)
	if err != nil {
		return Status{}, err
	}
	if reply.Code != 0 {
		return Status{}, errBrokerReply
	}
	for _, f := range reply.ConfigErrors {
		if !fixedText.MatchString(f.Text) || len(f.Path) > 2048 || len(f.Rule) > 64 {
			return Status{}, errBrokerReply
		}
	}
	if reply.Methods == nil {
		reply.Methods = []Method{}
	}
	return reply.Status, nil
}

// Lock locks isle, or every isle when isle is "".
func (d Daemon) Lock(isle string) (Lease, error) {
	reply, err := d.command(daemonRequest{Action: "lock", Isle: isle}, 2<<20)
	if err != nil {
		return Lease{}, err
	}
	if reply.Code != 0 {
		return Lease{}, errLockFailed
	}
	return reply.Lease, nil
}

// Identity runs the identity check for the GitHub route named route. A
// failure is fixed text: a rejected token, another account, or neither.
func (d Daemon) Identity(route string) (Identity, error) {
	reply, err := d.command(daemonRequest{Action: "identity", Identity: route}, 1<<20)
	if err != nil {
		return Identity{}, err
	}
	switch {
	case reply.Code == 0 && reply.Login != "":
		return reply.Identity, nil
	case reply.Code == 69 && reply.Error == "GitHub rejected the identity check: Unauthorized":
		return Identity{}, errTokenRejected
	case reply.Code == 69 && reply.Error == "GitHub did not confirm the expected account":
		return Identity{}, errOtherAccount
	}
	return Identity{}, errIdentityFailed
}

// Running reports whether a daemon answers on the socket. A directory that
// fails the directory rule is an error, not a stopped daemon.
func (d Daemon) Running() (bool, error) {
	reply, err := d.command(daemonRequest{Action: "status"}, 2<<20)
	if err == errNotRunning {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if reply.Code != 0 {
		return false, errBrokerReply
	}
	return true, nil
}

// Unlock unlocks isle through method. For an input method, input is sealed
// with the daemon's public key, so the socket carries only ciphertext; for a
// local method, input is nil. Unlock clears input before it returns.
func (d Daemon) Unlock(isle, method string, input []byte) (Lease, error) {
	defer clear(input)
	request := daemonRequest{Action: "unlock", Isle: isle, Method: method}
	if input != nil {
		switch {
		case len(input) == 0:
			return Lease{}, errInputEmpty
		case len(input) > daemon.MaxInput:
			return Lease{}, errInputTooLong
		}
		key, err := d.command(daemonRequest{Action: "input-key"}, 4096)
		if err != nil {
			return Lease{}, err
		}
		if key.Code != 0 {
			return Lease{}, errBrokerReply
		}
		sealed, err := daemon.Seal(key.PublicKey, input)
		if err != nil {
			return Lease{}, errBrokerReply
		}
		request.Sealed = sealed
	}
	reply, err := d.command(request, 2<<20)
	if err != nil {
		return Lease{}, err
	}
	if reply.Code == 0 {
		return reply.Lease, nil
	}
	// As Work Status does, show only text that the daemon marks as fixed.
	if reply.Code == 69 {
		text := reply.ConfigError
		if text == "" && reply.UnlockFailure {
			text = reply.Error
		}
		if fixedText.MatchString(text) {
			return Lease{}, Error(text)
		}
	}
	return Lease{}, errUnlockFailed
}
