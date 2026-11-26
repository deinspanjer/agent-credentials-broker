# provider-clis Specification

## Purpose
Defines how the GitHub CLI and the Bitbucket CLI run in a routed agent shell with the broker's credentials: which credential a command gets, when a command is refused, and how the owner's own CLI setup stays apart.

## Requirements

### Requirement: gh and bkt use the identity that grants the target repository
In a routed agent shell, `gh` and `bkt` SHALL run the real GitHub CLI or Bitbucket CLI with the credential that the credential helper would return to Git for the target repository: the `githubApps` route whose `repositories` lists it, else the GitHub identity whose `gitCredentialRepositories` grants it, or `bitbucketGit`. The CLI SHALL receive no other credential. Every subcommand SHALL be available except those in "gh and bkt leave the owner's own setup unchanged".

#### Scenario: A pull request in an organization's repository
- **WHEN** `githubIdentities.work.gitCredentialRepositories` lists `EXAMPLE-ORG/*`, its isle is unlocked, and an agent runs `gh pr create --title 'Title' --body 'Body'` on a pushed branch in a routed checkout whose `origin` is `EXAMPLE-ORG/REPO`
- **THEN** GitHub creates the pull request in `EXAMPLE-ORG/REPO` as `YOUR_WORK_LOGIN`
- **AND** no desktop approval or 1Password prompt appears

#### Scenario: Reading and commenting in a personal repository
- **WHEN** `githubIdentity.gitCredentialRepositories` lists `YOUR_LOGIN/REPO`, its isle is unlocked, and an agent in a routed checkout of that repository runs `gh pr view 7` and then `gh pr comment 7 --body 'Text'`
- **THEN** both commands succeed with the token of `githubIdentity`

#### Scenario: A Bitbucket pull request
- **WHEN** `bitbucketGit.repositories` is `["WORKSPACE/*"]`, its isle is unlocked, and an agent runs `bkt pr list` and then `bkt pr create --title 'Title' --target main` in a routed checkout whose `origin` is `WORKSPACE/REPO`
- **THEN** both commands act on `WORKSPACE/REPO` with the API token of `bitbucketGit`

#### Scenario: A credential in the inherited environment
- **WHEN** the agent shell's environment sets `GH_TOKEN` or `BKT_TOKEN` to another value, and an agent runs `gh` or `bkt` in a routed checkout
- **THEN** the CLI uses the broker's credential and never the inherited value

#### Scenario: A pull request in an App repository under a work wildcard
- **WHEN** `githubIdentities.work.gitCredentialRepositories` lists `EXAMPLE-ORG/*`, `githubApps.bot.repositories` lists `EXAMPLE-ORG/REPO`, both isles are unlocked, and an agent runs `gh pr list` in a routed checkout whose `origin` is `EXAMPLE-ORG/REPO`
- **THEN** the command runs with the `default`-set token of `githubApps.bot`
- **AND** the work token is not used

### Requirement: The target repository comes from the command or the checkout
The target SHALL be the repository that the command names with `--repo` or `-R` for `gh`, or `--workspace` and `--repo` for `bkt`. Without one, it SHALL be the checkout's routed remote on that host, and the CLI SHALL act on that repository. When the checkout has several routed remotes on that host for different repositories, a command that names none SHALL exit with code 64 and say to add `--repo`.

#### Scenario: A named repository
- **WHEN** an agent in a routed checkout of `YOUR_LOGIN/REPO` runs `gh issue list --repo EXAMPLE-ORG/OTHER` and `githubIdentities.work` grants `EXAMPLE-ORG/OTHER`
- **THEN** the command uses the token of `githubIdentities.work`

#### Scenario: An unrouted remote beside a routed one
- **WHEN** a routed checkout has `origin` on the granted `YOUR_LOGIN/REPO` and `upstream` on `OTHER_OWNER/REPO`, which no route grants, and an agent runs `gh pr list`
- **THEN** the command lists the pull requests of `YOUR_LOGIN/REPO`

