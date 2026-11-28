# Tasks

## 1. Gist Git and upstream writes

- [x] 1.1 Run a fixture push with the upstream gist grant through `!gh auth git-credential` on the baseline. Confirm that the baseline cannot activate the new route.
- [x] 1.2 Implement the upstream gist grant, shared actor and scope check, and host-specific shell setting. Use fixtures to verify the selected token and login, refusal without fallback, and upstream write scope gating. Document the configuration, migration, and token disclosure.

## 2. Verification

- [x] 2.1 Run `go test -race ./...`, `go vet ./...`, `bun run test`, `bun run build`, `bun run openchamber-guest-check .`, and strict OpenSpec validation.
- [x] 2.2 Live (owner): After installing, moving `gistGitCredential` from `githubIdentity` to `githubUpstream`, giving the classic upstream token the `gist` scope, and unlocking the daily and upstream isles, start a fresh routed agent shell in a checkout granted to `githubIdentity`. Use a disposable clone of an existing gist you own, make an empty local commit, and run:

  ```sh
  GIT_TERMINAL_PROMPT=0 git -C CLONE -c credential.helper= -c 'credential.helper=!gh auth git-credential' push --dry-run origin HEAD:refs/heads/BRANCH
  ```

  Exit 0 with a proposed branch update and no authentication error confirms the upstream token works for GitHub's push discovery without updating any remote ref. Stop on an authentication error; do not try another credential. Passed on 2026-11-27 against an owned secret gist: exit 0 with `b92601b..82dd145  HEAD -> main`, and the remote main stayed at `b92601b`.
