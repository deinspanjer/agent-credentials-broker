# github-apps Specification

## Purpose
Defines GitHub App routes: how the broker holds a GitHub App's private key, mints and checks short-lived installation tokens, and delivers only those tokens to Git and `gh`.

## Requirements

### Requirement: A GitHub App route names its App, installation, and repositories
`githubApps` SHALL be an optional object of named routes. Each SHALL have `credential`, `appId`, `installationId`, `repositories`, `permissionSets`, and `commitIdentity` with a non-empty `name` and `email`, and MAY have `clientId`. `appId` and `installationId` SHALL be positive integers. `repositories` SHALL list 1 to 500 exact `OWNER/REPO` entries of one `OWNER`. `permissionSets` SHALL include `default`. The broker SHALL reject a `config.json` that breaks a rule of this requirement.

#### Scenario: A valid route
- **WHEN** `githubApps.bot` has a mapped `credential`, `appId` `123456`, `installationId` `7654321`, `repositories` `["EXAMPLE-ORG/REPO"]`, `permissionSets` with `default` and `workflows`, and a `commitIdentity`
- **THEN** the broker accepts `config.json`

#### Scenario: A wildcard repository
- **WHEN** `githubApps.bot.repositories` lists `EXAMPLE-ORG/*`
- **THEN** the broker rejects `config.json` and offers no unlock method

#### Scenario: Two owners
- **WHEN** `githubApps.bot.repositories` lists `EXAMPLE-ORG/REPO` and `OTHER-ORG/REPO`
- **THEN** the broker rejects `config.json` and offers no unlock method

#### Scenario: No default set
- **WHEN** `githubApps.bot.permissionSets` holds only `workflows`
- **THEN** the broker rejects `config.json` and offers no unlock method

#### Scenario: No commit identity
- **WHEN** `githubApps.bot` has no `commitIdentity`, or one without `email`
- **THEN** the broker rejects `config.json` and offers no unlock method

### Requirement: A permission set names GitHub repository permissions
Each permission set SHALL map GitHub repository permission names to levels and SHALL map `metadata` to `read`. The accepted names and levels SHALL be those GitHub defines for repository permissions of an installation access token: `read` or `write`, `write` only for `workflows`, and also `admin` for `repository_projects`. The broker SHALL reject an unknown name, an unknown level, and an organization, enterprise, or account permission.

#### Scenario: A misspelled permission
- **WHEN** a permission set maps `pull_request` to `write`
- **THEN** the broker rejects `config.json` and offers no unlock method

#### Scenario: A level GitHub does not offer
- **WHEN** a permission set maps `contents` to `admin`, or `workflows` to `read`
- **THEN** the broker rejects `config.json` and offers no unlock method

#### Scenario: An organization permission
- **WHEN** a permission set maps `members` to `read`
- **THEN** the broker rejects `config.json` and offers no unlock method

#### Scenario: A set without metadata
- **WHEN** the `workflows` set maps `contents` and `workflows` to `write` and has no `metadata` entry
- **THEN** the broker rejects `config.json` and offers no unlock method

### Requirement: The App key is used only to sign the App's JWT
A route's `credential` SHALL be a credential that no other route in `config.json` names. An unlock of the isle that maps it SHALL fail, and leave that isle's values and deadline unchanged, unless the value, after surrounding whitespace is trimmed, is exactly one RSA private key of at least 2048 bits in PKCS#1 or PKCS#8 PEM without encryption. The key and every JWT SHALL appear in no reply, log, process argument, environment variable, or file.

#### Scenario: A Keeper field holds the PEM
- **WHEN** a Keeper isle maps `work.app-key` to a custom field of type `secret` that holds the App's PKCS#1 PEM with line feeds and a trailing newline, and a user unlocks that isle
- **THEN** the unlock succeeds

#### Scenario: The field holds something else
- **WHEN** the field mapped to `githubApps.bot.credential` holds a public key, an encrypted key, an OpenSSH key, or a PEM followed by other text, and a user renews its isle
- **THEN** the renewal fails and Work Status shows a fixed message about the App key
- **AND** the isle keeps its earlier values and deadline

#### Scenario: The key credential is also an identity credential
- **WHEN** `githubApps.bot.credential` and `githubIdentities.work.credential` are both `work.app-key`
- **THEN** the broker rejects `config.json` and offers no unlock method

