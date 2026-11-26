# Proposal

## Why

Inherited Git headers and reused credential names can bypass credential selection. Unchecked socket directories, token-display flags, and destructive Keychain replacement can expose a secret or lose a working credential.

## What Changes

- A routed Git fetch or push uses the selected broker credential, not HTTP headers inherited from Git configuration.
- **BREAKING:** Reject credential names shared between incompatible roles. Both `config-check` and Work Status report the conflict without naming the credential.
- Work Status checks the socket directory before connecting, including before fetching the public input key or submitting a sealed unlock.
- Updating a Keychain item changes its value in place. Failure leaves the old item usable.
- Routed `gh` and the App's explicit `gh` command refuse token-display flags without requesting a token. Ordinary `gh auth status` remains available.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `checkout-routing`: Isolate routed Git HTTPS authentication from inherited HTTP headers.
- `config-diagnostics`: Reject incompatible credential role assignments.
- `secret-stores`: Check the socket directory before Work Status connects.
- `keychain-store`: Preserve access control and the existing item when replacement fails.
- `provider-clis`: Refuse `gh auth status` token-display flags.
- `github-apps`: Apply the same `gh` restriction to App commands.

## Impact

The broker uses the credentials and grants named in configuration. Agent shells gain no route, permission, or fallback. Work Status sends only sealed input, and `keychain-set` continues to read the value from a terminal with echo off.
