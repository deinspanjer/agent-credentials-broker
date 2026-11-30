# Design

## Context

See proposal.md, Why. Today:

- **Keeper.** A Keeper isle maps credential names to custom field labels as strings. The daemon's unlock runs `service/keeper-recipient.cjs`, which runs `keeper get --format=json UID` for the Commander method, or redeems a One-Time Share link, and selects custom fields by exact label.
- **1Password.** An isle maps credential names to `op://` references, sent as written. A short-lived worker process holds the Go SDK client for one unlock, through the desktop app or a service account token.
- **Keychain.** `keychain-set` and `keychain-touchid` write items from a terminal, under the isle's password, in the broker's access group.

No path lists a store's contents or writes to Keeper or 1Password.

## Goals / Non-Goals

**Goals:**

- The user picks a field from names instead of typing a locator.
- Setup saves a new secret into the chosen store, and gets back its locator.
- No value reaches a listing, a reply, a file, a log, or a command argument.

**Non-Goals:**

- A listing in the daemon or over its socket.
- Listing Keeper without Keeper Commander.
- KeePass or any other store type.

## Decisions

### The app lists and saves; the daemon never lists

The configuration app calls each store with the user's own access, in its own process or a child it starts. The code lives in `internal/items`, which the app links, so it is tested without the app. The daemon's socket answers any process that runs as the user, so a listing action there would let any such process ask for the names in a vault behind only the store's prompt. In the app, each listing follows a click.

### Search runs over a names-only listing in the app's memory

The app lists once per store and level, keeps the names in memory, and filters them as the user types. Keeper Commander and the 1Password SDK list without a server-side name filter, so a store-side search would still read the whole level. No limit applies for now; a limit waits for a vault where the listing is too slow.

### 1Password: the SDK in the app, references by ID

