# checkout-routing Specification

## Purpose
Defines which Git checkouts can be routed through the broker and what a user must grant before a route is enabled.

## Requirements

### Requirement: Bitbucket Cloud remotes are recognized in every form
The broker SHALL recognize a Bitbucket Cloud remote given as `git@bitbucket.org:WORKSPACE/REPO`, `ssh://git@bitbucket.org/WORKSPACE/REPO`, the same two forms with the host `ssh.bitbucket.org`, or `https://bitbucket.org/WORKSPACE/REPO` with or without a user name, each with or without `.git`. A routed shell SHALL fetch and push such a remote at `https://bitbucket.org/WORKSPACE/REPO.git`, even when the user's Git configuration rewrites that address to SSH.

#### Scenario: A remote on ssh.bitbucket.org
- **WHEN** the `origin` of a checkout is `git@ssh.bitbucket.org:WORKSPACE/REPO.git` and `bitbucketGit.repositories` grants `WORKSPACE/REPO`
- **THEN** in a new OpenCode shell there, `git remote get-url --push origin` prints `https://bitbucket.org/WORKSPACE/REPO.git`

#### Scenario: The user's configuration rewrites HTTPS to SSH
- **WHEN** the user's global Git configuration rewrites `https://bitbucket.org/` to `ssh://git@ssh.bitbucket.org/`, and a checkout's `origin` is granted as `WORKSPACE/REPO`
- **THEN** a new OpenCode shell there pushes `origin` to `https://bitbucket.org/WORKSPACE/REPO.git` through the broker's credential helper

### Requirement: Several remotes route together
The broker SHALL route every granted remote of a checkout together. A route SHALL NOT change which remote `git push` without a remote name selects.

#### Scenario: A checkout with a GitHub and a Bitbucket remote
- **WHEN** a checkout has `origin` on a granted Bitbucket repository and `github` on a granted organization repository, both with the same signer
- **THEN** a new OpenCode shell there fetches both remotes over HTTPS through the broker's credential helper
- **AND** `git push` without a remote pushes to the same remote as in the checkout's own configuration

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

### Requirement: Agent shells route granted remotes by default
An agent shell SHALL route every remote whose fetch and push URLs are all granted, without per-checkout setup. GitHub and Bitbucket grants match exact repositories or owner wildcards. In a routed GitHub checkout, reads of other recognized, ungranted GitHub repositories SHALL follow the public upstream read rule. Other remotes keep their configuration.

#### Scenario: A granted checkout outside the home directory
- **WHEN** `/Volumes/code/project` has `origin` at `YOUR_LOGIN/REPO`, `gitCredentialRepositories` lists `YOUR_LOGIN/REPO`, and an agent runs `git push` in a new shell there
- **THEN** Git pushes through the broker's HTTPS credential helper without a per-checkout setup command

#### Scenario: A remote that another account owns
- **WHEN** the checkout's only remote belongs to another owner and no route grants it
- **THEN** the checkout uses its own Git configuration

#### Scenario: A repository that is not granted
- **WHEN** the only remote is `YOUR_LOGIN/OTHER_REPO` and no route grants it
- **THEN** the checkout uses its own Git configuration

#### Scenario: An organization's repository
- **WHEN** the SSH `origin` points to `EXAMPLE-ORG/REPO` and a GitHub identity grants `EXAMPLE-ORG/*`
- **THEN** an agent shell pushes that remote through the matching route over HTTPS

#### Scenario: A wildcard routes every matching checkout
- **WHEN** `bitbucketGit.repositories` grants `WORKSPACE/*` and a checkout's `origin` points to `WORKSPACE/OTHER-REPO`
- **THEN** an agent shell fetches `origin` over HTTPS through the broker credential helper

#### Scenario: One of two remotes is not granted
- **WHEN** a checkout has a granted GitHub fork and an ungranted GitHub upstream
- **THEN** the fork retains its granted route and the upstream can be fetched under the public upstream read rule

