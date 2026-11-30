## MODIFIED Requirements

### Requirement: An isle unlocks through local and input methods
Each store type SHALL define the unlock methods of its isles. A local method needs no input: the daemon reads the store on the Mac. An input method takes one secret that the user submits in Work Status or in the configuration app.

#### Scenario: A local method
- **WHEN** a user unlocks an isle through its local method
- **THEN** Work Status asks for no input

#### Scenario: An input method
- **WHEN** a user selects an input method in Work Status
- **THEN** Work Status shows one input field for that method

#### Scenario: An input method in the app
- **WHEN** a user selects an input method on the app's home screen or in its Unlock step
- **THEN** the app shows one input field for that method

### Requirement: An unlock input travels sealed
The Work Status page and the configuration app SHALL encrypt an unlock input for the running daemon before the input leaves them, and SHALL clear the input field on submit. Every input method SHALL carry an input of 1 to 4,096 bytes of UTF-8. The daemon SHALL reject an input that does not have the form that the method defines, before it contacts the store.

#### Scenario: An input is submitted
- **WHEN** a user submits an input for an input method in Work Status
- **THEN** the request that leaves the page contains ciphertext and no part of the input in plain text
- **AND** the input field is empty

#### Scenario: An input is submitted in the app
- **WHEN** a user submits an input for an input method in the configuration app
- **THEN** the request on the daemon's socket contains ciphertext and no part of the input in plain text
- **AND** the input field is empty

#### Scenario: An input has the wrong form
- **WHEN** a user submits text that does not have the form that the method defines
- **THEN** the unlock fails without a request to the store

#### Scenario: A long input
- **WHEN** a user submits an input of 1,000 bytes for an input method
- **THEN** the store receives the same 1,000 bytes

#### Scenario: An input over the limit
- **WHEN** a user submits an input of more than 4,096 bytes
- **THEN** Work Status shows **This input is too long.**
- **AND** nothing is sent to the daemon

### Requirement: A locked operation names the isle to unlock
When an operation stops because the isle that maps its credential is locked or expired, the broker SHALL print one line on standard error that names that isle as `TYPE/NAME` and says to unlock it in Work Status or in the configuration app. This SHALL hold for Git through the broker's credential helper, a commit through the broker's signer, routed `gh`, `gh-agent`, `remote-head`, and `identity`; the last four SHALL exit with code 75. The line SHALL hold no provider output and no credential value.

#### Scenario: A push while the work isle is locked
- **WHEN** `keeper/work` maps the Bitbucket credential, `keeper/work` is locked, `keeper/personal` is unlocked, and an agent runs `git push` in a checkout routed to `WORKSPACE/REPO`
- **THEN** the push fails, and Git's output includes a line that names `keeper/work`, Work Status, and the configuration app
- **AND** Git receives no token from the broker, and no other credential helper or SSH key is asked

#### Scenario: A commit while the signing isle is locked
- **WHEN** `keeper/work` maps `work.signing`, `keeper/work` is locked, and an agent commits in a checkout routed through `bitbucketGit` with `signingCredential` `work.signing`
- **THEN** `git commit` fails, creates no commit, and its output includes a line that names `keeper/work`

#### Scenario: Routed gh while the personal isle is locked
- **WHEN** `keeper/personal` maps `githubIdentities.LOGIN.credential`, `keeper/personal` is locked, and an agent runs `gh api user` in a checkout that `githubIdentities.LOGIN.gitCredentialRepositories` grants
- **THEN** the command exits with code 75
- **AND** standard error names `keeper/personal`
