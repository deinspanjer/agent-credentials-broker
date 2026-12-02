# Proposal

## Why

`gh-agent upstream` was built from a minimal list: create, comment, and replace a body. An agent that contributes to another owner's public repository from a fork routinely needs more than that. It opens a pull request as a draft, marks it ready or returns it to draft, fixes a title, closes its own issue or pull request, corrects or removes its own comment, and answers review comments. Today each of these needs a person in the GitHub web interface. On the read side, `gh-agent public` shows conversation comments but not review comments, the main feedback on a pull request.

## What Changes

- **Draft pull requests.** `pr create` accepts `--draft`. New forms `pr draft NUMBER` and `pr ready NUMBER` convert an open pull request that the route's login authored.
- **Title edits.** `issue edit` and `pr edit` accept `--title`, `--body`, or both. Each field that the command names is replaced, and the others stay.
- **Close and reopen.** New forms `issue close`, `issue reopen`, `pr close`, and `pr reopen` change the state of an item that the route's login authored.
- **Own comments.** New forms `comment edit ID` and `comment delete ID` replace or delete a conversation comment that the route's login wrote.
- **Review replies.** A new form `pr reply NUMBER --comment-id ID` answers a review comment thread on a pull request.
- **Review reads.** A new anonymous form `gh-agent public pr reviews NUMBER` prints a pull request's reviews and review comments. `pr checks` adds each check run's `id`.
- **Job logs.** A new form `gh-agent upstream run log JOB_ID` prints the end of an Actions job's log. GitHub refuses anonymous log downloads even for public repositories, so the daemon reads the log with the route's daily token, under the same approval as the writes. The token never leaves the daemon.
- Every new upstream form keeps the existing model. It takes an explicit `--repo`, takes all text inline, uses only the route's classic token, checks the actor, the scopes, the public repository, and the route's grants, sends one write without redirect or retry, and confirms the result. The host's `gh-agent upstream *` permission rule covers every form.

Not in this change, each for the reason given:

- **Request reviewers.** GitHub lets an author request reviews only from people with write access. A contributor reaches maintainers through an `@` mention in a comment, which already exists.
- **Labels, milestones, and assignees.** GitHub requires triage or write access, which a contributor from a fork does not have.
- **Reactions.** They carry no information that a maintainer acts on, and an agent's reactions would be noise.
- **Resolving review threads.** Whether the author or the reviewer resolves a thread is a project's etiquette. A reply states that the feedback was addressed.
- **Submitting reviews on others' pull requests.** An approval or a change request carries a maintainer's weight. It is not a contributor's routine work.
- **Editing or deleting review comments.** A reply corrects a thread, and conversation comments cover the common correction.
- **Changing a pull request's base or updating its branch.** The head branch lives in the contributor's fork, where routed Git and `gh` already work.
- **Pull request files and commits.** `pr diff` shows the change, and the commits are on the contributor's own branch.

## Rules this change touches

- **The daily token reads job logs outside the route's grants.** `docs/design.md` gives a route's daily token only the route's own grants. This change adds one read that the daemon performs itself: an Actions job log in a public repository that the route does not grant, behind the host approval of `gh-agent upstream`. The token never leaves the daemon. A fine-grained token is read-only in repositories where its user is not a member, so the classic token, which can write, stays limited to writes. The owner approved this on 2026-12-01.

## Capabilities

### New Capabilities

- `github-upstream-pull-requests`: draft creation, draft and ready conversion, and review replies on upstream pull requests.
- `github-upstream-job-logs`: reading an Actions job log in another owner's public repository with the route's daily token, inside the daemon.

### Modified Capabilities

- `github-upstream-edits`: edits accept a title; close and reopen; edit and delete of the route's own conversation comments.
- `github-comments`: the scope policy covers every upstream form.
- `github-public-reads`: a `pr reviews` form, and an `id` on each check run.

## Depends on

`unify-github-routes`. This change's deltas start from that change's text of `github-upstream-edits` and `github-comments`, so that change is archived first.

## Impact

- **Daemon:** the upstream parser accepts the new forms. The upstream client sends PATCH, DELETE, and one GraphQL mutation for draft state, in addition to POST, and reads a job log through the download address that GitHub returns.
- **Credentials:** each new upstream write uses only the selected route's `upstreamCredential`, with the existing scope policy. `run log` uses only the route's `credential`, inside the daemon, and the log download address that GitHub returns gets no credential. A denial stops the command; no other token is tried. `gh-agent public pr reviews` uses no credential.
- **Who can trigger it:** unchanged. Any process that runs as the owner can ask the socket, and the host's permission prompt gates every `gh-agent upstream` command.
- **Failure:** a refusal sends no request. A write that cannot be confirmed tells the caller to check the target before another attempt.
- **Documentation:** `docs/reference.md`, `docs/usage.md`, `docs/setup.md`, and `docs/design.md`, and the GitHub relationship in `docs/architecture/broker.c4`.
