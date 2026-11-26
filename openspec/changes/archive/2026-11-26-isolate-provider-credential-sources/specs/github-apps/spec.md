# GitHub Apps delta

## ADDED Requirements

### Requirement: Explicit App Git authentication excludes inherited credentials
For a granted HTTPS repository, with or without `.git`, `github-app run NAME SET -- git` SHALL authenticate with the selected App installation token or stop. Inherited Git authorization headers and netrc credentials SHALL NOT authenticate the request.

#### Scenario: The checkout configures authorization for the exact repository
- **WHEN** an App command accesses a granted repository with a matching inherited `http.<url>.extraHeader`
- **THEN** the server receives only the App credential

#### Scenario: The user's netrc also grants access
- **WHEN** the same repository has a matching machine or default netrc entry
- **THEN** the server receives only the App credential

#### Scenario: Git cannot isolate netrc authentication
- **WHEN** the Git on `PATH` does not support proactive authentication
- **THEN** the command exits 64 with `GitHub App Git commands require Git with http.proactiveAuth support.`
- **AND** no token is requested and the requested Git subcommand does not run
