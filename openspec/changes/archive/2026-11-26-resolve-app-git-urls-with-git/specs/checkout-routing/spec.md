# Checkout routing delta

## MODIFIED Requirements

### Requirement: Equivalent repository targets use the same grant
A repository grant SHALL match supported HTTPS remote spellings with or without a trailing slash or `.git`, and the supported SSH spellings. Matching SHALL respect provider case rules and treat percent-encoded unreserved characters as their decoded values. A percent-encoded separator in a URL SHALL NOT create a repository path boundary. The HTTPS credential helper SHALL recognize the repository in a Git LFS endpoint path.

#### Scenario: A granted HTTPS remote ends in a slash
- **WHEN** a checkout uses an equivalent HTTPS spelling of a granted repository
- **THEN** the named remote receives the same credential-free route

#### Scenario: Git LFS asks for its endpoint credential
- **WHEN** Git asks for a credential for `OWNER/REPO.git/info/lfs`
- **THEN** the helper applies the grant for `OWNER/REPO`

#### Scenario: A granted repository name has an escaped hyphen
- **WHEN** a checkout's remote is `https://github.com/OWNER/my%2Drepo.git` and the grant lists `OWNER/my-repo`
- **THEN** checkout routing, direct App Git, and Git credential lookup recognize the same grant

#### Scenario: A remote URL has an escaped slash
- **WHEN** a checkout's remote uses `OWNER%2FREPO.git` as a single path segment
- **THEN** checkout routing does not match that URL to the `OWNER/REPO` grant
