## MODIFIED Requirements

### Requirement: The target repository comes from the command or the checkout
The target SHALL be each repository that the command names, as "Every repository that a command names is checked" lists. Without one, it SHALL be the checkout's routed remote on that host, and the CLI SHALL act on that repository. When the checkout has several routed remotes on that host for different repositories, a command that names none SHALL exit with code 64 and say to add `--repo`.

#### Scenario: A named repository
- **WHEN** an agent in a routed checkout of `YOUR_LOGIN/REPO` runs `gh issue list --repo EXAMPLE-ORG/OTHER` and `githubIdentities.work` grants `EXAMPLE-ORG/OTHER`
- **THEN** the command uses the token of `githubIdentities.work`

#### Scenario: A repository argument
- **WHEN** an agent in a routed checkout of `YOUR_LOGIN/REPO` runs `gh repo view EXAMPLE-ORG/OTHER` and `githubIdentities.work` grants `EXAMPLE-ORG/OTHER`
- **THEN** the command uses the token of `githubIdentities.work`

#### Scenario: An unrouted remote beside a routed one
- **WHEN** a routed checkout has `origin` on the granted `YOUR_LOGIN/REPO` and `upstream` on `OTHER_OWNER/REPO`, which no route grants, and an agent runs `gh pr list`
- **THEN** the command lists the pull requests of `YOUR_LOGIN/REPO`

#### Scenario: Two routed repositories on one host
- **WHEN** a routed checkout has `origin` on `EXAMPLE-ORG/REPO` and `mirror` on `EXAMPLE-ORG/OTHER`, both granted, and an agent runs `gh pr list`
- **THEN** the command exits with code 64, and standard error says to add `--repo`

## ADDED Requirements

### Requirement: Every repository that a command names is checked
`gh` and `bkt` SHALL read a repository from `--repo` or `-R`, before or after the subcommand; from a repository argument or option; from a whole argument that is a github.com URL; and from a REST endpoint under `repos/OWNER/REPO` for `gh api` or `repositories/WORKSPACE/REPO` for `bkt api`. Each SHALL pass the grant rules before the real CLI starts. A GraphQL query and other endpoints name no repository. Text that contains a URL names none.

#### Scenario: Forking another owner's repository
- **WHEN** an agent in a routed checkout of `YOUR_LOGIN/REPO` runs `gh repo fork OTHER-OWNER/REPO --clone=false`
- **THEN** the command exits with code 77, and standard error names `gh-agent public` and `gh-agent upstream`
- **AND** the GitHub CLI does not start, and no request reaches GitHub

#### Scenario: A pull request URL
- **WHEN** an agent in a routed checkout of `YOUR_LOGIN/REPO` runs `gh pr view https://github.com/OTHER-OWNER/REPO/pull/7`
- **THEN** the command exits with code 77 before the GitHub CLI starts

#### Scenario: A REST endpoint of another repository
- **WHEN** an agent in a routed checkout of `YOUR_LOGIN/REPO` runs `gh api repos/OTHER-OWNER/REPO/issues`
- **THEN** the command exits with code 77 before the GitHub CLI starts

#### Scenario: A GraphQL query
- **WHEN** an agent in a routed checkout of `YOUR_LOGIN/REPO` runs `gh api graphql -f query='QUERY'`
- **THEN** the command runs with the token that grants `YOUR_LOGIN/REPO`

#### Scenario: A Bitbucket repository argument
- **WHEN** `bitbucketGit.repositories` is `["WORKSPACE/REPO"]` and an agent in a routed checkout of `WORKSPACE/REPO` runs `bkt repo clone OTHER`
- **THEN** the command exits with code 77 before the Bitbucket CLI starts

#### Scenario: A comment that contains a link
- **WHEN** an agent in a routed checkout of `YOUR_LOGIN/REPO` runs `gh pr comment 7 --body 'See https://github.com/OTHER-OWNER/REPO/issues/1'`
- **THEN** the command runs with the token that grants `YOUR_LOGIN/REPO`

### Requirement: A named target never falls back to the checkout
When a command names a repository that no route grants, or one that cannot be read as a single repository on the CLI's host, such as a name without its owner, `gh` and `bkt` SHALL exit with code 77 before the real CLI starts. They SHALL NOT use the checkout's repository or try another credential.

#### Scenario: A repository name without its owner
- **WHEN** an agent in a routed checkout runs `gh repo create NEW-REPO --private`
- **THEN** the command exits with code 77, and no credential is requested

#### Scenario: More arguments than the command accepts
- **WHEN** an agent in a routed checkout of `YOUR_LOGIN/REPO` runs `gh repo view YOUR_LOGIN/REPO EXTRA`
- **THEN** the command exits with code 77, and no credential is requested

### Requirement: A command that uses several repositories needs one credential
When a command uses more than one repository, such as `gh issue transfer 3 OTHER-REPO`, `gh repo sync --source OTHER-REPO`, or a URL argument beside the base repository, every repository SHALL be granted and SHALL select the same credential. Otherwise the command SHALL exit with code 77 before the real CLI starts, and no credential SHALL reach the CLI.

#### Scenario: Two repositories of one identity
- **WHEN** `githubIdentity.gitCredentialRepositories` lists `YOUR_LOGIN/*` and an agent in a routed checkout of `YOUR_LOGIN/REPO` runs `gh issue transfer 3 YOUR_LOGIN/OTHER`
- **THEN** the command runs once with the token of `githubIdentity`

#### Scenario: Repositories of two identities
- **WHEN** `githubIdentities.work` grants `EXAMPLE-ORG/OTHER` and an agent in a routed checkout of `YOUR_LOGIN/REPO` runs `gh issue transfer 3 EXAMPLE-ORG/OTHER`
- **THEN** the command exits with code 77, and standard error says that the named repositories need different credentials

#### Scenario: An ungranted source repository
- **WHEN** an agent in a routed checkout of `YOUR_LOGIN/REPO` runs `gh repo sync YOUR_LOGIN/REPO --source OTHER-OWNER/REPO`
- **THEN** the command exits with code 77 before the GitHub CLI starts
