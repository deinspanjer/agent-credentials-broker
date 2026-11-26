# Provider CLI delta

## ADDED Requirements

### Requirement: Routed gh auth status does not display its token
Routed `gh auth status` SHALL continue to run without an option to display the token. If the command uses `--show-token` or `-t` in any form accepted by `gh`, it SHALL exit 64 and print `agent-credentials-broker: gh auth status cannot display the token.` before requesting a credential or starting `gh`.

#### Scenario: A clustered shorthand requests the token
- **WHEN** an agent runs `gh auth status -at` in a routed shell
- **THEN** the wrapper refuses with the fixed diagnostic and no credential is requested

#### Scenario: An ordinary status check
- **WHEN** an agent runs `gh auth status --hostname github.com` in a routed checkout with an unlocked isle
- **THEN** the wrapper runs the real CLI with the selected route's token without asking it to show the token
