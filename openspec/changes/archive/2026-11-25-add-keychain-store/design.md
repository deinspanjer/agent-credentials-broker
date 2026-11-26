# Design

## Context

See `proposal.md` for the motivation and `specs/keychain-store/spec.md` for the behavior. This change builds on `add-secret-stores`. The parts that it uses:

- The seam in `stores.go`: `storeTypes` maps a store type to a constructor that receives the isle name and settings, with `leaseHours` already stripped. An `isle` has `methods()`, `names()`, and `load(ctx, method, input, tools)`. The input stays in a byte slice so the daemon can overwrite it. A `storeFailure` returned by `load` is shown in Work Status as is.
- An input method's value arrives sealed from Work Status, and `inputOpener` decrypts it in the daemon. One RSA-OAEP block holds at most 190 bytes, which sets the isle password's limit.
- `service/main.js` starts the daemon by running `bin/agent-credentials-broker serve`. The extension's `exec` permission names `agent-credentials-broker`. `main.go` dispatches on `filepath.Base(os.Args[0])` for the `gh-agent` and `broker-ssh-keygen` links.
- `bun run build` runs `go build -o bin/agent-credentials-broker .`, makes the two links, compiles `keeper-recipient`, and builds the Work Status bundle.

Apple's facts that the design relies on, from TN3137 "On Mac keychain APIs and implementations":

- The file-based keychain is on the road to deprecation, and the SecKeychain API that creates, unlocks, and locks keychain files is deprecated. From macOS 26.4, a keychain file might not be a standalone item.
- The data protection keychain is the supported implementation, reached through the SecItem API with `kSecUseDataProtectionKeychain`. Access is by keychain access group, from code-signing entitlements that a provisioning profile authorizes. The profile is embedded in an app-like bundle, and a command-line tool can be wrapped in one.
- The data protection keychain exists only in a user login context.

## Goals / Non-Goals

**Goals:**

- A Keychain store behind the seam, with a password unlock that works from a phone and an optional Touch ID unlock on the Mac.
- Supported Apple APIs only.
- No change for a user who does not configure `stores.keychain` or the signing variables.

**Non-Goals:**

- Reading items that another program created, or items in the file-based login keychain.
- Changing an isle's password in place. The user deletes the isle's items and sets them again.
- Notarization and distribution of a prebuilt bundle. Each user builds and signs with their own Developer ID.

## Decisions

### Data protection keychain with an application password

Each item is a generic password in the data protection keychain, with an access control of `kSecAccessControlApplicationPassword` and accessibility `kSecAttrAccessibleWhenUnlockedThisDeviceOnly`. The keychain derives the item's encryption key from the application password. To read, the broker creates an `LAContext`, calls `setCredential(password, .applicationPassword)`, sets `interactionNotAllowed`, and passes the context as `kSecUseAuthenticationContext`. With interaction not allowed, a missing or wrong credential fails the query, and no dialog can appear.

`ThisDeviceOnly` keeps an item off iCloud Keychain and out of backups that restore to another device.

Alternative: a dedicated file-based keychain with its own password, unlocked by `SecKeychainUnlock`. Every call it depends on is deprecated, and Apple is changing how keychain files are stored. Rejected.

Alternative: items in the login keychain with no application password. The login keychain is unlocked at login, so the broker could re-read the credentials after a restart without the user. That breaks the rule that a restart locks the broker. Rejected.

### Item form

- Class: generic password.
- `kSecAttrService`: `agent-credentials-broker/ISLE`, so item names are scoped to their isle.
- `kSecAttrAccount`: the item name, the locator in the isle's `fields`.
- Access group: the single group in the build's entitlements, `TEAMID.BUNDLE_ID`. Queries name it explicitly because the default group applies to adds, not to searches or deletes.

Service, account, and access group form the item's primary key, so a locator cannot match two items. `keychain-set` replaces an existing item by deleting it and adding a new one.

### One password per isle, held only during a read

