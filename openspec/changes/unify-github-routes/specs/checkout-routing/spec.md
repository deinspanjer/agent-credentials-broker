## MODIFIED Requirements

### Requirement: A checkout has exactly one signer
The broker SHALL resolve the signer of each granted remote from the route that grants it: the route's `signingCredential` with `signingKey` for a `githubIdentities` entry or `bitbucketGit` when `signingCredential` is set, and no signer otherwise. A checkout whose granted remotes resolve to more than one signer, counting no signer as one, SHALL be refused.

#### Scenario: Two work remotes with the same signer
- **WHEN** a checkout has `origin` granted by `bitbucketGit` and `github` granted by `githubIdentities.work`, and both name `signingCredential` `work.signing` and the same `signingKey`
- **THEN** a commit in a new OpenCode shell there is signed with that key

#### Scenario: A personal and a work remote
- **WHEN** a checkout has `origin` granted by `githubIdentities.LOGIN` with `signingCredential` `git.signing` and `work` granted by `bitbucketGit` with `signingCredential` `work.signing`
- **THEN** the checkout is refused

#### Scenario: A signing and a non-signing work remote
- **WHEN** a checkout has `origin` granted by `bitbucketGit` with a `signingCredential` and `github` granted by a `githubIdentities` entry without one
- **THEN** the checkout is refused

### Requirement: A refused checkout stops instead of using other credentials
In an agent shell in a refused checkout, the broker SHALL make fetch and push of every granted remote, and every signed commit, fail with a message that names the remotes that need different signers and the `exclude` command. Git SHALL NOT reach the owner's own credentials or signer for those operations. An excluded checkout SHALL NOT be refused.

#### Scenario: A push in a refused checkout
- **WHEN** a checkout has `origin` granted by `githubIdentities.LOGIN` with one signer and `work` granted by `bitbucketGit` with another, and an agent runs `git push origin` in a new OpenCode shell there
- **THEN** the push fails with a message that names `origin`, `work`, and `exclude`
- **AND** no SSH connection is made, and no credential helper of the owner is asked

#### Scenario: A commit in a refused checkout
- **WHEN** an agent runs `git commit` in a new OpenCode shell in a refused checkout
- **THEN** `git commit` fails with the refusal message, creates no commit, and runs no signer of the owner or of the checkout

#### Scenario: The owner excludes a refused checkout
- **WHEN** the owner runs `exclude CHECKOUT` for a refused checkout
- **THEN** a new OpenCode shell there uses the checkout's own configuration

### Requirement: A routed shell can authenticate a temporary gist clone without netrc
A shell routed to the `githubIdentities` entry that sets `gistGitCredential` SHALL make HTTPS Git ask for credentials before connecting to `gist.github.com`, even when `git -C` selects an unrouted clone. The setting SHALL apply only to the gist host and SHALL NOT select a helper or edit Git configuration on disk.

#### Scenario: The temporary clone selects the broker helper
- **WHEN** `githubIdentities.LOGIN.gistGitCredential` is `"credential"` and a shell routed to `githubIdentities.LOGIN` pushes from an unrouted gist clone with `credential.helper` reset to `!gh auth git-credential`
- **THEN** Git asks the broker helper before connecting and does not send a netrc credential

#### Scenario: The upstream route has the gist grant
- **WHEN** `githubIdentities.LOGIN` has `upstreamCredential` and `gistGitCredential` `"upstreamCredential"`, and a shell routed to `githubIdentities.LOGIN` pushes from a temporary HTTPS gist clone with the broker helper selected
- **THEN** Git asks the broker helper before connecting and does not send a netrc credential

#### Scenario: A shell routed to another route
- **WHEN** `githubIdentities.LOGIN.gistGitCredential` is set and an agent shell starts in a checkout routed to `githubIdentities.work`
- **THEN** the shell does not change how Git authenticates to `gist.github.com`

#### Scenario: No identity opts in
- **WHEN** an agent shell starts in a routed checkout and no route sets `gistGitCredential`
- **THEN** the shell does not change how Git authenticates to `gist.github.com`
