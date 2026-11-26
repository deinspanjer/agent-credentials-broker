# Proposal

## Why

Five of the broker's choices were fixed in the source: where checkouts live, where `gh` and Keeper Commander are installed, which SSH key signs, which Keeper region issued a share link, and which GitHub login and 1Password vault the 1Password route uses. A user whose machine differs in any of them hits that choice before the broker works.

## What Changes

- **Checkout routing accepts a checkout at any path.** The grant decides: the remote must point to a repository that the configured login owns and that `githubIdentity.gitCredentialRepositories` lists.
- **The broker finds `gh` and Keeper Commander in either Homebrew location**, `/opt/homebrew/bin` or `/usr/local/bin`. A new optional `tools` key in `config.json` names another absolute path.
- **The signing key path is configurable.** A new optional `gitSigningKey` key names the private key. The default stays `~/.ssh/agent_credentials_broker_signing`.
- **One-Time Share links from every Keeper region unlock the broker**, not only links from `keepersecurity.com`.
- **The 1Password route takes its GitHub login from `githubIdentity.login`** and accepts a secret reference in any vault.
- **`tools/route-snapshot.py` is removed.** It names three fixed checkouts and was written for one migration.

Every new key is optional, so an existing `config.json` keeps working unchanged.

Not in this change: other operating systems, hosts other than github.com, and the lease length.

## Capabilities

### New Capabilities

- `checkout-routing`: Which checkouts can be routed through the broker and what enabling a route requires.
- `external-programs`: How the broker finds the programs that it runs with a credential or to read a store.
- `commit-signing`: Which SSH key the broker signs commits with.
- `keeper-store`: Which One-Time Share links the Keeper store accepts.
- `onepassword-unlock`: Where the 1Password route takes its account, its references, and its GitHub login from.

### Modified Capabilities

None. The project has no specs yet. `add-secret-stores` also introduces `keeper-store`. The two changes add different requirements to it and can be applied in either order.

## Impact

- **Daemon:** `gh_own.go`, `keeper.go`, `signing.go`, `main.go`, `provider.go`, `broker.go`, and their tests.
- **Helper and panel:** `service/keeper-recipient.cjs`. `status/ui.js` and `status/seal.js` also check the share link today. If `add-secret-stores` is applied first, that check is already gone from the panel.
- **Tools:** `tools/checkout-route.mjs` and `test/checkout-route.test.js`. `tools/route-snapshot.py` is deleted.
- **Configuration:** two new optional keys, `tools` and `gitSigningKey`.
- **Documentation:** `docs/reference.md`, `docs/setup.md`, `docs/usage.md`, and the Known limits in `docs/design.md`.
- **Installed users:** one daemon restart to load the new build, which ends the active lease. No edit of `config.json` and no change to existing routes.
- **Credentials:** every operation keeps the credential that it uses today. `tools.gh` chooses the program that receives the daily token, and `config.json` already chooses which credential serves which repository. Who can trigger an operation, and what a denial does, are unchanged.
