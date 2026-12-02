# github-identities Specification

## Purpose
Defines named GitHub identities beside `githubIdentity`: the repositories that each identity grants, including repositories that an organization owns, how a repository selects its identity, and the Git operations that use it.

## Requirements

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
`agent-credentials-broker identity [NAME]` SHALL ask GitHub for the account of the token of the selected route and SHALL print `login` when the account equals that route's `login`. The route SHALL be `githubIdentities.NAME`, or the only route when `NAME` is omitted and `githubIdentities` has one entry. It SHALL exit with code 69 when the account differs, with code 77 when no route is named `NAME`, and with code 64 when `NAME` is omitted and `githubIdentities` has more than one entry.

#### Scenario: The work token belongs to the work login
- **WHEN** `githubIdentities.work.login` is `YOUR_WORK_LOGIN`, its token belongs to `YOUR_WORK_LOGIN`, and a user runs `agent-credentials-broker identity work` during a lease
- **THEN** the command prints `"login":"YOUR_WORK_LOGIN"`

#### Scenario: The work token belongs to another account
- **WHEN** `githubIdentities.work.login` is `YOUR_WORK_LOGIN` and its token belongs to `YOUR_LOGIN`
- **THEN** `agent-credentials-broker identity work` exits with code 69

#### Scenario: An unknown identity name
- **WHEN** `config.json` has no `githubIdentities.example` and a user runs `agent-credentials-broker identity example` during a lease
- **THEN** the command exits with code 77

#### Scenario: One route and no name
- **WHEN** `githubIdentities` has the one entry `LOGIN`, its token belongs to `LOGIN`, and a user runs `agent-credentials-broker identity` during a lease
- **THEN** the command prints `"login":"LOGIN"`

#### Scenario: Several routes and no name
- **WHEN** `githubIdentities` has the entries `LOGIN` and `work` and a user runs `agent-credentials-broker identity`
- **THEN** the command exits with code 64 and asks for a route name

### Requirement: The upstream gist grant checks the token before release
For each gist credential request, the broker SHALL require classic PAT format and confirm the route's `login` and the token's scopes with one authenticated `GET /user`. The token SHALL have `public_repo` and `gist`, optionally `notifications`, and no other scope. If the check fails, the helper SHALL return `quit=true` and a fixed diagnostic, without releasing a token or trying another credential.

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

#### Scenario: The token belongs to another account
- **WHEN** GitHub reports an account other than the route's `login` for the classic token
- **THEN** the helper refuses the request without returning a token

### Requirement: A GitHub route grants repositories of any owner
`githubIdentities` SHALL be the only GitHub route object, keyed by route name. Each entry SHALL require `login` and `credential`. Each grant in `gitRepositories` and `gitCredentialRepositories` SHALL be `OWNER/REPO` or `OWNER/*` for any `OWNER`, and `OWNER/*` SHALL grant every repository of `OWNER`. A top-level `githubIdentity` or `githubUpstream`, and an entry's `owner`, SHALL be unknown settings. The broker SHALL reject a `config.json` that breaks a rule of this requirement.

#### Scenario: A route that grants its login and an organization
- **WHEN** `githubIdentities.LOGIN` has `login` `LOGIN` and `gitCredentialRepositories` `["LOGIN/*", "EXAMPLE-ORG/REPO"]`
- **THEN** the broker accepts `config.json`

#### Scenario: Every repository of an organization
- **WHEN** `githubIdentities.work` has `gitCredentialRepositories` `["EXAMPLE-ORG/*"]`, and Git asks the broker's helper for `EXAMPLE-ORG/ANY_REPO` during a lease
- **THEN** the helper returns the value of `githubIdentities.work.credential`

#### Scenario: The removed unnamed route
- **WHEN** `config.json` holds a top-level `githubIdentity` or `githubUpstream`
- **THEN** the broker rejects `config.json` with the unknown-setting diagnostic and offers no unlock method

#### Scenario: The removed owner key
- **WHEN** `githubIdentities.work` has `owner` `EXAMPLE-ORG`
- **THEN** the broker rejects `config.json` with the unknown-setting diagnostic and offers no unlock method

#### Scenario: A broader pattern
- **WHEN** `githubIdentities.work.gitRepositories` lists `*/*` or `EXAMPLE-ORG/api-*`
- **THEN** the broker rejects `config.json` and offers no unlock method

