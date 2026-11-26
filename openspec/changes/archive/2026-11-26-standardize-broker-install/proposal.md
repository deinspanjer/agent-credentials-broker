# Standardize the broker name and install the extension

## Why

The first release needs one name and an installation independent of the checkout. Rebuilding the checkout must not replace executable code a running daemon still uses.

## What Changes

- **BREAKING:** Use `agent-credentials-broker` as the package, extension, and state directory name. Rename the refused remote protocol, route aliases, and default signing key path. A user moves state and the key pair by hand; the broker does not migrate either.
- Build a complete extension into an immutable versioned directory and publish it through `PREFIX/current`. Keep user commands at that stable path. Retain the scratch build and the existing signing rules.
- Activate folder updates by adding the same `PREFIX/current` path again and selecting **Reinstall**. Restart the broker daemon and unlock in Work Status. Managed-file OpenCode loads the new plugin without a restart.
- Correct the old `gh-agent` examples and the list of shells that bypass startup functions.

## Capabilities

### New Capabilities

- `extension-installation`: Names, package contents, immutable releases, and activation from a folder install.

### Modified Capabilities

- `checkout-routing`: Route commands run from the installed package.
- `commit-signing`: Rename the default signing key.
- `github-comments`: Use routed `gh` for granted repositories and `gh-agent upstream` for upstream posts.
- `keychain-store`: Installation preserves the existing signing contract.
- `provider-clis`: Include `dash` and `ksh` among the shells with function bypass.
- `secret-stores`: Use routed `gh` in the daily-token failure scenarios.

## Impact

The installer builds code locally and uses no provider credential. A user may select a Developer ID identity and profile for signing. A build or signing failure leaves the active package alone. The extension ID change requires a new permission grant, and moving state requires stopping the old daemon and unlocking again.
