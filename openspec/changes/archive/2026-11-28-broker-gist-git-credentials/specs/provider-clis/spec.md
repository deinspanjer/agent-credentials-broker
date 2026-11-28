# Provider CLI delta

## MODIFIED Requirements

### Requirement: gh and bkt leave the owner's own setup unchanged
In a routed agent shell, `gh` and `bkt` SHALL use a configuration directory that belongs to the broker and holds no credential. Under `auth`, only `status` SHALL reach the real CLI. The wrapped `gh` SHALL handle the exact `auth git-credential get`, `auth git-credential store`, and `auth git-credential erase` forms through the broker's Git helper protocol. Other `auth` forms SHALL exit with code 64 before the real CLI starts. No command in a routed shell SHALL change the owner's own `gh` login, `bkt` Keychain login, contexts, or global Git configuration. A command that edits the checkout's own Git configuration SHALL work as the real CLI does.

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

## ADDED Requirements

### Requirement: The wrapped gh serves Git credential requests by target
The wrapped `gh auth git-credential` SHALL use the same protocol, grants, lease checks, and exit codes as the broker's Git helper, rather than the provider CLI rules. It SHALL ignore the working directory and the CLI's repository selection. Its `get` action SHALL return `quit=true`, no token, and the Git helper diagnostic on denial, lock, or an unavailable daemon. It SHALL NOT start the real `gh` or persist credentials.

#### Scenario: Git calls gh from an unrouted gist clone
- **WHEN** a routed agent shell runs `git -C CLONE -c credential.helper= -c 'credential.helper=!gh auth git-credential' push` and the unlocked identity grants HTTPS Git access to `gist.github.com`
- **THEN** Git receives that identity's credential through the broker's helper

#### Scenario: GitHub does not supply a granted repository path
- **WHEN** Git calls the wrapped `gh auth git-credential get` for `github.com` without a path or with an ungranted `OWNER/REPO` path
- **THEN** the helper returns `quit=true` without a credential, even when the current checkout or inherited `GH_REPO` identifies a granted repository

#### Scenario: Git approves or rejects a gist credential
- **WHEN** Git calls the wrapped `gh auth git-credential store` or `erase` for a gist
- **THEN** the helper exits with code 0 without persisting the credential or changing the lease
