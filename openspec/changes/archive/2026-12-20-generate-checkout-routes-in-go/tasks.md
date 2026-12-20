# Tasks

## 1. Establish the regression

- [x] 1.1 Run `bun install --frozen-lockfile`. Exercise the packaged hook with a fixture home, supported Git, granted checkout and empty state except for fixture configuration. Run under Bun with a recording, failing `node` first on PATH, standalone Node, and an installed Electron Helper in Node mode. Confirm the baseline fails before `pwd` under Bun and Electron and that the control produces a routed include. Report unavailable hosts separately.

## 2. Build routes offline in Go

- [x] 2.1 Reuse the broker's grant and normalization functions inside the Go builder. Exercise the existing route fixtures against effective Git settings for fetch and push, rewrites, mixed signers, App precedence, public reads, gist and unsupported Git. Verify refusals and lock behavior with recording stubs and check that embedded credentials never reach files or diagnostics.
- [x] 2.2 Implement the internal build command and private staged publication. Verify common-directory checks, linked worktrees, exclusion during a build, invalid configuration with and without saved state, and refresh after a config source or Git executable changes.
- [x] 2.3 Implement `agent-credentials-broker checkout-route show|exclude|include CHECKOUT`. Verify output and exit codes against fixtures, read-only inspection, and reversible exclusion across linked worktrees. Update refusal guidance, reference, usage, setup and troubleshooting examples and run the documented commands against the fixture.

## 3. Switch the plugin and package

- [x] 3.1 Call the installed broker directly from the hook. Repeat 1.1 and require the routed Git include and guard, successful `pwd`, and no second JavaScript runtime. Verify a cache hit starts no builder and a missing broker stops execution with the fixed error.
- [x] 3.2 Adapt the Bun replacement test to replace the broker at the same path while the hook stays loaded. Verify the next shell takes the replacement's App identity and signing behavior. Prove the test detects stale reuse before retiring the script replacement fixture.
- [x] 3.3 Migrate build smoke checks, install checks, route tooling and tests. Remove script bundling, the generator, the `shell-grants` and `normalize-shell-remotes` entry points and unused exports. Check the packaged file list and active callers for obsolete commands. Update the pending `route-server-git` plan to target the Go builder without implementing server routing.
- [x] 3.4 Update `docs/design.md` and the plugin-to-commands relationship in `docs/architecture/broker.c4`. Verify the integration view and run the LikeC4 validation and format checks in `AGENTS.md`.

## 4. Verify the assembled package

- [x] 4.1 Run the default and studio Go builds, vet and race suites, `bun run test`, `bun run build`, and `bun run openchamber-guest-check .`. Verify the staged package in an isolated home with no running daemon, including a first shell, a cache hit, and a remote edit that removes the grant.