An isle's password unlocks every item of that isle. The daemon receives it through the sealed input or from the Touch ID item, uses one `LAContext` for the reads of one unlock, then invalidates the context and overwrites the password bytes. A lease holds the item values and never the password.

`keychain-set` keeps one password per isle. It lists items with the entered password because macOS applies the access controls even to attributes-only queries. With existing items, the password must also read one of them before a change. On the first item of an isle, it asks twice and removes any Touch ID item for that isle, because a new password makes the saved one stale. `keychain-delete` and `keychain-touchid ISLE off` need no password: removing an item reveals nothing, and it is the way out of a lost password.

### Touch ID wraps the isle password

`applicationPassword` adds to an item's other constraints and is part of its encryption key, so one item cannot open with either the password or Touch ID. Touch ID therefore guards a second item that holds the isle password:

- Service `agent-credentials-broker.touchid`, account `ISLE`, value the isle password.
- Access control `kSecAccessControlUserPresence`, accessibility `kSecAttrAccessibleWhenUnlockedThisDeviceOnly`.

The `touchid` method reads that item with an `LAContext` whose `localizedReason` is the fixed text `unlock an isle of Agent Credentials Broker`. macOS shows its system prompt, and the user confirms with Touch ID, an Apple Watch, or the Mac login password. The method then reads the isle's items with the recovered password, as the password method does.

`touchID` in `config.json` decides whether the method is offered. The daemon does not probe the keychain while building `status`, which it does every 15 seconds. A configured but missing Touch ID item fails the unlock with its own text.

`userPresence` keeps working when the user adds a fingerprint, and on a Mac without Touch ID. `biometryCurrentSet` would disable Touch ID unlock at each fingerprint change until the user runs `keychain-touchid ISLE on` again. The store uses `userPresence`.

The prompt comes from the daemon, which the extension service starts in the user's login session. `coreauthd` shows the prompt for any process in that session.

### The unlock methods

- `touchid`: local, label `Touch ID`, offered only with `"touchID": true`, listed first.
- `password`: input, label `Keychain password`, prompt `Isle password`. The store checks only that the input is 1 to 190 bytes, before it reads the keychain.

Both share the method failure text **The Keychain store could not read this isle.** for causes outside the list below. With one isle, the panel makes the first local method the main button, so the main button is Touch ID when it is on and the password input otherwise. Both layouts come from `add-secret-stores`.

The form rejects empty input and seals every other input as entered. Keychain uses the password unchanged. Keeper removes surrounding whitespace from pasted share links after decryption.

### Failure causes

The native layer returns an `OSStatus` and the Go layer maps it to a `storeFailure`:

| Cause | Status | Text |
|---|---|---|
| Wrong password | `errSecAuthFailed`, or `errSecInteractionNotAllowed` on a password-authenticated lookup in a user session | The password did not open this isle. |
| Item missing or empty | `errSecItemNotFound`, or an empty value | An item in this isle is missing or empty. Run agent-credentials-broker keychain-check. |
| Touch ID cancelled or failed | `errSecUserCanceled`, or an `LAError` | Touch ID was cancelled. |
| Touch ID item missing | `errSecItemNotFound` on the Touch ID item | Touch ID is not set up for this isle. Run agent-credentials-broker keychain-touchid. |
| No entitlement | `errSecMissingEntitlement` (-34018) | The Keychain store needs the signed build. |
| No user session | `errSecInteractionNotAllowed` (-25308) or `errSecNotAvailable` (-25291) outside a session | The Keychain store needs a logged-in user session. |

Security converts `LAErrorUserCancel` to `errSecUserCanceled`, `LAErrorNotInteractive` to `errSecInteractionNotAllowed`, and other authentication failures to `errSecAuthFailed`. For `errSecInteractionNotAllowed` or `errSecNotAvailable`, the adapter checks whether the process is in a graphical user session. In that session, a wrong password can produce `errSecInteractionNotAllowed` because the context forbids an interactive retry. Only password-authenticated lookups use the password failure text for that status. An unmapped status gives the method's failure text. No `OSStatus` value and no SDK message reaches output.

