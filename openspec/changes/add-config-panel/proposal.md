# Proposal

## Why

A user configures the broker by writing `config.json` by hand, or by asking an agent to write it. The file joins stores, isles, credential names, and routes by name, and the broker reports only the first failed rule, without a location. A person who wants one more repository or one more isle has to learn the whole file first.

## What Changes

- **A configuration panel.** The extension adds a rail side panel that shows the stores, isles, and routes of `config.json` and edits them as a form. The panel fits a width of 360 to 480 px.
- **Store discovery on first run.** The panel lists what the Mac always has (macOS Keychain, Git), then what it finds (Keeper Commander, 1Password, `gh`, `bkt`), then what else exists (KeePass and an encrypted file, both marked as not available, and GitHub App).
- **Open-ended stores.** A store type appears in the panel from its schema. A new store type needs no panel code.
- **Credential pickers.** A route selects its credential from the names that the draft's isles map. An option that the credential roles forbid is disabled and states the reason.
- **Repository suggestions.** The panel can suggest repositories from the Git remotes of the open project. The user accepts each one.
- **Review, then save.** The panel lists each change and when it takes effect. A save runs the broker's check first and replaces the file only if the file is unchanged since the panel read it.
- **A published schema.** The broker validates `config.json` against a JSON Schema at load and prints that schema with `agent-credentials-broker config-schema`. The shape rules of the file live only in the schema. Each schema failure reports fixed text, and every configuration that the broker accepts today stays accepted. Each diagnostic also carries a stable rule identifier, which the panel uses to find the setting to change.

The change adds no `config.json` key. The words store and isle keep their meaning.

No operation in this change uses a credential, opens a store, or reads a lease. The panel user triggers each operation through the extension service. The service writes `config.json` only after the broker's `config-check` accepts the draft, and only if the file is unchanged since the panel read it. A rejected draft or a changed file leaves `config.json` as it was. Unlock, renewal, and lock stay in Work Status.

### One rule is widened

Today only the public key, sealed input, and an allowlist of lease state cross between the extension service and a page. An editor has to show and send the contents of `config.json`: credential names, store locators such as Keeper field labels and record UIDs, logins, account emails, and repository names. These are identifiers, not secrets, and they pass through the OpenChamber host, which the design already trusts. The panel sends the file to the page only when the broker's check accepts it, and it refuses a locator that has the form of a secret. `design.md` decision 8 gives the limits.

## Capabilities

### New Capabilities

- `config-panel`: How a user reads and edits the broker's configuration in a side panel: store discovery, isles, routes and their credential pickers, review, save, and the messages for each failure.
- `config-schema`: The JSON Schema that the broker publishes for `config.json`, how store types contribute to it, and how the broker validates against it.

### Modified Capabilities

None. Configuration that the broker accepts today stays accepted, and its diagnostics stay fixed text.

## Impact

- **Daemon and CLI (Go):** an embedded schema with one fragment per store type, schema validation in the load path in place of the Go shape checks, and the command `config-schema`. One new module dependency, `github.com/santhosh-tekuri/jsonschema/v6`.
- **Extension service:** four routes that load, check, save, and scan. The service writes `config.json` and keeps its declared `exec` permission.
- **Extension package:** a panel entry in the manifest, built like the Work Status page. New build dependencies: `@rjsf/core`, `@rjsf/utils`, `@rjsf/validator-ajv8`, and `preact`.
- **Documentation:** `docs/setup.md`, `docs/reference.md`, `docs/usage.md`, `docs/troubleshooting.md`, and `docs/design.md`.
- **Rollout:** the schema-validating daemon is a new binary, so it starts after one daemon restart, which locks every isle.
