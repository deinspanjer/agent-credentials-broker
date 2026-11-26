# Proposal

## Why

Installed provider wrappers and the broker share one executable. If Git starts the credential helper under a provider wrapper's name, that process starts the provider CLI instead of answering Git.

## What Changes

- Start the broker's credential entry point regardless of which provider wrapper launched Git.
- Verify the built and installed command names against a stub broker and real Git.
- Check direct App Git's effective remote URLs before every invocation.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `provider-clis`: Git children of packaged `gh` and `bkt` receive the broker's grant for the selected URL.
- `github-apps`: A password-bearing granted remote stops direct App Git before any subcommand runs.

## Impact

The wrappers retain their existing authentication and refusal rules. No configuration changes are required.
