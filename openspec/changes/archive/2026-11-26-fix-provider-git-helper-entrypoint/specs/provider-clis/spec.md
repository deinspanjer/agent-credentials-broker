# Provider CLIs delta

## ADDED Requirements

### Requirement: Packaged provider commands can obtain Git credentials
When invoked by their installed command names, `gh` and `bkt` SHALL let Git obtain the selected credential from the broker. The same behavior SHALL hold when the broker executable is inside a signed app bundle.

#### Scenario: A packaged provider command fetches an HTTPS repository
- **WHEN** the packaged `gh` or `bkt` command starts Git to fetch a granted repository
- **THEN** Git obtains the credential for the HTTPS repository from the broker
- **AND** the provider CLI runs only once
