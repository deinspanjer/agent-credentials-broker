## MODIFIED Requirements

### Requirement: A locked operation names the isle to unlock
When an operation stops because the isle that maps its credential is locked or expired, the broker SHALL print one line on standard error that names that isle as `TYPE/NAME` and says to unlock it in Work Status. This SHALL hold for Git through the broker's credential helper, a commit through the broker's signer, routed `gh`, `gh-agent`, `remote-head`, and `identity`; the last four SHALL exit with code 75. The line SHALL hold no provider output and no credential value.

#### Scenario: A push while the work isle is locked
- **WHEN** `keeper/work` maps the Bitbucket credential, `keeper/work` is locked, `keeper/personal` is unlocked, and an agent runs `git push` in a checkout routed to `WORKSPACE/REPO`
- **THEN** the push fails, and Git's output includes a line that names `keeper/work` and Work Status
- **AND** Git receives no token from the broker, and no other credential helper or SSH key is asked

#### Scenario: A commit while the signing isle is locked
- **WHEN** `keeper/work` maps `work.signing`, `keeper/work` is locked, and an agent commits in a checkout routed through `bitbucketGit` with `signingCredential` `work.signing`
- **THEN** `git commit` fails, creates no commit, and its output includes a line that names `keeper/work`

#### Scenario: Routed gh while the personal isle is locked
- **WHEN** `keeper/personal` maps `githubIdentity.credential`, `keeper/personal` is locked, and an agent runs `gh api user` in a checkout that `githubIdentity.gitCredentialRepositories` grants
- **THEN** the command exits with code 75
- **AND** standard error names `keeper/personal`

### Requirement: An unreachable broker is not reported as locked
When an operation cannot reach the broker daemon, it SHALL print one line on standard error that says the broker is not running, and SHALL NOT say to unlock an isle. Routed `gh`, `gh-agent`, `remote-head`, and `identity` SHALL exit with code 69. Git through the broker's credential helper SHALL fail without asking another helper, an SSH key, or a terminal prompt.

#### Scenario: The daemon is stopped
- **WHEN** no `agent-credentials-broker serve` process runs and an agent runs `git fetch` in a routed checkout
- **THEN** the fetch fails, and Git's output includes a line that says the broker is not running
- **AND** no SSH connection is made

#### Scenario: Routed gh with the daemon stopped
- **WHEN** no `agent-credentials-broker serve` process runs and an agent runs `gh api user` in a routed checkout
- **THEN** the command exits with code 69, and standard error names no isle
