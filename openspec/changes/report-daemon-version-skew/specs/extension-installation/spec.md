## ADDED Requirements

### Requirement: An unsupported socket operation tells the user to restart
When the running daemon cannot handle an installed client's socket operation, the client SHALL report `agent-credentials-broker: this command and the running broker are incompatible; restart the broker with the installed build.` The operation SHALL stop without retrying or falling back to another credential.

#### Scenario: A new helper asks an older daemon to authorize a public upstream read
- **WHEN** the daemon does not implement the public upstream read operation
- **THEN** the Git helper prints the restart message and returns `quit=true`
- **AND** Git receives no credential from the helper

#### Scenario: A command is unsupported
- **WHEN** the daemon rejects an endpoint or command that the client uses as unsupported
- **THEN** Work Status and the configuration app display the restart message for the affected operation
- **AND** a command-line client outside the Git credential protocol exits `69` with the same message

#### Scenario: The running daemon supports the operation
- **WHEN** the daemon recognizes the operation and returns a valid result
- **THEN** the client preserves its meaning even when the builds differ, including a grant or lock refusal
