# Checkout routing delta

## ADDED Requirements

### Requirement: Equivalent repository targets use the same grant
A repository grant SHALL match supported HTTPS remote spellings with or without a trailing slash or `.git`, and the supported SSH spellings. Matching SHALL respect provider case rules. The HTTPS credential helper SHALL recognize the repository in a Git LFS endpoint path.

#### Scenario: A granted HTTPS remote ends in a slash
- **WHEN** a checkout uses an equivalent HTTPS spelling of a granted repository
- **THEN** the named remote receives the same credential-free route

#### Scenario: Git LFS asks for its endpoint credential
- **WHEN** Git asks for a credential for `OWNER/REPO.git/info/lfs`
- **THEN** the helper applies the grant for `OWNER/REPO`

### Requirement: Checkout Git enforces the mixed-signer refusal
Checkout routing SHALL require Git with support for configuration-defined hooks, in addition to the transport settings it applies.

#### Scenario: Git supports proactive auth but not configured hooks
- **WHEN** the selected Git supports proactive authentication but cannot run configuration-defined hooks
- **THEN** the routed shell stops and explains how to select supported Git
