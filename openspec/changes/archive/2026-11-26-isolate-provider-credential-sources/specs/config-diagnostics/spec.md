# Configuration diagnostics delta

## MODIFIED Requirements

### Requirement: Credentials have compatible roles
The upstream token, signing passphrases, and App keys SHALL be distinct from one another and from personal GitHub, named GitHub, Bitbucket Git, and Bitbucket read tokens. Other App keys and distinct signers SHALL also be distinct. This applies to credential names and store locators. Work grants for the same signer MAY share its passphrase.

#### Scenario: One name in incompatible roles
- **WHEN** `config.json` assigns a name to any incompatible pair of roles
- **THEN** `config-check` exits 69 and prints `a credential name cannot be shared between these routes or signing roles`, or the signer diagnostic for a conflict between two signers
- **AND** Work Status shows the same diagnostic, offers no unlock method, and leaves any active lease unchanged

#### Scenario: Two grants for the same work signer
- **WHEN** a named GitHub identity and Bitbucket Git select the same work signing credential and key, and their token credentials do not conflict with a protected role
- **THEN** configuration validation accepts that signer

#### Scenario: Different names resolve the same configured locator
- **WHEN** incompatible roles name the same Keeper record UID and exact label, the same exact 1Password reference, or the same exact Keychain item within an isle
- **THEN** `config-check` exits 69 with `a store locator cannot be shared between these routes or signing roles`
- **AND** Work Status shows the same diagnostic with no unlock method and the broker reads no store

#### Scenario: Keeper is configured for share unlock only
- **WHEN** an isle without a record UID maps incompatible roles to the same exact label
- **THEN** configuration validation rejects the matching locators within the isle
