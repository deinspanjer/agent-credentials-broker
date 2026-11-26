## MODIFIED Requirements

### Requirement: The signed build keeps the broker's command path
Build and install SHALL sign the broker when `BROKER_SIGNING_IDENTITY` and `BROKER_PROVISIONING_PROFILE` are both set, build without Keychain entitlements when neither is set, and fail when only one is set. The broker and its command links SHALL keep the same relative paths for signed and unsigned builds. A rebuild with the same keychain access group SHALL read the items that the previous build stored.

#### Scenario: A rebuild keeps access
- **WHEN** a user stores an item, reinstalls with the same identity and profile, and runs the installed `agent-credentials-broker keychain-check ISLE`
- **THEN** the command reports the item as `ok`

#### Scenario: A signing failure
- **WHEN** the signing variables are set and signing fails
- **THEN** the build fails and leaves the earlier build unchanged
