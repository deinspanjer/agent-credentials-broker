# Design

## Context

See `proposal.md` for the motivation. These facts shape the approach:

- **The daemon reads `config.json` on demand.** It reads the file at each status request, unlock, and renewal, and it never caches or watches the file. No code writes the file today.
- **Validation lives in Go.** The decoder rejects unknown keys, each store constructor validates its own isle settings, and route rules run after decoding. `config-check [FILE]` runs the same rules without a daemon.
- **Diagnostics are fixed text.** The broker reports the first failed rule as a constant string and never repeats a key or value from the file.
- **The extension service is a narrow bridge.** It forwards an allowlist of lease state, the daemon's public key, and sealed input. It runs with the user's access and already declares that it executes `agent-credentials-broker`.
- **An extension page is sandboxed.** OpenChamber loads it in an `allow-scripts` frame with an opaque origin. The page loads only its own package files, and it reaches the service through `host.serviceRequest`, with a request body of at most 64,000 bytes (`@openchamber/sdk` 2.8.0, `GUEST_REQUEST_BODY_MAX`). The frame policy permits `unsafe-eval`, which Ajv needs to compile a schema (`frame-policy.js` in the same package).
- **OpenChamber offers no Settings page to an extension.** Its documentation lists a per-extension Settings page as rejected. A rail side panel is the surface for a form.

## Goals / Non-Goals

**Goals:**

- One schema describes `config.json` for the broker, the panel, and any other editor.
- A store type added in Go appears in the panel with no panel change.
- The broker stays the only judge of a valid configuration. The extension never replaces `config.json` with a draft that the broker has not checked.
- The form is a plain web module that another host can mount.

**Non-Goals:**

- A new `config.json` key, a renamed term, or a migration.
- Unlock, renewal, or lock in the panel. Work Status keeps them, and it stays the only place that takes unlock input.
- KeePass or encrypted-file stores. The panel lists them as not available.
- The panel on the phone. The manifest does not opt the panel into the mobile shell.
- A rule in the broker that rejects a locator with the form of a secret. Only the panel refuses such a value.
- A broker command that writes `config.json` or scans the Mac. The extension service does both.

## Decisions

### 1. The extension service writes config.json

The service gains four routes:

| Service route | What the service does | Result |
| --- | --- | --- |
| `GET /config` | Runs `config-schema` and checks a snapshot of the file through `config-check` | Schema and the snapshot's SHA-256, with either the valid configuration or the fixed diagnostic |
| `POST /config/check` | Writes the draft to a temporary file and runs `config-check FILE` on it | Valid, or the fixed diagnostic |
| `POST /config/save` | Checks as above, compares the file's SHA-256 with the one from `GET /config`, and renames the temporary file over `config.json` | Saved, rejected with the diagnostic, or changed on disk |
| `POST /config/scan` | Looks for stores, tools, and remotes (decision 7) | Stores, tools, and remotes |

The temporary file has mode `0600` and lives in the state directory, so the rename stays on one volume. A draft holds no secret. Each check gets its own file. The service deletes that file when done and removes leftovers from exited services before checking again. Each broker command runs with a constructed environment.

The config routes accept a body of up to 64,000 bytes, the host's own limit for a service request. The other routes keep their limit.

Load and save carry the configuration as JSON text. The broker checks the same bytes that the service returns or writes; parsing an outer request must not collapse duplicate draft keys or round a configuration integer.

Alternatives weighed:

- **A `config-write` command in the broker.** It gives a second host one command to reuse. It costs a command, a digest flag, and an exit code, for a write that the existing `config-check FILE` already guards. A second host can repeat the four steps, and the command can follow when such a host exists.
- **A daemon action writes the file.** A save would then need a running daemon, and the socket would gain a write operation. Any process of the user can already write the file, so the action would add surface and no protection.
- **The page writes the file through the host's file API.** It needs a new permission approval and splits the check and the write into two calls from the page.

