# Tasks

Run `bun install --frozen-lockfile` once before the first test. Each task ends with `go test -race ./...`, `go vet ./...`, and `bun run test` passing. Tests use fixtures and stub providers. Group 7 is a live check.

## 1. One route shape in configuration

- [x] 1.1 Remove `githubIdentity`, `githubUpstream`, `gitSigningCredential`, `gitSigningKey`, and `githubIdentities.NAME.owner` from configuration decoding, so each is an unknown setting. Add `upstreamCredential`, `upstreamRepositories`, and `gistGitCredential` to the route, with the rules in the `github-identities` delta. Verify with fixtures that each removed key fails `config-check` with the unknown-setting diagnostic, that `LOGIN/*` and `EXAMPLE-ORG/REPO` in one route pass, and that `*/*`, `OWNER/api-*`, `upstreamRepositories` or `gistGitCredential` without `upstreamCredential`, a `gistGitCredential` that is not a boolean, and an `upstreamRepositories` entry that the route's `gitCredentialRepositories` grant each fail.
- [x] 1.2 Rewrite the overlap and App rules over `githubIdentities` only. Verify with the existing overlap fixtures, rewritten to the new shape, that two routes granting one repository fail and that an App repository under a route's `OWNER/*` passes.
- [x] 1.3 Replace the credential role matrix with the one in design.md. Verify with `credential_roles_test.go` rewritten to the new roles: two routes with one `login` may share a `credential`, two logins may not, two routes may not share an `upstreamCredential`, and routes naming the same signing pair share it.
- [x] 1.4 Rewrite `config.example.json` and every fixture under `testdata/` to the new shape. Verify that `config-check` accepts each.

## 2. Route selection

- [x] 2.1 Make the credential helper, routed `gh`, and `remote-head` select from `githubIdentities` only. Verify with the existing helper and `gh` fixtures, rewritten to the new shape, that each selects the route that grants the repository and refuses an ungranted one with no other credential tried.
- [x] 2.2 Make `identity [NAME]` select the only route when one exists, exit 64 when `NAME` is missing and several exist, and exit 77 for an unknown name. Verify with fixtures for one route, two routes without a name, and an unknown name.
- [x] 2.3 Make the `gh` refusal for an ungranted repository always name `gh-agent upstream`, `gh-agent public`, and `gh-agent public pr checks`. Verify with the existing refusal fixtures.

## 3. Upstream writes per route

- [x] 3.1 Add `--route NAME` to every `gh-agent upstream` form, with the name rule of the `github-identities` delta. Select the route's `upstreamCredential`, check its actor against the route's `login`, check an edit's author and `--head` against that `login`, and refuse a target that the route's `gitCredentialRepositories` grant with exit 77 before any provider call. Verify with stub GitHub fixtures for one route without `--route`, two routes without it (exit 64, no request), a route without `upstreamCredential` (exit 77), a target the route grants (exit 77, no request), and an edit whose author is another route's login (exit 69, no write).
- [x] 3.2 Run the equal-value check at unlock per route: a route's `upstreamCredential` value against the same route's `credential` value. Verify with a stub store that equal values fail the unlock and leave every isle unchanged, and that two routes whose classic tokens differ from their own daily tokens unlock.
- [x] 3.3 Make the gist helper release only the `upstreamCredential` of the route with `gistGitCredential` `true`, with that route's `login` as user name, after the classic format, `login`, and scope checks. Remove the daily-token gist release. Verify with stub GitHub fixtures that a matching classic token is released, that a mismatched login and a missing `gist` scope each refuse without a token, that a refusal never releases the route's daily token, and that no configuration releases a daily token for `gist.github.com`.

## 4. Signers per route

- [x] 4.1 Remove the personal signer and its default key path. Resolve each route's signer from its own pair, and share a signer between routes that name the same pair. Verify with `signing_test.go` rewritten to the new shape: a route with a pair signs with it, a route without one leaves signing to the checkout, a credential with two keys fails, and two routes with one pair share one agent.
- [x] 4.2 Make `signing-status` print one `{ signingKey, signingState }` per configured signer, and make `signing-agent` require `PUBLIC_KEY`. Verify with fixtures for two signers and for `signing-agent` without an argument (exit 64).

## 5. Checkout routing

- [x] 5.1 In `tools/checkout-route.mjs`, build GitHub grants from `githubIdentities` only, accept `OWNER/*` for every route, and drop the `owner` check. Set the gist host's `proactiveAuth` only in shells routed to the route with `gistGitCredential`. Verify with `test/checkout-route.test.js` rewritten to the new shape, including a route that grants `LOGIN/*`, and with `node tools/check-shell-routes.mjs` against a fixture checkout.
- [x] 5.2 Update `tools/check-provider-git.mjs` and `tools/check-install.mjs` fixtures to the new shape. Verify that `node tools/check-install.mjs PREFIX` passes on a scratch install.

## 6. Documentation

- [x] 6.1 In `docs/reference.md`, replace the `githubIdentity`, `githubIdentities`, `githubUpstream`, `gitSigningCredential`, and `gitSigningKey` sections with one `githubIdentities` section, and update `identity`, `signing-status`, `signing-agent`, `gh-agent upstream`, `credential`, credential roles, and checkout routes. In "GitHub terms", drop "in a list that accepts wildcards" from the grant line, since every GitHub list then accepts `OWNER/*`. Verify with `node tools/check-doc-links.mjs`.
- [x] 6.2 In `docs/design.md`, rewrite "Route by operation, never by retry" for per-route classic tokens, the classic-only gist grant, and the new role matrix, and record the approved narrowings from proposal.md with their date. Replace the gist paragraphs (today lines 107 to 109: identity grants "for compatibility" and the 2026-11-27 refusal) with the measured result in design.md. In `docs/usage.md`, rewrite "Push files to a gist" for a route's `upstreamCredential` with `gistGitCredential` `true`, keep the daily token's Gists permission for REST through `gh`, and say that Enterprise Managed User accounts have no gists. Update `docs/reference.md`, `docs/setup.md`, and `docs/troubleshooting.md` for the new keys and diagnostics. Verify with `node tools/check-doc-links.mjs` and a search for `githubIdentity`, `githubUpstream`, and `gitSigning` that finds no stale use.

## 7. Live check

- [ ] 7.1 With the owner's agreement, and batched with the next daemon restart: rewrite the owner's `config.json` to the new shape, unlock, and check `identity`, a routed `git fetch`, one `gh-agent upstream` comment on a test issue the owner chooses, and a signed commit in a routed checkout.
