# Proposal

## Why

OpenChamber's server runs Git itself, outside any agent shell. For example, before it adds a worktree for a session, it fetches the base branch from `origin`. That Git never sees the agent shell's route, so for a granted checkout with an SSH remote it uses the owner's own SSH key, and a password manager can ask the owner to approve a fetch that an agent started. The broker should give that Git the same credential that an agent shell gets for the same remote, and stop it when the isle is locked, without changing the owner's terminal or Git configuration files.

## What Changes

- **A server route index.** Whenever the route builder publishes a routed or refused checkout, it also writes, atomically, a transport-only include for that checkout and one index file, `STATE/routes/default/server.gitconfig`. The index holds `includeIf.gitdir` entries for the Git common directory of every routed or refused checkout, and for its linked worktrees. `exclude` removes a checkout's entry, `include` restores it, and a checkout that stops being routed loses it.
- **Transport only.** The server include sets the granted remotes' URL lists, their `insteadOf` rewrites, the credential helper reset with the broker helper and `useHttpPath`, and `http.proactiveAuth`. It sets no `user`, `commit`, `tag`, or `gpg` key, so a commit made from OpenChamber's Git panel keeps the owner's identity and signing. Agent shells keep the full route, including the signer or the App's commit identity.
- **An extension contribution.** The package ships a fixed include that points at the index. The manifest asks the host to add that file as one command-scope `include.path` entry to the Git that it runs in System transport. That manifest key depends on the host: [openchamber/openchamber#7698](https://github.com/openchamber/openchamber/issues/7698) requests it, and the key and its exact shape wait for the upstream outcome.
- **A locked isle stops server Git.** With the include active, a fetch or push of a routed remote from OpenChamber's server fails with the broker's locked message and makes no SSH connection.
- **Documentation.** `docs/design.md` explains server-side routing, the rejected alternatives, and the new limits. `docs/reference.md` lists the new files and what the server include sets. `docs/usage.md` says that an existing System binding needs one re-confirmation after routing starts.

Not in this change:

- Git that the owner runs in a terminal or an editor. It stays unrouted.
- Edits to user, system, or repository Git configuration files.
- A route for a checkout that no agent shell has visited. Server Git there keeps the checkout's own configuration until the first agent shell builds its route.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `checkout-routing`: "Routing applies only in agent shells" becomes agent shells plus OpenChamber's own System-transport Git when the extension's server include is active. New requirements state that server Git routes transport only, that a locked or refused route stops server Git without the owner's credentials, and that the server index follows routing, exclusion, and inclusion.

## Impact

- **Code:** The Go route builder writes the per-checkout transport include and rebuilds the index after each build, `exclude`, and `include`. A shared fixture checks that the index matches the shell hook's directory conditions. The package gains a fixed include file, and `package.json` gains the manifest contribution once the host defines it.
- **Credentials:** server Git uses the credential that the checkout's agent-shell route selects for each granted remote, through the same broker helper. No new credential, operation, or socket endpoint. A denial or a lock answers `quit=true`, so Git stops without another helper, a prompt, or SSH. Nothing secret is written: the new files hold remote aliases, URLs, and the helper command, as the agent-shell include already does. No invariant in `AGENTS.md` is weakened.
- **Who can trigger it:** any Git that OpenChamber's server runs in System transport in a routed checkout, while the extension is enabled. The host decides which of its Git commands get the include.
- **Users:** once a checkout is routed, OpenChamber reads `origin` as HTTPS, because `git remote -v` applies `insteadOf`. An existing System binding for that checkout then reports a changed configuration once, and the owner confirms System again.
