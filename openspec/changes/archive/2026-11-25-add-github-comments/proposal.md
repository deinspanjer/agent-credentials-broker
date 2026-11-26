# Proposal

## Why

An agent can open an issue or a pull request in another owner's public repository through `gh-agent upstream`, but it cannot comment on one. Commenting is the more common contribution: answering a maintainer, adding a proposal to an existing issue, replying on a pull request. Today that work stops, because the broker has no route for it and nothing else may be used in its place.

## What Changes

- **`gh-agent upstream issue comment` and `gh-agent upstream pr comment`.** Each posts one comment on an existing issue or pull request in a public repository of another owner, with the upstream credential. The repository, the number, and the body are inline arguments, so the host's permission prompt shows exactly what will be posted.
- **`gh-agent own issue comment` and `gh-agent own pr comment`.** The same commands for a repository in `githubIdentity.ghRepositories`, with the daily credential.
- **The same checks as a create.** The broker confirms the actor, and for the upstream route the token's scopes and that the repository is public, before it posts. It posts once and prints the comment's URL after confirming it.

Not in this change: editing or deleting a comment, review comments on a diff, and reactions.

## Capabilities

### New Capabilities

- `github-comments`: Commenting on an existing issue or pull request through `gh-agent`, for the configured login's repositories and for public repositories of other owners.

### Modified Capabilities

None.

## Impact

- **Daemon:** `github_create.go`, `broker.go`, `main.go` (usage text), and their tests.
- **Documentation:** `docs/reference.md` (the `gh-agent` grammar) and `docs/usage.md`.
- **Credentials:** `upstream` comments use the credential that `githubUpstream.credential` names, and `own` comments use the one that `githubIdentity.credential` names. A denial ends the command. The upstream commands are triggered by an agent's shell command, which the host shows to the user under the existing `gh-agent upstream *` ask rule.
- **Installed users:** one daemon restart. No change to `config.json`.
