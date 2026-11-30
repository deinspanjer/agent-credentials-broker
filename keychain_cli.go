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
	store  keychain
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
	cfg, err := loadConfig(filepath.Join(stateDir(u.HomeDir), "config.json"), storeTypes)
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
	item := keychainItem{service: keychainService(isle)}
	switch cmd {
	case "keychain-set", "keychain-delete":
		if len(args) != 3 || !validKeychainName(args[2]) {
			return c.fail(64, keychainUsage)
		}
		item.account = args[2]
		if cmd == "keychain-delete" {
			return c.remove(item)
		}
	case "keychain-touchid":
		if len(args) != 3 || args[2] != "on" && args[2] != "off" {
			return c.fail(64, keychainUsage)
		}
		if args[2] == "off" {
			return c.remove(presenceItem(isle))
		}
	case "keychain-check":
		return c.check(isle, args[2:])
	default:
		return c.fail(64, keychainUsage)
	}
	return c.set(isle, item, cmd == "keychain-touchid")
}

func (c keychainCLI) remove(item keychainItem) int {
	status := c.store.delete(item)
	if status == keychainOK || status == keychainNotFound {
		return 0
	}
	return c.fail(69, string(keychainFailure(status, false)))
}

func (c keychainCLI) set(isle string, item keychainItem, touchID bool) int {
	password, err := c.input.readSecret("Isle password: ")
	defer clear(password)
	if err != nil || !validKeychainPassword(password) {
		return c.fail(64, "Use an isle password of 1 to 190 UTF-8 bytes.")
	}
	auth, status := c.store.password(password)
	if status != keychainOK {
		return c.fail(69, string(keychainFailure(status, false)))
	}
	defer auth.close()
	items, status := auth.list(item.service)
	if status != keychainOK {
		return c.fail(69, string(keychainPasswordFailure(status)))
	}
	if len(items) == 0 {
		if touchID {
			return c.fail(69, "Set an item in this isle before turning on Touch ID.")
		}
		confirm, err := c.input.readSecret("Confirm isle password: ")
		same := bytes.Equal(password, confirm)
		clear(confirm)
		if err != nil || !same {
			return c.fail(64, "The isle passwords did not match.")
		}
	} else {
		// The isle already has a password. Prove it before any change.
		value, status := auth.read(keychainItem{item.service, slices.Min(items)})
		clear(value)
		if status != keychainOK {
			return c.fail(69, string(keychainPasswordFailure(status)))
		}
	}
	if touchID {
		item := presenceItem(isle)
		if code := c.remove(item); code != 0 {
			return code
		}
		if status := c.store.addTouchID(item, password); status != keychainOK {
			return c.fail(69, string(keychainFailure(status, false)))
		}
		return 0
	}
	value, err := c.input.readSecret("Item value: ")
	defer clear(value)
	if err != nil || len(value) == 0 {
		return c.fail(64, "Enter a non-empty item value.")
	}
	if len(items) == 0 {
		if code := c.remove(presenceItem(isle)); code != 0 {
			return code
		}
	}
	if slices.Contains(items, item.account) {
		if status := auth.update(item, value); status != keychainOK {
			return c.fail(69, string(keychainPasswordFailure(status)))
		}
		return 0
	}
	if status := auth.add(item, value); status != keychainOK {
		return c.fail(69, string(keychainFailure(status, false)))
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
			if !validKeychainName(name) {
				return c.fail(64, keychainUsage)
			}
			items[name] = name
		}
	}
	password, err := c.input.readSecret("Isle password: ")
	defer clear(password)
	if err != nil || !validKeychainPassword(password) {
		return c.fail(64, "Use an isle password of 1 to 190 UTF-8 bytes.")
	}
	auth, status := c.store.password(password)
	if status != keychainOK {
		return c.fail(69, string(keychainFailure(status, false)))
	}
	defer auth.close()
	code := 0
	service := keychainService(isle)
	for _, name := range names {
		value, status := auth.read(keychainItem{service, items[name]})
		empty := len(value) == 0
		clear(value)
		var result string
		switch {
		case status == keychainNotFound:
			result, code = "missing", 69
		case status != keychainOK:
			return c.fail(69, string(keychainPasswordFailure(status)))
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
