# Spec Delta

## MODIFIED Requirements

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

### Requirement: show reports a checkout's route
The installed `checkout-route.mjs show CHECKOUT` SHALL report the existing `routed`, `excluded`, `refused`, and `not routed` outcomes without contacting a provider, changing any route, or printing credentials. For a routed checkout it SHALL identify granted remotes and their signers, and separately identify ungranted GitHub fetch targets and their authorizing route or reason for refusal.

#### Scenario: A routed checkout
- **WHEN** the checkout's `origin` is granted by `bitbucketGit` and the owner runs `show CHECKOUT`
- **THEN** the output names `origin`, its HTTPS repository URL, and the route's signer

#### Scenario: A checkout with no granted remote
- **WHEN** no remote is granted and the owner runs `show CHECKOUT`
- **THEN** the output says `not routed` and that no remote is granted

## ADDED Requirements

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
