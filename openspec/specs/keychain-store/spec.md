# keychain-store Specification

## Purpose
Defines the macOS Keychain secret store: the settings of a Keychain isle, the items it reads, the isle password that protects them, its password and Touch ID unlock methods, its failure causes, the commands that manage its items, and the signed build that it needs.

## Requirements

### Requirement: A Keychain isle maps credentials to items
Each isle in `stores.keychain.isles` SHALL accept `fields`, `touchID`, and `leaseHours`. Each value in `fields` SHALL be the name of one item that the broker stored for that isle. The store SHALL match an item name exactly as written, including case and spaces. Item names SHALL be scoped to their isle.

#### Scenario: An item name matches one item
- **WHEN** `stores.keychain.isles.default.fields` maps `github.daily` to `EXAMPLE ITEM`, the isle has the item `EXAMPLE ITEM`, and a user unlocks the isle with its password
- **THEN** the lease holds the item's value for `github.daily`

#### Scenario: An item name differs by case
- **WHEN** the isle maps `github.daily` to `Example Item` and has only the item `EXAMPLE ITEM`
- **THEN** the unlock fails
- **AND** every isle keeps its values and its deadline

#### Scenario: The same item name in two isles
- **WHEN** the isles `default` and `work` each have an item named `EXAMPLE ITEM` with different values
- **THEN** unlocking each isle loads its own value

### Requirement: Each isle has one password
Every item of a Keychain isle SHALL be readable only with that isle's password. An isle password SHALL be 1 to 190 bytes of UTF-8. All items of one isle SHALL share its password. An item SHALL stay on the Mac where it was created: the keychain SHALL NOT sync it through iCloud or restore it to another device.

#### Scenario: A wrong password
- **WHEN** a user unlocks a Keychain isle with a password other than its password
- **THEN** the unlock fails and Work Status shows **The password did not open this isle.**
- **AND** every isle keeps its values and its deadline

#### Scenario: A program without the password
- **WHEN** a program running as the user, other than the broker, queries an item of a Keychain isle
- **THEN** the program receives no item value

### Requirement: A password unlocks an isle from any device
Each Keychain isle SHALL offer an input unlock method with the label **Keychain password** and the prompt **Isle password**. The method SHALL read every mapped item with the submitted password and SHALL keep the password only until the reads end. The method SHALL NOT show a macOS dialog.

#### Scenario: A phone unlocks a freshly started broker
- **WHEN** the daemon has started with every isle locked, and a user submits the isle password under **Unlock w/ Keychain password** from a phone
- **THEN** Work Status shows **Unlocked until** and a time
- **AND** no dialog appears on the Mac

### Requirement: Touch ID unlocks an isle on the Mac
An isle with `"touchID": true` SHALL also offer a local unlock method with the label **Touch ID**, listed before the password method. The method SHALL ask macOS for the user's presence, which accepts Touch ID, a paired Apple Watch, or the Mac login password. After the user confirms, it SHALL unlock the isle as the password method would. Without `touchID`, the isle SHALL offer no Touch ID method.

#### Scenario: One isle with Touch ID
- **WHEN** `config.json` holds one Keychain isle with `"touchID": true` and the isle is locked
- **THEN** the main button in Work Status is **Unlock w/ Touch ID**
- **AND** **Unlock w/ Keychain password** is under the arrow

#### Scenario: Touch ID is cancelled
- **WHEN** a user selects **Unlock w/ Touch ID** and cancels the macOS prompt
- **THEN** the unlock fails and Work Status shows **Touch ID was cancelled.**

#### Scenario: Touch ID is not set up
- **WHEN** an isle has `"touchID": true` and `keychain-touchid ISLE on` was never run for it
- **THEN** **Unlock w/ Touch ID** fails and Work Status shows **Touch ID is not set up for this isle. Run agent-credentials-broker keychain-touchid.**

### Requirement: Keychain failures name their cause
A failed unlock of a Keychain isle SHALL show the fixed text for its cause: **The password did not open this isle.**, **An item in this isle is missing or empty. Run agent-credentials-broker keychain-check.**, **Touch ID was cancelled.**, **Touch ID is not set up for this isle. Run agent-credentials-broker keychain-touchid.**, **The Keychain store needs the signed build.**, or **The Keychain store needs a logged-in user session.**

#### Scenario: A missing item
- **WHEN** an isle maps `git.signing` to an item that does not exist and a user unlocks it with the right password
- **THEN** Work Status shows **An item in this isle is missing or empty. Run agent-credentials-broker keychain-check.**

#### Scenario: An unsigned build
- **WHEN** the broker was built without a signing identity and a user unlocks a Keychain isle
- **THEN** Work Status shows **The Keychain store needs the signed build.**

