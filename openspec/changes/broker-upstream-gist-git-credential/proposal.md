# Proposal

## Why

Tools that upload binary files to gists need Git push. GitHub documents fine-grained Gists permissions for REST, not for Git push, so an identity's fine-grained token is not a supported choice for this operation.

## What Changes

- Let `githubUpstream.gistGitCredential` opt the existing classic upstream token into Git authentication for `gist.github.com`. Allow only one gist grant across the upstream route and all identities.
- Confirm the classic token's actor and scopes before returning it with the configured login. Deny a failed check without trying another credential.
- Allow upstream writes with the extra `gist` scope only when the upstream route also grants gist Git access.
- Enable proactive authentication to the gist host from a shell routed to the personal identity when the upstream grant is active.

This weakens the decision that the upstream token never leaves the daemon. With this opt-in, any process that can reach the broker socket can request the token during its lease. The token retains all its GitHub scopes once returned.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `github-identities`: One configured route can grant credentials for Git on the gist host.
- `github-comments`: Upstream writes accept the `gist` scope only with the upstream gist grant.
- `github-upstream-edits`: Upstream edits use the same conditional scope policy as other upstream writes.
- `checkout-routing`: Personal routed shells can authenticate a temporary gist clone with the upstream grant.

## Impact

The configuration, Git credential helper, upstream GitHub requests, shell route projection, and user documentation change. No new store binding is required.
