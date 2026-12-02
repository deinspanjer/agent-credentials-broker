## RENAMED Requirements

- FROM: `### Requirement: A work route can name a signing key`
- TO: `### Requirement: A route can name a signing key`

- FROM: `### Requirement: A work route signs with its own key`
- TO: `### Requirement: A route signs with its own key`

- FROM: `### Requirement: A work key signs only while its isle is unlocked`
- TO: `### Requirement: A signing key signs only while its isle is unlocked`

## MODIFIED Requirements

### Requirement: A route can name a signing key
Each `githubIdentities` entry and `bitbucketGit` SHALL accept `signingCredential`, the credential that holds a key's passphrase, and `signingKey`, the path of that private key on the Mac, absolute or starting with `~/`. Each SHALL be required with the other. The top-level `gitSigningCredential` and `gitSigningKey` SHALL be unknown settings. The broker SHALL reject a `config.json` that breaks a rule of this requirement.

#### Scenario: A signing key without a credential
- **WHEN** `githubIdentities.work` has `signingKey` and no `signingCredential`
- **THEN** the broker rejects `config.json` and offers no unlock method

#### Scenario: A signing credential without a key
- **WHEN** `bitbucketGit` has `signingCredential` and no `signingKey`
- **THEN** the broker rejects `config.json` and offers no unlock method

#### Scenario: The removed top-level signer
- **WHEN** `config.json` holds `gitSigningCredential` or `gitSigningKey`
- **THEN** the broker rejects `config.json` with the unknown-setting diagnostic and offers no unlock method

### Requirement: A route signs with its own key
When the route that grants a checkout's remotes sets `signingCredential`, commits in a new OpenCode shell there SHALL be signed by the broker with the key at `signingKey`, and the route SHALL name that path plus `.pub` as the public key. A leading `~/` SHALL resolve against the user's home directory. When the route does not set `signingCredential`, the route SHALL set no signing settings, and commits SHALL follow the checkout's own Git configuration.

#### Scenario: A routed work checkout with a work key
- **WHEN** `bitbucketGit` has `signingCredential` `work.signing` and `signingKey` `~/.ssh/WORK_SIGNING_KEY`, the checkout's own configuration names `EXAMPLE_SIGNER` as `gpg.ssh.program`, the isle that maps `work.signing` is unlocked, and a user commits in a new OpenCode shell in a checkout routed through `bitbucketGit`
- **THEN** the commit carries a signature that verifies against `~/.ssh/WORK_SIGNING_KEY.pub`
- **AND** `EXAMPLE_SIGNER` is not run, and no prompt appears on the Mac

#### Scenario: A routed work checkout without a work key
- **WHEN** a checkout is routed through `githubIdentities.work`, which has no `signingCredential`, the checkout's own configuration sets `commit.gpgSign` and `gpg.ssh.program` to `EXAMPLE_SIGNER`, and a user commits in a new OpenCode shell there
- **THEN** Git signs the commit with `EXAMPLE_SIGNER`
- **AND** the broker's signing agents are not asked

#### Scenario: The key file does not exist
- **WHEN** `githubIdentities.LOGIN.signingKey` names a file that does not exist and a user commits during a lease in a checkout routed through `githubIdentities.LOGIN`
- **THEN** `git commit` fails and creates no commit
- **AND** `agent-credentials-broker signing-status` reports that signer as `not-loaded`

### Requirement: Each route signs only with its own signer
Each signer SHALL hold only its own key, in its own private agent. A commit in a checkout SHALL be signed only by the signer that the checkout's route names.

#### Scenario: Personal and work commits during one lease
- **WHEN** both signing credentials are unlocked, `githubIdentities.LOGIN` names the signer of `~/.ssh/EXAMPLE_KEY`, `bitbucketGit` names the signer of `~/.ssh/WORK_SIGNING_KEY`, and a user commits in a checkout routed through each
- **THEN** the first commit verifies against `~/.ssh/EXAMPLE_KEY.pub` only
- **AND** the second commit verifies against `~/.ssh/WORK_SIGNING_KEY.pub` only

### Requirement: A signing key signs only while its isle is unlocked
The broker SHALL load a route's signing key into that signer's private agent only while the isle that maps its `signingCredential` is unlocked, with a key lifetime that ends no later than that isle's deadline. Locking, renewing, or expiring that isle SHALL remove the key. While that isle is locked, or when the public key that a route names matches no configured signer, `git commit` SHALL fail, create no commit, and ask no other signer.

