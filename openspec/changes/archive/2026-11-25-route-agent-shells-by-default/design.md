# Design

## Context

See `proposal.md` for the motivation. The specs in this change state the behavior. What the source does before this change:

- `tools/checkout-route.mjs enable CHECKOUT REMOTE...` reads `config.json`, applies the daemon's grant rules (exact lists for `githubIdentity`, `OWNER/*` and `WORKSPACE/*` for named identities and `bitbucketGit`), requires one signer, writes `routes/SHA.gitconfig` for the checkout's Git common directory, and asks Git to confirm the effective URLs before it publishes the file.
- `plugin/index.js` hooks OpenCode's `shell` `create.before`. OpenCode runs that hook once per command, in the server process, before it spawns the shell (`packages/core/src/shell.ts` in OpenCode). The hook runs `git rev-parse --git-common-dir` with `execFileSync` whenever `routes/` exists, then adds the route file through `GIT_CONFIG_COUNT` entries conditioned on `includeIf.gitdir`, and puts `bin/` first on `PATH`. The synchronous call blocks the OpenCode server's event loop for every agent command, routed or not.
- The credential helper prints `quit=true` and nothing else for every refusal: locked isle, unreachable daemon, ungranted repository. The daemon's locked failure is the constant `broker locked; unlock to continue` and names no isle.

Git behavior and costs that the decisions rest on, observed with Git 2.54:

| Probe | Result |
| --- | --- |
| `git rev-parse --git-common-dir` | about 13 ms per call |
| Walking up to `.git` and one `stat` of its `config`, in-process | under 0.01 ms |
| A remote URL `NAME::ADDRESS` | Git runs `git-remote-NAME` from `PATH`, shows its standard error, and exits 128 |
| `gpg.ssh.program` with a `user.signingKey` path that does not exist | Git still runs the program with `-f PATH`, shows its standard error, and creates no commit |
| A credential helper that writes to standard error and replies `quit=true` | Git shows the line, then `credential helper ... told us to quit`, and asks no other helper |

## Goals / Non-Goals

**Goals:**

- No added process per agent command once a checkout's route is known.
- The same route content and Git verification that `enable` produced, for every granted remote.
- A refusal or a lock that stops the agent with a message it can act on.

**Non-Goals:**

- Routing a checkout that a command reaches with `cd` or `git -C` from a shell started elsewhere. Git evaluates the route's `includeIf.gitdir` against the repository it runs in, so that checkout gets its own configuration, as before.
- An unlock prompt, repository-level exclusion, a `gh` shim, and harnesses other than OpenCode.

## Decisions

### The plugin builds a checkout's route on first use

At each `create.before`, the plugin finds the shell's Git common directory, looks up a cached result for it, and applies that result. When the result is missing or stale, the plugin builds it with the existing generator from `tools/checkout-route.mjs`, now taking every granted remote instead of named ones, and waits for it before the shell starts. The first agent command in a checkout therefore already uses the route.

Alternatives:

- **A sweep command that routes every checkout under configured roots.** It needs a new list of roots, misses a clone made after the sweep, and is a step the user must remember. Rejected.
- **Static includes generated from the grants**, conditioned on `includeIf.hasconfig:remote.*.url:PATTERN`, with prefix `insteadOf` and credential rules per grant. No per-checkout state and no per-command lookup, and it would also cover `cd` and harnesses that can only set a static environment. But includes for two grants stack in one checkout, so the broker cannot refuse a checkout that needs two signers: the later include's signer silently wins. Prefix rules also rewrite every remote on a granted prefix, including ones that `enable` deliberately left alone. Rejected for this change. It is the design to revisit when a second harness is added; see "Harnesses".

### The warm path starts no process

The plugin stores one result per Git common directory at `routes/default/SHA.json`, where `SHA` is the SHA-256 of the common directory's real path. The result holds a format version, the inputs it was built from, and one of three kinds: `routed` or `refused` (with `routes/default/SHA.gitconfig`), or `none`. The exclusion marker represents `excluded` without a duplicate cache entry. The tracked inputs are the device, inode, size, and modification time of `config.json` and `COMMON/config`, and the build ID of the installed plugin and route generator.

For each agent command:

1. If the inherited environment sets `GIT_DIR`, `GIT_WORK_TREE`, or `GIT_COMMON_DIR`, skip to the slow path.
2. Walk up from the shell's directory to the first `.git`. A directory is the common directory. A file holds `gitdir: PATH`; read `PATH/commondir` when it exists, as Git does for a linked worktree. Resolve the result with `realpath`. Anything else (no `.git`, an unreadable file, a bare repository) means no route, with no process started.
3. `stat` the exclusion marker, `config.json`, and `COMMON/config`, and read the result file. When the inputs match, apply the result: add the route file through `GIT_CONFIG_COUNT` as before and put `bin/` first on `PATH`. `none` and `excluded` change nothing.

