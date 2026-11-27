# Tasks

## 1. Git credential routing

- [x] 1.1 Reproduce a gist push from an unrouted clone with the exact `!gh auth git-credential` helper through a fixture socket and HTTPS server. Run the regression on the baseline and confirm that the wrapper refuses it.
- [x] 1.2 Implement the single-identity gist grant and exact wrapper delegation. Verify selection, no grant, duplicate grants, ungranted `github.com` paths, lock, and a stopped socket with fixtures. Update the configuration and helper reference.
- [x] 1.3 Apply proactive authentication to the gist host in shells routed to the opted-in identity. Verify that a fixture push from a temporary clone sends only the broker token even with a matching netrc entry. Update the usage and design docs.

## 2. Verification

- [x] 2.1 Run `go test -race ./...`, `go vet ./...`, `bun install --frozen-lockfile` if dependencies are missing, `bun run test`, `bun run build`, `bun run openchamber-guest-check .`, and strict OpenSpec validation.
- [ ] 2.2 Live (owner): After installing, opting in, and unlocking the selected isle, start a fresh routed agent shell in a checkout granted to that identity. Use a disposable clone of an existing gist you own. Confirm that `git -C CLONE remote get-url --push origin` prints `https://gist.github.com/GIST_ID.git`. Substitute the clone path and its actual branch in the commands below. Exit 0 with a proposed branch update and no authentication error confirms the broker token works for GitHub's push discovery, without updating any remote ref. Stop on an authentication error; do not try another credential.

  ```sh
  git -C CLONE -c commit.gpgSign=false -c user.name=Fixture -c user.email=fixture@example.org commit --allow-empty -m 'Verify gist push access'
  GIT_TERMINAL_PROMPT=0 git -C CLONE -c credential.helper= -c 'credential.helper=!gh auth git-credential' push --dry-run origin HEAD:refs/heads/BRANCH
  ```
