# Checkout routing delta

## ADDED Requirements

### Requirement: A routed shell can authenticate a temporary gist clone without netrc
A shell routed to the identity that grants gist Git access SHALL make HTTPS Git ask for credentials before connecting to `gist.github.com`, even when `git -C` selects an unrouted clone. The setting SHALL apply only to that host and SHALL NOT select a helper or edit Git configuration on disk.

#### Scenario: The temporary clone selects the broker helper
- **WHEN** a shell routed to the gist identity pushes from an unrouted gist clone with `credential.helper` reset to `!gh auth git-credential`
- **THEN** Git asks the broker helper before connecting and does not send a netrc credential

#### Scenario: No identity opts in
- **WHEN** an agent shell starts in a routed checkout and no identity has `gistGitCredential` set to `true`
- **THEN** the shell does not change how Git authenticates to `gist.github.com`
