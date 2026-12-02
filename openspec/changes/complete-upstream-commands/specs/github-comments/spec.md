# Spec Delta

## MODIFIED Requirements

### Requirement: Upstream writes accept gist scope only with the upstream gist grant
For every `gh-agent upstream` command, the broker SHALL require `public_repo` and allow optional `notifications`. It SHALL allow `gist` only when the selected route's `gistGitCredential` is `true` and SHALL refuse all other scopes.

#### Scenario: The upstream route opts in
- **WHEN** the route's classic token has `public_repo` and `gist`, the route grants gist Git access, and the remaining write checks pass
- **THEN** the broker sends the approved write with the classic token

#### Scenario: The upstream route does not opt in
- **WHEN** GitHub reports `public_repo` and `gist` for the route's classic token and the route's `gistGitCredential` is omitted or `false`
- **THEN** the command exits with code 69 before posting

#### Scenario: The upstream token is too broad
- **WHEN** GitHub reports a scope other than `public_repo`, `notifications`, or `gist` for a classic token
- **THEN** the command exits with code 69 before posting, even with the gist grant enabled

#### Scenario: A new form checks the same scopes
- **WHEN** GitHub reports the scope `repo` for the route's classic token and an agent runs `gh-agent upstream pr draft 7 --repo OTHER_OWNER/REPO`
- **THEN** the command exits with code 69 and sends no write
