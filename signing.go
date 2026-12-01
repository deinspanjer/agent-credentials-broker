package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/deinspanjer/agent-credentials-broker/internal/daemon"
)

const signingPassEnv = "AGENT_CREDENTIALS_BROKER_SSH_ASKPASS_VALUE"

func runSigningProgram(args []string) int {
	u, err := user.Current()
	if err != nil {
		return 78
	}
	return runSigningProgramAt(daemon.StateDir(u.HomeDir), args)
}

func runSigningProgramAt(dir string, args []string) int {
	if len(args) < 2 || args[0] != "-Y" {
		return 64
	}
	env := os.Environ()
	switch args[1] {
	case "sign":
		key := signingPublicKey(args[2:])
		if key == "" {
			fmt.Fprintln(os.Stderr, "SSH signing requires one public key path (-f)")
			return 64
		}
		socket, code := signingSocket(dir, key, os.Stderr)
		if code != 0 {
			return code
		}
		env = []string{"PATH=/usr/bin:/bin", "SSH_AUTH_SOCK=" + socket, "SSH_ASKPASS_REQUIRE=never"}
		args = append([]string{"-U"}, args...)
	case "verify", "find-principals", "check-novalidate":
	default:
		return 64
	}
	if syscall.Exec("/usr/bin/ssh-keygen", append([]string{"ssh-keygen"}, args...), env) != nil {
		return 69
	}
	return 0
}

func signingSocket(dir, key string, errOut io.Writer) (string, int) {
	if filepath.Clean(key) == filepath.Join(dir, "routes", "default", "refused.pub") {
		return "", refuseCheckout(errOut)
	}
	r := call(dir, request{Action: "signing-agent", PublicKeyPath: key})
	if r.Code != 0 {
		fmt.Fprintln(errOut, operationError(r))
		return "", r.Code
	}
	if r.SigningSocket == "" {
		return "", 69
	}
	return r.SigningSocket, 0
}

func signingPublicKey(args []string) string {
	var key string
	for i := 0; i < len(args); i++ {
		if args[i] == "-f" {
			if key != "" || i+1 == len(args) || args[i+1] == "" {
				return ""
			}
			i++
			key = args[i]
		}
	}
	return key
}

// Invoked only by ssh-add. OpenSSH changes the prompt on a failed attempt.
func answerSigningPrompt(pass string) int {
	out, err := os.Stdout.Stat()
	if err != nil || out.Mode()&os.ModeNamedPipe == 0 || len(os.Args) != 2 || !strings.HasPrefix(os.Args[1], "Enter passphrase for ") || pass == "" {
		return 1
	}
	if _, err = fmt.Fprintln(os.Stdout, pass); err != nil {
		return 1
	}
	return 0
}

type signingAgent struct {
	socket string
	stop   func()
	loaded func(context.Context) bool
}

// Keep this lease's key separate from any key held by the pilot or desktop
// agent. Lock kills only this process. ssh-add's deadline also bounds the key
// if the broker is killed without a chance to run its cleanup.
func newSigner(dir string) func(context.Context, string, string, time.Time) (*signingAgent, error) {
	return func(ctx context.Context, key, pass string, until time.Time) (*signingAgent, error) {
		ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		if strings.ContainsAny(pass, "\x00\r\n") {
			return nil, errors.New("unusable signing passphrase")
		}
		exe, err := os.Executable()
		if err != nil {
			return nil, errors.New("cannot locate signing helper")
		}
		sub, err := os.MkdirTemp(dir, "sign-")
		if err != nil {
			return nil, errors.New("cannot prepare signing socket")
		}
		socket := filepath.Join(sub, "s")
		cmd := exec.Command("/usr/bin/ssh-agent", "-D", "-a", socket)
		cmd.Env = []string{"PATH=/usr/bin:/bin"}
		if err := cmd.Start(); err != nil {
			os.Remove(sub)
			return nil, errors.New("could not start private SSH agent")
		}
		agent := &signingAgent{socket: socket, stop: func() { _ = cmd.Process.Kill(); _ = cmd.Wait(); _ = os.RemoveAll(sub) }}
		agent.loaded = func(ctx context.Context) bool {
			ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
			defer cancel()
			list := exec.CommandContext(ctx, "/usr/bin/ssh-add", "-L")
			list.Env = []string{"SSH_AUTH_SOCK=" + socket, "PATH=/usr/bin:/bin"}
			out, err := list.Output()
			if err != nil {
				return false
			}
			pub, err := os.ReadFile(key + ".pub")
			if err != nil {
				return false
			}
			expected := strings.Fields(string(pub))
			if len(expected) < 2 {
				return false
			}
			for _, line := range strings.Split(string(out), "\n") {
				f := strings.Fields(line)
				if len(f) >= 2 && f[0] == expected[0] && f[1] == expected[1] {
					return true
				}
			}
			return false
		}
		ready := false
		defer func() {
			if !ready {
				agent.stop()
			}
		}()
		for {
			if st, err := os.Lstat(socket); err == nil && st.Mode()&os.ModeSocket != 0 {
				break
			}
			select {
			case <-ctx.Done():
				return nil, errors.New("private SSH agent did not start")
			case <-time.After(10 * time.Millisecond):
			}
		}
		seconds := int(time.Until(until) / time.Second)
		if seconds < 1 {
			return nil, errors.New("signing lease expired")
		}
		add := exec.CommandContext(ctx, "/usr/bin/ssh-add", "-k", "-t", strconv.Itoa(seconds), key)
		add.Env = []string{"PATH=/usr/bin:/bin", "SSH_AUTH_SOCK=" + socket, "SSH_ASKPASS=" + exe, "SSH_ASKPASS_REQUIRE=force", "APPLE_SSH_ADD_BEHAVIOR=openssh", signingPassEnv + "=" + pass}
		if add.Run() != nil {
			return nil, errors.New("could not load the dedicated signing key with the configured passphrase")
		}
		ready = true
		return agent, nil
	}
}
