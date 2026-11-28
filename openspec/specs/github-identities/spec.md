# github-identities Specification

## Purpose
Defines named GitHub identities beside `githubIdentity`: the repositories that each identity grants, including repositories that an organization owns, how a repository selects its identity, and the Git operations that use it.

## Requirements

### Requirement: A named identity grants repositories of one owner
`githubIdentities` SHALL be an optional object whose keys are identity names. Each entry SHALL accept `credential`, `login`, `owner`, `gitRepositories`, `gitCredentialRepositories`, `signingCredential`, and `signingKey`. `owner` SHALL default to `login`. Each list entry SHALL be `OWNER/REPO` or `OWNER/*`, with `OWNER` equal to `owner` in any letter case. `OWNER/*` SHALL grant every repository of `OWNER`. The broker SHALL reject a `config.json` that breaks a rule of this requirement.

#### Scenario: An organization's repository
- **WHEN** `githubIdentities.work` has `login` `YOUR_WORK_LOGIN`, `owner` `EXAMPLE-ORG`, and `gitCredentialRepositories` `["EXAMPLE-ORG/REPO"]`
- **THEN** the broker accepts `config.json`

#### Scenario: Every repository of an organization
- **WHEN** `githubIdentities.work` has `owner` `EXAMPLE-ORG` and `gitCredentialRepositories` `["EXAMPLE-ORG/*"]`, and Git asks the broker's helper for `EXAMPLE-ORG/ANY_REPO` during a lease
- **THEN** the helper returns the value of `githubIdentities.work.credential`

#### Scenario: A repository of another owner
- **WHEN** `githubIdentities.work` has `owner` `EXAMPLE-ORG` and `gitCredentialRepositories` lists `OTHER-ORG/REPO` or `OTHER-ORG/*`
- **THEN** the broker rejects `config.json` and offers no unlock method

#### Scenario: A broader pattern
- **WHEN** `githubIdentities.work.gitRepositories` lists `*/*` or `EXAMPLE-ORG/api-*`
- **THEN** the broker rejects `config.json` and offers no unlock method

#### Scenario: An identity without a mapped credential
- **WHEN** `githubIdentities.work.credential` names a credential that no isle maps
- **THEN** the broker rejects `config.json` and offers no unlock method

### Requirement: A repository selects one identity
Across `githubIdentity`, `githubIdentities`, and their wildcards, at most one identity SHALL grant a repository in `gitCredentialRepositories`, and at most one in `gitRepositories`. A repository in `githubApps.NAME.repositories` SHALL be granted by no other App route and no exact identity entry; only a named identity's `OWNER/*` SHALL overlap it, and the App route then selects it. `githubIdentity` SHALL accept no wildcard. The broker SHALL reject a `config.json` that breaks these rules.

#### Scenario: Two identities grant one repository
- **WHEN** `githubIdentity.gitCredentialRepositories` and `githubIdentities.work.gitCredentialRepositories` both list `EXAMPLE-ORG/REPO`
- **THEN** the broker rejects `config.json` and offers no unlock method

#### Scenario: A wildcard overlaps an exact entry
- **WHEN** `githubIdentities.work.gitCredentialRepositories` lists `EXAMPLE-ORG/*` and `githubIdentities.other.gitCredentialRepositories` lists `EXAMPLE-ORG/REPO`
- **THEN** the broker rejects `config.json` and offers no unlock method

#### Scenario: A wildcard in githubIdentity
- **WHEN** `githubIdentity.gitCredentialRepositories` lists `YOUR_LOGIN/*`
- **THEN** the broker rejects `config.json` and offers no unlock method

#### Scenario: An App repository under a work wildcard
- **WHEN** `githubIdentities.work.gitCredentialRepositories` lists `EXAMPLE-ORG/*` and `githubApps.bot.repositories` lists `EXAMPLE-ORG/REPO`
- **THEN** the broker accepts `config.json`
- **AND** Git through the broker's helper receives the App's token for `EXAMPLE-ORG/REPO` and the work token for `EXAMPLE-ORG/OTHER`

#### Scenario: An App repository that an exact entry also grants
- **WHEN** `githubIdentities.work.gitCredentialRepositories` lists `EXAMPLE-ORG/REPO` and `githubApps.bot.repositories` lists `EXAMPLE-ORG/REPO`
- **THEN** the broker rejects `config.json` and offers no unlock method

#### Scenario: Two App routes grant one repository
- **WHEN** `githubApps.bot` and `githubApps.other` both list `EXAMPLE-ORG/REPO`
- **THEN** the broker rejects `config.json` and offers no unlock method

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

### Requirement: remote-head reads with the identity that grants the repository
`agent-credentials-broker remote-head OWNER/REPO` SHALL use the token of the identity whose `gitRepositories` grants the repository. When no identity grants it, the command SHALL exit with code 77. When that identity's isle is locked, the command SHALL exit with code 75.

