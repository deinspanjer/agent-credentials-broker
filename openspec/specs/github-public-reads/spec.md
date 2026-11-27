# github-public-reads Specification

## Purpose

Lets an agent read issues, pull requests, diffs, and issue search results in a public GitHub repository that no grant covers, through `gh-agent public`, without any credential.

## Requirements

### Requirement: gh-agent public accepts six fixed forms
`gh-agent public` SHALL accept only `issue view NUMBER`, `pr view NUMBER`, `issue list`, `pr list`, `pr diff NUMBER`, and `search issues QUERY`, each followed by `--repo OWNER/REPO`. The two `view` forms SHALL also accept `--comments`. Each flag SHALL appear at most once, in either order. Any other argument list SHALL exit with code 64 and print the usage, before any request.

#### Scenario: An accepted form
- **WHEN** an agent runs `gh-agent public issue view 12 --comments --repo OTHER-OWNER/REPO`
- **THEN** the command reads issue 12 of `OTHER-OWNER/REPO` with its comments

#### Scenario: A flag outside the forms
- **WHEN** an agent runs `gh-agent public pr view 7 --repo OTHER-OWNER/REPO --json title`, `gh-agent public pr list -R OTHER-OWNER/REPO`, or `gh-agent public issue list --repo OTHER-OWNER/REPO --repo EXAMPLE-ORG/REPO`
- **THEN** the command exits with code 64, and standard error shows the usage
- **AND** no request is sent

#### Scenario: A write form
- **WHEN** an agent runs `gh-agent public issue comment 12 --repo OTHER-OWNER/REPO --body 'Text'`
- **THEN** the command exits with code 64, and no request is sent

#### Scenario: A missing repository
- **WHEN** an agent runs `gh-agent public pr list` in a checkout whose `origin` is `OTHER-OWNER/REPO`
- **THEN** the command exits with code 64, and no request is sent

### Requirement: Arguments are checked before any request
`NUMBER` SHALL be a positive whole number and `OWNER/REPO` SHALL be a valid GitHub repository name. `QUERY` SHALL be non-empty, at most 256 characters, and SHALL contain no `repo:`, `org:`, or `user:` qualifier in any letter case. An argument that fails a check SHALL exit with code 64 before any request.

#### Scenario: A number that is not positive
- **WHEN** an agent runs `gh-agent public pr diff 0 --repo OTHER-OWNER/REPO`
- **THEN** the command exits with code 64, and no request is sent

#### Scenario: A query that names another repository
- **WHEN** an agent runs `gh-agent public search issues 'crash Repo:EXAMPLE-ORG/REPO' --repo OTHER-OWNER/REPO`
- **THEN** the command exits with code 64, and no request is sent

### Requirement: Public reads send no credential
Each request of `gh-agent public` SHALL carry no `Authorization` header and no other credential, and SHALL name no login in its `User-Agent`. The command SHALL NOT contact the broker daemon or read `config.json`. Tokens in its environment and entries in `~/.netrc` SHALL stay unused.

#### Scenario: A token in the environment and an unlocked lease
- **WHEN** `GH_TOKEN` and `GITHUB_TOKEN` are set, an isle with a GitHub token is unlocked, and an agent runs `gh-agent public issue list --repo OTHER-OWNER/REPO`
- **THEN** GitHub receives the request without an `Authorization` header
- **AND** the broker daemon receives no connection

#### Scenario: A .netrc entry for the API host
- **WHEN** `~/.netrc` has an entry for `api.github.com` and an agent runs `gh-agent public pr view 7 --repo OTHER-OWNER/REPO`
- **THEN** GitHub receives the request without an `Authorization` header

#### Scenario: Every isle locked and the daemon stopped
- **WHEN** no `agent-credentials-broker serve` process runs and an agent runs `gh-agent public pr diff 7 --repo OTHER-OWNER/REPO`
- **THEN** the command prints the diff and exits with code 0

### Requirement: Each form sends a fixed, small number of requests
`gh-agent public` SHALL send only GET requests to the GitHub REST API: one per command, plus up to two for `--comments`. It SHALL follow no redirect and SHALL never retry a request, with or without a credential.

#### Scenario: Comments on a long issue
- **WHEN** issue 12 of `OTHER-OWNER/REPO` has 250 comments and an agent runs `gh-agent public issue view 12 --repo OTHER-OWNER/REPO --comments`
- **THEN** the command sends three requests: the issue and two pages of comments

#### Scenario: A renamed repository
- **WHEN** GitHub answers a request with a redirect
- **THEN** the command sends no further request and exits with code 69

### Requirement: View output is a fixed JSON object
A `view` form SHALL print one JSON object with the item's `number`, `title`, `state`, `author`, `createdAt`, `updatedAt`, `closedAt`, `labels`, `body`, `url`, and `commentCount`. `issue view` SHALL add `isPullRequest`. `pr view` SHALL add `draft`, `merged`, `base`, and `head`. With `--comments`, the object SHALL add up to 200 `comments`, oldest first, and `commentsTruncated`.

