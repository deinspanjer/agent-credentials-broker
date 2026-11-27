# Proposal

## Why

Uploading binary files to a gist requires Git. Tools that let Git call `gh auth git-credential` cannot push from a temporary gist clone in a routed shell, because the wrapper refuses the command and the broker has no gist Git grant.

## What Changes

- Let the owner opt one configured GitHub identity into HTTPS Git authentication for `gist.github.com`. Any process that can reach the broker socket can request the selected credential for that host during its lease. Without the grant, the broker still denies the request.
- Route `gh auth git-credential get`, `store`, and `erase` through the broker's Git helper, including outside a routed checkout. The helper selects one credential from the Git request and stops Git on denial, lock, or an unavailable daemon.
- Make HTTPS Git ask for authentication before connecting to the gist host from an opted-in routed shell. Tools that explicitly select the broker's helper do not send a matching `.netrc` credential first.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `github-identities`: One identity can grant its token for gist Git requests.
- `provider-clis`: The `gh` wrapper serves the Git credential protocol without starting the real CLI.
- `checkout-routing`: A routed shell can apply host-specific HTTPS settings to a temporary gist clone.

## Impact

Changes affect `config.json`, the Git credential endpoint, the `gh` wrapper, the shell route's Git environment, and the owner docs. No new token or secret store is required.
