## ADDED Requirements

### Requirement: An invalid configuration keeps the saved route
When `config.json` is invalid, a new agent shell SHALL keep using a checkout's saved complete route, whichever build generated it, until the file validates. A checkout with no saved route SHALL keep its own configuration.

#### Scenario: A typo after an upgrade
- **WHEN** a checkout has a saved route from an earlier build, the owner installs a new build, and `config.json` then fails validation
- **THEN** a new agent shell in that checkout uses the saved route

## MODIFIED Requirements

### Requirement: A refused checkout stops instead of using other credentials
In an agent shell in a refused checkout, the broker SHALL make fetch and push of every granted remote, and every signed commit, fail with a message that names the remotes that need different signers and the `exclude` command. Git SHALL NOT reach the owner's own credentials or signer for those operations. An excluded checkout SHALL NOT be refused.

#### Scenario: A push in a refused checkout
- **WHEN** a checkout has `origin` granted by `githubIdentity` with the personal signer and `work` granted by `bitbucketGit` with a work signer, and an agent runs `git push origin` in a new OpenCode shell there
- **THEN** the push fails with a message that names `origin`, `work`, and `exclude`
- **AND** no SSH connection is made, and no credential helper of the owner is asked

#### Scenario: A commit in a refused checkout
- **WHEN** an agent runs `git commit` in a new OpenCode shell in a refused checkout
- **THEN** `git commit` fails with the refusal message, creates no commit, and runs no signer of the owner or of the checkout

#### Scenario: The owner excludes a refused checkout
- **WHEN** the owner runs `exclude CHECKOUT` for a refused checkout
- **THEN** a new OpenCode shell there uses the checkout's own configuration

### Requirement: Routed Git uses the verified transport configuration
At shell setup, a checkout route SHALL verify that the Git selected on `PATH` supports proactive authentication, which Git 2.46 and later do. A change to that executable SHALL invalidate the cached check. In supported POSIX shells, startup that selects a different Git SHALL stop before the command runs. Plain Git and unrelated checkouts SHALL retain their normal executable.

#### Scenario: Older Git is first on PATH
- **WHEN** an agent runs Git in a routed checkout and PATH offers an incompatible Git
- **THEN** the route refuses to start with a fixed diagnostic that explains how to select supported Git

#### Scenario: The selected URL contains an embedded credential
- **WHEN** a granted remote URL or its rewrite supplies a password
- **THEN** Git does not authenticate with that password, and the broker does not print the URL

### Requirement: Routing preserves ordinary Git capabilities
Routing SHALL preserve Git aliases, submodules, recursive transport, lazy fetching, tracing, Git LFS, and Git's default redirect handling. Routing SHALL NOT refuse transport merely because a cookie file, client certificate, or authenticated forwarding proxy is configured.

#### Scenario: A partial clone needs an omitted blob
- **WHEN** Git in a routed checkout needs an object omitted by a partial clone
- **THEN** Git can fetch the object through the granted remote using the broker credential

#### Scenario: An LFS operation uses the Git helper
- **WHEN** Git LFS requests a credential through Git's helper for a granted routed URL
- **THEN** it receives the selected broker credential

#### Scenario: A renamed repository redirects
- **WHEN** the server answers the first request of a routed fetch with a redirect to another repository path on the same host
- **THEN** Git follows the redirect and the fetch completes with the broker credential

### Requirement: Equivalent repository targets use the same grant
A repository grant SHALL match supported HTTPS remote spellings with or without a trailing slash or `.git`, and the supported SSH spellings. Matching SHALL respect provider case rules. A remote URL whose repository path contains a percent escape SHALL NOT match a grant. The HTTPS credential helper SHALL recognize the repository in a Git LFS endpoint path.

#### Scenario: A granted HTTPS remote ends in a slash
- **WHEN** a checkout uses an equivalent HTTPS spelling of a granted repository
- **THEN** the named remote receives the same credential-free route

#### Scenario: Git LFS asks for its endpoint credential
- **WHEN** Git asks for a credential for `OWNER/REPO.git/info/lfs`
- **THEN** the helper applies the grant for `OWNER/REPO`

#### Scenario: A granted repository name has an escaped hyphen
- **WHEN** a checkout's remote is `https://github.com/OWNER/my%2Drepo.git` and the grant lists `OWNER/my-repo`
- **THEN** checkout routing leaves that remote with the checkout's own configuration

#### Scenario: A remote URL has an escaped slash
- **WHEN** a checkout's remote uses `OWNER%2FREPO.git` as a single path segment
- **THEN** checkout routing does not match that URL to the `OWNER/REPO` grant

## REMOVED Requirements

### Requirement: Routed Git ignores inherited authorization headers
**Reason**: An `Authorization` header in Git configuration is a CI runner pattern, not part of an ordinary desktop setup, so the route no longer clears `http.<url>.extraHeader`. Its scenario about an earlier build is reversed by "An invalid configuration keeps the saved route": a saved route holds no setting that later builds rely on.
**Migration**: Remove an `http.extraHeader` that supplies authorization for a granted URL from Git configuration. Git sends configured headers as written.

### Requirement: Checkout Git enforces the mixed-signer refusal
**Reason**: The refused remotes stop fetch and push, and the refused signing key stops a signed commit. The configuration-defined hook only stopped unsigned local commits, which reach no credential, and it raised the Git floor from 2.46 to 2.54.
**Migration**: None. An unsigned commit in a refused checkout stays local until the owner excludes the checkout or makes its routes agree.
