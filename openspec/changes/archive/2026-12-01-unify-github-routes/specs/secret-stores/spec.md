## MODIFIED Requirements

### Requirement: Routes select credentials by name
A route in `config.json` SHALL name its credential by credential name. The broker SHALL reject a `config.json` in which a route names a credential that no isle maps. An operation SHALL behave the same whichever store supplied its credential. An operation whose credential is in a locked isle SHALL exit with code 75.

#### Scenario: A route uses a credential from an unlocked isle
- **WHEN** `githubIdentities.LOGIN.credential` is `github.daily`, it is the only route, the isle that maps it is unlocked, and a user runs `agent-credentials-broker identity`
- **THEN** the broker uses the value that the isle supplied for `github.daily`

#### Scenario: The credential's isle is locked
- **WHEN** `githubIdentities.LOGIN.credential` is `github.daily`, it is the only route, the isle `keeper/personal` that maps it is locked, another isle is unlocked, and a user runs `agent-credentials-broker identity`
- **THEN** the command exits with code 75

#### Scenario: A route names a credential that no isle maps
- **WHEN** `githubIdentities.LOGIN.signingCredential` is `git.signing` and no isle maps `git.signing`
- **THEN** the broker rejects `config.json` and offers no unlock method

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
- **WHEN** `keeper/personal` maps `githubIdentities.LOGIN.credential`, `keeper/personal` is locked, and an agent runs `gh api user` in a checkout that `githubIdentities.LOGIN.gitCredentialRepositories` grants
- **THEN** the command exits with code 75
- **AND** standard error names `keeper/personal`
