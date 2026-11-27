# Proposal

## Why

An agent that contributes upstream needs to read the target first: the issue it answers, the pull requests already open, the diff under review. In a routed shell, `gh --repo OTHER_OWNER/REPO issue view 12` exits 77 because no grant covers that repository, and `gh-agent upstream` only creates issues and pull requests and posts comments. Agents then improvise anonymous REST calls of their own, with no fixed shape and no bound on what they send or print.

## What Changes

- **`gh-agent public`.** A new read-only subcommand for public GitHub repositories that no grant covers. It accepts six fixed forms and nothing else:
  - `issue view NUMBER --repo OWNER/REPO [--comments]`
  - `issue list --repo OWNER/REPO`
  - `pr view NUMBER --repo OWNER/REPO [--comments]`
  - `pr list --repo OWNER/REPO`
  - `pr diff NUMBER --repo OWNER/REPO`
  - `search issues QUERY --repo OWNER/REPO`
- **Anonymous by construction.** The command sends fixed GitHub REST GET requests with no credential. It does not contact the daemon or read `config.json`, so it works while every isle is locked or the daemon is stopped. Credentials in the environment and in `~/.netrc` stay unused.
- **Bounded and fixed.** Output is a fixed JSON field set, or the diff text, with caps on list length, comment pages, and diff size. Every error is a fixed string. A rate-limited response gives a fixed message with the reset time and no retry.
- **The 77 refusal points to both commands.** The message for an ungranted repository of another owner names `gh-agent upstream` for posts and `gh-agent public` for reads.
- **Docs.** `docs/design.md` gains a row in "What a caller can get" and a section on why reads are anonymous. `docs/usage.md`, `docs/reference.md`, `docs/setup.md`, and `docs/troubleshooting.md` cover the new command and messages.

Who can trigger it: any process that runs as the user can run `gh-agent public`, as with every broker command. It holds nothing to protect: the credential it uses is none, and it can read only what GitHub serves to anyone. A refusal, a missing repository, a rate limit, or a network failure ends the command with a fixed message. It never retries and never falls back to a token.

This change weakens no invariant in `AGENTS.md` or decision in `docs/design.md`. It adds an operation whose selected credential is none.

Not in this change:

- Reads of private repositories, or any authenticated read of an ungranted repository.
- Other `gh` subcommands, flags, or output formats, such as `--json FIELDS`, `--state`, reviews, or checks.
- GraphQL. GitHub serves it only to authenticated callers.

## Capabilities

### New Capabilities

- `github-public-reads`: How `gh-agent public` reads issues, pull requests, diffs, and issue search results in public GitHub repositories without a credential: the accepted forms, the requests and their limits, the output, and the failures.

### Modified Capabilities

- `provider-clis`: The refusal for an ungranted repository of another owner names `gh-agent public` for reads beside `gh-agent upstream` for posts.

## Impact

- `main.go`: `gh-agent` dispatches `public` beside `upstream` and its usage text names both.
- A new Go file for the parser, the anonymous client, and the output; a new test file with `httptest` fixtures.
- `cli_credential.go`: the refusal text, and the tests that assert it.
- `docs/design.md`, `docs/usage.md`, `docs/reference.md`, `docs/setup.md`, `docs/troubleshooting.md`.
- No `config.json` key, socket action, daemon state, or extension service change. No new dependency.
