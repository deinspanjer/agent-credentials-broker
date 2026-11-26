# Proposal

## Why

Keeper and 1Password each need an account and an installed tool. Every Mac already has the keychain. A Keychain store lets any Mac user keep the broker's credentials in the keychain, unlock with Touch ID at the Mac, and unlock with a password from a phone.

This change depends on `add-secret-stores`, which adds the store seam and isles. It adds the Keychain store as a store type behind that seam.

## What Changes

- **A `keychain` store type.** A Keychain isle maps credential names to items that the broker keeps in the user's data protection keychain. Like every isle, it unlocks, renews, and locks as a unit, and an unlock reads every mapped item or fails.
- **Each isle has its own password.** Each item is encrypted with a key derived from its isle's password, through the keychain's application-password access control. A user who wants one password keeps one isle.
- **Two unlock methods.** The password method works anywhere: Work Status encrypts the password for the daemon, as it does every input, so a phone can unlock. An isle with `touchID` also offers a **Touch ID** method on the Mac, which uses Touch ID, an Apple Watch, or the Mac login password. Touch ID is optional per isle and never replaces the password method.
- **Failures name their cause.** A wrong password, a missing item, a cancelled Touch ID prompt, an unsigned build, and a missing user session each show their own fixed text.
- **Setup commands.** `agent-credentials-broker keychain-set`, `keychain-delete`, `keychain-check`, and `keychain-touchid` add, remove, and verify items, and turn Touch ID on or off for an isle. They read secrets from the terminal with echo off.
- **A signed build.** The data protection keychain needs entitlements that a provisioning profile authorizes. `bun run build` signs the broker into an app bundle when the user supplies a Developer ID identity and a provisioning profile, and builds as today otherwise.
- **The Keychain store needs a logged-in user session.**

Not in this change: keychain sync through iCloud, reading items that another program created, and changing an isle's password in place.

## Credentials and triggers

- No operation changes its credential. Routes still name credentials, and a Keychain isle supplies them like any other isle.
- A password unlock is triggered by whoever submits the isle password in Work Status. A Touch ID unlock needs a person at the Mac. A failure leaves every isle unchanged.
- Only a person at a terminal can run the setup commands. Without a terminal, they exit with code 64.

## Capabilities

### New Capabilities

- `keychain-store`: The Keychain store: its isle settings, the item form, isle passwords, the password and Touch ID methods, the failure causes, the setup commands, and the signed build that it needs.

### Modified Capabilities

- `secret-stores`: "Stores are configured by type" names `keychain` as a supported store type beside `keeper`.

## Impact

- **Daemon:** a new Keychain store (Go with one Objective-C file through cgo, linking the Security and LocalAuthentication frameworks), its registration in `storeTypes`, the four commands in `main.go`, and tests against a stub keychain.
- **Build:** the `build` script in `package.json` gains the signing step, with an `Info.plist` and entitlements template. `bin/agent-credentials-broker` stays the path that the service runs.
- **Configuration:** a new optional `stores.keychain` key.
- **Documentation:** `docs/setup.md` (Developer ID, provisioning profile, signed build, item setup), `docs/reference.md` (`stores.keychain`, the commands, the failure texts), `docs/usage.md`, and `docs/design.md`.
- **Installed users:** nothing changes without `stores.keychain`. A user who adds it builds with the signing variables and restarts the daemon once, which ends the active lease.
