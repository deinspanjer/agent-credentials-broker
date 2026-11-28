# Spec Delta

## Purpose

Defines the JSON Schema that describes `config.json`: how a user or a program obtains it, how each store type contributes to it, and how the broker validates configuration against it.

## ADDED Requirements

### Requirement: The broker publishes the schema of config.json
`agent-credentials-broker config-schema` SHALL print one JSON Schema document that describes every setting the installed broker accepts, and exit 0. Each setting SHALL carry a title and a description. The command SHALL run without the daemon, a store, or a provider.

#### Scenario: The schema is printed while the daemon is stopped
- **WHEN** no daemon runs and a user runs `agent-credentials-broker config-schema`
- **THEN** standard output holds one JSON Schema document
- **AND** the command exits 0

#### Scenario: The example configurations match the schema
- **WHEN** each configuration that the documentation gives as an example is validated against the printed schema
- **THEN** every one of them is valid

### Requirement: The broker validates configuration against the published schema
The daemon and `config-check` SHALL reject a `config.json` that does not match the published schema. A configuration SHALL use unique keys within each object and the canonical spelling of each fixed setting. A configuration that matches the schema SHALL still pass every rule that the schema cannot state, such as a route that names an unmapped credential, before the broker accepts it.

#### Scenario: A setting has the wrong type
- **WHEN** `config.json` gives `leaseHours` as a string
- **THEN** `config-check` exits 69
- **AND** Work Status offers no unlock method and keeps every unlocked isle

#### Scenario: A configuration matches the schema and breaks a cross-reference
- **WHEN** `githubIdentity.credential` names a credential that no isle maps
- **THEN** `config-check` exits 69 with the diagnostic for that route

#### Scenario: A valid configuration stays valid
- **WHEN** a canonical configuration that the broker accepted before this requirement is checked
- **THEN** `config-check` prints `config.json is valid` and exits 0

#### Scenario: A key appears twice in one object
- **WHEN** a configuration repeats an object key
- **THEN** `config-check` exits 69 with `config.json repeats an object key; remove the duplicate [duplicate-key]`

#### Scenario: A setting uses noncanonical case
- **WHEN** a configuration uses a fixed setting name that differs from the published schema only by case
- **THEN** `config-check` exits 69 with `config.json uses a different case for a setting; use the spelling in config-schema [setting-case]`

### Requirement: A schema failure reports fixed text
For a configuration that does not match the schema, the broker SHALL report one diagnostic from a fixed set of texts. The diagnostic SHALL contain no key, value, or path taken from the file.

#### Scenario: An unknown setting holds private text
- **WHEN** `config.json` holds an unknown key whose name and value are private text
- **THEN** `config-check` prints `config.json has an unknown setting`
- **AND** neither the key nor the value appears in the output of `config-check` or in Work Status

#### Scenario: A value breaks a pattern
- **WHEN** `tools.gh` is a relative path
- **THEN** `config-check` prints `tools.gh must be an absolute path` and exits 69

### Requirement: Each diagnostic carries a stable rule identifier
The broker SHALL give every configuration diagnostic, from the schema or from another rule, one rule identifier: constant lowercase text that names the rule and never holds text from the file. `config-check` SHALL print the identifier in square brackets after the diagnostic, on the same line. The daemon SHALL report the identifier with the diagnostic in its status. An identifier SHALL keep its meaning when the wording of its diagnostic changes.

#### Scenario: An unknown setting
- **WHEN** a user runs `config-check` on a file with an unknown key
- **THEN** standard error holds `config.json has an unknown setting [unknown-setting]`
- **AND** the command exits 69

#### Scenario: Two routes share a credential
- **WHEN** `githubUpstream` and `githubIdentity` name the same credential
- **THEN** `config-check` prints the diagnostic for incompatible roles followed by `[credential-role-conflict]`
- **AND** the daemon's status carries the same identifier beside the diagnostic

#### Scenario: Every diagnostic has an identifier
- **WHEN** each rule that can reject a configuration is triggered in turn
- **THEN** each diagnostic ends with an identifier, and no two rules share one

### Requirement: Each store type contributes its part of the schema
The published schema SHALL describe every supported store type under `stores`, with the settings of one isle of that type. The schema SHALL also list store types that are planned and not yet supported, each marked as not available. The broker SHALL reject a `config.json` that configures a planned store type.

#### Scenario: A supported store type
- **WHEN** a user reads the published schema
- **THEN** `stores` describes `keeper`, `keychain`, and `onepassword`, each with its isle settings

#### Scenario: A planned store type is configured
- **WHEN** the schema lists a planned store type and `config.json` configures an isle of that type
- **THEN** `config-check` exits 69 with `unsupported secret store type`
