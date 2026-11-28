# Agent Credentials Broker

A Go daemon that leases credentials from supported secret stores, packaged as an OpenChamber extension. Read [docs/design.md](docs/design.md) before you change how a credential is loaded, selected, or used.

## Setup and verification

- Use macOS, Go 1.24+ with cgo, Bun, Node.js, and Google Chrome for panel browser tests. Run `bun install --frozen-lockfile` first: the Go suite runs `service/keeper-recipient.cjs` under Node.
- Daemon: `go test -race ./...` and `go vet ./...`.
- Service, panel bridge, and checkout routing: `bun run test`.
- Extension package: `bun run build`, then `bun run openchamber-guest-check .`.
- Tests use the fixtures in `testdata/`, stub providers, and a temporary socket. A test never opens Keeper or 1Password and never contacts GitHub or Bitbucket.
- Prove denial, lock, and no-fallback behavior with a stub that records which credential it received. Do not probe the live Mac or a live provider to show that something is refused.
- `status/index.html` and `status/controls-<hash>.js` are build output. Edit `status/ui.js` and `status/frame.template.html`.
- `panel/index.html` and `panel/config-<hash>.js` are build output. Edit the panel sources in `panel/`.

## The running daemon

- The lease lives in the `agent-credentials-broker serve` process. A restart locks the broker, and the owner must unlock again. Develop against fixtures. Batch daemon restarts and the `config.json` changes that need a renewal, and tell the owner before one.
- Edit `config.json` in Broker configuration or by hand. Check hand edits with `config-check`. Saving does not restart or renew the daemon. If a build adds a setting, stop the older daemon before adding the setting.
- A live check uses the owner's real credentials. Run one only for an operation that the owner asked for or agreed to, and report what the provider confirmed.

## Invariants

- **One credential per operation.** Configuration selects it before the call. After a denial or a failure, stop. Never retry with another token, another Git helper, or desktop credentials.
- **Exact locators.** A store resolves each locator as defined by its type. For example, a Keeper label matches as written. A missing, duplicate, empty, or multi-value field fails the unlock and leaves the active lease.
- **Fixed error text.** Errors and diagnostics are constant strings. Never forward an SDK or provider payload, and never print a process environment. Give each child process a constructed, minimal environment.
- **Configuration owns identity.** Accounts, repositories, and Keeper labels come from `config.json`. Every provider is optional.
- **A write happens once.** One request, no redirect, no retry. Confirm the result, or say to check the target before another attempt.
- **No secret at rest.** Credentials stay in daemon memory. Nothing writes one to a file, a log, a reply to the panel, or a command argument.

## Planning a change

- Plan a behavior change as an OpenSpec change.
- A change that weakens an invariant above, or a decision in [docs/design.md](docs/design.md), says so and asks the owner.
