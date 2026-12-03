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
- **WHEN** the daemon recognizes the operation and returns a valid result under the policy the client requires
- **THEN** the client preserves its meaning even when the builds differ, including a grant or lock refusal

#### Scenario: A legacy daemon returns a credential under an unconfirmed policy
- **WHEN** a credential request succeeds without confirmation of the required selection policy
- **THEN** the client gives the restart message and does not use or hand out the credential

#### Scenario: An older client sends an oversized command
- **WHEN** the request to `/command` exceeds 32 KiB
- **THEN** an older CLI reports `invalid broker request` and exits `64`

#### Scenario: A legacy daemon reports one configuration error
- **WHEN** the daemon reports a configuration failure and no unlock methods
- **THEN** Work Status shows the configuration failure and offers no unlock
