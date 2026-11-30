package main

import (
	"context"
	"encoding/json"
	"maps"
	"slices"

	"github.com/deinspanjer/agent-credentials-broker/internal/keychain"
)

func keychainFailure(status keychain.Status, presence bool) storeFailure {
	return storeFailure(keychain.FailureFor(status, presence))
}

func keychainPasswordFailure(status keychain.Status) storeFailure {
	return storeFailure(keychain.PasswordFailureFor(status))
}

type keychainSettings struct {
	Fields  map[string]string `json:"fields"`
	TouchID bool              `json:"touchID"`
}

type keychainIsle struct {
	keychainSettings
	name     string
	keychain keychain.Store
}

func newKeychainIsle(name string, raw json.RawMessage) (isle, error) {
	var settings keychainSettings
	if err := json.Unmarshal(raw, &settings); err != nil {
		return nil, err
	}
	return keychainIsle{settings, name, keychain.Native{}}, nil
}

func (k keychainIsle) names() []string { return slices.Sorted(maps.Keys(k.Fields)) }

func (k keychainIsle) methods() []unlockMethod {
	password := unlockMethod{ID: "password", Label: "Keychain password", Input: true, Prompt: "Isle password", Failure: keychain.ReadFailed}
	if k.TouchID {
		return []unlockMethod{{ID: "touchid", Label: "Touch ID", Failure: keychain.ReadFailed}, password}
	}
	return []unlockMethod{password}
}

func (k keychainIsle) load(ctx context.Context, method string, password []byte, _ toolPaths) (map[string]string, error) {
	switch method {
	case "touchid":
		var status keychain.Status
		password, status = k.keychain.TouchID(ctx, keychain.PresenceItem(k.name))
		if status != keychain.OK {
			clear(password)
			return nil, keychainFailure(status, true)
		}
	case "password":
	default:
		return nil, storeFailure(keychain.ReadFailed)
	}
	defer clear(password)
	if !keychain.ValidPassword(password) {
		return nil, storeFailure(keychain.ReadFailed)
	}
	auth, status := k.keychain.Password(password)
	if status != keychain.OK {
		return nil, keychainFailure(status, false)
	}
	defer auth.Close()
	service := keychain.Service(k.name)
	values := make(map[string]string, len(k.Fields))
	for _, name := range k.names() {
		if ctx.Err() != nil {
			clear(values)
			return nil, storeFailure(keychain.ReadFailed)
		}
		value, status := auth.Read(keychain.Item{Service: service, Account: k.Fields[name]})
		if status != keychain.OK || len(value) == 0 {
			clear(value)
			clear(values)
			if status == keychain.OK {
				status = keychain.NotFound
			}
			return nil, keychainPasswordFailure(status)
		}
		values[name] = string(value)
		clear(value)
	}
	return values, nil
}