The signed-build text earns its place: `bun run build` without the signing variables replaces a signed build with an unsigned one. Without the text, that mistake would read like a wrong password.

### Native code through cgo

One Objective-C file, `keychain_darwin.m`, behind a narrow C interface: read an item with a password, read the Touch ID item with a presence prompt, add an item with a password, add the Touch ID item, delete an item, and list the item names of an isle. Listing requests attributes only and uses the same noninteractive password context as reads. Each call returns an `OSStatus`. Calls that retrieve data copy their result into a caller buffer.

The Go store and the commands use a Go interface over these calls, and the tests use a stub of that interface. A test never touches the real keychain.

Alternative: shell out to `security`. Its `-w` option puts the secret in the process arguments, and `security` cannot set an application-password access control. Rejected.

### One build script that signs when asked

`bun run build` moves into `tools/build.mjs`. Without `BROKER_SIGNING_IDENTITY` and `BROKER_PROVISIONING_PROFILE`, it builds as today. With both, it wraps the binary:

```
bin/AgentCredentialsBroker.app/
  Contents/Info.plist
  Contents/embedded.provisionprofile
  Contents/MacOS/agent-credentials-broker
bin/agent-credentials-broker -> AgentCredentialsBroker.app/Contents/MacOS/agent-credentials-broker
bin/gh-agent -> agent-credentials-broker
bin/broker-ssh-keygen -> agent-credentials-broker
```

It takes the team ID and bundle ID from the profile, writes the bundle ID into `Info.plist`, and sets `com.apple.application-identifier`, `com.apple.developer.team-identifier`, and the one `keychain-access-groups` entry `TEAMID.BUNDLE_ID`. It builds into a temporary directory and moves the result into place only after `codesign --verify --strict` passes, so a failed build leaves the earlier build. `--out DIR` writes the result to another directory, so that a signed build can be checked without replacing the build that the running extension uses.

The local build does not enable Hardened Runtime. The existing 1Password route loads a 1Password-signed library and uses a WASM runtime that makes generated code executable. Hardened Runtime would need exceptions for both. Notarization is out of scope.

The links keep every path that the service, the Git configuration, and the user's shell use today. The kernel runs the bundle's executable through the link, so its signature and entitlements apply.
The Keeper store also finds `keeper-recipient` next to the bundle when the system reports the executable's path inside `Contents/MacOS`.

A plain build carries no restricted entitlements, because a binary that claims them without a profile is killed at launch.

### Commands run locally

`keychain-set`, `keychain-delete`, `keychain-check`, and `keychain-touchid` run in the command's own process and do not talk to the daemon. They need the signed build, a terminal on standard input, and `config.json` only for `keychain-check ISLE` without item names. They do not change the lease. A user renews the isle after changing its items.

## Risks / Trade-offs

- [Every user who wants the Keychain store needs an Apple Developer Program membership] → It is the cost of the supported API. The store is optional, and `docs/setup.md` says so before the first step.
- [A user loses an isle's password] → The isle's items cannot be read. The user deletes them with `keychain-delete`, which needs no password, and sets them again with a new password. `docs/usage.md` describes this.
- [A changed team ID or bundle ID loses access to the items] → `docs/setup.md` says to keep both. A build with the old profile still reads them.
- [The Touch ID item holds the isle password] → The item is readable only by the signed broker and only after the user's presence. A user who does not want that leaves `touchID` off.
- [The sealed input limits an isle password to 190 bytes] → Enough for a passphrase. The setup commands enforce the same limit, so an isle cannot have a password that Work Status cannot send.

## Migration Plan

No user needs to migrate: the store is opt-in. `keychain-check ISLE ITEM...` checks items before the isle is in `config.json`; after that, `keychain-check ISLE` checks the configured mappings.
