# Tasks

## 1. Edit upstream bodies

- [x] 1.1 Add `TestUpstreamEditReplacesBody` for issues and pull requests. Run it with stub GitHub responses and confirm it fails on the existing route.
- [x] 1.2 Implement the inline edit forms and confirmation checks. Run the edit tests against stubs for success, wrong author or item type, route denial, and unconfirmed writes.
- [x] 1.3 Document the edit forms, ownership limit, and failure handling in the reference, usage, design, and troubleshooting guides. Confirm the permission rule in the setup guide covers both edit forms.

## 2. Verify

- [x] 2.1 Run `bun install --frozen-lockfile`, `go test -race ./...`, `go vet ./...`, `bun run test`, `bun run build`, `bun run openchamber-guest-check .`, and `openspec validate edit-own-upstream-bodies --strict`.
- [ ] 2.2 **Live, lead only:** In a consenting public test repository of another owner allowed by `githubUpstream.repositories`, use a disposable issue and pull request authored by the configured login. From a shell with the updated broker and an unlocked upstream lease, approve once each: `gh-agent upstream issue edit ISSUE_NUMBER --repo OTHER_OWNER/REPO --body 'Broker issue edit check'` and `gh-agent upstream pr edit PR_NUMBER --repo OTHER_OWNER/REPO --body 'Broker PR edit check'`. Both must exit `0` and print their matching GitHub URLs. Run `gh-agent public issue view ISSUE_NUMBER --repo OTHER_OWNER/REPO` and `gh-agent public pr view PR_NUMBER --repo OTHER_OWNER/REPO` and confirm each `body` exactly matches the corresponding inline text and each `author` matches the configured login.
