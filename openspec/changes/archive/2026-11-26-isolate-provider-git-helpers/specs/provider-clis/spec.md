# Provider CLIs delta

## MODIFIED Requirements

### Requirement: Routed provider CLI Git children keep the route
Git started normally by routed `gh` or `bkt` SHALL use the checked executable and apply the checkout's broker transport settings. For HTTPS credentials, the broker SHALL be the only helper even outside the routed Git directory. It SHALL select the credential by URL, use the matching App route if one grants the repository, and stop on a denial without consulting another helper. Checkout-local non-transport commands SHALL still work.

#### Scenario: A checkout command starts Git
- **WHEN** a routed provider CLI runs a Git child to fetch a branch
- **THEN** the Git child uses the routed checkout's selected broker credential or stops without falling back

#### Scenario: GitHub CLI checks out a pull request from a routed fork
- **WHEN** `gh` adds its own Git helper and the fork remote has a different broker grant from the API target
- **THEN** Git selects the fork remote's broker credential, not the API target's token

#### Scenario: A clone starts outside the route include
- **WHEN** a routed provider CLI clones a granted HTTPS repository and Git has a system credential helper
- **THEN** only the broker's credential for the clone URL can answer Git

#### Scenario: A fetch selects an ungranted fork
- **WHEN** a routed provider CLI starts a Git fetch of an ungranted HTTPS fork
- **THEN** the broker declines the credential request without invoking a desktop helper
