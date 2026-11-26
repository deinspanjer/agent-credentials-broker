# Design

## Context

See `proposal.md` for the motivation. The shape before this change:

- `provider.go` decoded `config.json` with top-level `keeperRecord` and `keeperFields`, beside the 1Password keys `account`, `bootstrap`, and `own`.
- `keeper.go` built a `keeperLease` and validated the routes against `keeperFields`. `keeperRecipient` decrypted the sealed share link and called the Keeper loader.
- `broker.go` held two credential slots: `token` for the 1Password route and `loaded` for Keeper, with four unlock actions: `unlock-commander`, `unlock-keeper`, `unlock-mac`, and `unlock-card`.
- `service/main.js` exposed `/unlock-commander`, `/unlock-keeper`, `/unlock`, and `/keeper-key`. `status/ui.js` and `status/frame.template.html` held the Keeper button labels.
- `service/keeper-recipient.cjs` read a record through Keeper Commander or redeemed a share. With no mapping, it accepted a two-field test record.

Constraints: the invariants in `AGENTS.md`, and the extension ID and state directory, which stay.

## Goals / Non-Goals

**Goals:**

- One seam in the daemon where a store type plugs in. Adding a store type touches that type's file, the registry, and documentation.
- The lease, the routes, the service, and the panel carry no store-specific names.
- One isle looks and behaves as Keeper does today, with the same Work Status labels. That is the easy path, and every user starts on it.

**Non-Goals:**

- Moving the 1Password route behind the seam. Its code is unchanged here.
- One phone action that unlocks several isles. Each isle's input method unlocks that isle.
- More than one store of the same type. Isles give a store type several records or passwords.
- A larger sealed input. See Risks.

## Decisions

### Isles are the unit of unlock

An isle is a set of credentials that unlock, renew, and lock together. A store type defines what an isle is: a Keeper isle is one record, and a Keychain isle is one password. Each isle has its own values and its own deadline. An unlock or renewal reads one isle, replaces its values and its deadline only after the read succeeded, and touches no other isle.

Two cases decide this. One user keeps everything in one isle and unlocks once, which is today's behavior. Another keeps work credentials in a Keeper isle and personal credentials in another store, and unlocks, renews, or locks each when needed. The two rules that the lease depends on still hold for each isle: a deadline, and a failed renewal changes nothing.

Alternative: one lease for all stores, with one deadline clamped to the soonest expiry when a store is added. This was the first draft. With isles opened at different times, the clamp shortens an isle that was just opened, and every isle locks together. Rejected.

Alternative: each store is a complete, alternative source, and an unlock picks one. It cannot serve credentials that are split across stores. Rejected.

A credential name that two isles map makes `config.json` invalid, across all stores. Which isle wins would otherwise be a silent choice between two credentials.

### Configuration shape

```json
{
  "leaseHours": 8,
  "stores": {
    "keeper": {
      "isles": {
        "default": {
          "record": "KEEPER_RECORD_UID",
          "fields": {
            "github.daily": "EXACT LABEL OF THE FINE-GRAINED TOKEN FIELD",
            "git.signing": "EXACT LABEL OF THE SIGNING PASSPHRASE FIELD"
          }
        }
      }
    }
  },
  "githubIdentity": { "credential": "github.daily", "login": "YOUR_LOGIN" },
  "gitSigningCredential": "git.signing"
}
```

- The store type is the key in `stores`. One store per type needs no `type` field.
- `isles` is always present. A store-level shorthand for one isle would give two shapes to document, validate, and migrate. `config.example.json` and the docs name the single isle `default`.
- An isle's identity is `TYPE/NAME`. Isle names only need to be unique within a store.
- `leaseHours` is optional at the top level and in an isle, a whole number of at least 1, default 8. The seam decodes it before the store type decodes the rest of the isle's settings, so no store type repeats it.
- A route that names a credential that no isle maps makes `config.json` invalid. With isles unlocking independently, the unlock of one isle is the wrong place to report a route that belongs to no isle.

### The seam is one Go interface and a registry

```go
type unlockMethod struct {
	ID      string // "commander", "share"
	Label   string // "Keeper", "one-time-share"
	Input   bool   // true: takes one sealed input
	Prompt  string // label of the input field; empty for a local method
	Failure string // fixed text for a cause that the store does not name
}

// storeFailure is a fixed failure text that a store type defines.
type storeFailure string

func (f storeFailure) Error() string { return string(f) }

type isle interface {
	methods() []unlockMethod
	// names returns the credential names that the isle maps.
	names() []string
	// load returns one value for each name. A failure that the store
	// type can name is a storeFailure.
	load(ctx context.Context, method, input string, tools toolPaths) (map[string]string, error)
}

// Each constructor builds one isle from its settings, without leaseHours.
var storeTypes = map[string]func(settings json.RawMessage) (isle, error){
	"keeper": newKeeperIsle,
}
```

