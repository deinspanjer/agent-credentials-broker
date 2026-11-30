// Package keychain reads and writes the broker's Keychain items: an isle's
// items, each under the isle's password, and the optional user-presence item
// that holds that password. The daemon, the CLI, and the configuration app
// use it. Statuses are Security framework result codes; failures are fixed
// text.
package keychain

import (
	"context"
	"slices"
	"strings"
	"unicode/utf8"
)

type Item struct{ Service, Account string }

func Service(isle string) string { return "agent-credentials-broker/" + isle }

func PresenceItem(isle string) Item {
	return Item{"agent-credentials-broker.touchid", isle}
}

type Store interface {
	Password([]byte) (Password, Status)
	TouchID(context.Context, Item) ([]byte, Status)
	AddTouchID(Item, []byte) Status
	Delete(Item) Status
}

// One authentication context per password entry, not one per item.
type Password interface {
	List(service string) ([]string, Status)
	Read(Item) ([]byte, Status)
	Add(Item, []byte) Status
	Update(Item, []byte) Status
	Close()
}

type Status int32

const NoSession Status = 1 // classified at the native boundary

const (
	ReadFailed    = "The Keychain store could not read this isle."
	WrongPassword = "The password did not open this isle."
	MissingItem   = "An item in this isle is missing or empty. Run agent-credentials-broker keychain-check."
	TouchCanceled = "Touch ID was cancelled."
	TouchMissing  = "Touch ID is not set up for this isle. Run agent-credentials-broker keychain-touchid."
	NeedsSigning  = "The Keychain store needs the signed build."
	NeedsSession  = "The Keychain store needs a logged-in user session."
)

func Classify(status Status, inSession bool) Status {
	if !inSession && (status == NotInteractive || status == Unavailable) {
		return NoSession
	}
	return status
}

// A Failure is fixed text for a status.
type Failure string

func (f Failure) Error() string { return string(f) }

func FailureFor(status Status, presence bool) Failure {
	switch status {
	case NoSession:
		return NeedsSession
	case NoEntitlement:
		return NeedsSigning
	case NotFound:
		if presence {
			return TouchMissing
		}
		return MissingItem
	case Canceled, NotInteractive:
		if presence {
			return TouchCanceled
		}
	case AuthFailed:
		// SecItem converts LAErrorAuthenticationFailed and other LA failures
		// to errSecAuthFailed, and LAErrorUserCancel to errSecUserCanceled.
		if presence {
			return TouchCanceled
		}
		return WrongPassword
	}
	return ReadFailed
}

func PasswordFailureFor(status Status) Failure {
	// In a user session, an incorrect application password can cause
	// LocalAuthentication to ask for another password. The noninteractive
	// context forbids the prompt, so SecItem returns errSecInteractionNotAllowed.
	if status == NotInteractive {
		return WrongPassword
	}
	return FailureFor(status, false)
}

func ValidPassword(p []byte) bool {
	return len(p) >= 1 && len(p) <= 190 && utf8.Valid(p)
}

func ValidName(name string) bool {
	return name != "" && utf8.ValidString(name) && !strings.ContainsFunc(name, func(r rune) bool {
		return r < 0x20 || r == 0x7f
	})
}

// A Writer changes one isle's items after it has proved the isle's password.
type Writer struct {
	store Store
	auth  Password
	isle  string
	items []string
}

// Open proves password for isle. An isle with items must open one of them
// with it; an isle without items takes it as its first password. Close the
// writer after use.
func Open(store Store, isle string, password []byte) (*Writer, error) {
	auth, status := store.Password(password)
	if status != OK {
		return nil, FailureFor(status, false)
	}
	items, status := auth.List(Service(isle))
	if status != OK {
		auth.Close()
		return nil, PasswordFailureFor(status)
	}
	if len(items) > 0 {
		// The isle already has a password. Prove it before any change.
		value, status := auth.Read(Item{Service(isle), slices.Min(items)})
		clear(value)
		if status != OK {
			auth.Close()
			return nil, PasswordFailureFor(status)
		}
	}
	return &Writer{store, auth, isle, items}, nil
}

// Empty reports whether the isle had no item when it was opened.
func (w *Writer) Empty() bool { return len(w.items) == 0 }

// Set saves value as the isle's item account. An existing item changes in
// place and keeps its access control. The isle's first item removes a stale
// user-presence item, which would hold an earlier password.
func (w *Writer) Set(account string, value []byte) error {
	item := Item{Service(w.isle), account}
	if w.Empty() {
		if err := Remove(w.store, PresenceItem(w.isle)); err != nil {
			return err
		}
	}
	if slices.Contains(w.items, account) {
		if status := w.auth.Update(item, value); status != OK {
			return PasswordFailureFor(status)
		}
		return nil
	}
	if status := w.auth.Add(item, value); status != OK {
		return FailureFor(status, false)
	}
	return nil
}

// SetPresence replaces the isle's user-presence item with password, which
// the caller opened the writer with.
func (w *Writer) SetPresence(password []byte) error {
	item := PresenceItem(w.isle)
	if err := Remove(w.store, item); err != nil {
		return err
	}
	if status := w.store.AddTouchID(item, password); status != OK {
		return FailureFor(status, false)
	}
	return nil
}

func (w *Writer) Close() { w.auth.Close() }

// Remove deletes item; an item that does not exist is already removed.
func Remove(store Store, item Item) error {
	status := store.Delete(item)
	if status == OK || status == NotFound {
		return nil
	}
	return FailureFor(status, false)
}
