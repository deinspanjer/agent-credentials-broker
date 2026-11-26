# Checkout routing delta

## ADDED Requirements

### Requirement: Routed Git uses the verified transport configuration
At shell setup, a checkout route SHALL verify compatibility and credential-free effective URLs with the Git selected on `PATH`. A change to that executable SHALL invalidate the cached check. In supported POSIX shells, startup that selects a different Git SHALL stop before the command runs. Plain Git and unrelated checkouts SHALL retain their normal executable.

#### Scenario: Older Git is first on PATH
- **WHEN** an agent runs Git in a routed checkout and PATH offers an incompatible Git
- **THEN** the route refuses to start with a fixed diagnostic that explains how to select supported Git

#### Scenario: The selected URL contains an embedded credential
- **WHEN** a granted remote URL or its rewrite supplies a password
- **THEN** Git does not authenticate with that password, and the broker does not print the URL

### Requirement: Routing preserves ordinary Git capabilities
Routing SHALL preserve Git aliases, submodules, recursive transport, lazy fetching, tracing, and Git LFS. Routing SHALL NOT refuse transport merely because a cookie file, client certificate, or authenticated forwarding proxy is configured.

#### Scenario: A partial clone needs an omitted blob
- **WHEN** Git in a routed checkout needs an object omitted by a partial clone
- **THEN** Git can fetch the object through the granted remote using the broker credential

#### Scenario: An LFS operation uses the Git helper
- **WHEN** Git LFS requests a credential through Git's helper for a granted routed URL
- **THEN** it receives the selected broker credential
