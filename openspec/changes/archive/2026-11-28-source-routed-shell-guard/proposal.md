# Proposal

## Why

In a routed POSIX agent shell, the plugin puts eight lines of shell before every agent command. The checks must run after the shell's startup files, so they cannot move into the environment. The host shows the rewritten command, so each command that a person reads or approves starts with the same block of shell, and the agent's actual command sits at the end.

## What Changes

- The build installs `bin/routed-shell.sh`. It holds the existing checks: remove `gh` and `bkt` startup functions, put `bin/` back first on `PATH`, and exit 64 with the existing message if the CLI wrappers or the checked Git do not resolve.
- The plugin adds one line before the command, `. 'BROKER_BIN/routed-shell.sh' || exit 64`, and passes the `bin/` directory and the checked Git path in `AGENT_CREDENTIALS_BROKER_BIN` and `AGENT_CREDENTIALS_BROKER_GIT`.
- If the file is missing from the build, the hook fails with the existing **could not build the checkout route.** message, and the shell does not start.
- Documentation: `docs/reference.md` lists the file, the line, and the variables. `docs/design.md` gives the reason. `docs/troubleshooting.md` names the file under an incomplete build.

The shells that get the check, its messages, and its exit code stay the same.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `checkout-routing`: a routed POSIX command shows one added line, and a build without the file stops the shell.

## Impact

- **Code:** `plugin/routed-shell.sh` is new. `plugin/index.js` replaces the inline prefix. `tools/build.mjs` installs the file in `bin/`.
- **Credentials:** no credential, operation, or socket endpoint changes. The new variables hold two paths and no secret. No invariant in `AGENTS.md` is weakened.
- **Who can trigger it:** every agent shell in a routed or refused checkout that runs `sh`, `bash`, `zsh`, `dash`, or `ksh`.
- **Compatibility:** a plugin from an older build keeps its inline prefix. A plugin from this build needs a `current` build that contains the file.