#### Scenario: Two routed repositories on one host
- **WHEN** a routed checkout has `origin` on `EXAMPLE-ORG/REPO` and `mirror` on `EXAMPLE-ORG/OTHER`, both granted, and an agent runs `gh pr list`
- **THEN** the command exits with code 64, and standard error says to add `--repo`

### Requirement: A target that no grant covers is refused
When no route grants the target repository, `gh` and `bkt` SHALL exit with code 77 before the real CLI starts. For `gh` and a repository whose owner is not the `githubIdentity` login, the message SHALL name `gh-agent upstream`. The same SHALL hold when the working directory is a checkout that is not routed, or when no target can be found.

#### Scenario: Another owner's public repository
- **WHEN** an agent in a routed checkout runs `gh pr create --repo OTHER_OWNER/REPO --title 'Title' --body 'Body'`
- **THEN** the command exits with code 77, and standard error names `gh-agent upstream`
- **AND** no request reaches GitHub

#### Scenario: A Bitbucket workspace that is not granted
- **WHEN** `bitbucketGit.repositories` is `["WORKSPACE/*"]` and an agent in a routed checkout runs `bkt pr list --workspace OTHER_WORKSPACE --repo REPO`
- **THEN** the command exits with code 77

#### Scenario: A command after cd into an unrouted checkout
- **WHEN** an agent shell started in a routed checkout runs `cd /path/to/unrouted-checkout && gh pr list`
- **THEN** the command exits with code 77
- **AND** the owner's own `gh` login is not used

### Requirement: A locked isle stops gh and bkt
When the isle that maps the selected credential is locked or expired, `gh` and `bkt` SHALL exit with code 75 before the real CLI starts. Standard error SHALL name the isle as `TYPE/NAME` and say to unlock it in Work Status. No other credential SHALL be used.

#### Scenario: The work isle is locked
- **WHEN** `keeper/work` maps the Bitbucket credential, `keeper/work` is locked, `keeper/personal` is unlocked, and an agent runs `bkt pr list` in a routed checkout of `WORKSPACE/REPO`
- **THEN** the command exits with code 75, and standard error names `keeper/work`
- **AND** the Bitbucket CLI does not start, and its own Keychain login is not read

### Requirement: A stopped broker stops gh and bkt
When `gh` or `bkt` in a routed shell cannot reach the broker daemon, it SHALL exit with code 69 before the real CLI starts. Standard error SHALL say that the broker is not running and SHALL name no isle.

#### Scenario: The daemon is stopped
- **WHEN** no `agent-credentials-broker serve` process runs and an agent runs `gh pr list` in a routed checkout
- **THEN** the command exits with code 69
- **AND** the owner's own `gh` login is not used

### Requirement: A gh or bkt shell function does not run in a routed shell
In a routed agent shell that runs `sh`, `bash`, `zsh`, `dash`, or `ksh`, the commands `gh` and `bkt` SHALL reach the broker even when the shell's startup files define a shell function of that name, such as the one that `op plugin init gh` installs. Other agent shells and the owner's terminal SHALL keep their functions.

#### Scenario: The 1Password plugin function
- **WHEN** `~/.zshenv` defines a `gh` function that runs `op plugin run -- gh`, the agent shell is `zsh`, and an agent runs `gh pr list` in a routed checkout
- **THEN** the command uses the broker's credential
- **AND** `op` does not run, and no 1Password prompt appears

#### Scenario: The owner's terminal
- **WHEN** the owner runs `gh pr list` in the same checkout from a terminal
- **THEN** the owner's `gh` function and login run as before

### Requirement: gh and bkt leave the owner's own setup unchanged
In a routed agent shell, `gh` and `bkt` SHALL use a configuration directory that belongs to the broker and holds no credential. `gh auth` and `bkt auth` SHALL accept only `status`; every other `auth` subcommand SHALL exit with code 64 before the real CLI starts. No command in a routed shell SHALL change the owner's own `gh` login, `bkt` Keychain login, contexts, or global Git configuration. A command that edits the checkout's own Git configuration SHALL work as the real CLI does.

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

