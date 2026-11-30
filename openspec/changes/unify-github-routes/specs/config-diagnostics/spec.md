## MODIFIED Requirements

### Requirement: Credentials have compatible roles
Each route's `upstreamCredential`, each signing passphrase, and each App key SHALL be distinct from one another and from every `githubIdentities` `credential`, the Bitbucket Git token, and the Bitbucket read token. Two routes' `upstreamCredential` values SHALL be distinct, and so SHALL two App keys and two distinct signers. This applies to credential names and store locators. Routes that name the same signing pair MAY share its passphrase.

#### Scenario: One name in incompatible roles
- **WHEN** `config.json` assigns a name to any incompatible pair of roles
- **THEN** `config-check` exits 69 and reports `a credential name cannot be shared between these routes or signing roles`, or the signer diagnostic for a conflict between two signers
- **AND** Work Status shows the same diagnostic, offers no unlock method, and leaves any active lease unchanged

#### Scenario: Two routes share one classic token
- **WHEN** `githubIdentities.LOGIN.upstreamCredential` and `githubIdentities.work.upstreamCredential` are both `github.upstream`
- **THEN** `config-check` exits 69 with the credential role diagnostic

#### Scenario: Two grants for the same work signer
- **WHEN** a `githubIdentities` entry and Bitbucket Git select the same signing credential and key, and their token credentials do not conflict with a protected role
- **THEN** configuration validation accepts that signer

#### Scenario: Different names resolve the same configured locator
- **WHEN** incompatible roles name the same Keeper record UID and exact label, the same exact 1Password reference, or the same exact Keychain item within an isle
- **THEN** `config-check` exits 69 with `a store locator cannot be shared between these routes or signing roles`
- **AND** Work Status shows the same diagnostic with no unlock method and the broker reads no store

#### Scenario: Keeper is configured for share unlock only
- **WHEN** an isle without a record UID maps incompatible roles to the same exact label
- **THEN** configuration validation rejects the matching locators within the isle

### Requirement: Provider credentials stay with one provider account
A `githubIdentities` `credential` SHALL NOT share a credential name or store locator with Bitbucket Git or read roles. Routes on one provider MAY share a binding when their configured accounts agree: two `githubIdentities` entries with the same `login`, or Bitbucket Git and read for the same account. Existing signer, App, and upstream role rules SHALL remain in force.

#### Scenario: A daily GitHub token aliases a Bitbucket read token
- **WHEN** a `githubIdentities` `credential` and Bitbucket read name the same credential or store locator
- **THEN** configuration validation exits 69 with a fixed diagnostic and reads no store

#### Scenario: Two routes for one login share a token
- **WHEN** `githubIdentities.LOGIN` and `githubIdentities.narrow` both have `login` `LOGIN` and `credential` `github.daily`
- **THEN** configuration validation accepts the shared binding

#### Scenario: Two routes for different logins share a token
- **WHEN** `githubIdentities.LOGIN` and `githubIdentities.work` have different `login` values and the same `credential`
- **THEN** configuration validation exits 69 with the credential role diagnostic
