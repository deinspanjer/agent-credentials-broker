# Proposal

## Why

The broker routes Git for one GitHub identity, and only to repositories that the identity's own login owns. Work repositories commonly belong to an organization or a Bitbucket Cloud workspace, so such a checkout cannot be routed: agents there still push over SSH through a desktop SSH agent.

Work commits often sign through a desktop signer that asks for approval at the Mac for each commit. An agent working from a phone or a remote session cannot commit until someone at the Mac approves.

## What Changes

- **Named GitHub identities.** A new optional `githubIdentities` object adds identities beside `githubIdentity`. Each names its credential, the login the token belongs to, and one repository `owner`, which may be an organization. Its repository lists accept only that owner. `githubIdentity` keeps its keys and its meaning.
- **Owner and workspace wildcards.** The repository lists of a named identity and of `bitbucketGit` accept `OWNER/*` or `WORKSPACE/*` beside exact entries. Git receives the token itself, so the token's scope is the boundary, and routing stays opt-in per checkout. The `githubIdentity` lists stay exact.
- **One identity per repository.** A repository selects exactly one GitHub identity. The broker rejects a `config.json` that grants a repository twice, including through a wildcard that overlaps another identity's entry for the same owner.
- **The Git credential helper and `remote-head` serve every identity.** Each request uses the credential of the identity that grants the repository. `agent-credentials-broker identity NAME` checks a named identity's token against its login. The broker treats the token as opaque, so the stored token type needs no code change.
- **A Bitbucket Cloud Git route.** A new optional `bitbucketGit` object names a credential and the `WORKSPACE/REPO` values that the credential helper serves over HTTPS. It accepts an Atlassian API token, or the `openchamber-basic` value that `bitbucketRead` already accepts.
- **Checkout routing for organization, workspace, and multi-remote checkouts.** `tools/checkout-route.mjs enable` accepts GitHub remotes of any granted owner and Bitbucket Cloud remotes in every SSH and HTTPS form, including the `ssh.bitbucket.org` host. It accepts several remotes, so a checkout with a GitHub and a Bitbucket remote routes both.
- **A work signing key.** A named identity and `bitbucketGit` accept `signingCredential` and `signingKey`. A routed checkout then signs through the broker with that key, held in its own private agent only while the passphrase's isle is unlocked. The personal key never signs for a work route, and the work key never signs for a `githubIdentity` route. A locked isle fails the commit with no fallback signer. A checkout has exactly one signer. A route without `signingCredential` leaves signing to the checkout, as before.

Every new key is optional. An existing `config.json` and existing routes keep working unchanged.

Not in this change:

- `gh-agent` for work repositories, and pull-request or issue creation on Bitbucket. Both are separate operations with their own credentials.
- An OAuth sign-in flow for any identity.
- Bitbucket Data Center, GitHub Enterprise Server, and GitLab hosts.
- The `bkt` CLI and its own Keychain login.

## Capabilities

### New Capabilities

- `github-identities`: Named GitHub identities, their exact and wildcard grants, how a repository selects one, and the operations that use them.
- `bitbucket-git`: The Bitbucket Cloud Git route: its credential, its repository grant, and what Git receives.

### Modified Capabilities

- `checkout-routing`: `enable` routes GitHub remotes of any configured identity, Bitbucket Cloud remotes, and several remotes in one checkout with one signer.
- `commit-signing`: Each route signs with the signer its grant names. A work route signs with a separate broker-held key; the personal key keeps its existing configuration and serves only `githubIdentity` routes.

## Impact

- **Daemon:** `provider.go` (decoding and validation), `git.go`, `git_credential.go`, `bitbucket.go`, `broker.go` (a signer per signing credential), `signing.go` (the `-f` key path in the signing request), `main.go`, and their tests.
- **Tools:** `tools/checkout-route.mjs`, `tools/check-shell-routes.mjs`, and `test/checkout-route.test.js`. The shell plugin is unchanged.
- **Configuration:** two new optional keys, `githubIdentities` and `bitbucketGit`, each with optional `signingCredential` and `signingKey`. `config.example.json` and a new `testdata/work/config.json`.
- **Documentation:** `docs/reference.md`, `docs/setup.md`, `docs/usage.md`, and `docs/design.md` (credential table, routing, signing, Known limits).
- **Credentials:**
  - Two credentials can be handed to Git, as the daily GitHub token is today: a named identity's GitHub token, for the repositories it grants, and the Bitbucket Git token, for the repositories `bitbucketGit` grants. Configuration selects either before the call.
  - A work signing passphrase is used only by the daemon's own `ssh-add`, as the personal one is. A caller gets signatures from the work agent, never the passphrase or the key.
  - Anyone who can reach the socket can trigger these operations, as with the existing routes. A denial ends the operation. A locked isle stops Git, or the commit, with no fallback to SSH, another token, another signer, or a desktop helper. No existing operation changes its credential or its trigger.
- **User setup:** create a separate work signing key with a passphrase, store the passphrase in the work secret record, and register its public key as a signing key with the work GitHub and Bitbucket accounts.
- **Installed users:** one daemon restart to load the new build, which ends the active lease. Adding a work isle to `config.json` also needs a stop of the older daemon first, because the older build rejects unknown keys.
- **Invariants:** none is weakened. The broker hands a credential to Git for more repositories, under the same rule that governs the daily token today. Wildcards change how a grant is written, not who decides it: `config.json` still owns every grant.
