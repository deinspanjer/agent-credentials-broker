# Spec Delta

## Purpose

Defines the standalone app that owns the broker's setup and configuration: how it starts, how it reaches the broker, and how it presents setup steps.

## ADDED Requirements

### Requirement: Configuration runs in a standalone app
The broker SHALL provide a macOS app that sets up and configures the broker. The app SHALL work on a Mac with no harness installed. A harness SHALL be able to open the app, and the app SHALL then show the same state as when the owner opens it directly.

#### Scenario: A Mac with no harness
- **WHEN** the owner installs the broker on a Mac that has no harness and opens the app
- **THEN** the app starts the first run

#### Scenario: Opened from a harness
- **WHEN** the broker is set up and the owner chooses to open configuration from a harness
- **THEN** the app opens and shows the configured state

### Requirement: The app starts with the first run until the broker is set up
When no configuration exists, the app SHALL open on the first step of the first run. When a configuration exists, the app SHALL NOT start the first run unless the owner asks to run setup again.

#### Scenario: No configuration
- **WHEN** no `config.json` exists and the owner opens the app
- **THEN** the app shows the Store step

#### Scenario: An existing configuration
- **WHEN** a valid `config.json` exists and the owner opens the app
- **THEN** the app does not show the Store step

### Requirement: The app changes configuration only through the broker's operations
The app SHALL read, check, and save configuration through the broker's configuration operations. The app SHALL NOT write `config.json` itself and SHALL NOT apply its own copy of a configuration rule.

#### Scenario: A draft that the broker rejects
- **WHEN** the app's draft fails the broker's check
- **THEN** `config.json` is unchanged
- **AND** the app shows the broker's fixed text for the failed rule

### Requirement: The app fits a narrow and a wide window
The app's screens SHALL be usable at a width of 400 px. At 860 px or wider, the first run SHALL show its list of steps beside the current step. Narrower, it SHALL show the step's number and the count. The app SHALL have a dark and a light theme.

#### Scenario: A narrow window
- **WHEN** the window is 400 px wide during the Token step
- **THEN** the header shows **Step 2 of 3** and no control is cut off

#### Scenario: A wide window
- **WHEN** the window is 1,000 px wide during the Token step
- **THEN** the steps Store, Token, and Unlock are listed beside the step, with Store marked done and Token current

### Requirement: Setup steps for a store come from files with an official link
The steps that help the owner finish a store's setup SHALL come from files in the project, one per setup path. Each file SHALL hold the ordered steps, the command of a step that has one, the condition under which a step applies, and the address of the store's official documentation. The app SHALL show the steps as the file gives them, with a link to that documentation.

#### Scenario: A step with a command
- **WHEN** a store's file holds a step with the text `EXAMPLE STEP` and the command `EXAMPLE-COMMAND`
- **THEN** the app shows `EXAMPLE STEP` with `EXAMPLE-COMMAND` under it

#### Scenario: A step that needs Touch ID
- **WHEN** a store's file marks a step as applying only to a Mac with Touch ID, and the Mac has none
- **THEN** the app does not show that step

#### Scenario: The documentation link
- **WHEN** the owner opens a store's setup steps
- **THEN** the steps end with a link to the address in that store's file
