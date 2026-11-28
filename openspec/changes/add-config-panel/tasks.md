# Tasks

## 1. Prove the form stack

- [x] 1.1 Build a throwaway page with `@rjsf/core`, `@rjsf/validator-ajv8`, and `preact/compat` over a cut-down draft 2020-12 schema that has an isle map, a `fields` map, and one route. In a browser test, add an isle, rename a credential, change a route's credential, and receive a rejection through `extraErrors`. Verify that each edit reaches `onChange` and that the rejection shows on the field.
- [x] 1.2 Record the outcome in `design.md` decision 4: keep `preact/compat`, or switch to React, and keep draft 2020-12 or restrict the keywords. Verify that later tasks name the chosen stack. Delete the throwaway page.

## 2. Schema and validation in the broker

- [x] 2.1 Write `config.schema.json` for every top-level setting and route, with a title and a description on each setting and `format: "broker-credential"` on each credential field. Verify with a Go test that every configuration under `testdata/` and `config.example.json` matches it.
- [x] 2.2 Register one schema fragment per store type beside its constructor and compose the fragments under `stores` at load. Add the planned store list with KeePass and Encrypted file. Verify with a test that a stub store type registered in the test appears in the composed schema and that a planned type is rejected with `unsupported secret store type`.
- [x] 2.3 Add `github.com/santhosh-tekuri/jsonschema/v6` and validate in `loadConfig` before the Go rules. Map each schema keyword location to a fixed diagnostic, with `invalid broker config.json` as the default. Verify that every canonical case of the existing configuration tests gives the same acceptance and diagnostic. Test duplicate keys, noncanonical case, and an unknown key with private text; none of these diagnostics may include text from the file.
- [x] 2.4 Delete the Go shape checks that the schema covers and keep the rules listed in `design.md` decision 3. Verify that `go test -race ./...` and `go vet ./...` pass, that the tests of the deleted checks still pass against the schema, and that each kept rule still has a failing-case test.
- [x] 2.5 Give every configuration diagnostic a constant rule identifier. Print it in square brackets after the diagnostic in `config-check`, and add it to the daemon's status reply beside the diagnostic. List the identifiers in `docs/reference.md` and `docs/troubleshooting.md`. Verify with a test that triggers every rule and finds an identifier on each, with no identifier used twice and no text from the file in any of them.
- [x] 2.6 Add `agent-credentials-broker config-schema`. Document it in `docs/reference.md`. Verify with a test that it prints the composed schema, exits 0, and opens no socket.

## 3. Service routes

- [x] 3.1 Add `GET /config`: run `config-schema` and `config-check` with a constructed environment, and send the configuration with its SHA-256 only when `config-check` exits 0. For an invalid file, send the fixed diagnostic, its rule identifier, and the path. Verify in `test/service.test.js` with a stub broker program, including a file that holds an unknown key with marker text: the marker appears in no response.
- [x] 3.2 Add `POST /config/check` and `POST /config/save`: write the draft to a `0600` temporary file in the state directory, run `config-check FILE`, and for a save compare the SHA-256 of `config.json` with the one from load, then rename. Accept a body of up to 64,000 bytes on the config routes only. Verify with tests for a valid save, a rejected draft (file unchanged, fixed diagnostic and rule identifier, and an identifier with other characters is not forwarded), a changed file (file unchanged), a first save with no file, a leftover temporary file, and a broker program that is missing.
- [x] 3.3 Add `POST /config/scan`: look for `gh`, `bkt`, Keeper Commander, Git, the signed build's bundle, and `1Password.app` in the two `Applications` folders as files, and read the open project's remotes with the route tool's remote parsing. Verify with tests that use a temporary directory tree: a tool in a searched directory, a tool only elsewhere on `PATH`, an unsigned build, the 1Password app present and absent, a checkout with GitHub and Bitbucket remotes, and a directory outside a working tree. Verify that a stub tool that records its invocation is never run, and that the service's searched directories equal the broker's.

## 4. Form module

