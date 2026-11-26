# Spec Delta

## MODIFIED Requirements

### Requirement: bitbucketGit names one credential
`bitbucketGit` SHALL be an optional object with `credential`, `repositories`, `format`, `email`, `signingCredential`, and `signingKey`. `format` SHALL be absent for an Atlassian API token or `openchamber-basic` for the Base64 form of `email:token`. `email` SHALL be required with `openchamber-basic` and accepted without `format`. A present `email` SHALL be a plain email address. The broker SHALL reject a `config.json` that breaks a rule of this requirement.

#### Scenario: An API token
- **WHEN** `bitbucketGit` has `credential` `work.bitbucket`, an isle maps `work.bitbucket`, and `repositories` is `["WORKSPACE/REPO"]`
- **THEN** the broker accepts `config.json`

#### Scenario: An API token with an email
- **WHEN** `bitbucketGit` has no `format`, `email` `you@example.com`, and a mapped `credential`
- **THEN** the broker accepts `config.json`

#### Scenario: openchamber-basic without an email
- **WHEN** `bitbucketGit.format` is `openchamber-basic` and `bitbucketGit` has no `email`
- **THEN** the broker rejects `config.json` and offers no unlock method

#### Scenario: An email that is not an address
- **WHEN** `bitbucketGit.email` is `Your Name <you@example.com>`
- **THEN** the broker rejects `config.json` and offers no unlock method
