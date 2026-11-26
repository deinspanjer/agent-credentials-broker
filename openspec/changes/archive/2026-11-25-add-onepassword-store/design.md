# Design

## Context

See `proposal.md` for the motivation and `specs/onepassword-store/spec.md` for the behavior. The parts of the current code that this design builds on or removes:

- **The seam** in `stores.go`. `storeTypes` maps a store type to a constructor that receives the isle name and its settings with `leaseHours` stripped. An `isle` has `names()`, `methods()`, and `load(ctx, method, input, tools)`. `readIsle` opens the sealed input, calls `load`, and fails the unlock unless every mapped name has a non-empty value. A `storeFailure` from `load` reaches Work Status as is; any other error becomes the method's `Failure`.
- **The sealed input.** `inputOpener` holds a per-daemon RSA-2048 key. `status/seal.js` encrypts the input with RSA-OAEP and SHA-256, which fits at most 190 bytes. `service/main.js` accepts only a sealed string of exactly 344 base64 characters and a request body of at most 4,096 characters.
- **The earlier 1Password route.** `provider.go` holds the top-level `account`, `bootstrap`, and `own` keys, `loadOwn`, `readOwnToken`, and `fieldIn`. On the Mac it read a service account token through the desktop app (`bootstrap`), then the GitHub token through that service account (`own`). `broker.go` holds `legacyLease`, `b.legacy`, `b.load`, the `Token` request field, the `unlock-mac` and `unlock-card` actions, and the rule that a legacy unlock clears every isle. `main.go` holds both commands and the service account token environment variable. `service/main.js` holds `/unlock-mac` and its `macPending` state. `status/isles.js` shows a lease without `isles`. `validateRoutes` lets `githubIdentity` carry only a login for that route.
- **The 1Password Go SDK** `v0.4.1` is already in `go.mod`. `op.NewClient` takes either `WithDesktopAppIntegration(account)` (cgo, through the desktop app's shared library and its approval prompt) or `WithServiceAccountToken(token)`, not both. `Secrets().ResolveAll(refs)` returns one response per reference, with a typed error such as `fieldNotFound`, `itemNotFound`, `vaultNotFound`, `tooManyItems`, `tooManyVaults`, or `tooManyMatchingFields`. The SDK also returns `RateLimitExceededError` and `DesktopSessionExpiredError`.
- **1Password's rules, from its developer documentation** (service accounts, SDK concepts, secret reference syntax):
  - A service account cannot be granted the built-in Personal, Private, or Employee vault, or the default Shared vault. Its vaults and permissions cannot change after creation.
  - Desktop app authentication reads every vault the person can read, including Private, and shows an authorization prompt that the person approves like an app unlock.
  - Secret references are case-insensitive. Each part can be a name or a 26-character ID, and a part with an unsupported character must be an ID. IDs change only when an item moves to another vault.
  - Service accounts have hourly and daily rate limits.
- **A typical item.** The credentials can be concealed fields of one item, in sections, beside data that the broker must ignore, and the item can be in the built-in Private vault.

Constraints: the invariants in `AGENTS.md`, and the decisions in `docs/design.md`. This change weakens none of them.

## Goals / Non-Goals

**Goals:**

- A 1Password store behind the seam, with a Mac method that needs no terminal and no service account, and a phone method that takes one input.
- One sealed-input format for every input method, large enough for a service account token.
- No second 1Password path: the earlier route and its lease are deleted, not kept beside the store.

**Non-Goals:**

- 1Password Connect, the `op` CLI, or 1Password Environments as a source.
- Secret references with query parameters, such as one-time passwords or SSH key formats.
- A combined phone action for several isles. Each isle's input method still unlocks that isle.
- Any change to how the Keeper or Keychain store reads its secrets.

## Decisions

### Configuration shape

```json
{
  "stores": {
    "keeper": { "isles": { "work": { "record": "KEEPER_RECORD_UID", "fields": { "work.bitbucket": "EXACT LABEL" } } } },
    "onepassword": {
      "isles": {
        "personal": {
          "account": "YOUR_ACCOUNT",
          "fields": {
            "personal.daily": "op://VAULT_ID/ITEM_ID/GITHUB_SECTION_ID/DAILY_FIELD_ID",
            "personal.upstream": "op://VAULT_ID/ITEM_ID/GITHUB_SECTION_ID/UPSTREAM_FIELD_ID",
            "personal.signing": "op://VAULT_ID/ITEM_ID/SIGNING_SECTION_ID/PASSPHRASE_FIELD_ID"
          }
        }
      }
    }
  },
  "githubIdentity": { "credential": "personal.daily", "login": "YOUR_LOGIN", "ghRepositories": ["YOUR_LOGIN/EXAMPLE"] },
  "githubUpstream": { "credential": "personal.upstream" },
  "gitSigningCredential": "personal.signing"
}
```

- The store key is `onepassword`. An isle ID's type must start with a letter, so `1password` cannot be a type.
- `account` is the account name shown in the desktop app's sidebar, or its UUID, as `WithDesktopAppIntegration` takes it. It enables the **1Password** method.
- `serviceAccount: true` enables the **service account token** method. It is a boolean like the Keychain store's `touchID`: the token is input, never configuration.
- `fields` values are references, by name or ID. The docs recommend ID-based references: they survive renaming a vault, item, section, or field, and they are exact where names match case-insensitively. No vault or item name appears in source.
- An isle with neither `account` nor `serviceAccount` is rejected, since it could never unlock.

Alternative: a `serviceAccount` reference that the Mac method reads first, as the earlier route did. It would make the Mac unlock depend on a service account that cannot read the Private vault, where the item may be kept. Rejected; see the next decision.

### Each method reads with its own access

The **1Password** method (`desktop`) builds a desktop-integration client for `account` and resolves the mapped references with it. It reads what the person can read, after the desktop app's prompt. It needs no service account.

The **service account token** method (`token`) builds a service-account client with the submitted token and resolves the same references. It reads only the vaults granted to that service account, never the built-in Private, Personal, or Employee vault, or the default Shared vault.

Neither method falls back to the other. A token unlock that cannot read a reference fails with the reference text, and the desktop app is never asked. So the vault decides which methods work:

| References in | **1Password** on the Mac | **service account token** from a phone |
|---|---|---|
| The built-in Private vault | Works | Fails |
| A vault granted to the service account | Works, if the person can also read it | Works |

For a phone unlock, the user moves the item into a vault that the service account reads. The move changes the item's ID, so the references are copied again afterward. The service account token itself may stay in Private: the person copies it from 1Password on the phone.

Alternative: the earlier bootstrap chain on the Mac, where the desktop app reads the service account token and the service account reads the references. Both methods would then read the same vaults, but the Mac unlock could not read Private and would need the service account. Rejected.

Alternative: keep the service account token in a Keychain isle. It adds a second store to the phone path and does not help the Private vault. Rejected.

Alternative: a 1Password item share link, as the phone equivalent of a Keeper One-Time Share. 1Password can share an item by link, for anyone with the link, for one view, with an expiry. But the SDK's `Items().Shares()` API has only `GetAccountPolicy`, `ValidateRecipients`, and `Create`; `op item share` only creates a link; and 1Password documents viewing a shared item only by opening the link in a browser. There is no supported way for a program to redeem one, and parsing the web viewer is unsupported. Share links also exclude file attachments. Rejected.

### The phone path is one paste

The phone flow mirrors the Keeper flow: open the 1Password app on the phone, copy the service account token, and paste it under **Unlock w/ service account token** in Work Status. One input unlocks every mapped credential of the isle.

The difference from Keeper: a One-Time Share link is spent once the broker redeems it, while a service account token stays valid until it is revoked or rotated. The token is read-only and limited to its granted vaults, and it is held only for the reads of one unlock, but a copy left on the phone's clipboard or in another app is a reusable credential. `docs/usage.md` says so and suggests clearing the clipboard.

The broker sends the trimmed token to a short-lived worker over a private pipe, never through arguments or the environment. The SDK takes the token as a Go string and keeps it in its client until a finalizer runs. The worker exits after one batch to release that memory without waiting for garbage collection. The broker and worker overwrite the token byte slices they own. Only mapped values or a fixed error travel back.

### One resolve call per unlock

Each method calls `ResolveAll` once with every mapped reference, in sorted credential-name order. Each response must hold a non-empty secret. Any error or empty value fails the whole unlock, and `readIsle` refuses a partial map. This is one SDK call per unlock, not a promise about the provider's request count or rate limit. Fields of the item that no reference names are never requested.

The isle passes each reference exactly as `config.json` holds it. Validation at configuration load checks only the form: the `op://` prefix, three or four non-empty parts separated by `/`, and no `?`, `#`, or control character. It does not trim or change case. 1Password matches names case-insensitively, so a name-based reference is as exact as 1Password makes it; duplicates fail through the `tooMany*` errors. An ID-based reference is exact.

### Failure causes

`load` maps each cause to a constant `storeFailure`:

| Cause | Detected by | Text |
|---|---|---|
| Desktop app unavailable or declined | `NewClient` or `ResolveAll` fails through desktop integration without a more specific typed result, or returns `DesktopSessionExpiredError` | The 1Password desktop app did not approve. Check its prompt and that Integrate with 1Password SDKs is on. |
| Token rejected | `NewClient` with the token fails | 1Password did not accept the service account token. |
| Reference unmatched or empty | A per-reference parsing, missing, or ambiguous `ResolveReferenceError`, or an empty secret | A 1Password reference in this isle matched no field, more than one, or an empty value. |
| Rate limit | `RateLimitExceededError` | 1Password is limiting requests. Try again later. |
| Input is not a token | The `token` input fails the form check | Paste a 1Password service account token. |
| Anything else | | 1Password could not read this isle. (both methods' `Failure`) |

The isle classifies by error type, variant, and SDK call. It never reads or forwards an SDK message. SDK v0.4.1 does not expose a typed token-rejection error for a read; an unclassified token read gets the fixed default. The SDK may reauthorize an expired desktop session within a `ResolveAll` call. It does not switch to a token, and the broker does not call `ResolveAll` a second time.

### Unlock methods

- `desktop`: local, label `1Password`, offered with `account`, listed first.
- `token`: input, label `service account token`, prompt `1Password service account token`, offered with `"serviceAccount": true`. The isle trims surrounding whitespace and a BOM, as the Keeper share method does for pasted links, then requires the `ops_` prefix and no inner whitespace.

With one isle, the panel's existing rule makes **Unlock w/ 1Password** the main button. With several isles, **Unlock all on this Mac** includes the 1Password isle because it has a local method. No panel layout changes.

### The easy path is one action, with a deadline per isle

**Unlock all on this Mac** already unlocks every locked isle with its local method, in configuration order, with one click and one desktop prompt per 1Password isle. With a Keeper isle and a 1Password isle, that is one action for everything on the Mac.

The isles keep separate deadlines. `add-secret-stores` rejected one shared deadline because clamping cut short an isle opened later. Unlocked together, the two deadlines differ by seconds.

### One sealed-input format for every store

The page seals every input the same way:

```
sealed = base64( RSA-OAEP-SHA256(K)                 256 bytes
               || nonce                             12 bytes
               || AES-256-GCM(K, nonce, input) )    input + 16 bytes
```

`K` is a fresh 32-byte AES key per input. The page generates it with Web Crypto, wraps the raw key with the daemon's RSA key, encrypts the input, and overwrites the raw key and input bytes. The daemon unwraps `K`, opens the input, and clears `K`. The input limit is 4,096 bytes, so a sealed string is 380 to 5,840 base64 characters. The service checks that length and the base64 alphabet, and raises its request body limit to 8,192 characters. The page refuses an input over the limit with **This input is too long.**

Every input method uses this format, so no store special-cases its size. The bare RSA format is no longer accepted. A Work Status page loaded before the rebuild fails its next submit until it reloads, and the daemon restart that ships this change replaces the per-daemon key anyway.

The Keychain isle password keeps its 1-to-190-byte rule, because existing items and `keychain-set` use it. The rule now belongs to the Keychain store, not to the seal.

Alternative: chunk the input across several RSA blocks. Larger output, and no integrity across chunks. Rejected. Alternative: a second, larger format only for 1Password. Two formats to test, for no gain. Rejected.

### The earlier route is deleted

Delete `account`, `bootstrap`, and `own` from `config`, with `loadOwn`, `readOwnToken`, `ownCredential`, and `fieldIn`. Delete `legacyLease`, `b.legacy`, `b.load`, the `Token` field, the `unlock-mac` and `unlock-card` actions, and the legacy branches in `unlock`, `clear`, `status`, `operationRoutes`, and the `identity` action. Delete both commands and the service account token environment variable from `main.go`, `/unlock-mac` and `macPending` from `service/main.js`, and the lease-without-isles branch from `status/isles.js`. `validateRoutes` then requires `githubIdentity.credential` in every case. `identity()`, the GitHub check, stays: store-backed routes use it.

`config.json` rejects unknown keys, so a file that still holds the three keys fails to load. That is the intended signal: the broker does not migrate the file, and the user edits it while the daemon is stopped.

### Testing seam

The isle calls a small interface with one operation per method: resolve a list of references through the desktop app for an account, and resolve a list of references with a token. Production wraps the SDK and identifies itself with `WithIntegrationInfo` and the package version. Tests use a stub that records the method, the account or token it received, and the exact references, and returns configured values or typed failures. No test opens 1Password.

## Risks / Trade-offs

- [The phone method cannot read the built-in Private vault] → The docs and the method's failure text say so. The user chooses: keep the item in Private and unlock on the Mac only, or move it into the service account's vault and copy the references again.
- [A service account token is a reusable bearer secret, unlike a One-Time Share link] → It is read-only and scoped to granted vaults. It travels sealed and leaves no copy in the broker. It can be rotated in 1Password. `docs/design.md` states the difference.
- [The desktop method reads with the person's full access] → It reads only the mapped references, and only after the person approves the prompt on the Mac. That approval is the guardrail, as Touch ID is for the Keychain store.
- [The desktop prompt runs inside the daemon that the extension service starts] → The earlier route did this for one read.
- [Name-based references match case-insensitively] → The docs recommend ID-based references. Duplicates still fail.
- [SDK error variants may differ from this design's table] → Unclassified errors show the method's fixed text.
- [Removing the three keys rejects a `config.json` that still holds them] → The user edits the file with the daemon stopped, in the same restart that ships the build.
