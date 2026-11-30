# Design

## Context

See proposal.md, Why. Today configuration decoding and validation live in package `main`, spread across `provider.go`, `stores.go`, `route_config.go`, `github_app_config.go`, and `tools.go`. Validation stops at the first failure and returns one fixed string, which `config-check` prints and Work Status shows. An unknown key is withheld from the output.

The branch `feat/add-config-panel` holds reusable work: `config.schema.json`, per-store schemas under `schemas/`, `config_schema.go`, which compiles them with `santhosh-tekuri/jsonschema/v6` and maps schema keywords to rule identifiers, and `service/config-diagnostics.json`, a catalogue of 51 rule identifiers with fixed text. `config_schema.go` lines 203 to 240 hold `readConfigValue`, a token walk that finds a repeated key at any depth before decoding can overwrite it.

## Goals / Non-Goals

**Goals:**

- One implementation of the configuration rules, linked by every program that reads or writes `config.json`.
- Every failure in a file reported in one run, with where it is.
- A save that cannot silently overwrite another program's edit.
- Detection that reports facts without running a store program or raising a prompt.

**Non-Goals:**

- A transport for other programs, such as a socket action or a JSON-printing command. No caller needs one yet.
- A published schema for third-party editors.
- Editing screens. `add-config-app` covers the first run only.

## Decisions

### Two packages split out of `main`

| Package | Holds | Linked by |
| --- | --- | --- |
| `internal/config` | Types, `Read`, `Check`, `Save`, the schema, the rule catalogue, the registered store types | daemon, CLI, configuration app |
| `internal/detect` | `Detect` and its report types | configuration app |

The daemon keeps its lease, routing, and store constructors in `main` and gets typed configuration from `internal/config`. Store types register in `internal/config` by name with their schema file. The daemon keys its constructors by the same names, and a test fails when the two sets differ, so adding a store type is one schema file and one constructor. Detection is its own package because it reads the Mac, not the file, and only the app needs it.

Alternative weighed: one package for both. Detection would then sit beside configuration rules it does not use, and the daemon would link code it never calls.

Alternative weighed: a socket action or JSON-printing commands, as the earlier draft considered. The app links the packages directly, so neither has a caller. Each would add a contract to keep stable.

### Three tiers, each reporting every failure

`Check` runs three tiers. A tier runs only when every tier before it passed, because a later tier's rules assume an earlier tier's shape.

1. **Parse.** `json.Unmarshal` into `any` decides whether the bytes are one JSON value; a syntax error or trailing text is one `invalid-config` failure, and the check stops. Then `readConfigValue`, reused from the branch, walks the tokens and reports every repeated key at any depth as `duplicate-key`, with its path. Any duplicate stops the check, because decoding would keep only the last value.
2. **Schema.** The branch's schema, built from the registered store types, checks shape, types, ranges, names, and per-store settings. Every schema failure is reported. The schema stays internal; nothing prints it. When the schema reports nothing, the tier ends with the typed decode that the daemon's load uses, so `config-check` and the load never disagree; see "Whole-number settings are plain Go integers".
3. **Relations.** Go code checks what a schema cannot: cross-references, uniqueness, overlaps, credential roles, and signing pairs. Every failure is reported.

Alternative weighed: one pass that reports schema and relation failures together. A relation rule on a malformed value would report noise, such as an overlap between two invalid grants.

### A failure is a rule, a path, and fixed text

Each failure is `{rule, path, text}`. `rule` is a stable identifier from the catalogue below, and `text` is that rule's fixed text. `path` is the path of keys from the top of the file to the setting, joined with `.`, such as `stores.keeper.isles.work.leaseHours`. A list entry's segment is its index, starting at 0. A segment that is not made only of ASCII letters, digits, `_`, and `-` is written as a JSON string, so `fields."github.daily"` stays one segment and a path never holds a space or a control character. A failure of the whole file has the path `.`.

`config-check` prints each failure as one line, `RULE PATH TEXT`, on standard error, in file order, and exits 69. A valid file prints `config.json is valid` and exits 0.

A path holds keys and never a value. Keys are printed even when unknown: a user who misspells a key needs to see which one. The owner approved this narrowing of the fixed-text invariant on 2026-11-30, as proposal.md records.

### The rule catalogue

