## MODIFIED Requirements

### Requirement: A target that no grant covers is refused
When no route grants the target repository, `gh` and `bkt` SHALL exit with code 77 before the real CLI starts. For `gh` and a repository whose owner is not the `githubIdentity` login, the message SHALL name `gh-agent upstream` for posts, `gh-agent public` for reads, and `gh-agent public pr checks` for a pull request's CI. The same SHALL hold when the working directory is a checkout that is not routed, or when no target can be found.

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
