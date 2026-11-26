## Purpose

Provides actionable validation diagnostics without reading credentials or exposing configuration values.

## ADDED Requirements

### Requirement: Work Status distinguishes invalid configuration from no stores
Work Status SHALL show the current validation failure as fixed text, preserve the displayed lease, and offer no unlock method while configuration is invalid. A valid empty `stores` object SHALL show **No store in config.json.**. Corrections SHALL take effect without a restart.

#### Scenario: The file changes during a lease
- **WHEN** the owner introduces and then fixes a bad `leaseHours` value
- **THEN** Work Status names the lease length rule while the file is invalid and then offers configured methods again
- **AND** the active lease keeps its values and deadline

### Requirement: The owner can check configuration offline
`agent-credentials-broker config-check [FILE]` SHALL validate the same rules as the daemon, defaulting to the broker's `config.json`. It SHALL exit 0 for valid configuration or exit 69 and print one fixed diagnostic to standard error. It SHALL not open a store or contact the daemon or a provider.

#### Scenario: An unrecognized setting contains private text
- **WHEN** the owner runs `config-check` on a file with an unknown JSON key and value
- **THEN** the command reports that configuration has an unknown setting
- **AND** neither the key nor the value appears in its output
