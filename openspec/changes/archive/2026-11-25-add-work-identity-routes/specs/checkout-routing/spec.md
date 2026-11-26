# Spec Delta

## MODIFIED Requirements

### Requirement: The remote's grant decides whether a checkout can be routed
`tools/checkout-route.mjs enable CHECKOUT REMOTE [REMOTE...]` SHALL write a route for a Git checkout at any path when every named remote is granted. A `github.com` remote is granted when one GitHub identity grants its repository in `gitCredentialRepositories`, by an exact or a wildcard entry. A Bitbucket Cloud remote is granted when `bitbucketGit.repositories` grants it. `enable` SHALL apply the same grant rules as the daemon. In every other case the command SHALL exit with a non-zero code and write no route.

#### Scenario: A granted checkout outside the home directory
- **WHEN** `/Volumes/code/project` is a Git checkout whose `origin` points to `YOUR_LOGIN/REPO`, `gitCredentialRepositories` lists `YOUR_LOGIN/REPO`, and a user runs `node tools/checkout-route.mjs enable /Volumes/code/project origin`
- **THEN** the command exits with code 0
- **AND** a new OpenCode shell in `/Volumes/code/project` pushes to `https://github.com/YOUR_LOGIN/REPO.git` through the broker's credential helper

#### Scenario: A remote that another account owns
- **WHEN** the `origin` of a checkout points to `OTHER_OWNER/REPO`, no GitHub identity grants it, and a user runs `node tools/checkout-route.mjs enable CHECKOUT origin`
- **THEN** the command exits with a non-zero code
- **AND** a new OpenCode shell in that checkout uses the checkout's own Git configuration

#### Scenario: A repository that is not granted
- **WHEN** the `origin` of a checkout points to `YOUR_LOGIN/OTHER_REPO`, no identity grants it in `gitCredentialRepositories`, and a user runs `node tools/checkout-route.mjs enable CHECKOUT origin`
- **THEN** the command exits with a non-zero code and writes no route

#### Scenario: An organization's repository
- **WHEN** the `origin` of a checkout is `git@github.com:EXAMPLE-ORG/REPO.git`, `githubIdentities.work.gitCredentialRepositories` lists `EXAMPLE-ORG/*`, and a user runs `enable CHECKOUT origin`
- **THEN** the command exits with code 0
- **AND** a new OpenCode shell in that checkout pushes to `https://github.com/EXAMPLE-ORG/REPO.git` through the broker's credential helper

#### Scenario: A wildcard routes only the named checkout
- **WHEN** `bitbucketGit.repositories` is `["WORKSPACE/*"]`, a user runs `enable` for a checkout of `WORKSPACE/REPO`, and another checkout of `WORKSPACE/OTHER_REPO` has no route
- **THEN** a new OpenCode shell in the other checkout uses that checkout's own Git configuration

#### Scenario: One of two remotes is not granted
- **WHEN** a checkout has `origin` on a granted repository and `upstream` on a repository that no route grants, and a user runs `enable CHECKOUT origin upstream`
- **THEN** the command exits with a non-zero code and writes no route

## ADDED Requirements

### Requirement: Bitbucket Cloud remotes are recognized in every form
`enable` SHALL recognize a Bitbucket Cloud remote given as `git@bitbucket.org:WORKSPACE/REPO`, `ssh://git@bitbucket.org/WORKSPACE/REPO`, the same two forms with the host `ssh.bitbucket.org`, or `https://bitbucket.org/WORKSPACE/REPO` with or without a user name, each with or without `.git`. A routed shell SHALL fetch and push such a remote at `https://bitbucket.org/WORKSPACE/REPO.git`, even when the user's Git configuration rewrites that address to SSH.

#### Scenario: A remote on ssh.bitbucket.org
- **WHEN** the `origin` of a checkout is `git@ssh.bitbucket.org:WORKSPACE/REPO.git`, `bitbucketGit.repositories` grants `WORKSPACE/REPO`, and a user runs `enable CHECKOUT origin`
- **THEN** the command exits with code 0
- **AND** in a new OpenCode shell there, `git remote get-url --push origin` prints `https://bitbucket.org/WORKSPACE/REPO.git`

#### Scenario: The user's configuration rewrites HTTPS to SSH
- **WHEN** the user's global Git configuration rewrites `https://bitbucket.org/` to `ssh://git@ssh.bitbucket.org/`, and a checkout is routed to `WORKSPACE/REPO`
- **THEN** a new OpenCode shell there pushes `origin` to `https://bitbucket.org/WORKSPACE/REPO.git` through the broker's credential helper

### Requirement: Several remotes route together
`enable` SHALL route every remote that it names, and SHALL set `remote.pushDefault` to the first. A remote that the command does not name SHALL keep the checkout's own configuration.

#### Scenario: A checkout with a GitHub and a Bitbucket remote
- **WHEN** a checkout has `origin` on a granted Bitbucket repository and `github` on a granted organization repository, and a user runs `enable CHECKOUT origin github`
- **THEN** a new OpenCode shell there fetches both remotes over HTTPS through the broker's credential helper
- **AND** `git push` without a remote pushes to `origin`

### Requirement: A checkout has exactly one signer
`enable` SHALL resolve the signer of each named remote from the route that grants it: `gitSigningCredential` with `gitSigningKey` for `githubIdentity` when `gitSigningCredential` is set, the route's `signingCredential` with `signingKey` for a named identity or `bitbucketGit` when `signingCredential` is set, and no signer otherwise. `enable` SHALL refuse, with a non-zero code and no route written, a set of remotes that resolves to more than one signer, counting no signer as one.

#### Scenario: Two work remotes with the same signer
- **WHEN** a checkout has `origin` granted by `bitbucketGit` and `github` granted by `githubIdentities.work`, both name `signingCredential` `work.signing` and the same `signingKey`, and a user runs `enable CHECKOUT origin github`
- **THEN** the command exits with code 0
- **AND** a commit in a new OpenCode shell there is signed with the work key

#### Scenario: A personal and a work remote
- **WHEN** `gitSigningCredential` is set, a checkout has `origin` granted by `githubIdentity` and `work` granted by `bitbucketGit` with `signingCredential` `work.signing`, and a user runs `enable CHECKOUT origin work`
- **THEN** the command exits with a non-zero code and writes no route

#### Scenario: A signing and a non-signing work remote
- **WHEN** a checkout has `origin` granted by `bitbucketGit` with a `signingCredential` and `github` granted by a named identity without one, and a user runs `enable CHECKOUT origin github`
- **THEN** the command exits with a non-zero code and writes no route
