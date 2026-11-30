# Tasks

Run `bun install --frozen-lockfile` once before the first test. Each task ends with `go test -race ./...`, `go vet ./...`, and `bun run test` passing. Tests use fixtures and stub stores; none opens Keeper or 1Password or contacts a provider. Group 6 is a live check.

## 1. Keeper object mappings

- [ ] 1.1 Change the Keeper isle schema and decoding so each `fields` value is `{"custom": "LABEL"}` or `{"standard": "TYPE"}`, and a string or another shape fails `keeper-mapping`. Verify with fixtures for each form, a string, an object with both keys, and an object with an unknown key.
- [ ] 1.2 Change `service/keeper-recipient.cjs` to select standard fields by type and custom fields by exact label, for both the Commander and the share path, with exactly one non-empty value. Verify with record fixtures: a Password and a custom field labelled `Password` select different values; an empty Password fails; a share record's Password is selected.
- [ ] 1.3 Rewrite every Keeper fixture under `testdata/` and `config.example.json` to the object form. Verify that `config-check` accepts each.

## 2. Keeper helper

- [ ] 2.1 Add `keeper-items.py` with the operations `list-records`, `list-fields`, `save-field`, and `add-record`, the request and reply shapes of design.md, and a pinned supported range of `keepercommander` versions. Verify with a test that runs the helper against the supported Commander modules with the server calls stubbed: replies hold only the allowed keys and no field value; `save-field` changes only the picked field; an out-of-range version replies `unsupported-version`; a login that needs input replies `login-required`.
- [ ] 2.2 In `internal/items`, the package that the configuration app links for listing and saving, find Commander's interpreter from the `#!` line of the resolved `keeper` script, start the helper with `-I` and a minimal environment, write the request and the secret on standard input, discard standard error, and accept only the reply keys of design.md. Verify with a stub interpreter that records its arguments and environment: no argument holds the secret, the environment holds only `HOME` and `PATH`, and an interpreter outside the script's directory is refused.

## 3. 1Password

- [ ] 3.1 In `internal/items`, list vaults, items, and fields through the Go SDK with the desktop app integration, and produce `op://` references from IDs. Verify with a stubbed SDK client that a listing holds no value and that a pick yields an ID reference that the daemon's unlock path resolves in its existing fixture.
- [ ] 3.2 Save a held secret as a new API Credential item with one concealed field, or into a picked field. Verify with a stubbed client that the other fields of an edited item are unchanged, that a refusal leaves the item unchanged and keeps the secret held, and that no service account path is tried after a refusal.
- [ ] 3.3 Accept a service account token in the app, hold it in memory, and use it for the same listing and saving through the SDK. Hand it to the caller after the save instead of clearing it there; `add-config-app` clears it after the first unlock. Verify with a stubbed client that a listing shows only the granted vaults, that a save into a read-only vault fails with fixed text and leaves the vault unchanged, and that the token appears in no argument, file, or log.

## 4. Keychain

- [ ] 4.1 Move the Keychain code that `keychain-set` and `keychain-touchid` use into `internal/keychain`, which the daemon, the CLI, and `internal/items` use, with no change in behavior. Verify that the existing Keychain tests pass unchanged.
- [ ] 4.2 In `internal/items`, save the first item of a new isle under the chosen password, and save the user-presence item when the Touch ID option is on, whether or not Touch ID is available now. Verify with the Keychain stub that the item and the user-presence item are written, and that a failed item write leaves no user-presence item.

## 5. Search and documentation

- [ ] 5.1 In `internal/items`, filter the in-memory listing by name as the user types, with no request to the store. Verify with a stub that counts store calls during a search.
- [ ] 5.2 In `docs/reference.md`, describe the Keeper object mapping and the 1Password ID references. In `docs/setup.md`, describe picking and saving, and typing a Keeper label without Commander. In `docs/design.md`, record the approved narrowings of proposal.md with their date, and the Keeper helper and its rejected alternatives. Verify with `node tools/check-doc-links.mjs`.

## 6. Live check

- [ ] 6.1 With the owner's agreement: list and pick a field in the owner's Keeper vault and in 1Password, save a test value into a new item in each, and unlock an isle that maps the saved fields. Delete the test items afterwards.
