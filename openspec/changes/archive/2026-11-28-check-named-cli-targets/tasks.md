# Tasks

## 1. Check named targets in the routed wrappers

- [x] 1.1 Add `TestCLITargetsReadEveryNamedRepository`, a table over target selection for each repository argument, option, URL, and API form in the proposal for `gh` and `bkt`. Add `TestProviderCLINamedTargetSelectsTheCredential`, which runs the wrapper with the stub broker and the recording CLI and asserts the requested repositories, the exit code and message, that a refusal never starts the CLI, and that a run receives the named repository's token. Confirm that `gh repo fork OTHER-OWNER/REPO --clone=false --default-branch-only` starts the CLI with the checkout's token on the unchanged wrapper.
- [x] 1.2 Read named repositories with per-command tables for gh 2.106 and bkt 0.41, request a credential for each, and start the CLI only when all replies agree. Verify with `go test -race -run 'TestProviderCLI' .`.
- [x] 1.3 Document the named target forms, the refusals, the new `the named repositories need different credentials` message, and the `gh api` rule in `docs/reference.md`, `docs/usage.md`, `docs/troubleshooting.md`, and `docs/design.md`. Verify that each refusal in the spec has a troubleshooting row.

## 2. Check named targets in github-app run

- [x] 2.1 Add `TestGitHubAppRunChecksNamedTargets` with a stub daemon that grants one repository. Confirm it fails on the unchanged command for `gh repo fork OTHER-OWNER/REPO`, then make `github-app run -- gh` send the first named repository and check the rest against the reply's repositories. Verify with `go test -race -run 'TestGitHubApp' .`.

## 3. Verify

- [x] 3.1 Run `go test -race ./...`, `go vet ./...`, `bun run test`, `bun run build`, `bun run openchamber-guest-check .`, and `openspec validate check-named-cli-targets --strict`.
- [x] 3.2 **Live:** After a signed install and a plugin reload, in a fresh routed agent shell, run `gh repo fork OTHER-OWNER/REPO --clone=false` for an ungranted repository and `gh repo view YOUR_LOGIN/REPO --json name` for a granted one. The first exits `77` with the broker's refusal rather than a GitHub error; the second prints the repository name.
