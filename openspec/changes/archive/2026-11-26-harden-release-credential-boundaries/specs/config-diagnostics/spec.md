# Configuration diagnostics delta

## ADDED Requirements

### Requirement: Credentials have compatible roles
The upstream credential, any signing passphrase, and any GitHub App key SHALL use different names from one another and from the personal GitHub, named GitHub, and Bitbucket Git token credentials. An App key SHALL also be distinct from other App keys and from `bitbucketRead`. Reusing a work passphrase for the same signer SHALL remain valid.

#### Scenario: One name in incompatible roles
- **WHEN** `config.json` assigns a name to any incompatible pair of roles
- **THEN** `config-check` exits 69 and prints `a credential name cannot be shared between these routes or signing roles`
- **AND** Work Status shows the same diagnostic, offers no unlock method, and leaves any active lease unchanged

#### Scenario: Two grants for the same work signer
- **WHEN** a named GitHub identity and Bitbucket Git select the same work signing credential and key, and their token credentials do not conflict with a protected role
- **THEN** configuration validation accepts that signer
