# Design

## Context

See proposal.md, Why. Today a route reaches Git in one way only:

- **The route builder** (`tools/checkout-route.mjs`) writes `STATE/routes/default/KEY.gitconfig` and `KEY.json` for a checkout, where `KEY` is the SHA-256 of the checkout's real Git common directory. The include sets the granted remotes' URL lists, `insteadOf`, the helper reset with the broker helper and `useHttpPath`, `http.proactiveAuth`, and then signing or an App's commit identity. A refused checkout gets `agent-credentials-broker-refused::NAME` URLs and a refused signing key instead.
- **The shell hook** (`plugin/index.js`, `applyRoute`) adds two command-scope `GIT_CONFIG_COUNT` entries, `includeIf.gitdir:COMMON.path` and `includeIf.gitdir:COMMON/worktrees/*.path`, with the glob characters `*`, `?`, `[`, and `\` in `COMMON` escaped. Only agent shells get them.

OpenChamber's server runs Git through simple-git in its own process. In System transport that Git uses the server's inherited environment and the user's Git configuration. For example, `session.moveToWorktree` runs `git fetch -- origin +refs/heads/main:refs/remotes/origin/main` before `git worktree add`, ignores a failure of that fetch, and continues from the existing remote-tracking ref when there is one (`fetchRemoteBranchRef` and its caller in `packages/web/server/lib/git/service.ts` in [openchamber/openchamber](https://github.com/openchamber/openchamber)).

## Goals / Non-Goals

**Goals:**

- Server Git in a checkout that an agent shell routed uses the same broker credential for the same remote, and stops when the route's isle is locked or the checkout is refused.
- One file that the host includes, whose content the broker owns and keeps current.
- The owner's terminal, editor, and Git configuration files stay unchanged.

**Non-Goals:**

- Routing a checkout before any agent shell has visited it.
- Choosing which of the host's Git commands get the include. The host decides that.
- Any change to the daemon, its socket protocol, the credential helper, or the stores.

## Decisions

### The host adds one command-scope include

This design assumes a host contract that does not exist yet and that [openchamber/openchamber#7698](https://github.com/openchamber/openchamber/issues/7698) requests: a manifest contribution, such as `contributes.gitConfig: { include: "FILE" }`, shown in the extension's approval dialog. While the extension is enabled, the host adds one command-scope entry, `include.path=FILE`, to the Git that it runs in System transport, and lets simple-git accept that one entry. Managed and anonymous transport do not get it.

The broker side depends only on these properties: the entry is command scope, it names a file inside the extension package, and the host adds nothing else. The key's name and shape are the host's to define, so the manifest task waits for the upstream outcome. Everything else in this change is useful and testable without it, because a test can pass the same entry to Git itself.

Command scope is required. Git reads system, global, local, and worktree configuration, then command-line configuration ([git-config, FILES](https://git-scm.com/docs/git-config#FILES)). Only a later source can reset `remote.NAME.url` with an empty value after the checkout's own `.git/config` has added its SSH URL. The agent-shell route relies on the same order.

### A packaged file points at the state index

The package ships a fixed file, `git/server.gitconfig`, with one entry: `[include] path = ~/.local/state/agent-credentials-broker/routes/default/server.gitconfig`. Git expands a leading `~/` in `include.path`, and a missing included file is ignored ([git-config, Includes](https://git-scm.com/docs/git-config#_includes)). The manifest names the packaged file.

The package is immutable and versioned, and the index changes whenever a route changes, so the index cannot live in the package. A packaged file is certainly a file that the extension owns, whatever the host decides about paths outside the package. The state directory is fixed (`plugin/paths.js`), so the packaged entry needs no build-time value.

### The index holds one pair of conditions per checkout

`STATE/routes/default/server.gitconfig` holds, for each checkout whose saved result is `routed` or `refused` and that has no `KEY.exclude` marker, the same two conditions that the shell hook adds, `includeIf.gitdir:COMMON.path` and `includeIf.gitdir:COMMON/worktrees/*.path`, each pointing at `KEY.server.gitconfig`. Both writers use one exported function for the conditions and their escaping, so the shell hook and the index cannot match different directories.

Git evaluates `includeIf.gitdir` against the repository that the command runs in, also when the condition sits in an included file, so other repositories see nothing. A linked worktree's Git directory is `COMMON/worktrees/NAME`, which the second condition matches.

Alternative weighed: one include per checkout that the host adds. The host does not know which checkouts the broker routes, and the request asks for one entry.

### The server include is transport only

`KEY.server.gitconfig` holds the route's transport lines and nothing else: the `remote` URL list resets and aliases, `url.URL.insteadOf`, `credential.URL.helper` reset and broker helper, `credential.URL.useHttpPath`, and `http.URL.proactiveAuth`. It holds no `user`, `commit`, `tag`, or `gpg` key. The agent-shell include is the same transport lines followed by the signing or App identity lines.

OpenChamber's Git panel is the owner's own interface, so a commit made there is the owner's and keeps the owner's identity and signing. Server Git that signed with the route's key would need the broker's signer in a process that the broker does not start, and server Git in an App checkout would attribute the owner's commits to the bot. A consequence: in an App-routed checkout, a push from OpenChamber sends the owner's commits with the App's installation token.

A refused checkout's server include holds its refused URLs. Server Git cannot start the refused protocol's remote helper, because the broker's `bin/` is not on the server's `PATH`, so fetch and push fail with Git's own error for an unknown remote helper rather than the broker's refusal message. Git still makes no SSH connection and asks no helper.

### One build writes both includes

`generate` produces the transport lines and the identity lines in one pass from one reading of the remotes and grants. `buildRoute` writes both files in its scratch directory and renames them into place before the result, as it does for the agent-shell include today. A result whose kind is `none` removes `KEY.server.gitconfig`. The saved result records the checkout's common directory, which the index needs, and the result format increases by one, so each checkout rebuilds once at its next agent shell.

### The index is derived, not edited

Each writer rebuilds the whole index from a scan of saved results and exclusion markers, writes it to a temporary file, renames it into place, and scans again. If the second scan differs from what it wrote, it repeats. The writers are `buildRoute` after it publishes a result, and `exclude` and `include`.

The last rename always belongs to a writer whose following scan saw every result published before it, and a result published later belongs to a writer that renames later still, so the final index is complete without a lock. Alternatives weighed:

- **Editing the index in place** loses an entry when two builds read and write it at the same time.
- **A lock file** serializes writers, but a killed process leaves the lock behind, and recovering it needs a timeout and an owner check.

### A lock fails closed

The credential helper answers `quit=true` on a lock, a denial, or an unreachable daemon, and prints the locked message with the isle's name (`git_credential.go`). Git stops without another helper or a prompt ([git-credential](https://git-scm.com/docs/git-credential)), and `http.proactiveAuth` keeps libcurl from sending a netrc entry first. Server Git therefore fails rather than using the owner's SSH key. For a new worktree, OpenChamber continues from the existing remote-tracking ref, which can be older than the remote.

### Rejected ways to reach server Git

- **Git environment variables on the OpenChamber process.** OpenChamber's per-directory environment drops `GIT_CONFIG_*` and `GIT_CONFIG_GLOBAL` before Git sees them. Setting `GIT_CONFIG_COUNT` entries on the server process at launch breaks every simple-git command: simple-git 4 reads `GIT_CONFIG_KEY_N` and refuses `includeIf`, `include.path`, and `credential.*.helper` unless the caller enables `allowUnsafeInclude` or `allowUnsafeCredentialHelper` ([simple-git](https://github.com/steveukx/git-js)), which the host does not do for its own commands.
- **A global configuration file through `GIT_CONFIG_GLOBAL` or `XDG_CONFIG_HOME`.** Global scope is read before `.git/config`, so an empty `remote.NAME.url` there runs before the checkout adds its SSH URL. The SSH URL stays first in the list, and fetch uses it.
- **An include in the checkout's `.git/config`.** It edits a repository configuration file and routes the owner's terminal as well. Removing it on lock, to keep the terminal working, would bring back the SSH key and its password manager prompt for server Git, which is the problem this change solves.
- **An OpenChamber source control provider.** `contributes.sourceControl` cannot serve `github.com`, which the host reserves for its built-in hosts, and managed HTTPS transport needs HTTPS remotes.

## Risks / Trade-offs

- **A checkout that no agent shell has visited is not routed.** The broker learns about a checkout only from an agent shell. Server Git there uses the checkout's own configuration, which is the behavior before this change. → State it in "Known limits" and the reference.
- **The index reflects the last build.** After a grant is removed from `config.json`, server Git in that checkout still asks the broker helper, which refuses, until the next agent shell there rebuilds the route. After a grant is added, server Git stays unrouted until then. Both fail toward the broker or toward the checkout's own configuration, never toward another broker credential. → Document; `exclude` applies at once.
- **The host's Git is not checked.** The route builder verifies the Git on the agent shell's `PATH`. It cannot see which Git OpenChamber's server runs, and the URL list reset and `http.proactiveAuth` need Git 2.46 or newer. → State the requirement in `docs/setup.md`.
- **An existing System binding changes once.** `git remote -v` applies `insteadOf`, so OpenChamber reads the routed `origin` as HTTPS, reports the binding as changed, and asks the owner to confirm System again. → Document as a one-time step in `docs/usage.md`.
- **The host contract can differ.** Upstream may choose another key, refuse extension-supplied includes, or offer a user setting instead. → Only the manifest task depends on the key. A user setting would take the same packaged file path.

## Migration Plan

1. Install the build and choose **Reinstall** in OpenChamber. No daemon restart is needed: the daemon does not change.
2. Each checkout rebuilds its route at its next agent shell, because the result format changes, and gains its server entry then.
3. When the host supports the contribution, the approval dialog shows it. After approval, server Git in routed checkouts uses the broker.

Rollback: disable the extension or install a build without the contribution. The host stops adding the include, and the index files are inert.

## Open Questions

- The contribution key's final name and shape, and whether the host also counts the include in its transport revision. Either answer changes only the manifest task and the binding note in `docs/usage.md`.
