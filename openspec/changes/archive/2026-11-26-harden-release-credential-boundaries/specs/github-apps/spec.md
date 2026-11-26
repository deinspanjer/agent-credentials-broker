# GitHub Apps delta

## ADDED Requirements

### Requirement: An App command does not display its token through gh auth status
`github-app run NAME SET -- gh auth status` SHALL accept ordinary status checks and apply the same token-display refusal as routed `gh`, before it asks the daemon for a token.

#### Scenario: The status command asks to show the App token
- **WHEN** an agent runs `github-app run bot workflows -- gh auth status --show-token`
- **THEN** the command exits 64 with the same diagnostic as routed `gh`
- **AND** no mint is requested and `gh` does not start
