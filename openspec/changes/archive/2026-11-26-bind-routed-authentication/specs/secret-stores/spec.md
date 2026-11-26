# Secret stores delta

## ADDED Requirements

### Requirement: Each lease value is bound to the configuration that loaded it
A value loaded for an isle, locator, and credential purpose SHALL only serve that binding. If the active configuration changes the binding, operations selecting it SHALL stop with code 75 and name the owning isle until it renews. Unchanged bindings SHALL retain their existing lease.

#### Scenario: A different isle renews first
- **WHEN** a credential name is repurposed or its locator changes and another isle renews
- **THEN** operations for the changed credential stop until its isle renews
- **AND** unchanged credentials remain usable
