# Design

## Context

See proposal.md, Why. Today:

- The broker's signed build puts its executable in `AgentCredentialsBroker.app`, signed with a Developer ID identity and a provisioning profile whose entitlements hold the access group `TEAM_ID.BROKER_BUNDLE_ID` (`tools/build.mjs`, `tools/entitlements.plist`). The Keychain store reads only items in that group.
- OpenChamber's extension service starts the daemon from its release directory, and Work Status takes unlock input, seals it with the daemon's public key, and shows one configuration diagnostic.
- `add-config-api` provides `internal/config` and `internal/detect`; `add-store-item-access` provides `internal/items` and `internal/keychain`.

## Goals / Non-Goals

**Goals:**

- A user with no harness and no terminal knowledge reaches one unlocked credential that agents can use.
- The app uses the broker's own rules and Keychain code; it adds no second copy of either.
- A harness shows whether the broker runs and what is wrong, and opens the app.

**Non-Goals:**

- Editing screens for an existing configuration.
- A daemon inside the app.
- Platforms other than macOS.

## Decisions

### Go with a thin Objective-C WebKit layer

The app is `cmd/config-app`, a Go program. A small Objective-C layer of the project's own, compiled through cgo as the Keychain code already is, opens an AppKit window with one `WKWebView`, loads the interface from HTML and JavaScript embedded in the binary, and registers a `WKScriptMessageHandlerWithReply` that passes each message to Go and returns Go's reply. The guide of `add-token-guide` adds a second view in the same layer.

