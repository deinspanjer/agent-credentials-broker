# Spec Delta

## Purpose

Defines how the owner picks a location in a credential store from a list of names, and how setup saves a new credential into a store.

## ADDED Requirements

### Requirement: The owner picks a store location from a list
For a ready password manager, the broker SHALL list the levels that lead to a credential: vault, item, and field for 1Password, and record and field for Keeper. Each level SHALL be listed only after the level above it is picked. A search SHALL narrow the items of 1Password and the records of Keeper by name.

#### Scenario: Picking in 1Password
- **WHEN** the owner picks the vault `EXAMPLE-VAULT`, then the item `EXAMPLE-ITEM`
- **THEN** the list shows the fields of `EXAMPLE-ITEM`

#### Scenario: Picking in Keeper
- **WHEN** the owner picks the record `EXAMPLE-RECORD`
- **THEN** the list shows the fields of `EXAMPLE-RECORD`

#### Scenario: A search
- **WHEN** a Keeper vault holds the records `EXAMPLE-RECORD` and `OTHER-RECORD` and the owner searches for `EXAMPLE`
- **THEN** the list shows `EXAMPLE-RECORD` and not `OTHER-RECORD`

### Requirement: A listing holds names and kinds, never values
A listing SHALL hold the name of each vault, item, record, and field, the kind of each item, and whether a field is concealed. A listing SHALL NOT hold the value of any field.

#### Scenario: A field with a value
- **WHEN** the item `EXAMPLE-ITEM` has a concealed field `credential` whose value is `EXAMPLE-SECRET`
- **THEN** the listing shows `credential` as concealed
- **AND** `EXAMPLE-SECRET` does not appear in the listing

### Requirement: A pick yields the locator that the isle stores
When the owner has picked a field, the broker SHALL return the locator for that field in the form that the store's isle accepts. An unlock with that locator SHALL read the picked field.

#### Scenario: A 1Password pick
- **WHEN** the owner picks the field `credential` of `EXAMPLE-ITEM` in `EXAMPLE-VAULT`
- **THEN** the broker returns a secret reference that resolves to that field

#### Scenario: A Keeper pick
- **WHEN** the owner picks the custom field `EXAMPLE LABEL` of the record `EXAMPLE-RECORD`
- **THEN** the broker returns that record's UID and the label `EXAMPLE LABEL`

### Requirement: A Keeper listing shows standard and custom fields
A Keeper record's listing SHALL show every field of the record that can hold a secret, both standard and custom, and SHALL mark each as standard or custom. Either kind SHALL be pickable.

#### Scenario: A login record with one custom field
- **WHEN** a login record has a Password and one custom field `EXAMPLE LABEL`
- **THEN** the listing shows Password as a standard field and `EXAMPLE LABEL` as a custom field
- **AND** the owner can pick either

### Requirement: A record without a secret field cannot be picked
A record or item with no field that can hold a secret SHALL be listed, and its listing SHALL say that it has no such field. The broker SHALL return no locator for it.

#### Scenario: A record that holds only notes
- **WHEN** the owner picks a Keeper record that has no Password and no custom field
- **THEN** the listing says that the record has no field that holds a secret
- **AND** no locator is returned

### Requirement: Setup saves a held secret into a store
The broker SHALL save a secret that setup holds as a new item in a password manager, or in place of one existing field that the owner picked, and SHALL return the locator of the saved field. The secret SHALL NOT be written to a file, a log, or a command argument, and no reply SHALL hold it. A failed save SHALL leave an existing field's value as it was.

#### Scenario: A new 1Password item
- **WHEN** setup holds a token and the owner saves it as the new item `EXAMPLE-ITEM` in `EXAMPLE-VAULT`
- **THEN** `EXAMPLE-VAULT` holds `EXAMPLE-ITEM` with the token in a concealed field
- **AND** the broker returns the locator of that field

#### Scenario: Replacing an existing field
- **WHEN** the owner picks the field `EXAMPLE LABEL` of `EXAMPLE-RECORD` and saves the held token there
- **THEN** that field holds the token and the record's other fields are unchanged

#### Scenario: The store refuses the save
- **WHEN** the owner declines the store's approval prompt during a save that replaces a field
- **THEN** the field keeps its earlier value
- **AND** setup still holds the token

### Requirement: Setup saves a held secret as a Keychain item
For the Keychain store, the broker SHALL save a secret that setup holds as an item of an isle, under that isle's password. For an isle's first item, the password SHALL be the one the owner chose in setup. When the owner turned Touch ID on and the Mac has it, the broker SHALL also save the isle's password behind the macOS user-presence check.

#### Scenario: The first item of a new isle
- **WHEN** setup holds a token, the owner chose an isle password, and the isle `default` has no item
- **THEN** the Keychain holds one item for `default` that the chosen password opens

#### Scenario: Touch ID on a Mac without it
- **WHEN** the Mac has no Touch ID sensor
- **THEN** no user-presence item is saved and the isle unlocks with its password

### Requirement: Listing and saving use the owner's own store access
A listing and a save SHALL use the method that detection reported as working for that store, with the owner's access. They SHALL create no lease and use no leased credential. A denial SHALL end the operation, and the broker SHALL NOT try another method.

#### Scenario: The owner declines the store's prompt
- **WHEN** the 1Password desktop app asks the owner to approve a listing and the owner declines
- **THEN** the listing is empty and states that 1Password declined
- **AND** the broker does not try a service account token

#### Scenario: A locked isle
- **WHEN** every isle is locked and the owner lists a ready password manager
- **THEN** the listing works and every isle stays locked
