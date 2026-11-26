# Spec Delta

## Purpose

Defines how an operation that needs a locked isle asks the owner to unlock it, how the owner sees and answers that request, and when requests stop.

## ADDED Requirements

### Requirement: A locked operation can wait for an unlock
An operation whose credential's isle is locked SHALL be able to leave an unlock request and wait a bounded time. When the isle is unlocked within that time, the operation SHALL run once with the credential that its route names. When the time ends first, the operation SHALL exit with code 75 and SHALL NOT use another credential.

#### Scenario: The owner unlocks in time
- **WHEN** an agent runs `git fetch` in a routed checkout whose isle is locked, and the owner unlocks that isle within the wait
- **THEN** the fetch completes through the broker's credential helper

#### Scenario: Nobody answers
- **WHEN** an agent runs `git fetch` in a routed checkout whose isle is locked, and the isle stays locked for the whole wait
- **THEN** the fetch fails and the message names the isle
- **AND** no other credential is used

### Requirement: Work Status shows a pending unlock request
While a request waits, Work Status SHALL show the isle and the operation that asked, with that isle's unlock methods. Unlocking the isle through any of its methods SHALL answer the request.

#### Scenario: A request is pending
- **WHEN** an operation waits for the isle `TYPE/NAME`
- **THEN** Work Status shows that `TYPE/NAME` was requested and offers its unlock methods

### Requirement: Unlock requests are bounded
At most one unlock request SHALL wait at a time. After the owner declines a request, later operations SHALL exit with code 75 without waiting until the next unlock.

#### Scenario: The owner declines
- **WHEN** the owner declines a pending request and an agent then runs another operation that needs the same isle
- **THEN** that operation exits with code 75 at once
