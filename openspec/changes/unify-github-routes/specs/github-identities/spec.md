## MODIFIED Requirements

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
For each gist credential request under a `gistGitCredential` of `"upstreamCredential"`, the broker SHALL require classic PAT format and confirm the route's `login` and the token's scopes with one authenticated `GET /user`. The token SHALL have `public_repo` and `gist`, optionally `notifications`, and no other scope. If the check fails, the helper SHALL return `quit=true` and a fixed diagnostic, without releasing a token or trying another credential.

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

## REMOVED Requirements

### Requirement: A named identity grants repositories of one owner
**Reason**: Replaced by "A GitHub route grants repositories of any owner". `githubIdentities` is the only route shape, and `owner` is removed because each grant names its owner.
**Migration**: Remove `owner`. Keep each grant as written.

### Requirement: A repository selects one identity
**Reason**: Replaced by "A repository selects one route", which states the same overlap rules over `githubIdentities` only. The wildcard ban on `githubIdentity` goes with that route.
**Migration**: None beyond moving `githubIdentity` to a `githubIdentities` entry.

### Requirement: One GitHub identity can grant Git access to the gist host
**Reason**: Replaced by "One GitHub route can grant one of its tokens for the gist host". `gistGitCredential` now names the route's token to release, `"credential"` or `"upstreamCredential"`, and `githubUpstream` is removed.
**Migration**: Where an identity set `gistGitCredential` to `true`, set it to `"credential"` on that route. Where `githubUpstream` set it, set it to `"upstreamCredential"` on the route that holds the classic token.

### Requirement: The personal identity grants only its own repositories
**Reason**: The unnamed `githubIdentity` route is removed. Every route grants `OWNER/REPO` or `OWNER/*` for any owner.
**Migration**: Move `githubIdentity` to `githubIdentities.NAME` with the same `login` and `credential`. Its exact grants stay valid, and `LOGIN/*` is now accepted.

## ADDED Requirements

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

### Requirement: One GitHub route can grant one of its tokens for the gist host
A `githubIdentities` entry SHALL accept an optional `gistGitCredential` of `"credential"` or `"upstreamCredential"`; the latter SHALL require `upstreamCredential`, and at most one route SHALL set it. For HTTPS requests to `gist.github.com`, even without a path, the Git helper SHALL release only the named token, after the checks for that token, with the route's `login` as username, and otherwise `quit=true` with no token. It SHALL never release the route's other token.

#### Scenario: The gist clone supplies only the host
- **WHEN** `githubIdentities.LOGIN` sets `gistGitCredential` to `"upstreamCredential"`, its `upstreamCredential` is leased, GitHub confirms the classic token's actor and scopes, and Git requests credentials for `https://gist.github.com` without a path
- **THEN** Git receives the `upstreamCredential` token and `LOGIN`
- **AND** repository credentials and ordinary `gh` commands still select their own routes

#### Scenario: The daily token for gists
- **WHEN** `githubIdentities.LOGIN` sets `gistGitCredential` to `"credential"`, its `credential` is leased, and Git requests credentials for `https://gist.github.com`
- **THEN** Git receives the `credential` token and `LOGIN`
- **AND** the route's `upstreamCredential`, if any, is not released

#### Scenario: A gist grant without a classic token
- **WHEN** `githubIdentities.LOGIN` sets `gistGitCredential` to `"upstreamCredential"` and has no `upstreamCredential`
- **THEN** the broker rejects `config.json` and offers no unlock method

#### Scenario: A boolean gist grant
- **WHEN** `githubIdentities.LOGIN` sets `gistGitCredential` to `true`
- **THEN** the broker rejects `config.json` and offers no unlock method

#### Scenario: The grant is not configured
- **WHEN** no route has opted in and Git requests a gist credential
- **THEN** the helper returns `quit=true` without a token

#### Scenario: Another isle stays unlocked
- **WHEN** the gist credential's isle is locked and a different isle is unlocked
- **THEN** the helper returns `quit=true` without a token and names the locked isle on standard error

#### Scenario: Two routes opt in
- **WHEN** two routes set `gistGitCredential`
- **THEN** the broker rejects the config without choosing either route

### Requirement: The daily-token gist grant releases the token as a repository grant does
For each gist credential request under a `gistGitCredential` of `"credential"`, the broker SHALL apply exactly the checks with which it releases the route's daily token for a granted repository: an active lease of the token's isle, bound to the current configuration, with a non-empty value, and a value without NUL, CR, or LF of at most 32,000 bytes. It SHALL make no provider call and SHALL NOT check the token's format or permissions; GitHub enforces them at the push.

#### Scenario: No provider call before release
- **WHEN** `githubIdentities.LOGIN` sets `gistGitCredential` to `"credential"`, its isle is unlocked, and Git requests credentials for `https://gist.github.com`
- **THEN** the helper returns the token and `LOGIN` without sending a request to GitHub

#### Scenario: A value with a line break
- **WHEN** the leased daily token holds a line break
- **THEN** the helper refuses the request without returning a token
- **AND** no other token is released

#### Scenario: GitHub refuses the push
- **WHEN** the helper released the daily token and GitHub refuses the Git push to the gist
- **THEN** Git reports GitHub's refusal, and the broker releases no other token for a retry

### Requirement: One classic token per route serves upstream writes and gist Git
A route's `upstreamCredential` SHALL be its only classic token. It SHALL serve the route's `gh-agent upstream` writes and, when the route's `gistGitCredential` is `"upstreamCredential"`, its gist Git requests. With that grant, the one token SHALL hold `public_repo` and `gist`, optionally `notifications`. No setting SHALL name a second classic token for gists.

#### Scenario: One token for both jobs
- **WHEN** `githubIdentities.LOGIN` has `upstreamCredential` `github-LOGIN-classic`, whose token has `public_repo` and `gist`, and `gistGitCredential` `"upstreamCredential"`, and an agent posts an upstream comment and then pushes to an owned gist
- **THEN** both use the value of `github-LOGIN-classic`
- **AND** `config.json` names no other classic token for `LOGIN`

### Requirement: A route can hold one classic token
A `githubIdentities` entry SHALL accept `upstreamCredential`, a mapped credential that holds a classic personal access token, and `upstreamRepositories`, a list of public `OWNER/REPO` targets. `upstreamRepositories`, and a `gistGitCredential` of `"upstreamCredential"`, SHALL be accepted only with `upstreamCredential`. Without `upstreamRepositories`, a route SHALL allow any public repository that its `gitCredentialRepositories` do not grant. An empty list SHALL allow none.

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
