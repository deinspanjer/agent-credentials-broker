# Spec Delta

## MODIFIED Requirements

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