### Requirement: Routing applies only in agent shells
The broker SHALL route only in agent shells: OpenCode shells of a session served by OpenChamber with the extension installed. Routing SHALL NOT edit user, system, or repository Git configuration. A terminal, an editor, or any other program SHALL use the checkout's own configuration.

#### Scenario: The owner's terminal in a granted checkout
- **WHEN** a checkout's `origin` is granted and the owner runs `git push` there from a terminal
- **THEN** Git uses the checkout's own URL, credentials, and signer

#### Scenario: A directory that is not a checkout
- **WHEN** an agent shell starts in a directory that is not inside a Git checkout
- **THEN** the shell's environment is unchanged

### Requirement: A route follows its inputs
A checkout's route SHALL reflect the current grants in `config.json` and the checkout's current remotes at each new agent shell there. A linked worktree SHALL get the route of its original repository, wherever the worktree lives.

#### Scenario: A grant is added
- **WHEN** the owner adds `YOUR_LOGIN/REPO` to `gitCredentialRepositories` for a previously ungranted `origin`
- **THEN** the next agent shell pushes `origin` through the broker credential helper

#### Scenario: A remote is changed
- **WHEN** the last granted remote changes to a repository no route grants
- **THEN** the next agent shell uses the checkout's own configuration

#### Scenario: A linked worktree
- **WHEN** a granted checkout has a linked worktree in another directory
- **THEN** an agent shell in the worktree gets the same route as the checkout

### Requirement: Shell routing works without a separate JavaScript runtime
An agent shell hosted by OpenCode under Electron, Bun, or Node SHALL build and refresh checkout routes without starting another JavaScript runtime. A failure to run the route builder SHALL stop shell creation before the command executes.

#### Scenario: First shell in a granted checkout
- **WHEN** the checkout has no saved route, Git is supported, no standalone Node is available, and the agent runs `pwd`
- **THEN** the command runs with the granted checkout's broker Git include and shell guard active

#### Scenario: Installation changes during a session
- **WHEN** the installed broker changes while the plugin stays loaded and the configuration is valid
- **THEN** the next shell uses the new broker's route without a host restart

#### Scenario: The installed route builder cannot start
- **WHEN** a shell needs to build a route and the broker executable is missing
- **THEN** the hook reports `agent-credentials-broker: could not build the checkout route.` and the command does not run

#### Scenario: A saved refusal loses a required include
- **WHEN** a refused checkout loses a required Git include and invalid configuration prevents a rebuild
- **THEN** the hook stops the command with `agent-credentials-broker: could not build the checkout route.` until the route can be restored

### Requirement: A checkout can be excluded
The installed `agent-credentials-broker checkout-route exclude CHECKOUT` SHALL stop routing for that checkout and its linked worktrees in every later agent shell, and `include CHECKOUT` SHALL reverse it. Both SHALL exit with code 0 when `CHECKOUT` is a Git checkout and with a non-zero code otherwise. An exclusion SHALL survive changes to `config.json` and to the checkout's remotes.

#### Scenario: Exclude a granted checkout
- **WHEN** a checkout's `origin` is granted and the owner runs the installed `exclude CHECKOUT`
- **THEN** a new OpenCode shell there uses the checkout's own configuration

#### Scenario: Include it again
- **WHEN** the owner excluded a granted checkout and then runs the installed `include CHECKOUT`
- **THEN** a new OpenCode shell there is routed again

#### Scenario: A path that is not a checkout
- **WHEN** the owner runs the installed `exclude /tmp/EXAMPLE` and that directory is not inside a Git checkout
- **THEN** the command exits with a non-zero code

### Requirement: show reports a checkout's route
The installed `agent-credentials-broker checkout-route show CHECKOUT` SHALL report the existing `routed`, `excluded`, `refused`, and `not routed` outcomes without contacting a provider, changing any route, or printing credentials. For a routed checkout it SHALL identify granted remotes and their signers, and separately identify ungranted GitHub fetch targets and their authorizing route or reason for refusal.

#### Scenario: A routed checkout
- **WHEN** the checkout's `origin` is granted by `bitbucketGit` and the owner runs `show CHECKOUT`
- **THEN** the output names `origin`, its HTTPS repository URL, and the route's signer

