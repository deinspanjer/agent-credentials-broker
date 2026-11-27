# Proposal

## Why

An agent that contributes to another owner's public repository needs that pull request's CI. `gh pr checks --repo OTHER-OWNER/REPO` is refused for an ungranted repository, and `gh api` with an upstream endpoint path sends the checkout's own token. The only working path is a hand-written sequence of anonymous REST requests whose results are easy to misread: passing check runs beside workflow runs that wait for a maintainer's approval, or GitHub's combined status `pending` when no status exists at all.

## What Changes

- **A new form, `gh-agent public pr checks NUMBER --repo OWNER/REPO`.** It reads the pull request's current head commit, then that commit's check runs, commit statuses, and Actions runs, without a credential, like the other `gh-agent public` forms. It prints one JSON object with each item's state and link and one `conclusion`.
- **A conclusion that does not overstate.** `success` requires at least one Actions run or commit status and every item completed successfully. Check runs that pass while no Actions run or status exists give `checks_only`. No CI at all gives `none`. Runs that wait for approval give `action_required`. A listing longer than one page gives `incomplete`. A cancelled run that a later run of the same workflow replaced on the same commit, as concurrency does, does not count.
- **A bounded watch, `--watch`.** It repeats the snapshot on a fixed interval for a fixed number of rounds, reads the head commit again each round so it follows a push, and ends when nothing is pending. It stops before a round that the anonymous rate limit cannot pay for, and it stops at any refusal from GitHub. It never retries a request and never uses a credential.
- **Guidance.** The `gh` refusal for an ungranted repository names `gh-agent public pr checks` for CI. The CI section of `docs/usage.md` leads with the new command.

Not in this change: `gh pr checks` through the `gh` wrapper, job lists and logs, and any credential for CI reads.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `github-public-reads`: a seventh form, `pr checks`, with its output, conclusion rules, request count, and the bounded watch.
- `provider-clis`: the refusal for an ungranted GitHub repository names `gh-agent public pr checks` for CI.

## Impact

- **Code:** `github_public.go` parses the form, and a new `github_public_checks.go` holds the snapshot and the watch. `cli_credential.go` changes one fixed message.
- **Credentials:** none. The form uses the anonymous client of the other `gh-agent public` forms: no `Authorization` header, no daemon connection, no `config.json` read, no `~/.netrc`. A refusal or a spent limit ends the command. No invariant in `AGENTS.md` is weakened.
- **Who can trigger it:** any process that runs `gh-agent`. It reads only what GitHub serves to anonymous callers.
- **Rate limit:** one snapshot costs four of GitHub's 60 anonymous requests per hour; a full watch costs at most 40.
- **Docs:** `docs/reference.md`, `docs/usage.md`, `docs/troubleshooting.md`, and `docs/design.md`.
