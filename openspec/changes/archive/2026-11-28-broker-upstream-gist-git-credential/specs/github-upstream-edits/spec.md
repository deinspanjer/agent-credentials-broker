# GitHub upstream edits delta

## MODIFIED Requirements

### Requirement: Use the configured upstream credential
The broker SHALL use only the configured `githubUpstream` credential for an edit. Before writing, it SHALL require a classic token that meets the upstream write scope policy, an authenticated actor matching `githubIdentity.login`, and a verified public repository of another owner allowed by `githubUpstream.repositories`.

#### Scenario: The upstream lease is locked
- **WHEN** the upstream isle is locked and the daily token is available
- **THEN** the command exits `75` without a provider call

#### Scenario: The upstream repository is disallowed
- **WHEN** the repository belongs to the configured login or is outside the configured filter
- **THEN** the command exits `77` without a provider call
