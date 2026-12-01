package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/user"
	"path/filepath"
	"slices"
	"unicode/utf8"

	"golang.org/x/term"

	brokerconfig "github.com/deinspanjer/agent-credentials-broker/internal/config"
	"github.com/deinspanjer/agent-credentials-broker/internal/daemon"
	"github.com/deinspanjer/agent-credentials-broker/internal/keychain"
)

type secretTerminal interface {
	isTerminal() bool
	readSecret(prompt string) ([]byte, error)
}

type stdinTerminal struct {
	in  *os.File
	out io.Writer
}

func (t stdinTerminal) isTerminal() bool { return term.IsTerminal(int(t.in.Fd())) }

func (t stdinTerminal) readSecret(prompt string) ([]byte, error) {
	fmt.Fprint(t.out, prompt)
	text, err := term.ReadPassword(int(t.in.Fd()))
	fmt.Fprintln(t.out)
	return text, err
}

type keychainCLI struct {
	store  keychain.Store
	input  secretTerminal
	out    io.Writer
	errOut io.Writer
	mapped func(isle string) (map[string]string, error)
}

func readKeychainMappings(isle string) (map[string]string, error) {
	u, err := user.Current()
	if err != nil {
		return nil, errors.New("cannot locate account home")
	}
	cfg, err := loadConfig(filepath.Join(daemon.StateDir(u.HomeDir), "config.json"), storeTypes)
	if err != nil {
		return nil, err
	}
	store, ok := cfg.isles["keychain/"+isle].isle.(keychainIsle)
	if !ok {
		return nil, errors.New("no configured Keychain isle with that name")
	}
	return store.Fields, nil
}

const keychainUsage = "usage: agent-credentials-broker keychain-set|keychain-delete ISLE ITEM; keychain-check ISLE [ITEM...]; keychain-touchid ISLE on|off"

func (c keychainCLI) fail(code int, message string) int {
	fmt.Fprintln(c.errOut, message)
	return code
}

func (c keychainCLI) run(args []string) int {
	if !c.input.isTerminal() {
		return c.fail(64, "Keychain commands require a terminal on standard input.")
	}
	if len(args) < 2 || !brokerconfig.ValidName(args[1]) || !utf8.ValidString(args[1]) {
		return c.fail(64, keychainUsage)
	}
	cmd, isle := args[0], args[1]
	var account string
	switch cmd {
	case "keychain-set", "keychain-delete":
		if len(args) != 3 || !keychain.ValidName(args[2]) {
			return c.fail(64, keychainUsage)
		}
		account = args[2]
		if cmd == "keychain-delete" {
			return c.remove(keychain.Item{Service: keychain.Service(isle), Account: account})
		}
	case "keychain-touchid":
		if len(args) != 3 || args[2] != "on" && args[2] != "off" {
			return c.fail(64, keychainUsage)
		}
		if args[2] == "off" {
			return c.remove(keychain.PresenceItem(isle))
		}
	case "keychain-check":
		return c.check(isle, args[2:])
	default:
		return c.fail(64, keychainUsage)
	}
	return c.set(isle, account, cmd == "keychain-touchid")
}

func (c keychainCLI) remove(item keychain.Item) int {
	if err := keychain.Remove(c.store, item); err != nil {
		return c.fail(69, err.Error())
	}
	return 0
}

func (c keychainCLI) set(isle, account string, touchID bool) int {
	password, err := c.input.readSecret("Isle password: ")
	defer clear(password)
	if err != nil || !keychain.ValidPassword(password) {
		return c.fail(64, "Use an isle password of 1 to 190 UTF-8 bytes.")
	}
	w, err := keychain.Open(c.store, isle, password)
	if err != nil {
		return c.fail(69, err.Error())
	}
	defer w.Close()
	if w.Empty() {
		if touchID {
			return c.fail(69, "Set an item in this isle before turning on Touch ID.")
		}
		confirm, err := c.input.readSecret("Confirm isle password: ")
		same := bytes.Equal(password, confirm)
		clear(confirm)
		if err != nil || !same {
			return c.fail(64, "The isle passwords did not match.")
		}
	}
	if touchID {
		if err := w.SetPresence(password); err != nil {
			return c.fail(69, err.Error())
		}
		return 0
	}
	value, err := c.input.readSecret("Item value: ")
	defer clear(value)
	if err != nil || len(value) == 0 {
		return c.fail(64, "Enter a non-empty item value.")
	}
	if err := w.Set(account, value); err != nil {
		return c.fail(69, err.Error())
	}
	return 0
}

func (c keychainCLI) check(isle string, args []string) int {
	items := make(map[string]string, len(args))
	names := args
	if len(args) == 0 {
		var err error
		items, err = c.mapped(isle)
		if err != nil {
			return c.fail(69, err.Error())
		}
		names = slices.Sorted(maps.Keys(items))
	} else {
		for _, name := range args {
			if !keychain.ValidName(name) {
				return c.fail(64, keychainUsage)
			}
			items[name] = name
		}
	}
	password, err := c.input.readSecret("Isle password: ")
	defer clear(password)
	if err != nil || !keychain.ValidPassword(password) {
		return c.fail(64, "Use an isle password of 1 to 190 UTF-8 bytes.")
	}
	auth, status := c.store.Password(password)
	if status != keychain.OK {
		return c.fail(69, string(keychain.FailureFor(status, false)))
	}
	defer auth.Close()
	code := 0
	service := keychain.Service(isle)
	for _, name := range names {
		value, status := auth.Read(keychain.Item{Service: service, Account: items[name]})
		empty := len(value) == 0
		clear(value)
		var result string
		switch {
		case status == keychain.NotFound:
			result, code = "missing", 69
		case status != keychain.OK:
			return c.fail(69, string(keychain.PasswordFailureFor(status)))
		case empty:
			result, code = "empty", 69
		default:
			result = "ok"
		}
		if _, err := fmt.Fprintln(c.out, name, result); err != nil {
			return c.fail(69, "Could not write the Keychain check results.")
		}
	}
	return code
}
