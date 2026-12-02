# Design

## Context

`gh-agent upstream` parses one inline form in the daemon, selects one GitHub route, and sends the write with that route's classic token after it checks the actor, the scopes, and that the repository is public and allowed. An edit reads the target first and confirms that the route's login authored it. Every write is one request without redirect or retry, confirmed against the response. `gh-agent public` reads without a credential and without the daemon. See proposal.md for the forms this change adds.

## Goals / Non-Goals

**Goals:**

- Each new form fits the existing model: one credential chosen before the call, explicit `--repo`, inline text, one write, a confirmed result, and fixed error text.
- A form that changes an existing item acts only on an item that the route's login authored.

**Non-Goals:**

- Maintainer actions: labels, assignees, reviewers, merges, and reviews on others' pull requests.
- New configuration keys. The new forms use the existing route settings.

## Decisions

### One table of forms

The parser reads every form from one table: whether the form takes a positional number, its required flags, and its optional flags. `--route` is optional everywhere, and `--draft` is the only flag without a value. The earlier parser branched on the verb and could not express optional flags or a flag without a value. A table keeps the accepted surface in one place, where a reviewer can compare it with the reference.

Alternative: one parser per form. It repeats the flag rules that every form shares, such as one appearance per flag, no empty value, and no NUL.

### Draft state through GraphQL

GitHub's REST update for a pull request takes `title`, `body`, `state`, `base`, and `maintainer_can_modify`, but not `draft` ([Update a pull request](https://docs.github.com/en/rest/pulls/pulls#update-a-pull-request)). Draft state changes only through the GraphQL mutations `convertPullRequestToDraft` and `markPullRequestReadyForReview` ([GraphQL pull request mutations](https://docs.github.com/en/graphql/reference/pulls)). The broker reads the pull request over REST, which confirms the author, the state, and the current draft flag and gives the node ID. It then sends one mutation. GraphQL answers HTTP 200 even when a mutation fails, so the broker requires an empty error list and a returned pull request with the same number, repository, URL, author, and the asked draft state. It never prints GraphQL error text.

A pull request already in the asked state gets no write, and the command succeeds. Running the command twice therefore ends in the same state, and the second run sends nothing.

Creation as a draft needs no GraphQL: the REST create accepts `draft` ([Create a pull request](https://docs.github.com/en/rest/pulls/pulls#create-a-pull-request)).

### Author checks for every change to an existing item

Edits, closes, reopens, and draft changes read the issue or pull request first, as body edits already did. Comment edits and deletes read the comment and require its URL to lie in the named repository, because a comment ID does not name a repository and GitHub's comment endpoint would otherwise accept an ID from anywhere the token can write. Provider permission alone does not prove authorship: a maintainer's token, for example, could edit anyone's comment.

A review reply is a new comment, like a conversation comment, so it needs no author check on the thread. Its result must be a `discussion_r` URL on the named pull request.

### Job logs with the daily token

GitHub refuses an anonymous request for a job log, even in a public repository. A fine-grained token reads another owner's public job log, since such a token has read access to all public repositories. The route's daily token therefore serves `run log`, and the classic token stays limited to writes. The daemon uses the token itself and never returns it. GitHub answers with HTTP 302 to a signed download address. The broker follows that one redirect itself, without a credential, so the token reaches only `api.github.com`.

The daemon checks anonymously that the repository is public before it sends the token, and it refuses a repository that the route grants, which routed `gh` already serves. `upstreamRepositories` does not apply: it limits where the classic token writes, and this read does not use that token.

The output is the last 1 MiB of the log, starting at a whole line, because a failure's cause is usually near the end. The daemon reads at most 64 MiB to find it. A note on standard error says when the output is cut. The command stays under `gh-agent upstream`, so the host's approval covers every use of a credential against another owner's repository.

Alternatives: the classic token, which can write and so carries more risk than this read needs; and check-run annotations, which anonymous callers can read but which hold only what a workflow chose to annotate.

### Reviews read anonymously, newest comments kept

`pr reviews` sends two anonymous requests, the reviews and the review comments, with 100 entries each. Review comments are requested newest first and printed oldest first, so a long review keeps its latest feedback. A list is marked truncated only when GitHub's `Link` header names a further page, so exactly 100 entries do not read as truncated.

Alternative: fetch the pull request first to learn the review comment count, as `--comments` does with the conversation count. That costs a third request for a flag that the `Link` header already gives.

## Risks / Trade-offs

- [GitHub changes the GraphQL error shape or adds a mutation result field] → The broker requires the fields it checks and ignores the rest. An unexpected shape fails the confirmation and tells the caller to check the target.
- [A log download address on another host] → The broker sends no credential there and requires `https`. It reads at most 64 MiB.
- [A long log as JSON in the daemon's reply] → Escaped control characters can grow 1 MiB of log to about 6 MiB. The client's reply limit for `gh-agent upstream` rises to 8 MiB.

## Migration Plan

None. Existing forms keep their behavior. The host's `gh-agent upstream *` rule already matches every new form.

## Architecture model

`broker.daemon -> github` gains GraphQL in its technology, and its title names reading job logs. No element is added.

## Candidate ADRs

- **Upstream commands act only on the route's own items.** It constrains later upstream forms. It may not clear the bar, because no real alternative lost.
- **Credentialed reads of another owner's repository stay under `gh-agent upstream`.** It keeps one approval rule for every credentialed use outside the route's grants. A real alternative lost: a separate, unapproved read command.
