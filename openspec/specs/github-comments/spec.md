# github-comments Specification

## Purpose
Defines how an agent comments on GitHub issues and pull requests with routed `gh` in granted repositories and `gh-agent upstream` in public repositories of other owners.

## Requirements

### Requirement: gh-agent comments on an issue or a pull request
`gh-agent upstream issue comment NUMBER --repo OWNER/REPO --body TEXT` and `gh-agent upstream pr comment NUMBER --repo OWNER/REPO --body TEXT` SHALL post `TEXT` as one comment on that issue or pull request. `NUMBER` SHALL be a positive whole number and `TEXT` SHALL be non-empty. The command SHALL accept no other flag than `--route NAME`. On success it SHALL print the comment's URL and exit with code 0.

#### Scenario: A comment on an upstream issue
- **WHEN** `OTHER_OWNER/REPO` is public, issue 12 exists there, a lease holds the selected route's upstream credential, and an agent runs `gh-agent upstream issue comment 12 --repo OTHER_OWNER/REPO --body 'Example text'`
- **THEN** the issue has one new comment with the body `Example text` by the route's `login`
- **AND** the command prints a URL of the form `https://github.com/OTHER_OWNER/REPO/issues/12#issuecomment-ID`

#### Scenario: A comment on a pull request
- **WHEN** pull request 7 exists in `OTHER_OWNER/REPO` and an agent runs `gh-agent upstream pr comment 7 --repo OTHER_OWNER/REPO --body 'Example text'`
- **THEN** the command prints a URL of the form `https://github.com/OTHER_OWNER/REPO/pull/7#issuecomment-ID`

#### Scenario: A body from a file is not accepted
- **WHEN** an agent runs `gh-agent upstream issue comment 12 --repo OTHER_OWNER/REPO --body-file notes.md`
- **THEN** the command exits with code 77 and posts nothing

### Requirement: A comment uses the route's own credential and checks
An `upstream` comment SHALL use the selected route's `upstreamCredential` and SHALL be posted only after GitHub confirms the route's `login`, that the token meets the upstream write scope policy, that the repository is public, that the route's `gitCredentialRepositories` do not grant it, and that the route's `upstreamRepositories` allow it. After a denial the broker SHALL stop without trying another credential.

#### Scenario: The repository is private
- **WHEN** GitHub reports `OTHER_OWNER/REPO` as private and an agent runs `gh-agent upstream issue comment 12 --repo OTHER_OWNER/REPO --body 'Example text'`
- **THEN** the command exits with a non-zero code and sends no comment

#### Scenario: The owner's own repository through the upstream route
- **WHEN** the selected route's `gitCredentialRepositories` list `LOGIN/*` and an agent runs `gh-agent upstream issue comment 3 --repo LOGIN/REPO --body 'Example text'`
- **THEN** the command exits with code 77 and sends no comment

#### Scenario: The owner's own repository from a routed shell
- **WHEN** an agent runs `gh issue comment 3 --body 'Example text'` in a routed checkout granted by `githubIdentities.LOGIN.gitCredentialRepositories`
- **THEN** `gh` gets the route's `credential`, not its `upstreamCredential`

#### Scenario: The isle is locked
- **WHEN** the upstream credential's isle is locked and an agent runs an upstream comment command
- **THEN** the command exits with code 75 and sends no comment

### Requirement: A comment is posted once
For an upstream comment, the broker SHALL send one POST, follow no redirect, and never retry. It SHALL print the URL only when the response names the same repository, the same issue or pull request, and the selected route's `login` as the author. Otherwise it SHALL exit with a non-zero code and say to check the target before another attempt.

#### Scenario: The response cannot be confirmed
- **WHEN** GitHub accepts the request and the response names another author
- **THEN** the command exits with a non-zero code
- **AND** the message says to check the target before retrying

### Requirement: An upstream token without reported scopes is refused
When GitHub confirms the upstream actor but reports no OAuth scopes, the broker SHALL refuse the credential and say that upstream posts need a classic personal access token. It SHALL send no write and try no other credential.

#### Scenario: GitHub accepts the token for the actor but reports no scopes
- **WHEN** the upstream credential is a fine-grained token and the actor check returns no `X-OAuth-Scopes`
- **THEN** the command exits 69, says to use a classic personal access token, and sends no write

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

### Requirement: A comment in a granted repository uses the routed gh
Comments in granted repositories SHALL use routed `gh` with the credential selected by `gitCredentialRepositories` or `githubApps`.

#### Scenario: A repository that a GitHub App route grants
- **WHEN** `githubApps.bot.repositories` lists `LOGIN/REPO` and an agent runs `gh issue comment 3 --body 'Example text'` in a routed checkout of `LOGIN/REPO`
- **THEN** `gh` gets the token of `githubApps.bot`, not an `upstreamCredential`
