## MODIFIED Requirements

### Requirement: Work Status distinguishes invalid configuration from no stores
Work Status SHALL show every current validation failure as a line `RULE-ID PATH TEXT`, preserve the displayed lease, and offer no unlock method while configuration is invalid. A valid empty `stores` object SHALL show **No store in config.json.**. A missing `config.json` SHALL show that the broker is not set up. Corrections SHALL take effect without a restart.

#### Scenario: The file changes during a lease
- **WHEN** the owner introduces and then fixes a bad `leaseHours` value
- **THEN** Work Status shows the `lease-hours` line with the value's path while the file is invalid and then offers configured methods again
- **AND** the active lease keeps its values and deadline

#### Scenario: Several failures
- **WHEN** `config.json` fails three rules
- **THEN** Work Status shows three lines, in the order that `config-check` prints them
