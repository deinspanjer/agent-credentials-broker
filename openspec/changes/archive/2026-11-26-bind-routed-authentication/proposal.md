# Proposal

## Why

A routed operation can select the wrong identity when two providers share a binding, a lease value outlives its binding, or a transport consumes credentials outside the broker.

## What Changes

- Separate GitHub and Bitbucket credential bindings by name and locator.
- Discard credentials from routable remote URLs and refuse authenticated URLs that a guarded Git operation cannot safely normalize.
- Use compatible Git for routed commands and provider CLI children without disabling ordinary Git features.
- Preserve Git LFS and document the exact configurations that can select authentication outside the broker.
- Require renewal of the isle that supplies a changed credential binding.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `config-diagnostics`: Reject cross-provider binding overlap.
- `secret-stores`: Bind leased values to their locator and role.
- `checkout-routing`: Guard the Git executable and transport.
- `github-apps`: Apply the Git guard to explicit App commands and CLI children.
- `provider-clis`: Apply the Git guard to routed provider CLI children.

## Impact

Supported Git commands continue to use the selected broker credential. Refused operations do not fall back to the checkout or desktop identity.
