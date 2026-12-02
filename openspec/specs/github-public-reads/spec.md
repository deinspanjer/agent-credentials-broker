# github-public-reads Specification

## Purpose

Lets an agent read issues, pull requests, diffs, pull request CI, and issue search results in a public GitHub repository that no grant covers, through `gh-agent public`, without any credential.

## Requirements

### Requirement: gh-agent public accepts fixed forms
`gh-agent public` SHALL accept only `issue view NUMBER`, `pr view NUMBER`, `issue list`, `pr list`, `pr diff NUMBER`, `pr checks NUMBER`, `pr reviews NUMBER`, and `search issues QUERY`, each followed by `--repo OWNER/REPO`. The two `view` forms SHALL also accept `--comments`, and `pr checks` SHALL also accept `--watch`. Each flag SHALL appear at most once, in either order. Any other argument list SHALL exit with code 64 and print the usage, before any request.

#### Scenario: An accepted form
- **WHEN** an agent runs `gh-agent public issue view 12 --comments --repo OTHER-OWNER/REPO`
- **THEN** the command reads issue 12 of `OTHER-OWNER/REPO` with its comments

#### Scenario: A flag outside the forms
- **WHEN** an agent runs `gh-agent public pr view 7 --repo OTHER-OWNER/REPO --json title`, `gh-agent public pr list -R OTHER-OWNER/REPO`, `gh-agent public issue list --repo OTHER-OWNER/REPO --repo EXAMPLE-ORG/REPO`, `gh-agent public pr view 7 --repo OTHER-OWNER/REPO --watch`, or `gh-agent public pr reviews 7 --repo OTHER-OWNER/REPO --comments`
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
`gh-agent public` SHALL send only GET requests to the GitHub REST API: one per command, plus up to two for `--comments`. `pr checks` SHALL send four per round: the pull request, then its head commit's check runs, commit statuses, and Actions runs. `pr reviews` SHALL send two: the reviews and the review comments. The command SHALL follow no redirect and SHALL never retry a request, with or without a credential.

#### Scenario: Comments on a long issue
- **WHEN** issue 12 of `OTHER-OWNER/REPO` has 250 comments and an agent runs `gh-agent public issue view 12 --repo OTHER-OWNER/REPO --comments`
- **THEN** the command sends three requests: the issue and two pages of comments

#### Scenario: A renamed repository
- **WHEN** GitHub answers a request with a redirect
- **THEN** the command sends no further request and exits with code 69

#### Scenario: One checks snapshot
- **WHEN** an agent runs `gh-agent public pr checks 7 --repo OTHER-OWNER/REPO`
- **THEN** the command sends four requests, and the last three name the head commit SHA from the first

#### Scenario: Reviews of a pull request
- **WHEN** an agent runs `gh-agent public pr reviews 7 --repo OTHER-OWNER/REPO`
- **THEN** the command sends two requests: the reviews and the review comments of pull request 7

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

### Requirement: PR checks reports the head commit's CI
`pr checks` SHALL print one JSON object with the pull request's `number`, `state`, `url`, `headSha`, a `conclusion`, and three listings: `checkRuns`, `statuses`, and `actionsRuns`. Each listing SHALL have GitHub's `totalCount` and up to 100 `items`. A check run SHALL have `id`, `name`, `status`, `conclusion`, and `url`; a status `context`, `state`, and `url`; an Actions run `id`, `name`, `event`, `status`, `conclusion`, `url`, and `jobsUrl`.

#### Scenario: Runs that wait for approval
- **WHEN** the head commit of pull request 7 has 2 successful check runs, no commit status, and 6 Actions runs of which 5 have conclusion `action_required`, and an agent runs `gh-agent public pr checks 7 --repo OTHER-OWNER/REPO`
- **THEN** standard output is one JSON object whose `statuses` has `totalCount` 0, whose `actionsRuns` lists all 6 runs with their links, and whose `conclusion` is `action_required`
- **AND** the command exits with code 0

#### Scenario: A check run's identifier
- **WHEN** the head commit has check run 4242 and an agent runs `gh-agent public pr checks 7 --repo OTHER-OWNER/REPO`
- **THEN** that item of `checkRuns` has `id` 4242

### Requirement: The checks conclusion claims success only on evidence
The `conclusion` SHALL be the first that applies: `failure` when a status is `failure` or `error` or a completed run has a conclusion other than `success`, `neutral`, `skipped`, or `action_required`; `action_required` when a run has that conclusion; `pending` when an item is not completed; `incomplete` when a listing shows fewer items than its `totalCount`; `none` when every listing is empty; `checks_only` when no status and no Actions run exists; otherwise `success`.

#### Scenario: Only check runs
- **WHEN** every check run of the head commit succeeded and the commit has no status and no Actions run
- **THEN** the `conclusion` is `checks_only`

#### Scenario: No CI yet
- **WHEN** the head commit has no check run, no status, and no Actions run
- **THEN** the `conclusion` is `none`

#### Scenario: A run in progress
- **WHEN** one Actions run is `in_progress` and every other item succeeded
- **THEN** the `conclusion` is `pending`

#### Scenario: A cancelled check run beside a pending one
- **WHEN** one check run completed with conclusion `cancelled` and one Actions run is `queued`
- **THEN** the `conclusion` is `failure`

#### Scenario: More runs than one page
- **WHEN** every listed item succeeded and GitHub reports 120 Actions runs for the head commit
- **THEN** the `conclusion` is `incomplete`

#### Scenario: Statuses and runs that passed
- **WHEN** every check run, status, and Actions run of the head commit succeeded
- **THEN** the `conclusion` is `success`

