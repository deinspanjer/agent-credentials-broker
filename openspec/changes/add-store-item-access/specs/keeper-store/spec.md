# Spec Delta

## ADDED Requirements

### Requirement: A Keeper isle can map a standard field
A Keeper isle SHALL be able to map a credential name to a standard field of its record, such as the Password of a login record, as well as to a custom field. The mapping SHALL say which kind it names, so that a standard field and a custom field with the same label stay distinct. A standard field SHALL resolve to exactly one non-empty value, as a custom field does.

#### Scenario: The Password of a login record
- **WHEN** an isle maps `github.daily` to the standard Password field of its record and that field holds one value
- **THEN** the lease holds that value for `github.daily`

#### Scenario: A custom field named like a standard field
- **WHEN** a record has a Password and a custom field with the label `Password`, and an isle maps `github.daily` to the custom field
- **THEN** the lease holds the custom field's value

#### Scenario: An empty standard field
- **WHEN** an isle maps `github.daily` to the standard Password field and that field is empty
- **THEN** the unlock fails