### Requirement: The broker mints a token for the route's repositories and one set
To mint, the broker SHALL sign an RS256 JWT whose `iat` is 60 seconds before the mint, whose `exp` is no more than 10 minutes after it, and whose `iss` is `clientId` when present and `appId` otherwise. It SHALL send one request to create an access token for `installationId`, naming the route's repositories and the set's permissions. It SHALL follow no redirect and SHALL NOT retry. A failed mint SHALL exit with code 69 and a fixed message.

#### Scenario: A mint for the default set
- **WHEN** `githubApps.bot` has no `clientId` and an agent runs `agent-credentials-broker github-app run bot default -- gh pr list` during a lease
- **THEN** GitHub receives one request for installation `7654321` that names the repository `REPO` and the `default` permissions, authorized by a JWT whose `iss` is `123456`

#### Scenario: GitHub rejects the JWT
- **WHEN** GitHub answers the mint with 401
- **THEN** the command exits with code 69, its message holds no GitHub output, and no second request is sent

### Requirement: A token that exceeds its request is revoked and refused
Before it hands out a minted token, the broker SHALL check GitHub's answer: every permission at or below the requested level, no permission that the set does not name, repository selection `selected`, every repository among the route's repositories, and an expiry in the future and no later than 61 minutes after the request. When a check fails, the broker SHALL revoke the token, hand it to no caller, and exit with code 77.

#### Scenario: GitHub grants more than the set
- **WHEN** the `default` set names `contents` `write` and GitHub's answer also lists `administration` `write`
- **THEN** the broker revokes the token at GitHub
- **AND** the command exits with code 77 and starts no Git or `gh` process

#### Scenario: GitHub grants every repository
- **WHEN** GitHub's answer has repository selection `all`
- **THEN** the broker revokes the token and the command exits with code 77

### Requirement: The default set's token is reused
The broker SHALL keep one `default`-set token per route while its isle is unlocked and SHALL hand out that token while at least 15 minutes remain on it. Otherwise it SHALL mint a new one. Concurrent requests for a route's `default` set SHALL share one mint.

#### Scenario: Two pushes ten minutes apart
- **WHEN** an agent pushes twice with the `default` set of `githubApps.bot`, ten minutes apart, during a lease
- **THEN** GitHub receives one mint request for that route

#### Scenario: Less than 15 minutes remain
- **WHEN** the cached `default`-set token expires in 10 minutes and an agent runs a command with that set
- **THEN** the broker mints a new token for that command

### Requirement: A token for another set lives for one command
For a set other than `default`, `github-app run` SHALL mint a new token for each command, SHALL NOT use or fill the cache, and SHALL revoke the token when that command's connection to the daemon closes, however the command ends. The broker SHALL give that token only to that command and the processes it starts. No lease ID, release call, or timer SHALL exist for it. The broker SHALL show no prompt of its own for such a set.

#### Scenario: A workflow push
- **WHEN** an agent runs `agent-credentials-broker github-app run bot workflows -- git push origin HEAD` during a lease and the push finishes
- **THEN** the push used a token with the `workflows` set's permissions
- **AND** the broker revoked that token when the command exited

#### Scenario: The command is killed
- **WHEN** the process of `github-app run bot workflows -- gh workflow run EXAMPLE.yml` is killed with `SIGKILL`
- **THEN** the broker revokes that command's token
- **AND** a later command with the `workflows` set gets a new token

#### Scenario: A process outside the command
- **WHEN** `github-app run bot workflows -- git push origin HEAD` is running, and a process that it did not start asks the broker's helper with `--github-app bot workflows` for `EXAMPLE-ORG/REPO`
- **THEN** the helper prints `quit=true` and returns no token

### Requirement: A lock revokes the tokens that the broker issued
When an isle locks, expires, or the daemon exits on a signal, the broker SHALL revoke at GitHub each unexpired token that it minted with a key from that isle. A failed revocation SHALL be reported by `github-app status` with the time the token stays valid. Locking SHALL NOT wait for GitHub to answer.

#### Scenario: The owner locks
- **WHEN** a `default`-set token of `githubApps.bot` is cached and the owner selects **Lock now**
- **THEN** the broker revokes that token at GitHub
- **AND** Work Status shows **Locked** without waiting for GitHub

#### Scenario: A revocation fails
- **WHEN** the work isle expires and GitHub does not answer the revocation of a token that expires at 17:40
- **THEN** `agent-credentials-broker github-app status bot` reports a failed revocation valid until 17:40

