//go:build !brokerdev

package devbuild

// Enabled is false in a shipped build.
const Enabled = false

// State is "" in a shipped build: the account's state directory applies.
func State() string { return "" }

// WatchParent does nothing in a shipped build.
func WatchParent(func()) {}
