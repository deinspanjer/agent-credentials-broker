# onepassword-store Specification

## Purpose
Defines the 1Password secret store: the settings of a 1Password isle, the secret references it reads, its desktop and service account unlock methods and the vaults each can read, and its failure causes.

## Requirements

### Requirement: A 1Password isle maps credentials to secret references
Each isle in `stores.onepassword.isles` SHALL accept `account`, `serviceAccount`, `fields`, and `leaseHours`. Each value in `fields` SHALL be a 1Password secret reference of the form `op://VAULT/ITEM/FIELD` or `op://VAULT/ITEM/SECTION/FIELD`, where each part is a name or an ID. The broker SHALL reject `config.json` when a reference has another form, an empty part, a query, or a fragment.

#### Scenario: An isle maps several fields of one item
- **WHEN** `stores.onepassword.isles.personal.fields` maps `github.daily` to `op://EXAMPLE_VAULT_ID/EXAMPLE_ITEM_ID/EXAMPLE_SECTION_ID/EXAMPLE_FIELD_ID` and `git.signing` to `op://EXAMPLE_VAULT_ID/EXAMPLE_ITEM_ID/OTHER_SECTION_ID/passphrase`, and a user unlocks `onepassword/personal`
- **THEN** the lease holds the value of each reference for its credential name

#### Scenario: The item holds other data
- **WHEN** the mapped item also holds a public key, a fingerprint, and a file attachment that no reference names
- **THEN** the unlock succeeds
- **AND** the lease holds only the values of the mapped references

#### Scenario: A reference with a query
- **WHEN** an isle maps `github.daily` to `op://EXAMPLE VAULT/EXAMPLE ITEM/one-time password?attribute=otp`
- **THEN** the broker rejects `config.json` and offers no unlock method

#### Scenario: Too many parts
- **WHEN** an isle maps `github.daily` to `op://EXAMPLE VAULT/EXAMPLE ITEM/EXAMPLE SECTION/credential/extra`
- **THEN** the broker rejects `config.json` and offers no unlock method

### Requirement: The broker sends each reference as written
The broker SHALL send each mapped reference to 1Password exactly as `config.json` holds it, without trimming, changing case, or completing it. The broker SHALL NOT try another reference, another item, or another field when a reference fails.

#### Scenario: A trailing space in a reference
- **WHEN** an isle maps `git.signing` to `op://EXAMPLE VAULT/EXAMPLE ITEM/passphrase ` with a trailing space and a user unlocks the isle
- **THEN** the reference that 1Password receives ends with that space

#### Scenario: A reference fails
- **WHEN** 1Password resolves one mapped reference to nothing
- **THEN** the broker sends no other reference in its place
- **AND** the unlock fails

### Requirement: Each reference resolves to exactly one non-empty value
An unlock of a 1Password isle SHALL fail when a mapped reference matches no vault, item, or field, matches more than one vault, item, or field, or resolves to an empty value. No value from that unlock SHALL enter the lease.

#### Scenario: A missing field
- **WHEN** an isle maps `github.daily` and `git.signing`, and the item has no field that the `git.signing` reference names
- **THEN** the unlock fails and Work Status shows **A 1Password reference in this isle matched no field, more than one, or an empty value.**
- **AND** the lease holds no value for `github.daily` from that unlock

#### Scenario: Two items with the same name
- **WHEN** a reference names `EXAMPLE ITEM` and the vault holds two items named `EXAMPLE ITEM`
- **THEN** the unlock fails
- **AND** every isle keeps its values and its deadline

#### Scenario: An empty field
- **WHEN** a reference names a field whose value is empty
- **THEN** the unlock fails

### Requirement: An isle offers the methods it enables
An isle SHALL offer the **1Password** method when it sets `account`, and the **service account token** method when it sets `"serviceAccount": true`. The broker SHALL reject `config.json` when an isle enables neither method.

#### Scenario: Both methods
- **WHEN** a 1Password isle sets `account` and `"serviceAccount": true`
- **THEN** the isle offers **1Password** first and **service account token** second