#### Scenario: A checkout with no granted remote
- **WHEN** no remote is granted and the owner runs `show CHECKOUT`
- **THEN** the output says `not routed` and that no remote is granted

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

### Requirement: An App-routed remote commits unsigned as the App
In an agent shell, a `github.com` remote whose repository `githubApps` grants SHALL route through the broker's credential helper to that App route. Commits and tags there SHALL be unsigned, with the route's `commitIdentity` as author and committer, whatever the user, system, or checkout Git configuration sets for signing and identity. For "A checkout has exactly one signer", such a remote SHALL count as its own signer, distinct from every key and from no signer.

#### Scenario: The owner's global configuration signs
- **WHEN** the owner's global Git configuration sets `commit.gpgSign` and `tag.gpgSign` to `true` with a signing key and sets the owner's `user.name` and `user.email`, a checkout's `origin` is `EXAMPLE-ORG/REPO`, `githubApps.bot` grants it, and an agent runs `git commit -m 'Message'` and `git tag -a v0.0.0 -m 'Tag'` in a new OpenCode shell there
- **THEN** the commit and the tag are unsigned
- **AND** the commit's author and committer and the tag's tagger are the route's `commitIdentity`
- **AND** no broker signer, no signer of the owner, and no signer of the checkout runs

#### Scenario: A checkout that signs with a work key
- **WHEN** a checkout's own configuration sets `commit.gpgSign` with a work signing key, its `origin` is granted by `githubApps.bot`, and an agent runs `git commit -m 'Message'` in a new OpenCode shell there
- **THEN** the commit is unsigned and its author is the route's `commitIdentity`

#### Scenario: An App remote beside a work remote
- **WHEN** a checkout has `origin` granted by `githubApps.bot` and `work` granted by `bitbucketGit` with or without a `signingCredential`
- **THEN** the checkout is refused

#### Scenario: show names the bot
- **WHEN** the owner runs the installed `show CHECKOUT` for a checkout whose `origin` `githubApps.bot` grants
- **THEN** the output names `origin`, `https://github.com/EXAMPLE-ORG/REPO.git`, `githubApps.bot`, and that commits are unsigned as the route's `commitIdentity`

### Requirement: Routed Git does not use netrc credentials
Fetch and push for a routed HTTPS URL SHALL use the broker credential without using credentials from a netrc file, including a default entry. When the helper refuses or cannot supply the credential, Git SHALL not authenticate with another source. Unrelated routes SHALL retain their own Git settings.

#### Scenario: A locked route has another valid credential in netrc
- **WHEN** the home directory has a matching machine or default entry and the isle is locked
- **THEN** Git stops without sending the netrc credential

#### Scenario: An unlocked route has another valid credential in netrc
- **WHEN** the same netrc is present and the isle is unlocked
- **THEN** the server receives only the broker credential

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

### Requirement: An invalid configuration keeps the saved route
When `config.json` is invalid, a new agent shell SHALL keep using a checkout's saved complete route, whichever build generated it, until the file validates. A checkout with no saved route SHALL keep its own configuration.

#### Scenario: A typo after an upgrade
- **WHEN** a checkout has a saved route from an earlier build, the owner installs a new build, and `config.json` then fails validation
- **THEN** a new agent shell in that checkout uses the saved route

### Requirement: A routed POSIX command shows one added line
In a routed or refused agent shell that runs `sh`, `bash`, `zsh`, `dash`, or `ksh`, the plugin SHALL add exactly one line before the agent's command. That line SHALL source an installed file that removes `gh` and `bkt` startup functions, restores the broker's `bin/` directory first on `PATH`, and exits with code 64 if the CLI wrappers or the checked Git do not resolve. Other shells SHALL receive the agent's command unchanged.

#### Scenario: A routed zsh command
- **WHEN** an agent runs `gh pr list` in a routed checkout whose shell is `zsh`
- **THEN** the command that the host runs is `. 'BROKER_BIN/routed-shell.sh' || exit 64` followed by `gh pr list`