The app links the Go SDK that the broker already uses. Through the desktop app, the SDK lists vaults, items, and fields, creates an item, and edits an item ([supported functionality](https://developer.1password.com/docs/sdks/functionality), [manage items](https://developer.1password.com/docs/sdks/manage-items)). Each call raises the desktop app's approval prompt as 1Password decides.

A pick stores `op://VAULT_ID/ITEM_ID/FIELD_ID`, or with `SECTION_ID` when the field is in a section. An ID survives a rename of the vault, the item, or the field; a name does not. The app shows the names beside the reference. `docs/reference.md` already accepts IDs.

A save creates an item of category API Credential with one concealed field `credential` in the chosen vault, or replaces the value of the picked field and leaves every other field unchanged. The SDK receives the secret in the app's memory.

Without the desktop app, the isle unlocks with a service account token each time, and listing and saving use that same method. The user enters the service account token in the app; the app holds it in memory, creates an SDK client with it, lists the vaults that 1Password grants to the service account, and saves into a vault where the service account has write access ([service accounts](https://developer.1password.com/docs/service-accounts/)). A vault that the service account cannot write fails the save with fixed text, and the app tries no other method. The app clears the token when the first run's first unlock, which reuses it, ends (`add-config-app`). The owner chose this path on 2026-11-30.

### Keeper: a helper on Commander's own Python

Keeper's SDKs for a user's whole vault are Python, .NET, and PowerShell; the Go SDKs are for Keeper Secrets Manager and Terraform ([vault SDKs](https://docs.keeper.io/keeperpam/secrets-manager/developer-sdk-library/vault-sdks)). The app therefore ships a short Python helper, `keeper-items.py`, and runs it with the Python interpreter of the installed Commander, so the helper uses Commander's own modules, its version, and its existing login.

- **Finding the interpreter.** Homebrew installs Commander in a virtualenv ([formula](https://github.com/Homebrew/homebrew-core/blob/master/Formula/k/keeper-commander.rb) uses `virtualenv_install_with_resources`). The app resolves the `keeper` path that detection reported to its real file and reads its `#!` line. The interpreter must be an absolute path to `python`, `python3`, or `python3.N` in the same directory as the resolved script, with no argument. Homebrew's script names the virtualenv's plain `python`. The app runs the interpreter by that path, not by its link target, so that Python finds the virtualenv. Otherwise the helper does not run, and the row says that listing needs a Commander installed with Python, such as from Homebrew.
- **The call.** The helper is embedded in the app's binary, so it ships with every build of the app and no copy lies on disk for another process to change. The app starts the interpreter with `-I` and `/dev/fd/3`, and writes the helper into a pipe on descriptor 3. The interpreter gets a minimal environment with `HOME` and `PATH=/usr/bin:/bin`, runs in `HOME` as the daemon's `keeper get` does, and reads the request as JSON on standard input: an operation and its non-secret arguments, followed by the secret for a save. The app writes the request and the secret into the input pipe from its own memory. Standard output is a private pipe to the app, and standard error is discarded.
- **Login.** The helper loads Commander's default configuration and logs in without input, as `keeper get` does for the unlock. A login that needs input returns `login-required`, and the app shows the store's setup steps.
- **Listing.** The helper syncs the vault and returns, per typed record, its UID, title, and type, and, for a picked record, each field's kind (standard or custom), type, label, and whether it is concealed. It strips every value inside the helper before it builds the reply. A field is listed when a mapping can select it: a standard field of type `password` or `secret` that is the only one of its type, or a labelled custom field with a text value whose label no other custom field has. Labels are listed as stored, spaces included.
- **Saving.** A save into an existing field loads the record, sets the one field's value, and calls `record_management.update_record`. Commander rebuilds the record's data from its parsed fields, which trims labels and drops field keys that it does not model, so the helper sends the record's stored data with only the picked value replaced. A save sends one request to the write endpoint and follows no redirect; a resend by Commander fails the save. The helper replies `ok` only on Keeper's success status for the record, even when a later step such as BreachWatch fails. A new record is a login record with the secret as its `password` field, added with `record_management.add_record_to_folder` ([record_management.py](https://github.com/Keeper-Security/Commander/blob/master/keepercommander/record_management.py)). The helper clears its copy of the secret after the call.
- **Requests.** One line of JSON, and for a save the secret after it, to the end of the input, at most 4,096 bytes: `{"op": "list-records"}`, `{"op": "list-fields", "record": UID}`, `{"op": "save-field", "record": UID, "field": FIELD}`, or `{"op": "add-record", "title": TITLE}`. `FIELD` is an isle mapping, `{"custom": "LABEL"}` or `{"standard": "TYPE"}`.
- **Replies.** One JSON object: a fixed status (`ok`, `login-required`, `not-found`, `denied`, `unsupported-version`, `failed`) and, for a listing or a save, value-free metadata. The keys are `status`; `records`, each with `uid`, `title`, and `type`; `fields`, each with `kind` (`standard` or `custom`), `type`, `label`, and `concealed`; and, after a save, `record` and `field`, the locator of the saved field. The app accepts only these keys.
- **Version.** The helper reads `keepercommander.__version__` and refuses a version outside the range that the tests cover with `unsupported-version`. The range is the list of exact versions in the helper's `SUPPORTED_VERSIONS`, and a test runs the helper against each one's modules with a stubbed server.

Alternatives rejected:

- **`record-add` and `record-update`.** They take `FIELD=VALUE` on the command line ([record commands](https://docs.keeper.io/keeperpam/commander-cli/command-reference/record-commands)), which puts the secret in a process argument that other processes can read.
- **Piping commands into `keeper shell`.** The shell keeps each command line in an in-memory history and logs commands at INFO, so the secret in a command would be kept and logged.
- **Commander's Service Mode** ([service mode](https://docs.keeper.io/keeperpam/commander-cli/service-mode-rest-api)). It binds a REST server on `0.0.0.0` and logs request bodies, so the secret would reach the network interface and the log.
- **Keeper Secrets Manager.** It needs an extra license, which `docs/design.md` already set aside.

### Keeper mappings are objects

A Keeper isle's `fields` maps each credential name to `{"custom": "LABEL"}` or `{"standard": "TYPE"}`. A custom field matches its label exactly, as today. A standard field matches its field type, such as `password`, and must resolve to exactly one non-empty value. An object with both keys, neither, or another key fails `keeper-mapping`. The object form tells a standard field from a custom field with the same label.

The string form is removed with no compatibility path, because the broker is prerelease. The daemon's Commander path and its One-Time Share path both read the object, since a shared record carries its standard fields too.

### Without Commander, the user types the label

A One-Time Share link opens one record once, for the unlock that redeems it. Spending a link to list fields would cost the user a second link for the unlock. Without Commander, the Keeper row offers **Set up**, which shows the steps to install Commander, or a field for the label and its kind.

### Keychain: the app writes with the existing code

The app is signed for the broker's Keychain access group (see `add-config-app`) and calls the Keychain code that `keychain-set` and `keychain-touchid` use, moved into `internal/keychain` without a change in behavior. For an isle's first item, the password is the one the user chose in setup. When the user leaves the Touch ID option on, the app also saves the isle's password behind `userPresence`, whether or not Touch ID is available now: `userPresence` accepts Touch ID, a paired Apple Watch, or the Mac login password (`docs/design.md`, "The Keychain store").

## Risks / Trade-offs

- **Commander's Python API changes.** → The helper checks the version and refuses an untested one with a fixed status, and the user can type the label. The supported range is pinned in the helper and its test.
- **Commander installed without a usable Python.** → A Commander from a binary installer can carry a bundled runtime instead of a `#!` script, which the helper cannot use. The row says so, and the user types the label.
- **A listing shows every record title in the vault.** → Titles stay in the app's memory and are not written anywhere. The user started the listing.

## Migration Plan

Rewrite each Keeper isle's `fields` values from `"LABEL"` to `{"custom": "LABEL"}`. `config-check` reports `keeper-mapping` with the path of each string value.

## Open Questions

None.
