package main

import (
	"context"
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"
)

type keychainItem struct{ service, account string }

func keychainService(isle string) string { return "agent-credentials-broker/" + isle }

func presenceItem(isle string) keychainItem {
	return keychainItem{"agent-credentials-broker.touchid", isle}
}

type keychain interface {
	password([]byte) (keychainPassword, keychainStatus)
	touchID(context.Context, keychainItem) ([]byte, keychainStatus)
	addTouchID(keychainItem, []byte) keychainStatus
	delete(keychainItem) keychainStatus
}

// One authentication context per password entry, not one per item.
type keychainPassword interface {
	list(service string) ([]string, keychainStatus)
	read(keychainItem) ([]byte, keychainStatus)
	add(keychainItem, []byte) keychainStatus
	update(keychainItem, []byte) keychainStatus
	close()
}

type keychainStatus int32

const keychainNoSession keychainStatus = 1 // classified at the native boundary

const (
	keychainReadFailed    = "The Keychain store could not read this isle."
	keychainWrongPassword = "The password did not open this isle."
	keychainMissingItem   = "An item in this isle is missing or empty. Run agent-credentials-broker keychain-check."
	keychainTouchCanceled = "Touch ID was cancelled."
	keychainTouchMissing  = "Touch ID is not set up for this isle. Run agent-credentials-broker keychain-touchid."
	keychainNeedsSigning  = "The Keychain store needs the signed build."
	keychainNeedsSession  = "The Keychain store needs a logged-in user session."
)

func classifyKeychainStatus(status keychainStatus, inSession bool) keychainStatus {
	if !inSession && (status == keychainNotInteractive || status == keychainUnavailable) {
		return keychainNoSession
	}
	return status
}

func keychainFailure(status keychainStatus, presence bool) storeFailure {
	switch status {
	case keychainNoSession:
		return keychainNeedsSession
	case keychainNoEntitlement:
		return keychainNeedsSigning
	case keychainNotFound:
		if presence {
			return keychainTouchMissing
		}
		return keychainMissingItem
	case keychainCanceled, keychainNotInteractive:
		if presence {
			return keychainTouchCanceled
		}
	case keychainAuthFailed:
		// SecItem converts LAErrorAuthenticationFailed and other LA failures
		// to errSecAuthFailed, and LAErrorUserCancel to errSecUserCanceled.
		if presence {
			return keychainTouchCanceled
		}
		return keychainWrongPassword
	}
	return keychainReadFailed
}

func keychainPasswordFailure(status keychainStatus) storeFailure {
	// In a user session, an incorrect application password can cause
	// LocalAuthentication to ask for another password. The noninteractive
	// context forbids the prompt, so SecItem returns errSecInteractionNotAllowed.
	if status == keychainNotInteractive {
		return keychainWrongPassword
	}
	return keychainFailure(status, false)
}

func validKeychainPassword(p []byte) bool {
	return len(p) >= 1 && len(p) <= 190 && utf8.Valid(p)
}

func validKeychainName(name string) bool {
	return name != "" && utf8.ValidString(name) && !strings.ContainsFunc(name, func(r rune) bool {
		return r < 0x20 || r == 0x7f
	})
}

type keychainSettings struct {
	Fields  map[string]string `json:"fields"`
	TouchID bool              `json:"touchID"`
}

type keychainIsle struct {
	keychainSettings
	name     string
	keychain keychain
}

func newKeychainIsle(name string, raw json.RawMessage) (isle, error) {
	var settings keychainSettings
	if err := decodeStoreSettings(raw, &settings); err != nil {
		return nil, err
	}
	if len(settings.Fields) == 0 {
		return nil, configDiagnostic("Keychain needs at least one item mapping")
	}
	for credential, item := range settings.Fields {
		if strings.TrimSpace(credential) == "" || !validKeychainName(credential) || !validKeychainName(item) {
			return nil, configDiagnostic("invalid Keychain item mapping")
		}
	}
	return keychainIsle{settings, name, nativeKeychain{}}, nil
}

func (k keychainIsle) names() []string { return slices.Sorted(maps.Keys(k.Fields)) }

func (k keychainIsle) locator(name, isleID string) storeLocator {
	return storeLocator{"keychain", isleID, k.Fields[name]}
}

func (k keychainIsle) methods() []unlockMethod {
	password := unlockMethod{ID: "password", Label: "Keychain password", Input: true, Prompt: "Isle password", Failure: keychainReadFailed}
	if k.TouchID {
		return []unlockMethod{{ID: "touchid", Label: "Touch ID", Failure: keychainReadFailed}, password}
	}
	return []unlockMethod{password}
}

func (k keychainIsle) load(ctx context.Context, method string, password []byte, _ toolPaths) (map[string]string, error) {
	switch method {
	case "touchid":
		var status keychainStatus
		password, status = k.keychain.touchID(ctx, presenceItem(k.name))
		if status != keychainOK {
			clear(password)
			return nil, keychainFailure(status, true)
		}
	case "password":
	default:
		return nil, storeFailure(keychainReadFailed)
	}
	defer clear(password)
	if !validKeychainPassword(password) {
		return nil, storeFailure(keychainReadFailed)
	}
	auth, status := k.keychain.password(password)
	if status != keychainOK {
		return nil, keychainFailure(status, false)
	}
	defer auth.close()
	service := keychainService(k.name)
	values := make(map[string]string, len(k.Fields))
	for _, name := range k.names() {
		if ctx.Err() != nil {
			clear(values)
			return nil, storeFailure(keychainReadFailed)
		}
		value, status := auth.read(keychainItem{service, k.Fields[name]})
		if status != keychainOK || len(value) == 0 {
			clear(value)
			clear(values)
			if status == keychainOK {
				status = keychainNotFound
			}
			return nil, keychainPasswordFailure(status)
		}
		values[name] = string(value)
		clear(value)
	}
	return values, nil
}
