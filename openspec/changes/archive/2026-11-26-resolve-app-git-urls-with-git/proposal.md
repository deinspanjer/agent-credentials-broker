# Proposal

## Why

The direct GitHub App launch check can inspect the wrong checkout or miss a password-bearing remote that Git resolves. A Git command must not use an embedded password where the user selected an App credential.

## What Changes

- Ask the selected Git executable to resolve the checkout and its effective fetch and push URLs, including legacy remotes.
- Match repository spellings consistently in App Git, the credential helper, and checkout routing.
- Refuse with a fixed diagnostic if the launcher cannot locate the end of the global options or cannot complete the offline checks.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `github-apps`: Direct App Git checks the invocation's checkout and the targets Git resolves at launch.
- `checkout-routing`: Equivalent URL spellings with percent-encoded unreserved characters use the same grant as the decoded spelling.

## Impact

The App and permission set the caller selected still determine the credential. No configuration changes are required. An invocation with an unrecognized global option or a remote Git cannot fully report can now stop even if its subcommand would not contact that remote.
