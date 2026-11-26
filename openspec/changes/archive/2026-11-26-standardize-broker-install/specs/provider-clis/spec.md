## MODIFIED Requirements

### Requirement: A gh or bkt shell function does not run in a routed shell
In a routed agent shell that runs `sh`, `bash`, `zsh`, `dash`, or `ksh`, the commands `gh` and `bkt` SHALL reach the broker even when the shell's startup files define a shell function of that name, such as the one that `op plugin init gh` installs. Other agent shells and the owner's terminal SHALL keep their functions.

#### Scenario: The 1Password plugin function
- **WHEN** `~/.zshenv` defines a `gh` function that runs `op plugin run -- gh`, the agent shell is `zsh`, and an agent runs `gh pr list` in a routed checkout
- **THEN** the command uses the broker's credential
- **AND** `op` does not run, and no 1Password prompt appears

#### Scenario: The owner's terminal
- **WHEN** the owner runs `gh pr list` in the same checkout from a terminal
- **THEN** the owner's `gh` function and login run as before
