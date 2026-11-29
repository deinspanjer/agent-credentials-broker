# Proposal

This is a short draft. `design.md` and `tasks.md` are not written yet, and the open questions below are not settled.

## Why

A user configures the broker by writing `config.json` by hand. The broker can check that file and report the first failed rule, and nothing else: no program can read the configuration as data, learn every problem in a draft, save a change safely, or find out what a Mac has to work with. Every setup surface needs those same operations, whether it is the broker's own configuration app, a display inside a harness, or an agent that helps its user. Without them, each surface would parse and write the file itself and repeat the broker's rules.

## What Changes

- **Read.** The broker returns the configuration as data, with a hash of the file, when the file is valid.
- **Check a draft.** The broker checks a draft and returns every failed rule. Each one has a stable rule identifier, the setting it concerns, and fixed text.
- **Save.** The broker replaces `config.json` only when the draft passes the check and the file is unchanged since the caller read it.
- **Detect.** The broker reports what the Mac has: each supported store with a state, the Git and provider tools it found, whether the Mac has Touch ID, and the macOS version.
- **Summary.** The broker returns a display projection: each isle with its lease state and deadline, and each route with the account, repository grants, and credential name it uses. The projection holds no locator.

Not in this change:

- Any user interface. `add-config-app` and `add-config-display` use these operations.
- Unlock, renewal, and lock. They keep their existing path.
- The contents of a store. `add-store-item-access` covers listing and saving items.
- A new `config.json` key.

## Depends on

Nothing. `add-store-item-access`, `add-config-app`, `add-token-guide`, and `add-config-display` depend on this change.

## Open questions

- **Transport.** The daemon already serves HTTP with JSON bodies on its private Unix socket: `POST /command` takes one action and returns one reply, and the Go clients and the extension service both use it. The draft leans toward adding the configuration operations there, because it is the one contract every client already speaks, it gives one writer for `config.json`, and the summary needs the daemon's lease state anyway. The operations then need a running daemon, so setup starts the daemon before its first step. `config-check` stays for use with no daemon. The alternative is commands of the broker binary that print JSON, which work with no daemon and leave two contracts. A request to `/command` is limited to 32 KiB and most replies to 4 KiB today, so a draft and a list of failed rules need larger limits. Not decided.
- **A published JSON Schema.** The approved mocks use screens built for each task and no generated form. Is a schema still wanted, for third-party editors or for validation, or is the draft check enough?
- **Detection depth.** A store is *ready* when its one-step unlock method works: Keeper Commander logged in with this device registered, or the 1Password desktop app with app integration on. Can the broker know that without running the tool and without raising an approval prompt? If not, what does detection run, and does it run only when the user asks?
- **Why a Keychain is unavailable.** One cause is known: a build that is not signed for Keychain access. Which other causes can the broker tell apart, and what does it report for one it cannot name?
- **When a saved change takes effect.** A route change applies at the next unlock or renewal, and moving a credential to another isle needs a lock first. Does the save reply say that per change, or is that left to the caller?

## Capabilities

### New Capabilities

- `config-api`: The operations through which a program reads, checks, and saves the broker's configuration, learns what the Mac offers, and gets a display summary.

### Modified Capabilities

None yet. `config-diagnostics` keeps `config-check` and its one fixed diagnostic. Whether `config-check` also prints every failed rule is part of the transport question.

## Impact

- **Daemon and CLI:** a check that collects every failed rule with an identifier and a setting, in place of stopping at the first. A writer for `config.json`. Detection of stores, tools, and Mac capabilities.
- **Credentials:** no operation in this change uses a credential, opens a store, or reads a lease value. Detection reads the Mac and reports names, paths, and states.
- **Who can trigger it:** any process that runs as the owner, since the socket does not authenticate callers. Such a process can already edit `config.json`, so the operations add no access. A save that fails the check, or that finds the file changed, leaves the file as it was.
- **Invariants:** fixed error text stays. A diagnostic names a rule and a setting and never echoes a value from the draft. No invariant in `AGENTS.md` is weakened.
- **Documentation:** `docs/reference.md` gains the operations and their replies.
