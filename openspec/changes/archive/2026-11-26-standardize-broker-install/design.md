# Design

## Context

The daemon and command links live beside a generated Work Status page today. Before this change, the extension ran from the checkout. macOS may kill a process if its mapped signed executable is overwritten.

## Goals / Non-Goals

Install a runnable extension from the checkout without shipping build outputs to Git. Keep the checkout build for local development, not for deployment. Do not migrate state or ship a separate native installer in this change.

## Decisions

- `bun run install-extension` installs locked build dependencies, starts a fresh build process, then stages an allowlisted package payload under the requested prefix. A fresh Bun process sees dependencies newly installed in a clone. Publish to `versions/VERSION-BUILD`, then atomically rename a relative `current` symlink into place. Every successful install gets a new directory, including a rebuild of the same version. Failed builds never switch the link.
- Prune explicitly after activation, retaining current and one earlier build. OpenChamber and the daemon can keep using separate older directories after installation. The installer cannot infer both lifetimes from the link, so it never prunes while publishing. A user prunes only once no old services, daemons, or shells use the packages.
- Place JavaScript's native path lookup in one module. The service starts its own package's physical binary; routed shells from the active install use the stable command path, including paths stored in reusable route files. Keep the standalone scratch build layout as `DIR` with `DIR/status/`. Bun's native compiler stages executable copies named `.*.bun-build`. Keep its output and temporary directories distinct and disposable. Publish only the final executable.
- Keep the source `node tools/checkout-route.mjs` command working for a development build. A user runs the packaged command through `current`; it finds its own sibling binary and does not need the checkout.
- Keep the shell hook's warm budget at 2 ms p95 with no subprocess. A cache miss launches one fresh Node generator so a loaded plugin cannot reuse a stale build. The generator rechecks the Git common directory, reads Git remote config and Go grants in parallel, then checks the effective fetch and push URLs before publishing. Keep these checks rather than optimizing away the process or verification to meet a timing budget.
- OpenChamber stores the resolved path of a folder install. The SDK documents this in `node_modules/@openchamber/sdk/DOCUMENTATION.md`. Host `guests/install.ts` and `guests/catalog.ts` resolve and persist that path, and `guests/opencode-plugin.ts` resolves the delivered plugin directory. After each update install, add the same `PREFIX/current` path in **Settings → Extensions → Add** and choose **Reinstall**. Switching the link or reloading cannot retarget the saved path.
- Restart the broker daemon for each update. Reinstalling replaces the service, not its detached daemon. Disable the old extension and stop the old daemon before activation so the old service cannot relaunch it. Open Work Status to start the new daemon, unlock, and start a new shell. Managed-file OpenCode watches config and plugin paths (`packages/core/src/config/plugin/source.ts` in OpenCode) and needs no restart. Restart OpenCode only if Settings shows restart-only plugin delivery.
- A ZIP cannot carry the package: OpenChamber caps archives at 20 MB and unpacked content at 40 MB, and its extractor does not preserve executable bits or symlinks. A Git install clones built files and does not build. Folder installs run in place and have no update button.
- The planned split installs the JavaScript extension from its Git URL and the daemon as a separate native tool. Git installs give the extension an **Update** button when its manifest version increases. Keep the native path lookup in one module for that split. Do not implement the split or commit binaries in this change.

## Shell timing budget

`node tools/measure-shell-hook.mjs --check SCRATCH_BIN` checks the first shell against a 1-second budget. The cold fixture cases must each launch exactly one generator. The cache-hit and bypass cases must launch none. This is a regression check on the fixture, not a response-time guarantee for arbitrary checkouts.

Observed cold shells took about 265–305 ms, and an occasional slow offline Go grants subprocess pushed one to about 470 ms, so the old 300 ms cap sat inside ordinary variation. The 1-second cap gives more than twice the observed outlier while the exact subprocess count still catches repeated generation. The warm budget is unchanged.

## Risks / Trade-offs

- A folder replacement can ask for grants again. Approve the socket and executable, then verify Work Status and start a new shell. Restarting the detached daemon ends the lease.
- Changes to the installation layout and naming invalidate generated routes. There is no runtime compatibility path: cached route results and includes must be removed, exclusions preserved, and old agent shells ended.

## Migration Plan

The broker does not migrate state. After the old daemon stops, an existing state directory and default signing key pair must be moved to the new names by hand, and generated route files cleared.
