# github-upstream-pull-requests Specification

## Purpose
Lets an agent manage the life of its own pull request in another owner's public repository: open it as a draft, move it between draft and ready, and answer review comments, through `gh-agent upstream`.

## Requirements

### Requirement: A pull request can be created as a draft
`gh-agent upstream pr create` SHALL accept `--draft`, a flag without a value, at most once. With it, the broker SHALL ask GitHub to open the pull request as a draft and SHALL print the URL only when the response also reports the pull request as a draft.

#### Scenario: A draft pull request
- **WHEN** an agent runs `gh-agent upstream pr create --repo OTHER_OWNER/REPO --title 'Title' --body 'Body' --base main --head LOGIN:BRANCH --draft`
- **THEN** GitHub receives one create request that asks for a draft
- **AND** the command prints the pull request URL and exits with code 0

#### Scenario: Draft on an issue
- **WHEN** an agent runs `gh-agent upstream issue create --repo OTHER_OWNER/REPO --title 'Title' --body 'Body' --draft`
- **THEN** the command exits with code 77 and sends no request

#### Scenario: GitHub opens a ready pull request
- **WHEN** GitHub accepts the create request with `--draft` and reports the pull request as not a draft
- **THEN** the command exits with code 69 and says to check the target before retrying

### Requirement: An own pull request can move between draft and ready
`gh-agent upstream pr draft NUMBER --repo OWNER/REPO` and `gh-agent upstream pr ready NUMBER --repo OWNER/REPO` SHALL convert an open pull request that the route's `login` authored to a draft or mark it ready for review. They SHALL accept no flag other than `--repo` and `--route NAME`.

#### Scenario: Convert to a draft
- **WHEN** pull request 7 of `OTHER_OWNER/REPO` is open, ready, and authored by the route's `login`, and an agent runs `gh-agent upstream pr draft 7 --repo OTHER_OWNER/REPO`
- **THEN** GitHub receives one conversion request
- **AND** the command prints `https://github.com/OTHER_OWNER/REPO/pull/7` and exits with code 0

#### Scenario: Mark ready
- **WHEN** pull request 7 is an open draft authored by the route's `login` and an agent runs `gh-agent upstream pr ready 7 --repo OTHER_OWNER/REPO`
- **THEN** GitHub receives one request that marks it ready, and the command prints the pull request URL

#### Scenario: Already in the asked state
- **WHEN** pull request 7 is already a draft and an agent runs `gh-agent upstream pr draft 7 --repo OTHER_OWNER/REPO`
- **THEN** the command sends no write, prints the pull request URL, and exits with code 0

### Requirement: Draft state changes only on a verified open pull request
Before a draft or ready conversion, the broker SHALL read the pull request with the route's `upstreamCredential` and SHALL write only when GitHub confirms the number, the repository, an author that matches the route's `login`, and the state `open`.

#### Scenario: Another author
- **WHEN** another account authored pull request 7 and an agent runs `gh-agent upstream pr draft 7 --repo OTHER_OWNER/REPO`
- **THEN** the command exits with code 69 and sends no write

#### Scenario: A closed pull request
- **WHEN** pull request 7 is closed and an agent runs `gh-agent upstream pr ready 7 --repo OTHER_OWNER/REPO`
- **THEN** the command exits with code 69 and sends no write

### Requirement: A draft state change is sent and confirmed once
The broker SHALL send one conversion request, follow no redirect, and never retry. It SHALL print the URL only when GitHub's response names the same repository and number, the route's `login` as the author, and the asked draft state, and reports no error. Otherwise it SHALL exit with code 69 and say to check the target before retrying.

#### Scenario: GitHub reports an error
- **WHEN** GitHub answers the conversion request with HTTP 200 and an error list
- **THEN** the command exits with code 69, sends no second request, and says to check the target before retrying
- **AND** the error text from GitHub does not appear in the output

#### Scenario: The state did not change
- **WHEN** GitHub's response to `pr draft` reports the pull request as not a draft
- **THEN** the command exits with code 69 and says to check the target before retrying

### Requirement: A review comment can be answered
`gh-agent upstream pr reply NUMBER --comment-id ID --repo OWNER/REPO --body TEXT` SHALL post `TEXT` as one reply in the review comment thread of `ID` on pull request `NUMBER`. `NUMBER` and `ID` SHALL be positive whole numbers, `TEXT` SHALL be non-empty and inline, and the command SHALL accept no other flag than `--route NAME`.

#### Scenario: A reply to a review comment
- **WHEN** review comment 99 belongs to pull request 7 of `OTHER_OWNER/REPO` and an agent runs `gh-agent upstream pr reply 7 --comment-id 99 --repo OTHER_OWNER/REPO --body 'Fixed in the next push.'`
- **THEN** GitHub receives one reply request
- **AND** the command prints a URL of the form `https://github.com/OTHER_OWNER/REPO/pull/7#discussion_rID` and exits with code 0

#### Scenario: A body from a file
- **WHEN** an agent runs `gh-agent upstream pr reply 7 --comment-id 99 --repo OTHER_OWNER/REPO --body-file reply.md`
- **THEN** the command exits with code 77 and sends no request

#### Scenario: The response names another author
- **WHEN** GitHub accepts the reply and the response names an author other than the route's `login`
- **THEN** the command exits with code 69 and says to check the target before retrying
