# Checkout routing delta

## MODIFIED Requirements

### Requirement: A routed shell can authenticate a temporary gist clone without netrc
A shell routed to the identity that grants gist Git access SHALL make HTTPS Git ask for credentials before connecting to `gist.github.com`, even when `git -C` selects an unrouted clone. When `githubUpstream` grants gist Git access, the setting SHALL apply to shells routed to `githubIdentity`. The setting SHALL apply only to the gist host and SHALL NOT select a helper or edit Git configuration on disk.

#### Scenario: The temporary clone selects the broker helper
- **WHEN** a shell routed to the gist identity pushes from an unrouted gist clone with `credential.helper` reset to `!gh auth git-credential`
- **THEN** Git asks the broker helper before connecting and does not send a netrc credential

#### Scenario: The upstream route has the gist grant
- **WHEN** `githubUpstream.gistGitCredential` is `true` and a shell routed to the personal identity pushes from a temporary HTTPS gist clone with the broker helper selected
- **THEN** Git asks the broker helper before connecting and does not send a netrc credential

#### Scenario: No identity opts in
- **WHEN** an agent shell starts in a routed checkout and no route has `gistGitCredential` set to `true`
- **THEN** the shell does not change how Git authenticates to `gist.github.com`