The slow path loads the packaged generator and waits for it. The generator uses asynchronous `execFile` for Git and the broker's offline configuration check, so the OpenCode server keeps running. A separate JavaScript runtime exceeded the first-shell budget. The generator confirms the common directory with `git rev-parse`, asks Git to confirm the effective URLs, and publishes the route file and then the result by `rename`. Two shells building from the same inputs publish the same content.

The installed build provides the generator and the refusal helper together. If an older build is still installed, a plugin reload keeps the older hook until these two files are in place. This protects checkouts that need exclusions before deployment.

Budget, checked by `tools/measure-shell-hook.mjs`: warm path at most 2 ms at the 95th percentile and no child process; slow path at most 300 ms, once per checkout per change of its inputs. The earlier hook already spent about 13 ms in `git rev-parse` per command whenever `routes/` existed, so the warm path is faster than before.

When `config.json` cannot be read or fails validation, the generator keeps the previous result and its route file; without one, the result is `none`. The daemon also keeps its lease on an invalid `config.json`, so the two stay consistent.

Limits of the inputs: remotes defined in a file that the checkout's configuration includes, or in `config.worktree`, are not tracked. A change there reaches agent shells at the next change of `config.json` or `COMMON/config`. `show` always builds fresh, so it shows the difference.

Alternative: run `git rev-parse` on every command, as before, and cache only the route. That keeps 13 ms per command for every checkout, routed or not. Rejected.

### A route covers every granted remote and keeps the push default

A remote is granted when each of its fetch URLs and explicit push URLs is granted under the daemon's rules. A remote with any ungranted URL keeps the checkout's configuration. The route file content per remote is the same as `enable` wrote: reset URL lists, a per-remote alias rewritten once to HTTPS, and the broker helper after an empty helper for each routed URL.

The route no longer sets `remote.pushDefault`. `enable` set it to the first named remote; with no names there is no first one, and the checkout's own push default already reflects the user's choice.

### A checkout that needs two signers gets a refused route

A refused route file has two parts:

- For each granted remote, both URL lists reset to `agent-credentials-broker-refused::REMOTE`. Git runs `git-remote-agent-credentials-broker-refused`, a new name of `agent-credentials-broker` in `bin/`, which prints the fixed message and exits 77 without contacting the daemon. The message names the checkout's granted remotes and their signers by route (`githubIdentity`, `githubIdentities.NAME`, `bitbucketGit`) and the `exclude` command.
- `commit.gpgSign` true, `gpg.format` `ssh`, `gpg.ssh.program` `broker-ssh-keygen`, and `user.signingKey` set to the fixed path `routes/default/refused.pub`. `broker-ssh-keygen` recognizes that path, prints the same message without contacting the daemon, and exits 77.

Ungranted remotes keep the checkout's configuration, as in a routed checkout. The refusal also registers a `prepare-commit-msg` hook that reports the same message before signing. It stops an explicit unsigned commit without replacing the checkout's existing hook configuration.

Alternatives:

- **No route**, so the checkout uses its own configuration. The agent would then push and sign with the user's own credentials, which this change exists to avoid. Rejected.
- **Route the remotes of one signer and leave the rest.** Which identity wins would depend on a rule the user never chose. Rejected.
- **Refuse only fetch and push.** A commit would then sign with the checkout's own signer, the user's desktop signer. Rejected.

### Exclusion is a marker in the state directory

`exclude CHECKOUT` writes the empty file `routes/default/SHA.exclude` and `include CHECKOUT` removes it. The marker keys on the Git common directory, so it covers linked worktrees, and it is independent of the result file, so it survives every rebuild. The marker wins over `refused`.

Alternatives:

- **A repository list in `config.json`**, such as `routeExclusions`. It would cover every clone of a repository, including future clones. It needs a daemon decoder change, and with the unknown-key rule the older daemon must stop before the user edits the file. Reasonable as a follow-up if per-checkout exclusion proves tedious.
- **A key in the checkout's own Git configuration.** It edits the checkout, and the checkout's content would then decide its own routing. Rejected.

### The tool keeps only commands that still mean something

`tools/checkout-route.mjs` takes `exclude CHECKOUT`, `include CHECKOUT`, and `show CHECKOUT`. `enable` and `disable` are removed rather than kept as aliases: `enable` has no effect left, and `disable` deleted a route that the next shell would rebuild. `show` runs the generator into a temporary directory, as `tools/check-shell-routes.mjs` does, and prints the result kind, each routed remote with its HTTPS URL and signer route, and the reason for `none` or `refused`. It writes nothing under the state directory and prints no credential value.

