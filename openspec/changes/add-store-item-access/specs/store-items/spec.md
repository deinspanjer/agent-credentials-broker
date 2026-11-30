## Purpose

Defines how the user picks a location in a credential store from a list of names, and how setup saves a new credential into a store.

## ADDED Requirements

### Requirement: The user picks a store location from a list
When Keeper Commander is present, and for 1Password through the desktop app or a service account token that the user entered in the app, the configuration app SHALL list the levels that lead to a credential: vault, item, and field for 1Password, and record and field for Keeper. Each level SHALL be listed only after the level above it is picked. A search SHALL narrow the items of 1Password and the records of Keeper by name, over the listing held in the app's memory.

#### Scenario: Picking in 1Password
- **WHEN** the user picks the vault `EXAMPLE-VAULT`, then the item `EXAMPLE-ITEM`
- **THEN** the list shows the fields of `EXAMPLE-ITEM`

#### Scenario: Picking in Keeper
- **WHEN** the user picks the record `EXAMPLE-RECORD`
- **THEN** the list shows the fields of `EXAMPLE-RECORD`

#### Scenario: A search
- **WHEN** a Keeper vault holds the records `EXAMPLE-RECORD` and `OTHER-RECORD` and the user searches for `EXAMPLE`
- **THEN** the list shows `EXAMPLE-RECORD` and not `OTHER-RECORD`
- **AND** the search sends no request to Keeper

### Requirement: The app lists stores and the daemon does not
Listing and saving SHALL run in the configuration app or a child process it starts. The daemon SHALL offer no listing and no save of store items, on its socket or otherwise.

#### Scenario: A request to the socket
- **WHEN** a process sends the daemon's socket a request to list a store's items
- **THEN** the daemon answers that the action is unknown, and no store is contacted

### Requirement: A listing holds names and kinds, never values
A listing SHALL hold the name of each vault, item, record, and field, the kind of each item, and whether a field is concealed. A listing SHALL NOT hold the value of any field.

#### Scenario: A field with a value
- **WHEN** the item `EXAMPLE-ITEM` has a concealed field `credential` whose value is `EXAMPLE-SECRET`
- **THEN** the listing shows `credential` as concealed
- **AND** `EXAMPLE-SECRET` does not appear in the listing

### Requirement: A pick yields the locator that the isle stores
When the user has picked a field, the app SHALL produce the locator for that field in the form that the store's isle accepts. An unlock with that locator SHALL read the picked field.

#### Scenario: A 1Password pick
- **WHEN** the user picks the field `credential` of `EXAMPLE-ITEM` in `EXAMPLE-VAULT`
- **THEN** the locator is `op://VAULT_ID/ITEM_ID/FIELD_ID` with the IDs of that vault, item, and field
- **AND** the app shows the names `EXAMPLE-VAULT`, `EXAMPLE-ITEM`, and `credential` beside it

#### Scenario: A Keeper custom field
- **WHEN** the user picks the custom field `EXAMPLE LABEL` of the record `EXAMPLE-RECORD`
- **THEN** the locator is that record's UID and the mapping `{"custom": "EXAMPLE LABEL"}`

#### Scenario: A Keeper standard field
- **WHEN** the user picks the standard Password field of the record `EXAMPLE-RECORD`
- **THEN** the locator is that record's UID and the mapping `{"standard": "password"}`

### Requirement: A Keeper listing shows standard and custom fields
A Keeper record's listing SHALL show every field of the record that can hold a secret, both standard and custom, and SHALL mark each as standard or custom. Either kind SHALL be pickable.

#### Scenario: A login record with one custom field
- **WHEN** a login record has a Password and one custom field `EXAMPLE LABEL`
- **THEN** the listing shows Password as a standard field and `EXAMPLE LABEL` as a custom field
- **AND** the user can pick either

### Requirement: A record without a secret field cannot be picked
A record or item with no field that can hold a secret SHALL be listed, and its listing SHALL say that it has no such field. The app SHALL produce no locator for it.

#### Scenario: A record that holds only notes
- **WHEN** the user picks a Keeper record that has no Password and no custom field
- **THEN** the listing says that the record has no field that holds a secret
- **AND** no locator is produced