#### Scenario: A pull request with comments
- **WHEN** pull request 7 of `OTHER-OWNER/REPO` has 3 comments and an agent runs `gh-agent public pr view 7 --repo OTHER-OWNER/REPO --comments`
- **THEN** standard output is one JSON object with the listed pull request fields, 3 `comments` that each have `author`, `createdAt`, `body`, and `url`, and `commentsTruncated` set to `false`
- **AND** the command exits with code 0

#### Scenario: More comments than the cap
- **WHEN** issue 12 has 250 comments and an agent runs `gh-agent public issue view 12 --repo OTHER-OWNER/REPO --comments`
- **THEN** the object has the oldest 200 comments and `commentsTruncated` set to `true`

#### Scenario: An issue number that is a pull request
- **WHEN** number 7 of `OTHER-OWNER/REPO` is a pull request and an agent runs `gh-agent public issue view 7 --repo OTHER-OWNER/REPO`
- **THEN** the object has `isPullRequest` set to `true`

### Requirement: List and search output are bounded JSON
`issue list` and `pr list` SHALL print a JSON array of at most 30 open items, newest first, each with `number`, `title`, `state`, `author`, `updatedAt`, and `url`. `issue list` SHALL omit pull requests. `search issues` SHALL search only `OWNER/REPO` and print an object with `totalCount`, `incompleteResults`, and at most 30 `items` that add `isPullRequest`.

#### Scenario: Listing pull requests
- **WHEN** `OTHER-OWNER/REPO` has 45 open pull requests and an agent runs `gh-agent public pr list --repo OTHER-OWNER/REPO`
- **THEN** standard output is a JSON array of the 30 newest, and the command exits with code 0

#### Scenario: Searching one repository
- **WHEN** an agent runs `gh-agent public search issues 'timeout is:open' --repo OTHER-OWNER/REPO`
- **THEN** GitHub receives the query `timeout is:open repo:OTHER-OWNER/REPO`
- **AND** standard output is one JSON object with at most 30 `items`

### Requirement: Diff output is the diff text, capped
`pr diff` SHALL print the pull request's diff as GitHub serves it, up to 1 MiB. When the diff is longer, the command SHALL print the first 1 MiB, say on standard error that the output stops at 1 MiB, and exit with code 0.

#### Scenario: A diff over the cap
- **WHEN** the diff of pull request 7 is 3 MiB and an agent runs `gh-agent public pr diff 7 --repo OTHER-OWNER/REPO`
- **THEN** standard output has the first 1 MiB of the diff, and standard error says that the output stops at 1 MiB
- **AND** the command exits with code 0

### Requirement: A missing or non-public target gives one fixed message
When GitHub answers a request with HTTP 404, the command SHALL exit with code 69 and say that GitHub found no such public repository, issue, or pull request. Standard output SHALL be empty. The command SHALL send no further request.

#### Scenario: A private repository
- **WHEN** `EXAMPLE-ORG/REPO` is private and an agent runs `gh-agent public issue view 12 --repo EXAMPLE-ORG/REPO`
- **THEN** the command exits with code 69 with the fixed not-found message
- **AND** no credential is tried

### Requirement: A spent rate limit gives the reset time and no retry
When GitHub answers with HTTP 403 or 429 and `X-RateLimit-Remaining: 0`, the command SHALL exit with code 69 and print a fixed message with the reset time from `X-RateLimit-Reset` in UTC. It SHALL print nothing from the response body, SHALL send no further request, and SHALL try no credential.

#### Scenario: The anonymous limit is spent
- **WHEN** GitHub answers the first request with HTTP 403, `X-RateLimit-Remaining: 0`, and `X-RateLimit-Reset: 1798000000`, and an agent runs `gh-agent public issue view 12 --repo OTHER-OWNER/REPO --comments`
- **THEN** exactly one request reaches GitHub
- **AND** the command exits with code 69, and standard error is the fixed rate-limit message with `2026-12-23T04:26:40Z`
- **AND** standard output is empty

#### Scenario: The limit is spent between pages
- **WHEN** the issue request succeeds and the first comments request gets HTTP 429 with `X-RateLimit-Remaining: 0`
- **THEN** the command exits with code 69 with the rate-limit message, and standard output is empty

### Requirement: Other failures give fixed messages
Any other non-success status, a request that does not complete, or a response that cannot be read or exceeds the size limit SHALL exit with code 69 and a fixed message. A message SHALL contain at most the HTTP status number and never text from the response. Standard output SHALL be empty, and the command SHALL send no further request.

#### Scenario: GitHub returns a server error
- **WHEN** GitHub answers with HTTP 502 and a body that contains `Example provider text`
- **THEN** the command exits with code 69, and standard error names HTTP 502 and does not contain `Example provider text`

#### Scenario: A response that is not the expected JSON
- **WHEN** GitHub answers `gh-agent public pr list --repo OTHER-OWNER/REPO` with HTTP 200 and a body that is not a JSON array
- **THEN** the command exits with code 69 with the fixed unreadable-response message
