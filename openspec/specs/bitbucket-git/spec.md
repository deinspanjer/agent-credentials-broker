# bitbucket-git Specification

## Purpose
Defines the Bitbucket Cloud Git route: the credential it uses, the repositories it grants, and what Git receives over HTTPS during a lease.

## Requirements

### Requirement: bitbucketGit names one credential
`bitbucketGit` SHALL be an optional object with `credential`, `repositories`, `format`, `email`, `signingCredential`, and `signingKey`. `format` SHALL be absent for an Atlassian API token or `openchamber-basic` for the Base64 form of `email:token`. `email` SHALL be required with `openchamber-basic` and accepted without `format`. A present `email` SHALL be a plain email address. The broker SHALL reject a `config.json` that breaks a rule of this requirement.

#### Scenario: An API token
- **WHEN** `bitbucketGit` has `credential` `work.bitbucket`, an isle maps `work.bitbucket`, and `repositories` is `["WORKSPACE/REPO"]`
- **THEN** the broker accepts `config.json`

#### Scenario: An API token with an email
- **WHEN** `bitbucketGit` has no `format`, `email` `you@example.com`, and a mapped `credential`
- **THEN** the broker accepts `config.json`

#### Scenario: openchamber-basic without an email
- **WHEN** `bitbucketGit.format` is `openchamber-basic` and `bitbucketGit` has no `email`
- **THEN** the broker rejects `config.json` and offers no unlock method

#### Scenario: An email that is not an address
- **WHEN** `bitbucketGit.email` is `Your Name <you@example.com>`
- **THEN** the broker rejects `config.json` and offers no unlock method

### Requirement: bitbucketGit grants exact repositories or a whole workspace
`bitbucketGit.repositories` SHALL hold at least one entry, each `WORKSPACE/REPO` or `WORKSPACE/*`. `WORKSPACE/*` SHALL grant every repository of `WORKSPACE`. The broker SHALL reject a `config.json` with an empty list or any other pattern.

#### Scenario: Every repository of a workspace
- **WHEN** `bitbucketGit.repositories` is `["WORKSPACE/*"]`
- **THEN** the broker accepts `config.json`

#### Scenario: A broader pattern
- **WHEN** `bitbucketGit.repositories` lists `*/*` or `WORKSPACE/api-*`
- **THEN** the broker rejects `config.json` and offers no unlock method

#### Scenario: No repositories
- **WHEN** `bitbucketGit.repositories` is empty
- **THEN** the broker rejects `config.json` and offers no unlock method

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

### Requirement: A locked Bitbucket credential stops Git
When the isle that maps `bitbucketGit.credential` is locked or expired, the helper SHALL print `quit=true` and return no token. Git SHALL then fail without asking another helper, the user's SSH agent, or a terminal prompt.

#### Scenario: The work isle expires
- **WHEN** `keeper/work` maps the Bitbucket credential, `keeper/work` has expired, and a user runs `git fetch` in a checkout routed to `WORKSPACE/REPO`
- **THEN** the fetch fails
- **AND** no SSH connection to Bitbucket is made
