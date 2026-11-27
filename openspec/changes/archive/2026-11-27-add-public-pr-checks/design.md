# Design

## Context

`gh-agent public` reads GitHub's REST API without a credential through one client: a fresh HTTP/1 connection per request, no redirect, no retry, fixed error messages, and a fixed message for a spent rate limit. The real `gh pr checks` uses GraphQL, which requires authentication, so the wrapper cannot serve it anonymously ([GitHub GraphQL: authentication is required](https://docs.github.com/en/graphql/guides/forming-calls-with-graphql#authenticating-with-graphql)).

GitHub reports a commit's CI in three places, and none is complete alone ([check runs](https://docs.github.com/en/rest/checks/runs#list-check-runs-for-a-git-reference), [combined status](https://docs.github.com/en/rest/commits/statuses#get-the-combined-status-for-a-specific-reference), [workflow runs](https://docs.github.com/en/rest/actions/workflow-runs#list-workflow-runs-for-a-repository)):

- A workflow run that waits for a maintainer's approval, as a first-time contributor's pull request run does, has conclusion `action_required` and no jobs, so it creates no check run.
- The combined status is `pending` when the commit has no status at all.
- An app can add check runs that pass while no workflow ran.

## Goals / Non-Goals

**Goals:**

- One command that resolves the head commit and reads all three sources with the existing anonymous client.
- A single field that an agent can quote without misreading the three sources.
- A watch that costs a known, small share of the anonymous limit.

**Non-Goals:**

- Jobs and logs. Each run's `jobsUrl` is public and listed; logs need a credential.
- Choosing which workflows should have run. Anonymous callers cannot see branch protection's required checks.

## Decisions

### The command derives a conclusion instead of copying GitHub's

The output omits GitHub's combined status `state` and reports a `conclusion` computed from the items. Copying the combined state would repeat the `pending`-with-no-status trap. A pass/fail boolean was weighed and rejected: it cannot say "nothing ran" or "waiting for approval", which are the states an agent misreports.

The order puts what needs a person's action first: `failure`, then `action_required`, then `pending`. `incomplete`, `none`, and `checks_only` come before `success` because each means the command cannot see enough to claim it. `success` needs at least one Actions run or status: a repository whose only CI is an app's check runs gets `checks_only`, which is honest about what the command can verify. Any completed conclusion outside `success`, `neutral`, `skipped`, and `action_required`, including `cancelled`, `stale`, and values GitHub adds later, counts as `failure`, so an unknown value can never read as a pass.

### A cancelled run that a later run replaced does not count

GitHub lists every Actions run on the commit, while check runs default to the latest per name and the combined status to the latest per context. A second trigger on the same commit, such as `labeled` after `opened`, starts a new run, and `concurrency` with `cancel-in-progress` cancels the earlier one. A cancelled run with a later run of the same workflow ID and event that did not end `skipped` does not count, and stays listed with `superseded`. A re-run updates its run in place, so it needs no special case. Keeping only the newest run of each workflow was weighed and rejected: a later trigger whose jobs all skip would hide an earlier failure and report `success`. A run with any other result counts, and a `skipped` run replaces nothing, because it tested nothing. The command cannot see jobs, so a later run that GitHub reports as `success` while all of its jobs skipped would still replace a cancelled run. Keying by event as well keeps a `push` run and a `pull_request` run of one workflow separate, because each can fail on its own. A run without a workflow ID is never marked. Check runs use GitHub's default `filter=latest`, the most recent check run per name. When the replacing run's jobs have the same names, the cancelled jobs' check runs drop out once they report. Otherwise they stay as `cancelled` and give `failure`, the safe direction.

### One page per listing

Each listing reads one page of 100 and reports GitHub's `totalCount`. A second page would make the request count depend on the data. When `totalCount` is larger, the conclusion is `incomplete` unless a listed item already shows `failure`, `action_required`, or `pending`.

### The head SHA is checked before it enters a path

The SHA from the pull request must be 40 lowercase hexadecimal characters; anything else is an unreadable response. The value goes into the next three request paths, so the check keeps a response from steering them.

### A fixed watch: 180 seconds, 10 rounds

A round costs four requests, and GitHub allows 60 anonymous requests per hour per IP address ([rate limits for the REST API](https://docs.github.com/en/rest/using-the-rest-api/rate-limits-for-the-rest-api#primary-rate-limit-for-unauthenticated-users)). Ten rounds cost at most 40 and leave room for other reads; 180 seconds spreads them over about 27 minutes, long enough for a typical workflow. Configurable interval and rounds were weighed and rejected: each `gh-agent public` form is fixed so that a permission rule can allow it as a pattern, and a caller-chosen interval could spend the limit.

Each round reads the pull request again, so a push during the watch moves the next three requests to the new commit.

The watch ends after a round with at least one item, no pending item, and no incomplete listing. `none` keeps watching, because CI often starts seconds after a push. `action_required` ends the watch: approval waits on a person, and polling it would spend the limit.

### Rate limit: stop before the round that cannot finish

After each round, the command reads `X-RateLimit-Remaining` from the round's last response. If fewer than four requests remain, it prints the final snapshot with `watchEnded: rate_limit`, names the reset time on standard error, and exits 0, because every printed snapshot is complete. A round that the limit or any other refusal stops partway ends with the existing fixed message and exit 69, printing nothing for that round. Repeating a round is polling on a fixed schedule, not a retry: a failed request ends the command.

### Output lines

A snapshot prints one JSON object. The watch prints JSON Lines: the first round, each round that differs from the last printed one, and always the final round with `watchEnded`. Printing every round would repeat identical objects; printing only the end would hide a head change or a failure until the watch ends.

## Risks / Trade-offs

- [A workflow that GitHub has not created yet looks like `checks_only` or `success` from statuses alone] → The watch keeps watching on `none`; the docs say that the conclusion covers only what GitHub reports.
- [GitHub updates the pull request's head a moment after a push, so a watch started at once can read the previous commit and settle on its CI] → The docs say to compare `headSha` with the pushed commit and run the command again if they differ. An expected-SHA flag was weighed and left out: the mismatch is visible in the output.
- [A shared IP address can spend the anonymous limit for every caller] → The watch stops before a round it cannot pay for, and its message names the reset time.
- [A watch blocks the caller for up to about 27 minutes] → The docs say to run it as a background command.
