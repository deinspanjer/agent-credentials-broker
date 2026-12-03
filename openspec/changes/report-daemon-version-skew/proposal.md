# Proposal

## Why

Installing an update can leave the previous daemon running. When that daemon does not support a command, its reply can look like a route denial, sending users to edit a configuration that already works.

## What Changes

- Tell users to restart the broker with the installed build when the running daemon cannot handle a socket operation.
- Keep compatible operations available across builds. A genuine route, lease, or configuration refusal keeps its own diagnostic.
- End an unsupported operation without retrying, choosing another credential, or forwarding the daemon's reply text.
- Require confirmation of the credential selection policy before using a successful credential reply. Preserve the legacy oversized-request and configuration-error diagnostics.

## Capabilities

### Modified Capabilities

- `extension-installation`: Report when an installed command needs a daemon restart.

## Impact

The daemon's Unix socket, its Go clients, and Work Status. The change adds no credential, provider operation, or configuration setting.
