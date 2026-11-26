# Tasks

Work against fixtures and stub providers.

## 1. Checkout routing

- [x] 1.1 In `test/checkout-route.test.js`, give the second fixture checkout a remote that another owner holds, and move the first fixture checkout outside the allowed source directory. Verify: against the current code, it fails only because of the path check.
- [x] 1.2 Remove the checkout path restrictions in `configure`. Escape literal glob characters in the shell plugin's Git conditions so a granted checkout can live at any path. Name `githubIdentity.gitCredentialRepositories` in the grant error. Verify: the test from 1.1 passes with a separate Git directory containing glob characters, including the refusal for the other owner's remote.
- [x] 1.3 Delete `tools/route-snapshot.py`. In `docs/reference.md`, remove its section and the sentence that limits checkouts to one source directory under `tools/checkout-route.mjs`. In `docs/setup.md`, remove the same sentence under "Route a checkout". Verify: `grep -rn "route-snapshot" README.md AGENTS.md docs tools` prints nothing, and the link check over `README.md`, `AGENTS.md`, and `docs/` passes.

## 2. External programs

- [x] 2.1 Add `Tools` to `config` and one resolver function, as `design.md` describes. Test the resolver on plain data in one Go test with a temporary directory in place of the two standard locations: a configured path wins, the first existing standard location is used, a relative configured path is rejected, and a missing program returns the fixed error that names its key. Verify: the test passes and fails if the resolver falls back to the `PATH`.
- [x] 2.2 Resolve `gh` and `keeper` at unlock and hold the results in the lease. Pass the `gh` path to `runGHOwn`, and the `keeper` path to the helper in its input. Make `service/keeper-recipient.cjs` use that path and reject one that is not absolute. Verify: `go test -race ./...` and `bun run test` pass, and `TestGHOwnUsesOnlyGrantedDailyRoute` still shows exit code 77 for an unlisted repository.
- [x] 2.3 Document `tools` in `docs/reference.md`. In `docs/setup.md`, change the prerequisites to name both Homebrew locations and the key. Add the two "not found" messages to the failure table in `docs/usage.md`. Verify: each new message in the Go source appears in `docs/usage.md`.

## 3. Signing key

- [x] 3.1 Add `GitSigningKey` to `config` with the default and the `~/` expansion. Hold the resolved path in the lease and pass it to the signer per call. Verify: extend `TestSigningSocketEndsWithLease` so that the signer receives the configured path, and `go test -race ./...` passes.
- [x] 3.2 Make `tools/checkout-route.mjs` write `user.signingKey` from `gitSigningKey` in `config.json`. Verify: `test/checkout-route.test.js` asserts the `.pub` path for a configured key in its existing route assertions.
- [x] 3.3 Document `gitSigningKey` in `docs/reference.md`, including that a change needs `enable` again for each routed checkout. Update the prerequisite in `docs/setup.md`. Verify: the link check passes.

## 4. Keeper regions

- [x] 4.1 Accept the six hosts in the Go link check and in `service/keeper-recipient.cjs`, and pass the link's host to `initializeStorage`. If `status/ui.js` and `status/seal.js` still check the link, relax them to the form with any host. Verify with one Go table test: each of the six hosts is accepted, `keepersecurity.com.example.org` and `examplekeepersecurity.com` are rejected before the loader is called, and the host list in the helper's source equals the Go list.
- [x] 4.2 Update the share-link form in the Work Status section of `docs/reference.md`. Verify: the six hosts in the document equal the Go list.

## 5. 1Password route settings

- [x] 5.1 Make the 1Password `load` return the configured `githubIdentity.login` and fail without one. Store the login in the broker beside `token`. Reduce `fieldIn` to the form check and delete `personalVault`. Verify: extend the fixture in `broker_test.go` so that the identity check receives the login from configuration, and `grep -n "personalVault" *.go` prints nothing.
- [x] 5.2 Update the `account`, `bootstrap`, `own` section of `docs/reference.md` and "The earlier 1Password route" in `docs/design.md`. Remove the resolved entries from "Known limits" in `docs/design.md` and the matching sentence in the Status section of `README.md`. Verify: every entry that remains under "Known limits" is still true in the source.

## 6. Live check

- [x] 6.1 Restart the daemon to load the new build; the restart ends the active lease. Verify: Work Status shows **Locked**.
- [x] 6.2 After an unlock, check against GitHub that `bin/gh-agent own api user --jq .login` returns the configured login, and that `node tools/check-shell-routes.mjs` confirms the personal route and the normal-mode fallback for one routed checkout.
