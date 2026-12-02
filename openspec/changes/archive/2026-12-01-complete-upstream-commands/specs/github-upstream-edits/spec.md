# Spec Delta

## RENAMED Requirements

- FROM: `### Requirement: Replace the body inline`
- TO: `### Requirement: Replace the title or body inline`

- FROM: `### Requirement: Send and confirm one body edit`
- TO: `### Requirement: Send and confirm one edit`

## MODIFIED Requirements

### Requirement: Replace the title or body inline
`gh-agent upstream issue edit NUMBER --repo OWNER/REPO` and `gh-agent upstream pr edit NUMBER --repo OWNER/REPO` SHALL take `--title TEXT`, `--body TEXT`, or both, SHALL replace each named field in full, and SHALL leave other fields unchanged. `NUMBER` SHALL be a positive integer, a body SHALL be non-empty, and a title SHALL not be blank. The command SHALL accept only these flags and `--route NAME`.

#### Scenario: Edit an upstream issue
- **WHEN** the selected route's `login` authored issue 12 and the caller uses `issue edit 12 --body TEXT` on its allowed public repository
- **THEN** the command replaces the body and prints the issue URL on success

#### Scenario: Edit an upstream pull request
- **WHEN** the selected route's `login` authored pull request 7 and the caller uses `pr edit 7 --body TEXT` on its allowed public repository
- **THEN** the command replaces the body and prints the pull request URL on success

#### Scenario: Edit only the title
- **WHEN** the selected route's `login` authored pull request 7 and the caller uses `pr edit 7 --repo OTHER_OWNER/REPO --title 'New title'`
- **THEN** GitHub receives one edit that names only the title, and the command prints the pull request URL

#### Scenario: Edit without a field
- **WHEN** the caller uses `issue edit 12 --repo OTHER_OWNER/REPO` without `--title` or `--body`
- **THEN** the command exits `77` without a request

#### Scenario: Edit with a body file
- **WHEN** the caller passes `--body-file` instead of `--body`
- **THEN** the command exits `77` without a write

### Requirement: Use the configured upstream credential
The broker SHALL use only the selected route's `upstreamCredential` for an edit, a state change, or a comment change. Before writing, it SHALL require a classic token that meets the upstream write scope policy, an authenticated actor matching the route's `login`, and a verified public repository that the route's `gitCredentialRepositories` do not grant and its `upstreamRepositories` allow.

#### Scenario: The upstream lease is locked
- **WHEN** the isle of the route's `upstreamCredential` is locked and the route's daily token is available
- **THEN** the command exits `75` without a provider call

#### Scenario: The upstream repository is disallowed
- **WHEN** the route's `gitCredentialRepositories` grant the repository, or the route's `upstreamRepositories` do not list it
- **THEN** the command exits `77` without a provider call

### Requirement: Verify the target and its author before an edit
The broker SHALL edit, close, or reopen an issue or pull request only after GitHub confirms the item number, repository, type, and author. The author SHALL match the selected route's `login`, and the type SHALL match `issue` or `pr` in the command.

#### Scenario: Another account authored the target
- **WHEN** GitHub reports a different author
- **THEN** the command exits `69` without a write

#### Scenario: The number belongs to the wrong type of item
- **WHEN** the caller uses `pr edit` with an issue number or `issue close` with a pull request number
- **THEN** the command exits `69` without a write

### Requirement: Send and confirm one edit
The broker SHALL send one PATCH with the inline fields, follow no redirects, and never retry. It SHALL exit `0` and print the item URL only when GitHub responds with HTTP `200`, the intended number and `html_url`, the expected author, and each field exactly as sent.

#### Scenario: GitHub returns a different body
- **WHEN** GitHub returns HTTP `200` but the response body field differs from the text sent
- **THEN** the command fails without printing a URL and tells the caller to check the target before retrying

#### Scenario: GitHub returns a different state
- **WHEN** the caller uses `issue close 12` and GitHub returns HTTP `200` with the state `open`
- **THEN** the command fails without printing a URL and tells the caller to check the target before retrying

