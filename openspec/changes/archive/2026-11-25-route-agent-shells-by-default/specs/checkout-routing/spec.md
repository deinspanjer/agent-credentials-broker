# Spec Delta

## MODIFIED Requirements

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
The broker SHALL resolve the signer of each granted remote from the route that grants it: `gitSigningCredential` with `gitSigningKey` for `githubIdentity` when `gitSigningCredential` is set, the route's `signingCredential` with `signingKey` for a named identity or `bitbucketGit` when `signingCredential` is set, and no signer otherwise. A checkout whose granted remotes resolve to more than one signer, counting no signer as one, SHALL be refused.

#### Scenario: Two work remotes with the same signer
- **WHEN** a checkout has `origin` granted by `bitbucketGit` and `github` granted by `githubIdentities.work`, and both name `signingCredential` `work.signing` and the same `signingKey`
- **THEN** a commit in a new OpenCode shell there is signed with the work key

#### Scenario: A personal and a work remote
- **WHEN** `gitSigningCredential` is set, and a checkout has `origin` granted by `githubIdentity` and `work` granted by `bitbucketGit` with `signingCredential` `work.signing`
- **THEN** the checkout is refused

#### Scenario: A signing and a non-signing work remote
- **WHEN** a checkout has `origin` granted by `bitbucketGit` with a `signingCredential` and `github` granted by a named identity without one
- **THEN** the checkout is refused

## ADDED Requirements

### Requirement: Agent shells route granted remotes by default
In an agent shell, the broker SHALL route each remote of a Git checkout at any path whose fetch and push URLs are all granted, with no per-checkout command. One GitHub identity's `gitCredentialRepositories` grants a `github.com` remote, and `bitbucketGit.repositories` grants a Bitbucket Cloud remote, each by an exact or a wildcard entry. Every other remote SHALL keep the checkout's own configuration.

#### Scenario: A granted checkout outside the home directory
- **WHEN** `/Volumes/code/project` is a Git checkout whose `origin` points to `YOUR_LOGIN/REPO`, `gitCredentialRepositories` lists `YOUR_LOGIN/REPO`, and an agent runs `git push` in a new OpenCode shell there
- **THEN** Git pushes to `https://github.com/YOUR_LOGIN/REPO.git` through the broker's credential helper
- **AND** nobody ran a command for that checkout first

#### Scenario: A remote that another account owns
- **WHEN** the `origin` of a checkout points to `OTHER_OWNER/REPO` and no GitHub identity grants it
- **THEN** a new OpenCode shell in that checkout uses the checkout's own Git configuration

#### Scenario: A repository that is not granted
- **WHEN** the `origin` of a checkout points to `YOUR_LOGIN/OTHER_REPO` and no identity grants it in `gitCredentialRepositories`
- **THEN** a new OpenCode shell in that checkout uses the checkout's own Git configuration

#### Scenario: An organization's repository
- **WHEN** the `origin` of a checkout is `git@github.com:EXAMPLE-ORG/REPO.git` and `githubIdentities.work.gitCredentialRepositories` lists `EXAMPLE-ORG/*`
- **THEN** a new OpenCode shell in that checkout pushes to `https://github.com/EXAMPLE-ORG/REPO.git` through the broker's credential helper

#### Scenario: A wildcard routes every matching checkout
- **WHEN** `bitbucketGit.repositories` is `["WORKSPACE/*"]`, and one checkout's `origin` points to `WORKSPACE/REPO` and another's to `WORKSPACE/OTHER_REPO`
- **THEN** a new OpenCode shell in either checkout fetches `origin` over HTTPS through the broker's credential helper

#### Scenario: One of two remotes is not granted
- **WHEN** a checkout has `origin` on a granted repository and `upstream` on a repository that no route grants
- **THEN** a new OpenCode shell there fetches `origin` through the broker's credential helper
- **AND** `upstream` keeps the checkout's own URL and credentials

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
- **WHEN** a checkout's `origin` points to `YOUR_LOGIN/REPO`, an agent shell there used the checkout's own configuration, and the owner adds `YOUR_LOGIN/REPO` to `gitCredentialRepositories`
- **THEN** the next agent shell there pushes `origin` through the broker's credential helper

