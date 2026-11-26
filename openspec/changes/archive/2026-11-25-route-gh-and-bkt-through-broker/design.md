# Design

## Context

See `proposal.md` for the motivation and `specs/provider-clis/spec.md` for the behavior. What existed before this change:

- `gh-agent own` sends `gh-own` to the daemon. The daemon checks the arguments against `permitsGH` (GET `user`, and `repos/OWNER/REPO` with `commits`, `issues`, or `pulls` below it) or `parseCreate` (issue and pull-request creation), then runs `tools.gh` with `GH_TOKEN` in a temporary, empty `gh` configuration (`gh_own.go`), or posts itself (`github_create.go`). It serves `githubIdentity` and `ghRepositories` only.
- The credential helper (`git_credential.go`) returns, over the socket, the token of the GitHub identity whose `gitCredentialRepositories` grants a repository, or the `bitbucketGit` API token. For `openchamber-basic` it returns the part after the email. Any process that can reach the socket gets the same answer.
- `bitbucketGit.email` is checked only with `openchamber-basic`.
- `route-agent-shells-by-default` routes granted checkouts in OpenCode shells and caches the result at `routes/default/SHA.json`. `add-onepassword-store` removed the old single-lease 1Password route. The configured isles now own credentials and their deadlines, independent of the store type.
- In a routed checkout, `git remote -v` shows the canonical HTTPS URLs, because Git applies the route's `insteadOf` rewrite.

Facts about the agent shell and the tools:

- A user's shell startup files may define a `gh` function, such as `gh() { op plugin run -- gh "$@"; }` from a 1Password shell plugin, and may load it in agent shells too. OpenCode runs agent commands in a non-interactive `zsh` that reads `~/.zshenv`, and a shell function runs ahead of any program on the `PATH`. So a `gh` program in `bin/` alone would not run: the function would first ask 1Password.
- The `bkt` this design targets is `bitbucket-cli` by avivsinai, from the `avivsinai/tap` Homebrew tap. It is not `dimo414/bkt`, a caching tool in Homebrew core with the same command name; the two formulas conflict.
- OpenCode's shell `create.before` hook receives the command, the working directory, the shell, and the environment, and may change each before the shell starts (`packages/core/src/shell.ts`, `create`).

### Provider and tool facts this design relies on

