# Tasks

Run `bun install --frozen-lockfile` once before the first test. Each task ends with `go test -race ./...`, `go vet ./...`, and `bun run test` passing. Interface tests drive the embedded interface with stub packages and a stub daemon; none opens a store or contacts a provider. Group 8 is a live check.

Before group 2, the owner registers the app's explicit App ID, with no capability, and creates its Developer ID provisioning profile, whose `keychain-access-groups` lists `TEAM_ID.*`.

## 1. The app shell

- [x] 1.1 Add `cmd/config-app` and the Objective-C layer in `app/webkit`: an AppKit window, one `WKWebView`, the interface from files embedded with `go:embed`, and a `WKScriptMessageHandlerWithReply` that passes each message to Go and returns its reply. Verify with a Go test of the message router against a stub handler, and by building the app unsigned.
- [x] 1.2 Follow the system appearance through `prefers-color-scheme` with the mock's two palettes. Verify with an interface test that switches the emulated scheme.

## 2. Bundle, signing, and install

- [x] 2.1 In `tools/build.mjs`, build and sign `BROKER_BUNDLE_ID.config` with `BROKER_CONFIG_PROVISIONING_PROFILE`, an entitlements file with exactly the broker's access group, and the existing profile check. Fail the build when only some signing variables are set. Verify with fixture profiles: a profile whose allowlist covers the group builds; one that does not fails with the profile message and leaves the previous output.
- [x] 2.2 In `tools/install.mjs`, install the app at `~/Applications/Agent Credentials Broker.app`, replacing it only after the new bundle verifies, and record `PREFIX/starter` as `harness`, or `launch-agent` with `--standalone`. Verify with a scratch `HOME` and `PREFIX` in `tools/check-install.mjs`.
- [x] 2.3 Add `BROKER_CONFIG_PROVISIONING_PROFILE`, the app's path, and `PREFIX/starter` to `docs/reference.md`, and the App ID and profile steps to `docs/setup.md`. Verify with `node tools/check-doc-links.mjs`.

## 3. Daemon access and starter

- [x] 3.1 Give the app the Go socket client that the CLI uses, with the directory rule, and seal unlock input with the daemon's public key in Go, clearing the input after sending. Verify against a stub daemon that the request holds ciphertext only and that the stub's key decrypts it.
- [x] 3.2 For `launch-agent`, write `~/Library/LaunchAgents/BROKER_BUNDLE_ID.daemon.plist` and load it with `launchctl bootstrap`. Verify with a scratch `HOME` and a recording `launchctl` stub.
- [x] 3.3 Make the Unlock step and the home screen say how the installation starts the daemon when none runs, and offer **Start** only for `launch-agent`. Verify with interface tests for both starters.

## 4. Store step

- [ ] 4.1 Draw the three rows, states, lines, and primary rule of design.md from a detection result. Verify with interface tests for: no password manager; Keeper Commander only; both one-step managers; an unavailable Keychain.
- [ ] 4.2 Run the ready check on **Use** for one-step stores through `internal/items`, and on failure show the cause, the store's setup steps, and the each-time option. Verify with stub stores for a pass, a refused 1Password connection, and a declined prompt; the stubs record that no other method is tried.
- [ ] 4.3 Add `app/setup/keeper.md` and `app/setup/onepassword.md`, each ending with the vendor's official link, and render them with the app's Markdown renderer. Verify with a renderer test for headings, lists, code blocks, and links.

## 5. Token and Unlock steps

- [ ] 5.1 Ask for the GitHub username and check its form. Draw the Keychain fields and the Touch ID option with its line when Touch ID is not available now, and the password manager save, pick, or type paths. Verify with interface tests for each store path and both Touch ID cases.
- [ ] 5.2 On **Continue**, save the store item through `internal/items` and then `config.json` through `internal/config` with the names of design.md. Verify that the saved file passes `config-check`, holds `githubIdentities.LOGIN` granting `LOGIN/*`, and that a failed item save leaves no `config.json`.
- [ ] 5.3 In `identity`, read `github-authentication-token-expiration` and print `tokenExpires`. Verify with stub GitHub replies with and without the header.
- [ ] 5.4 For a 1Password isle without the desktop app, seal and submit the service account token held from the Token step as the first unlock input, and clear it when that unlock ends or the user leaves the first run. Verify with a stub daemon that the first unlock receives the sealed token with no input field shown, that the app holds no token after a success or a failure, and that a retry asks for the token.
- [ ] 5.5 Run the unlock and `identity` in the Unlock step, show account, expiry, and lock time, and show the fixed mismatch text with **Back**. Verify with a stub daemon for a match, a mismatch, and a rejected token, and that no stub provider text reaches the interface.

## 6. Home and done screens

- [ ] 6.1 Draw the done screen and its **Add when needed** list, and the home screen with each isle's **Unlock** and **Lock** and each configuration failure. Verify with interface tests against a stub daemon.

## 7. Work Status and documentation

- [ ] 7.1 Make the daemon's `status` reply carry `configErrors`, a list of `{ rule, path, text }`, in place of `configError`. Make Work Status show each as one line, the run state, and **Open configuration**, and say that the broker is not set up when no `config.json` exists. Add a service route that runs `/usr/bin/open -b BROKER_BUNDLE_ID.config` and takes no argument. Verify with `bun run test` fixtures for two failures, no file, and the route's command line, and with `bun run openchamber-guest-check .`.
- [ ] 7.2 Change the locked-isle line to name Work Status and the configuration app, and update the message in `docs/troubleshooting.md`. Verify with the existing locked-isle fixtures and `node tools/check-doc-links.mjs`.
- [ ] 7.3 Lead `README.md` and `docs/setup.md` with the app and keep the by-hand setup. In `docs/usage.md`, describe the home screen, Work Status's new lines and button, and how to remove the launch agent. In `docs/design.md`, record the approved narrowings of proposal.md with their date, the interface text rule, and the decisions of design.md. In `AGENTS.md`, record that the app may hold a secret in memory during setup. Verify with `node tools/check-doc-links.mjs`.

## 8. Live check

- [ ] 8.1 With the owner's agreement, on a signed build: run the first run with the Keychain, confirm that the daemon unlocks the item that the app saved, and that **Open configuration** in Work Status opens the app.