### Requirement: github-app run gives Git the token only for a granted HTTPS remote
`github-app run NAME SET -- git ARGS` SHALL run Git once with the route's token for `https://github.com/OWNER/REPO` of a repository the route grants, in any checkout, excluded or not. For that command, every other GitHub URL SHALL get no token, SSH SHALL be off, the SSH forms of a granted remote SHALL use its HTTPS URL, and no other credential helper SHALL answer. Commits and tags SHALL be unsigned, with the route's `commitIdentity` as author and committer.

#### Scenario: A push from an excluded checkout
- **WHEN** a checkout of `EXAMPLE-ORG/REPO` is excluded, its `origin` is `git@github.com:EXAMPLE-ORG/REPO.git`, and an agent runs `github-app run bot default -- git push origin HEAD`
- **THEN** Git pushes to `https://github.com/EXAMPLE-ORG/REPO.git` with the App's token
- **AND** no SSH connection is made, and the owner's SSH key and credential helpers are not asked

#### Scenario: A remote that the route does not grant
- **WHEN** an agent runs `github-app run bot default -- git fetch https://github.com/EXAMPLE-ORG/OTHER.git`
- **THEN** the fetch fails without a token from the broker, and no other credential is used

#### Scenario: A commit in a checkout that signs
- **WHEN** the checkout's own configuration sets `commit.gpgSign` with a signing key, and an agent runs `github-app run bot default -- git commit -m 'Message'`
- **THEN** the commit is unsigned and its author and committer are the route's `commitIdentity`

### Requirement: github-app run gives gh the token for a granted repository
`github-app run NAME SET -- gh ARGS` SHALL run the GitHub CLI once with the route's token and with the inherited GitHub credentials and configuration removed, as the routed `gh` does. The targets SHALL be the repositories that the command names, as for the routed `gh`, or else `GH_REPO` or the route's only repository. A target that the route does not grant SHALL exit with code 77, and several repositories without a named target with code 64, before `gh` starts.

#### Scenario: A pull request from an excluded checkout
- **WHEN** a checkout of `EXAMPLE-ORG/REPO` is excluded and an agent runs `github-app run bot default -- gh pr create --title 'Title' --body 'Body'`
- **THEN** GitHub creates the pull request as the App's bot account
- **AND** the owner's own `gh` login and the work token are not used

#### Scenario: Another repository
- **WHEN** an agent runs `github-app run bot default -- gh issue list --repo EXAMPLE-ORG/OTHER`
- **THEN** the command exits with code 77 and `gh` does not start

#### Scenario: Another repository as an argument
- **WHEN** `githubApps.bot.repositories` is `["EXAMPLE-ORG/REPO"]` and an agent runs `github-app run bot default -- gh repo fork OTHER-OWNER/REPO`
- **THEN** the command exits with code 77 and `gh` does not start

#### Scenario: A URL of another repository
- **WHEN** `githubApps.bot.repositories` is `["EXAMPLE-ORG/REPO"]` and an agent runs `github-app run bot default -- gh pr view https://github.com/OTHER-OWNER/REPO/pull/7`
- **THEN** the command exits with code 77 and `gh` does not start

### Requirement: App operations name their failure by exit code
`github-app run` and `github-app status` SHALL exit with code 75 and name the isle as `TYPE/NAME` when the key's isle is locked or expired, with code 77 for an unknown route or set, an ungranted target, or a token that exceeds its request, and with code 69 and a line that says the broker is not running when the daemon cannot be reached. After Git or `gh` starts, its own exit code SHALL be the command's exit code.

#### Scenario: The isle is locked
- **WHEN** `keeper/work` maps `githubApps.bot.credential`, `keeper/work` is locked, and an agent runs `github-app run bot default -- git fetch`
- **THEN** the command exits with code 75, standard error names `keeper/work`, and Git does not start

#### Scenario: The daemon is stopped
- **WHEN** no `agent-credentials-broker serve` process runs and an agent runs `github-app run bot default -- git fetch`
- **THEN** the command exits with code 69, standard error says that the broker is not running and names no isle

#### Scenario: An unknown set
- **WHEN** an agent runs `github-app run bot example -- gh pr list` and `githubApps.bot.permissionSets` has no `example`
- **THEN** the command exits with code 77 and `gh` does not start

