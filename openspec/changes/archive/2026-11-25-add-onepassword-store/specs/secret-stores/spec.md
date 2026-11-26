# Spec Delta

## MODIFIED Requirements

### Requirement: Stores are configured by type
`config.json` SHALL hold a `stores` object. Each key is a supported store type, and its value holds that store's isles. The supported types are `keeper`, `keychain`, and `onepassword`. The broker SHALL reject a `config.json` that names an unsupported store type or an unknown setting. While `config.json` is rejected, the broker SHALL offer no unlock method and SHALL keep every unlocked isle.

#### Scenario: A supported store is configured
- **WHEN** `config.json` holds `stores.keeper` with one valid isle
- **THEN** the broker offers the unlock methods of that isle

#### Scenario: Two store types are configured
- **WHEN** `config.json` holds `stores.keeper` with one valid isle and `stores.keychain` with one valid isle
- **THEN** the broker offers the unlock methods of both isles

#### Scenario: Keeper and 1Password are configured
- **WHEN** `config.json` holds `stores.keeper` with the isle `work` and `stores.onepassword` with the isle `personal`
- **THEN** the broker offers the unlock methods of `keeper/work` and `onepassword/personal`

#### Scenario: An unsupported store type is configured
- **WHEN** an isle is unlocked and `config.json` is changed to hold `stores.example`
- **THEN** Work Status offers no unlock method
- **AND** the unlocked isle and its deadline are unchanged

#### Scenario: A setting of the removed 1Password route
- **WHEN** `config.json` holds a top-level `account`, `bootstrap`, or `own`
- **THEN** the broker rejects `config.json` and offers no unlock method

### Requirement: An unlock input travels sealed
The Work Status page SHALL encrypt an unlock input for the running daemon before the input leaves the page, and SHALL clear the input field on submit. Every input method SHALL carry an input of 1 to 4,096 bytes of UTF-8. The daemon SHALL reject an input that does not have the form that the method defines, before it contacts the store.

#### Scenario: An input is submitted
- **WHEN** a user submits an input for an input method in Work Status
- **THEN** the request that leaves the page contains ciphertext and no part of the input in plain text
- **AND** the input field is empty

#### Scenario: An input has the wrong form
- **WHEN** a user submits text that does not have the form that the method defines
- **THEN** the unlock fails without a request to the store

#### Scenario: A long input
- **WHEN** a user submits an input of 1,000 bytes for an input method
- **THEN** the store receives the same 1,000 bytes

#### Scenario: An input over the limit
- **WHEN** a user submits an input of more than 4,096 bytes
- **THEN** Work Status shows **This input is too long.**
- **AND** nothing is sent to the daemon
