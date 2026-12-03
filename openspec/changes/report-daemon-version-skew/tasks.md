# Tasks

## 1. Socket compatibility

- [x] 1.1 Reproduce the legacy response over a fixture socket for Git helpers, provider wrappers, GitHub App commands, daemon commands, the configuration app, and Work Status. Verify the restart message replaces each old diagnostic with no credential response or replay.
- [x] 1.2 Distinguish unsupported operations from invalid requests and domain refusals. Verify the new daemon's HTTP responses and keep the old-client contract for supported operations.
- [x] 1.3 Explain the restart and unlock steps in `docs/troubleshooting.md`. Verify links with `node tools/check-doc-links.mjs`.
- [x] 1.4 Reject successful credential replies that lack confirmation of the required policy. Verify this on the fixture socket for the Git helpers, provider wrappers, GitHub App commands, and signing client.
- [x] 1.5 Verify that older clients still report oversized commands and Work Status still displays legacy configuration refusals.

## 2. Integration

- [x] 2.1 Run the Go build, vet, and race test suites with and without `studio`, the extension tests and package checks, and strict OpenSpec validation.