#### Scenario: A route without a mapped credential
- **WHEN** `githubIdentities.work.credential` names a credential that no isle maps
- **THEN** the broker rejects `config.json` and offers no unlock method

### Requirement: A repository selects one route
Across `githubIdentities` and its wildcards, at most one route SHALL grant a repository in `gitCredentialRepositories`, and at most one in `gitRepositories`. A repository in `githubApps.NAME.repositories` SHALL be granted by no other App route and no exact route entry; only a route's `OWNER/*` SHALL overlap it, and the App route then selects it. The broker SHALL reject a `config.json` that breaks these rules.

#### Scenario: Two routes grant one repository
- **WHEN** `githubIdentities.LOGIN.gitCredentialRepositories` and `githubIdentities.work.gitCredentialRepositories` both list `EXAMPLE-ORG/REPO`
- **THEN** the broker rejects `config.json` and offers no unlock method

#### Scenario: A wildcard overlaps an exact entry
- **WHEN** `githubIdentities.work.gitCredentialRepositories` lists `EXAMPLE-ORG/*` and `githubIdentities.other.gitCredentialRepositories` lists `EXAMPLE-ORG/REPO`
- **THEN** the broker rejects `config.json` and offers no unlock method

#### Scenario: A wildcard for the route's own login
- **WHEN** `githubIdentities.LOGIN.gitCredentialRepositories` lists `LOGIN/*` and no other route grants a repository of `LOGIN`
- **THEN** the broker accepts `config.json`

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

### Requirement: One GitHub route can grant its classic token for the gist host
A `githubIdentities` entry SHALL accept the optional boolean `gistGitCredential`. A route that sets it to `true` SHALL have `upstreamCredential`, and at most one route SHALL set it to `true`. For HTTPS requests to `gist.github.com`, even without a path, the Git helper SHALL release only that route's `upstreamCredential`, after the classic token's checks, with the route's `login` as username, and otherwise `quit=true` with no token. It SHALL NOT release a route's `credential` for the gist host.

#### Scenario: The gist clone supplies only the host
- **WHEN** `githubIdentities.LOGIN` sets `gistGitCredential` to `true`, its `upstreamCredential` is leased, GitHub confirms the classic token's actor and scopes, and Git requests credentials for `https://gist.github.com` without a path
- **THEN** Git receives the `upstreamCredential` token and `LOGIN`
- **AND** repository credentials and ordinary `gh` commands still select their own routes

#### Scenario: The daily token is never released for gists
- **WHEN** `githubIdentities.LOGIN`'s `credential` is leased and Git requests credentials for `https://gist.github.com`
- **THEN** the helper does not return the `credential` token, whatever the route sets
- **AND** `gh gist create` in a checkout routed to `githubIdentities.LOGIN` still runs with the `credential` token through the routed `gh`

#### Scenario: A gist grant without a classic token
- **WHEN** `githubIdentities.LOGIN` sets `gistGitCredential` to `true` and has no `upstreamCredential`
- **THEN** the broker rejects `config.json` and offers no unlock method

#### Scenario: The grant is not configured
- **WHEN** no route has opted in and Git requests a gist credential
- **THEN** the helper returns `quit=true` without a token

#### Scenario: Another isle stays unlocked
- **WHEN** the gist credential's isle is locked and a different isle is unlocked
- **THEN** the helper returns `quit=true` without a token and names the locked isle on standard error

#### Scenario: Two routes opt in
- **WHEN** two routes set `gistGitCredential` to `true`
- **THEN** the broker rejects the config without choosing either route

### Requirement: One classic token per route serves upstream writes and gist Git
A route's `upstreamCredential` SHALL be its only classic token. It SHALL serve the route's `gh-agent upstream` writes and, when the route sets `gistGitCredential` to `true`, its gist Git requests. With that grant, the one token SHALL hold `public_repo` and `gist`, optionally `notifications`. No setting SHALL name a second classic token for gists.

#### Scenario: One token for both jobs
- **WHEN** `githubIdentities.LOGIN` has `upstreamCredential` `github-LOGIN-classic`, whose token has `public_repo` and `gist`, and `gistGitCredential` `true`, and an agent posts an upstream comment and then pushes to an owned gist
- **THEN** both use the value of `github-LOGIN-classic`
- **AND** `config.json` names no other classic token for `LOGIN`