Hand edits stay supported beside the panel. The hash comparison protects a hand edit from a save, and the documentation names the panel first. Making the panel the only writer would break agents and scripts that edit the file today.

### 2. A hand-written schema is the source of truth for the shape

`config.schema.json` is embedded with `go:embed`. Each store type registers one schema fragment beside its constructor, and the broker composes the fragments under `stores` when it loads. The schema uses JSON Schema draft 2020-12.

The broker validates with `github.com/santhosh-tekuri/jsonschema/v6`. Its only non-test dependency is `golang.org/x/text` (its `go.mod` at v6.0.3).

Alternatives weighed:

- **Generate the schema from the Go structs** with `github.com/invopop/jsonschema`. The configuration uses `json.RawMessage`, an ordered map, and custom unmarshalers, which a generator cannot describe. The titles and descriptions that the form shows need hand-writing either way.
- **Publish the schema and keep validating only in Go.** The schema would then be documentation that can drift from the rules.

The schema carries `title` and `description` on every setting. `format: "broker-credential"` marks a string that names a credential, and `x-locator` marks a field for an exact locator. `x-rule` and `x-rules` associate schema locations and keywords with fixed diagnostics. `x-planned-stores` names the planned types with their titles. Planned types stay out of `stores`, so the broker rejects them.

The broker registers formats for a Bitbucket mailbox and an integer written without an exponent or decimal point. These formats preserve the existing parser rules.

### 3. Schema failures map to fixed text

The validator's messages quote keys, values, and paths from the file, so the broker never forwards them. A table maps the schema location of a failed keyword to one constant diagnostic and its rule identifier. The key of the table comes from the schema, never from the file. A failure with no entry reports `invalid broker config.json`. The existing diagnostics keep their text, so `docs/troubleshooting.md` stays correct.

When several rules fail, the diagnostic can differ from the one the earlier decoder reported first. Each is still one fixed text.

The Go checks that the schema covers are deleted in the same change, so each shape rule lives only in the schema. The existing tests for those rules keep their inputs and their expected diagnostics and now exercise the schema. Every canonical configuration that the broker accepted before stays accepted. These rules stay in Go because JSON Schema cannot state them:

- A route's credential is mapped by an isle, and by one isle only.
- The credential roles, by credential name and by store locator.
- One `gistGitCredential` grant across the GitHub routes.
- A repository's owner equals the route's login or owner. Grants do not overlap across identities and Apps. An App's repositories have one owner.
- A signing key pairs with one credential, and a work signer differs from the personal signer.

The decoder rejects repeated object keys before parsing collapses them. The schema identifies the fixed settings, so a spelling that differs only by case gets a distinct diagnostic. User-chosen map keys still match exactly. The decoder preserves store and isle order for Work Status.

### 3a. Every diagnostic has a rule identifier

Each configuration diagnostic, from the schema table or from a Go rule, carries one identifier such as `unknown-setting` or `credential-role-conflict`. The identifier is a constant in the source beside the diagnostic's text. `config-check` prints `DIAGNOSTIC [IDENTIFIER]` on one line, and the daemon's status reply carries the identifier in its own field beside the diagnostic. The service forwards an identifier only if it is lowercase letters, digits, and hyphens. Work Status keeps showing the diagnostic alone.

The panel maps identifiers to the routes or settings that a rule concerns, and uses that to offer an action. Matching the diagnostic's wording was the alternative. A reworded message would then break the panel without any test of the broker failing.

A caller that compares the whole line of `config-check` with a diagnostic must now compare the start of the line. `docs/reference.md` and `docs/troubleshooting.md` list the identifiers.

### 4. The form is RJSF with its own templates, on preact/compat

The panel uses `@rjsf/core` and `@rjsf/validator-ajv8` with no theme package.

- The schema is mostly maps with user-chosen keys: isles, `fields`, named identities, Apps, and permission sets. RJSF renders `additionalProperties` with editable keys.
- `extraErrors` places the broker's diagnostic on a field.
- A new store type renders from its fragment.

