## MODIFIED Requirements

### Requirement: A Keeper isle reads one record
Each isle in `stores.keeper.isles` SHALL accept `record`, the UID of one Keeper record in the user's vault, `fields`, and `leaseHours`. Each value in `fields` SHALL be an object with exactly one key: `custom`, the label of one custom field in that record, or `standard`, the type of one standard field in that record. The store SHALL match a label exactly as written, including case and spaces. The broker SHALL reject a `config.json` in which a value in `fields` is a string or an object with another shape.

#### Scenario: A label matches one field
- **WHEN** `stores.keeper.isles.default.fields` maps `github.daily` to `{"custom": "EXAMPLE LABEL"}` and the record has one custom field with the label `EXAMPLE LABEL` and one text value
- **THEN** the lease holds that value for `github.daily`

#### Scenario: A label differs by a trailing space
- **WHEN** `stores.keeper.isles.default.fields` maps `git.signing` to `{"custom": "EXAMPLE LABEL"}` and the record's field has the label `EXAMPLE LABEL ` with a trailing space
- **THEN** the unlock fails

#### Scenario: The removed string form
- **WHEN** `stores.keeper.isles.default.fields` maps `github.daily` to the string `EXAMPLE LABEL`
- **THEN** the broker rejects `config.json` with `keeper-mapping` at the path `stores.keeper.isles.default.fields."github.daily"` and offers no unlock method

## ADDED Requirements

### Requirement: A Keeper isle can map a standard field
A mapping `{"standard": "TYPE"}` SHALL select the record's standard field of that type, such as the Password of a login record. A standard field SHALL resolve to exactly one non-empty value, as a custom field does. A standard field and a custom field with the same label SHALL stay distinct. Both unlock methods, Keeper Commander and a One-Time Share link, SHALL read standard and custom mappings.

#### Scenario: The Password of a login record
- **WHEN** an isle maps `github.daily` to `{"standard": "password"}` and the record's Password holds one value
- **THEN** the lease holds that value for `github.daily`

#### Scenario: A custom field named like a standard field
- **WHEN** a record has a Password and a custom field with the label `Password`, and an isle maps `github.daily` to `{"custom": "Password"}`
- **THEN** the lease holds the custom field's value

#### Scenario: An empty standard field
- **WHEN** an isle maps `github.daily` to `{"standard": "password"}` and that field is empty
- **THEN** the unlock fails

#### Scenario: A standard field through a share link
- **WHEN** an isle maps `github.daily` to `{"standard": "password"}` and the user unlocks with a One-Time Share link for the record
- **THEN** the lease holds the record's Password for `github.daily`