#### Scenario: An organization's repository
- **WHEN** `githubIdentities.work.gitRepositories` lists `EXAMPLE-ORG/*`, its isle is unlocked, and a user runs `agent-credentials-broker remote-head EXAMPLE-ORG/REPO`
- **THEN** the command prints the commit ID of the remote `HEAD`

#### Scenario: A repository that no identity grants
- **WHEN** a user runs `agent-credentials-broker remote-head OTHER-ORG/REPO` and no identity grants it in `gitRepositories`
- **THEN** the command exits with code 77

### Requirement: The identity check names the identity
`agent-credentials-broker identity NAME` SHALL ask GitHub for the account of the token of `githubIdentities.NAME` and SHALL print `login` when the account equals that entry's `login`. It SHALL exit with code 69 when the account differs, and with code 77 when no entry is named `NAME`. `identity` without a name SHALL check `githubIdentity` as before.

#### Scenario: The work token belongs to the work login
- **WHEN** `githubIdentities.work.login` is `YOUR_WORK_LOGIN`, its token belongs to `YOUR_WORK_LOGIN`, and a user runs `agent-credentials-broker identity work` during a lease
- **THEN** the command prints `"login":"YOUR_WORK_LOGIN"`

#### Scenario: The work token belongs to another account
- **WHEN** `githubIdentities.work.login` is `YOUR_WORK_LOGIN` and its token belongs to `YOUR_LOGIN`
- **THEN** `agent-credentials-broker identity work` exits with code 69

#### Scenario: An unknown identity name
- **WHEN** `config.json` has no `githubIdentities.example` and a user runs `agent-credentials-broker identity example` during a lease
- **THEN** the command exits with code 77

### Requirement: The personal identity grants only its own repositories
Each `githubIdentity.gitRepositories` or `githubIdentity.gitCredentialRepositories` entry SHALL be an exact `OWNER/REPO` with `OWNER` equal to `githubIdentity.login` in any letter case. The broker SHALL reject a configuration that breaks this rule.

#### Scenario: A grant for a different login
- **WHEN** either list contains `OTHER_OWNER/REPO`, where `OTHER_OWNER` is not `githubIdentity.login`
- **THEN** validation reports the personal grant rule and the broker offers no unlock method

### Requirement: One GitHub identity can grant Git access to the gist host
`githubIdentity`, each `githubIdentities` entry, and `githubUpstream` SHALL accept the optional boolean `gistGitCredential`. At most one route SHALL set it to `true`. The Git helper SHALL answer HTTPS requests to `gist.github.com`, even without a path, with only the selected token and its configured login as username. Without a grant or an active lease for that credential, the helper SHALL return `quit=true` with no token.

#### Scenario: The gist clone supplies only the host
- **WHEN** `githubIdentity.gistGitCredential` is `true`, its isle is unlocked, and Git requests credentials for `https://gist.github.com` without a path
- **THEN** Git receives the `githubIdentity` token and `githubIdentity.login`

#### Scenario: The upstream route grants gist access
- **WHEN** `githubUpstream.gistGitCredential` is `true`, its credential is leased, and GitHub confirms the classic token's actor and scopes
- **THEN** Git receives the `githubUpstream` token and `githubIdentity.login` for an HTTPS request to `gist.github.com`
- **AND** repository credentials and ordinary `gh` commands still select their own routes

#### Scenario: The grant is not configured
- **WHEN** no route has opted in and Git requests a gist credential
- **THEN** the helper returns `quit=true` without a token

#### Scenario: Another isle stays unlocked
- **WHEN** the gist credential's isle is locked and a different isle is unlocked
- **THEN** the helper returns `quit=true` without a token and names the locked isle on standard error

#### Scenario: Two identities opt in
- **WHEN** two identities set `gistGitCredential` to `true`
- **THEN** the broker rejects the config without choosing either identity

#### Scenario: An identity and the upstream route opt in
- **WHEN** an identity and `githubUpstream` both set `gistGitCredential` to `true`
- **THEN** the broker rejects the config without choosing either route

### Requirement: The upstream gist grant checks the token before release
For each upstream gist credential request, the broker SHALL require classic PAT format and confirm the configured login and scopes with one authenticated `GET /user`. The token SHALL have `public_repo` and `gist`, optionally `notifications`, and no other scope. If the check fails, the helper SHALL return `quit=true` and a fixed diagnostic, without releasing a token or trying another credential.

#### Scenario: The upstream token lacks gist scope
- **WHEN** GitHub reports `public_repo` but not `gist` for the classic token
- **THEN** the helper refuses the request without returning a token

#### Scenario: Git requests credentials after a renewal
- **WHEN** a gist request follows a renewal of the upstream credential's isle
- **THEN** the broker checks the token from the new lease before releasing it

#### Scenario: The upstream token is not a classic PAT
- **WHEN** the token does not have GitHub's `ghp_` prefix for classic personal access tokens
- **THEN** the helper refuses the request without contacting GitHub or releasing a token

#### Scenario: The lease ends during the check
- **WHEN** the upstream token's lease ends before the broker can return the result
- **THEN** the helper refuses the request without returning a token
