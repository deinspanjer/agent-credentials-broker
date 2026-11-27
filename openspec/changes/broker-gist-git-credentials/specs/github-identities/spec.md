# GitHub identities delta

## ADDED Requirements

### Requirement: One GitHub identity can grant Git access to the gist host
`githubIdentity` and each `githubIdentities` entry SHALL accept the optional boolean `gistGitCredential`. At most one identity SHALL set it to `true`. For HTTPS requests to `gist.github.com`, the Git helper SHALL return only that identity's token, with username `x-access-token`, even when Git sends no path. Without a grant or an active lease for that credential, the helper SHALL return `quit=true` with no token.

#### Scenario: The gist clone supplies only the host
- **WHEN** `githubIdentity.gistGitCredential` is `true`, its isle is unlocked, and Git requests credentials for `https://gist.github.com` without a path
- **THEN** Git receives the `githubIdentity` token and username `x-access-token`

#### Scenario: The grant is not configured
- **WHEN** no identity has opted in and Git requests a gist credential
- **THEN** the helper returns `quit=true` without a token

#### Scenario: Another isle stays unlocked
- **WHEN** `githubIdentities.example.gistGitCredential` is `true`, that identity's isle is locked, and `githubIdentity` is unlocked
- **THEN** the helper returns `quit=true` without a token and names the locked isle on standard error

#### Scenario: Two identities opt in
- **WHEN** two identities set `gistGitCredential` to `true`
- **THEN** the broker rejects the config without choosing either identity
