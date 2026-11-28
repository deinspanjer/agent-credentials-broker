# Tasks

## 1. Sourced guard

- [x] 1.1 Move the inline checks into `plugin/routed-shell.sh`, and install it in `bin/` from `tools/build.mjs`. Verify that `bun run build` produces `bin/routed-shell.sh`.
- [x] 1.2 Replace the inline prefix in `plugin/index.js` with the sourced line and the two variables. Raise the route-build error when the file is missing. In `test/checkout-route.test.js`, verify one added line, the missing-file error, exit 64 with each message, and the startup-function bypass in `zsh`, `dash`, and `ksh`.
- [x] 1.3 Update `docs/reference.md`, `docs/design.md`, and `docs/troubleshooting.md`.

## 2. Verification

- [x] 2.1 Run `bun run test`, `bun run build`, `bun run openchamber-guest-check .`, `node tools/check-doc-links.mjs`, and `openspec validate source-routed-shell-guard --strict`.
- [x] 2.2 Install into a scratch prefix with `bun run install-extension -- --prefix DIR`, then run `node tools/check-install.mjs DIR`.
- [x] 2.3 Live (owner): after reinstalling the extension in OpenChamber, run `gh pr list` in a new agent shell in a routed checkout. Confirm that the shown command starts with the single `. '…/current/bin/routed-shell.sh' || exit 64` line and that `gh` reaches the broker.
