# Agent Credentials Broker

A Go daemon that leases credentials from supported secret stores, packaged as an OpenChamber extension. Read [docs/design.md](docs/design.md) before you change how a credential is loaded, selected, or used.

## Setup and verification

- Use macOS, Go 1.24+ with cgo, Bun, and Node.js. Run `bun install --frozen-lockfile` first: the Go suite runs `service/keeper-recipient.cjs` under Node.
- Go: `go build ./...`, `go vet ./...`, and `go test -race ./...`. Repeat with `go build -tags studio ./...`, `go vet -tags studio ./...`, and `go test -race -tags studio ./...` to include the studio.
- Guide studio: `go run -tags studio ./cmd/guide-studio` from the root of the clone.
- Service, panel bridge, checkout routing, and the Keeper helper: `bun run test`. The helper's test needs `python3` 3.10+ with a C compiler. Its first run installs each Keeper Commander version in the helper's `SUPPORTED_VERSIONS` from PyPI into `.keeper-test-env/`; `node tools/keeper-test-env.mjs` does that ahead of time.
- Extension package: `bun run build`, then `bun run openchamber-guest-check .`.
- Configuration app: `go build ./cmd/config-app` builds it unsigned, but that build uses the owner's real state directory and daemon. To run it, use `node tools/dev-config-app.mjs`, which runs development builds against an isolated state directory. The app's interface tests in `bun run test` load `app/ui` in Playwright's WebKit; install that browser once with `bunx playwright-core install webkit`.
- Tests use the fixtures in `testdata/`, stub providers, and a temporary socket. A test never opens Keeper or 1Password and never contacts GitHub or Bitbucket.
- Record capture-scrub absence assertions in `testdata/captureprobes/absent.golden` (use `AssertFixtureAbsent` outside the corpus); weakening one requires an owner-visible reason there in the same commit.
- Prove denial, lock, and no-fallback behavior with a stub that records which credential it received. Do not probe the live Mac or a live provider to show that something is refused.
- `status/index.html` and `status/controls-<hash>.js` are build output. Edit `status/ui.js` and `status/frame.template.html`.

## The running daemon

- The lease lives in the `agent-credentials-broker serve` process. A restart locks the broker, and the owner must unlock again. Develop against fixtures. Batch daemon restarts and the `config.json` changes that need a renewal, and tell the owner before one.
- `config.json` decoding rejects unknown keys. To add a key, stop the older daemon first, then edit the file.
- A live check uses the owner's real credentials. Run one only for an operation that the owner asked for or agreed to, and report what the provider confirmed.

## Invariants

- **One credential per operation.** Configuration selects it before the call. After a denial or a failure, stop. Never retry with another token, another Git helper, or desktop credentials.
- **Exact locators.** A store resolves each locator as defined by its type. For example, a Keeper label matches as written. A missing, duplicate, empty, or multi-value field fails the unlock and leaves the active lease.
- **Fixed error text.** Errors are constant strings. A diagnostic's text is constant; its location may hold config keys and never a value. Never forward an SDK or provider payload, and never print a process environment. Give each child process a constructed, minimal environment.
- **Configuration owns identity.** Accounts, repositories, and Keeper labels come from `config.json`. Every provider is optional.
- **A write happens once.** One request, no redirect, no retry. Confirm the result, or say to check the target before another attempt.
- **No secret at rest.** Credentials stay in daemon memory. Nothing writes one to a file, a log, a reply to the panel, or a command argument. The one exception is the configuration app, which may hold a secret in its own memory while setup needs it: the token and isle password until the save ends, and a 1Password service account token until the first unlock that reuses it ends. It clears them then and writes none to a file, a log, or a reply.

## Planning a change

- Plan a behavior change as an OpenSpec change.
- An owner demo or manual check holds only what automated tests cannot prove: a live provider's sign-in and accounts, real password-manager, clipboard, or OS behavior in a visible window, and judgments of look and feel. Each step says why it needs the owner. Agents run every other check, such as the tests, `git status`, and the isolation tests.
- Before an owner look-and-feel demo, render every new or changed screen state at its real size. Review the images against the [visual review checklist](docs/ui-review.md), fix any findings, and attach the final images to the PR. The owner judges taste.
- A change that weakens an invariant above, a decision in [docs/design.md](docs/design.md), or an accepted ADR in `docs/architecture` says so and asks the owner.

## Decision records

- `docs/architecture` holds the ADRs beside the LikeC4 model, managed with adr-tools; the ADR template is `docs/architecture/templates/template.md`. Create a record with `VISUAL=true adr new TITLE`, which skips the editor and prints the new file's path, then fill in that file. Replace an accepted decision with `VISUAL=true adr new -s NUMBER TITLE`: adr-tools marks the old record superseded, and its text stays as written.
- A decision earns an ADR only when all four hold: reversing it is expensive, a real alternative lost, it constrains changes not yet written, and no accepted ADR records it. Naming, layout, refactors, bug fixes, and version bumps never qualify. Most changes add none.
- Write an ADR when its OpenSpec change is archived. Take it from the change's `design.md` and judge it by what was built. Write it like a change artifact, for a stranger: the decision, each alternative and why it lost, in general terms.
- When an ADR changes what [docs/design.md](docs/design.md) explains, update that section in the same commit and link the ADR.

## Architecture model

- The LikeC4 model in [docs/architecture](docs/architecture/) shows the current structure. Update it in the same change that adds or removes a system, container, component, or relationship. Keep rationale in `docs/design.md` and the ADRs.
- Check model edits with `npx --yes likec4@1.61.1 validate docs/architecture --max-warnings 0` and `npx --yes likec4@1.61.1 format docs/architecture --check`. Preview with `BROWSER=none npx --yes likec4@1.61.1 start docs/architecture`; without `BROWSER=none` it opens the default browser.