| Fact | Source |
| --- | --- |
| Bitbucket API token scope `read:pullrequest:bitbucket` allows viewing pull requests and commenting on them. `write:pullrequest:bitbucket` allows creating, updating, approving, declining, and merging. Neither implies the repository scopes. | [API token permissions](https://support.atlassian.com/bitbucket-cloud/docs/api-token-permissions/) |
| Per endpoint: list, get, list comments, and create a comment need `read:pullrequest:bitbucket`. Create, approve, and merge need `read:pullrequest:bitbucket` and `write:pullrequest:bitbucket`. | [Pull requests REST reference](https://developer.atlassian.com/cloud/bitbucket/rest/api-group-pullrequests/) |
| A Bitbucket API token authenticates REST calls as Basic `email:token`, or as `Bearer token` without the email. Git uses `x-bitbucket-api-token-auth` as the username. | [Using API tokens](https://support.atlassian.com/bitbucket-cloud/docs/using-api-tokens/) |
| Fine-grained GitHub permissions: **Pull requests** read for listing and reading pull requests; write for creating, editing, review comments, and reviews. Issue comments need **Issues** or **Pull requests** write. Merging needs **Contents** write. | [Permissions required for fine-grained personal access tokens](https://docs.github.com/en/rest/authentication/permissions-required-for-fine-grained-personal-access-tokens) |
| An organization can require approval of fine-grained tokens. A pending token reads only public resources. A fine-grained token cannot contribute to a public repository where the user is not a member, and cannot call the Checks API. | [Managing your personal access tokens](https://docs.github.com/en/authentication/keeping-your-account-and-data-secure/managing-your-personal-access-tokens) |
| `gh` uses `GH_TOKEN` ahead of stored credentials for `github.com`; `GH_REPO` names the repository for commands that would read it from the local checkout. | `gh help environment`, `gh` 2.105.0 |
| `bkt` takes `BKT_TOKEN` with `BKT_HOST`, `BKT_USERNAME` (the Atlassian email for a user API token), `BKT_AUTH_METHOD`, `BKT_WORKSPACE`, `BKT_REPO`, and `BKT_CONFIG_DIR`, and then needs no login or configuration file. Since 0.39.0 it sends `BKT_TOKEN` only to `BKT_HOST` and refuses another host. `auth login` and `auth logout` fail while `BKT_TOKEN` is set. Extensions do not receive the `BKT_*` credentials. | `README.md` and `CHANGELOG.md` of `bitbucket-cli` 0.41.0; `bkt auth login --help` |

The design sets `BKT_WORKSPACE` and `BKT_REPO`, so it does not depend on whether `bkt` infers the workspace and repository from a remote.

## Goals / Non-Goals

**Goals:**

- An agent's ordinary `gh` and `bkt` commands work in a routed checkout, with the tools' full grammar, file inputs, and output formats.
- The same tokens that Git already receives, and no other.
- A refusal, a lock, or a stopped daemon ends the command before the real CLI starts.

**Non-Goals:**

- `gh` or `bkt` in an unrouted agent shell. Such a shell keeps the user's tools, as Git does there.
- Agent shells other than OpenCode's. `route-agent-shells-by-default` describes the entry point they would need.
- Bitbucket Data Center, GitHub Enterprise Server, and `ghe.com`.

## Decisions

### Run the real CLI in the agent's shell with the token in its environment

`bin/gh` and `bin/bkt` are new names of `agent-credentials-broker`. Each runs in the agent's shell: it selects the target repository, asks the daemon for that repository's credential, builds the CLI's environment, and replaces itself with the real CLI (`exec`). The token is in the environment of that one process tree only.

Alternative: **run the CLI inside the daemon**, as `gh-agent own` does. The daemon would have to allowlist subcommands and flags, it would lack the agent's working directory and Git context (`gh pr create` reads the branch and its remote), it could not read `--body-file` paths or stream output, and every new subcommand would need a broker change. It would also not reduce exposure: the credential helper already returns the same tokens to any socket caller for the same repositories. Rejected.

#### What a caller can obtain

The daemon does not authenticate its callers, so this is the reach of any process that runs as the same user during a lease:

| Credential | Before this change | After this change |
| --- | --- | --- |
| Personal GitHub token (`githubIdentity`) | The token, through the credential helper, for a repository in `gitCredentialRepositories`. `gh-agent own` ran allowlisted calls for `ghRepositories`. | The same token, through the helper or `cli-credential`, for the same repositories. The token's permissions alone limit what `gh` does with it. |
| Named GitHub token (`githubIdentities.NAME`) | The token, through the helper, for a repository that its `gitCredentialRepositories` grants. | The same, through the helper or `cli-credential`. |
| Bitbucket API token (`bitbucketGit`) | The token, through the helper, for a granted repository. | The same, through the helper or `cli-credential`, plus `bitbucketGit.email`, which is configuration, not a secret. |
| Classic upstream token, `bitbucketRead` credential, signing passphrases and keys | Never the value. | Unchanged. |

Inside the agent's shell, the token is in the CLI's environment and in the environment of each process that the CLI starts: Git, a pager, an editor, a `gh` extension. Another process that runs as the same user can read that environment with `ps`. That reach is the same as the socket's.

### The target repository selects the credential

The wrapper finds the target before it contacts the daemon:

1. **Named target.** For `gh`: `--repo`, `-R`, `--repo=VALUE`, or `-RVALUE` before `--`, then `GH_REPO` from the inherited environment. For `bkt`: `--workspace` and `--repo` before `--`. If only one is given, infer the other from the routed Bitbucket targets if those targets agree. The wrapper requires a routed checkout even when the user names a target.
2. **Checkout.** Otherwise the wrapper walks up from the working directory to the Git common directory, as the shell plugin does, and reads that checkout's cached route result. Exactly one routed repository on the CLI's host is the target. Several give exit 64 with a line that says to add `--repo`. None, no result, or a `none`, `excluded`, or `refused` result gives exit 77 with the not-granted line.

Then the wrapper sends the host, repository, and tool to `POST /cli-credential` on the private daemon socket. This endpoint keeps tokens out of the general `/command` reply used by Work Status. The daemon uses the same grant lookup as the Git credential helper (`gitIdentity` with `gitCredential`, or `bitbucketGit.permits`). Success returns the token, account name, and tool path from the owning isle's lease. A lock returns `75` with the isle and operation. The wrapper uses the existing lock, unreachable-daemon, and not-granted lines. A GitHub denial for another owner also names `gh-agent upstream`.

`gh` gets `GH_REPO` set to the target, so that `gh` acts on the repository whose credential it holds and does not pick an unrouted `upstream` remote. `bkt` gets `BKT_WORKSPACE` and `BKT_REPO`.

Arguments that name another repository in a way the wrapper does not parse, such as `gh api repos/OTHER/REPO`, use the selected token. The token's permissions decide them. This is the boundary already accepted for Git.

Alternatives:

- **Select by the checkout only, ignoring `--repo`.** Simpler, but `gh issue list --repo EXAMPLE-ORG/OTHER` from a personal checkout would send the personal token to an organization repository. Rejected.
- **Parse every API path and refuse a mismatch.** `gh` and `bkt` reach repositories through GraphQL, URLs, and positional arguments; a parser would be incomplete and would refuse ordinary work. Rejected.

### The CLI's environment

The wrapper removes the inherited GitHub auth and routing variables and all `BKT_*` variables. It keeps `HOME`, `PATH`, the terminal settings, and the command-scoped `GIT_CONFIG_*` entries installed by the hook. It replaces `GIT_CONFIG_GLOBAL` and removes the legacy `GIT_CONFIG` file override. `GIT_CONFIG_GLOBAL` points to the broker-owned `gitconfig` for that CLI. `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, and `XDG_CACHE_HOME` point to that CLI's directory too. It then sets:

| CLI | Variables |
| --- | --- |
| `gh` | `GH_TOKEN`, `GH_HOST=github.com`, `GH_REPO`, `GH_CONFIG_DIR=STATE/cli/gh`, `GH_PROMPT_DISABLED=1`, `GH_NO_UPDATE_NOTIFIER=1`, `GH_NO_EXTENSION_UPDATE_NOTIFIER=1` |
| `bkt` | `BKT_TOKEN`, `BKT_USERNAME` (the email), `BKT_AUTH_METHOD=basic`, `BKT_HOST=https://bitbucket.org`, `BKT_WORKSPACE`, `BKT_REPO`, `BKT_CONFIG_DIR=STATE/cli/bkt` |

`STATE/cli/gh` and `STATE/cli/bkt` are created with mode `0700`. They persist, because the wrapper replaces itself with the CLI and cannot remove a temporary directory afterwards. They hold no credential: the token comes only from the environment, which neither CLI writes to its configuration, and the `auth` subcommands that would store one are refused.

The daemon's own child processes keep a constructed, minimal environment. The CLI is not one of them: it runs in the agent's shell.

### Refused subcommands protect the user's setup

`gh auth` and `bkt auth` accept only `status`. The refusal stops before a socket request or CLI launch. Other subcommands run with their original arguments and working directory.

The isolation boundary is the user's own settings, not the checkout. `gh repo set-default`, `gh pr checkout`, and other commands can edit checkout-local Git configuration as usual. CLI settings, extension data, and global Git writes go to broker-owned paths. The wrapper does not sandbox arbitrary same-user code run by aliases or extensions.


### The shell plugin removes gh and bkt functions in routed shells

When the plugin routes or refuses a shell and the shell is `sh`, `bash`, `zsh`, `dash`, or `ksh`, it removes `gh` and `bkt` functions after startup. `zsh` reports failure for a missing function, so the prefix checks actual command resolution rather than trusting the `unset` status. It restores the broker's place on `PATH` if startup changed it. If either command is still shadowed, the shell stops before the agent command. The hook does this only when both wrappers are installed. A source reload before the wrappers are installed keeps the user's functions in place. Other shells are left alone.

Alternatives:

- **The user guards the `source` line in `~/.zshenv`** on a variable that the plugin sets. Explicit, but every user with a 1Password plugin must edit a dotfile, and a missed edit fails toward the user's desktop credentials. Kept as the documented fallback for other shells.
- **A `ZDOTDIR` wrapper** that sources the user's startup files and then removes the functions. Specific to `zsh`, and it changes which startup files an interactive shell reads. Rejected.
- **Leave the function.** `op plugin run -- gh` would run `bin/gh` from the `PATH`, but only after a 1Password approval for its own token, which the broker then discards. Rejected: removing that prompt is the purpose of this change.

### gh-agent own goes; gh-agent upstream stays

`gh-agent own` and `githubIdentity.ghRepositories` are removed with the old reader and the personal write branch. Plain `gh` covers each `own` command and more. Keeping `own` as an alias would leave two paths with different grants for the same token.

`ghRepositories` is removed rather than kept as the `gh` grant. A separate list would let `gh` be refused in a repository that Git already pushes to with the same token, with no security gain. The personal `gh` grant is `gitCredentialRepositories`.

`gh-agent upstream` keeps its classic token, its `public_repo` scope check, its public-repository check, and the **Ask every time** permission prompt. No requirement in this change touches it. `gh` refuses an ungranted repository of another owner and names `gh-agent upstream`, because the fine-grained token cannot write there.

### bkt uses Basic authentication with the configured email

The broker passes `bitbucketGit.email` as `BKT_USERNAME` with `BKT_AUTH_METHOD=basic`. For `openchamber-basic` the email is already required and checked against the stored value. For a raw token, `bitbucketGit.email` becomes accepted; without it, `bkt` exits 77 and names the key, and Git is unaffected.

Alternative: **Bearer authentication**, which Atlassian supports for API tokens and which needs no email. The `bkt` README describes bearer for resource access tokens and says that commands needing a user identity, such as `bkt pr list --mine`, need a user token with basic authentication or OAuth. Basic matches how `bkt` treats a user API token. Bearer can follow if a raw-token user wants no email in configuration.

### A running command outlives a lock

A lock or expiry stops new commands at the wrapper. A `gh` or `bkt` process that already started keeps its token until it exits, as a running `git push` does. Killing it on a lock could leave a write half done, with an outcome the agent cannot know.

### Locating bkt

`tools.bkt` joins `tools.gh` and `tools.keeper`, with the same rules: an absolute path, else `/opt/homebrew/bin/bkt` or `/usr/local/bin/bkt`, never the `PATH`. The wrapper must never find `bin/gh` or `bin/bkt` itself, and the `PATH` rule guarantees that.

## Risks / Trade-offs

- [The command that OpenCode records includes the wrapper-selection prefix] → It applies only in routed POSIX shells. The permission prompt runs before the hook, so approvals see the agent's command.
- [A process in the agent's shell, or any process that runs as the same user, reads the token from a CLI's environment] → The same tokens are available from the credential helper today. Scope each token for agent work. `docs/design.md` says so.
- [A `bkt` older than 0.39.0 could send `BKT_TOKEN` to an active context's host] → The broker sets `BKT_CONFIG_DIR` to its own empty directory, so no context exists. Setup names 0.39.0 as the minimum.
- [`tools.bkt` or a standard path finds `dimo414/bkt`, the caching tool] → It would run the remaining arguments as a command with the token in its environment. Setup names the `bitbucket-cli` formula, and the two formulas cannot be installed side by side.
- [An organization GitHub token is still pending organization approval, or lacks **Pull requests** write] → The provider denies the call, and the CLI reports it. The user requests approval or adds the permission; the token value does not change.
- [The Bitbucket token lacks the pull-request scopes] → The provider denies the call. Pull-request work needs an API token with `read:repository:bitbucket`, `write:repository:bitbucket`, `read:pullrequest:bitbucket`, and `write:pullrequest:bitbucket`, limited to the workspace.
- [`gh pr checks` may fail with a fine-grained token, because it may read check runs through the Checks API] → A fine-grained token cannot call the Checks API (see the facts above); the token type decides it, not the broker.
- [An agent's `gh` in a personal fork checkout creates a pull request in the fork, not upstream] → `GH_REPO` is the routed remote. The upstream route is `gh-agent upstream`, and `docs/usage.md` says so.

## Migration Plan

The broker does not migrate configuration: `ghRepositories` must be removed from `config.json` by hand before the new daemon starts, because unknown keys are rejected.