The catalogue comes from the branch's `service/config-diagnostics.json`, reduced by `unify-github-routes` and by merges where the path now says what the identifier said. The file moves into `internal/config`.

| Tier | Rule | Text |
| --- | --- | --- |
| File | `config-open` | cannot open broker config.json |
| File | `account-home` | cannot locate account home |
| Parse | `invalid-config` | invalid broker config.json |
| Parse | `duplicate-key` | config.json repeats an object key; remove the duplicate |
| Schema | `unknown-setting` | config.json has an unknown setting |
| Schema | `setting-case` | config.json uses a different case for a setting |
| Schema | `stores-required` | config.json needs a stores object |
| Schema | `stores-object` | stores and isles must be objects |
| Schema | `unsupported-store` | unsupported secret store type |
| Schema | `store-settings` | invalid secret store settings |
| Schema | `isles-required` | a secret store needs at least one isle |
| Schema | `isle-name` | invalid isle name |
| Schema | `lease-hours` | leaseHours must be a whole number from 1 to 2562047 |
| Schema | `keeper-mapping-required` | Keeper needs at least one field mapping |
| Schema | `keeper-mapping` | invalid Keeper field mapping |
| Schema | `keychain-mapping-required` | Keychain needs at least one item mapping |
| Schema | `keychain-mapping` | invalid Keychain item mapping |
| Schema | `onepassword-account` | 1Password account must be a non-empty string |
| Schema | `onepassword-service-account` | 1Password serviceAccount must be a boolean |
| Schema | `onepassword-method` | 1Password needs an account or serviceAccount enabled |
| Schema | `onepassword-mapping-required` | 1Password needs at least one reference mapping |
| Schema | `onepassword-mapping` | invalid 1Password field mapping |
| Schema | `tool-path` | a tool path must be absolute |
| Schema | `github-route` | a GitHub route needs a login and a credential name |
| Schema | `github-grant` | a GitHub grant must be OWNER/REPO or OWNER/* |
| Schema | `github-upstream` | upstreamRepositories and a gistGitCredential of "upstreamCredential" need upstreamCredential |
| Schema | `github-gist` | gistGitCredential must be "credential" or "upstreamCredential" |
| Schema | `github-app` | invalid GitHub App route |
| Schema | `github-app-set` | each GitHub App set needs a valid name and metadata: read |
| Schema | `github-app-permission` | invalid GitHub App repository permission or level |
| Schema | `bitbucket-read` | bitbucketRead needs an account email, workspace/repository and credential name |
| Schema | `bitbucket-git` | bitbucketGit needs a credential name, workspace grants and an email for openchamber-basic |
| Schema | `signing-pair` | signingCredential and signingKey go together; signingKey must be absolute or start with ~/ |
| Relations | `mapping-duplicate` | a credential is mapped by more than one isle |
| Relations | `unmapped-credential` | no isle maps this credential |
| Relations | `grant-owner` | GitHub App repositories must be exact repositories of one owner |
| Relations | `github-identity-overlap` | GitHub repository grants overlap across routes |
| Relations | `github-upstream-grant` | an upstream repository is granted by the same route |
| Relations | `github-gist-overlap` | gistGitCredential can be set on only one GitHub route |
| Relations | `github-app-overlap` | GitHub App repository grants overlap |
| Relations | `github-app-identity-overlap` | GitHub App repository overlaps an exact route grant |
| Relations | `signing-pair-conflict` | each signing key and credential must name only one signer |
| Relations | `credential-role-conflict` | a credential name cannot be shared between these routes or signing roles |
| Relations | `locator-role-conflict` | a store locator cannot be shared between these routes or signing roles |

Removed from the branch catalogue: `github-identity`, `github-personal-wildcard`, `github-personal-grant`, `personal-signing-credential`, `personal-signing-path`, and `signing-personal-conflict`, with the routes and signer that `unify-github-routes` removes. Merged: every "needs a configured credential" clause into `unmapped-credential`; `github-named-grant` and `github-app-owner` into `github-grant` and `grant-owner`; `gh-path`, `bkt-path`, and `keeper-path` into `tool-path`; `unknown-tool` into `unknown-setting`; `github-identities` into `github-route`; `work-signing` into `signing-pair`. After `unify-github-routes` removes `owner`, the App's single-owner rule is the only owner rule, so `grant-owner` keeps the App's text.

### Whole-number settings are plain Go integers

`leaseHours`, `appId`, and `installationId` are plain Go `int` fields, decoded by `encoding/json` with no custom code: no `json.Number`, no `broker-integer` format, and no rule that reads a number's written form. The owner chose this on 2026-11-30.

Go's decoder refuses a JSON number with a fraction or an exponent for an `int` field, such as `1.0` or `1e0` (`json: cannot unmarshal number 1.0 into Go struct field ... of type int`). JSON Schema's `integer` type accepts `1.0`, so the schema alone would pass a value that the daemon's load refuses. The schema tier therefore ends with the same typed decode that the load runs. A refusal is a `*json.UnmarshalTypeError`, whose `Field` holds the full path from the root, including map keys such as isle names (`stores.keeper.isles.work.leaseHours`). The check reports it under the setting's own rule with that path and the rule's fixed text: `lease-hours` for a `leaseHours`, and `github-app` for an `appId` or `installationId`. The error's `Value`, which holds the number, is never printed.

`encoding/json` returns only the first type mismatch of a decode. A file with two such values therefore reports one, and the second appears once the first is fixed. Reporting both would need the per-field decoding that this decision removes.

### No email format

The branch's `broker-bitbucket-email` format checked an exact address form. An email setting is now a non-empty string. Bitbucket rejects a wrong address at the first request, and the `openchamber-basic` check still compares the stored email with the configured one.

### Read, check, and save

- `Read(path)` returns one of: no file; the parsed configuration with the SHA-256 of the file's bytes; or the failures of `Check`. It never returns contents of a file that fails.
- `Check(bytes)` returns the failures, empty for a valid draft. It opens no store, contacts no provider, and writes nothing.
- `Save(path, draft, hash)` checks the draft, then takes an exclusive `flock` on `STATE/config.lock`, reads the current file, compares its SHA-256 with `hash`, writes the draft to a temporary file in `STATE` with mode `0600`, syncs it, and renames it over `config.json`. A first save passes the empty hash and succeeds only when no file exists. A failed check, a changed file, or a failed write leaves `config.json` as it was. The lock covers writers that use `Save`; a hand edit between the read and the rename is caught by the hash only up to the rename, which is the same window an editor has.

The state directory rules in `docs/reference.md` apply: `Save` refuses a state directory with another owner, another mode, or a symbolic link.

### Detection reports facts on disk

`Detect` returns:

| Item | Fact | How |
| --- | --- | --- |
| Keeper | Commander's path, or not found | `tools.keeper` from a valid `config.json`, else `/opt/homebrew/bin/keeper`, then `/usr/local/bin/keeper`, as the broker resolves it today. |
| 1Password | Desktop app installed, or not | `/Applications/1Password.app` exists with bundle ID `com.1password.1password`. |
| Keychain | Usable, or unavailable with a reason | The running program's code signature holds the broker's Keychain access group. The one reason today: this build is not signed for the broker's Keychain access group. |
| Git | Path and version, or not found | Resolve `git` as the route builder does and run `git --version`. |
| `gh`, `bkt` | Path, or not found | The broker's tool resolution. |
| Touch ID | Available now, or not | `LAContext canEvaluatePolicy:` with `LAPolicyDeviceOwnerAuthenticationWithBiometrics`, which evaluates without a prompt. |

Detection runs no store program, opens no store, reads no lease, writes no file, and raises no prompt. Whether a store's one-step method works is not a fact on disk. The configuration app runs a ready check when the user chooses the store, and that check may raise the store's own prompt; `add-config-app` specifies it.

The macOS version is not reported. Its only use was a limit of the token guide that `add-token-guide` removes.

## Risks / Trade-offs

- **A key written as a secret is printed.** → The owner approved the narrowing. The output goes to the owner's own terminal or Work Status, and the text says which rule the key broke.
- **Output parsers break.** → The broker is prerelease. The format is one line per failure with three space-separated fields, the last of which is free text.
- **Hand edits race a save.** → The hash comparison catches every edit before the save reads the file. The remaining window is the rename itself.

## Migration Plan

None. The packages replace the code in `main` in one change.

## Open Questions

None.
