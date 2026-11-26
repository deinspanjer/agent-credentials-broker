## MODIFIED Requirements

### Requirement: Git receives the Bitbucket token for a granted repository
During a lease, the credential helper SHALL return, for an HTTPS `bitbucket.org` repository that `bitbucketGit.repositories` grants, the username `x-bitbucket-api-token-auth` and the API token. With `openchamber-basic`, the token SHALL be the part after the email, and the email SHALL equal `bitbucketGit.email`. Otherwise the helper SHALL print `quit=true` and return no token.

#### Scenario: A push to a granted repository
- **WHEN** `bitbucketGit.repositories` lists `WORKSPACE/REPO`, the isle that maps its credential is unlocked, and a user runs `git push` in a checkout routed to that repository
- **THEN** Git authenticates to `https://bitbucket.org/WORKSPACE/REPO.git` with the username `x-bitbucket-api-token-auth` and the configured API token

#### Scenario: A repository granted by the workspace wildcard
- **WHEN** `bitbucketGit.repositories` is `["WORKSPACE/*"]` and Git asks the broker's helper for `bitbucket.org` and the path `WORKSPACE/ANY_REPO` during a lease
- **THEN** the helper returns the username `x-bitbucket-api-token-auth` and the API token

#### Scenario: A repository that is not granted
- **WHEN** Git asks the broker's helper for `bitbucket.org` and the path `OTHER_WORKSPACE/REPO`, which `bitbucketGit.repositories` does not grant
- **THEN** the helper prints `quit=true` and returns no token

#### Scenario: The stored email differs
- **WHEN** `bitbucketGit.format` is `openchamber-basic` and the stored value encodes an email other than `bitbucketGit.email`
- **THEN** the helper prints `quit=true` and returns no token

#### Scenario: A URL carries an account name
- **WHEN** `bitbucketGit.repositories` lists `WORKSPACE/REPO`, its isle is unlocked, and Git fetches `https://USER@bitbucket.org/WORKSPACE/REPO.git`, the form that Bitbucket's web interface gives
- **THEN** Git authenticates with the username `x-bitbucket-api-token-auth` and the configured API token
