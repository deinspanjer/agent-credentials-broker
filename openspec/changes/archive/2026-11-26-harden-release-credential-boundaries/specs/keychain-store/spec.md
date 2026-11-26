# Keychain store delta

## ADDED Requirements

### Requirement: Replacing an item preserves its access control
For an existing item, `keychain-set` SHALL either store the new value with the item's access control intact or leave the old value and access control intact. A rejected replacement SHALL exit with code 69 and a fixed diagnostic.

#### Scenario: The update is rejected
- **WHEN** an owner authenticates with the isle password and Keychain rejects the new value
- **THEN** `keychain-set` fails and the existing item remains readable with the same password and value

#### Scenario: The update succeeds
- **WHEN** an owner authenticates with the isle password and Keychain accepts the update
- **THEN** `keychain-set` succeeds and the item holds the new value under the same access control
