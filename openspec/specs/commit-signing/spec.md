# commit-signing Specification

## Purpose
Defines which SSH key the broker uses to sign commits in a routed checkout and how a user chooses that key.

## Requirements

### Requirement: The signing key is the one that config.json names
When `gitSigningCredential` is set, a checkout routed through `githubIdentity` SHALL sign with `gitSigningKey` and use that path plus `.pub` as its public key. A leading `~/` SHALL resolve against the user's home directory. Without `gitSigningKey`, the path SHALL be `~/.ssh/agent_credentials_broker_signing`. Changes SHALL take effect at the next unlock or renewal, and in a checkout at its next agent shell.

#### Scenario: A configured key
- **WHEN** `gitSigningKey` is `~/.ssh/EXAMPLE_KEY`, a user unlocks, and an agent runs `git commit` in a new OpenCode shell in a checkout that `githubIdentity` grants
- **THEN** the commit carries a signature that verifies against `~/.ssh/EXAMPLE_KEY.pub`

#### Scenario: No configured key
- **WHEN** `config.json` has `gitSigningCredential` and no `gitSigningKey`, and a user commits during a lease in a checkout routed through `githubIdentity`
- **THEN** the commit carries a signature that verifies against `~/.ssh/agent_credentials_broker_signing.pub`

#### Scenario: The key file does not exist
- **WHEN** `gitSigningKey` names a file that does not exist and a user commits during a lease in a checkout routed through `githubIdentity`
- **THEN** `git commit` fails and creates no commit
- **AND** `agent-credentials-broker signing-status` prints `not-loaded`

#### Scenario: The key path changes
- **WHEN** a checkout is routed through `githubIdentity`, the owner changes `gitSigningKey` to `~/.ssh/OTHER_KEY` and renews the isle that holds the signing passphrase, and an agent commits in a new OpenCode shell there
- **THEN** the commit carries a signature that verifies against `~/.ssh/OTHER_KEY.pub`

### Requirement: A work route can name a signing key
A named GitHub identity and `bitbucketGit` SHALL accept `signingCredential`, the credential that holds a key's passphrase, and `signingKey`, the path of that private key on the Mac, absolute or starting with `~/`. `signingKey` SHALL be required with `signingCredential`. The broker SHALL reject a `config.json` that breaks a rule of this requirement.

#### Scenario: A signing key without a credential
- **WHEN** `githubIdentities.work` has `signingKey` and no `signingCredential`
- **THEN** the broker rejects `config.json` and offers no unlock method

#### Scenario: A signing credential without a key
- **WHEN** `bitbucketGit` has `signingCredential` and no `signingKey`
- **THEN** the broker rejects `config.json` and offers no unlock method

### Requirement: A work route signs with its own key
When the route that grants a checkout's remotes sets `signingCredential`, commits in a new OpenCode shell there SHALL be signed by the broker with the key at `signingKey`, and the route SHALL name that path plus `.pub` as the public key. When it does not, the route SHALL set no signing settings, and commits SHALL follow the checkout's own Git configuration.

#### Scenario: A routed work checkout with a work key
- **WHEN** `bitbucketGit` has `signingCredential` `work.signing` and `signingKey` `~/.ssh/WORK_SIGNING_KEY`, the checkout's own configuration names `EXAMPLE_SIGNER` as `gpg.ssh.program`, the isle that maps `work.signing` is unlocked, and a user commits in a new OpenCode shell in a checkout routed through `bitbucketGit`
- **THEN** the commit carries a signature that verifies against `~/.ssh/WORK_SIGNING_KEY.pub`
- **AND** `EXAMPLE_SIGNER` is not run, and no prompt appears on the Mac

#### Scenario: A routed work checkout without a work key
- **WHEN** a checkout is routed through `githubIdentities.work`, which has no `signingCredential`, the checkout's own configuration sets `commit.gpgSign` and `gpg.ssh.program` to `EXAMPLE_SIGNER`, and a user commits in a new OpenCode shell there
- **THEN** Git signs the commit with `EXAMPLE_SIGNER`
- **AND** the broker's signing agents are not asked

### Requirement: Signing configuration keeps personal and work keys apart
A signer SHALL be the pair of a signing credential and a resolved key path. The broker SHALL reject a `config.json` in which a signing credential appears with two key paths, a key path appears with two signing credentials, or a route's `signingCredential` or resolved `signingKey` equals `gitSigningCredential` or the resolved `gitSigningKey`.

#### Scenario: A work route names the personal key
- **WHEN** `gitSigningCredential` is `git.signing` and `githubIdentities.work.signingCredential` is `git.signing`, or `githubIdentities.work.signingKey` resolves to the same path as `gitSigningKey`
- **THEN** the broker rejects `config.json` and offers no unlock method

#### Scenario: One work key named twice
- **WHEN** `githubIdentities.work` and `bitbucketGit` both name `signingCredential` `work.signing` and `signingKey` `~/.ssh/WORK_SIGNING_KEY`
- **THEN** the broker accepts `config.json`

#### Scenario: One credential with two keys
- **WHEN** `githubIdentities.work` names `signingCredential` `work.signing` with `~/.ssh/WORK_SIGNING_KEY`, and `bitbucketGit` names `work.signing` with `~/.ssh/OTHER_KEY`
- **THEN** the broker rejects `config.json` and offers no unlock method

### Requirement: Each route signs only with its own signer
Each signer SHALL hold only its own key, in its own private agent. A commit in a checkout routed through `githubIdentity` SHALL NOT be signed with a work key, and a commit in a checkout routed through a named identity or `bitbucketGit` SHALL NOT be signed with the personal key.

#### Scenario: Personal and work commits during one lease
- **WHEN** the personal and the work signing credentials are both unlocked, and a user commits in a checkout routed through `githubIdentity` and in one routed through `bitbucketGit` with a work key
- **THEN** the first commit verifies against the personal public key only
- **AND** the second commit verifies against the work public key only

### Requirement: A work key signs only while its isle is unlocked
The broker SHALL load a route's signing key into that signer's private agent only while the isle that maps its `signingCredential` is unlocked, with a key lifetime that ends no later than that isle's deadline. Locking, renewing, or expiring that isle SHALL remove the key. While that isle is locked, or when the public key that a route names matches no configured signer, `git commit` SHALL fail, create no commit, and ask no other signer.

#### Scenario: The work isle is locked
- **WHEN** `keeper/work` maps `work.signing`, `keeper/work` is locked, the personal signing isle is unlocked, and a user commits in a checkout routed through `bitbucketGit` with `signingCredential` `work.signing`
- **THEN** `git commit` fails and creates no commit
- **AND** neither the personal key nor the checkout's own signer signs

#### Scenario: The work isle expires
- **WHEN** `keeper/work` maps `work.signing`, a commit in a work checkout loaded the work key, and `keeper/work` then reaches its deadline
- **THEN** the work signer's private agent no longer holds the work key
- **AND** the next commit there fails until `keeper/work` is unlocked again

#### Scenario: The route names a key that config.json no longer names
- **WHEN** a checkout was routed while `bitbucketGit.signingKey` was `~/.ssh/WORK_SIGNING_KEY`, `config.json` now names another path, and a user commits there during a lease
- **THEN** `git commit` fails and creates no commit
