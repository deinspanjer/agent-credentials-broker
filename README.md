# Agent Credentials Broker

[Architecture diagrams](https://deinspanjer.github.io/agent-credentials-broker/architecture/) · [Design](docs/design.md) · [Decision records](docs/architecture/)

Agent Credentials Broker lets coding agents use Git, GitHub, and Bitbucket with credentials that you chose for them, not with your own. It is a macOS daemon with a configuration app, packaged as an [OpenChamber](https://github.com/openchamber/openchamber) extension or installed on its own.

You set it up in the configuration app: pick a store, give it a GitHub token for agents, and unlock. After that, you unlock the broker once from the app's home screen or from the **Work Status** panel in OpenChamber, on the Mac or from a phone. The daemon reads the configured credentials from Keeper, 1Password, or the macOS Keychain into memory and holds them until a fixed deadline, eight hours by default. Until then, agents in OpenCode shells push, sign commits, and open pull requests without a password prompt for each operation. A lock, a restart, or the deadline clears the daemon's copy.

## What it protects

The broker keeps agents inside guardrails. An agent works with a token scoped to the repositories that you list and with a signing key made for agents. It never needs your password manager, your desktop Git credentials, or your personal SSH agent.

- **One credential per operation.** `config.json` binds each operation to one credential and a list of repositories. If the provider denies the call, the operation ends. The broker never retries with another token or falls back to your desktop credentials. See [which Git settings a route replaces](docs/reference.md#checkout-routes).
- **Time-bounded leases.** The broker does not persist leased credentials. A lock or the deadline stops the broker from handing them out. Use does not extend the deadline. A Git or CLI process that already received a token can keep it after the lease ends.
- **Some credentials never leave the daemon.** The signing key signs through a private SSH agent and cannot be copied out. The classic token for other owners' public repositories normally stays in the daemon. If you [enable gist Git access](docs/usage.md#push-files-to-a-gist), the broker also hands that token to Git for the gist host.
- **Your own tools are unchanged.** Routing applies only to OpenCode shells served by OpenChamber. Your terminal, editor, and Git configuration keep working as before.

## What it does not protect against

The broker steers agents. It is not a sandbox against hostile code that runs as your macOS user.

- During a lease, any process that runs as you can ask the daemon for what Git and the provider CLIs ask for. The daemon does not authenticate its callers.
- Git, `gh`, and `bkt` receive the token for a granted repository. A process that holds the token can copy it, and the token's own scopes are then the only limit. Scope each such token to agent work.
- A lock clears the daemon's copy but does not revoke tokens at the provider. The exception is GitHub App installation tokens, which the broker asks GitHub to revoke.

[Non-goals](docs/non-goals.md) lists the Git and CLI behavior that the broker leaves alone. [Known limits](docs/design.md#known-limits) lists the operational limits, and [About the design](docs/design.md) gives the reasons behind each decision.

## What it supports

- **Secret stores:** Keeper (Keeper Commander on the Mac, a One-Time Share link from a phone), 1Password (the desktop app on the Mac, a service account token from a phone), and the macOS Keychain (an isle password, with optional Touch ID). Configure one or more.
- **GitHub (github.com):** Git over HTTPS and `gh` with fine-grained personal access tokens for your own account and for organizations, issues, pull requests, and comments in other owners' public repositories with a narrowly scoped classic token, and GitHub App installation tokens for bot work.
- **Bitbucket Cloud:** Git over HTTPS and `bkt` with an Atlassian API token.
- **Commit signing:** SSH signing with a passphrase-protected key, with a signer per route; routes that name the same key share it.

## Requirements

- macOS.
- OpenChamber 2.7.2 or later, serving OpenCode sessions, for agent shell routing and Work Status.
- Go 1.24 or later with cgo, Bun, and Node.js to build.
- At least one supported secret store.

[Set up the broker](docs/setup.md#check-the-prerequisites) lists what each optional feature needs.

## Status

Version 0.0.1, the first release. The broker was built for one person's Mac and runs there daily. Expect configuration keys and commands to change between releases.

## Documentation

| Document | Open it to |
| --- | --- |
| [Set up the broker](docs/setup.md) | Install the broker, run the configuration app's first run, or set it up by hand, and route a checkout. |
| [Use the broker](docs/usage.md) | Unlock and lock in the app or Work Status, work in a routed checkout, post to other owners' repositories, and work as a GitHub App bot. |
| [Troubleshooting](docs/troubleshooting.md) | Find what a message or exit code means and what to do about it. |
| [Reference](docs/reference.md) | Look up `config.json` keys, commands, exit codes, files, and Work Status labels. |
| [About the design](docs/design.md) | Understand the trust model, the decisions behind it, and its limits. |
| [Non-goals](docs/non-goals.md) | See what the broker deliberately leaves to Git and the provider CLIs. |
| [AGENTS.md](AGENTS.md) | Build, test, and change the code. |

## License

[MIT](LICENSE)
