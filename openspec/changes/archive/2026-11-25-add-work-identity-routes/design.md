# Design

## Context

See `proposal.md` for the motivation. What the source does today:

- `provider.go` decodes one `githubIdentity`. `permitsRepo` in `git.go` accepts a repository only when `OWNER` equals `githubIdentity.login`. `serveGitCredential` in `git_credential.go` answers only `protocol=https`, `host=github.com`, and returns `username=x-access-token`. The client side of the helper, `runGitHelper`, passes on only a reply that starts with that username.
- `bitbucket.go` has one route, `bitbucketRead`, a fixed REST read. It already decodes the `openchamber-basic` value and checks its email.
- `tools/checkout-route.mjs` parses only `github.com` remote URLs, routes one remote, rewrites its SSH forms to HTTPS with exact `insteadOf` rules, and writes signing settings whenever `gitSigningCredential` is set.
- The shell plugin adds a route file through `GIT_CONFIG_COUNT`. That is command-scope configuration, which Git reads after the system, global, and repository files.
- Signing: `broker-ssh-keygen -Y sign` asks the daemon for `signing-agent` and runs `/usr/bin/ssh-keygen -U` against the socket it gets back. The request names no key. The daemon keeps one `signer` on the lease of the isle that maps `gitSigningCredential`. It starts a private `ssh-agent` at the first signature and adds `gitSigningKey` with `ssh-add -t` set to the rest of that isle's lease. Clearing the lease kills the agent.

Work remotes appear in several forms: `git@ssh.bitbucket.org:WORKSPACE/REPO`, `git@bitbucket.org:WORKSPACE/REPO`, `ssh://git@ssh.bitbucket.org/WORKSPACE/REPO`, and `git@github.com:EXAMPLE-ORG/REPO`. A user's global Git configuration may rewrite `https://bitbucket.org/` to `ssh://git@ssh.bitbucket.org/`, and may sign every commit with `gpg.format ssh` through a desktop signer. A desktop signer that asks for approval at the Mac for each commit makes an agent that commits from a phone or remote session wait on someone at the Mac.

Constraints: the invariants in `AGENTS.md`.

## Provider facts this design relies on

Checked on 2026-11-25 against the providers' current documentation:

| Fact | Source |
| --- | --- |
| Bitbucket Cloud API tokens are the long-term replacement for app passwords. The former app-passwords page redirects to the API tokens page. | [API tokens](https://support.atlassian.com/bitbucket-cloud/docs/api-tokens/) |
| Git over HTTPS with an API token takes the Bitbucket username, or the static username `x-bitbucket-api-token-auth` or `x-token-auth`, with the token as the password. The REST API takes the Atlassian account email instead. | [Using API tokens](https://support.atlassian.com/bitbucket-cloud/docs/using-api-tokens/) |
| Clone needs `read:repository:bitbucket`. Clone and push need `read:repository:bitbucket` and `write:repository:bitbucket`. Neither scope grants pull requests, which need `read:pullrequest:bitbucket` or `write:pullrequest:bitbucket`. | [Using API tokens](https://support.atlassian.com/bitbucket-cloud/docs/using-api-tokens/), [API token permissions](https://support.atlassian.com/bitbucket-cloud/docs/api-token-permissions/) |
| An API token can be limited to one workspace. | [API tokens](https://support.atlassian.com/bitbucket-cloud/docs/api-tokens/) |
| A GitHub fine-grained token has exactly one resource owner, a user or an organization, and cannot reach several organizations at once. | [Managing your personal access tokens](https://docs.github.com/en/authentication/keeping-your-account-and-data-secure/managing-your-personal-access-tokens) |
| By default an organization requires an owner's approval for each fine-grained token. Until approval, the token reads only public resources. An organization can also block fine-grained tokens or cap their lifetime. | [Setting a personal access token policy for your organization](https://docs.github.com/en/organizations/managing-programmatic-access-to-your-organization/setting-a-personal-access-token-policy-for-your-organization) |
| Git push with a fine-grained token needs the **Contents** write permission on the repository. GitHub's own "Push access to repositories" template grants only `contents:write`. | [Managing your personal access tokens](https://docs.github.com/en/authentication/keeping-your-account-and-data-secure/managing-your-personal-access-tokens) |
| Under SAML single sign-on, a fine-grained token is authorized at creation. A classic token must be authorized afterwards. | [Authorizing a personal access token for use with single sign-on](https://docs.github.com/en/enterprise-cloud@latest/authentication/authenticating-with-single-sign-on/authorizing-a-personal-access-token-for-use-with-single-sign-on) |
| Git signs with an SSH key by running `gpg.ssh.program -Y sign -n git -f KEY`, where `KEY` is `user.signingKey` when that names a file. | [git-config: gpg.ssh.program, user.signingKey](https://git-scm.com/docs/git-config) |

## Goals / Non-Goals

**Goals:**

- A routed work checkout fetches and pushes with credentials chosen in `config.json`, never with the desktop SSH agent.
- A routed work checkout signs commits with a broker-held work key, with no prompt at the Mac, and never with the personal key.
- Another person configures several GitHub identities, one Bitbucket workspace, and their signing keys without editing source.
- Existing `config.json` files and route files keep working unchanged.

**Non-Goals:**

- `gh-agent` reads or posts for work repositories, and any Bitbucket write other than Git push.
- More than one Bitbucket Git credential, or Bitbucket providers other than Bitbucket Cloud.
- Moving `githubIdentity` into `githubIdentities`.
- Wildcards in the `githubIdentity` lists.
- An OAuth sign-in flow for any identity.

## Decisions

### A named identity is a credential, a login, and one owner

```json
{
  "githubIdentities": {
    "work": {
      "credential": "work.github",
      "login": "YOUR_WORK_LOGIN",
      "owner": "EXAMPLE-ORG",
      "gitRepositories": ["EXAMPLE-ORG/*"],
      "gitCredentialRepositories": ["EXAMPLE-ORG/*"],
      "signingCredential": "work.signing",
      "signingKey": "~/.ssh/WORK_SIGNING_KEY"
    }
  }
}
```

- `config` gets `GitHubIdentities map[string]*namedIdentity`. A name follows the isle-name rule: no slash and no control character.
- `owner` defaults to `login`. One owner per identity mirrors the one resource owner of a fine-grained token: a second organization is a second identity with a second token.
- `permitsRepo` takes the owner instead of the login. `githubIdentity` passes its login, so its behavior is unchanged.
- `login` stays required. It is what `identity NAME` checks, and the helper uses it to accept a username that a remote URL carries.

`githubIdentity` stays as it is. It remains the only identity for `gh-agent own`, `githubUpstream`, and the 1Password route, and its signer stays `gitSigningCredential` with `gitSigningKey`. Folding it into the map would make every existing `config.json` change for no new behavior; a later change that moves `gh-agent` to named identities can do that once.

Alternative: allow several owners per identity. A fine-grained token cannot serve them, and a classic token that could is the broad credential the broker keeps out of Git. Rejected.

### A route's GitHub credential is an opaque token

The planned code never inspects a named identity's token. It reads the value from the lease and uses it unchanged in three places:

- The Git credential helper returns it as the password with the username `x-access-token`.
- `remote-head` sends it to Git as `Authorization: Basic` of `x-access-token:TOKEN`.
- `identity NAME` sends it to `GET /user` as `Authorization: Bearer TOKEN` and compares the returned login, case-insensitively, with the entry's `login`.

No path checks a token prefix, a token type, or a scope header. The one scope check in the source belongs to `githubUpstream` and stays there. So any GitHub token stored under the identity's credential name, whether a fine-grained token, a classic token, or an OAuth token, reaches Git and the identity check without a code change. An OAuth token must be obtained outside the broker; this change adds no OAuth flow.

Where the token type still matters:

- **Breadth.** A fine-grained token reaches one owner. A classic or OAuth token with `repo` reaches every repository the account can reach, in every organization. The broker still hands the token out only for repositories that the identity grants, but Git then holds the token itself. With such a token, "one owner per identity" describes the grant, not the token.
- **Organization policy.** An organization can restrict OAuth App access as well as fine-grained tokens. An organization that blocks one may block the other.
- **Git username.** GitHub documents `x-access-token` for app installation tokens. The personal fine-grained token works with it today. That it works for an OAuth token is not verified.
- **Expiry.** The broker does not refresh a token. A token that expires, such as a GitHub App user token, stops Git until the user stores a new value and renews the isle.
- **The identity check** confirms the login only. It does not reveal a token's breadth or its organization approval.

`docs/design.md` keeps "An OAuth App token is never a substitute" for the upstream route. For named identities, the docs recommend a fine-grained token and say that the broker accepts other token types, with the breadth above.

### A repository selects exactly one identity, with or without wildcards

Each list of a named identity accepts exact `OWNER/REPO` entries and the wildcard entry `OWNER/*`, which grants every repository of `OWNER`. `OWNER` is the identity's `owner` in both forms. No other pattern is accepted: `*/*`, `*`, `OWNER/PREFIX*`, and `*/REPO` are rejected. A list may hold the wildcard and exact entries for the same owner; the exact entries are then redundant. The `githubIdentity` lists stay exact.

Owners and repositories compare case-insensitively, as they do today. Validation rejects, within the same kind of list across `githubIdentity` and every entry of `githubIdentities`:

- the same `OWNER/REPO` in two identities, as before, and
- `OWNER/*` in one identity and any entry for the same `OWNER`, exact or wildcard, in another.

With those rules, every repository matches at most one identity per kind of list, so a lookup over all identities finds at most one match. The helper and `remote-head` need no identity argument. The route file needs none either: the same checkout keeps working after `config.json` moves a repository from one identity to another.

Why a wildcard is enough: Git receives the token itself. Once an agent in a routed checkout holds the token, a per-repository list no longer limits which repositories that token reaches. The token's own scope is the boundary, so the docs say to scope it. Routing stays opt-in per checkout: `enable` still names each checkout, and a checkout without a route uses its own configuration.

Alternative: the route file names the identity, and the helper passes it to the daemon. That adds an argument to check and a second place where the binding lives, and the grant lists already decide it. Rejected.

Alternative: longest-match precedence, so an exact entry in one identity overrides a wildcard in another. A repository would then select its identity by a rule the reader must apply across the file. Rejecting the overlap keeps the selection visible in each list. Rejected.

### Bitbucket Git uses the static API-token username

```json
{
  "bitbucketGit": {
    "credential": "work.bitbucket",
    "format": "openchamber-basic",
    "email": "YOUR_WORK_EMAIL",
    "repositories": ["WORKSPACE/*"],
    "signingCredential": "work.signing",
    "signingKey": "~/.ssh/WORK_SIGNING_KEY"
  }
}
```

- The daemon answers `protocol=https`, `host=bitbucket.org`, and a path that `repositories` grants with `username=x-bitbucket-api-token-auth` and the token. The static username keeps the Bitbucket username out of `config.json`, and Bitbucket documents it for Git.
- `repositories` accepts exact `WORKSPACE/REPO` entries and `WORKSPACE/*`, under the pattern rules of the previous section. There is one `bitbucketGit`, so no overlap rule is needed for Bitbucket.
- With `"format": "openchamber-basic"`, the daemon decodes the stored value, checks the email against `bitbucketGit.email`, and hands Git only the token part. The decoding moves out of `bitbucketRequest` into one function that both Bitbucket routes use.
- The helper accepts a request whose username is empty or `x-bitbucket-api-token-auth`, and refuses any other.
- `runGitHelper` accepts a reply that starts with either fixed username.
- `bitbucketGit` and `bitbucketRead` may name the same credential. They are separate grants, as the three GitHub lists are.

The docs name what Git needs: `read:repository:bitbucket` to fetch, plus `write:repository:bitbucket` to push. Because this token is handed to Git, the docs suggest limiting it to the workspace when creating one.

Alternative: SSH transport through a broker-held SSH key in a private agent, as signing works. The key would never leave the agent, but an SSH key reaches every repository that the account reaches, and the broker cannot see which repository an SSH authentication is for. The HTTPS helper sees the repository path and enforces the grant. Rejected for this change.

### The route rewrites every form of a granted remote

`tools/checkout-route.mjs` parses a remote into a host (`github.com` or `bitbucket.org`) and `OWNER/REPO`. It accepts the SSH host `ssh.bitbucket.org` as Bitbucket Cloud. For each named remote, the route file gets:

- A reset and replacement for that remote's `url` and `pushurl` lists. Each replacement is an alias that `url.https://HOST/OWNER/REPO.git.insteadOf` rewrites once to HTTPS. This bypasses a global HTTPS-to-SSH rewrite and leaves unnamed remotes' URLs alone, even when they share a URL with a named remote. A direct `insteadOf` rule on the original URL cannot distinguish those remotes.
- `credential.https://HOST/OWNER/REPO.git.useHttpPath`, then an empty helper followed by the broker helper for that URL. Other repository URLs keep their configured helpers.
- `remote.pushDefault` set to the first named remote.

The rules stay per repository even when the grant is a wildcard: the route rewrites only the remotes it names.

The canonical HTTPS URL drops any user name embedded in the original URL, so Git never sends a username the helper must refuse. The tool asks Git for the effective fetch and push URLs before publishing the file. This also catches Git versions that do not support resetting remote URL lists.

`enable` checks every fetch URL and every explicit push URL before it writes and writes nothing on any refusal. It reads grants from `config.json` with the same rules that the daemon applies, wildcards and overlap rejection included.

### Each route names its signer; the signer is a credential and a key file

A named identity and `bitbucketGit` each accept two optional keys, `signingCredential` and `signingKey`, with the meaning that `gitSigningCredential` and `gitSigningKey` have for `githubIdentity`:

- `signingCredential` names the credential that holds the key's passphrase. Like every route credential, an isle must map it.
- `signingKey` is the private key's path on the Mac, absolute or starting with `~/`. It is required with `signingCredential`; there is no default, because the default path belongs to the personal key. The public key is the same path plus `.pub`.
- Without `signingCredential`, the route writes no signing settings, and the checkout's own signer applies. `signingKey` without `signingCredential` is rejected.

A signer is the pair of credential and resolved key path. Validation rejects:

- a credential that appears with two different key paths, or a key path with two different credentials, across all routes;
- a route pair that shares its credential or its key path with the personal pair, `gitSigningCredential` and the resolved `gitSigningKey` (default included).

So a GitHub work identity and `bitbucketGit` may name the same work signer, and no work route can name the personal key or passphrase.

Why this shape: it is the smallest one that also serves another person. Someone with only Bitbucket adds two keys to `bitbucketGit`. Someone with two organizations under separate key policies gives each identity its own pair. Someone without a work key adds nothing and keeps the checkout's signer. The key names mirror the existing personal keys, so the reference reads the same for both. For a user with both work routes, the cost is the same two lines in two places, and validation makes them agree.

Alternatives:

- **A top-level `gitSigners` map of named signers that routes reference by name.** It avoids repeating the pair, but adds a new object, a name namespace, and a reference check, and the personal signer would still live outside it. Rejected for more shape than the duplication saves.
- **One `workSigning` pair for every non-personal route.** Smallest for a single work setup, but it cannot give two organizations two keys, and it fixes a "work" category in configuration. Rejected.
- **A signer per isle.** Routes name credentials, not isles. Binding a key to an isle would couple routes to store layout. Rejected.
- **The personal key signs work commits too.** It joins personal and work identities in one key, which work policy may forbid. Rejected, and now rejected by validation.

### The daemon selects the signer by the key that Git names

The route file for a signing route sets `commit.gpgSign`, `gpg.format ssh`, `user.signingKey` to the signer's public key path, and `gpg.ssh.program` to `broker-ssh-keygen`. The route file is command-scope configuration, so it overrides the checkout's own signer.

Git runs `broker-ssh-keygen -Y sign -n git -f PUBLIC_KEY`. `broker-ssh-keygen` passes the `-f` path in its `signing-agent` request. The daemon finds the one configured signer whose public key path equals it, personal or work, and answers with that signer's socket only. A path that matches no configured signer gets code 77. A signer whose credential's isle is locked gets code 75. In both cases `ssh-keygen` does not run, `git commit` fails, and no other signer is asked.

Each signer has its own private `ssh-agent` holding only its own key. The lease keeps a map from signing credential to signer instead of one `signer` field, so one isle can hold the personal and a work passphrase and still keep them in separate agents. Lifetime is unchanged per signer: the agent starts at that signer's first signature, `ssh-add -t` is the rest of the lease of the isle that maps the signing credential, and locking, renewing, or expiring that isle kills the agent. The personal `signing-agent` path is the same mechanism with the personal pair, so `gitSigningCredential` and `gitSigningKey` behave as before.

When a successful unlock changes the active config, the broker stops any agent whose signing pair or owning isle no longer matches. Unlock or renew the isle that holds a changed pair before using it. Other active signers stay in place.

`signing-status` keeps reporting the personal signer.

### A checkout has one signer

`enable` resolves the signer of each named remote: the personal pair for a `githubIdentity` remote when `gitSigningCredential` is set, the route's pair for a named identity or `bitbucketGit` when `signingCredential` is set, and "none" otherwise. It refuses, with no route written, a set of remotes that resolves to more than one signer, counting "none" as one. A GitHub organization remote and a Bitbucket remote can share a work signer. A personal and a work remote can share a checkout only if neither route sets a signer.

### Isles stay as they are

No isle code changes. Routes name credentials, and an isle supplies them. A user can map work credentials, the work signing passphrase included, in a separate isle, such as `keeper/work`, which then unlocks, renews, and locks on its own. The docs point out that a Keeper One-Time Share carries every field of its record: a work isle should read a work-only record.

## Risks / Trade-offs

- [Two more credentials can leave the daemon, through Git] → Each is handed out only for the repositories that its grant lists and only for HTTPS Git. The docs name the scopes each token needs. `docs/design.md` adds both to the credential table.
- [A wildcard grants repositories that `config.json` does not list one by one] → The token reaches them anyway once Git holds it. The token's scope is the boundary, and each checkout is still routed by name.
- [A classic or OAuth token under a named identity reaches more than one owner] → The code accepts it, and the docs state the breadth. The recommended token stays a fine-grained one.
- [A stored Bitbucket credential may lack the write scope, or be an app password that the static username does not serve] → Git is denied, and the operation ends. The docs name the scopes Git needs.
- [An organization that requires approval leaves the existing fine-grained token read-only] → `identity NAME` succeeds while a private read or a push fails. The usage docs list that failure and its fix, organization approval.
- [A work commit fails while the work isle is locked] → Intended: no fallback signer. The usage docs name the failure and the fix, unlocking the work isle.
- [A work key that is a copy of the personal key passes validation] → Validation compares paths and credentials, not key material. The setup docs say to generate a separate key.
- [The user's global `insteadOf` could send a routed Bitbucket remote back to SSH] → Git rewrites the per-remote alias once, directly to HTTPS. A fixture test with that global rule pins it.
- [Loading the new build restarts the daemon, which ends the active lease] → The user unlocks again in Work Status.

## Migration Plan

Existing route files stay valid and are not rewritten on upgrade. The next `enable` for a checkout writes the new settings. An earlier build rejects a `config.json` with the new keys.
