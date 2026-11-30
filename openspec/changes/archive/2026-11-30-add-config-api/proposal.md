# Proposal

## Why

A user configures the broker by writing `config.json` by hand, and `config-check` reports only the first failed rule, with fixed text that does not say where the problem is. A user who fixes one problem finds the next only on the next run. A setup program needs more: it must read the configuration as data, check a draft against the broker's own rules, save a change without losing another program's edit, and learn what the Mac has to work with. If each program did this itself, it would repeat the broker's rules and drift from them.

## What Changes

- **A configuration package.** Reading, checking, saving, and detection move out of package `main` into Go packages that the daemon, the CLI, and the configuration app of `add-config-app` link. They run in the caller's process, with no daemon.
- **BREAKING. `config-check` reports every failure.** It prints one line per failure on standard error, `RULE-ID PATH TEXT`, and exits 69. A valid file prints `config.json is valid` and exits 0. The check runs in three tiers: the file parses, the file matches the schema, and the settings agree with one another. A tier runs only when the tiers before it pass.
- **Failures name their place.** `PATH` is the path of keys to the setting, such as `stores.keeper.isles.work.leaseHours`. A path may hold keys from the file, including unknown keys. A value from the file never appears.
- **Fewer, broader rules.** The per-route "credential not mapped" rules become one `unmapped-credential` rule, and the owner rules become one `grant-owner` rule. The path says which route. The integer lexical-form check and the exact email-format check go. Whole-number settings stay plain Go integers, so a value such as `1.0` fails under the setting's own rule, exactly as the daemon's load refuses it.
- **Save.** The package replaces `config.json` only when the draft passes the check and the file is unchanged since the caller read it, atomically and readable by the owner only.
- **Detection.** The package reports facts on disk: whether Keeper Commander is at its path, whether the 1Password desktop app is installed, whether the running program can use the broker's Keychain access group, the path and version of Git, the paths of the provider CLIs, and whether Touch ID is available now. It runs no store program and raises no prompt.

Not in this change:

- A new CLI command or a new socket action. The configuration app links the packages. A command such as `config-read` or `config-save` waits for a caller that needs it.
- A published JSON Schema. The schema is internal to the check.
- Any user interface. `add-config-app` uses these packages and shows the failure list in Work Status.
- Unlock, renewal, and lock. They keep their existing path.
- The contents of a store. `add-store-item-access` covers listing and saving items.

## Rules this change touches

- **A diagnostic's location may hold configuration keys.** `AGENTS.md` says that errors and diagnostics are constant strings. With this change, a diagnostic's text stays constant, and its location may hold keys from `config.json`, including unknown keys. A location never holds a value. Today an unknown key is withheld because a key can carry private text; a user who writes a secret as a key now sees it in the output, on their own terminal or in their own Work Status. The owner approved this narrowing on 2026-11-30. `AGENTS.md` and `docs/design.md` change with the implementation to read: "a diagnostic's text is constant; its location may hold config keys and never a value."

## Depends on

- `unify-github-routes`: the rule catalogue and the schema describe its one GitHub route shape.

`add-store-item-access`, `add-config-app`, and `add-token-guide` follow this change.

## Capabilities

### New Capabilities

- `config-api`: How a program reads, checks, and saves the broker's configuration, and what detection reports about the Mac.

### Modified Capabilities

- `config-diagnostics`: `config-check` reports every failure as `RULE-ID PATH TEXT`.

## Impact

- **Code:** new packages for configuration and detection, split out of package `main`. The daemon and the CLI call them. The schema and the rule catalogue come from the earlier configuration panel work, reduced as design.md lists.
- **Credentials:** none. No operation in this change opens a store, reads a lease value, or contacts a provider. Detection reads file metadata and runs `git --version`.
- **Who can trigger it:** any program that runs as the owner and links the package, which can already edit `config.json`. A save that fails the check, or finds the file changed, leaves the file as it was.
- **Users:** scripts that parse `config-check` output see one line per failure in a new format.
- **Documentation:** `docs/reference.md` describes the output format and lists the rule identifiers. `docs/troubleshooting.md` indexes the diagnostics by rule identifier.
