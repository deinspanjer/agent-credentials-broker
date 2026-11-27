## RENAMED Requirements

- FROM: `### Requirement: gh-agent public accepts six fixed forms`
- TO: `### Requirement: gh-agent public accepts fixed forms`

## MODIFIED Requirements

### Requirement: gh-agent public accepts fixed forms
`gh-agent public` SHALL accept only `issue view NUMBER`, `pr view NUMBER`, `issue list`, `pr list`, `pr diff NUMBER`, `pr checks NUMBER`, and `search issues QUERY`, each followed by `--repo OWNER/REPO`. The two `view` forms SHALL also accept `--comments`, and `pr checks` SHALL also accept `--watch`. Each flag SHALL appear at most once, in either order. Any other argument list SHALL exit with code 64 and print the usage, before any request.

#### Scenario: An accepted form
- **WHEN** an agent runs `gh-agent public issue view 12 --comments --repo OTHER-OWNER/REPO`
- **THEN** the command reads issue 12 of `OTHER-OWNER/REPO` with its comments

#### Scenario: A flag outside the forms
- **WHEN** an agent runs `gh-agent public pr view 7 --repo OTHER-OWNER/REPO --json title`, `gh-agent public pr list -R OTHER-OWNER/REPO`, `gh-agent public issue list --repo OTHER-OWNER/REPO --repo EXAMPLE-ORG/REPO`, or `gh-agent public pr view 7 --repo OTHER-OWNER/REPO --watch`
- **THEN** the command exits with code 64, and standard error shows the usage
- **AND** no request is sent

#### Scenario: A write form
- **WHEN** an agent runs `gh-agent public issue comment 12 --repo OTHER-OWNER/REPO --body 'Text'`
- **THEN** the command exits with code 64, and no request is sent

#### Scenario: A missing repository
- **WHEN** an agent runs `gh-agent public pr list` in a checkout whose `origin` is `OTHER-OWNER/REPO`
- **THEN** the command exits with code 64, and no request is sent

### Requirement: Each form sends a fixed, small number of requests
`gh-agent public` SHALL send only GET requests to the GitHub REST API: one per command, plus up to two for `--comments`. `pr checks` SHALL send four per round: the pull request, then its head commit's check runs, commit statuses, and Actions runs. The command SHALL follow no redirect and SHALL never retry a request, with or without a credential.

#### Scenario: Comments on a long issue
- **WHEN** issue 12 of `OTHER-OWNER/REPO` has 250 comments and an agent runs `gh-agent public issue view 12 --repo OTHER-OWNER/REPO --comments`
- **THEN** the command sends three requests: the issue and two pages of comments

#### Scenario: A renamed repository
- **WHEN** GitHub answers a request with a redirect
- **THEN** the command sends no further request and exits with code 69

#### Scenario: One checks snapshot
- **WHEN** an agent runs `gh-agent public pr checks 7 --repo OTHER-OWNER/REPO`
- **THEN** the command sends four requests, and the last three name the head commit SHA from the first

## ADDED Requirements

### Requirement: PR checks reports the head commit's CI
`pr checks` SHALL print one JSON object with the pull request's `number`, `state`, `url`, `headSha`, a `conclusion`, and three listings: `checkRuns`, `statuses`, and `actionsRuns`. Each listing SHALL have GitHub's `totalCount` and up to 100 `items`. A check run SHALL have `name`, `status`, `conclusion`, and `url`; a status `context`, `state`, and `url`; an Actions run `id`, `name`, `event`, `status`, `conclusion`, `url`, and `jobsUrl`.

#### Scenario: Runs that wait for approval
- **WHEN** the head commit of pull request 7 has 2 successful check runs, no commit status, and 6 Actions runs of which 5 have conclusion `action_required`, and an agent runs `gh-agent public pr checks 7 --repo OTHER-OWNER/REPO`
- **THEN** standard output is one JSON object whose `statuses` has `totalCount` 0, whose `actionsRuns` lists all 6 runs with their links, and whose `conclusion` is `action_required`
- **AND** the command exits with code 0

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
