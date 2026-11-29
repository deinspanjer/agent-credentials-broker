# Spec Delta

## Purpose

Defines what a harness shows of the broker's configuration and state, and how its user gets from there to the configuration app.

## ADDED Requirements

### Requirement: The display shows isles and routes
The display SHALL show each configured isle with its store, its name, and whether it is unlocked, with the lock time when it is. It SHALL show each route with its account, the repositories it grants, and the isle that its credential comes from. A route whose isle is locked SHALL be shown as unavailable until that isle is unlocked.

#### Scenario: One unlocked isle and one route
- **WHEN** the isle `keychain/default` is unlocked and one GitHub route grants `LOGIN/*` from it
- **THEN** the display shows `keychain/default` as unlocked with its lock time
- **AND** shows that agents can use the repositories of `LOGIN`

#### Scenario: A locked isle
- **WHEN** the isle `keeper/work` is locked and one route takes its credential from it
- **THEN** the display shows `keeper/work` as locked and that route as unavailable until it is unlocked

### Requirement: The display is read-only and holds no locator
The display SHALL have no field and no control that changes configuration or lease state. It SHALL show no store locator and no credential value.

#### Scenario: A Keeper isle
- **WHEN** a Keeper isle maps a credential to the field label `EXAMPLE LABEL`
- **THEN** `EXAMPLE LABEL` does not appear in the display

### Requirement: The display leads to the configuration app
The display SHALL offer one action that opens the configuration app. When no configuration exists, the display SHALL say that the broker is not set up and SHALL offer that action as its only content. When the configuration is invalid, the display SHALL show the broker's fixed text for the failed rules with the same action.

#### Scenario: Nothing is set up
- **WHEN** no `config.json` exists
- **THEN** the display says that the broker is not set up and offers to open the app

#### Scenario: An invalid file
- **WHEN** `config.json` fails one rule
- **THEN** the display shows that rule's fixed text and offers to open the app
- **AND** shows no isle or route from the file

### Requirement: The display does not show stale state as current
When the summary cannot be fetched, the display SHALL say that the broker cannot be reached and SHALL NOT show an earlier summary's lease state as current.

#### Scenario: The daemon stops
- **WHEN** the display showed an unlocked isle and the daemon then stops
- **THEN** the display says that the broker cannot be reached and does not show the isle as unlocked

### Requirement: The display runs in any host that provides two operations
The display SHALL get everything it shows from one host operation that returns the broker's summary, and SHALL open the app through one host operation. It SHALL depend on no other feature of a harness.

#### Scenario: A host other than the first
- **WHEN** a host frames the display and provides the two operations
- **THEN** the display shows the same isles and routes as in any other host