- [x] 4.1 Create the RJSF form module on `preact/compat`, with Ajv draft 2020-12 validation, the adapter interface `load`, `check`, `save`, and `scan`, and a stub adapter. Verify with a test that mounts the form against the stub with no OpenChamber SDK loaded.
- [x] 4.2 Write the RJSF templates for objects, maps with editable keys, string lists, and fields, sized for 360 px, with fitted templates for isles, the GitHub and Bitbucket routes, and signing. Read theme colors from CSS variables. Verify with browser tests at 360 px and 480 px that no screen scrolls horizontally and that `githubApps`, `bitbucketRead`, and `tools` render from the schema.
- [x] 4.3 Write the credential widget and the generated `uiSchema`. Fill the credential `enum` from the draft's isles before each render. Disable a name that the credential roles forbid and show the reason. Verify with widget tests for a free name, a name that another provider's route uses, a signing passphrase, and a name mapped in the same draft.
- [x] 4.4 Refuse a locator with the form of a GitHub token, a 1Password service account token, a PEM private key, a Keeper One-Time Share link, or a Bitbucket credential in raw Atlassian API token or base64-encoded Basic form, and flag a locator with an outer space. Verify with tests that a refused value is absent from the draft and from every adapter call.
- [x] 4.5 Render a store type from its fragment alone. Verify with a test that gives the form a schema with an unseen store type and adds an isle of that type.

## 5. Panel screens

- [x] 5.1 Build the overview: stores with their isles, routes with a plain title and the config key beneath, and the count of unsaved changes. Show lease state from the service's `/state` route. Verify with a browser test against the stub adapter and the `testdata/work` configuration.
- [x] 5.2 Build the first-run screen from `scan` and the schema: the three tiers in order, planned stores marked as not available, a store without what it needs listed last with that need named, and the offer to set `tools.NAME` for a tool found elsewhere on `PATH`. Verify with tests for each scan case of task 3.3.
- [x] 5.3 Build the add-isle and edit-route screens on the form module, with repository suggestions from the scan's remotes that the user accepts one at a time. Verify with tests for a matching owner, a non-matching owner, and no open project.
- [x] 5.4 Build the review: each change with its earlier and new value, and the isles to renew. Verify with tests for a changed locator, an added repository, and a new isle, and verify that no adapter `save` call happens before the user confirms.
- [x] 5.5 Build save and its failures: the rejected draft with the broker's diagnostic and an action chosen from the rule identifier, the changed file, the invalid file on disk, and no answer. Use the text in `design.md` decision 10. Verify with one test per case that the message states what happened, that the action exists, and that the draft survives.
- [x] 5.6 Review every string in the panel and in the schema's titles and descriptions against the rules in `design.md` decision 10. Verify with a generated list of all strings that a reviewer reads in one place.

## 6. Package and documentation

- [x] 6.1 Add the panel entry to the manifest and build the panel like the Work Status page, with a hashed bundle. Verify with `bun run build`, `bun run openchamber-guest-check .`, and `bun run test`.
- [x] 6.2 Extend `tools/check-install.mjs` to load `GET /config` and save a draft through the installed service with temporary state. Verify that the check passes against the signed package using a temporary state directory.
- [ ] 6.3 Find out whether a manifest that gains a panel entry needs a reinstall or a new approval in OpenChamber, from its documentation or a scratch install. Write the step in `docs/setup.md`. Verify that the documented step matches what the scratch install showed.
- [x] 6.4 Rewrite `docs/setup.md` "Write config.json" to lead with the panel and keep the hand-edit steps. Add the panel to `docs/usage.md`, its messages to `docs/troubleshooting.md`, and the widened bridge rule and the schema decision to `docs/design.md`. Update `AGENTS.md` where it describes who edits `config.json`. Verify with `node tools/check-doc-links.mjs`.

## 7. Integration

- [x] 7.1 Run `go test -race ./...`, `go vet ./...`, `bun run test`, `bun run build`, and `bun run openchamber-guest-check .`. Verify that each passes.
- [ ] 7.2 With the owner's agreement, and batched with the one daemon restart that the new build needs: restart the daemon, unlock two isles, then open the panel, add a repository to a route, review, and save. Check that both isles keep their deadlines after the save, and that the broker grants the repository after an isle renews in Work Status.

## Workflow follow-up

- Archive the change after the project's review requirements are satisfied.
