# Spec Delta

## MODIFIED Requirements

### Requirement: A repository selects one identity
Each repository SHALL be granted by at most one GitHub identity in `gitCredentialRepositories`, counting `githubIdentity`, every entry of `githubIdentities`, and wildcard entries. The same SHALL hold for `gitRepositories`. A repository in `githubApps.NAME.repositories` SHALL be granted by no other App route and by no exact entry of an identity; only a named identity's `OWNER/*` SHALL overlap it, and the App route then selects that repository. The `githubIdentity` lists SHALL accept no wildcard. The broker SHALL reject a `config.json` that breaks a rule of this requirement.

#### Scenario: Two identities grant one repository
- **WHEN** `githubIdentity.gitCredentialRepositories` and `githubIdentities.work.gitCredentialRepositories` both list `EXAMPLE-ORG/REPO`
- **THEN** the broker rejects `config.json` and offers no unlock method

#### Scenario: A wildcard overlaps an exact entry
- **WHEN** `githubIdentities.work.gitCredentialRepositories` lists `EXAMPLE-ORG/*` and `githubIdentities.other.gitCredentialRepositories` lists `EXAMPLE-ORG/REPO`
- **THEN** the broker rejects `config.json` and offers no unlock method

#### Scenario: A wildcard in githubIdentity
- **WHEN** `githubIdentity.gitCredentialRepositories` lists `YOUR_LOGIN/*`
- **THEN** the broker rejects `config.json` and offers no unlock method

#### Scenario: An App repository under a work wildcard
- **WHEN** `githubIdentities.work.gitCredentialRepositories` lists `EXAMPLE-ORG/*` and `githubApps.bot.repositories` lists `EXAMPLE-ORG/REPO`
- **THEN** the broker accepts `config.json`
- **AND** Git through the broker's helper receives the App's token for `EXAMPLE-ORG/REPO` and the work token for `EXAMPLE-ORG/OTHER`

#### Scenario: An App repository that an exact entry also grants
- **WHEN** `githubIdentities.work.gitCredentialRepositories` lists `EXAMPLE-ORG/REPO` and `githubApps.bot.repositories` lists `EXAMPLE-ORG/REPO`
- **THEN** the broker rejects `config.json` and offers no unlock method

#### Scenario: Two App routes grant one repository
- **WHEN** `githubApps.bot` and `githubApps.other` both list `EXAMPLE-ORG/REPO`
- **THEN** the broker rejects `config.json` and offers no unlock method
