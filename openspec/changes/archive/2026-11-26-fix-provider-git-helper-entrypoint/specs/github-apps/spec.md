# GitHub Apps delta

## MODIFIED Requirements

### Requirement: Explicit App Git invocations share the same transport guard
For both explicit App Git commands and Git started by the App's `gh` command, the broker SHALL check Git compatibility before requesting the token and use the App's authentication settings. Git children SHALL use only the selected App and permission set for HTTPS credentials, including outside the routed Git directory. Direct App Git SHALL refuse a password-bearing HTTP URL in its arguments or in the effective fetch or push URLs for any granted repository, regardless of subcommand, without printing the URL. An App change SHALL not mint using an older lease value for a different binding.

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
