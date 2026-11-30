# Tasks

Run `bun install --frozen-lockfile` once before the first test. Each task ends with `go test -race ./...`, `go vet ./...`, and `bun run test` passing. Tests use fixtures; none opens a store or contacts a provider. Read the earlier work with `git show feat/add-config-panel:PATH`.

## 1. Split the configuration package

- [x] 1.1 Create `internal/config` with the configuration types and decoding now in package `main`, and make the daemon and the CLI call it. Move the per-store schemas from the branch's `schemas/` and register each store type by name with its schema. Verify that the existing configuration tests pass unchanged against the new package, and add a test that fails when the registered store types and the daemon's store constructors differ.
- [x] 1.2 Move the branch's `service/config-diagnostics.json` into `internal/config`, reduced to the catalogue in design.md. Verify with a test that every rule identifier that the code can return is in the catalogue, and that the catalogue holds no identifier that the code never returns.

## 2. The check

- [x] 2.1 Implement the parse tier: `json.Unmarshal` for syntax and trailing text, then the branch's `readConfigValue` token walk, changed to collect every repeated key with its path. Verify with fixtures for invalid JSON, trailing `}`, and two repeated keys at different depths beside an unknown key: one `invalid-config`, nothing else; one `invalid-config`, nothing else; two `duplicate-key`, nothing else.
- [x] 2.2 Implement the schema tier from the branch's `config.schema.json` and `config_schema.go`, changed to return every failure with its path, to drop the `broker-integer` and `broker-bitbucket-email` formats, and to describe the route shape of `unify-github-routes`. Verify with a fixture per schema rule in the catalogue, and with one fixture that breaks three schema rules and reports three failures.
- [x] 2.3 Implement the relations tier in Go, returning every failure with its path, with `unmapped-credential` and `grant-owner` as the only rules for those cases. Verify with a fixture per relation rule, with a fixture that has a schema failure and a relation failure and reports only the schema failure, and with one that has two unmapped credentials on different routes and reports both paths.
- [x] 2.4 Keep `leaseHours`, `appId`, and `installationId` as plain Go `int` fields. End the schema tier with the daemon's typed decode, and report a `*json.UnmarshalTypeError` under the setting's own rule at its `Field` path, with fixed text and no value. Verify that `8.0`, `8e0`, and `8.5` in an isle's `leaseHours` each fail `lease-hours` at that path, that `1e5` as `appId` fails `github-app`, that the daemon's load refuses each of these files, and that no failure holds the number.
- [x] 2.5 Write the path format of design.md. Verify with fixtures for a key with a dot, a list index, an unknown key, and a whole-file failure, and with a test that no failure for a fixture whose values are `EXAMPLE-PRIVATE-TEXT` holds that text.

## 3. config-check

- [x] 3.1 Make `config-check` print every failure as `RULE-ID PATH TEXT` on standard error and exit 69, or `config.json is valid` and exit 0. The daemon's `status` reply keeps one `configError`, the first failure's text, until `add-config-app` changes it. Verify with the scenarios in the `config-diagnostics` delta.

## 4. Read and save

- [x] 4.1 Implement `Read` and `Save` as design.md describes, with `STATE/config.lock`. Verify with fixtures: a valid read returns the hash; an invalid read returns failures and no contents; a save with the current hash replaces the file with mode `0600`; a save with an old hash after another write leaves the other write; a failed check leaves the file; a first save with no hash creates the file and refuses when one exists; a state directory with mode `0755` is refused.

## 5. Detection

- [x] 5.1 Create `internal/detect` with the items in design.md. Inject the file system, the process runner, the code-signature reader, and the Touch ID probe, so tests use stubs. Verify with stubs for: no password manager; Commander at the configured path; 1Password installed; a program without the access group; `bkt` absent; Touch ID not available. Verify with a recording runner that detection runs only `git --version`.

## 6. Documentation

- [x] 6.1 In `docs/reference.md`, describe the `config-check` output format and the path format, list the rule identifiers with their text, and add `STATE/config.lock` to the files table. In `docs/troubleshooting.md`, index the diagnostics by rule identifier. Verify with `node tools/check-doc-links.mjs`.
- [x] 6.2 In `AGENTS.md`, change the fixed-error-text invariant to "a diagnostic's text is constant; its location may hold config keys and never a value". In `docs/design.md`, record that narrowing as approved by the owner on 2026-11-30, and that `config-check` reports every failure. Verify with `node tools/check-doc-links.mjs`.
