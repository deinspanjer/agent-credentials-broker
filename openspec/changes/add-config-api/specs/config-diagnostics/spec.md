## MODIFIED Requirements

### Requirement: The owner can check configuration offline
`agent-credentials-broker config-check [FILE]` SHALL validate the same rules as the daemon, defaulting to the broker's `config.json`. For a valid file it SHALL print `config.json is valid` and exit 0. Otherwise it SHALL print every failure that the check reports, one line per failure on standard error in the form `RULE-ID PATH TEXT`, and exit 69. It SHALL NOT open a store or contact the daemon or a provider.

#### Scenario: An unrecognized setting contains private text
- **WHEN** the owner runs `config-check` on a file with the unknown key `EXAMPLE_KEY` whose value is `EXAMPLE-PRIVATE-TEXT`
- **THEN** standard error holds the line `unknown-setting EXAMPLE_KEY config.json has an unknown setting`
- **AND** `EXAMPLE-PRIVATE-TEXT` does not appear in the output

#### Scenario: Two failures
- **WHEN** the owner runs `config-check` on a file in which `stores.keeper.isles.work.leaseHours` is `0` and `tools.gh` is a relative path
- **THEN** standard error holds two lines, one with `lease-hours` and `stores.keeper.isles.work.leaseHours`, and one with `tool-path` and `tools.gh`
- **AND** the command exits 69

#### Scenario: A valid file
- **WHEN** the owner runs `config-check` on a valid file
- **THEN** standard output holds `config.json is valid` and the command exits 0
