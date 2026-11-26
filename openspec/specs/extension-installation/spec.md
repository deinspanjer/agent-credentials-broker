# extension-installation Specification

## Purpose
Defines the identity, contents, and lifecycle of a locally installed Agent Credentials Broker extension.

## Requirements

### Requirement: The installed broker has one name
The package, extension ID, daemon, and default state directory SHALL use `agent-credentials-broker`. The display name SHALL be **Agent Credentials Broker**. A refused route SHALL use the `agent-credentials-broker-refused` protocol, and route URL aliases SHALL use `agent-credentials-broker-route`.

#### Scenario: A default installation
- **WHEN** an owner installs the extension and opens Work Status
- **THEN** the extension uses the broker socket in `~/.local/state/agent-credentials-broker`
- **AND** no state is copied from another directory

### Requirement: A folder installation contains its runtime
`bun run install-extension` SHALL publish the manifest, plugin, service, built Work Status files, and binaries with command links under `PREFIX/current`, defaulting to `~/.local/opt/agent-credentials-broker/current`. The installed extension and its owner commands SHALL work without the checkout. `bun run build -- --out DIR` SHALL continue to build the programs into `DIR` and the page into `DIR/status`.

#### Scenario: The source checkout is unavailable
- **WHEN** the owner opens an installed extension through its `current` folder link without the checkout
- **THEN** the service finds the installed daemon, the plugin routes Git and the provider CLIs to the installed commands, and the installed route tool can inspect a fixture checkout

### Requirement: Builds publish without modifying in-use files
An install SHALL publish a complete build by atomically changing `current` to a new versioned directory. Reinstalling the same version SHALL leave the first directory untouched. A failed build SHALL leave `current` unchanged. Successful scratch builds and installations SHALL leave no temporary compiler files.

#### Scenario: The owner installs twice
- **WHEN** the owner installs the same package version twice
- **THEN** `current` resolves to the second complete build
- **AND** the first directory remains byte-identical

#### Scenario: Signing fails
- **WHEN** signing fails during an installation
- **THEN** `current` still points at the earlier package

### Requirement: An owner can prune superseded installations
After activation, the owner SHALL be able to prune superseded builds, retaining the current and one earlier build if available. Installing or reinstalling SHALL NOT prune an older package.

#### Scenario: Three builds are installed
- **WHEN** the owner activates the third build, ends use of the superseded builds, and prunes
- **THEN** the current build and one previous build remain

### Requirement: A folder update is activated by reinstalling the current path
The setup guide SHALL direct the owner to add the same `PREFIX/current` path in **Settings → Extensions → Add** and choose **Reinstall** after installing each update. The owner SHALL restart the broker daemon and unlock in Work Status. OpenCode in managed-file mode SHALL load the new plugin without a restart.

#### Scenario: Update an existing folder install
- **WHEN** the installer switches `current` to a later build
- **THEN** OpenChamber keeps the earlier registration until the owner adds `current` again and chooses **Reinstall**
- **AND** the replacement loads the new page, service, and plugin without restarting managed-file OpenCode
- **AND** the restarted broker daemon begins locked and the owner unlocks it in Work Status