The layer is a handful of WebKit calls: a window, a web view with its configuration, a script message handler, a navigation delegate, and, for the guide, a non-persistent data store. A general Go desktop framework hides some of these: in Wails v3, several web views in one window is an [open pull request](https://github.com/wailsapp/wails/pull/4880), and a per-view data store is not offered. Tauri would add Rust beside Go and a second copy of the store code. The thin layer is macOS only, so another platform later needs its own.

### A separate bundle in the broker's access group

The app is its own bundle, `BROKER_BUNDLE_ID.config`, with its own explicit App ID and its own Developer ID provisioning profile. The App ID needs no capability: Apple's developer portal offers no Keychain Sharing capability on an App ID, and the profile is what authorizes keychain access groups. A Developer ID profile lists `TEAM_ID.*` by default. The app's `keychain-access-groups` entitlement holds exactly one group, `TEAM_ID.BROKER_BUNDLE_ID`, the broker's group, so items it saves are items the daemon reads. It links `internal/keychain` unchanged. The build records the installation's `PREFIX` and the broker's access group in the app's signed `Info.plist`, as `BrokerPrefix` and `BrokerAccessGroup`, beside the package version in `CFBundleShortVersionString`. Detection reports the Keychain as usable only when the running program's one access group is the recorded one.

Apple documents keychain sharing between apps of one team through a shared access group ([Sharing access to keychain items among a collection of apps](https://developer.apple.com/documentation/security/sharing-access-to-keychain-items-among-a-collection-of-apps)). A Developer ID provisioning profile authorizes the groups that its `keychain-access-groups` allowlist names, and an allowlist of `TEAM_ID.*` authorizes every group of the team ([TN3125](https://developer.apple.com/documentation/technotes/tn3125-inside-code-signing-provisioning-profiles)). The data protection keychain on macOS checks the access group of the signed program ([TN3137](https://developer.apple.com/documentation/technotes/tn3137-on-mac-keychains)). The build checks that the app's profile authorizes the broker's group, as it does for the broker's profile today. No probe experiment precedes this: the documents describe the behavior, and if it failed, only packaging would change, to a GUI mode inside the broker's own bundle.

The install script builds and signs the app with `BROKER_CONFIG_PROVISIONING_PROFILE` beside the existing signing variables, installs it at `~/Applications/Agent Credentials Broker.app`, replacing the bundle only after the new one verifies, and leaves the previous bundle when signing fails. Without signing variables, the build makes no app, as it makes no broker bundle today. A harness opens the app with `/usr/bin/open -b BROKER_BUNDLE_ID.config`, which finds it wherever the user moved it.

### One window, the system theme

The app has one resizable window with the step list beside the current step. Its colours follow the system appearance through `prefers-color-scheme`, with the mock's dark and light palettes. The mock's 400 px panel served a harness side panel, which this change does not use.

### The app links the packages and talks to the daemon over its socket

Configuration steps, detection, listing, and saving run in the app through the linked packages, so they work with no daemon. Unlock, lock, status, and the identity check go to the daemon over its socket with the existing actions, through the Go client that the CLI uses. The app seals unlock input with the daemon's public key as Work Status does, in Go, and clears the input after sending. The client applies the [directory rule](../../../docs/reference.md#files) before each connection, as the extension service does.

### One daemon starter per installation

The install records the installation's starter in `PREFIX/starter`: `harness` or `launch-agent`.

- **harness.** The harness starts and stops the daemon, as OpenChamber does today. `bun run install-extension` records it.
- **launch-agent.** The app registers a launch agent during setup. `bun run install-extension -- --standalone` records it. The app writes `~/Library/LaunchAgents/BROKER_BUNDLE_ID.daemon.plist`, which runs `PREFIX/current/bin/agent-credentials-broker serve` with `KeepAlive` off and `RunAtLoad` on, and loads it with `launchctl bootstrap gui/UID`. When the agent is already loaded, **Start** runs `launchctl kickstart`; when the plist on disk changed, it unloads the agent with `launchctl bootout` and loads it again. The plist names the stable `current` path, so a later install starts its own build at the next login or restart.

With no running daemon, every configuration step still works. The Unlock step says how this installation starts the daemon, and offers **Start** only for `launch-agent`. One starter per installation means no two programs race to start a daemon, and `daemon.lock` still refuses a second one.

### The Store step lists every store

Every first run shows three rows, in this order: Keeper, 1Password, macOS Keychain. Each row is a name and one state, from detection:

| Store | Fact | State | Line under the name | Actions |
| --- | --- | --- | --- | --- |
| Keeper | Commander found | **One step on this Mac** | none | **Use** |
| Keeper | Commander not found | **Link each time** | Unlocks with a One-Time Share link each time. Keeper Commander makes it one step. | **Use**, **Set up** |
| 1Password | App installed | **One step through the app** | none | **Use** |
| 1Password | App not installed | **Token each time** | Unlocks with a service account token each time. | **Use** |
| Keychain | Usable | **Built in** | none | **Use** |
| Keychain | Unavailable | **Unavailable** | the reason from detection | none |

**Set up** opens Keeper's setup steps with **Check again**, which runs detection and redraws the row. The Keychain row has no **Check again**: its one reason, an unsigned build, does not change while the app runs.

A Keeper or 1Password **Use** is the primary action only when its one-step program is present and it is the only store with one. Otherwise, when exactly one store is usable, its **Use** is primary. Otherwise no row is primary.

**Use** runs the store's ready check. For a one-step Keeper, the Keeper helper logs in with Commander's saved login; for a one-step 1Password, the SDK connects through the desktop app, which may show its approval prompt. A passed check continues to the Token step. A failed check keeps the user on the Store step, names the cause in a fixed sentence, opens the store's setup steps, and offers to continue with the each-time method. An each-time store and the Keychain have no ready check.

The disclosure **What was checked on this Mac** lists Git with its version and path, and each provider CLI with its path or as not found.

### The Token step asks for the username first

The step asks for the GitHub username, which becomes the route's `login` and name. Knowing it before the unlock lets the first run save a valid `config.json` before the daemon reads it, so no step saves a partial file or undoes a save.

The step offers three ways to a fine-grained token: the guide of `add-token-guide`, a list of settings to set by hand on GitHub's page, and a token that the user already has. Then, by store:

- **Keychain.** A token field, a new isle password entered twice, and **Unlock with Touch ID on this Mac**, on by default and never disabled. When Touch ID is not available now, one line under the option says so and that macOS asks for the Mac login password or Apple Watch until it is. The Touch ID item uses `userPresence`, which accepts Touch ID, a paired Apple Watch, or the login password (`docs/design.md`, "The Keychain store").
- **A store with its one-step program.** A held token is saved as a new item or into a picked field. Without a held token, the user picks the field that holds one.
- **Keeper without Commander.** The user types the field: a Keeper label and its kind.
- **1Password without the desktop app.** The user enters a service account token, and the step lists, saves, or picks through it as with the app. The app keeps the token in memory past the save, and the Unlock step uses it for the isle's first unlock: it seals the held token with the daemon's key and submits it as the service account input, without asking for it again. The app clears the token once that unlock ends, whether it succeeds or fails, and when the user leaves the first run. A later unlock, including a retry after a failure, asks for the token as the isle's each-time input. The owner chose this on 2026-11-30.

**Continue** saves the store item, when there is one to save, then saves `config.json` through `internal/config`. A failed check shows each failure's fixed text and saves nothing.

### Names the first run chooses

| Thing | Name |
| --- | --- |
| Isle | `agents`, in the chosen store |
| Credential | `github-LOGIN` |
| Keychain item | the credential name |
| New Keeper record or 1Password item | `github-LOGIN` |
| Route | `githubIdentities.LOGIN`, granting `LOGIN/*` in both lists |

`LOGIN` is the username as entered. Later screens can rename the route; the first run asks for no name.

### The Unlock step confirms account and expiry

The step offers the chosen store's method: Touch ID or the isle password for the Keychain, the one-step method for Keeper or 1Password, or the each-time input. After the unlock, it runs `identity`. A token that belongs to another account fails with the fixed text **This token belongs to a different GitHub account than the one you entered.**, leaves the isle locked, and offers **Back** to the Token step. No provider text appears in any message.

A passed check shows the store that the token was read from, **GitHub account: LOGIN**, the token's expiry, and the time at which the isle locks. `identity` reads the expiry from GitHub's `github-authentication-token-expiration` response header to the same `GET /user`; a token without the header has no expiry, and the step says so. **Finish** stays disabled until these show.

### Setup steps are Markdown

Each store's setup steps are one Markdown file in the app's sources, `app/setup/STORE.md`, ending with a link to the vendor's official setup page. The app renders it with its own small Markdown renderer for headings, lists, code, and links, and opens links in the user's browser. A renamed menu is a one-line edit. A file has no date field, and no test checks its age: a stale step shows when a user follows it, and the official link is beside it.

### Home screen

No mock draws the home screen yet; the owner approved it as specified here on 2026-11-30. When a valid configuration exists, the app opens on a home screen: each isle with its store, its state, and its lock time, with **Unlock** through its methods and **Lock**; the done screen's **Add when needed** list; and **Run setup again**. With an invalid configuration, the home screen shows each failure's path and fixed text in place of the isles.

### Work Status shows state and opens the app

Work Status keeps its unlock and lock controls and adds:

- **Run state:** whether the daemon is running, as today's status line shows.
- **Configuration failures:** every failure from the `status` reply, one line each, `RULE-ID PATH TEXT`, in place of today's one diagnostic. The `status` reply carries `configErrors`, a list of `{ rule, path, text }`.
- **Open configuration:** a button that asks the extension service to run `/usr/bin/open -b BROKER_BUNDLE_ID.config`. With no `config.json`, Work Status says that the broker is not set up and shows only this button.

Work Status shows no isle mapping, route, or locator. The service route takes no argument, so a page cannot choose what to open.

### A locked operation names both places to unlock

The line that a locked operation prints says to unlock the isle in Work Status or in the configuration app. A standalone installation has no Work Status, so naming only Work Status would send its user nowhere.

## Risks / Trade-offs

- **The Keychain access group across two bundles.** → Apple documents it, and the build checks the profile. A failure changes packaging only.
- **Unlock in two places.** → Both send the same sealed input to the same daemon, which serializes unlocks per isle.
- **A launch agent the user forgets.** → macOS lists it under Login Items, and `docs/usage.md` says how to remove it.

## Migration Plan

None. A user with a hand-written `config.json` opens the app on its home screen.

## Open Questions

None.
