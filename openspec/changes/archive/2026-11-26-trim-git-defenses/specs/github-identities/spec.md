## MODIFIED Requirements

### Requirement: Git receives the token of the identity that grants the repository
During a lease, the credential helper SHALL return, for an HTTPS `github.com` repository, the unchanged value of the credential of the identity whose `gitCredentialRepositories` grants it, with the username `x-access-token`. It SHALL return that username whatever username the request names. It SHALL print `quit=true` and return no token when no identity grants the repository or that identity's isle is locked. It SHALL NOT try another identity's token.

#### Scenario: A push to an organization's repository
- **WHEN** `githubIdentities.work` grants `EXAMPLE-ORG/REPO` with credential `work.github`, the isle that maps `work.github` is unlocked, and a user runs `git push` in a checkout routed to that repository
- **THEN** Git authenticates with the value of `work.github`

#### Scenario: The work isle is locked
- **WHEN** `keeper/work` maps `work.github`, `keeper/work` is locked, `keeper/personal` is unlocked, and a user runs `git push` in a checkout routed to `EXAMPLE-ORG/REPO`
- **THEN** the push fails
- **AND** Git receives no token from the broker, and no other credential helper or SSH key is asked

#### Scenario: A repository that no identity grants
- **WHEN** no identity grants `EXAMPLE-ORG/OTHER_REPO` and Git asks the broker's helper for it
- **THEN** the helper prints `quit=true` and returns no token

#### Scenario: The request names another username
- **WHEN** `githubIdentities.work` grants `EXAMPLE-ORG/REPO`, its isle is unlocked, and Git asks the helper for `https://USER@github.com/EXAMPLE-ORG/REPO.git`
- **THEN** the helper returns the username `x-access-token` and the value of `work.github`
