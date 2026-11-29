# Proposal

This is a short draft. `design.md` and `tasks.md` are not written yet, and the open questions below are not settled. The split between the app and what a harness embeds is the owner's current leaning, not a final decision.

## Why

Setting up the broker today takes a terminal, provider websites, a password manager, a hand-written `config.json`, and the settings of one harness. Nothing guides a new user through it, and nothing shows what is already done. The broker is also meant to work with more than one harness, and a configuration surface that lives inside one of them reaches only its users. Some of setup cannot run inside a harness page at all: guiding a provider's token page needs a native web view.

## What Changes

- **A standalone configuration app for macOS.** It owns setup and configuration. It runs without any harness installed, and a harness can open it. It also hosts the guide window of `add-token-guide`.
- **A first run in three steps: Store, Token, Unlock.** The user picks a credential store, creates or picks one Git token for agents, then unlocks and sees the broker confirm the token and the account.
- **Setup follows what the Mac has.** Stores that are present are listed with their state. Stores that are not installed sit behind a disclosure. Touch ID steps and options follow whether the Mac has it.
- **A first token for every repository of the account.** The first route grants all repositories of the account that owns the token. Narrowing to chosen projects is a later, optional step.
- **A done screen with what can be added next.** It gives one command to check the result and lists the optional additions, each closed until the user opens it.
- **Setup steps as data.** The steps that help a user finish a password manager's setup live in files in the project, each with a link to the official documentation, so a renamed menu is a one-line change.

The interface text follows one rule, which `design.md` will carry: a line appears only if it tells the user something to do or something that changes their choice. A store row is its name and a state. No line says what the broker avoids or how careful it is. No line says that a store cannot be unlocked away from the Mac, because a later change may add that.

Not in this change:

- Screens for editing an existing configuration: an overview, isle and route editors, review. No approved design exists for them yet. The done screen's "Open configuration" has no target until one does.
- The flows behind the done screen's additions: signing, another isle, upstream writes, Bitbucket, a GitHub App, remote unlock, the lock deadline, limiting credentials to projects.
- The guided token page. `add-token-guide` adds it. This change gives the token step its by-hand path and the place where the guide starts.
- Windows and Linux.

## Design reference

The approved mock of the first run is exported in [design/first-install](../../../design/first-install/README.md): one PNG and one description per screen and state, and the mock's source. The mock is https://claude.ai/artifact/EAUHGRATYdUmzMcHoZBXLB (artifact id `6a994f05-bdfd-4b07-bb43-ee2948431260`). Shared colours and type are in [design/README.md](../../../design/README.md), and the logo files in [design/logo](../../../design/logo/README.md). Where the mock and this change disagree, this change wins.

## Depends on

- `add-config-api`: detection, the draft check, and the save.
- `add-store-item-access`: picking an item in a password manager and saving a Keychain item.

`add-token-guide` depends on this change for its host. The token step works without the guide, so this change does not depend on `add-token-guide`. `add-config-display` opens this app.

## Rules this change touches

- **A credential outside the daemon. Decided: allowed, in memory.** `AGENTS.md` says that credentials stay in daemon memory. The app may hold a secret in its own memory while setup needs it: the token and the isle password in the Token step, until the save ends. The app writes no secret to a file or a log. `AGENTS.md` and `docs/design.md` change with the implementation.
- **Unlock input outside Work Status. Decided: allowed in the app.** `docs/design.md` says that Work Status is the only place that takes unlock input. The Unlock step takes an isle password, a One-Time Share link, or a service account token in the app. The app is local, and no chat or agent sees the field. The input still reaches the daemon sealed, as it does from Work Status. A chat stays ruled out. `docs/design.md` and `secret-stores` change with the implementation.

## Open questions

Architecture:

- **What the app is built with.** The leaning is Go, in this repository: the broker's stores, checks, and 1Password SDK are Go, and the build already compiles Objective-C through cgo for the Keychain. The guide window of `add-token-guide` needs four things from WebKit: two web views in one window, a data store of its own for one of them, a script call that returns a value, and a navigation filter. Each is a short call to WebKit's own API. The draft leans toward a thin Objective-C layer of the project's own for those, because a general Go desktop framework hides them: in Wails v3, several web views in one window is an [open pull request](https://github.com/wailsapp/wails/pull/4880), and a per-view data store is not offered. Tauri is the other candidate. It is the stack of the reference this design follows, which also needed its own Objective-C for the data store, and it would add Rust beside Go and a second copy of the store code. The thin layer is macOS only, so another platform later needs its own.
- **Signing and distribution.** The Keychain store already needs a signed build with a provisioning profile. Does the app share that signing identity and access group, and how does a user get the app?
- **Who starts the daemon.** Decided in outline: it depends on the installation. A harness that integrates the broker starts and stops the daemon itself, as the OpenChamber extension does. A standalone installation registers a launch agent. Open: whether the app registers that agent during setup, and what the app does when it finds no running daemon.
- **Where unlock lives after first run.** The first run unlocks in the app. Day to day, does unlock stay in the harness, move to the app, or both?
- **One window or two layouts.** The mock draws a 400 px panel and a full window. If configuration lives in its own app, is the narrow layout still needed?
- **Theme.** The mock has a dark and a light theme. Does the app follow the system setting?

Flow:

- **Unlock before saving.** A valid `githubIdentity` needs the account's login, and the broker learns the login from GitHub only after it reads the token. Does setup ask for the login earlier, check a candidate token before any configuration exists, or save first and undo on a failed check?
- **The first credential.** The Token step is a GitHub fine-grained token. A project on Bitbucket Cloud or another host has no drawn path. A step that offers a choice of first credential, with the Git token suggested, was proposed and not decided.
- **A partly set up password manager.** Use goes ahead with the input method, but the item picker needs the one-step method. See the same question in `add-store-item-access`.
- **Names that setup chooses.** The isle name, the credential name, and the Keychain item name are not in the mock.
- **Keychain unavailable.** Does its row get a Check again button, and which reasons can it show? See `add-config-api`.
- **The reason for a disabled Touch ID option.** The mock uses a tooltip, which keyboard and touch users do not get. A text line under the option is the alternative.
- **The format of the setup-step files**, and whether a test fails when a file's "last checked" date is too old.

## Capabilities

### New Capabilities

- `config-app`: The standalone app that owns setup and configuration: how it starts, how it reaches the broker, and how it presents setup steps.
- `first-run-setup`: The three steps that take a new user from nothing to one unlocked credential that agents can use, and the screen that follows.

### Modified Capabilities

None yet. `secret-stores` gains the app as a second place for unlock input in the design phase.

## Impact

- **New program:** a macOS app, with its build, signing, and installation.
- **Credentials:** the first run creates one store mapping and one route. The Unlock step uses the isle's existing unlock methods and the existing identity check with the new credential. A failed unlock or check leaves the isle locked and tries no other credential.
- **Who can trigger it:** the owner, in the app.
- **Documentation:** `README.md` and `docs/setup.md` lead with the app. The by-hand setup stays documented.
