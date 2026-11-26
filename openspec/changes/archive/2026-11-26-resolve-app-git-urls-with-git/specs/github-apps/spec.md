# GitHub Apps delta

## MODIFIED Requirements

### Requirement: Explicit App Git invocations share the same transport guard
For explicit App Git and Git started by the App's `gh`, the broker SHALL check Git compatibility before requesting the token and use the App's authentication settings. Git children SHALL use only the selected App and permission set for HTTPS credentials, also outside the routed Git directory. Direct App Git SHALL check the URLs Git resolves at launch in the context of the requested invocation, regardless of subcommand.

#### Scenario: App gh starts Git
- **WHEN** `github-app run NAME SET -- gh` starts Git to fetch a repository
- **THEN** Git honors the App's URL-scoped helper even if `gh` provided its own helper arguments

#### Scenario: App gh starts Git outside the checkout route
- **WHEN** an explicit App command starts a clone or fetch and the system Git config defines a helper
- **THEN** Git receives the selected App credential for a granted URL, or stops for an ungranted URL without consulting the system helper

#### Scenario: Direct App Git selects several fetch targets
- **WHEN** a fetch or remote update selects several remotes, directly or through a Git remote group, and a granted effective URL contains a password
- **THEN** the command stops without connecting or printing the URL

#### Scenario: Direct App Git runs a local command
- **WHEN** a checkout has a password-bearing effective fetch or push URL for a granted repository
- **THEN** `github-app run NAME SET -- git status` stops before running Git status and does not print the URL

#### Scenario: Git runs in another checkout
- **WHEN** Git's global options or environment select a checkout other than the caller's
- **THEN** the check uses Git's effective checkout and the requested subcommand runs with the original arguments

#### Scenario: Git resolves a legacy remote or a rewritten argument
- **WHEN** Git resolves a configured or legacy remote to a password-bearing HTTP URL for a granted repository, or resolves a URL argument to a password-bearing HTTP URL for any repository
- **THEN** the broker exits 64 with `agent-credentials-broker: cannot isolate Git authentication.` and starts no requested subcommand
- **AND** neither the URL nor the raw probe output appears in the diagnostic

#### Scenario: The launch check cannot complete
- **WHEN** the broker encounters an unknown global option before the subcommand, an offline probe fails, or a probe returns data that the broker cannot interpret
- **THEN** the broker exits 64 with `agent-credentials-broker: cannot isolate Git authentication.` and starts no requested subcommand
