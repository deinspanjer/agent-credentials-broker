## ADDED Requirements

### Requirement: The personal identity grants only its own repositories
Each `githubIdentity.gitRepositories` or `githubIdentity.gitCredentialRepositories` entry SHALL be an exact `OWNER/REPO` with `OWNER` equal to `githubIdentity.login` in any letter case. The broker SHALL reject a configuration that breaks this rule.

#### Scenario: A grant for a different login
- **WHEN** either list contains `OTHER_OWNER/REPO`, where `OTHER_OWNER` is not `githubIdentity.login`
- **THEN** validation reports the personal grant rule and the broker offers no unlock method
