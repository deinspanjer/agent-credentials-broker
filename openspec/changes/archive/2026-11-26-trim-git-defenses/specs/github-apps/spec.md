## ADDED Requirements

### Requirement: Explicit App Git does not use netrc credentials
For a granted HTTPS repository, with or without `.git`, `github-app run NAME SET -- git` SHALL authenticate with the selected App installation token or stop. Netrc credentials SHALL NOT authenticate the request. The broker SHALL check that the Git on `PATH` supports proactive authentication before it requests a token.

#### Scenario: The user's netrc also grants access
- **WHEN** a granted repository has a matching machine or default netrc entry and an agent runs `github-app run bot default -- git fetch origin`
- **THEN** the server receives only the App credential

#### Scenario: Git cannot isolate netrc authentication
- **WHEN** the Git on `PATH` does not support proactive authentication
- **THEN** the command exits 64 with `GitHub App Git commands require Git with http.proactiveAuth support.`
- **AND** no token is requested and the requested Git subcommand does not run

### Requirement: Explicit App commands give Git only the App's credential
Direct App Git SHALL use only the selected App and permission set for HTTPS credentials, also outside the routed Git directory, and SHALL run the requested subcommand once with its original arguments. Git that the App's `gh` starts to fetch, pull, push, or clone SHALL authenticate with the App token that `gh` received. Neither SHALL consult a system or desktop credential helper.

#### Scenario: App gh starts Git
- **WHEN** `github-app run NAME SET -- gh pr checkout 7` starts Git to fetch a repository
- **THEN** Git authenticates with the App token through the helper that `gh` adds

#### Scenario: App Git starts outside the checkout route
- **WHEN** an explicit App command starts a clone or fetch and the system Git config defines a helper
- **THEN** Git receives the selected App credential for a granted URL, or stops for an ungranted URL, without consulting the system helper

#### Scenario: Git runs in another checkout
- **WHEN** Git's global options or environment select a checkout other than the caller's
- **THEN** the requested subcommand runs with the original arguments in Git's effective checkout

#### Scenario: Direct App Git with a global option
- **WHEN** an agent runs `github-app run bot default -- git --no-pager log -1` or `github-app run bot default -- git --version`
- **THEN** Git runs the requested command once

## REMOVED Requirements

### Requirement: Explicit App Git authentication excludes inherited credentials
**Reason**: An `Authorization` header in Git configuration is a CI runner pattern, not part of an ordinary desktop setup, so App Git no longer resets headers. The netrc guarantee moves to "Explicit App Git does not use netrc credentials".
**Migration**: Remove an `http.extraHeader` that supplies authorization for a granted URL from Git configuration.

### Requirement: Explicit App Git invocations share the same transport guard
**Reason**: Its launch checks for password-bearing URLs are removed. The helper and capability guarantees move to "Explicit App commands give Git only the App's credential" and "Explicit App Git does not use netrc credentials".
**Migration**: Remove credentials from Git configuration URLs. Git uses a URL's embedded password as written.

### Requirement: An App command does not display its token through gh auth status
**Reason**: The token belongs to the App command that the agent runs, and the broker does not hide a token from the agent that uses it.
**Migration**: None. `github-app run NAME SET -- gh auth status` runs with any flags that `gh` accepts.

### Requirement: Direct App Git checks implicit destinations before launch
**Reason**: A password in a branch destination needs the user to put it in Git configuration, which an ordinary setup does not do. The App helper is the only helper Git asks for HTTPS credentials.
**Migration**: Remove credentials from Git configuration URLs. Git uses a URL's embedded password as written.

### Requirement: Direct App Git refuses provider passwords in effective configuration
**Reason**: Scanning every configuration key and value guarded against a configuration that an ordinary setup does not have, and refused local commands such as `git status`.
**Migration**: Remove credentials from Git configuration URLs. Git uses a URL's embedded password as written.

### Requirement: Direct App Git checks original arguments and attached option values
**Reason**: A password typed into a command argument is a deliberate choice by the caller. The check started extra Git processes for every App Git command.
**Migration**: None. Git uses a URL argument as written.
