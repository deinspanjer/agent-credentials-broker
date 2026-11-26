# Proposal

## Why

Git can use authentication from inherited configuration instead of the credential selected by the broker. Configuration can also assign one store field to incompatible roles through different names.

## What Changes

- Require the broker credential before a routed Git HTTPS request and clear inherited headers for explicit App repository URLs.
- Reject incompatible roles that share a credential name or store locator, including the Bitbucket repository access check.
- Make the setup example valid after following the documented edits and clarify when an invalid edit can retain a checkout route.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `checkout-routing`: Require broker authentication before routed HTTP transport can use a netrc file.
- `github-apps`: Isolate explicit Git commands from inherited repository authentication.
- `config-diagnostics`: Enforce role separation at the store locator as well as the credential name.

## Impact

The same routes choose the same credentials. Invalid role assignments stop before unlock. Git commands continue to use the normal checkout and its configuration outside the isolated settings.