#### Scenario: A startup file shadows gh in dash
- **WHEN** the shell is `dash`, a startup file defines a `gh` function, and an agent runs `gh pr list` in a routed checkout
- **THEN** the broker's `gh` wrapper runs and the function does not

#### Scenario: The build lacks the file
- **WHEN** an agent shell starts in a routed checkout and `BROKER_BIN/routed-shell.sh` does not exist
- **THEN** the shell does not start, and the hook reports **could not build the checkout route.**

### Requirement: A routed shell can authenticate a temporary gist clone without netrc
A shell routed to the `githubIdentities` entry that sets `gistGitCredential` SHALL make HTTPS Git ask for credentials before connecting to `gist.github.com`, even when `git -C` selects an unrouted clone. The setting SHALL apply only to the gist host and SHALL NOT select a helper or edit Git configuration on disk.

#### Scenario: The temporary clone selects the broker helper
- **WHEN** `githubIdentities.LOGIN.gistGitCredential` is `true` and a shell routed to `githubIdentities.LOGIN` pushes from an unrouted gist clone with `credential.helper` reset to `!gh auth git-credential`
- **THEN** Git asks the broker helper before connecting and does not send a netrc credential

#### Scenario: The upstream route has the gist grant
- **WHEN** `githubIdentities.LOGIN` has `upstreamCredential` and `gistGitCredential` `true`, and a shell routed to `githubIdentities.LOGIN` pushes from a temporary HTTPS gist clone with the broker helper selected
- **THEN** Git asks the broker helper before connecting and does not send a netrc credential

#### Scenario: A shell routed to another route
- **WHEN** `githubIdentities.LOGIN.gistGitCredential` is `true` and an agent shell starts in a checkout routed to `githubIdentities.work`
- **THEN** the shell does not change how Git authenticates to `gist.github.com`

#### Scenario: No identity opts in
- **WHEN** an agent shell starts in a routed checkout and no route sets `gistGitCredential` to `true`
- **THEN** the shell does not change how Git authenticates to `gist.github.com`

### Requirement: A public upstream read requires the fork route's active lease
For a named, ungranted GitHub fetch target in a routed GitHub checkout, Git SHALL obtain authorization from the checkout's unique granted GitHub route before the first upstream request. Each new fetch or pull SHALL require that route's current binding and lease. The authorized fetch SHALL use HTTPS without provider credentials; failure SHALL stop the read without a prompt or credential fallback. This read grants no push, CLI or signing authority.

#### Scenario: An unlocked route pulls from a public SSH origin
- **WHEN** the current branch tracks a public SSH `origin`, a different remote grants the fork, its route is unlocked, and the agent runs plain `git pull`
- **THEN** Git fetches the upstream without a provider credential and integrates it using the branch's usual pull settings
- **AND** an owner's shell still resolves `origin` to its configured SSH URL

#### Scenario: The isle locks after the agent shell starts
- **WHEN** the agent's shell already has the route but the owning isle locks or expires before the next fetch
- **THEN** the fetch reports the broker's unlock message without contacting the upstream or trying desktop access, even if another isle is unlocked

#### Scenario: No authorization is available
- **WHEN** the daemon is unreachable, the binding is stale, or several granted GitHub routes could authorize the upstream read
- **THEN** the upstream fetch stops before contacting the provider and does not select another transport or identity

#### Scenario: GitHub requires credentials
- **WHEN** the broker authorizes the read but the upstream is private, missing, or challenges for authentication
- **THEN** Git reports failure without sending a credential or prompting the owner

#### Scenario: The fork itself is locked
- **WHEN** an agent fetches a granted fork and its credential is unavailable
- **THEN** the fork fetch fails on its granted route even if the fork is public

#### Scenario: Preserving an implicit push URL would copy a credential
- **WHEN** the upstream has no explicit push URL and its effective push destination contains a credential
- **THEN** Git in the agent shell refuses the push locally while the lease-gated fetch remains available
- **AND** the generated route contains no copy of the credential, and the owner shell keeps its original push destination