#### Scenario: A remote is changed
- **WHEN** a routed checkout's `origin` is changed to a repository that no route grants
- **THEN** the next agent shell there uses the checkout's own configuration for `origin`

#### Scenario: A linked worktree
- **WHEN** a granted checkout has a linked worktree in another directory
- **THEN** an agent shell in the worktree gets the same route as the checkout

### Requirement: A checkout can be excluded
`node tools/checkout-route.mjs exclude CHECKOUT` SHALL stop routing for that checkout and its linked worktrees in every later agent shell, and `include CHECKOUT` SHALL reverse it. Both SHALL exit with code 0 when `CHECKOUT` is a Git checkout and with a non-zero code otherwise. An exclusion SHALL survive changes to `config.json` and to the checkout's remotes.

#### Scenario: Exclude a granted checkout
- **WHEN** a checkout's `origin` is granted and the owner runs `node tools/checkout-route.mjs exclude CHECKOUT`
- **THEN** a new OpenCode shell there uses the checkout's own configuration

#### Scenario: Include it again
- **WHEN** the owner excluded a granted checkout and then runs `node tools/checkout-route.mjs include CHECKOUT`
- **THEN** a new OpenCode shell there is routed again

#### Scenario: A path that is not a checkout
- **WHEN** the owner runs `node tools/checkout-route.mjs exclude /tmp/EXAMPLE` and that directory is not inside a Git checkout
- **THEN** the command exits with a non-zero code

### Requirement: show reports a checkout's route
`node tools/checkout-route.mjs show CHECKOUT` SHALL print, without contacting a provider or changing any route, one of: each routed remote with its HTTPS URL and signer, `excluded`, `refused` with the conflicting remotes, or `not routed` with the reason. It SHALL print no credential value.

#### Scenario: A routed checkout
- **WHEN** a checkout's `origin` is granted by `bitbucketGit` and the owner runs `show CHECKOUT`
- **THEN** the output names `origin`, `https://bitbucket.org/WORKSPACE/REPO.git`, and the route's signer

#### Scenario: A checkout with no granted remote
- **WHEN** no remote of a checkout is granted and the owner runs `show CHECKOUT`
- **THEN** the output says `not routed` and that no remote is granted

### Requirement: A refused checkout stops instead of using other credentials
In an agent shell in a refused checkout, the broker SHALL make fetch and push of every granted remote, and every commit, fail with a message that names the remotes that need different signers and the `exclude` command. Git SHALL NOT reach the owner's own credentials or signer for those operations. An excluded checkout SHALL NOT be refused.

#### Scenario: A push in a refused checkout
- **WHEN** a checkout has `origin` granted by `githubIdentity` with the personal signer and `work` granted by `bitbucketGit` with a work signer, and an agent runs `git push origin` in a new OpenCode shell there
- **THEN** the push fails with a message that names `origin`, `work`, and `exclude`
- **AND** no SSH connection is made, and no credential helper of the owner is asked

#### Scenario: A commit in a refused checkout
- **WHEN** an agent runs `git commit` in a new OpenCode shell in a refused checkout
- **THEN** `git commit` fails, creates no commit, and runs neither the broker's signers nor the checkout's own signer

#### Scenario: The owner excludes a refused checkout
- **WHEN** the owner runs `exclude CHECKOUT` for a refused checkout
- **THEN** a new OpenCode shell there uses the checkout's own configuration

## REMOVED Requirements

### Requirement: The remote's grant decides whether a checkout can be routed
**Reason**: A route no longer waits for `tools/checkout-route.mjs enable`. "Agent shells route granted remotes by default" replaces it with the same grant rules, and `exclude` replaces `disable`.
**Migration**: Nothing to do by hand. Each existing route file is replaced at the next agent shell in its checkout. Run `node tools/checkout-route.mjs exclude CHECKOUT` where you would have run `disable`.