#### Scenario: GitHub redirects the edit
- **WHEN** GitHub responds to the PATCH with a redirect
- **THEN** the broker follows no redirect, sends no second PATCH, and tells the caller to check the target before retrying

## ADDED Requirements

### Requirement: Close and reopen an own issue or pull request
`gh-agent upstream issue close NUMBER`, `issue reopen NUMBER`, `pr close NUMBER`, and `pr reopen NUMBER`, each with `--repo OWNER/REPO`, SHALL set the state of an item that the route's `login` authored to `closed` or `open`. They SHALL accept no flag other than `--repo` and `--route NAME`.

#### Scenario: Close an own pull request
- **WHEN** the route's `login` authored open pull request 7 of `OTHER_OWNER/REPO` and an agent runs `gh-agent upstream pr close 7 --repo OTHER_OWNER/REPO`
- **THEN** GitHub receives one PATCH that sets the state to `closed`
- **AND** the command prints `https://github.com/OTHER_OWNER/REPO/pull/7` and exits with code 0

#### Scenario: A comment with the close
- **WHEN** an agent runs `gh-agent upstream issue close 12 --repo OTHER_OWNER/REPO --comment 'Text'`
- **THEN** the command exits with code 77 and sends no request

### Requirement: Edit or delete an own conversation comment
`gh-agent upstream comment edit ID --repo OWNER/REPO --body TEXT` SHALL replace the body of conversation comment `ID`, and `gh-agent upstream comment delete ID --repo OWNER/REPO` SHALL delete it. `ID` SHALL be a positive whole number, `TEXT` non-empty and inline, and the commands SHALL accept no other flag than `--route NAME`.

#### Scenario: Edit an own comment
- **WHEN** the route's `login` wrote comment 555 on issue 12 of `OTHER_OWNER/REPO` and an agent runs `gh-agent upstream comment edit 555 --repo OTHER_OWNER/REPO --body 'Corrected text'`
- **THEN** GitHub receives one PATCH with only the body
- **AND** the command prints `https://github.com/OTHER_OWNER/REPO/issues/12#issuecomment-555` and exits with code 0

#### Scenario: Delete an own comment
- **WHEN** the route's `login` wrote comment 555 on pull request 7 and an agent runs `gh-agent upstream comment delete 555 --repo OTHER_OWNER/REPO`
- **THEN** GitHub receives one DELETE and answers HTTP `204`
- **AND** the command prints `https://github.com/OTHER_OWNER/REPO/pull/7` and exits with code 0

### Requirement: Verify a comment and its author before changing it
Before a comment edit or delete, the broker SHALL read the comment with the route's `upstreamCredential` and SHALL write only when GitHub confirms the comment ID, a URL in `OWNER/REPO`, and an author that matches the route's `login`.

#### Scenario: Another account wrote the comment
- **WHEN** GitHub reports another author for comment 555 and an agent runs `gh-agent upstream comment delete 555 --repo OTHER_OWNER/REPO`
- **THEN** the command exits with code 69 and sends no write

#### Scenario: The comment belongs to another repository
- **WHEN** GitHub reports comment 555 with a URL in `EXAMPLE-ORG/REPO` and an agent runs `gh-agent upstream comment edit 555 --repo OTHER_OWNER/REPO --body 'Text'`
- **THEN** the command exits with code 69 and sends no write

### Requirement: A comment change is sent and confirmed once
The broker SHALL send one PATCH or DELETE for a comment, follow no redirect, and never retry. An edit SHALL print the URL only when GitHub answers HTTP `200` with the same ID, URL, author, and exact body. A delete SHALL print the item URL only when GitHub answers HTTP `204`. Otherwise the command SHALL exit `69` and say to check the target before retrying.

#### Scenario: The delete is not confirmed
- **WHEN** GitHub answers the DELETE with HTTP `200`
- **THEN** the command exits `69`, sends no second request, and says to check the target before retrying
