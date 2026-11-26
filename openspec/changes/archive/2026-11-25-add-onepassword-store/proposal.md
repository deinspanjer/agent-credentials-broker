# Proposal

## Why

Credentials kept in 1Password, such as a daily fine-grained GitHub token, a classic token for upstream contributions, and a signing passphrase, cannot supply routes. The broker has no 1Password store, only the earlier single-token 1Password route outside the store seam.

## What Changes

- **A `onepassword` store type.** A 1Password isle maps credential names to 1Password secret references, by name or by ID. Like every isle, it unlocks, renews, locks, and expires on its own, and an unlock reads every mapped reference or fails. Routes keep naming credentials and do not change.
- **A Mac unlock without a terminal.** The **1Password** method reads the mapped references through the 1Password desktop app, after the person approves its prompt. It reads any vault that the person can read, including the built-in Private vault, and needs no service account. With several isles, **Unlock all on this Mac** unlocks a Keeper isle and a 1Password isle with one action.
- **A phone unlock with one input.** The optional **service account token** method takes a read-only service account token in Work Status and reads the mapped references with it. 1Password does not let a service account read the built-in Personal, Private, or Employee vault, or the default Shared vault, so this method works only for references in a vault that the service account can read.
- **Each method reads only with its own access.** A reference that one method cannot read fails that unlock. The broker never retries through the other method.
- **Each reference resolves to exactly one value.** A reference that matches no field, more than one item or field, or an empty value fails the unlock. The broker sends each reference as written. Other data in the item, such as a public key or an attachment, is never read.
- **Failures name their cause** in fixed text: a declined desktop prompt, a rejected token, an unmatched reference, a 1Password rate limit, and an input that is not a token.
- **A larger sealed input, for every store.** Work Status seals an input of up to 4,096 bytes, enough for a service account token. Every input method uses the same sealing. The Keeper share link and the Keychain password keep their own forms.
- **BREAKING: the earlier 1Password route is removed.** The top-level `account`, `bootstrap`, and `own` keys, the `unlock-mac` and `unlock-card` commands, the service account token environment variable, and the separate lease without an isle are deleted. A `config.json` that still holds the three keys is rejected. The Mac unlock no longer reads a service account token first.

Not in this change: writing to 1Password, one phone action that unlocks several isles, reading 1Password Environments, and a change to the Keeper or Keychain stores beyond the shared sealed input.

## Credentials and triggers

- No route changes the credential that it uses. A 1Password isle supplies credentials by name, like any other isle.
- The **1Password** method is triggered by whoever selects it in Work Status, and it completes only after a person approves the 1Password desktop prompt on the Mac. The **service account token** method is triggered by whoever submits the token in Work Status, from any device.
- The broker holds a submitted service account token only for the reads of one unlock. The lease holds the mapped values, never the token.
- A failure leaves every isle's values and deadline unchanged. The broker never falls back to another reference, another isle, another method, or a different token.

## Capabilities

### New Capabilities

- `onepassword-store`: The 1Password store: its isle settings, the secret reference form, the desktop and service account methods and the vaults that each can read, and its failure causes.

### Modified Capabilities

- `secret-stores`: "Stores are configured by type" adds `onepassword` beside `keeper` and `keychain`, and rejects the earlier route's keys. "An unlock input travels sealed" states the input size that every input method can carry.
- `onepassword-unlock`: its one requirement, the earlier route's settings, is removed. The 1Password store replaces it.

## Impact

- **Daemon:** a new `onepassword.go` store on the 1Password Go SDK that is already a dependency, its registration in `storeTypes`, and the hybrid sealed-input opener in `stores.go`. `provider.go`, `broker.go`, and `main.go` lose the earlier route, its unlock actions, and the lease without an isle.
- **Service and panel:** `service/main.js` accepts the larger sealed form and drops `/unlock-mac`. `status/seal.js` seals with a wrapped AES key. `status/isles.js` drops the lease without an isle.
- **Configuration:** a new optional `stores.onepassword` key. The keys `account`, `bootstrap`, and `own` are no longer accepted.
- **Documentation:** `docs/reference.md`, `docs/setup.md`, `docs/usage.md`, `docs/design.md`, and `README.md`.
- **Installed users:** a user with the three earlier keys removes them, or moves `account` into a 1Password isle, while the daemon is stopped. The new build needs one daemon restart, which ends the active lease.
