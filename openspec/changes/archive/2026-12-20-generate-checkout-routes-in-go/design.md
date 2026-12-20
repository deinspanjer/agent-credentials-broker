# Design

## Context

`plugin/index.js` checks saved inputs before starting a shell. On a miss it launches JavaScript to import the installed generator. That generator calls the Go broker for grants and URL normalization. The extra launch assumes the host executable accepts Node flags or that a working `node` is on the search path. [Electron documents](https://www.electronjs.org/docs/latest/api/environment-variables#electron_run_as_node) that running as Node depends on a launch variable and a packaging option.

## Goals / Non-Goals

Keep cache hits local to the plugin and give shell setup and inspection one offline route builder. Leave provider access, daemon state, the POSIX guard, and JavaScript used by other extension features alone. The separate `route-server-git` proposal owns any future changes to server Git.

## Decisions

### Run the installed broker on a cache miss

Invoke the stable `current/bin/agent-credentials-broker` directly with an internal build command and the existing timeout. Supply the checkout, expected common directory, build identity, stable bin path, state root and Git search path separately from the minimal Git environment. Keep checkout overrides for shell setup. Recheck the common directory and selected Git before publishing. Never run an executable supplied by the checkout as the broker.

Setting Electron's launch flag would leave Bun dependent on external Node. Importing the generator into the host could keep old code after an upgrade. A daemon request would make offline setup depend on a running service. A fresh Go command handles all three cases. In `broker.c4`, show the plugin invoking Broker commands in the integration view and describe route generation there.

### Share one Go implementation

Use the existing Go configuration checks, grant selection data and URL normalization in process. Read Git inputs locally, evaluate all fetch and push targets, and generate credential-free includes with the existing signing, refusal and public-read rules. Keep raw URLs out of arguments, diagnostics and saved results. Keep fixed failure messages and constructed child environments. A builder error stops shell setup; a valid refusal still installs the refusal settings.

`checkout-route show` evaluates the same decision in memory. `exclude` and `include` change only the marker for the requested checkout's real common directory. These commands ignore ambient checkout overrides. Remove the old script and the two internal JSON commands after migrating their callers, including the build smoke check. A forwarding script would keep Node in the documented setup path.

### Keep the existing cache contract

Keep the version 2 paths and record shape so exclusions and the last complete route survive invalid configuration edits. Include the plugin and installed broker in the build identity. Preserve stamp precision, ordered config sources, Git overrides and the selected Git path. Compare the saved inputs against the plugin's computation in tests: a serialization mismatch would rebuild on every shell.

Snapshot inputs before reading remotes. Stage private files in the route directory, check exclusion again, replace includes by rename and publish the result last. Preserve the existing invalid-configuration rule, including an unrouted checkout with no saved result. Clearing state at upgrade would lose those protections.

## Risks / Trade-offs

- A translation error can select the wrong signer or transport. Exercise effective Git behavior and credential-recording stubs across the existing fixtures.
- A pre-change plugin still in memory expects the deleted script. Load the new plugin with its matching package. The replacement test starts with the native plugin and changes the broker beneath it.

## Migration Plan

Ship the plugin and binary together. Replace scripted commands and refusal guidance with the native CLI. Reload the extension for the initial migration. For rollback, restore the matching previous package and reload its plugin. Keep the state directory intact in both directions.

## Candidate ADRs

None. The executable boundary is reversible and keeps the configuration and credential decisions in ADRs 2, 3 and 5.