### Requirement: The Bitbucket CLI authenticates with the account email
`bkt` SHALL authenticate to Bitbucket Cloud with the Atlassian account email and the API token. The email SHALL be the one in `bitbucketGit.email`; with `openchamber-basic`, it SHALL equal the stored email. When `bitbucketGit` has no `email`, `bkt` SHALL exit with code 77 and name `bitbucketGit.email`, and Git SHALL keep working.

#### Scenario: A raw API token without an email
- **WHEN** `bitbucketGit` has a raw API token and no `email`, and an agent runs `bkt pr list` in a routed checkout of `WORKSPACE/REPO`
- **THEN** the command exits with code 77, and standard error names `bitbucketGit.email`
- **AND** `git fetch` in the same checkout still succeeds

### Requirement: A gh or bkt command runs once
`gh` and `bkt` SHALL start the real CLI at most once per command and SHALL exit with the CLI's exit code. After a failure or a denial, the broker SHALL NOT run the command again with the same or another credential.

#### Scenario: GitHub denies a write
- **WHEN** the work token lacks pull-request write permission and an agent runs `gh pr create --title 'Title' --body 'Body'` in a routed checkout of `EXAMPLE-ORG/REPO`
- **THEN** the command exits with the GitHub CLI's non-zero exit code
- **AND** no second attempt is made, with this or any other credential

### Requirement: Routed gh auth status does not display its token
Routed `gh auth status` SHALL continue to run without an option to display the token. If the command uses `--show-token` or `-t` in any form accepted by `gh`, it SHALL exit 64 and print `agent-credentials-broker: gh auth status cannot display the token.` before requesting a credential or starting `gh`.

#### Scenario: A clustered shorthand requests the token
- **WHEN** an agent runs `gh auth status -at` in a routed shell
- **THEN** the wrapper refuses with the fixed diagnostic and no credential is requested

#### Scenario: An ordinary status check
- **WHEN** an agent runs `gh auth status --hostname github.com` in a routed checkout with an unlocked isle
- **THEN** the wrapper runs the real CLI with the selected route's token without asking it to show the token

### Requirement: Routed provider CLI Git children keep the route
Git started normally by routed `gh` or `bkt` SHALL use the checked executable and apply the checkout's broker transport settings. For HTTPS credentials, the broker SHALL be the only helper even outside the routed Git directory. It SHALL select the credential by URL, use the matching App route if one grants the repository, and stop on a denial without consulting another helper. Checkout-local non-transport commands SHALL still work.

#### Scenario: A checkout command starts Git
- **WHEN** a routed provider CLI runs a Git child to fetch a branch
- **THEN** the Git child uses the routed checkout's selected broker credential or stops without falling back

#### Scenario: GitHub CLI checks out a pull request from a routed fork
- **WHEN** `gh` adds its own Git helper and the fork remote has a different broker grant from the API target
- **THEN** Git selects the fork remote's broker credential, not the API target's token

#### Scenario: A clone starts outside the route include
- **WHEN** a routed provider CLI clones a granted HTTPS repository and Git has a system credential helper
- **THEN** only the broker's credential for the clone URL can answer Git

#### Scenario: A fetch selects an ungranted fork
- **WHEN** a routed provider CLI starts a Git fetch of an ungranted HTTPS fork
- **THEN** the broker declines the credential request without invoking a desktop helper

### Requirement: Packaged provider commands can obtain Git credentials
When invoked by their installed command names, `gh` and `bkt` SHALL let Git obtain the selected credential from the broker. The same behavior SHALL hold when the broker executable is inside a signed app bundle.

#### Scenario: A packaged provider command fetches an HTTPS repository
- **WHEN** the packaged `gh` or `bkt` command starts Git to fetch a granted repository
- **THEN** Git obtains the credential for the HTTPS repository from the broker
- **AND** the provider CLI runs only once
