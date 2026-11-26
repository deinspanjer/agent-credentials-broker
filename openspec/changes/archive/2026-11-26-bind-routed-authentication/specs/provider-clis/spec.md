# Provider CLI delta

## ADDED Requirements

### Requirement: Routed provider CLI Git children keep the route
Git started normally by routed `gh` or `bkt` SHALL use the checked executable and apply the checkout's broker transport settings. Checkout-local non-transport commands SHALL still work.

#### Scenario: A checkout command starts Git
- **WHEN** a routed provider CLI runs a Git child to fetch a branch
- **THEN** the Git child uses the routed checkout's selected broker credential or stops without falling back

#### Scenario: GitHub CLI checks out a pull request from a routed fork
- **WHEN** `gh` adds its own Git helper and the fork remote has a different broker grant from the API target
- **THEN** Git selects the fork remote's broker credential, not the API target's token
