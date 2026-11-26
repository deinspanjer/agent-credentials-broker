## MODIFIED Requirements

### Requirement: gh and bkt leave the owner's own setup unchanged
In a routed agent shell, `gh` and `bkt` SHALL use a configuration directory that belongs to the broker and holds no credential. `gh auth` and `bkt auth` SHALL accept only `status`; every other `auth` subcommand SHALL exit with code 64 before the real CLI starts. No command in a routed shell SHALL change the owner's own `gh` login, `bkt` Keychain login, contexts, or global Git configuration. A command that edits the checkout's own Git configuration SHALL work as the real CLI does.

#### Scenario: gh auth setup-git
- **WHEN** an agent in a routed checkout runs `gh auth setup-git`
- **THEN** the command exits with code 64
- **AND** the owner's global Git configuration is unchanged

#### Scenario: A command that edits the checkout's own configuration
- **WHEN** an agent in a routed checkout runs `gh repo set-default OWNER/REPO`
- **THEN** the command succeeds and the checkout's own Git configuration records that default, as with the real CLI
- **AND** the owner's global Git configuration is unchanged

#### Scenario: A configuration change in a routed shell
- **WHEN** an agent in a routed checkout runs `gh config set editor vim` or `bkt context create EXAMPLE --host bitbucket.org`
- **THEN** a later `gh config get editor` or `bkt context list` in the owner's terminal shows the owner's earlier value

#### Scenario: A status check that shows the token
- **WHEN** an agent in a routed checkout with an unlocked isle runs `gh auth status --show-token`
- **THEN** the real CLI runs with the selected route's token

### Requirement: Routed provider CLI Git children keep the route
Git started normally by routed `gh` or `bkt` SHALL apply the broker transport settings of the checkout that the CLI resolved. Git that `gh` starts to fetch, pull, push, or clone SHALL authenticate through the helper that `gh` adds, with the token selected for the `gh` command. For Git started by `bkt`, the broker SHALL be the only HTTPS helper, even outside the routed Git directory, and SHALL stop on a denial without consulting another helper. Neither CLI's Git children SHALL reach a system or desktop credential helper. Checkout-local non-transport commands SHALL still work.

#### Scenario: A checkout command starts Git
- **WHEN** a routed provider CLI runs a Git child to fetch a branch
- **THEN** the Git child uses the credential selected for that command or stops without falling back

#### Scenario: GitHub CLI checks out a pull request from a routed fork
- **WHEN** an agent runs `gh pr checkout 7` in a routed checkout and the pull request's head is in a fork
- **THEN** Git fetches the fork with the token selected for the `gh` command

#### Scenario: A clone starts outside the route include
- **WHEN** a routed provider CLI clones an HTTPS repository and Git has a system credential helper
- **THEN** the system credential helper is not asked

#### Scenario: A fetch selects an ungranted fork
- **WHEN** routed `bkt` starts a Git fetch of an ungranted HTTPS repository
- **THEN** the broker declines the credential request without invoking a desktop helper

### Requirement: Packaged provider commands can obtain Git credentials
When invoked by their installed command names, `gh` and `bkt` SHALL let their Git children obtain the selected credential: `bkt` children from the broker, and `gh` children from the helper that `gh` adds. The same behavior SHALL hold when the broker executable is inside a signed app bundle.

#### Scenario: A packaged provider command fetches an HTTPS repository
- **WHEN** the packaged `gh` or `bkt` command starts Git to fetch a granted repository
- **THEN** Git obtains the selected credential for the HTTPS repository
- **AND** the provider CLI runs only once

## REMOVED Requirements

### Requirement: Routed gh auth status does not display its token
**Reason**: The token belongs to the `gh` process that the agent runs, and the broker does not hide a token from the agent that uses it. The refusal needed a parser for `gh` short-flag clusters and value-taking flags.
**Migration**: None. `gh auth status` runs with any flags that `gh` accepts.
