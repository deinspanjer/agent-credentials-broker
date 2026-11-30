# Proposal

## Why

To map a credential, a user copies a Keeper record UID and an exact field label, or writes a 1Password secret reference, into `config.json` by hand. A label that differs by one space fails the unlock. A user who has just created a token for agents must also switch to the password manager, create an item, paste the token, and come back with its location. Both steps are where setup goes wrong, and both ask the user for something the store can already answer.

## What Changes

- **Pick, do not type.** The configuration app lists what a store holds, as names: vaults, items, and fields in 1Password, and records and fields in Keeper. A search over the names narrows a long list. The pick becomes the locator that the isle stores.
- **The app calls each store itself.** Listing and saving run in the configuration app with the user's own store access. The daemon never lists a store and gains no socket action.
- **1Password references by ID.** A pick stores `op://VAULT_ID/ITEM_ID/FIELD_ID`, which survives a rename. The app shows the names.
- **BREAKING. Keeper mappings name the field kind.** Each value in a Keeper isle's `fields` is an object: `{"custom": "LABEL"}` for a custom field or `{"standard": "TYPE"}` for a standard field such as `password`. The string form is removed.
- **Keeper through a short helper on Commander's own Python.** Listing and saving in Keeper run a helper that ships with the app, under the Python interpreter of the installed Keeper Commander, with Commander's existing login. The secret to save reaches it on standard input. Its replies hold fixed statuses or names, never a value.
- **Save a new credential into the store.** The app saves a secret that setup holds as a new item, or in place of an existing field, and gets back its locator. For the Keychain, it creates the item under the isle's password, and, when the user chose it, the isle's Touch ID item.
- **Records that cannot be mapped.** A record or item with no field that can hold a secret is listed and cannot be picked.

Not in this change:

- Reading a value for display. A listing never holds one.
- Unlocking an isle. A listing and a save use the user's own store access and create no lease.
- Keeper listing without Keeper Commander. A One-Time Share link opens one record once, for the unlock. Without Commander, the user types the field label.
- KeePass and other store types.
- The screens. `add-config-app` draws them.

## Design reference

The pickers and the save screens are drawn in two mocks. Picking an existing item: [design/first-install](../../../design/first-install/README.md), screens 11 to 13, from https://claude.ai/artifact/EAUHGRATYdUmzMcHoZBXLB (artifact id `6a994f05-bdfd-4b07-bb43-ee2948431260`). Saving a new token to a store: [design/token-wizard](../../../design/token-wizard/README.md), screens 04 and 17 to 22, from https://claude.ai/artifact/VEmk7ivdPMn8N6kx1mQtAD (artifact id `e4ac2025-bf44-4985-8bb9-8be414eddeda`). Where a mock and this change disagree, this change wins.

## Rules this change touches

The owner approved each of these on 2026-11-29 and 2026-11-30.

- **The broker's app reads more of a store.** `docs/design.md` says that the broker asks Keeper for one record and keeps only the mapped fields. A listing reads the names of every vault, item, record, and field that the user's access reaches; with Keeper Commander that is the whole vault. No value leaves the store program or the helper, and the names stay in the app's memory.
- **The broker's app writes to a store.** Today only the Keychain commands write, from a terminal. Setup now saves a new secret to Keeper and 1Password too.
- **A secret passes through a helper process.** `AGENTS.md` says that credentials stay in daemon memory. The secret to save is held in the app's memory, as `add-config-app` decided, and passes once to the Keeper helper on standard input or to the 1Password SDK in the app's process. It is never written to a file, a log, a command argument, or a reply.
- **A 1Password service account token in the app.** Without the desktop app, listing and saving use a service account token that the user enters in the app. The app holds it in memory for the SDK client and for the first unlock, and clears it when that unlock ends (`add-config-app`). The owner chose this path on 2026-11-30.

## Depends on

- `add-config-api`: detection says whether Keeper Commander and the 1Password app are present, and the save of `config.json` stores the picked locator.

`add-config-app` and `add-token-guide` follow this change.

## Capabilities

### New Capabilities

- `store-items`: How the user picks a store location from a list of names, and how setup saves a new credential into a store.

### Modified Capabilities

- `keeper-store`: a mapping names a custom or a standard field, as an object.

## Impact

- **Configuration app:** listing, search, and saving for Keeper, 1Password, and the Keychain.
- **Keeper:** a Python helper shipped with the app, a compatibility check of the Commander version, and object mappings in the daemon's Commander and One-Time Share paths.
- **Credentials:** a listing and a save use the user's own store access: Commander's login, the 1Password desktop app with its approval prompt, a 1Password service account token that the user enters, or the Keychain isle's password. They use no leased credential. The saved secret is the one the user created or entered during setup.
- **Who can trigger it:** the user, in the app. Each listing and each save follows one action of the user. The store's own approval prompt stays in front of each.
- **Failure:** a denied or failed listing shows no items and tries no other method. A failed save leaves an existing field's value as it was, and setup keeps holding the secret so the user can try again or discard it.
- **Users:** every Keeper isle's `fields` must be rewritten to objects.
- **Documentation:** `docs/reference.md` describes the object mapping; `docs/setup.md` describes picking and saving.
