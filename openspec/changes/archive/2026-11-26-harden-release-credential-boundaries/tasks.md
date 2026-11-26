# Tasks

## 1. Fix and prove the five boundaries

- [x] 1.1 Isolate routed HTTP authorization without changing unrelated URLs. Prove fetch and push with a local HTTPS stub and prove an invalid configuration cannot restore a route from an earlier build.
- [x] 1.2 Reject every incompatible credential-role pair before unlock. Prove the matrix, shared work signer, and `config-check` and Work Status output with fixture configuration.
- [x] 1.3 Check the socket directory before Work Status dials. Prove rejection for unsafe directory entries, no input-key or unlock traffic, the panel diagnostic, and preserved first-start behavior.
- [x] 1.4 Update an existing Keychain item in place. Prove old-value retention on a rejected write and new-value storage with unchanged access control using the existing stub.
- [x] 1.5 Refuse all `gh auth status` token-display forms in both invocation paths. Prove refusal before token acquisition and show ordinary status reaches a stub CLI.

## 2. Verify the change

- [x] 2.1 Update the README and affected setup, usage, troubleshooting, reference, and design docs. Run `node tools/check-doc-links.mjs`.
- [x] 2.2 Verify each delta requirement and run `go build ./...`, `go test -race ./...`, `go vet ./...`, `bun run test`, a scratch build and install with the guest check, `openspec validate --all --strict`, and the shell-hook timing check.