### Requirement: The signed build keeps the broker's command path
Build and install SHALL sign the broker when `BROKER_SIGNING_IDENTITY` and `BROKER_PROVISIONING_PROFILE` are both set, build without Keychain entitlements when neither is set, and fail when only one is set. The broker and its command links SHALL keep the same relative paths for signed and unsigned builds. A rebuild with the same keychain access group SHALL read the items that the previous build stored.

#### Scenario: A rebuild keeps access
- **WHEN** a user stores an item, reinstalls with the same identity and profile, and runs the installed `agent-credentials-broker keychain-check ISLE`
- **THEN** the command reports the item as `ok`

#### Scenario: A signing failure
- **WHEN** the signing variables are set and signing fails
- **THEN** the build fails and leaves the earlier build unchanged

### Requirement: Setup commands manage items from a terminal
`keychain-set ISLE ITEM` SHALL store a value for an item of an isle, reading the isle password and the value from the terminal with echo off. `keychain-delete ISLE ITEM` SHALL remove an item without the password. No command SHALL print a secret. Without a terminal, each command SHALL exit with code 64 before it reads or changes the keychain.

#### Scenario: A value is stored
- **WHEN** a user runs `agent-credentials-broker keychain-set default EXAMPLE ITEM` at a terminal and enters the isle password and a value
- **THEN** the command exits with code 0
- **AND** neither the password nor the value appears in the output or in the process arguments

#### Scenario: A lost password
- **WHEN** a user runs `agent-credentials-broker keychain-delete default EXAMPLE ITEM` at a terminal
- **THEN** the command asks for no password, exits with code 0, and the item no longer exists

#### Scenario: No terminal
- **WHEN** a program runs `agent-credentials-broker keychain-set default EXAMPLE ITEM` with standard input from a pipe
- **THEN** the command exits with code 64 and the keychain is unchanged

### Requirement: Setup keeps one password per isle
When an isle has items, `keychain-set` SHALL proceed only after the entered password reads an existing item of that isle, and SHALL otherwise exit with code 69 and change nothing. When the isle has no item, `keychain-set` SHALL ask for the password twice, SHALL exit with code 64 when the two differ or the password is outside 1 to 190 bytes, and SHALL remove the isle's Touch ID setup.

#### Scenario: A mistyped password while items exist
- **WHEN** the isle `default` has the item `EXAMPLE ITEM` and a user runs `keychain-set default OTHER ITEM` with a different password
- **THEN** the command exits with code 69
- **AND** the item `OTHER ITEM` does not exist

#### Scenario: The first item
- **WHEN** the isle has no item and a user enters two different passwords to `keychain-set default EXAMPLE ITEM`
- **THEN** the command exits with code 64 and stores nothing

### Requirement: keychain-touchid turns Touch ID on or off for an isle
`keychain-touchid ISLE on` SHALL read the isle password from the terminal, check it against an existing item of the isle, and save it for the Touch ID method. A wrong password SHALL exit with code 69 and change nothing. `keychain-touchid ISLE off` SHALL remove the saved password without asking for one.

#### Scenario: Touch ID is turned on
- **WHEN** a user runs `keychain-touchid default on` with the right password and the isle has `"touchID": true`
- **THEN** the command exits with code 0
- **AND** **Unlock w/ Touch ID** unlocks the isle after the user confirms with Touch ID

### Requirement: keychain-check verifies an isle's items
`keychain-check ISLE` SHALL read the isle password from the terminal, read every item that the isle maps, and print one line per credential name with `ok`, `missing`, or `empty`. With item names after `ISLE`, it SHALL read those items in place of the mapped ones and print one line per item name. It SHALL print no item value, and SHALL exit with code 0 only when every line is `ok`, and with code 69 otherwise.

#### Scenario: One item is missing
- **WHEN** the isle maps `github.daily` and `git.signing`, and only the item for `github.daily` exists
- **THEN** the command prints `github.daily ok` and `git.signing missing`
- **AND** exits with code 69

### Requirement: Replacing an item preserves its access control
For an existing item, `keychain-set` SHALL either store the new value with the item's access control intact or leave the old value and access control intact. A rejected replacement SHALL exit with code 69 and a fixed diagnostic.

#### Scenario: The update is rejected
- **WHEN** an owner authenticates with the isle password and Keychain rejects the new value
- **THEN** `keychain-set` fails and the existing item remains readable with the same password and value

#### Scenario: The update succeeds
- **WHEN** an owner authenticates with the isle password and Keychain accepts the update
- **THEN** `keychain-set` succeeds and the item holds the new value under the same access control
