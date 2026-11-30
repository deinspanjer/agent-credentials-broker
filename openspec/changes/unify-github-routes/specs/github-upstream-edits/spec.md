## MODIFIED Requirements

### Requirement: Replace the body inline
`gh-agent upstream issue edit NUMBER --repo OWNER/REPO --body TEXT` and `gh-agent upstream pr edit NUMBER --repo OWNER/REPO --body TEXT` SHALL replace the full body with `TEXT` and leave other fields unchanged. `NUMBER` SHALL be a positive integer and `TEXT` SHALL be non-empty. The command SHALL accept only the two shown flags and `--route NAME`.

#### Scenario: Edit an upstream issue
- **WHEN** the selected route's `login` authored issue 12 and the caller uses `issue edit 12` on its allowed public repository
- **THEN** the command replaces the body and prints the issue URL on success

#### Scenario: Edit an upstream pull request
- **WHEN** the selected route's `login` authored pull request 7 and the caller uses `pr edit 7` on its allowed public repository
- **THEN** the command replaces the body and prints the pull request URL on success

#### Scenario: Edit with a body file
- **WHEN** the caller passes `--body-file` instead of `--body`
- **THEN** the command exits `77` without a write

### Requirement: Use the configured upstream credential
The broker SHALL use only the selected route's `upstreamCredential` for an edit. Before writing, it SHALL require a classic token that meets the upstream write scope policy, an authenticated actor matching the route's `login`, and a verified public repository that the route's `gitCredentialRepositories` do not grant and its `upstreamRepositories` allow.

#### Scenario: The upstream lease is locked
- **WHEN** the isle of the route's `upstreamCredential` is locked and the route's daily token is available
- **THEN** the command exits `75` without a provider call

#### Scenario: The upstream repository is disallowed
- **WHEN** the route's `gitCredentialRepositories` grant the repository, or the route's `upstreamRepositories` do not list it
- **THEN** the command exits `77` without a provider call

### Requirement: Verify the target and its author before an edit
The broker SHALL write only after GitHub confirms the item number, repository, type, and author. The author SHALL match the selected route's `login`, and the type SHALL match `issue` or `pr` in the command.

#### Scenario: Another account authored the target
- **WHEN** GitHub reports a different author
- **THEN** the command exits `69` without a write

#### Scenario: The number belongs to the wrong type of item
- **WHEN** the caller uses `pr edit` with an issue number or `issue edit` with a pull request number
- **THEN** the command exits `69` without a write
