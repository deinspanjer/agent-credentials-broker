## RENAMED Requirements

- FROM: `### Requirement: Routing applies only in agent shells`
- TO: `### Requirement: Routing applies only in agent shells and OpenChamber's server Git`

## MODIFIED Requirements

### Requirement: Routing applies only in agent shells and OpenChamber's server Git
The broker SHALL route only in agent shells, which are OpenCode shells of a session served by OpenChamber with the extension installed, and in server Git: Git that OpenChamber's server runs itself in System transport while the host applies the extension's server include. Routing SHALL NOT edit user, system, or repository Git configuration. A terminal, an editor, or any other program SHALL use the checkout's own configuration.

#### Scenario: The owner's terminal in a granted checkout
- **WHEN** a checkout's `origin` is granted, an agent shell has routed it, and the owner runs `git push` there from a terminal
- **THEN** Git uses the checkout's own URL, credentials, and signer

#### Scenario: A directory that is not a checkout
- **WHEN** an agent shell starts in a directory that is not inside a Git checkout
- **THEN** the shell's environment is unchanged

#### Scenario: OpenChamber fetches the base branch for a new worktree
- **WHEN** an agent shell has routed a checkout whose `origin` is `git@github.com:EXAMPLE-ORG/REPO.git`, the host applies the server include, and OpenChamber's server runs `git fetch -- origin +refs/heads/main:refs/remotes/origin/main` there
- **THEN** Git fetches from `https://github.com/EXAMPLE-ORG/REPO.git` through the broker's credential helper
- **AND** no SSH connection is made

#### Scenario: The host does not apply the server include
- **WHEN** an agent shell has routed a checkout and OpenChamber's server runs Git there without the server include
- **THEN** that Git uses the checkout's own configuration

## ADDED Requirements

### Requirement: OpenChamber's server Git routes transport only
In server Git, each granted remote of a routed checkout SHALL fetch and push at its canonical HTTPS URL through the broker's credential helper, with the credential that an agent shell there would use. Server Git SHALL keep the commit identity and signing settings of the user, system, and checkout Git configuration, also in an App-routed checkout.

#### Scenario: A commit from OpenChamber's Git panel
- **WHEN** the owner's global Git configuration sets `user.name`, `user.email`, and `commit.gpgSign` with the owner's key, a checkout's `origin` is granted by `githubIdentities.LOGIN` with the broker's signer, and server Git commits there
- **THEN** the commit's author and committer are the owner's `user.name` and `user.email`
- **AND** the commit is signed as the owner's configuration says, without `broker-ssh-keygen`

#### Scenario: A push from an App-routed checkout
- **WHEN** a checkout's `origin` is `EXAMPLE-ORG/REPO`, `githubApps.bot` grants it, and server Git commits and then pushes `origin`
- **THEN** the commit's author is the owner's `user.name` and `user.email`, not the route's `commitIdentity`
- **AND** the push authenticates through the broker's credential helper with the `githubApps.bot` route

#### Scenario: An ungranted remote beside a granted one
- **WHEN** a routed checkout has `origin` on a granted repository and `upstream` on `OTHER_OWNER/REPO`, which no route grants, and server Git fetches both
- **THEN** `origin` is fetched through the broker's credential helper
- **AND** `upstream` keeps the checkout's own URL and credentials

### Requirement: A locked or refused route stops OpenChamber's server Git
When a routed remote's isle is locked, a fetch or push of that remote by server Git SHALL fail with the broker's locked message. In a refused checkout, server Git SHALL fail fetch and push of every granted remote. In both cases, Git SHALL make no SSH connection, ask no other credential helper, and show no prompt.

#### Scenario: A fetch while the isle is locked
- **WHEN** a routed checkout's `origin` is `git@github.com:YOUR_LOGIN/REPO.git`, its isle is locked, and server Git fetches `origin`
- **THEN** the fetch fails, and Git's error output says that the route's isle is locked and to unlock it in Work Status
- **AND** no SSH connection is made, and no credential helper of the owner is asked

#### Scenario: A fetch in a refused checkout
- **WHEN** a checkout is refused because its granted remotes `origin` and `work` need different signers, and server Git fetches `origin`
- **THEN** the fetch fails
- **AND** no SSH connection is made, and no credential helper of the owner is asked

### Requirement: The server include follows each checkout's saved route
Server Git SHALL route a checkout and its linked worktrees exactly when that checkout's saved agent-shell route is routed or refused and the checkout is not excluded. `exclude CHECKOUT` and `include CHECKOUT` SHALL apply to server Git at once. A checkout with no saved route SHALL keep its own configuration in server Git. Builds that finish at the same time in different checkouts SHALL each be reflected.

#### Scenario: A checkout that no agent shell has visited
- **WHEN** a checkout's `origin` is granted, no agent shell has started there, and server Git fetches `origin`
- **THEN** that Git uses the checkout's own configuration

#### Scenario: The first agent shell in a granted checkout
- **WHEN** an agent shell starts in a granted checkout for the first time and server Git then fetches `origin` there
- **THEN** the fetch goes through the broker's credential helper

#### Scenario: A linked worktree
- **WHEN** an agent shell has routed a checkout that has a linked worktree in another directory, and server Git fetches `origin` in the worktree
- **THEN** the fetch goes through the broker's credential helper

#### Scenario: A remote is changed to an ungranted repository
- **WHEN** a routed checkout's `origin` is changed to a repository that no route grants and a new agent shell starts there
- **THEN** server Git there uses the checkout's own configuration for `origin`

#### Scenario: Exclude and include
- **WHEN** the owner runs the installed `exclude CHECKOUT` for a routed checkout
- **THEN** server Git there uses the checkout's own configuration, before any new agent shell starts
- **AND** after the owner runs the installed `include CHECKOUT`, server Git there uses the saved route again

#### Scenario: Two checkouts build at the same time
- **WHEN** agent shells start at the same time in two granted checkouts that had no saved route
- **THEN** after both shells start, server Git routes both checkouts
