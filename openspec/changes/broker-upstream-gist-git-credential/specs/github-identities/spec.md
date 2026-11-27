# GitHub identities delta

## MODIFIED Requirements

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

## ADDED Requirements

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
