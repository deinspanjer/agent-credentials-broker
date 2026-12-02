# Design

## Context

Every program takes the state directory from `daemon.StateDir(home)`, with `home` from the account record, so setting `HOME` changes nothing. The configuration app adds three more reaches outside a clone: the installation's `PREFIX` and the broker's bundle ID from its signed `Info.plist`, which decide whether **Start** writes `~/Library/LaunchAgents/BROKER_BUNDLE_ID.daemon.plist` and runs `/bin/launchctl`; the access group from the same `Info.plist`, which decides whether setup saves a Keychain item; and `keychain.Native`, which the daemon also uses to read a Keychain isle. An unsigned `go build` of the app already lacks the `Info.plist` values, but nothing stops it from using the installed broker's state and daemon.

## Goals / Non-Goals

**Goals:**

- A development build that cannot reach the installed broker's state, daemon, launch agent, installation, or Keychain, whatever its environment or bundle holds.
- A shipped build whose behavior and contents do not change.
- One command, also a project action, that runs the pair from the worktree that starts it, and leaves nothing running when it stops.

**Non-Goals:**

- Fake stores. A developer who picks Keeper or 1Password uses their real store access, as with the installed app.
- Running the Work Status page or the extension service against the isolated daemon.
- Windows or Linux: the app is macOS only.

## Decisions

### The switch is a build tag

`internal/devbuild` has two files. With the tag `brokerdev`, `Enabled` is true and `State()` reads `AGENT_CREDENTIALS_BROKER_DEV_STATE`; without it, `Enabled` is the constant false, `State()` returns `""`, and nothing reads the variable. `daemon.StateDir` returns `devbuild.State()` in a development build, so every program that uses it, the daemon, its commands, and the app, follows the switch with no other change.

Alternatives:

- **An environment variable that every build honors.** Any process that can set the app's or the daemon's environment, such as a harness or an agent shell, could point a signed program at another `config.json` and socket. The state directory of a shipped build stays a constant of the account.
- **A path baked in with `-ldflags -X`.** Only the build sets it, but the variable and its branch ship in every binary, and a stray flag in a build script would change a shipped binary without a trace in the source. With a tag, the shipped binary holds none of the development code.
- **Separate development entry points**, such as `cmd/dev-config-app` and a second daemon `main`. The daemon's `main` would be copied, and the Keychain guard would cover only the programs that remember to use it.

### A development build without the variable exits

With the tag and no absolute path in the variable, the program prints one fixed line and exits 78 when it first asks for the state directory, before it reads or writes any state. A fallback to the account's directory would make the one mistake that this change exists to prevent. The check is not at program start: the daemon starts itself as the 1Password token worker and as the signing prompt with an environment of `PATH` alone, and those runs read no state.

### The Keychain refuses in the keychain package

In a development build, each `keychain.Native` entry point returns `NoEntitlement` before it calls the Security framework, which the daemon reports as "The Keychain store needs the signed build." This covers the daemon's Keychain isles, the Keychain commands, and the app, in one place. The app also resolves its access group to `""` in isolated mode, so detection reports the Keychain unavailable with its usual reason and setup refuses the Keychain store before any call.

### The app resolves its paths in one function

`cmd/config-app` resolves the configuration path, the daemon directory, the launch agent's home, `PREFIX`, the bundle ID, the access group, and the `launchctl` path in one function of plain inputs. In isolated mode it returns the isolated state directory for the first two and `""` for the rest, so `Starter.Kind` finds no installation and **Start** refuses before it writes or runs anything. The providers' home stays the account's: Keeper Commander's login lives there, and the developer uses their own store.

### The state directory lives under the system's temporary directory

A Unix socket path holds at most 104 bytes on macOS (`sun_path` in `<sys/un.h>`), and a worktree under a tool's data directory can be deep enough that `CLONE/.dev-config-app/state/broker.sock` exceeds it. The runner therefore keeps only the builds in the clone, in the git-ignored `.dev-config-app/bin/`, and uses `TMPDIR/acb-dev-ID` for the state, where `ID` is the first 12 hex digits of the SHA-256 of the clone's real path. The same clone finds the same directory on the next run, so a developer can finish setup and come back to the home screen; deleting the directory starts over. The runner refuses a socket path over the limit.

### The pair is tethered to the runner by standard input

The runner gives each child a pipe as standard input and never writes to it. A development build stops when its standard input reaches end of file: the daemon cancels `serve`, which locks every isle, and the app exits. The pipe closes however the runner ends, including `SIGKILL`. The runner also stops both children on `SIGINT`, `SIGTERM`, and `SIGHUP`, and stops the daemon when the app exits.

Alternatives: signal handling alone leaves the pair running when the runner is killed; polling the parent PID adds a timer to the daemon; a process group depends on how the caller stops the runner.

### The runner builds the Keeper recipient and a constructed environment

The daemon starts `keeper-recipient` from its own directory for a Keeper unlock, so the runner compiles it into `.dev-config-app/bin/` as `tools/build.mjs` does. Each child gets `HOME`, `USER`, `LOGNAME`, `PATH`, `TMPDIR`, `LANG` when set, and `AGENT_CREDENTIALS_BROKER_DEV_STATE`, so tokens in the developer's shell do not reach the isolated programs.

### The architecture model does not change

The runner and the development build are developer tooling, like the guide studio, which the model does not show. No system, container, component, or relationship changes.

## Risks / Trade-offs

- [The tagged code is not compiled by `go test ./...`] → The runner's test, part of `bun run test`, builds the daemon with the tag, runs it, and runs the tagged Go test of `internal/daemon` with the variable set.
- [The Keychain guard cannot be told apart in a test] → An unsigned program already gets `NoEntitlement` from the native layer before any item call. The guard matters only for a development build that someone signs, and it sits at the four entry points where a reader can check it.
- [A development build run by hand from a terminal waits on the terminal's input] → Only the runner and the tests start development builds; the reference says so.
- [The isolated daemon and app share the account's providers] → Intended: the developer chooses whether to use a store. The isolated daemon's lease ends when it stops.

## Candidate ADRs

- **Development isolation is a build tag, not a runtime switch.** It constrains how any later developer mode reaches state, and a runtime switch lost for a stated reason.