### Requirement: Keeper listing and saving use Commander's own Python
Keeper listing and saving SHALL run a helper that ships with the app under the Python interpreter of the installed Keeper Commander, with Commander's existing login. The secret to save SHALL reach the helper on standard input only. The helper's replies SHALL hold a fixed status and value-free metadata only. When Commander is absent, its interpreter cannot be found, or its version is outside the supported range, the app SHALL NOT list Keeper and SHALL offer to type the field.

#### Scenario: Commander is not installed
- **WHEN** detection reports Keeper Commander as not found and the user chooses Keeper
- **THEN** the app offers **Set up** and a field for the label and its kind
- **AND** offers no Keeper listing

#### Scenario: An unsupported Commander version
- **WHEN** the installed Commander's version is outside the helper's supported range
- **THEN** the helper replies `unsupported-version` and the app offers a field for the label

#### Scenario: The secret is not an argument
- **WHEN** the app saves a held token into Keeper
- **THEN** no process's arguments hold the token
- **AND** the helper's reply holds no value

### Requirement: Setup saves a held secret into a store
The app SHALL save a secret that setup holds as a new item in a password manager, or in place of one existing field that the user picked, and SHALL produce the locator of the saved field. The secret SHALL NOT be written to a file, a log, or a command argument, and no reply SHALL hold it. A failed save SHALL leave an existing field's value as it was.

#### Scenario: A new 1Password item
- **WHEN** setup holds a token and the user saves it as the new item `EXAMPLE-ITEM` in `EXAMPLE-VAULT`
- **THEN** `EXAMPLE-VAULT` holds `EXAMPLE-ITEM` with the token in a concealed field
- **AND** the app produces the locator of that field

#### Scenario: Replacing an existing field
- **WHEN** the user picks the field `EXAMPLE LABEL` of `EXAMPLE-RECORD` and saves the held token there
- **THEN** that field holds the token and the record's other fields are unchanged

#### Scenario: The store refuses the save
- **WHEN** the user declines the store's approval prompt during a save that replaces a field
- **THEN** the field keeps its earlier value
- **AND** setup still holds the token

### Requirement: Setup saves a held secret as a Keychain item
For the Keychain store, the app SHALL save a secret that setup holds as an item of an isle, under that isle's password. For an isle's first item, the password SHALL be the one the user chose in setup. When the user left the Touch ID option on, the app SHALL also save the isle's password behind the macOS user-presence check, whether or not Touch ID is available now.

#### Scenario: The first item of a new isle
- **WHEN** setup holds a token, the user chose an isle password, and the isle `agents` has no item
- **THEN** the Keychain holds one item for `agents` that the chosen password opens

#### Scenario: Touch ID not available now
- **WHEN** the user left the Touch ID option on and Touch ID is not available now
- **THEN** the user-presence item is saved
- **AND** an unlock with it asks for the Mac login password or a paired Apple Watch until Touch ID is available

### Requirement: Listing and saving use the user's own store access
A listing and a save SHALL use the user's own access to the store: Commander's login, the 1Password desktop app, a 1Password service account token that the user entered, or the isle's password. They SHALL create no lease and use no leased credential. A denial SHALL end the operation, and the app SHALL NOT try another method.

#### Scenario: The user declines the store's prompt
- **WHEN** the 1Password desktop app asks the user to approve a listing and the user declines
- **THEN** the listing is empty and states that 1Password declined
- **AND** the app does not try a service account token

#### Scenario: A 1Password service account
- **WHEN** the 1Password desktop app is not installed, the user enters a service account token that 1Password grants `EXAMPLE-VAULT` only, and lists vaults
- **THEN** the listing shows `EXAMPLE-VAULT` and no other vault
- **AND** the token is not written to a file, a log, or a command argument

#### Scenario: A vault that the service account cannot write
- **WHEN** the service account has read access only to `EXAMPLE-VAULT` and the user saves a held token there as a new item
- **THEN** the save fails with fixed text, `EXAMPLE-VAULT` is unchanged, and setup still holds the token

#### Scenario: A locked isle
- **WHEN** every isle is locked and the user lists a password manager
- **THEN** the listing works and every isle stays locked
