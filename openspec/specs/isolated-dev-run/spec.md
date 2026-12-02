# isolated-dev-run Specification

## Purpose
Lets a developer run the configuration app and a daemon built from a clone, end to end, without reaching the installed broker's state, daemon, launch agent, installation, or Keychain.

## Requirements

### Requirement: A development build runs only against an isolated state directory
A development build of the daemon or the configuration app SHALL take its state directory only from `AGENT_CREDENTIALS_BROKER_DEV_STATE`. Every file that it writes and the socket that it serves or connects to SHALL be in that directory. When the variable is unset or does not name an absolute path, the program SHALL exit with code 78 before it reads or writes any state.

#### Scenario: The isolated daemon serves in the isolated directory
- **WHEN** a development build of the daemon runs `serve` with `AGENT_CREDENTIALS_BROKER_DEV_STATE` set to `DIR`
- **THEN** it answers on `DIR/broker.sock`, and the account's `~/.local/state/agent-credentials-broker` is unchanged

#### Scenario: The isolated app saves its configuration in the isolated directory
- **WHEN** the isolated app's first run saves `config.json`
- **THEN** the file is `DIR/config.json`, and the app reaches the daemon only through `DIR/broker.sock`

#### Scenario: The variable is missing
- **WHEN** a development build starts without `AGENT_CREDENTIALS_BROKER_DEV_STATE`, or with a relative path in it
- **THEN** it exits with code 78 and creates no file

### Requirement: A development build leaves the installation, the launch agent, and the Keychain alone
A development build SHALL NOT call the Keychain, SHALL NOT write or load the launch agent, and SHALL NOT read the installation's `PREFIX`. The isolated app SHALL report the Keychain store as unavailable with its reason, and SHALL refuse **Start** as an installation without the launch agent does.

#### Scenario: The Keychain store in the isolated app
- **WHEN** the developer chooses the Keychain store in the isolated first run
- **THEN** the app refuses with the unsigned-build text, and no Keychain call is made

#### Scenario: Start in the isolated app
- **WHEN** the developer chooses **Start** in the isolated app
- **THEN** the app refuses as for an installation without the launch agent, and runs no `launchctl` command and writes nothing under `~/Library/LaunchAgents`

### Requirement: The shipped build ignores the isolation switch
A build without the development tag, as the build and the install make, SHALL use the account's state directory and the installation's configuration whatever `AGENT_CREDENTIALS_BROKER_DEV_STATE` holds.

#### Scenario: The variable set for a shipped build
- **WHEN** `AGENT_CREDENTIALS_BROKER_DEV_STATE` is set and a shipped build resolves its state directory
- **THEN** the state directory is `~/.local/state/agent-credentials-broker`

### Requirement: The runner starts and stops the isolated pair together
`tools/dev-config-app.mjs` SHALL build a development daemon and a development app from its clone, start the daemon against a state directory that belongs to that clone, open the app once the daemon answers, and stop the daemon when the app exits or the runner stops. A development daemon or app SHALL stop when its standard input closes, so neither outlives a runner that is killed.

#### Scenario: The developer closes the app
- **WHEN** the isolated app exits
- **THEN** the runner stops the isolated daemon, which locks every isle, and exits

#### Scenario: The runner is stopped
- **WHEN** the runner receives `SIGINT`, `SIGTERM`, or `SIGHUP`
- **THEN** it stops the app and the isolated daemon and exits

#### Scenario: The runner is killed
- **WHEN** the runner is killed with `SIGKILL`
- **THEN** the isolated daemon stops, and its socket no longer answers

#### Scenario: Two clones
- **WHEN** two clones each run the runner
- **THEN** each pair uses its own state directory and socket
