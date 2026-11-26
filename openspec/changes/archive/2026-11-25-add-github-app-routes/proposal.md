# Proposal

## Why

The recipes of a repository can act as a GitHub App bot and need that bot's tokens. This broker already holds credentials for agents, so it takes over that job. It holds the App's private key in an isle, mints short-lived installation tokens itself, and hands out only those tokens.

Recipes use `github-app run` only for elevated-permission commands. Everyday Git and `gh` in such a repository run as plain commands in agent shells, so the checkout's default route is the main path to the bot.

## What Changes

- **GitHub App routes.** `githubApps.NAME` names the credential that holds the App's private key, `appId`, an optional `clientId`, `installationId`, exact `OWNER/REPO` repositories of one owner, named permission sets, and the bot's commit identity. The set named `default` is required, and every set must include `metadata: read`. The broker rejects an unknown permission name or level, any organization or account permission, and an App key credential that any other route also names.
- **The key never leaves the daemon.** An unlock fails, and keeps the isle's earlier values and deadline, unless the App key, after surrounding whitespace is trimmed, is one RSA private key in PKCS#1 or PKCS#8 PEM. The broker signs each JWT itself and sends it only to GitHub. No reply, argument, environment, log, or file carries the key or a JWT.
- **The daemon mints and checks each token.** The token is scoped to the route's repositories and the chosen set's permissions. A token whose permissions, repositories, or expiry exceed the request is revoked at once and refused with exit code 77.
- **Default-set tokens are reused.** One cached token per route serves Git and `gh` while at least 15 minutes remain on it.
- **Other sets live for one command.** A non-default set gets a fresh token for each command. The daemon revokes it when that command's connection to the daemon closes. There is no lease ID, no release call, and no timer. The broker adds no approval prompt; the harness's permission prompt on the recipe is the gate.
- **Lock revokes App tokens.** Lock, expiry, and daemon exit revoke every unexpired App token that the daemon minted. A failed revocation is reported with the time the token stays valid.
- **An App's exact repository beats a wildcard identity.** In agent shells, plain `git` and `gh` in a checkout of an App repository use the App's default-set token, even when a named identity grants `OWNER/*`. The checkout's route commits and tags unsigned, as the bot's commit identity, whatever the user's global Git configuration says. `show` and `github-app status` name the overlap.
- **`agent-credentials-broker github-app run NAME SET -- git|gh ...`** runs one Git or `gh` command with that route's token, in any checkout, including an excluded one. Git receives the token only for `https://github.com/` and a granted repository, never over SSH, and commits stay unsigned as the bot.
- **`agent-credentials-broker github-app status NAME`** prints a secret-free JSON diagnostic about the route and its isle, and exits 0 when unlocked and 75 when locked. It is for people; nothing consumes it.

## Decisions that change docs/design.md

- **One identity per repository, except an App repository.** `docs/design.md` and the `github-identities` spec allow at most one identity per repository. An exact App repository may now overlap a named identity's `OWNER/*`, and the App wins.
- **Locking revokes App tokens.** `README.md` and `docs/design.md` say that locking revokes nothing at a provider. After this change, lock, expiry, and daemon exit revoke App installation tokens at GitHub. Stored tokens are unchanged: a lock clears them from memory, and a copy stays valid until it expires or the user revokes it.

No invariant in `AGENTS.md` weakens. Each operation uses one credential that configuration selects before the call. Minting is one POST and revocation is one DELETE, each without redirect or retry. A denied or failed mint ends the operation and never falls back to another identity's token.

## Capabilities

### New Capabilities

- `github-apps`: GitHub App routes: their settings, the App key, token minting and checks, reuse, per-command tokens, revocation, precedence over a wildcard identity, `github-app run`, `github-app status`, and their exit codes.

### Modified Capabilities

- `github-identities`: "A repository selects one identity" lets an exact App repository overlap a named identity's wildcard.
- `provider-clis`: "gh and bkt use the identity that grants the target repository" checks App routes first, as the credential helper does.
- `checkout-routing`: a checkout's App-routed remote routes to the App, counts as its own signer, and commits and tags unsigned as the bot.

## Impact

- **Daemon:** adds App configuration, RS256 signing, minting, validation, caching, and revocation. The Git and CLI credential endpoints select App grants first. The elevated Git helper reads its token from the child environment without contacting the daemon. No new Go module is required.
- **Shell plugin and tools:** `tools/checkout-route.mjs` selects an exact App grant before a wildcard and writes the unsigned bot settings.
- **Configuration:** a new optional `githubApps` key. Because of the unknown-key rule, it can be added only after the older daemon stops.
- **Credentials:** a new kind, a private key that never leaves the daemon. The tokens it mints reach Git and `gh` as the identity tokens do today, scoped to the route's repositories and permissions and to at most one hour.
- **Network:** `POST https://api.github.com/app/installations/ID/access_tokens` per mint and `DELETE https://api.github.com/installation/token` per revocation.
- **State directory:** no new file. The directory name and the extension ID are unchanged.
- **Documentation:** `README.md`, `docs/design.md`, `docs/reference.md`, `docs/usage.md`, and `docs/setup.md`.
- **Other changes:** builds on the existing `checkout-routing`, `github-identities`, and `provider-clis` specs. `request-isle-unlock` applies to App operations unchanged: their locked reply names the isle and the operation `github-app`.
- **Installed users:** upgrading needs one daemon restart, which ends the lease.