### Requirement: github-app status reports a route
`agent-credentials-broker github-app status NAME` SHALL print one JSON diagnostic object with the route, its isle, `state` (`locked` or `unlocked`), the isle's deadline while unlocked, the cached `default`-set token's expiry when one exists, the number of open per-command tokens, the latest failed revocation with its valid-until time, and each identity whose wildcard the route overrides. It SHALL print no token, key, or JWT, and SHALL exit with code 0 when unlocked and 75 when locked.

#### Scenario: Unlocked with a cached token
- **WHEN** `keeper/work` is unlocked until 17:00 and the cached `default`-set token of `githubApps.bot` expires at 15:30
- **THEN** `github-app status bot` prints `"state":"unlocked"`, the 17:00 deadline, and the 15:30 token expiry, and exits with code 0

#### Scenario: Locked
- **WHEN** `keeper/work` is locked
- **THEN** `github-app status bot` prints `"state":"locked"` and exits with code 75

### Requirement: An App's exact repository takes precedence over a wildcard identity
In an agent shell, Git through the broker's helper and plain `gh` SHALL use the route's `default`-set token for a repository that `githubApps` grants, even when a named identity grants `OWNER/*`. They SHALL never use another identity's token for that repository; when the App's isle is locked or a mint fails, they SHALL stop, with code 75 for a locked isle. `show` and `github-app status` SHALL name each identity whose wildcard the route overrides.

#### Scenario: A checkout under a work wildcard
- **WHEN** `githubIdentities.work` grants `EXAMPLE-ORG/*`, `githubApps.bot` grants `EXAMPLE-ORG/REPO`, the checkout is not excluded, and an agent runs `git push` and `gh pr list` there
- **THEN** both use the `default`-set token of `githubApps.bot`
- **AND** the work token is not sent

#### Scenario: The App's isle is locked
- **WHEN** the isle that maps `githubApps.bot.credential` is locked, the work isle is unlocked, and an agent runs `git push` in that checkout
- **THEN** the push fails with a line that names the App's isle
- **AND** the work token is not sent

#### Scenario: The overlap is shown
- **WHEN** the owner runs `agent-credentials-broker checkout-route show CHECKOUT` for that checkout
- **THEN** the output names `githubApps.bot` and says that it overrides `githubIdentities.work`

### Requirement: Explicit App Git does not use netrc credentials
For a granted HTTPS repository, with or without `.git`, `github-app run NAME SET -- git` SHALL authenticate with the selected App installation token or stop. Netrc credentials SHALL NOT authenticate the request. The broker SHALL check that the Git on `PATH` supports proactive authentication before it requests a token.

#### Scenario: The user's netrc also grants access
- **WHEN** a granted repository has a matching machine or default netrc entry and an agent runs `github-app run bot default -- git fetch origin`
- **THEN** the server receives only the App credential

#### Scenario: Git cannot isolate netrc authentication
- **WHEN** the Git on `PATH` does not support proactive authentication
- **THEN** the command exits 64 with `GitHub App Git commands require Git with http.proactiveAuth support.`
- **AND** no token is requested and the requested Git subcommand does not run

### Requirement: Explicit App commands give Git only the App's credential
Direct App Git SHALL use only the selected App and permission set for HTTPS credentials, also outside the routed Git directory, and SHALL run the requested subcommand once with its original arguments. Git that the App's `gh` starts to fetch, pull, push, or clone SHALL authenticate with the App token that `gh` received. Neither SHALL consult a system or desktop credential helper.

#### Scenario: App gh starts Git
- **WHEN** `github-app run NAME SET -- gh pr checkout 7` starts Git to fetch a repository
- **THEN** Git authenticates with the App token through the helper that `gh` adds

#### Scenario: App Git starts outside the checkout route
- **WHEN** an explicit App command starts a clone or fetch and the system Git config defines a helper
- **THEN** Git receives the selected App credential for a granted URL, or stops for an ungranted URL, without consulting the system helper

#### Scenario: Git runs in another checkout
- **WHEN** Git's global options or environment select a checkout other than the caller's
- **THEN** the requested subcommand runs with the original arguments in Git's effective checkout

#### Scenario: Direct App Git with a global option
- **WHEN** an agent runs `github-app run bot default -- git --no-pager log -1` or `github-app run bot default -- git --version`
- **THEN** Git runs the requested command once
