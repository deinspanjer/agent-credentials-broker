# Proposal

## Why

In a routed agent shell, Git pushes with the broker's credentials, but the next step of normal work, opening and reviewing the pull request, does not. Plain `gh` there can run the user's own setup, such as a 1Password shell plugin that asks for a desktop approval. Nothing serves Bitbucket pull requests. `gh-agent own` serves only the personal identity through a short allowlist. The agent's default path in every routed checkout should use the credentials that the broker already holds.

## What Changes

- **`gh` and `bkt` work in a routed agent shell.** Each runs the real GitHub CLI or Bitbucket CLI with the credential of the identity that grants the target repository, supplied only to that process. Every subcommand the token allows works: pull requests (create, list, view, comment, review, merge), issues, and API reads and writes.
- **One credential, chosen before the call.** The target repository is the one named with `--repo`, `-R`, or `--workspace` and `--repo`. Without one, it is the checkout's single routed remote on that host. A target that no grant covers, a locked isle, or a stopped daemon ends the command before the real CLI starts, with exit code 77, 75, or 69. Nothing falls back to the user's desktop credentials or to another identity.
- **The 1Password `gh` function steps aside in routed shells.** A `gh` shell function, such as the one that `op plugin init` installs, would run ahead of the broker's `gh`. In a routed POSIX shell, the shell plugin removes any `gh` or `bkt` function before the agent's command runs.
- **`gh` and `bkt` cannot change the user's own setup.** They use a configuration directory of the broker's own. `gh auth` and `bkt auth` accept only `status`.
- **`bkt` needs the Atlassian account email.** `bitbucketGit.email` is now accepted without `format`. With a raw API token, `bkt` needs it, and Git does not.
- **`tools.bkt` locates the Bitbucket CLI**, as `tools.gh` locates the GitHub CLI.
- **BREAKING: `gh-agent own` and `githubIdentity.ghRepositories` are removed.** Plain `gh` replaces every `gh-agent own` command. The personal identity's `gh` grant is now `gitCredentialRepositories`, the list that Git already receives the token for. Remove `ghRepositories` from `config.json` before deploying.
- **`gh-agent upstream` is unchanged.** It keeps its classic token, its scope check, and the permission prompt. In a routed shell, `gh` refuses another owner's public repository and names `gh-agent upstream`.

The user's terminal is unaffected. The broker's `gh` and `bkt` are on the `PATH` only in routed agent shells, and nothing edits the user's shell, Git, `gh`, or `bkt` configuration.

This change builds on `route-agent-shells-by-default`: it reuses that change's routed shells, its route results, and its locked and unreachable messages.

## Weakened decisions

- **The daemon no longer limits what the personal token does through `gh`.** `docs/design.md` said that each `githubIdentity` list is a separate grant and that neither Git list allows `gh-agent own`. After this change, `gitCredentialRepositories` grants both Git and `gh`, and the token's own permissions are the only limit on `gh`. This follows the argument already accepted for Git: a process in a routed shell can get that token from the credential helper.
- **The real CLI runs with the agent shell's environment.** The AGENTS.md invariant "give each child process a constructed, minimal environment" is about the daemon's children, and those keep it. The CLI runs in the agent's shell instead. The broker removes every GitHub and Bitbucket credential and configuration variable from that environment, then sets its own. The CLI needs the rest of the environment, such as the route's Git configuration and the working directory.
- **The broker no longer confirms a write.** A pull request made through `gh` or `bkt` is sent by the CLI. The broker runs the CLI once and never again, but it does not check the result URL or author as `gh-agent own pr create` did.

No other invariant changes. Each command uses one credential that configuration selects before the call. A denial ends the command, and nothing retries with another credential.

## Capabilities

### New Capabilities

- `provider-clis`: How the GitHub CLI and the Bitbucket CLI run in a routed agent shell with the broker's credentials: target and credential selection, refusals, the shell function, and isolation from the user's own setup.

### Modified Capabilities

- `external-programs`: The broker also locates `bkt`. A missing `gh` or `bkt` stops that CLI in a routed shell. The scenarios no longer use `gh-agent own`.
- `bitbucket-git`: `bitbucketGit.email` is accepted without `format`.

## Impact

- **Daemon:** a new `cli-credential` request that returns, for one host and repository, the token and the account name of the granting identity and the CLI path from the lease. It uses the same grant lists as the credential helper. Removes `gh_own.go`, the `gh-own` action, and the `ghRepositories` decoding. Touches `broker.go`, `main.go`, `provider.go`, `bitbucket.go`, `tools.go`, and their tests.
- **New program names:** `bin/gh` and `bin/bkt` are names of `agent-credentials-broker`. `bin/gh-agent` remains for `upstream`.
- **Shell plugin:** `plugin/index.js` removes the `gh` and `bkt` functions in routed POSIX shells.
- **State directory:** gains `cli/gh/` and `cli/bkt/`, the CLIs' configuration directories. Nothing in them holds a secret. The directory name and the extension ID are unchanged.
- **Configuration:** adds `tools.bkt`, accepts `bitbucketGit.email` with a raw token, and removes `githubIdentity.ghRepositories`. Because unknown keys are rejected, `ghRepositories` must be removed before the new daemon starts, and a new key added only after the older daemon has stopped.
- **Documentation:** `README.md`, `docs/design.md`, `docs/reference.md`, `docs/usage.md`, and `docs/setup.md`.
- **Credentials:** no credential is newly handed out. The GitHub tokens and the Bitbucket API token that reach `gh` and `bkt` are the ones that the credential helper already returns to Git for the same repositories. The classic upstream token and the signing passphrases still never leave the daemon.
- **Installed users:** one daemon restart, which ends the lease.
