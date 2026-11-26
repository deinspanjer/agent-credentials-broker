## ADDED Requirements

### Requirement: An upstream token without reported scopes is refused
When GitHub confirms the upstream actor but reports no OAuth scopes, the broker SHALL refuse the credential and say that upstream posts need a classic personal access token. It SHALL send no write and try no other credential.

#### Scenario: GitHub accepts the token for the actor but reports no scopes
- **WHEN** the upstream credential is a fine-grained token and the actor check returns no `X-OAuth-Scopes`
- **THEN** the command exits 69, says to use a classic personal access token, and sends no write