### Requirement: A cancelled run that a later run replaced does not decide the conclusion
An Actions run that ended `cancelled` SHALL NOT count toward the `conclusion` when the head commit has a later run of the same workflow and event that did not end `skipped`. It SHALL stay listed with `superseded` set to `true`. A run with any other result SHALL count, whatever runs follow it.

#### Scenario: A run that concurrency cancelled
- **WHEN** a workflow ran twice for `pull_request` on the head commit, the earlier run ended `cancelled`, the later one ended `success`, and every other item succeeded
- **THEN** the `conclusion` is `success`, and the cancelled run is listed with `superseded` set to `true`

#### Scenario: A failure before a skipped run
- **WHEN** a workflow ran twice for `pull_request` on the head commit, the earlier run ended `failure`, and the later one ended `skipped`
- **THEN** the `conclusion` is `failure`, and neither run is marked `superseded`

#### Scenario: A cancelled run before a skipped run
- **WHEN** a workflow ran twice for `pull_request` on the head commit, the earlier run ended `cancelled`, and the later one ended `skipped`
- **THEN** the `conclusion` is `failure`, and neither run is marked `superseded`

#### Scenario: One workflow for two events
- **WHEN** a workflow's `push` run ended `cancelled` and its later `pull_request` run ended `success` on the head commit
- **THEN** the cancelled run is not marked `superseded`, and the `conclusion` is `failure`

### Requirement: The checks watch is bounded
With `--watch`, `pr checks` SHALL take a snapshot, wait 180 seconds, and repeat, for at most 10 rounds. It SHALL print the first snapshot, each later snapshot that differs from the last one printed, and the final snapshot. Each printed snapshot SHALL add its `round`; the final one SHALL add `watchEnded`: `settled` after a round with at least one item, no pending item, and no incomplete listing, else `round_limit`.

#### Scenario: CI finishes during the watch
- **WHEN** an agent runs `gh-agent public pr checks 7 --repo OTHER-OWNER/REPO --watch`, the first round finds one Actions run in progress, and the second finds it successful
- **THEN** standard output has two JSON lines, the second with `watchEnded` set to `settled`
- **AND** the command exits with code 0 after eight requests

#### Scenario: CI that never settles
- **WHEN** every round finds an Actions run in progress
- **THEN** the command sends 40 requests, the last printed snapshot has `round` 10 and `watchEnded` set to `round_limit`, and the command exits with code 0

### Requirement: The checks watch follows the head commit
Each round of `--watch` SHALL read the pull request again and SHALL report the CI of the head commit it finds in that round.

#### Scenario: A push during the watch
- **WHEN** the head commit of pull request 7 changes between the first and second rounds
- **THEN** the second round's check runs, statuses, and Actions runs requests name the new commit SHA
- **AND** the second round's snapshot is printed with the new `headSha`

### Requirement: The checks watch stops at the anonymous rate limit
When GitHub's last response in a round reports fewer remaining requests than a round needs, `--watch` SHALL print the final snapshot with `watchEnded` set to `rate_limit`, say on standard error until when the limit is spent, and exit with code 0. A refused or failed request SHALL end the command with that request's fixed message and code 69, after the snapshots already printed.

#### Scenario: Three requests left
- **WHEN** the first round's last response carries `X-RateLimit-Remaining: 3` and `X-RateLimit-Reset: 1798000000`
- **THEN** the command sends no further request, prints the snapshot with `watchEnded` set to `rate_limit`, and standard error names `2026-12-23T04:26:40Z`

#### Scenario: GitHub demands a credential
- **WHEN** the second round's first request gets HTTP 401 or HTTP 403
- **THEN** the command exits with code 69 with the fixed HTTP status message
- **AND** no request carries a credential, and no further request is sent

### Requirement: PR reviews prints reviews and review comments
`pr reviews` SHALL print one JSON object with `reviews`, `reviewsTruncated`, `reviewComments`, and `reviewCommentsTruncated`. A review SHALL have `id`, `author`, `state`, `submittedAt`, `body`, and `url`. A review comment SHALL have `id`, `reviewId`, `inReplyToId`, `author`, `createdAt`, `path`, `line`, `body`, and `url`. Each list SHALL hold at most 100 entries, oldest first.

#### Scenario: A reviewed pull request
- **WHEN** pull request 7 of `OTHER-OWNER/REPO` has 2 reviews and 3 review comments and an agent runs `gh-agent public pr reviews 7 --repo OTHER-OWNER/REPO`
- **THEN** standard output is one JSON object with 2 `reviews`, 3 `reviewComments`, and both truncation fields set to `false`
- **AND** the command exits with code 0

### Requirement: PR reviews keeps the newest review comments
When a pull request has more than 100 review comments, `pr reviews` SHALL list the newest 100, oldest first, and set `reviewCommentsTruncated` to `true`. When it has more than 100 reviews, it SHALL list the oldest 100 and set `reviewsTruncated` to `true`. A truncation field SHALL be `true` only when GitHub reports a further page.

#### Scenario: More review comments than the cap
- **WHEN** pull request 7 has 150 review comments and an agent runs `gh-agent public pr reviews 7 --repo OTHER-OWNER/REPO`
- **THEN** `reviewComments` holds the newest 100, oldest first, and `reviewCommentsTruncated` is `true`

#### Scenario: Exactly the cap
- **WHEN** pull request 7 has exactly 100 review comments and GitHub reports no further page
- **THEN** `reviewCommentsTruncated` is `false`
