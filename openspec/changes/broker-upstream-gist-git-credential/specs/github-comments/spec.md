# GitHub comments delta

## MODIFIED Requirements

### Requirement: A comment uses the route's own credential and checks
An `upstream` comment SHALL use the upstream credential and SHALL be posted only after GitHub confirms the configured login, that the token meets the upstream write scope policy, that the repository is public, and that `githubUpstream.repositories` allows it. Comments in granted repositories SHALL use routed `gh` with the credential selected by `gitCredentialRepositories` or `githubApps`. After a denial the broker SHALL stop without trying another credential.

#### Scenario: The repository is private
- **WHEN** GitHub reports `OTHER_OWNER/REPO` as private and an agent runs `gh-agent upstream issue comment 12 --repo OTHER_OWNER/REPO --body 'Example text'`
- **THEN** the command exits with a non-zero code and sends no comment

#### Scenario: The owner's own repository through the upstream route
- **WHEN** an agent runs `gh-agent upstream issue comment 3 --repo YOUR_LOGIN/REPO --body 'Example text'`
- **THEN** the command exits with code 77 and sends no comment

#### Scenario: The owner's own repository from a routed shell
- **WHEN** an agent runs `gh issue comment 3 --body 'Example text'` in a routed checkout granted by `githubIdentity.gitCredentialRepositories`
- **THEN** `gh` gets the daily credential, not the upstream credential

#### Scenario: The isle is locked
- **WHEN** the upstream credential's isle is locked and an agent runs an upstream comment command
- **THEN** the command exits with code 75 and sends no comment

## ADDED Requirements

### Requirement: Upstream writes accept gist scope only with the upstream gist grant
For an upstream create, comment, or edit, the broker SHALL require `public_repo` and allow optional `notifications`. It SHALL allow `gist` only when `githubUpstream.gistGitCredential` is `true` and SHALL refuse all other scopes.

#### Scenario: The upstream route opts in
- **WHEN** the upstream token has `public_repo` and `gist`, the upstream route grants gist Git access, and the remaining write checks pass
- **THEN** the broker sends the approved write with the upstream token

#### Scenario: The upstream route does not opt in
- **WHEN** GitHub reports `public_repo` and `gist` for the upstream token and `githubUpstream.gistGitCredential` is omitted or `false`
- **THEN** the command exits with code 69 before posting

#### Scenario: The upstream token is too broad
- **WHEN** GitHub reports a scope other than `public_repo`, `notifications`, or `gist` for an upstream token
- **THEN** the command exits with code 69 before posting, even with the upstream gist grant enabled
