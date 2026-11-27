# Tasks

## 1. Gist Git and upstream writes

- [x] 1.1 Run a fixture push with the upstream gist grant through `!gh auth git-credential` on the baseline. Confirm that the baseline cannot activate the new route.
- [x] 1.2 Implement the upstream gist grant, shared actor and scope check, and host-specific shell setting. Use fixtures to verify the selected token and login, refusal without fallback, and upstream write scope gating. Document the configuration, migration, and token disclosure.

## 2. Verification

- [x] 2.1 Run `go test -race ./...`, `go vet ./...`, `bun run test`, `bun run build`, `bun run openchamber-guest-check .`, and strict OpenSpec validation.
