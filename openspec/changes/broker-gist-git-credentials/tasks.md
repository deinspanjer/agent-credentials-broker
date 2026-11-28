# Tasks

## 1. Git credential routing

- [x] 1.1 Reproduce a gist push from an unrouted clone with the exact `!gh auth git-credential` helper through a fixture socket and HTTPS server. Run the regression on the baseline and confirm that the wrapper refuses it.
- [x] 1.2 Implement the single-identity gist grant and exact wrapper delegation. Verify selection, no grant, duplicate grants, ungranted `github.com` paths, lock, and a stopped socket with fixtures. Update the configuration and helper reference.
- [x] 1.3 Apply proactive authentication to the gist host in shells routed to the opted-in identity. Verify that a fixture push from a temporary clone sends only the broker token even with a matching netrc entry. Update the usage and design docs.

## 2. Verification

- [x] 2.1 Run `go test -race ./...`, `go vet ./...`, `bun install --frozen-lockfile` if dependencies are missing, `bun run test`, `bun run build`, `bun run openchamber-guest-check .`, and strict OpenSpec validation.