- `config.Stores` decodes the `stores` and `isles` objects in file order for **Unlock all on this Mac**. The seam rejects unknown keys at each level, strips `leaseHours` from an isle, and passes the rest to the constructor, which rejects unknown keys.
- The lease is a map from isle identity to `{ values, expires }`, beside one lookup from credential name to its isle. An operation finds its credential's isle. A locked or expired isle gives exit code 75.
- The private signing agent belongs to the lease that supplies the passphrase. It uses that isle's deadline. Lock, renewal, and expiry stop the agent for that isle only.
- `storeFailure` replaces `AlternateFailure`. The daemon returns a `storeFailure` text as the unlock error and replaces any other store error with the method's `Failure`. A store type builds each `storeFailure` from a constant. The daemon marks these fixed-text replies so that the service can forward them without passing through transport errors or adding store-specific allowlists.

Alternative: a helper process per store type with a shared wire format, and no Go interface. Keeper needs a helper because its SDK is JavaScript. The 1Password SDK and Keychain are callable from Go, so a process boundary would be overhead for them. Rejected. The Keeper helper stays an internal detail of the Keeper store.

### Daemon actions

- `unlock` takes `isle` (the identity), `method`, and an optional `sealed` input, and unlocks that isle only. It reads the isle, then swaps in its values and deadline. Concurrent unlocks of different isles may run. A second unlock of the same isle while one runs gets exit code 75, as today.
- `lock` takes an optional `isle`. Without one, it locks every isle.
- `input-key` stays.
- The service paths stay `/unlock` and `/input-key`, and forward `isle`. `/lock` forwards the optional `isle`.

The 1Password actions `unlock-mac` and `unlock-card`, and `/unlock-mac`, keep their behavior.

### `status` reports isles and methods

- For store leases, `state` is `unlocked` while any isle is unlocked. `expires` is the soonest deadline among unlocked isles. `isles` lists `{ isle, expires }` for each unlocked isle. `stores` is deleted. The panel and the service read `expires` as today, so a single isle needs no panel change for its status line.
- `methods` lists one entry per method of each configured isle, with `isle`, `id`, `label`, `input`, and `prompt`. The daemon reads `config.json` for each `status` request.
- The service forwards `isles` and `methods` after it checks each entry's shape, and keeps forwarding only allowlisted state.
- A `config.json` that is unreadable, fails decoding, or fails validation gives an empty `methods` list, and so does a file with no store. The panel shows **No store in config.json.** Unlocked isles keep their values: `status` only reads the file.

### The panel's easy path

The panel decides its layout from the number of configured isles.

- **One isle:** today's layout. The main button is **Unlock w/ LABEL** for the isle's first local method, or its first input method when it has none, and **Lock now** while unlocked. The other methods are under the arrow as **Unlock w/ LABEL** or **Renew w/ LABEL**.
- **Several isles:** the status line reads **N of M isles unlocked** and the soonest deadline. The main button is **Unlock all on this Mac** when every locked isle has a local method, **Lock now** when every isle is unlocked, and **Unlock…** otherwise, which opens the menu. **Unlock all on this Mac** sends one `unlock` per locked isle, in configuration order, and reports the isles that failed with their failure texts. The menu lists per-isle entries: **NAME: Unlock w/ LABEL**, **NAME: Renew w/ LABEL**, and **NAME: Lock**.

Both layouts fit the 68-pixel status section: one status line, one split button, one menu.

Alternative: one row per isle. It shows every deadline at once, but the section height is fixed in `package.json`, and a row per isle overflows it. Rejected.

### The panel checks only that an input is present

The panel seals any non-empty input, and the store rejects a wrong form. The failure text of the Keeper share method tells the user to paste a One-Time Share link. The cost is one round trip before the user sees that hint.

### The two-field test lease is removed

With `fields` required, "no mapping" no longer selects the test record. Delete the `dummy` record handling in `service/keeper-recipient.cjs`, the `keeper-fixture` source, the **Keeper test lease until** text, `tools/check-keeper-share.cjs`, and their tests. `tools/keeper-field-labels.cjs` stays.

### The 1Password route stays outside the seam for now

`config.loadOwn` and the `account`, `bootstrap`, and `own` keys are unchanged. A legacy lease has no isle and keeps its own 8-hour deadline. As before, the two unlock paths explicitly select the legacy or the store-backed lease, and a provider operation never falls back between them. When the legacy lease is selected, `status` retains its existing `state` and `expires` without `isles`. The follow-up change turns it into a store type with isles and deletes the separate slot.

## Risks / Trade-offs

- [The sealed input holds at most 190 bytes: one RSA-OAEP block with a 2048-bit key and SHA-256] → A share link is 82 bytes. A 1Password service-account token is several hundred. The 1Password change must extend the sealing, for example with an AES key wrapped by the RSA key. `docs/design.md` documents the limit.
- [An installed `config.json` with the old keys stops unlocking] → The broker rejects unknown keys by design and does not migrate them. The user moves `keeperRecord` and `keeperFields` to `stores.keeper.isles.default.record` and `.fields` by hand while the daemon is stopped.
- [A user with several isles sees one deadline in the status line] → The soonest is the one that matters next. The menu shows which isles are unlocked, and `status` lists every deadline.
