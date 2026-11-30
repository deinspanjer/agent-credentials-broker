## Purpose

Defines the app that owns the broker's setup and configuration: its bundle, how it starts and reaches the broker, its home screen, its setup steps, and how Work Status leads to it.

## ADDED Requirements

### Requirement: Configuration runs in a standalone app
The broker SHALL provide a macOS app that sets up and configures the broker. The app SHALL work on a Mac with no harness installed. A harness SHALL be able to open the app by its bundle ID, and the app SHALL then show the same state as when the user opens it directly.

#### Scenario: A Mac with no harness
- **WHEN** the user installs the broker standalone on a Mac that has no harness and opens the app
- **THEN** the app starts the first run

#### Scenario: Opened from a harness
- **WHEN** the broker is set up and the user chooses **Open configuration** in Work Status
- **THEN** the app opens and shows its home screen

### Requirement: The app shares the broker's Keychain access group and no other
The app SHALL be a bundle of its own whose signature grants exactly the broker's Keychain access group. A Keychain item that the app saves SHALL be readable by the daemon's unlock with the isle's password. The install SHALL put the app at `~/Applications/Agent Credentials Broker.app`.

#### Scenario: An item saved by the app
- **WHEN** the app saves the item `github-LOGIN` in the isle `agents` under a password, and the user then unlocks `keychain/agents` with that password
- **THEN** the lease holds the item's value

#### Scenario: A build without signing
- **WHEN** the broker is built without signing variables
- **THEN** no app is built, and detection in a running app reports the Keychain as unavailable with its reason

### Requirement: The app starts with the first run until the broker is set up
When no configuration exists, the app SHALL open on the first step of the first run. When a configuration exists, the app SHALL open on its home screen and SHALL start the first run only when the user chooses **Run setup again**.

#### Scenario: No configuration
- **WHEN** no `config.json` exists and the user opens the app
- **THEN** the app shows the Store step

#### Scenario: An existing configuration
- **WHEN** a valid `config.json` exists and the user opens the app
- **THEN** the app shows its home screen and not the Store step

### Requirement: The app changes configuration only through the broker's package
The app SHALL read, check, and save configuration through the broker's configuration package. The app SHALL NOT write `config.json` itself and SHALL NOT apply its own copy of a configuration rule.

#### Scenario: A draft that the check rejects
- **WHEN** the app's draft fails the check
- **THEN** `config.json` is unchanged
- **AND** the app shows each failure's fixed text

### Requirement: The app works without a running daemon
Every step that reads, checks, or saves configuration, runs detection, or lists or saves store items SHALL work while no daemon runs. A step that needs the daemon SHALL say how this installation starts it, and SHALL offer **Start** only when the installation's starter is the app's launch agent.

#### Scenario: A harness installation without a running daemon
- **WHEN** the installation's starter is the harness, no daemon runs, and the user reaches the Unlock step
- **THEN** the step says that the harness starts the broker and offers no **Start**

#### Scenario: A standalone installation without a running daemon
- **WHEN** the installation's starter is the launch agent, no daemon runs, and the user presses **Start** in the Unlock step
- **THEN** the app registers and starts the launch agent, and the step offers the unlock

### Requirement: The app has one window that follows the system theme
The app SHALL have one window that shows the step list beside the current step. Its colours SHALL follow the system's light or dark appearance and SHALL change when the system setting changes.

#### Scenario: The system switches to dark
- **WHEN** the app is open in light appearance and the user switches macOS to dark
- **THEN** the app shows its dark theme without a restart

### Requirement: The home screen unlocks and locks isles
The home screen SHALL show each isle with its store, its state, and its lock time when unlocked, with **Unlock** through each of the isle's methods and **Lock**. Unlock input SHALL reach the daemon sealed, as from Work Status. With an invalid configuration, the home screen SHALL show each failure's path and fixed text in place of the isles.

#### Scenario: Unlock from the app
- **WHEN** the isle `keychain/agents` is locked and the user unlocks it with its password on the home screen
- **THEN** the isle is unlocked, and Work Status shows the same lock time

### Requirement: Setup steps for a store come from a Markdown file with an official link
The steps that help the user finish a store's setup SHALL come from one Markdown file per store in the app's sources. Each file SHALL end with a link to the store's official documentation. The app SHALL show the file as written, with its link opening in the user's browser.

#### Scenario: A step with a command
- **WHEN** a store's file holds the line `EXAMPLE STEP` followed by a code block with `EXAMPLE-COMMAND`
- **THEN** the app shows `EXAMPLE STEP` with `EXAMPLE-COMMAND` under it as code

#### Scenario: The documentation link
- **WHEN** the user opens a store's setup steps
- **THEN** the steps end with the link that the store's file names

### Requirement: Work Status shows run state and failures and opens the app
Work Status SHALL show whether the daemon runs, every configuration failure as a line `RULE-ID PATH TEXT`, and **Open configuration**, which opens the app by its bundle ID. When no `config.json` exists, Work Status SHALL say that the broker is not set up and offer **Open configuration** as its only action. Work Status SHALL show no isle mapping, route, or store locator.

#### Scenario: Nothing is set up
- **WHEN** no `config.json` exists
- **THEN** Work Status says that the broker is not set up and offers **Open configuration**

#### Scenario: Two failures
- **WHEN** `config.json` fails two rules
- **THEN** Work Status shows two lines, each with its rule, path, and text, and offers **Open configuration**

#### Scenario: A Keeper isle
- **WHEN** a Keeper isle maps a credential to the label `EXAMPLE LABEL`
- **THEN** `EXAMPLE LABEL` does not appear in Work Status

#### Scenario: Open configuration
- **WHEN** the user presses **Open configuration**
- **THEN** the app opens on the Mac
