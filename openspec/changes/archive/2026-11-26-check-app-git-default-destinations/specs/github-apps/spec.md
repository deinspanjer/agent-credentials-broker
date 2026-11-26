# GitHub Apps delta

## ADDED Requirements

### Requirement: Direct App Git checks implicit destinations before launch
Direct App Git SHALL check the current fetch default and the fetch and push destination candidates in Git's effective configuration for every branch. It SHALL refuse with exit 64 and a fixed diagnostic if Git resolves one to a password-bearing HTTP URL for a granted repository, without printing the URL.

#### Scenario: Git stores the upstream as a URL
- **WHEN** a branch's upstream destination is a URL that resolves to a granted repository and carries a password
- **THEN** direct App Git refuses before executing the requested subcommand, even when there is no named remote or URL argument

#### Scenario: A different branch names a push destination
- **WHEN** a configured branch other than the current branch names a push destination that resolves to a password-bearing URL for a granted repository
- **THEN** direct App Git refuses before the requested subcommand can switch branches

### Requirement: Direct App Git refuses provider passwords in effective configuration
Direct App Git SHALL refuse with exit 64 if any key or value in Git's effective configuration contains a password-bearing HTTP URL for the App's provider host. The refusal SHALL apply even to ungranted repositories and local subcommands, and SHALL print no URL.

#### Scenario: An unrelated configuration key contains a URL
- **WHEN** a custom or submodule setting contains a password-bearing URL for an ungranted repository on the App's provider host
- **THEN** direct App Git refuses before running the requested subcommand

#### Scenario: The configuration names a different host
- **WHEN** effective configuration contains a password-bearing URL only for a different host
- **THEN** the configuration scan does not refuse the command
