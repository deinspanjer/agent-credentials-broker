# keeper-store Specification

## Purpose
Defines the Keeper secret store: the settings of a Keeper isle in `config.json`, its two unlock methods, and how it selects credentials from the isle's Keeper record.

## Requirements

### Requirement: A Keeper isle reads one record
Each isle in `stores.keeper.isles` SHALL accept `record`, the UID of one Keeper record in the user's vault, `fields`, and `leaseHours`. Each value in `fields` SHALL be the label of one custom field in that record. The store SHALL match a label exactly as written, including case and spaces.

#### Scenario: A label matches one field
- **WHEN** `stores.keeper.isles.default.fields` maps `github.daily` to `EXAMPLE LABEL` and the record has one custom field with the label `EXAMPLE LABEL` and one text value
- **THEN** the lease holds that value for `github.daily`

#### Scenario: A label differs by a trailing space
- **WHEN** `stores.keeper.isles.default.fields` maps `git.signing` to `EXAMPLE LABEL` and the record's field has the label `EXAMPLE LABEL ` with a trailing space
- **THEN** the unlock fails

### Requirement: Keeper Commander unlocks on the Mac
Each Keeper isle SHALL offer a local unlock method with the label **Keeper**. The method SHALL read the isle's `record` through Keeper Commander on the Mac. The method SHALL fail when the isle has no `record`.

#### Scenario: Commander reads the record
- **WHEN** Keeper Commander can log in without input and a user selects **Unlock w/ Keeper**
- **THEN** Work Status shows **Unlocked until** and a time

#### Scenario: Commander cannot log in
- **WHEN** Keeper Commander needs input to log in and a user selects **Unlock w/ Keeper**
- **THEN** the unlock fails
- **AND** Work Status shows that Keeper Commander could not read the configured fields

### Requirement: A One-Time Share link unlocks from any device
Each Keeper isle SHALL offer an input unlock method with the label **one-time-share**. Its input SHALL be one Keeper One-Time Share link for the isle's record. The method SHALL redeem the link as its recipient and select the isle's mapped fields from the shared record. The method SHALL NOT need `record`, a Keeper Commander login, or the user's Keeper password.

#### Scenario: A phone unlocks a freshly started broker
- **WHEN** the daemon has started with every isle locked, and a user submits a new One-Time Share link for the record under **Unlock w/ one-time-share**
- **THEN** Work Status shows **Unlocked until** and a time
- **AND** the lease holds the isle's mapped fields from the shared record

#### Scenario: A link is used a second time
- **WHEN** a user submits a link that another recipient already opened
- **THEN** the unlock fails
- **AND** every isle keeps its values and its deadline

### Requirement: Share links from every Keeper region are accepted
The broker SHALL accept a One-Time Share link of the form `https://HOST/vault/share/#` followed by 43 characters, where `HOST` is one of `keepersecurity.com`, `keepersecurity.eu`, `keepersecurity.com.au`, `keepersecurity.ca`, `keepersecurity.jp`, and `govcloud.keepersecurity.us`. The broker SHALL redeem the link at the host that the link names. The broker SHALL reject a link with any other host before it sends a request.

#### Scenario: A link from the EU region
- **WHEN** a user submits a new One-Time Share link whose host is `keepersecurity.eu` for a record that holds the mapped fields
- **THEN** Work Status shows **Unlocked until** and a time

#### Scenario: A host that only resembles a Keeper host
- **WHEN** a user submits `https://keepersecurity.com.example.org/vault/share/#` followed by 43 characters
- **THEN** the unlock fails
- **AND** the broker sends no request to `keepersecurity.com.example.org`
