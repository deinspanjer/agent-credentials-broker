package items

import (
	"errors"
	"unicode/utf8"

	"github.com/deinspanjer/agent-credentials-broker/internal/config"
	"github.com/deinspanjer/agent-credentials-broker/internal/keychain"
)

const KeychainInvalid Failure = "Use an isle and item name without control characters, an isle password of 1 to 190 UTF-8 bytes, and a value."

// SaveKeychainItem saves value as the item account of isle, under the isle's
// password, with the code that keychain-set and keychain-touchid use. For
// the isle's first item, password becomes the isle's password. With touchID,
// it then saves the password behind the user-presence check, whether or not
// Touch ID is available now; a failed item save writes no such item. The
// caller keeps password and value and clears them.
func SaveKeychainItem(store keychain.Store, isle, account string, password, value []byte, touchID bool) error {
	if !config.ValidName(isle) || !utf8.ValidString(isle) || !keychain.ValidName(account) ||
		!keychain.ValidPassword(password) || len(value) == 0 {
		return KeychainInvalid
	}
	w, err := keychain.Open(store, isle, password)
	if err != nil {
		return keychainFailure(err)
	}
	defer w.Close()
	if err := w.Set(account, value); err != nil {
		return keychainFailure(err)
	}
	if touchID {
		if err := w.SetPresence(password); err != nil {
			return keychainFailure(err)
		}
	}
	return nil
}

func keychainFailure(err error) Failure {
	var f keychain.Failure
	if errors.As(err, &f) {
		return Failure(f)
	}
	return Failure(keychain.ReadFailed)
}
