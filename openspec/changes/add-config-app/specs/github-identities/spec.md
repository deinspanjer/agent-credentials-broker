## ADDED Requirements

### Requirement: The identity check reports the token's expiry
When GitHub's reply to the identity check carries the `github-authentication-token-expiration` header, `identity` SHALL print the expiry as `tokenExpires` in UTC beside `login`. Without the header, it SHALL print no `tokenExpires`. The value SHALL come only from that header.

#### Scenario: A token with an expiry
- **WHEN** GitHub answers the identity check for `LOGIN` with `github-authentication-token-expiration` set to a date
- **THEN** `identity` prints `"login":"LOGIN"` and `tokenExpires` with that date in UTC

#### Scenario: A token without an expiry
- **WHEN** GitHub's answer has no `github-authentication-token-expiration` header
- **THEN** `identity` prints `login` and no `tokenExpires`