### Requirement: A route can hold one classic token
A `githubIdentities` entry SHALL accept `upstreamCredential`, a mapped credential that holds a classic personal access token, and `upstreamRepositories`, a list of public `OWNER/REPO` targets. `upstreamRepositories` and `gistGitCredential` SHALL be accepted only with `upstreamCredential`. Without `upstreamRepositories`, a route SHALL allow any public repository that its `gitCredentialRepositories` do not grant. An empty list SHALL allow none.

#### Scenario: Upstream repositories without a classic token
- **WHEN** `githubIdentities.LOGIN` has `upstreamRepositories` and no `upstreamCredential`
- **THEN** the broker rejects `config.json` and offers no unlock method

#### Scenario: Two routes with classic tokens
- **WHEN** `githubIdentities.LOGIN` and `githubIdentities.work` each have their own `upstreamCredential`
- **THEN** the broker accepts `config.json`

### Requirement: A route's own grants never use its classic token
A repository that a route's `gitCredentialRepositories` grant SHALL be served by the route's `credential` and never by its `upstreamCredential`. The broker SHALL reject a `config.json` in which an `upstreamRepositories` entry is granted by the same route's `gitCredentialRepositories`. `gh-agent upstream` SHALL refuse such a target with code 77 before any provider call.

#### Scenario: An upstream target that the route also grants
- **WHEN** `githubIdentities.LOGIN` has `gitCredentialRepositories` `["LOGIN/*"]` and `upstreamRepositories` `["LOGIN/REPO"]`
- **THEN** the broker rejects `config.json` and offers no unlock method

#### Scenario: An upstream write to a granted repository
- **WHEN** `githubIdentities.LOGIN` has `gitCredentialRepositories` `["LOGIN/*"]` and no `upstreamRepositories`, and an agent runs `gh-agent upstream issue comment 3 --repo LOGIN/REPO --body 'Text'`
- **THEN** the command exits with code 77 and sends no request

### Requirement: A route's classic token differs from its daily token
At unlock, a route's `upstreamCredential` value SHALL NOT equal the same route's `credential` value. An equal value SHALL fail the unlock, and every isle SHALL keep its earlier values and deadline.

#### Scenario: The same token in both places
- **WHEN** `githubIdentities.LOGIN.credential` and `githubIdentities.LOGIN.upstreamCredential` hold the same value in the store and a user unlocks
- **THEN** the unlock fails and no isle changes

### Requirement: A command selects a GitHub route by name only when several exist
`identity` and `gh-agent upstream` SHALL use the only `githubIdentities` entry when there is one, and SHALL accept its name. With more than one entry, they SHALL require a route name, `identity NAME` or `gh-agent upstream ... --route NAME`, and SHALL exit with code 64 before any provider call when it is missing. An unknown name SHALL exit with code 77. `gh-agent upstream` SHALL refuse a route without `upstreamCredential` with code 77.

#### Scenario: One route
- **WHEN** `githubIdentities` has the one entry `LOGIN` with an `upstreamCredential`, and an agent runs `gh-agent upstream issue create --repo OTHER_OWNER/REPO --title 'Title' --body 'Body'`
- **THEN** the command uses the classic token of `githubIdentities.LOGIN`

#### Scenario: Several routes without a name
- **WHEN** `githubIdentities` has the entries `LOGIN` and `work`, and an agent runs `gh-agent upstream issue create --repo OTHER_OWNER/REPO --title 'Title' --body 'Body'`
- **THEN** the command exits with code 64 and sends no request

#### Scenario: Several routes with a name
- **WHEN** `githubIdentities` has the entries `LOGIN` and `work`, `work` has an `upstreamCredential`, and an agent runs `gh-agent upstream issue comment 3 --repo OTHER_OWNER/REPO --body 'Text' --route work`
- **THEN** the command posts with the classic token of `githubIdentities.work` as `githubIdentities.work.login`

#### Scenario: A route without a classic token
- **WHEN** `githubIdentities.work` has no `upstreamCredential` and an agent runs `gh-agent upstream issue comment 3 --repo OTHER_OWNER/REPO --body 'Text' --route work`
- **THEN** the command exits with code 77 and sends no request