#### Scenario: Only the desktop method
- **WHEN** a 1Password isle sets `account` and no `serviceAccount`
- **THEN** the isle's only method is **1Password**

#### Scenario: No method
- **WHEN** a 1Password isle sets neither `account` nor `serviceAccount`
- **THEN** the broker rejects `config.json` and offers no unlock method

### Requirement: The 1Password desktop app unlocks on the Mac
The **1Password** method SHALL be a local method. It SHALL read the mapped references through the 1Password desktop app, signed in to the account that `account` names, after the person approves the app's prompt on the Mac. It SHALL read from any vault that the person can read, including the built-in Private vault, and SHALL need no terminal and no service account.

#### Scenario: One 1Password isle in the Private vault
- **WHEN** `config.json` holds one 1Password isle with `account` whose references name the Private vault, the isle is locked, and a user selects **Unlock w/ 1Password** and approves the 1Password prompt on the Mac
- **THEN** Work Status shows **Unlocked until** and a time

#### Scenario: Keeper and 1Password together
- **WHEN** `keeper/work` and `onepassword/personal` are locked, each has a local method, and a user selects **Unlock all on this Mac** and approves the 1Password prompt
- **THEN** both isles unlock, each with its own deadline

#### Scenario: The prompt is declined
- **WHEN** a user selects **Unlock w/ 1Password** and declines the 1Password prompt
- **THEN** the unlock fails and Work Status shows **The 1Password desktop app did not approve. Check its prompt and that Integrate with 1Password SDKs is on.**

### Requirement: A service account token unlocks from any device
The **service account token** method SHALL be an input method with the prompt **1Password service account token**. It SHALL read the mapped references with the submitted token only. Before it contacts 1Password, the broker SHALL remove surrounding whitespace and reject an input that does not start with `ops_` or that holds other whitespace.

#### Scenario: A phone unlocks a freshly started broker
- **WHEN** the daemon has started with every isle locked, the isle's references name a vault that the service account can read, and a user pastes the token under **Unlock w/ service account token** from a phone
- **THEN** Work Status shows **Unlocked until** and a time
- **AND** no prompt appears on the Mac

#### Scenario: Text that is not a token
- **WHEN** a user submits a Keeper One-Time Share link under **Unlock w/ service account token**
- **THEN** the unlock fails and Work Status shows **Paste a 1Password service account token.**
- **AND** the broker sends no request to 1Password

#### Scenario: A revoked token
- **WHEN** a user submits a service account token that 1Password no longer accepts
- **THEN** the unlock fails and Work Status shows **1Password did not accept the service account token.**
- **AND** every isle keeps its values and its deadline

### Requirement: Each method reads only with its own access
The desktop method SHALL read only through the desktop app, and the token method only with the submitted token. A reference that one method cannot read SHALL fail that method's unlock without a read through the other. The broker SHALL hold a submitted token only until the reads of that unlock end, and no lease or reply SHALL hold it.

#### Scenario: The phone method and the Private vault
- **WHEN** an isle's references name the built-in Private vault, which a service account cannot be granted, and a user unlocks the isle with **service account token**
- **THEN** the unlock fails and Work Status shows **A 1Password reference in this isle matched no field, more than one, or an empty value.**
- **AND** no prompt appears on the Mac

#### Scenario: After a token unlock
- **WHEN** an isle has unlocked with a service account token
- **THEN** no `status` reply and no failure text contains the token

### Requirement: 1Password failures name their cause
A failed unlock of a 1Password isle SHALL show the fixed text that this capability names for its cause: a declined desktop prompt, a rejected token, an unmatched or empty reference, a rate limit, or an input that is not a token. Any other cause SHALL show **1Password could not read this isle.** No failure text SHALL include 1Password output.

#### Scenario: A rate limit
- **WHEN** 1Password refuses a read because the service account exceeded its rate limit
- **THEN** Work Status shows **1Password is limiting requests. Try again later.**

#### Scenario: An unnamed cause
- **WHEN** an unlock fails for a cause outside the list
- **THEN** Work Status shows **1Password could not read this isle.**
- **AND** the text contains no 1Password output
