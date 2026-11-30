# Design

## Context

See proposal.md, Why. Today `config.json` has three GitHub route shapes:

- `githubIdentity`: `credential`, `login`, exact `OWNER/REPO` grants whose owner is `login`, `gistGitCredential`. Its remotes sign with the top-level `gitSigningCredential` and `gitSigningKey`, which default to `~/.ssh/agent_credentials_broker_signing`.
- `githubIdentities.NAME`: the same keys plus `owner`, which defaults to `login` and must be the owner of every grant, `OWNER/*` wildcards, and a `signingCredential` and `signingKey` pair.
- `githubUpstream`: `credential`, a classic token; `repositories`; `gistGitCredential`. It acts as `githubIdentity.login` and requires `githubIdentity`.

`tools/checkout-route.mjs` mirrors the first two: it skips wildcards for `githubIdentity` and checks `owner` for the others.

## Goals / Non-Goals

**Goals:**

- One GitHub route shape, so the broker, its documentation, and a setup program each handle one case.
- Any route can hold a classic token for upstream writes and act as its own login.
- The extension point for a second provider route shape stays the same: a top-level key per provider route.

**Non-Goals:**

- Changes to `githubApps`, `bitbucketGit`, or `bitbucketRead`.
- Reading an older `config.json`.

## Decisions

### One route shape under `githubIdentities`

Every GitHub route is `githubIdentities.NAME`. The key name stays, because every other part of the broker already calls a route's account its identity, and `identity NAME` already names entries of this object.

| Key | Type | Meaning |
| --- | --- | --- |
| `login` | string | The account that `credential` belongs to. Required. |
| `credential` | string | A mapped credential that holds a fine-grained token. Required. |
| `gitRepositories` | string list | `OWNER/REPO` or `OWNER/*` grants that `remote-head` may read. |
| `gitCredentialRepositories` | string list | `OWNER/REPO` or `OWNER/*` grants for which Git and routed `gh` receive `credential`. |
| `upstreamCredential` | string | Optional. The route's one classic token: `public_repo`, plus `gist` when `gistGitCredential` is `"upstreamCredential"`, and optionally `notifications`. It serves `gh-agent upstream` and, when chosen, the gist grant. |
| `upstreamRepositories` | string list | Optional, only with `upstreamCredential`. Public `OWNER/REPO` targets. Without the key, any public repository that `gitCredentialRepositories` does not grant. An empty list allows none. |
| `gistGitCredential` | `"credential"` or `"upstreamCredential"` | Optional. Names which of the route's own tokens the Git helper releases for requests to `gist.github.com`. `"upstreamCredential"` requires `upstreamCredential`. |
| `signingCredential`, `signingKey` | string, path | Optional pair. The route's signer. |

Alternative weighed: keep `githubIdentity` as the default route beside named ones. It keeps two shapes and two grant rules, which is what this change removes.

### Grants name their owners, so `owner` goes

A grant already holds its owner as its first half. `owner` only restated it and limited a route to one owner. Without it, a route for a login can grant `LOGIN/*` and `EXAMPLE-ORG/*` with one token, which a fine-grained token can serve when its resource owner allows it. The grant forms stay `OWNER/REPO` and `OWNER/*`. A broader pattern, such as `*/*` or `OWNER/api-*`, stays invalid. The overlap rules are unchanged: at most one route grants a repository in each list, and a `githubApps` repository may fall under a route's `OWNER/*` but not under an exact grant.

The wildcard ban on the unnamed route came with the first commit and has no recorded reason, and a named route already allowed `OWNER/*`. The owner approved dropping it on 2026-11-29.

### The classic token belongs to a route

`githubUpstream` becomes a route's `upstreamCredential`. The rules move with it:

- **Its own account.** An upstream write confirms that the token belongs to the route's `login`, and an edit confirms that the route's `login` wrote the item. `--head LOGIN:BRANCH` names a branch of the route's `login`.
- **Its own grants go through the daily token.** A target that the route's `gitCredentialRepositories` grant is refused with exit 77 before any provider call: routed `gh` serves it with the daily token. The old rule, a repository owned by someone other than the login, came from the unnamed route's grants being exactly the login's repositories. The new rule states the purpose directly.
- **One token, scopes unchanged.** The route's one classic token serves its upstream writes and, when the gist grant names it, gist Git, so a user never needs a second classic token. `public_repo` is required, `notifications` is optional, `gist` is allowed only when `gistGitCredential` is `"upstreamCredential"`, and any other scope is refused.
- **Equal values refused per route.** At unlock, a route's classic token must not equal the same route's daily token. This is the existing equal-value check, run once per route.
- **Roles.** A classic token is its route's alone: its name and locator conflict with every other role, including another route's classic token.

GitHub documents that only a classic token can write to a public repository whose owner the user is not a member of ([fine-grained token limitations](https://docs.github.com/en/authentication/keeping-your-account-and-data-secure/managing-your-personal-access-tokens#fine-grained-personal-access-tokens-limitations)), so any login may need one. The owner approved the per-route token on 2026-11-29.

### The gist grant names one of the route's tokens

`gistGitCredential` is `"credential"` or `"upstreamCredential"`: the name of the route key whose token the Git helper releases for an HTTPS request to `gist.github.com`, with the route's `login` as the user name. Absent means no gist grant. At most one route sets it. Each request releases that one token; a refusal at either check or at GitHub ends the request, and the broker never tries the route's other token.

- **`"credential"`** releases the route's daily fine-grained token exactly as the Git helper releases it for the route's repository grants, and as it releases an identity's token for today's gist grant (`serveGitCredential` in `git_credential.go`). Those checks are: the configuration grants the target, which for the gist host is the grant alone because Git may omit the path; the token's isle holds an active lease, bound to the current configuration, with a non-empty value, else `quit=true` with the locked-isle diagnostic (exit 75); and the value has at most 32,000 bytes and no NUL, CR, or LF, else `quit=true` with no token. The user name is the route's `login`, as today's gist grant sends, where a repository grant sends `x-access-token`. The broker makes no provider call, checks no token format, and adds no other check. GitHub enforces the token's Gists permission and the gist's ownership at the push, and a refusal there ends the request.
- **`"upstreamCredential"`** requires `upstreamCredential` and releases that classic token after the existing checks: the `ghp_` format, then one `GET /user` that reports the route's `login` and the scopes `public_repo` and `gist`, optionally `notifications`, and no other. The same token serves the route's upstream writes, so a user never needs a second classic token.

A string naming the key was chosen over a boolean with a second key for the token, because one value states both that the grant exists and which token it releases, and an invalid pair cannot be written. A boolean that always meant the classic token would rule out the fine-grained token, which GitHub's documentation does not rule out.

**Why the daily-token grant stays.** What GitHub documents and what the 2026-11-27 record shows:

- Fine-grained tokens have a **Gists** user permission, with write access, documented for the REST endpoints that create, edit, and delete gists ([permissions required for fine-grained tokens, "Gists"](https://docs.github.com/en/rest/authentication/permissions-required-for-fine-grained-personal-access-tokens#user-permissions-for-gists); [URL parameter `gists`](https://docs.github.com/en/authentication/keeping-your-account-and-data-secure/managing-your-personal-access-tokens#pre-filling-fine-grained-personal-access-token-details-using-url-parameters)).
- GitHub's list of fine-grained token limitations names public repositories of other owners, outside collaborators, several organizations, Packages, the Checks API, and user-owned Projects. It does not name gists ([limitations](https://docs.github.com/en/authentication/keeping-your-account-and-data-secure/managing-your-personal-access-tokens#fine-grained-personal-access-tokens-limitations)).
- No GitHub page found says whether the Gists permission covers Git over HTTPS to `gist.github.com`, in either direction. Gists are Git repositories that can be cloned and pushed over HTTPS ([forking and cloning gists](https://docs.github.com/en/get-started/writing-on-github/editing-and-sharing-content-with-gists/forking-and-cloning-gists)).
- The project's record of 2026-11-27 is one sentence in `docs/design.md` ("the fine-grained token was refused for an owned gist") and the commit message of the upstream gist change ("when the daily token cannot push to a gist"). It records no status code, no message, and the token's permissions. The live check written for the daily-token path was never marked done and was later dropped as superseded; the live check that passed used the classic token.

The cause of that refusal is therefore undetermined: the token may have lacked the Gists permission, or GitHub may not accept fine-grained tokens for gist Git, and the record cannot tell these apart. The grant stays as a choice, and a refusal ends the request as for any token.

### A route name only when several routes exist

`identity [NAME]` and `gh-agent upstream ... [--route NAME]`, which the owner approved on 2026-11-30, select the only route when `githubIdentities` has one, and need `NAME` when it has more. A missing name with several routes exits 64 with a fixed usage line. An unknown name exits 77, as `identity NAME` does today. `--route` follows the other `gh-agent upstream` flags: it takes its value as the next argument and may appear once, anywhere among the flags.

Alternative weighed: infer the route for an upstream write from the target. Any route's classic token could write to a public repository, so the target cannot choose the account that posts.

### Each route names its signer

`gitSigningCredential` and `gitSigningKey` signed for the unnamed route only. With that route gone, a route signs with its own `signingCredential` and `signingKey` pair, both required together, or leaves signing to the checkout. Routes that name the same pair share one signer. A credential with two key paths, or a key path with two credentials, is invalid. The default key path goes: a route names its key. `signing-status` prints one `{ signingKey, signingState }` per configured signer, and `signing-agent` requires `PUBLIC_KEY`, which `broker-ssh-keygen` always passes.

This removes the personal and work split in the credential roles. The owner approved it on 2026-11-30.

### Credential roles

The role matrix in `docs/design.md` becomes:

| Role | GH route | GH upstream | App key | BB Git | BB read | Signer |
| --- | --- | --- | --- | --- | --- | --- |
| GH route | Account | No | No | No | No | No |
| GH upstream | No | Self | No | No | No | No |
| App key | No | No | Self | No | No | No |
| BB Git | No | No | No | Self | Account | No |
| BB read | No | No | No | Account | Self | No |
| Signer | No | No | No | No | No | Key |

`Account` allows routes with the same login, or the same Bitbucket account, to share a binding. `Self` allows no sharing between two instances of the role. `Key` allows routes that name the same signing pair to share it.

### Checkout routing reads one shape

`tools/checkout-route.mjs` builds its grants from `githubIdentities` only. Every route accepts `OWNER/*`, and no grant carries an `owner`. A shell routed to the route with the gist grant sets `http.https://gist.github.com/.proactiveAuth` to `basic`, as the personal shell does today when `githubUpstream` has the grant.

## Risks / Trade-offs

- **Every existing GitHub configuration breaks.** → `config-check` names the unknown setting, and the reference shows the new shape. The broker is prerelease, and carrying the old shapes would keep the three-way rules this change removes.
- **A route for one login can grant an organization's repositories.** → That was already possible with a named route and `owner`. The token's own resource owner and permissions still decide what GitHub allows.
- **Permission patterns for `gh-agent upstream` change with a second route.** → The command form with one route is unchanged.

## Migration Plan

No automatic migration. Rewrite `config.json`: move `githubIdentity` to `githubIdentities.NAME`, drop `owner`, move `githubUpstream.credential` and `repositories` to the route's `upstreamCredential` and `upstreamRepositories`, set `gistGitCredential` to `"credential"` where an identity had the gist grant or to `"upstreamCredential"` where `githubUpstream` had it, and move `gitSigningCredential` and `gitSigningKey` to the route's `signingCredential` and `signingKey`. Lock every isle before the edit, then unlock: the bindings change.

## Open Questions

None.
