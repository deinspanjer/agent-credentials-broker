# Proposal

## Why

The first agent command in a checkout can fail before it runs because the shell hook needs a separate JavaScript runtime to build the route. An existing cache can hide the failure until a grant, remote, or installation changes.

## What Changes

- Build checkout routes with the installed Go broker. The OpenCode plugin keeps its cache check and applies the route to the shell.
- **BREAKING**: Replace `node checkout-route.mjs MODE CHECKOUT` with `agent-credentials-broker checkout-route MODE CHECKOUT` for `show`, `exclude`, and `include`. Remove the script and migrate callers.
- Use the same routing rules for inspection and shell setup. Preserve exclusions, saved routes, and Git and signing behavior across upgrades.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `checkout-routing`: Agent shells can build and refresh routes under Electron, Bun, or Node without launching a JavaScript runtime. Users can inspect and control routing with the installed broker alone.
- `github-apps`: The native inspection command reports App grants that override wildcard identities.

## Impact

The change affects the broker CLI, shell plugin, packaging, route checks, installation instructions, and architecture model. It leaves the daemon protocol, grants, and credential selection unchanged. Shell setup and local CLI callers use no credential and contact no provider. A generator failure stops shell creation with a fixed error. A refused route keeps blocking the affected operations without credential fallback.
