# Spec Delta

## Purpose

Defines which SSH key the broker uses to sign commits in a routed checkout and how a user chooses that key.

## ADDED Requirements

### Requirement: The signing key is the one that config.json names
When `gitSigningCredential` is set, the broker SHALL sign with the private key at the path in `gitSigningKey`, and a route SHALL name the file at that path plus `.pub` as the public key. A path that starts with `~/` SHALL resolve against the user's home directory. Without `gitSigningKey`, the path SHALL be `~/.ssh/agent_credentials_broker_signing`. A change to `gitSigningKey` SHALL take effect at the next unlock or renewal for the broker, and when a route is next enabled for a checkout.

#### Scenario: A configured key
- **WHEN** `gitSigningKey` is `~/.ssh/EXAMPLE_KEY`, a user unlocks, enables a route for a checkout, and runs `git commit` in a new OpenCode shell there
- **THEN** the commit carries a signature that verifies against `~/.ssh/EXAMPLE_KEY.pub`

#### Scenario: No configured key
- **WHEN** `config.json` has `gitSigningCredential` and no `gitSigningKey`, and a user commits in a routed checkout during a lease
- **THEN** the commit carries a signature that verifies against `~/.ssh/agent_credentials_broker_signing.pub`

#### Scenario: The key file does not exist
- **WHEN** `gitSigningKey` names a file that does not exist and a user commits in a routed checkout during a lease
- **THEN** `git commit` fails and creates no commit
- **AND** `agent-credentials-broker signing-status` prints `not-loaded`
