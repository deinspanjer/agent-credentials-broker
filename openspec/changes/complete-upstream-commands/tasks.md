# Tasks

## 1. Upstream forms

- [x] 1.1 Replace the upstream parser with one table of forms: `pr create --draft`, `edit` with `--title` and `--body`, `close`, `reopen`, `pr draft`, `pr ready`, `pr reply --comment-id`, `comment edit`, `comment delete`, and `run log`. Verify with a parser test that accepts each documented form and refuses `--draft` on an issue, an edit without a field, a blank title, a close with `--comment`, a reply without `--comment-id`, and a body from a file, and show that test failing on the baseline.
- [x] 1.2 Send PATCH, DELETE, and the GraphQL draft mutations from the upstream client, with the expected status per method and no redirect. Verify with fixture tests that `pr draft` and `pr ready` send one mutation with the pull request's node ID, that a pull request already in the asked state, another author's, or a closed one gets no write, and that a GraphQL error list, an unchanged state, or another author gives exit 69 after one write without provider text.
- [x] 1.3 Confirm each named field after an edit, close, or reopen, the draft flag after `pr create --draft`, and the `discussion_r` URL after a reply. Verify with fixture tests that a PATCH carries only the named fields and that a different title or state in the response gives exit 69.
- [x] 1.4 Check a comment's ID, repository, and author before `comment edit` or `comment delete`, and require HTTP 204 for a delete. Verify with fixture tests for another author, another repository, another comment ID, and a delete answered with HTTP 200.
- [x] 1.5 Read `run log` with the route's `credential` after an anonymous public check, follow GitHub's one redirect without a credential, print the last 1 MiB from a whole line, and note a cut on standard error. Verify with fixture tests that the classic token is never used, that the download request has no `Authorization` header, that a granted repository is refused before any request, and that a private repository sends no token.

## 2. Public reads

- [x] 2.1 Add `gh-agent public pr reviews NUMBER` with two anonymous requests, newest review comments printed oldest first, and truncation only on a `Link` next page; add `id` to each check run of `pr checks`. Verify with a fixture test of the two requests, the order, and both truncation cases, and with the checks golden output.

## 3. Documentation and model

- [x] 3.1 Update `docs/reference.md` (`gh-agent upstream` forms, checks, confirmations, and exits; `gh-agent public` forms and output), `docs/usage.md` (examples), `docs/setup.md` (the permission rule covers every form), and `docs/design.md` (what each GitHub token does, the job log read, and the write rules). Verify with `node tools/check-doc-links.mjs`.
- [x] 3.2 In `docs/architecture/broker.c4`, add GraphQL and job logs to `broker.daemon -> github`. Verify with `npx --yes likec4@1.61.1 validate docs/architecture --max-warnings 0` and `npx --yes likec4@1.61.1 format docs/architecture --check`.

## 4. Checks

- [x] 4.1 Run `go test -race ./...`, `go vet ./...`, `bun run test`, `bun run build`, `bun run openchamber-guest-check .`, and `openspec validate complete-upstream-commands --strict`. Verify that each passes.
- [ ] 4.2 With the owner's agreement, on an installed build: convert an open upstream pull request that the route's login authored to a draft with `gh-agent upstream pr draft NUMBER --repo OWNER/REPO`, and check with `gh-agent public pr view NUMBER --repo OWNER/REPO` that `draft` is `true`.

## Workflow follow-up

- Archive `unify-github-routes` before this change, since this change's deltas start from its text.
