# Proposal

## Why

An agent can push to a granted fork but get stuck on a desktop SSH prompt when pulling from its public upstream. An owner should be able to authorize the agent with the fork's existing lease and keep using SSH in their own terminal.

## What Changes

- In a routed GitHub checkout, ordinary Git reads from an ungranted public GitHub remote use the fork route's lease. Remote names, branch tracking and the configured desktop transport need no changes.
- Check the lease before Git contacts the upstream, including when GitHub would serve it anonymously. If authorized, fetch over HTTPS without sending a GitHub token. A private or missing upstream fails without prompting or changing credentials.
- Show the upstream as a lease-gated public read, distinct from a granted remote. The upstream gains no push grant and cannot become the default identity for `gh` or signing.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `checkout-routing`: an agent shell can read a public upstream alongside a granted GitHub remote while the route is unlocked.

## Impact

The checkout route generator, Git credential helper, daemon, and routing documentation change. The daemon releases an authorization decision, not a credential, for this read. No account, token scope, configuration key or provider API call is needed. This replaces the old rule that every ungranted remote keeps its configured fetch transport; it preserves the existing restrictions on credential release and writes.
