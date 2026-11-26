# Spec Delta

## MODIFIED Requirements

### Requirement: The signing key is the one that config.json names
When `gitSigningCredential` is set, the broker SHALL sign commits in a checkout routed through `githubIdentity` with the private key at the path in `gitSigningKey`, and that route SHALL name that path plus `.pub` as the public key. A leading `~/` SHALL resolve against the user's home directory. Without `gitSigningKey`, the path SHALL be `~/.ssh/agent_credentials_broker_signing`. A change to `gitSigningKey` SHALL take effect at the next unlock or renewal, and in a checkout's route at the next agent shell there.

#### Scenario: A configured key
- **WHEN** `gitSigningKey` is `~/.ssh/EXAMPLE_KEY`, a user unlocks, and an agent runs `git commit` in a new OpenCode shell in a checkout that `githubIdentity` grants
- **THEN** the commit carries a signature that verifies against `~/.ssh/EXAMPLE_KEY.pub`

#### Scenario: No configured key
- **WHEN** `config.json` has `gitSigningCredential` and no `gitSigningKey`, and a user commits during a lease in a checkout routed through `githubIdentity`
- **THEN** the commit carries a signature that verifies against `~/.ssh/agent_credentials_broker_signing.pub`

#### Scenario: The key file does not exist
- **WHEN** `gitSigningKey` names a file that does not exist and a user commits during a lease in a checkout routed through `githubIdentity`
- **THEN** `git commit` fails and creates no commit
- **AND** `agent-credentials-broker signing-status` prints `not-loaded`

#### Scenario: The key path changes
- **WHEN** a checkout is routed through `githubIdentity`, the owner changes `gitSigningKey` to `~/.ssh/OTHER_KEY` and renews the isle that holds the signing passphrase, and an agent commits in a new OpenCode shell there
- **THEN** the commit carries a signature that verifies against `~/.ssh/OTHER_KEY.pub`