#### Scenario: The work isle is locked
- **WHEN** `keeper/work` maps `work.signing`, `keeper/work` is locked, another isle that maps a signing credential is unlocked, and a user commits in a checkout routed through `bitbucketGit` with `signingCredential` `work.signing`
- **THEN** `git commit` fails and creates no commit
- **AND** neither the other signer nor the checkout's own signer signs

#### Scenario: The work isle expires
- **WHEN** `keeper/work` maps `work.signing`, a commit in a work checkout loaded the work key, and `keeper/work` then reaches its deadline
- **THEN** the work signer's private agent no longer holds the work key
- **AND** the next commit there fails until `keeper/work` is unlocked again

#### Scenario: The route names a key that config.json no longer names
- **WHEN** a checkout was routed while `bitbucketGit.signingKey` was `~/.ssh/WORK_SIGNING_KEY`, `config.json` now names another path, and a user commits there during a lease
- **THEN** `git commit` fails and creates no commit

## REMOVED Requirements

### Requirement: The signing key is the one that config.json names
**Reason**: `gitSigningCredential` and `gitSigningKey` signed only for the removed `githubIdentity` route. Each route now names its own `signingCredential` and `signingKey`, with no default key path.
**Migration**: Set `signingCredential` and `signingKey` on the route that replaces `githubIdentity`. A key at `~/.ssh/agent_credentials_broker_signing` needs that path named.

### Requirement: Signing configuration keeps personal and work keys apart
**Reason**: With no personal signer, every signer is a route's pair. Replaced by "A signing credential and a signing key belong to one signer".
**Migration**: None beyond the route's own `signingCredential` and `signingKey`. Routes that name the same pair share one signer.

## ADDED Requirements

### Requirement: A changed signing key takes effect at the next unlock and shell
A change of a route's `signingKey` SHALL take effect at the next unlock or renewal of the isle that maps `signingCredential`, and in a checkout at its next agent shell.

#### Scenario: The key path changes
- **WHEN** a checkout is routed through `githubIdentities.LOGIN`, the owner changes its `signingKey` to `~/.ssh/OTHER_KEY` and renews the isle that holds the signing passphrase, and an agent commits in a new OpenCode shell there
- **THEN** the commit carries a signature that verifies against `~/.ssh/OTHER_KEY.pub`

### Requirement: A signing credential and a signing key belong to one signer
A signer SHALL be the pair of a signing credential and a resolved key path. Routes that name the same pair SHALL share one signer. The broker SHALL reject a `config.json` in which a signing credential appears with two key paths or a key path appears with two signing credentials.

#### Scenario: One key named twice
- **WHEN** `githubIdentities.work` and `bitbucketGit` both name `signingCredential` `work.signing` and `signingKey` `~/.ssh/WORK_SIGNING_KEY`
- **THEN** the broker accepts `config.json`

#### Scenario: One credential with two keys
- **WHEN** `githubIdentities.work` names `signingCredential` `work.signing` with `~/.ssh/WORK_SIGNING_KEY`, and `bitbucketGit` names `work.signing` with `~/.ssh/OTHER_KEY`
- **THEN** the broker rejects `config.json` and offers no unlock method

#### Scenario: One key with two credentials
- **WHEN** `githubIdentities.LOGIN` names `signingCredential` `git.signing` with `~/.ssh/EXAMPLE_KEY`, and `githubIdentities.work` names `work.signing` with `~/.ssh/EXAMPLE_KEY`
- **THEN** the broker rejects `config.json` and offers no unlock method

### Requirement: Signing commands name the signer by its key
`agent-credentials-broker signing-status` SHALL print one entry per configured signer, with its `signingKey` path and its `signingState`: `loaded`, `not-loaded`, or `unavailable`. `agent-credentials-broker signing-agent PUBLIC_KEY` SHALL require the public key path and SHALL exit with code 64 without it.

#### Scenario: Two signers
- **WHEN** two routes name different signing pairs and only one isle that maps a signing credential is unlocked and its key loaded
- **THEN** `signing-status` prints two entries, one `loaded` and one `not-loaded`

#### Scenario: No public key path
- **WHEN** a user runs `agent-credentials-broker signing-agent` with no argument
- **THEN** the command exits with code 64
