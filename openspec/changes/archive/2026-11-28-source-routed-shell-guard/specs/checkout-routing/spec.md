# Checkout routing delta

## ADDED Requirements

### Requirement: A routed POSIX command shows one added line
In a routed or refused agent shell that runs `sh`, `bash`, `zsh`, `dash`, or `ksh`, the plugin SHALL add exactly one line before the agent's command. That line SHALL source an installed file that removes `gh` and `bkt` startup functions, restores the broker's `bin/` directory first on `PATH`, and exits with code 64 if the CLI wrappers or the checked Git do not resolve. Other shells SHALL receive the agent's command unchanged.

#### Scenario: A routed zsh command
- **WHEN** an agent runs `gh pr list` in a routed checkout whose shell is `zsh`
- **THEN** the command that the host runs is `. 'BROKER_BIN/routed-shell.sh' || exit 64` followed by `gh pr list`

#### Scenario: A startup file shadows gh in dash
- **WHEN** the shell is `dash`, a startup file defines a `gh` function, and an agent runs `gh pr list` in a routed checkout
- **THEN** the broker's `gh` wrapper runs and the function does not

#### Scenario: The build lacks the file
- **WHEN** an agent shell starts in a routed checkout and `BROKER_BIN/routed-shell.sh` does not exist
- **THEN** the shell does not start, and the hook reports **could not build the checkout route.**