A minified production bundle of RJSF 6.11.1 with React 19.3.1 is about 598 KB (194 KB gzip). With `preact/compat` 10.27.2 it is about 413 KB (139 KB gzip). The package files load from disk, so the size costs parse time, not a download.

Alternatives weighed:

- **JSON Forms 3.8.0.** Its vanilla renderers still require React (their peer dependencies), a minified bundle is about 475 KB, and it expects a second UI schema per store type.
- **A renderer of our own on Ajv.** It would be smaller, and it would have to rebuild `$ref` resolution, map editing, and error placement. Each new store schema could use a keyword that it skipped, which defeats the open-ended store list.

RJSF runs on `preact/compat`; its validator uses Ajv's 2020 class for the draft 2020-12 schema.

The panel draws RJSF's fields with its own templates, so the layout fits 360 px, and it reads the host's theme tokens as CSS variables.

Every setting in the schema renders, because the form is generated. The isles, the GitHub and Bitbucket routes, and signing get fitted templates. `githubApps`, `bitbucketRead`, and `tools` use the generated layout. Shipping fewer routes with the rest read-only would send the user back to the file for them.

### 5. Credential pickers are a widget fed from the draft

Before each render, the panel fills the `enum` of the schema's credential definition with the names that the draft's isles map. The validator then reports a dangling name by itself. A generated `uiSchema` gives every `broker-credential` field the credential widget. The widget reads the mapped names, their isles, and the routes that use each name from the form context. It disables a name that the credential roles forbid and shows the reason.

The panel's copy of the role rules is a hint. The broker's check at save is the authority.

### 6. The form reaches its host through four operations

The form module takes an adapter with `load`, `check`, `save`, and `scan`. The OpenChamber adapter calls the service routes of decision 1. A stub adapter serves the tests and proves that the form needs no OpenChamber.

The draft lives in page memory only. The panel shows lease state from the service's existing `/state` route.

### 7. The service discovers stores and tools by looking for files

The service checks for `gh`, `bkt`, and Keeper Commander in the configured `tools` paths and the two directories that the broker searches, then elsewhere on `PATH`. It checks for the signed build's application bundle beside the installed programs, for Git, and for `1Password.app` in `/Applications` and in the user's `Applications` folder, the two folders where macOS keeps applications. It reads the remotes of the open project with the remote parsing that the checkout route tool already uses. It never runs a tool that it finds, because a vault CLI can prompt.

A wrong hint costs little: the broker still resolves tools by its own rules at unlock. A `config-scan` command in the broker would remove the second copy of the two directory names, and it would add a command and a detection hook per store type.

The panel orders entries by tier: stores and tools that macOS always has, then entries that the service found, then the rest. A store is found only when what it uses to unlock on the Mac is present: Keeper Commander for Keeper, the desktop app for 1Password. Otherwise the store sits in the last tier with what it needs named, and it can still take an isle, because each has a second unlock method that needs nothing on the Mac. A store type without a detection in the service is treated the same way.

The broker reads 1Password through its SDK and the desktop app, or with a service account token. It never runs the `op` CLI, so `op` on `PATH` says nothing about whether an unlock can work. The service cannot see whether the app's setting to integrate with other apps is on, so the found entry names that setting. GitHub App sits in the last tier as a supported route that needs an isle first. KeePass and Encrypted file come from the schema's planned list.

### 8. The contents of a valid config.json cross the bridge

This decision widens a rule. Until now only the public key, sealed input, and allowlisted lease state passed between the service and a page, and `docs/design.md` states that a page never receives store values. That statement stays true: a store value is a secret, and the panel never holds one. What newly crosses is the configuration: credential names, store locators such as field labels and record UIDs, logins, account emails, and repository names.

Three limits apply:

