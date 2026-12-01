# Proposal

## Why

A developer who changes the configuration app needs to walk the first run and the home screen end to end. Run from a clone as it is today, the app takes its state directory from the account's home, so it reads and writes the installed broker's `config.json`, talks to the running daemon, can register the launch agent, and could save a Keychain item. A developer who uses the broker day to day cannot try setup without risking the setup they depend on.

## What Changes

- **A development build.** Building the daemon and the configuration app with the Go build tag `brokerdev` makes a development build. A development build takes its state directory only from the environment variable `AGENT_CREDENTIALS_BROKER_DEV_STATE`, which must name an absolute directory; without it, the program exits with code 78 before it reads or writes anything. A development build never calls the Keychain, never writes the launch agent, never runs `launchctl`, and ignores the installation's `PREFIX`. It stops when its standard input closes, so it outlives no runner.
- **The shipped build is unchanged.** A build without the tag, which is every build that `bun run build` and `bun run install-extension` make, contains none of the development build's code and ignores the variable.
- **A runner, `tools/dev-config-app.mjs`.** It builds both programs with the tag into the clone's git-ignored `.dev-config-app/bin/`, starts the daemon against a state directory of the clone's own under the system's temporary directory, waits until the daemon answers on its socket, and opens the app. Closing the app, or stopping the runner, stops the daemon.
- **A project action, `Configuration app (isolated)`,** in `.openchamber/project.json`, runs the runner from the worktree that starts it. The same file gains the `Guide studio` action for `go run ./cmd/guide-studio`.

Store providers stay real: a developer who chooses Keeper or 1Password in the isolated first run lists and saves with their own store access, as the installed app does.

## Capabilities

### New Capabilities

- `isolated-dev-run`: How a developer runs the configuration app and a daemon from a clone without reaching the installed broker's state, daemon, launch agent, installation, or Keychain.

### Modified Capabilities

None.

## Impact

- **Code:** `internal/devbuild`, new, holds the build-tag switch. `internal/daemon` resolves the state directory through it, `internal/keychain` refuses every call in a development build, `cmd/config-app` resolves its paths through one function, and the daemon's `serve` stops on its parent's exit in a development build.
- **Tools and project files:** `tools/dev-config-app.mjs`, the two project actions, and `.dev-config-app/` in `.gitignore`.
- **Credentials:** none of the installed broker's. The isolated daemon holds a lease only for an isle that the developer configures in the isolated state and unlocks there, with their own store access, and it ends that lease when it stops.
- **Who can trigger it:** a developer who runs the runner, or the project action, from a clone. No shipped program can enter the development build's mode.
- **Failure:** a development build without the variable exits 78. A runner whose daemon does not answer, or exits, stops the app and exits non-zero; one whose app exits stops the daemon.
- **Rules:** none weakened. The development build narrows what the programs may touch; the AGENTS.md invariants hold for it as written.
- **Documentation:** `docs/reference.md` describes the runner and the action under Tools, and `docs/design.md` records why the switch is a build tag.
