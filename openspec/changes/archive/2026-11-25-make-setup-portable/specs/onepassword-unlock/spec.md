# Spec Delta

## Purpose

Defines the 1Password unlock route, which loads one GitHub token through a 1Password service account, and where that route takes its settings from.

## ADDED Requirements

### Requirement: The 1Password route takes its settings from config.json
`agent-credentials-broker unlock-mac` and `unlock-card` SHALL read the 1Password account from `account`, the service-account token reference from `bootstrap`, the GitHub token reference from `own`, and the expected GitHub login from `githubIdentity.login`. Each reference SHALL have the form `op://VAULT/ITEM/FIELD` and MAY name any vault. The unlock SHALL fail when a setting is absent or malformed.

#### Scenario: The identity check uses the configured login
- **WHEN** `githubIdentity.login` is `YOUR_LOGIN`, a user unlocks with `agent-credentials-broker unlock-mac`, and then runs `agent-credentials-broker identity`
- **THEN** the command prints `"login":"YOUR_LOGIN"` after GitHub confirms that the token belongs to `YOUR_LOGIN`

#### Scenario: The token belongs to another account
- **WHEN** `githubIdentity.login` is `YOUR_LOGIN` and the token that `own` names belongs to `OTHER_LOGIN`
- **THEN** `agent-credentials-broker identity` exits with code 69

#### Scenario: No login is configured
- **WHEN** `config.json` has no `githubIdentity.login` and a user runs `agent-credentials-broker unlock-mac`
- **THEN** the command exits with code 69
- **AND** `agent-credentials-broker status` prints `"state":"locked"`
