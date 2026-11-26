# Proposal

## Why

A checkout is routed through the broker only after someone runs `tools/checkout-route.mjs enable` for it. In every unrouted checkout an agent's Git uses the user's own credentials, so it prompts at the Mac for Touch ID or a 1Password approval, or it waits on someone who is away. The broker should be the agent's default path, and the user's own terminal should stay on the user's own credentials.

## What Changes

- **Agent shells route granted checkouts by default.** In an OpenCode shell of a session served by OpenChamber with the extension, every remote whose fetch and push URLs are granted in `config.json` is routed. No per-checkout command is needed. A remote that no grant covers keeps the checkout's own configuration. The user's terminal and every other program are unchanged: no user or repository Git configuration is edited.
- **A route follows its inputs.** The shell plugin builds a checkout's route on first use and builds it again when `config.json` or the checkout's Git configuration changes. A route no longer sets `remote.pushDefault`.
- **One checkout can be excluded.** `node tools/checkout-route.mjs exclude CHECKOUT` stops routing for that checkout and its linked worktrees, and `include CHECKOUT` reverses it. `show CHECKOUT` prints what an agent shell there would get, and why.
- **BREAKING (tool): `enable` and `disable` are removed.** Existing route files are replaced at the first agent shell in each checkout. A checkout that was routed by hand keeps its routing, now for every granted remote, and loses the push default that `enable` set.
- **A checkout that needs two signers is refused.** When the granted remotes of one checkout resolve to more than one signer, such as a personal GitHub remote and a work Bitbucket remote, an agent's fetch, push, and commit there stop with a message that names the conflict and `exclude`. The agent does not fall back to the user's credentials.
- **A locked isle names itself.** When an operation's isle is locked, Git's credential helper, the commit signer, `gh-agent`, `remote-head`, and `identity` print which isle to unlock, and keep exit code 75. A broker that is not running is reported as not running, not as locked. The locked reply carries the isle and the operation, so a later change can turn it into an unlock prompt.

Not in this change:

- **An unlock prompt.** `design.md` recommends one for the next change, built on the locked reply above.
- **Harnesses other than OpenCode.**
- **Plain `gh` in agent shells.** It keeps the user's own configuration. `gh-agent` stays the agent's GitHub path.
- **Repository-level exclusion in `config.json`.** Exclusion is per checkout.

## Weakened decision

This change replaces the `docs/design.md` decision "Checkout routing is opt-in and leaves Git configuration alone" with "Agent shells route granted checkouts by default". The second half, leaving Git configuration alone, stays.

The decision that wildcards are enough, in the archived `add-work-identity-routes` design, leaned on per-checkout opt-in. After this change a wildcard grant routes every matching checkout in an agent shell. The argument that the token's own scope is the boundary still holds: once Git holds a token, a narrower list would not limit it.

No invariant in `AGENTS.md` changes. Each operation still uses one credential that configuration selects before the call, and a denial, a lock, or a refused checkout stops the operation with no fallback to another credential.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `checkout-routing`: Agent shells route granted remotes by default. Adds exclusion, the refused checkout, and rebuilding a route when its inputs change. Removes `enable` from every requirement.
- `commit-signing`: A change to `gitSigningKey` reaches a checkout's route at the next agent shell, not at the next `enable`.
- `secret-stores`: A locked operation names the isle to unlock, and an unreachable broker is reported apart from a locked one.

## Impact

- **Shell plugin:** `plugin/index.js` finds the checkout without starting a process, reads a cached result, and builds the route only when the result is missing or stale.
- **Tools:** `tools/checkout-route.mjs` (`exclude`, `include`, `show`; `enable` and `disable` removed), `tools/check-shell-routes.mjs`, a new `tools/measure-shell-hook.mjs`, and `test/checkout-route.test.js`.
- **Daemon:** `broker.go` (the locked reply names the isle and the operation), `git_credential.go`, `signing.go`, `gh_own.go`, `main.go`, and their tests. `agent-credentials-broker` gains the alias `git-remote-agent-credentials-broker-refused`, which reports a refused checkout.
- **State directory:** `routes/` gains a cached result and an exclusion marker per checkout. Nothing in it holds a secret. The directory name and the extension ID are unchanged.
- **Configuration:** no new `config.json` key.
- **Documentation:** `README.md`, `docs/design.md`, `docs/reference.md`, `docs/usage.md`, and `docs/setup.md`.
- **Credentials:** no operation changes its credential. More agent operations reach the broker's credentials, for repositories that `config.json` already grants. The trigger is unchanged: any process that runs as the user can reach the socket, as before.
- **Installed users:** one daemon restart to load the new build, which ends the active lease.
