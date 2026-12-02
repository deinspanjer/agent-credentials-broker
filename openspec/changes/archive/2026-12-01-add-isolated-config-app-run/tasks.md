# Tasks

Run `bun install --frozen-lockfile` once first. Each task ends with `go test -race ./...`, `go vet ./...`, and `bun run test` passing. No test opens the Keychain, runs `launchctl`, or reaches the installed broker's state directory or daemon.

## 1. The development build

- [x] 1.1 Add `internal/devbuild` with `Enabled`, `State`, and `WatchParent` in a `brokerdev` file and a `!brokerdev` file; the tagged `State` exits 78 with one fixed line when `AGENT_CREDENTIALS_BROKER_DEV_STATE` is not an absolute, clean path, and only when called, so the daemon's own helper runs need no variable. Make `daemon.StateDir` return `devbuild.State()` in a development build. Verify with an untagged Go test that sets the variable and still gets `HOME/.local/state/agent-credentials-broker`, and a tagged Go test that gets the variable's directory.
- [x] 1.2 Make each `keychain.Native` entry point return `NoEntitlement` in a development build before any Security framework call. Verify by reading the four entry points: an unsigned program already gets `NoEntitlement` from the native layer before any item call, so only a signed development build could tell the guard apart in a test.
- [x] 1.3 In the daemon's `serve`, call `devbuild.WatchParent` with the cancel of its context. Verify in task 2.2.

## 2. The app and the runner

- [x] 2.1 Resolve the app's paths in one function of the account's home, the state directory, isolation, and the build's `Info.plist` values; in isolated mode, empty `PREFIX`, bundle ID, access group, `launchctl` path, and launch agent home. Call `devbuild.WatchParent` to exit the app. Verify with Go tests in `cmd/config-app`: isolated paths are under the state directory or empty; with an installation that records `launch-agent`, a recording `launchctl` stub, and probes that report the broker's access group, `daemon.start` runs no command and writes no launch agent, and `setup.store` for the Keychain refuses without a call to a recording Keychain store; the same inputs without isolation keep the installation's values.
- [x] 2.2 Add `tools/dev-config-app.mjs`: build both programs with `-tags brokerdev`, and `keeper-recipient` as `tools/build.mjs` does, into `.dev-config-app/bin/`, create `TMPDIR/acb-dev-ID` with mode `0700`, refuse a socket path over 103 bytes, start the daemon with a constructed environment and a stdin pipe, wait until `broker.sock` answers `status`, open the app, and stop both together. Add `.dev-config-app/` to `.gitignore`. Verify with `test/dev-config-app.test.js`: a tagged daemon without the variable exits 78 and creates nothing; the tagged 1Password token worker runs without it; the runner with a stand-in app answers in its own state directory, and `SIGTERM` and `SIGKILL` of the runner each leave no daemon answering; the tagged Go test of task 1.1 passes with the variable set.
- [x] 2.3 Add the `Configuration app (isolated)` and `Guide studio` actions to `.openchamber/project.json`, without `runIn`. Verify by reading the file against the action schema.
- [x] 2.4 Describe the runner, its state directory, and the action under Tools in `docs/reference.md`, and the build tag in `docs/design.md`. Verify with `node tools/check-doc-links.mjs`.

## 3. Integration

- [x] 3.1 Run `node tools/dev-config-app.mjs` from a clone with no provider configured. Verify that the app opens, the isolated daemon answers on its socket, and the account's state directory listing and modification times and the running daemon's PID are unchanged afterwards.
