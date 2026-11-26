# Checkout routing delta

## ADDED Requirements

### Requirement: Routed Git ignores inherited authorization headers
In an agent shell, a fetch or push to a granted remote SHALL use only the broker's credential, or fail if it cannot use that credential. Git SHALL ignore HTTP authorization headers inherited from user or checkout configuration for the routed HTTPS URL. Git configuration for other URLs SHALL remain in effect.

#### Scenario: Inherited headers and a locked isle
- **WHEN** the global Git configuration sets `http.extraHeader`, the checkout sets a matching `http.<url>.extraHeader`, both supply authorization, and the selected isle is locked
- **THEN** Git sends neither header, and an HTTPS server that requires authentication rejects the operation

#### Scenario: The selected isle is unlocked
- **WHEN** the same configuration is present and the selected isle is unlocked
- **THEN** Git can authenticate with the broker's credential and sends no inherited authorization header

#### Scenario: An earlier route cannot be rebuilt
- **WHEN** a new agent shell has a route from an earlier build and current configuration is invalid
- **THEN** shell creation fails with a fixed diagnostic instead of reusing the earlier route or falling back to desktop credentials
