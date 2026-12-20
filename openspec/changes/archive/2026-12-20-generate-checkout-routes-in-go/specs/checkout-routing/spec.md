# Spec Delta

## ADDED Requirements

### Requirement: Shell routing works without a separate JavaScript runtime
An agent shell hosted by OpenCode under Electron, Bun, or Node SHALL build and refresh checkout routes without starting another JavaScript runtime. A failure to run the route builder SHALL stop shell creation before the command executes.

#### Scenario: First shell in a granted checkout
- **WHEN** the checkout has no saved route, Git is supported, no standalone Node is available, and the agent runs `pwd`
- **THEN** the command runs with the granted checkout's broker Git include and shell guard active

#### Scenario: Installation changes during a session
- **WHEN** the installed broker changes while the plugin stays loaded and the configuration is valid
- **THEN** the next shell uses the new broker's route without a host restart

#### Scenario: The installed route builder cannot start
- **WHEN** a shell needs to build a route and the broker executable is missing
- **THEN** the hook reports `agent-credentials-broker: could not build the checkout route.` and the command does not run

#### Scenario: A saved refusal loses a required include
- **WHEN** a refused checkout loses a required Git include and invalid configuration prevents a rebuild
- **THEN** the hook stops the command with `agent-credentials-broker: could not build the checkout route.` until the route can be restored

## MODIFIED Requirements

### Requirement: A checkout can be excluded
The installed `agent-credentials-broker checkout-route exclude CHECKOUT` SHALL stop routing for that checkout and its linked worktrees in every later agent shell, and `include CHECKOUT` SHALL reverse it. Both SHALL exit with code 0 when `CHECKOUT` is a Git checkout and with a non-zero code otherwise. An exclusion SHALL survive changes to `config.json` and to the checkout's remotes.

#### Scenario: Exclude a granted checkout
- **WHEN** a checkout's `origin` is granted and the owner runs the installed `exclude CHECKOUT`
- **THEN** a new OpenCode shell there uses the checkout's own configuration

#### Scenario: Include it again
- **WHEN** the owner excluded a granted checkout and then runs the installed `include CHECKOUT`
- **THEN** a new OpenCode shell there is routed again

#### Scenario: A path that is not a checkout
- **WHEN** the owner runs the installed `exclude /tmp/EXAMPLE` and that directory is not inside a Git checkout
- **THEN** the command exits with a non-zero code

### Requirement: show reports a checkout's route
The installed `agent-credentials-broker checkout-route show CHECKOUT` SHALL report the existing `routed`, `excluded`, `refused`, and `not routed` outcomes without contacting a provider, changing any route, or printing credentials. For a routed checkout it SHALL identify granted remotes and their signers, and separately identify ungranted GitHub fetch targets and their authorizing route or reason for refusal.

#### Scenario: A routed checkout
- **WHEN** the checkout's `origin` is granted by `bitbucketGit` and the owner runs `show CHECKOUT`
- **THEN** the output names `origin`, its HTTPS repository URL, and the route's signer

#### Scenario: A checkout with no granted remote
- **WHEN** no remote is granted and the owner runs `show CHECKOUT`
- **THEN** the output says `not routed` and that no remote is granted
