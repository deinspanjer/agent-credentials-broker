# Spec Delta

## MODIFIED Requirements

### Requirement: Stores are configured by type
`config.json` SHALL hold a `stores` object. Each key is a supported store type, and its value holds that store's isles. The supported types are `keeper` and `keychain`. The broker SHALL reject a `config.json` that names an unsupported store type or an unknown setting. While `config.json` is rejected, the broker SHALL offer no unlock method and SHALL keep every unlocked isle.

#### Scenario: A supported store is configured
- **WHEN** `config.json` holds `stores.keeper` with one valid isle
- **THEN** the broker offers the unlock methods of that isle

#### Scenario: Two store types are configured
- **WHEN** `config.json` holds `stores.keeper` with one valid isle and `stores.keychain` with one valid isle
- **THEN** the broker offers the unlock methods of both isles

#### Scenario: An unsupported store type is configured
- **WHEN** an isle is unlocked and `config.json` is changed to hold `stores.example`
- **THEN** Work Status offers no unlock method
- **AND** the unlocked isle and its deadline are unchanged
