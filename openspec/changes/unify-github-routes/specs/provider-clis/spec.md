## MODIFIED Requirements

### Requirement: gh and bkt use the identity that grants the target repository
In a routed agent shell, `gh` and `bkt` SHALL run the real GitHub CLI or Bitbucket CLI with the credential that the credential helper would return to Git for the target repository: the `githubApps` route whose `repositories` lists it, else the `githubIdentities` entry whose `gitCredentialRepositories` grants it, or `bitbucketGit`. The CLI SHALL receive no other credential. Every subcommand SHALL be available except those in "gh and bkt leave the owner's own setup unchanged".

#### Scenario: A pull request in an organization's repository
- **WHEN** `githubIdentities.work.gitCredentialRepositories` lists `EXAMPLE-ORG/*`, its isle is unlocked, and an agent runs `gh pr create --title 'Title' --body 'Body'` on a pushed branch in a routed checkout whose `origin` is `EXAMPLE-ORG/REPO`
- **THEN** GitHub creates the pull request in `EXAMPLE-ORG/REPO` as `YOUR_WORK_LOGIN`
- **AND** no desktop approval or 1Password prompt appears

#### Scenario: Reading and commenting in a personal repository
- **WHEN** `githubIdentities.YOUR_LOGIN.gitCredentialRepositories` lists `YOUR_LOGIN/REPO`, its isle is unlocked, and an agent in a routed checkout of that repository runs `gh pr view 7` and then `gh pr comment 7 --body 'Text'`
- **THEN** both commands succeed with the token of `githubIdentities.YOUR_LOGIN`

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

### Requirement: A target that no grant covers is refused
When no route grants the target repository, `gh` and `bkt` SHALL exit with code 77 before the real CLI starts. For `gh`, the message SHALL name `gh-agent upstream` for posts, `gh-agent public` for reads, and `gh-agent public pr checks` for a pull request's CI. The same SHALL hold when the working directory is a checkout that is not routed, or when no target can be found.

#### Scenario: Another owner's public repository
- **WHEN** an agent in a routed checkout runs `gh pr create --repo OTHER-OWNER/REPO --title 'Title' --body 'Body'`
- **THEN** the command exits with code 77, and standard error names `gh-agent upstream` and `gh-agent public`
- **AND** no request reaches GitHub

#### Scenario: A read in another owner's public repository
- **WHEN** an agent in a routed checkout runs `gh issue view 12 --repo OTHER-OWNER/REPO`
- **THEN** the command exits with code 77, and standard error names `gh-agent public` for reads
- **AND** no request reaches GitHub

#### Scenario: CI of another owner's pull request
- **WHEN** an agent in a routed checkout runs `gh pr checks 7 --repo OTHER-OWNER/REPO`
- **THEN** the command exits with code 77, and standard error names `gh-agent public pr checks NUMBER --repo OWNER/REPO`
- **AND** no request reaches GitHub

#### Scenario: A Bitbucket workspace that is not granted
- **WHEN** `bitbucketGit.repositories` is `["WORKSPACE/*"]` and an agent in a routed checkout runs `bkt pr list --workspace OTHER_WORKSPACE --repo REPO`
- **THEN** the command exits with code 77

#### Scenario: A command after cd into an unrouted checkout
- **WHEN** an agent shell started in a routed checkout runs `cd /path/to/unrouted-checkout && gh pr list`
- **THEN** the command exits with code 77
- **AND** the owner's own `gh` login is not used

### Requirement: A command that uses several repositories needs one credential
When a command uses more than one repository, such as `gh issue transfer 3 OTHER-REPO`, `gh repo sync --source OTHER-REPO`, or a URL argument beside the base repository, every repository SHALL be granted and SHALL select the same credential. Otherwise the command SHALL exit with code 77 before the real CLI starts, and no credential SHALL reach the CLI.

#### Scenario: Two repositories of one identity
- **WHEN** `githubIdentities.YOUR_LOGIN.gitCredentialRepositories` lists `YOUR_LOGIN/*` and an agent in a routed checkout of `YOUR_LOGIN/REPO` runs `gh issue transfer 3 YOUR_LOGIN/OTHER`
- **THEN** the command runs once with the token of `githubIdentities.YOUR_LOGIN`

#### Scenario: Repositories of two identities
- **WHEN** `githubIdentities.work` grants `EXAMPLE-ORG/OTHER` and an agent in a routed checkout of `YOUR_LOGIN/REPO` runs `gh issue transfer 3 EXAMPLE-ORG/OTHER`
- **THEN** the command exits with code 77, and standard error says that the named repositories need different credentials

#### Scenario: An ungranted source repository
- **WHEN** an agent in a routed checkout of `YOUR_LOGIN/REPO` runs `gh repo sync YOUR_LOGIN/REPO --source OTHER-OWNER/REPO`
- **THEN** the command exits with code 77 before the GitHub CLI starts
