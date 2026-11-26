# Tasks

Work against a stub GitHub transport. No test contacts GitHub.

## 1. Comment commands

- [x] 1.1 Extend the parser in `github_create.go` to accept `issue comment NUMBER --repo OWNER/REPO --body TEXT` and `pr comment NUMBER --repo OWNER/REPO --body TEXT` for `own` and `upstream`, beside the create forms, with the same owner rule per route. Verify in `github_create_test.go` on plain arguments: both forms parse; a missing or non-numeric number, an empty body, an extra flag, and `--body-file` are rejected; `upstream` rejects the configured login's own repository and `own` rejects another owner's.
- [x] 1.2 Post a comment with the existing request helper: the actor check, and for `upstream` the scope and public-repository checks, then one POST to the issue's comments, confirming repository, number, and author from the response before printing the URL. Verify with the stub transport: an upstream comment sends exactly one POST and prints the URL; a private repository, a wider token scope, and a response with another author each send no further request and print no URL; a pull-request comment prints a `/pull/N#issuecomment-ID` URL.
- [x] 1.3 Route the new forms through the broker's `gh-own` and `gh-upstream` handling with the same credential selection and the same locked and not-enabled replies as a create. Update the usage text in `main.go`. Verify in `routing_test.go` or `github_create_test.go`: an upstream comment uses only the upstream credential, an own comment only the daily credential, a locked isle replies 75, and a denied comment is not retried with the other credential.

## 2. Documentation and suite

- [x] 2.1 Add the comment forms to the `gh-agent` grammar and the route table in `docs/reference.md`, and a "Comment on an issue or a pull request" task to `docs/usage.md` beside the create tasks, including the approval steps for `upstream`. Verify: the link check passes and each new message in the Go source appears in the docs.
- [x] 2.2 Run `go build ./...`, `go test -race ./...`, `go vet ./...`, `bun run test`, and `openspec validate --all --strict`. Verify: each exits 0.

## 3. Live check

- [x] 3.1 After the next daemon restart with this build, and with approval of the exact command in the host's permission prompt, post a comment on an issue in a public `OWNER/REPO` of another owner with `gh-agent upstream issue comment`. Verify: the command prints the comment URL and GitHub shows the comment by the configured login.
