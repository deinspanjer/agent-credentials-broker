# Proposal

## Why

Setting up the broker today takes a terminal, provider websites, a password manager, a hand-written `config.json`, and the settings of one harness. Nothing guides a new user through it, and nothing shows what is already done. The broker is also meant to work with more than one harness, or with none, and a configuration surface inside one harness reaches only its users. Some of setup cannot run inside a harness page at all: guiding a provider's token page needs a native web view, and saving a Keychain item needs a program signed for the broker's Keychain access group.

## What Changes

- **A configuration app for macOS.** A Go program with the project's own thin Objective-C layer: an AppKit window with one `WKWebView`, an interface of HTML and JavaScript embedded in the binary, and a script message handler that passes messages to Go. It runs without any harness, and a harness opens it by bundle ID. It hosts the guide window of `add-token-guide`.
- **Its own signed bundle.** The app is a separate bundle, `BROKER_BUNDLE_ID.config`, with its own App ID and Developer ID provisioning profile, claiming exactly the broker's Keychain access group. The install script puts it at `~/Applications/Agent Credentials Broker.app`.
- **One window that follows the system theme.** The 400 px panel of the mock is dropped.
- **A first run in three steps: Store, Token, Unlock.** The user picks a store, enters a GitHub username and gets a fine-grained token for agents, then unlocks and sees the broker confirm the token's account and expiry.
- **Every store is listed with what it needs.** Keeper, 1Password, and the Keychain each have a row in every first run, with how they unlock on this Mac. Choosing a store runs its ready check, which may raise the store's own prompt.
- **Names and grants by default.** The first run creates the isle `agents`, the credential `github-LOGIN`, a Keychain item of the same name, and the route `githubIdentities.LOGIN`, which grants `LOGIN/*`.
- **Unlock in the app and in Work Status.** After setup, the app's home screen shows each isle with Unlock and Lock. Work Status keeps its controls.
- **The daemon's starter is chosen at install time.** A harness starts the daemon where one is installed, as OpenChamber does today. A standalone installation gets a launch agent that the app registers during setup.
- **Work Status leads to the app.** It shows whether the daemon runs, the full list of configuration failures, and **Open configuration**. It shows no configuration of its own.
- **Setup steps as Markdown.** Each store's setup steps are one Markdown file that links the vendor's official page.

The interface text follows one rule, which `design.md` carries: a line appears only if it tells the user something to do or something that changes their choice.

Not in this change:

- Screens for editing an existing configuration: isle and route editors and review. The home screen offers Unlock, Lock, the additions, and **Run setup again**. No mock draws the home screen yet.
- The flows behind the done screen's additions: signing, another isle, upstream writes, Bitbucket, a GitHub App, remote unlock, the lock deadline, limiting credentials to projects.
- The guided token page. `add-token-guide` adds it. This change gives the Token step its by-hand path and the place where the guide starts.
- Windows and Linux.

## Design reference

The approved mock of the first run is exported in [design/first-install](../../../design/first-install/README.md): one PNG and one description per screen and state, and the mock's source. The mock is https://claude.ai/artifact/EAUHGRATYdUmzMcHoZBXLB (artifact id `6a994f05-bdfd-4b07-bb43-ee2948431260`). Shared colours and type are in [design/README.md](../../../design/README.md), and the logo files in [design/logo](../../../design/logo/README.md). Where the mock and this change disagree, this change wins: the panel width, the "Not installed" disclosure, the disabled Touch ID option, and **Check again** on the Keychain are gone, and the home screen is not drawn.

## Rules this change touches

The owner approved each of these on 2026-11-29 and 2026-11-30.

- **A credential outside the daemon, in memory.** `AGENTS.md` says that credentials stay in daemon memory. The app holds a secret in its own memory while setup needs it: the token and the isle password in the Token step, until the save ends, and a 1Password service account token from the Token step until the first unlock that reuses it ends (owner, 2026-11-30). The app writes no secret to a file or a log. `AGENTS.md` and `docs/design.md` change with the implementation.
- **Unlock input outside Work Status.** `docs/design.md` says that Work Status is the only place that takes unlock input. The app also takes an isle password, a One-Time Share link, or a service account token. The app is local, and no chat or agent sees the field. The input reaches the daemon sealed, as it does from Work Status. A chat stays ruled out. `docs/design.md` and `secret-stores` change with the implementation.
- **A second signed program in the broker's Keychain access group.** `docs/design.md` says that the data protection keychain limits access to the broker's signed access group. The app's bundle claims the same group, so it can save items that the daemon reads. Each item still requires the isle's password.

## Depends on

- `unify-github-routes`: the first run writes one `githubIdentities` route.
- `add-config-api`: detection, the check, and the save.
- `add-store-item-access`: picking and saving in a store.

`add-token-guide` follows this change and depends on it for its host. The Token step works without the guide.

## Capabilities

### New Capabilities

- `config-app`: The app that owns setup and configuration: its bundle, how it starts and reaches the broker, its home screen, its setup steps, and how Work Status leads to it.
- `first-run-setup`: The three steps that take a new user from nothing to one unlocked credential that agents can use, and the screen that follows.

### Modified Capabilities

- `secret-stores`: the app is a second place for unlock input, and a locked operation names both places.
- `config-diagnostics`: Work Status shows every configuration failure.
- `keychain-store`: a signed build also needs the configuration app's profile, and fails when only some signing variables are set.
- `github-identities`: the identity check reports the token's expiry.

## Impact

- **New program:** the app, its Objective-C layer, its build, signing, and installation. The owner registers its App ID, with no capability, and creates its Developer ID provisioning profile.
- **Install script:** builds and signs the app, installs it to `~/Applications`, and records the installation's daemon starter.
- **Daemon:** the `status` reply carries every configuration failure; `identity` reports the token's expiry.
- **Extension package:** Work Status shows the run state, the failure list, and **Open configuration**; the service gains a route that opens the app by bundle ID.
- **Credentials:** the first run creates one store mapping and one route. The Unlock step uses the isle's existing unlock methods and the existing identity check with the new credential. A failed unlock or check leaves the isle locked and tries no other credential.
- **Who can trigger it:** the user, in the app. Anyone who can reach Work Status can open the app on the Mac, which shows nothing until the user acts in it.
- **Documentation:** `README.md` and `docs/setup.md` lead with the app. The by-hand setup stays documented.
