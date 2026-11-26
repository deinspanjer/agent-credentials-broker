# Proposal

## Why

The broker loads its credentials through code that is written for Keeper: the configuration keys, the lease, the daemon's unlock commands, and the Work Status controls all carry Keeper's name and shape. The earlier 1Password route sits beside that code as a second, separate path that supports one credential. 1Password and then macOS Keychain are the next stores to support, and each would otherwise add a third and a fourth path.

This change gives the broker one place where a secret store plugs in. It also stops tying every credential to one unlock: a user can split credentials into isles that unlock, renew, and lock on their own, or keep one isle and get today's single unlock.

## What Changes

- **A store seam in the daemon.** A secret store type declares how to read an isle and the unlock methods that an isle offers. The lease, the routes, and the Work Status bridge stop referring to Keeper.
- **Isles.** An isle is a set of credentials that unlock, renew, and lock together. Each store holds one or more isles. A user who keeps one isle per store, conventionally named `default`, gets one unlock for that store. A user who splits credentials gets one unlock per isle.
- **Keeper becomes the first store behind the seam.** A Keeper isle is one record. Its two unlock methods keep their behavior and their Work Status labels: Keeper Commander on the Mac, and a One-Time Share link from a phone.
- **BREAKING: `config.json` groups store settings under `stores.TYPE.isles.NAME`.** `keeperRecord` and `keeperFields` become `stores.keeper.isles.default.record` and `.fields`. The broker rejects the old keys. Routes are unchanged: they still name a credential. A credential name belongs to one isle across all stores.
- **Each isle has its own deadline.** An unlock or renewal reads one isle and gives it a new deadline. A failure changes nothing in that isle or any other. An operation whose credential is in a locked isle exits with code 75, as a locked broker does today.
- **Lease length is configurable.** `leaseHours` sets the default, 8 when absent. An isle can override it.
- **Work Status lists unlock methods that the daemon reports.** With one isle it looks as it does today. With several, it shows how many are unlocked, offers **Unlock all on this Mac** when every locked isle has a local method, and lists per-isle actions in its menu.
- **Stores report their own failure causes.** Work Status shows the fixed text that the store returns for a failure, such as a wrong password, in place of one text per method.
- **BREAKING: the two-field Keeper test lease is removed.** An isle must map at least one credential. `tools/check-keeper-share.cjs` and the `keeper-fixture` lease source go with it.

Not in this change:

- The 1Password route keeps its current code, keys, and commands. A follow-up change moves it behind the seam as the second store. `add-keychain-store` adds macOS Keychain.
- One phone action that unlocks several isles. From a phone, each isle unlocks with its own input.
- No new store type, and no new operation or credential use.

## Capabilities

### New Capabilities

- `secret-stores`: How stores and isles are configured, how an isle maps credential names, how isles unlock and expire, how routes reach their credentials, and how Work Status offers unlock methods.
- `keeper-store`: The Keeper store: its isle settings, its two unlock methods, and how it selects fields from a record.

### Modified Capabilities

None. The project has no specs yet.

## Impact

- **Daemon:** `stores.go`, `keeper.go`, `broker.go`, `provider.go` (config decoding), `main.go` (wiring), and their tests.
- **Extension service and panel:** `service/main.js`, `status/ui.js`, `status/seal.js`, `status/frame.template.html`, and `test/service.test.js`. The protocol between the panel, the service, and the daemon is private to this repository.
- **Keeper helper:** `service/keeper-recipient.cjs` loses the test-record mode.
- **Configuration:** `config.example.json`, `testdata/*/config.json`, and each user's `config.json`.
- **Documentation:** `docs/reference.md`, `docs/setup.md`, `docs/usage.md`, and `docs/design.md`.
- **Removed:** `tools/check-keeper-share.cjs`.
- **Installed users:** one edit of `config.json` and one daemon restart, which ends the active lease. The extension ID, the state directory, and the extension's permissions do not change.
- **Credentials:** every operation keeps the credential that it uses today. Who can trigger an operation, and what a denial does, are unchanged. A locked isle refuses its operations with the code that a locked broker uses today.
