# Checkout routing delta

## ADDED Requirements

### Requirement: Routed Git does not use netrc credentials
Fetch and push for a routed HTTPS URL SHALL use the broker credential without using credentials from a netrc file, including a default entry. When the helper refuses or cannot supply the credential, Git SHALL not authenticate with another source. Unrelated routes SHALL retain their own Git settings.

#### Scenario: A locked route has another valid credential in netrc
- **WHEN** the home directory has a matching machine or default entry and the isle is locked
- **THEN** Git stops without sending the netrc credential

#### Scenario: An unlocked route has another valid credential in netrc
- **WHEN** the same netrc is present and the isle is unlocked
- **THEN** the server receives only the broker credential
