# Spec Delta

## MODIFIED Requirements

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

### Requirement: PR checks reports the head commit's CI
`pr checks` SHALL print one JSON object with the pull request's `number`, `state`, `url`, `headSha`, a `conclusion`, and three listings: `checkRuns`, `statuses`, and `actionsRuns`. Each listing SHALL have GitHub's `totalCount` and up to 100 `items`. A check run SHALL have `id`, `name`, `status`, `conclusion`, and `url`; a status `context`, `state`, and `url`; an Actions run `id`, `name`, `event`, `status`, `conclusion`, `url`, and `jobsUrl`.

#### Scenario: Runs that wait for approval
- **WHEN** the head commit of pull request 7 has 2 successful check runs, no commit status, and 6 Actions runs of which 5 have conclusion `action_required`, and an agent runs `gh-agent public pr checks 7 --repo OTHER-OWNER/REPO`
- **THEN** standard output is one JSON object whose `statuses` has `totalCount` 0, whose `actionsRuns` lists all 6 runs with their links, and whose `conclusion` is `action_required`
- **AND** the command exits with code 0

#### Scenario: A check run's identifier
- **WHEN** the head commit has check run 4242 and an agent runs `gh-agent public pr checks 7 --repo OTHER-OWNER/REPO`
- **THEN** that item of `checkRuns` has `id` 4242

## ADDED Requirements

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
