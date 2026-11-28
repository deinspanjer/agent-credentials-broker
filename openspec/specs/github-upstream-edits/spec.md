# github-upstream-edits Specification

## Purpose
Lets agents update the description of an issue or pull request they authored in an allowed public upstream repository.

## Requirements

### Requirement: Replace the body inline
`gh-agent upstream issue edit NUMBER --repo OWNER/REPO --body TEXT` and `gh-agent upstream pr edit NUMBER --repo OWNER/REPO --body TEXT` SHALL replace the full body with `TEXT` and leave other fields unchanged. `NUMBER` SHALL be a positive integer and `TEXT` SHALL be non-empty. The command SHALL accept only the two shown flags.

#### Scenario: Edit an upstream issue
- **WHEN** the configured login authored issue 12 and the caller uses `issue edit 12` on its allowed public repository
- **THEN** the command replaces the body and prints the issue URL on success

#### Scenario: Edit an upstream pull request
- **WHEN** the configured login authored pull request 7 and the caller uses `pr edit 7` on its allowed public repository
- **THEN** the command replaces the body and prints the pull request URL on success

#### Scenario: Edit with a body file
- **WHEN** the caller passes `--body-file` instead of `--body`
- **THEN** the command exits `77` without a write

### Requirement: Use the configured upstream credential
The broker SHALL use only the configured `githubUpstream` credential for an edit. Before writing, it SHALL require a classic token that meets the upstream write scope policy, an authenticated actor matching `githubIdentity.login`, and a verified public repository of another owner allowed by `githubUpstream.repositories`.

#### Scenario: The upstream lease is locked
- **WHEN** the upstream isle is locked and the daily token is available
- **THEN** the command exits `75` without a provider call

#### Scenario: The upstream repository is disallowed
- **WHEN** the repository belongs to the configured login or is outside the configured filter
- **THEN** the command exits `77` without a provider call

### Requirement: Verify the target and its author before an edit
The broker SHALL write only after GitHub confirms the item number, repository, type, and author. The author SHALL match `githubIdentity.login`, and the type SHALL match `issue` or `pr` in the command.

#### Scenario: Another account authored the target
- **WHEN** GitHub reports a different author
- **THEN** the command exits `69` without a write

#### Scenario: The number belongs to the wrong type of item
- **WHEN** the caller uses `pr edit` with an issue number or `issue edit` with a pull request number
- **THEN** the command exits `69` without a write

### Requirement: Send and confirm one body edit
The broker SHALL send one PATCH with the inline body, follow no redirects, and never retry. It SHALL exit `0` and print the item URL only when GitHub responds with HTTP `200`, the intended number and `html_url`, the expected author, and the exact replacement body.

#### Scenario: GitHub returns a different body
- **WHEN** GitHub returns HTTP `200` but the response body field differs from the text sent
- **THEN** the command fails without printing a URL and tells the caller to check the target before retrying

#### Scenario: GitHub redirects the edit
- **WHEN** GitHub responds to the PATCH with a redirect
- **THEN** the broker follows no redirect, sends no second PATCH, and tells the caller to check the target before retrying