The new results live under `routes/default/`, apart from the old `routes/SHA.gitconfig` files. The new plugin ignores the old files and does not delete them, so an earlier build still finds its hand-made routes.

### A locked reply names the isle and the operation

The daemon's failure for a locked or expired credential gains two fields beside the code 75: `isle`, as `TYPE/NAME`, and `operation`, one of `git-credential`, `signing`, `gh-own`, `gh-upstream`, `remote-head`, `identity`, and `bitbucket-read`. The Git credential endpoint sends these fields in headers, with no credential body. The isle name comes from `config.json`, never provider output. The legacy 1Password lease has no isle and keeps its current message. If a write may have occurred, the client still says to check GitHub before retrying.

Each client prints one line from the reply:

| Client | Locked | Daemon unreachable | Not granted |
| --- | --- | --- | --- |
| Credential helper | `agent-credentials-broker: keeper/work is locked. Unlock it in Work Status, then run the command again.` then `quit=true` | `agent-credentials-broker: the broker is not running.` then `quit=true` | `agent-credentials-broker: config.json grants no credential for this repository.` then `quit=true` |
| `broker-ssh-keygen` | Same locked line, exit 75 | Same unreachable line, exit 69 | Existing message, exit 77 |
| `gh-agent`, `remote-head`, `identity` | Same locked line, exit 75 | Same unreachable line, exit 69 | Existing message, exit 77 |

The helper keeps exit 0 and `quit=true`, because Git's helper protocol reads the reply, not the exit code; Git then exits 128. The `operation` field is not printed in this change. It is there so that the next change can record what is waiting.

### The unlock prompt belongs in the next change

Recommendation: build it next, on the locked reply, with Work Status as the place the user answers.

- **Mechanism: a pending request in Work Status.** The daemon records the latest locked request per isle in memory, with the operation and repository. Work Status shows "An agent is waiting for keeper/work" with that isle's existing unlock methods, which already work from the Mac and from a phone. The client waits a bounded time, polls the daemon, and continues with the same credential once the isle unlocks, or exits 75 at the deadline. An OpenChamber notification could reach the user when Work Status is closed, if the extension service can send one.
- **Not a Touch ID dialog started by the request.** Any process that runs as the user can reach the socket, so a request-started dialog lets any process put a dialog in front of the user, and the user may be away from the Mac. An unlock stays an act the user starts.
- **Not the shell permission prompt.** It approves one command; it cannot carry a Keeper share link or a Keychain password, and safety-net mode can answer it without the user.
- **No "allow once" in the first version.** This broker's lease is per isle, not per command. An unlock is the only answer.

Why not in this change: the prompt needs a waiting client, a bounded wait, a pending state in the daemon, a Work Status view, and a policy for unanswered and declined asks. Each is a decision with its own failure modes, and this change already moves every agent operation in every granted checkout. The default-routing change stands alone without it: an agent that hits a locked isle stops with a message that names the isle.

### Harnesses

After this change, one harness is supported: OpenCode sessions served by OpenChamber with the extension.

Every other harness would share one need: a harness-neutral entry point, such as `agent-credentials-broker shell-env CWD`, that prints the environment the plugin adds. This change keeps the plugin's logic in one module so that such a command can reuse it later.

### Plain gh stays the user's

`gh` in an agent shell keeps the user's configuration. A shim that refused `gh` would stop every GitHub operation in checkouts routed through a named identity, because `gh-agent` serves only `githubIdentity`. The usage docs say that `gh-agent` is the agent's GitHub path.

## Risks / Trade-offs

- [A wildcard routes a checkout that should keep its own credentials, such as one that another credential tool manages] → `show` reports what each checkout gets, and `exclude` leaves that checkout on its own configuration.
- [A command that `cd`s into another checkout uses that checkout's own credentials] → A known limit, stated in "Known limits".
- [The first agent command in a checkout waits for the build] → At most 300 ms, once per checkout per input change, off the server's event loop.
- [A remote defined in an included file changes without rebuilding the route] → `show` builds fresh. The reference names the tracked inputs.
- [`config.json` changes before the isle renews, so a route names a key the daemon does not know yet] → `git commit` fails with the existing message until renewal, as before.
- [An invalid `config.json` leaves new checkouts unrouted] → The previous results stand. A new checkout uses its own configuration until `config.json` is fixed.
- [More agent operations reach the broker's credentials] → Only for repositories that `config.json` already grants, with tokens scoped by the user.
