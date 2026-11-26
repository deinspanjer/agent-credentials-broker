# Design

## Context

See `proposal.md` for the motivation. The fixed choices, as read from the source:

- `tools/checkout-route.mjs` `configure` rejects a checkout whose Git common directory is outside one fixed source directory or inside one fixed subdirectory of it. The same function already requires the remote to be owned by `githubIdentity.login` and listed in `gitCredentialRepositories`.
- `gh_own.go` runs `/opt/homebrew/bin/gh`. `service/keeper-recipient.cjs` runs `/opt/homebrew/bin/keeper`.
- `main.go` passes `~/.ssh/agent_credentials_broker_signing` to `newSigner` when the daemon starts. `tools/checkout-route.mjs` writes the matching `.pub` path into each route.
- `keeper.go`, `service/keeper-recipient.cjs`, `status/ui.js`, and `status/seal.js` each accept only `keepersecurity.com` in a share link. The helper passes that host to the Keeper SDK.
- `broker.go` uses a fixed GitHub login for a lease from the 1Password route. `provider.go` requires `bootstrap` to name the vault `Private` and `own` to name one fixed vault.

Constraints: the invariants in `AGENTS.md`. Child processes keep a constructed, minimal environment.

## Goals / Non-Goals

**Goals:**

- A person on another Mac configures the broker through `config.json` alone, without editing source.
- Existing Keeper profiles and route files keep working without changes for this change. A legacy 1Password profile that has no `githubIdentity.login` must add it.

**Non-Goals:**

- Linux or Windows.
- GitHub Enterprise hosts.
- A configurable lease length.
- Reworking the 1Password route beyond its three fixed values.

## Decisions

### The grant replaces the path check

Require a Git working tree and a remote granted to the configured login. Git may keep the common directory outside the checkout or give it a name other than `.git`. Escape literal glob characters in the common directory before writing the plugin's Git conditions. Only the suffix for linked worktrees is a pattern. The grant error names `githubIdentity.gitCredentialRepositories`.

The path check was a second guard against checkouts of other accounts. The grant already covers them: such a checkout's remote belongs to another owner, so `enable` fails. A repository of the configured login is granted wherever it is cloned.

Alternative: a configurable list of allowed roots. It adds a key to express what the grant list already expresses. Rejected.

### Programs resolve from `tools`, then from the two Homebrew locations

```json
{ "tools": { "gh": "/usr/local/bin/gh", "keeper": "/Users/EXAMPLE/.local/bin/keeper" } }
```

- `config` gets `Tools map[string]string`. Decoding accepts only the keys `gh` and `keeper`, and only absolute paths.
- One Go function resolves a name: the configured path, else the first that exists of `/opt/homebrew/bin/NAME` and `/usr/local/bin/NAME`, else a fixed error that names the key.
- Resolution runs at unlock, and the lease holds the two results beside the routes. This matches how routes load: a change takes effect at the next unlock or renewal.
- `runGHOwn` receives the resolved path. The Keeper helper receives the resolved path in its input beside the record UID, and rejects a path that is not absolute.
- A missing `gh` does not fail the unlock. `gh-agent own api` fails with the fixed error when it is called.

The two default locations cover Homebrew on both Mac architectures with no configuration. The key covers every other install: Keeper Commander is a Python package, and `pip` or `pipx` puts it under the home directory.

Alternative: search the `PATH`. The daemon and its children run with `PATH=/usr/bin:/bin` on purpose, so that the caller's shell cannot choose the program that receives a token. Rejected.

Alternative: only the two default locations, with no key. It leaves a `pipx` or Nix install with no way to work. Rejected.

### `gitSigningKey` names the private key

- `config` gets `GitSigningKey string`. Empty means `~/.ssh/agent_credentials_broker_signing`. A leading `~/` is expanded. Any other relative path is rejected at decoding.
- The lease holds the resolved path. `newSigner` takes the key path per call, not at daemon start.
- `tools/checkout-route.mjs` reads the same key from `config.json` and writes the path plus `.pub` as `user.signingKey`.

A route file holds the public key path, so a user who changes `gitSigningKey` must run `enable` again for each routed checkout. `docs/reference.md` says so beside the key.

Alternative: keep the fixed path and document it. Rejected because a user may already have a signing key. The default preserves existing routes.

### The share link's host selects the Keeper region

One list of the six hosts in `specs/keeper-store/spec.md` in the Go code that checks the link, and the same list in the helper. The Go pattern anchors the host between `https://` and `/vault/share/#`. The helper passes the link's host to `initializeStorage`.

The six hosts are the share-link allowlist in the spec. The Keeper SDK also lists IL5 for its token format. IL5 is not in the share-link allowlist.

The daemon checks the link before the helper runs, so the helper's own check is a second guard inside a separate process. A Go test feeds the list from the helper's source to keep the two equal.

Keeper Commander selects its region from its own configuration. This change does not touch the Commander method.

If the panel still checks the link when this change is applied, relax that check to the form with any host. The daemon decides the host.

### The 1Password route reads the login from `githubIdentity.login`

- The `load` function for the 1Password route returns the token and the configured login, and fails when `githubIdentity.login` is absent. The broker stores the login beside `token`.
- `fieldIn` checks only the form `op://VAULT/ITEM/FIELD`. The `personalVault` constant is deleted.

The vault check restricted which vault `own` may name. The service account's own vault access is the real limit, and the user configures it in 1Password.

The follow-up change that makes 1Password a store replaces this code. These edits are a few lines and remove a fixed login from the source.

### `tools/route-snapshot.py` is deleted

It prints Git settings for three checkouts with fixed names and was used once. `tools/check-shell-routes.mjs` covers route checks for any checkout.

## Risks / Trade-offs

- [`tools.gh` can name any executable, and that executable receives the daily token] → `config.json` lives in a directory that only the user can write, and it already decides which credential serves which repository. The key adds no new trust.
- [Without the path check, a mistaken `enable` in a checkout of another account is refused only by the grant] → The grant is exact: owner and repository must match. `test/checkout-route.test.js` pins the refusal for a remote of another owner.
- [Two host lists, one in Go and one in the helper] → One test compares them.
- [A changed `gitSigningKey` leaves older routes pointing at the earlier public key] → Git then fails to sign and creates no commit. `docs/reference.md` tells the user to run `enable` again.
- [Loading the new build restarts the daemon, which ends the active lease] → The user unlocks again once.

## Migration Plan

Existing route files stay valid. A 1Password route without `githubIdentity.login` must add it before the next unlock. An earlier build rejects the `tools` and `gitSigningKey` keys, so a rollback removes them from `config.json` first.
