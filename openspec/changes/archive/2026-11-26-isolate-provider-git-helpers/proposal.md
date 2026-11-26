# Proposal

## Why

Git started by a provider CLI can reach a repository outside the checkout route. It must not use a desktop credential just because the destination has no route include.

## What Changes

- Give Git children of routed `gh` and `bkt` only the broker credential helper, inside or outside the routed checkout.
- Preserve the App and permission-set scope of explicit App `gh` commands when they start Git.
- Document where plain Git retains the user's normal helpers.
- Recognize equivalent remote spellings and Git LFS endpoint credential paths.
- Check all selected direct App fetch targets before starting transport.
- Require checkout Git to support the hook that enforces a mixed-signer refusal.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `provider-clis`: Select Git credentials by destination URL without falling back to a system helper.
- `github-apps`: Apply the explicit App scope to Git children without falling back to another helper.
- `checkout-routing`: Recognize equivalent remote spellings and check support for refusal hooks.

## Impact

An allowed CLI command can still clone or fetch a granted repository. The broker declines ungranted HTTPS targets without consulting desktop credentials. Plain Git routing does not change.