- The service sends the file only when the broker's check accepts it. A file with an unknown key can hold a pasted secret, so the panel shows only the diagnostic and the path for an invalid file. Loading an invalid file for repair in the panel was the alternative.
- The panel refuses a locator with the form of a secret before the value enters the draft.
- The service forwards a diagnostic only as fixed text, as it does today.

The alternative to sending the file is locators that the page can set and never read back. Edits would then be blind, and the review could not show what changed.

### 9. The review lists changes and names the isles to renew

The review shows each change with its earlier and its new value. It names an isle to renew when the isle's settings or its credential mappings changed. It makes no finer prediction of when a change takes effect. `docs/reference.md` holds those rules, and a copy of them in the panel could drift.

### 10. UI text

Titles and descriptions of settings come from the schema, so the broker's documentation and the panel use the same words. The panel's own text follows these rules:

- A message states what happened, then the action. It offers the action as a button where one exists.
- A message adds no reassurance and repeats no label.
- Store, isle, credential, and route keep the meanings in `docs/reference.md`.
- A route shows a plain title with its config key beneath, for example **Your GitHub account** above `githubIdentity`.
- The broker's diagnostic appears as the broker wrote it, without its rule identifier. The panel's own reading of the cause is a separate sentence.

Starting text for the messages:

| Situation | Text | Actions |
| --- | --- | --- |
| No file | No config.json found. The panel creates the file when you save the first isle. | |
| Planned store | Not available in this build. | |
| 1Password found | 1Password.app found. Turn on Integrate with other apps in its Developer settings. | Add isle |
| 1Password not found | Needs the 1Password app with Integrate with other apps turned on, or a service account token. | Add isle |
| Keeper Commander not found | Needs Keeper Commander to unlock on this Mac, or a One-Time Share link. | Add isle |
| Tool outside the searched directories | Found at PATH. The broker looks only in /opt/homebrew/bin and /usr/local/bin. | Set tools.NAME to PATH |
| Label with an outer space | This label ends with a space. Keeper matches labels exactly. | Remove the space |
| Secret-shaped locator | This value has the form of a GitHub token. Enter the label of the field that holds the token. | |
| Role conflict in a picker | ROUTE uses it. GitHub and Bitbucket routes cannot share a credential. | |
| Review, changed isle | Renew ISLE in Work Status after you save. | |
| After a save | Renew ISLE in Work Status. | |
| Rejected draft | The broker rejected the draft. config.json is unchanged. | Edit ROUTE |
| Changed on disk | config.json changed outside this panel. Saving would overwrite that change. | Load the file and discard the draft |
| Invalid file on disk | The broker rejected config.json at PATH. | Check again. Replace with a new configuration |
| No answer | The broker did not answer. The draft is still in this panel. | Try again. Copy the draft as JSON |

## Risks / Trade-offs

- [The schema rejects a canonical configuration that the Go checks accepted] → Test every fixture and the existing configuration cases. Test duplicate keys and noncanonical setting case separately.
- [The panel's role rules drift from the broker's] → The broker's check decides every save.
- [`preact/compat` fails under editing] → The first task decides. React is the fallback and costs 185 KB.
- [A hash comparison then a rename leaves a short window] → The service compares immediately before the rename. A hand edit inside that window is lost, as it would be with two hand editors.
- [The service's tool directories differ from the broker's] → A test compares the service's list with the broker's. A wrong hint changes no unlock.
- [A new daemon binary needs a restart, which locks every isle] → The schema validation ships in one build, and the documentation tells the user to restart once.
- [A manifest that gains a panel entry may need the extension reinstalled or approved again] → A task checks what OpenChamber asks for, and `docs/setup.md` states the step.

## Migration Plan

1. Install the new build. The panel works at once, because loading, checking, and saving need no daemon.
2. Restart the daemon once, at a time the user chooses. The daemon then validates with the schema. Every isle locks, as with any restart.
3. To go back, reinstall the earlier build and restart the daemon. `config.json` needs no change in either direction.
