# Proposal

This is a short draft. `design.md` and `tasks.md` are not written yet, and the open questions below are not settled.

## Why

To map a credential, a user copies a Keeper record UID and an exact field label, or writes a 1Password secret reference, into `config.json` by hand. A label that differs by one space fails the unlock. A user who has just created a token for agents must also switch to the password manager, create an item, paste the token, and come back with its location. Both steps are where setup goes wrong, and both ask the user for something the store can already answer.

## What Changes

- **Pick, do not type.** The broker lists what a store holds, as names: vaults, items, and fields in 1Password, and records and fields in Keeper. A search narrows a long list. The user's pick becomes the locator that the isle stores.
- **Standard and custom fields.** A Keeper isle can map a record's standard field, such as Password, as well as a custom field. The list marks each field as one or the other. The user decides whether a field is the credential they want agents to use, and the broker gives no opinion on that.
- **Save a new credential into the store.** The broker saves a secret that the setup holds as a new item, or in place of an existing field, and returns its locator. For the Keychain, it creates the item under the isle's password.
- **Records that cannot be mapped.** A record with no field that holds a secret is listed and cannot be picked.

Not in this change:

- Reading a value for display. A listing never holds one.
- Unlocking an isle. A listing and a save use the owner's own access to the store and create no lease.
- The screens. `add-config-app` draws them.

## Design reference

The pickers and the save screens are drawn in two mocks. Picking an existing item: [design/first-install](../../../design/first-install/README.md), screens 11 to 13, from https://claude.ai/artifact/EAUHGRATYdUmzMcHoZBXLB (artifact id `6a994f05-bdfd-4b07-bb43-ee2948431260`). Saving a new token to a store: [design/token-wizard](../../../design/token-wizard/README.md), screens 04 and 17 to 22, from https://claude.ai/artifact/VEmk7ivdPMn8N6kx1mQtAD (artifact id `e4ac2025-bf44-4985-8bb9-8be414eddeda`). Where a mock and this change disagree, this change wins.

## Depends on

- `add-config-api`: its detection says which stores are ready, and only a ready password manager can list its contents.

`add-config-app` and `add-token-guide` depend on this change.

## Two rules are widened

The owner wants integration with each password manager where the manager allows it, which accepts both in principle. `design.md` sets the limits per store.

- **The broker reads more of a store.** Today the broker asks a store only for the mapped locators. A listing reads the names of every vault, item, and field that the method can reach. With Keeper Commander that is the whole vault. No value is read, and names are not secrets, but they are more than the broker sees today.
- **The broker writes to a store.** Today only the Keychain commands write, from a terminal. This change lets setup pass a new secret to Keeper and 1Password as well. The secret travels from where setup holds it to the store. It is never written to a file, a log, or a command argument, and no reply holds it.

## Open questions

- **1Password.** The Go SDK that the broker already uses lists vaults and items and creates and edits items ([supported functionality](https://developer.1password.com/docs/sdks/functionality), [manage items](https://developer.1password.com/docs/sdks/manage-items)). With the desktop app it reaches every vault the user can read. A service account reaches only the vaults granted to it and needs read and write access there. Not yet tried against these rules.
- **Keeper needs its own design.** Keeper's SDKs for a user's whole vault are Python, .NET, and PowerShell. The Go SDKs are for Keeper Secrets Manager and for Keeper's Terraform provider ([vault SDKs](https://docs.keeper.io/keeperpam/secrets-manager/developer-sdk-library/vault-sdks)). The broker's Go code therefore cannot call a vault SDK directly. The options: keep running Keeper Commander as a child process, as the unlock does today; a small helper on the Python Commander SDK that takes values over a pipe; Commander's [Service Mode](https://docs.keeper.io/keeperpam/commander-cli/service-mode-rest-api), a local REST server over a Commander session, which needs its login in a config file; or Keeper Secrets Manager, which `docs/design.md` set aside because it needs an extra license. Commander's `record-add` and `record-update` take `FIELD=VALUE` on the command line ([record commands](https://docs.keeper.io/keeperpam/commander-cli/command-reference/record-commands)), which the no-secret-in-an-argument rule forbids, so a save needs another way in.
- **Other stores.** KeePass is named as a later store. Nothing here has been checked for it.
- **Which process lists and saves?** The daemon's socket answers any process that runs as the owner. If listing is a socket action, any such process can ask for the names in a vault, behind only the store's own approval prompt. The alternative is that the configuration app calls the store itself, and the daemon never lists.
- **1Password locators by name or by ID.** A reference by ID survives a rename. A reference by name can be read by a person. Which does a pick store?
- **The config shape for a Keeper standard field.** `fields` holds custom field labels today. A standard field needs a way to be told apart from a custom field with the same label.
- **A partly set up password manager.** A Keeper One-Time Share link exposes one record, so nothing can be listed without Commander. Does setup then ask for the link and offer that record's fields, or does it send the user to finish the store's setup first?
- **Large vaults.** Does the search run in the store or over a full listing, and is there a limit on what a listing returns?

## Capabilities

### New Capabilities

- `store-items`: How the owner picks a store location from a list of names, and how setup saves a new credential into a store.

### Modified Capabilities

- `keeper-store`: a Keeper isle can map a standard field of its record.

## Impact

- **Daemon or app:** a listing and a save per store type, depending on the open question above. The Keeper and 1Password helpers gain a list and a write call.
- **Credentials:** a listing and a save use the owner's own store access: the Keeper Commander session, the 1Password desktop app with its approval prompt, or the Keychain isle's password. They use no leased credential. The saved secret is the one the user created during setup.
- **Who can trigger it:** the owner, from the configuration app. Each listing and each save follows one action of the user. The store's own approval prompt stays in front of each one.
- **Failure:** a denied or failed listing shows no items and tries no other method. A failed save leaves an existing item's value as it was, and setup keeps holding the secret so the user can try again or discard it.
- **Documentation:** `docs/setup.md` and `docs/reference.md` describe picking and the standard-field mapping.
