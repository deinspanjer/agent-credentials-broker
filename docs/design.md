# About the design

This document explains why the broker works the way it does: each decision, its reason, and the alternatives that lost. Read it before you change how a credential is loaded, selected, or used. The [decision records](architecture/) keep each durable decision as it was made, including ones this document no longer describes. The [README](../README.md#what-it-protects) states what the broker protects and what it does not.

## The problem

An agent that pushes commits and opens pull requests needs credentials many times an hour. A password manager that asks for a desktop approval each time makes remote work impossible: the person is on a phone, and the prompt is on the Mac. Tokens saved to disk remove the prompt, but they stay available to every process at all times, and agents tend to find and use whatever credentials the machine has.

The broker sits between the two. One deliberate unlock makes a chosen set of credentials available in memory, for named operations, until a fixed deadline. The goal is guardrails for agents: an agent uses the credentials that the owner chose for agent work, with the scopes that the owner gave them, and has no reason to reach for the owner's personal ones.

## What a caller can get during a lease

The daemon listens on a Unix socket that is private to your macOS user. It does not authenticate callers. It cannot tell an agent's Git from any other process that runs as you, and a check that pretended to would be a false comfort. What protects a credential is therefore what the socket will give out for it:

| Credential | What a caller can get |
| --- | --- |
| **Public reads (`gh-agent public`)** | Nothing; the command uses no credential. |
| Daily GitHub token of a route (`credential`) | The token, for a repository in that route's `gitCredentialRepositories`. The result of an identity check or a remote `HEAD` read. The end of an Actions job log in a public repository that the route does not grant, read by the daemon. |
| Classic GitHub token of a route (`upstreamCredential`) | Create one issue, pull request, comment, or review reply. Edit, close, reopen, or change the draft state of one issue or pull request authored by the route's login, or edit or delete one comment that the login wrote. Only in an allowed public repository that the route does not grant. If the route sets `gistGitCredential`, Git can also get the token for an HTTPS request to `gist.github.com`. |
| GitHub App private key | Nothing. The daemon signs its JWTs and returns neither the key nor a JWT. |
| GitHub App installation token | A scoped token for a granted repository, from the App's `default` set or, for one command, an elevated set. |
| Bitbucket API token of `bitbucketGit` | The token, for a repository in `bitbucketGit.repositories`. |
| Bitbucket API token of `bitbucketRead` | The result of the `bitbucket-read` check. |
| Signing passphrase | Nothing. |
| Signing key | Signatures from that key's private SSH agent. Never the key. |

Git and the provider CLIs must hold a token to talk to the provider, so those tokens leave the daemon. The `gh` and `bkt` wrappers put the token in the real CLI's environment, where its children can inherit it. The repository grants decide which requests the broker answers. Once a process holds a token, the scopes that the provider gave the token are the only limit, which is why each such token should be scoped to agent work.

The programs that the daemon starts itself, such as `git`, `ssh-agent`, Keeper Commander, and the 1Password worker, get a minimal environment that the daemon constructs, never a copy of its own.

## Each isle has a fixed deadline

An isle is a set of credentials that unlock, renew, and lock together. Each isle gets its own deadline at unlock. Use does not extend it: a deadline that slides while an agent stays busy never arrives.

The daemon compares wall-clock time as well as elapsed time. The elapsed-time clock can pause while the Mac sleeps, and a lease must not survive a night because the lid was closed.

A renewal replaces an isle's values and deadline only after the new values are loaded. A failed renewal leaves the isle alone, so a mistyped locator or a spent share link does not end a working lease. A successful renewal can publish changes to another isle's routes, but cannot adopt that isle's old values for new bindings. A changed locator, provider account, or credential purpose makes that binding unavailable until its isle renews. Unchanged bindings remain usable. A lock cancels pending unlocks of that isle, so a late answer cannot reopen it. A restart always starts locked, because the daemon keeps nothing that could reopen a lease.

Separate deadlines let you unlock credentials as you need them, such as one isle for work and one for personal repositories. A shared deadline would either cut short a newly unlocked isle or make every credential expire together. A credential name belongs to exactly one isle across all stores, so its operations stop when that isle locks, whatever the other isles do.

The `isles` object is required even with one isle. A shorthand for the single-isle case would add a second configuration shape to validate and document and would save no unlock.

No provider is required. A user with only Bitbucket can map one field and configure `bitbucketRead`, and that lease makes no GitHub call.

## The Keeper store: one record, two unlock methods

The hard requirement is a cold start from a phone: the Mac or the daemon restarted, the person is away, and five to ten credentials must come back with one action.

One Keeper record with one field per credential meets it. On the Mac, Keeper Commander reads the record by UID. On the phone, a Keeper One-Time Share link carries the whole record, and the broker redeems the link as its first and only recipient.

The alternatives lost for these reasons:

- **One record per credential** allows separate sharing and rotation, but a phone cold start then needs one share per record. Fields in one record still rotate one at a time.
- **Keeper Secrets Manager** is the product built for machine access. It needs an extra license.
- **A dedicated Keeper user** needs a seat, and its login still depends on multi-factor or single sign-on policy.
- **Sending the master password** is ruled out, and it would not pass multi-factor login anyway.
- **A Self-Destruct share** deletes the source record when it expires. A One-Time Share only expires.
- **An encrypted bundle on disk**, opened by a secret from the phone, is a second copy of every credential to refresh at each rotation.

Two properties of this choice need care. First, a Keeper folder organizes records and limits nothing: Commander, logged in as you, can read your whole vault. The daemon asks for one record and keeps only the mapped fields. The configuration app reads more; [the app lists and saves store items](#the-configuration-app-lists-and-saves-store-items) explains why. Second, a share grants every field in the record, so the record must hold only credentials that you intend to unlock together.

A share returns a record UID that differs from the UID in the owner's vault, so the broker selects fields by what the mapping names and does not filter a shared record by UID. A mapping names the field's kind: `{"custom": "LABEL"}` matches a custom field by its exact label, and `{"standard": "TYPE"}` matches a standard field, such as a login record's Password, by its type. The kind keeps a standard Password and a custom field labelled `Password` apart. A shared record carries its standard fields too, so both unlock methods read both kinds. The earlier string form, a custom label only, was removed without a compatibility path because the broker is prerelease.

Labels match exactly. A stray space belongs fixed in Keeper, not tolerated in the lookup, because a tolerant match could pick the wrong field. Notes in the record are for people, and the broker does not read them.

## The 1Password store

On the Mac, the desktop app can read mapped references in every vault the person can read, including Private. Its approval prompt is the guardrail. From a phone, a service account reads only the vaults granted to it, and 1Password does not let a service account read the built-in vaults. Each method uses its own access and never falls back to the other, so a reference that only one method can read fails under the other.

The SDK resolves only the mapped references. A missing, ambiguous, or empty value fails the whole unlock. The lease never holds the service account token: a short-lived worker process holds the SDK client for one unlock and exits after its reads. The token itself stays reusable until you rotate or revoke it, which is why it travels only as sealed input from Work Status or the configuration app.

A 1Password item share link cannot unlock an isle. The APIs can create such a link but give no supported way to redeem it, and scraping the browser viewer would depend on private behavior.

## The Keychain store

The data protection keychain limits access to the broker's signed access group. Each item also requires the isle's password, which lets the owner unlock from a phone without a macOS dialog on the Mac. The broker erases the password after reading the items, and only the item values enter the lease. The keychain keeps the items on the Mac that created them.

A separate keychain file would also give an isle its own password, but it depends on deprecated APIs. An ordinary item in the login keychain would be readable after login without the isle's password, so the broker could read it again after a restart without a new unlock.

Updating the value in place keeps the existing access control. Deleting and adding a replacement instead could lose the item if the add failed.
The CLI tests verify replacement with a stub and verify that a failed replacement leaves the old value intact. They do not verify replacement in the signed macOS Keychain.

The Keychain cannot offer an application password and Touch ID as alternatives on the same item. Instead, the optional Touch ID item holds the isle's password behind `userPresence`. After macOS confirms the user's presence, the broker uses the recovered password to read the same items. `userPresence` accepts Touch ID, a paired Apple Watch, or the Mac login password, and adding a fingerprint does not invalidate the saved password.

## The configuration app sets up the broker

Setup took a terminal, provider websites, a password manager, a hand-written `config.json`, and one harness's settings. The broker also has to work with another harness or none, and parts of setup cannot run in a harness page: saving a Keychain item needs a program signed for the broker's access group. A macOS app therefore owns setup, and a harness opens it.

- **Go with a thin Objective-C layer.** The app is a Go program. The project's own layer, compiled through cgo as the Keychain code is, opens one AppKit window with one `WKWebView`, loads an interface embedded in the binary, and passes each script message to Go. A Go desktop framework hides the pieces that the token guide needs, such as several web views in one window and a per-view data store; Tauri would add Rust and a second copy of the store code. The layer is macOS only.
- **A separate bundle in the broker's access group.** The app is `BROKER_BUNDLE_ID.config`, with its own App ID and Developer ID profile, and its `keychain-access-groups` entitlement holds exactly the broker's group, so the daemon reads the items that it saves. The build records the installation's `PREFIX` and the access group in the app's signed `Info.plist`. Detection reports the Keychain usable only when the running program's one access group is the recorded one, and the app saves a Keychain item only then. If the shared group failed, only packaging would change, to a mode inside the broker's own bundle.
- **The app links the broker's packages.** Detection, the check, the save, and store listing run in the app, so they work with no daemon. Unlock, lock, status, and the identity check go to the daemon over its socket, with the client that the CLI uses and its directory rule.
- **One daemon starter per installation.** The install records `harness` or, with `--standalone`, `launch-agent` in `PREFIX/starter`. Only a `launch-agent` installation offers **Start**, which writes and loads the launch agent. One starter means no two programs race to start a daemon, and `daemon.lock` refuses a second one. An install does not unload a loaded agent; [Remove the launch agent](usage.md#remove-the-launch-agent) says how.
- **Every store is listed.** The Store step always shows Keeper, 1Password, and the Keychain, each with how it unlocks on this Mac, so a user learns what each would take. **Use** on a one-step store runs a ready check that opens exactly that method; a failure offers the each-time method and tries nothing by itself. A store's **Use** is the suggested action only when it stands out: the one store with its one-step program, otherwise the one store that is ready without an each-time input.
- **The username comes first.** Knowing the login before the unlock lets the Token step save a valid `config.json` before the daemon reads it, so no step saves a partial file or undoes a save. The first run names the isle `agents`, the credential and the Keychain item `github-LOGIN`, and the route `githubIdentities.LOGIN`, which grants `LOGIN/*`. The app checks the username's form with the configuration check itself, not with a copy of the rule.
- **The Unlock step confirms the account and expiry.** After the unlock, the app runs `identity`, which reports the token's expiry from GitHub's `github-authentication-token-expiration` header. A token of another account, a rejected token, or a check that does not complete locks the isle again and shows fixed text. No provider text reaches the interface.
- **Setup steps are Markdown.** Each store's steps are one file, `app/setup/STORE.md`, that ends with the vendor's official link. The app's own renderer builds DOM nodes and never parses HTML. No test checks a file's age: a stale step shows when someone follows it, beside the official link.
- **Home screen and Work Status.** With a configuration, the app opens on a home screen that unlocks and locks each isle, or lists each failure of an invalid file. Work Status shows the run state, every failure, and **Open configuration**, which runs `/usr/bin/open -b BROKER_BUNDLE_ID.config` through a service route that takes no argument, so a page cannot choose what to open. Work Status shows no mapping, route, or locator.
- **A locked operation names both places.** The line that a locked operation prints says to unlock in Work Status or in the configuration app, because a standalone installation has no Work Status.

The interface text follows one rule: a line appears only if it tells the user something to do or something that changes their choice.

The owner approved three narrowings of earlier rules for the app on 2026-11-29 and 2026-11-30:

- **A credential outside the daemon, in memory.** The app holds a secret in its own memory while setup needs it: the token and the isle password until the Token step's save ends, and a 1Password service account token from the Token step until the first unlock that reuses it ends, whether it succeeds or fails, or until the user leaves the first run (owner, 2026-11-30). A later unlock asks for the token again. The app writes no secret to a file, a log, or a reply.
- **Unlock input outside Work Status.** The app also takes an isle password, a One-Time Share link, or a service account token. The app is local, no chat or agent sees its fields, and the input reaches the daemon sealed. A chat stays ruled out.
- **A second signed program in the broker's Keychain access group.** The app's bundle claims the broker's group so that it can save items that the daemon reads. Each item still requires the isle's password.

## The configuration app lists and saves store items

Copying a record UID, an exact label, or an `op://` reference by hand is where setup goes wrong, and a user who has just created a token must otherwise move it into a store by hand. The configuration app therefore lists what a store holds, as names, and saves a new token into the store. Its picks become the locators that the isles store: a Keeper record UID with a mapping, or a 1Password reference by IDs, which survives a rename.

The app does this, not the daemon. The daemon's socket answers any process that runs as you, so a listing action there would hand the names in a vault to any such process behind only the store's prompt. In the app, each listing and each save follows a click, and the store's own approval prompt stays in front of it. The daemon does not link the listing code, and its socket has no such action. A listing or a save uses your own store access and creates no lease.

The app lists each level once and filters the names in memory as you type. Keeper Commander and the 1Password SDK list without a server-side name filter, so a store-side search would still read the whole level.

The owner approved four narrowings of earlier rules for this on 2026-11-29 and 2026-11-30:

- **The app reads more of a store.** A listing reads the names of every vault, item, record, and field that your access reaches; with Keeper Commander that is the whole vault. No value leaves the store program or the Keeper helper, and the names stay in the app's memory.
- **The app writes to a store.** Before, only the Keychain commands wrote, from a terminal. Setup now saves a new secret to Keeper and 1Password too.
- **A secret passes through a helper process.** The secret to save is held in the app's memory and passes once to the Keeper helper on standard input, or to the 1Password SDK in the app's process. It is never written to a file, a log, a command argument, or a reply.
- **A 1Password service account token in the app.** Without the desktop app, listing and saving use a service account token that you enter in the app. The app holds it in memory for the SDK client and for the first unlock, and clears it when that unlock ends.

### The Keeper helper

Keeper's SDKs for a user's whole vault are Python, .NET, and PowerShell; the Go SDKs serve Keeper Secrets Manager and Terraform. The app therefore embeds a short Python helper and runs it with the interpreter of the installed Keeper Commander, so the helper uses Commander's own modules, its version, and its existing login, as `keeper get` does for the unlock.

The app finds the interpreter from the `#!` line of the resolved `keeper` script: an absolute path to `python`, `python3`, or `python3.N` in the script's own directory, as a virtualenv such as Homebrew's writes it. It starts the interpreter with `-I`, a minimal environment with `HOME` and `PATH`, and the helper on a pipe as `/dev/fd/3`, so no copy of the helper lies on disk for another process to change. The request and the secret arrive on standard input. Each reply is one JSON object with a fixed status and value-free metadata, and the app accepts no other key. The helper checks Commander's version against the versions that its tests cover, and a save sends one request and follows no redirect, as [a write happens once](#a-write-happens-once) requires. The app confirms each save from the store's reply, the saved locator in Keeper or the saved field and value in 1Password, and when it cannot, it tells the user to check the store before another attempt.

The alternatives lost for these reasons:

- **`record-add` and `record-update`** take `FIELD=VALUE` on the command line, which puts the secret in a process argument that other processes can read.
- **Piping commands into `keeper shell`** keeps each command line in an in-memory history and logs commands at INFO, so the secret would be kept and logged.
- **Commander's Service Mode** binds a REST server on `0.0.0.0` and logs request bodies, so the secret would reach the network interface and the log.
- **Keeper Secrets Manager** needs an extra license, as [the Keeper store](#the-keeper-store-one-record-two-unlock-methods) explains.

Without Commander, the user types the label. A One-Time Share link opens one record once, for the unlock that redeems it, so spending a link to list fields would cost the user a second link.

## The guide studio authors recipes on the live page

The [Guide studio roadmap](../design/guide-studio/roadmap.md) rebuilds the studio in stages. The owner approved replacing the old studio before the new one can author recipes on 2026-12-01. Each stage records its decisions when it lands. The old studio is available for reference on `archive/guide-studio-classic` until stage 14 restores authoring and deletes the branch.

- **A separate program, never in the signed bundle.** The developer runs [`cmd/guide-studio`](reference.md#cmdguide-studio) from a clone with `-tags studio`. The configuration app's build passes `-tags=` to override any tags in `GOFLAGS`. The studio-only parts of the guide window and its host also compile only with the `studio` tag, following [ADR 4](architecture/0004-compile-development-isolation-in-with-a-build-tag-not-a-runtime-switch.md). Tests check the source files each build selects, the app's linked packages, and which markers appear in each executable. Putting authoring inside the app would ship authoring tools alongside the code that users run on provider pages.
- **Drafts live outside the clone.** The studio saves drafts in a per-user store, keyed by site and guide name, so they survive a restart or the removal of a worktree. Only the user can read the store. It is separate from the broker's state. [ADR 6](architecture/0006-keep-guide-drafts-in-a-per-user-store-outside-checkouts.md) records the decision. [Stage 2 of the Guide studio roadmap](../design/guide-studio/roadmap.md#stage-2-open-or-start-a-guide) describes what the studio keeps.
- **Drafts use the published recipe format.** The studio opens incomplete recipes, shows their failures, and runs the parts that pass the check. A separate format would require authors and their tools to learn two formats and convert between them. The configuration app keeps strict parsing. [ADR 9](architecture/0009-use-the-guide-recipe-format-for-studio-drafts.md) records the decision.
- **One window hosts a fresh guide on each open.** The fixed-width left column serves Home and the work panel through one router. Only its own main frame can call that router. On the right, each open creates the configuration app's guide views and a fresh non-persistent data store. Leaving the site releases those views. The studio window and left column compile only with `-tags studio`. The provider's page has no message handler. Two windows lost: the author's eyes crossed windows for every result. A copy of the guide's page checks in a studio class lost too: two copies would drift. [ADR 7](architecture/0007-host-the-guide-studio-and-a-fresh-guide-for-each-open-in-one-window.md) records the decision. See [stage 3 of the Guide studio roadmap](../design/guide-studio/roadmap.md#stage-3-open-the-site).
- **A recipe names where the work starts.** Drafts and plays use the recipe’s opening address with test values, or the site root when that address cannot be used. Play starts a fresh progress record in the open session. In both builds, the shared strip offers **Open the token page** when it knows the next step is there. It uses a link below advice when the reader may need to finish signing in or stay on a token result. A second click in the strip’s button position must not take the reader away from a token that appears once.
- **The studio shows the address above the page.** The native bar is outside the page’s document. The left column receives a document number instead of the address, and the studio window does not restore its fields. A field in the guide strip would put studio UI into the configuration app. A third web view would need its own files and bridge. The bar does not block a page that takes keyboard focus: a mouse or key guard would guess who asked for focus, including for assistive software. See [the stage 9a design](../openspec/changes/add-studio-start-page/design.md).

  The untagged `guide_open_window` lets the caller choose the window class. The shared class provides `presentContent:`, `layoutViewsInRect:`, `pageAddressDidChange:`, `dismiss`, `finishClosing`, and `closeViews` for hosting and lifecycle. `pageDocumentDidActivate` reports that a document is active. `pageUserScripts` returns scripts before the page view is created and receives no configuration. These hooks hand over no page check.

  The tagged subclass can still reach the live page view through `page`. The studio's page checks and no-handler rule rely on review and on `TestThePageFindsNothingOfTheStudio`. That test checks what the provider's page world sees. Review also checks for handlers in other worlds and evaluations that bypass the shared checks.
- **The page scrubs; Go checks before writing.** The guide’s isolated content world serializes the rendered page, replaces sensitive values, and returns scrubbed HTML and metadata. Sending raw HTML to Go for scrubbing would expose it outside the page process. Trusting only the page would let a missed value from the provider’s DOM reach disk. Go checks capture fields, flow entries, and new drafts and refuses the write on a finding. The site owns the flow, so capture does not depend on having a draft. [ADR 8](architecture/0008-scrub-captured-pages-before-they-leave-webkit.md) records the decision. See [Capture pages](../design/guide-studio/roadmap.md#stage-4-capture-pages).
- **The guide's host judges the page.** The studio uses the same host's readings and condition results as the strip. A separate page call uses the same matcher to count elements and name them. It scrubs names in the page, and Go checks them again before display. A second engine lost because it could disagree with the guide the author is testing. The play keeps its place by step ID in the open work window. [ADR 10](architecture/0010-judge-a-page-with-the-guide-s-own-host-and-matcher.md) records the decision. See [Play a guide](../design/guide-studio/roadmap.md#stage-8-play-a-guide).
- **The studio selects stable identifiers on the live page.** The page proposes and counts selectors in [D17's order](../design/guide-studio/roadmap.md), and Go checks them before taking the first safe match. Choosing labels by what matched on saved pages would depend on the page's wording and could miss what its live form submits. [ADR 11](architecture/0011-select-recipe-elements-by-stable-identifiers-on-the-live-page.md) records the decision.
- **A repair patches only the edited parts of the draft.** The repair replaces the selector everywhere the step uses it, and keeps every other byte. Re-encoding the recipe would rewrite the author's layout and could change unfinished parts. [ADR 12](architecture/0012-patch-only-the-edited-parts-of-a-draft-recipe.md) records the decision.
- **The checkout gets checked copies on the author's action.** The studio writes recipes and captures into the Git-ignored `.studio/` work area. Another program can edit the recipe there, and the author chooses when to take it in. A repair also updates a recipe the author wrote out, as long as that copy still matches the draft before the repair. A link into the store would let the other program write past the check. Keeping drafts in the checkout would lose them when a worktree is removed. Captures out replaces the whole directory so an earlier copy cannot survive a new refusal.
- **The recipe check reads each JSON string separately.** The studio checks decoded keys and values, and also checks numbers for personal values. Only the schema's fixed members are exempt from the credential-member rule. Applying the document check to the whole recipe would mistake valid recipe members for credential fields. Skipping the check for written guides would let a guide file carry a personal value that the session already knows into the handoff.

## A development build runs the app in isolation

A developer who changes the configuration app needs to walk setup end to end without touching the broker they use. Run from a clone as is, the app would use the account's state directory, the running daemon, and, with a signed build's values, the launch agent and the Keychain. [`tools/dev-config-app.mjs`](reference.md#toolsdev-config-appmjs) runs a development build of the app and the daemon instead.

- **A build tag, not a runtime switch.** A development build is one built with the Go tag `brokerdev`. It takes its state directory only from `AGENT_CREDENTIALS_BROKER_DEV_STATE` and exits 78 at its first use of the state directory when that is not an absolute path, so it never falls back to the account's directory. A shipped build has none of this code and ignores the variable. An environment variable that every build honored lost: any process that sets a signed program's environment, such as a harness or an agent shell, could point it at another `config.json` and socket. A path baked in with `-ldflags -X` lost too: the variable and its branch would ship in every binary, inert only while the value stays empty. The configuration app's build passes `-tags=`. The daemon's build passes no tag and only stays untagged if its environment sets none. [ADR 4](architecture/0004-compile-development-isolation-in-with-a-build-tag-not-a-runtime-switch.md) records the decision.
- **Every program follows `StateDir`.** The daemon, its commands, and the app take the state directory from `daemon.StateDir`, which returns the isolated directory in a development build, so no entry point needs its own switch.
- **No installation and no Keychain.** In a development build the app resolves no `PREFIX`, bundle ID, access group, or `launchctl`, so **Start** refuses before it writes or runs anything, and detection reports the Keychain unavailable. Each Keychain entry point refuses before it reaches the Security framework, for the daemon's Keychain isles and the Keychain commands too. Store programs keep the account's home: Keeper Commander's login lives there, and a developer who picks a store uses their own access.
- **The state directory lives under the temporary directory.** A Unix socket path holds at most 104 bytes on macOS (`sun_path` in `<sys/un.h>`), and a deep worktree passes that, so the runner keeps only the builds in the clone and the state in `TMPDIR`, named for the clone.
- **The pair stops with the runner.** The runner gives each program a pipe as standard input and never writes to it; a development build stops when it closes. The pipe closes however the runner ends, including `SIGKILL`, so the isolated daemon locks its isles and stops instead of outliving it.

## Private input travels sealed

A phone unlock sends a secret, a share link or a token, through OpenChamber. Work Status seals it before it leaves the page: it encrypts 1 to 4,096 UTF-8 bytes with a fresh AES-256-GCM key and a 12-byte nonce, and wraps the key with the daemon's RSA-2048 public key using OAEP and SHA-256. Only the wrapped key, the nonce, and the authenticated ciphertext pass through the host and the extension service. The page clears the input field and overwrites its key and input bytes. The daemon clears the unwrapped key and the plaintext after use.

Each store checks the decrypted input's form before it makes a request. The Keeper helper redeems a link with in-memory storage and returns only the mapped fields over a private pipe. The page never receives store values.

The OpenChamber host delivers both the page and the public key, so the host is trusted. Use an authenticated, secure connection to it. Work Status and the configuration app are the only places that take unlock input. The app seals the input in Go with the same scheme before it writes to the socket, and clears its copy after sending. A chat would put the secret in front of the agent and in the session history.

The service uses the Go clients' [directory rule](reference.md#files) before each connection. Checking before both the key request and submission prevents an unsafe socket directory from supplying its own key or receiving an unlock. An absent default directory still permits first startup.

## One check for config.json

The daemon, the CLI, and the configuration app link one package for configuration. It reads, checks, and saves `config.json` in the caller's process, so every program applies the same rules and the daemon accepts exactly the files that `config-check` accepts. A save replaces the file only after the check and only if the file is unchanged since the program read it. [ADR 2](architecture/0002-check-configuration-in-one-package-that-every-program-links.md) records the alternatives.

`config-check` reports every failure, not just the first, so one run shows all that needs fixing. The check runs in tiers, the parse, the schema, and the relations between settings, and stops after a tier that fails, because a later rule on a malformed value reports only noise. The daemon's `status` reply carries every failure, and Work Status and the configuration app show each one.

Each failure names its rule and the path of keys to the setting. A path may hold any key from the file, including an unknown one, and never a value. This narrows the earlier rule that every diagnostic is a constant string. The owner approved it on 2026-11-30: a misspelled key is the commonest unknown key, and the user must see which one it is. A user who writes a secret as a key sees it in their own output. [ADR 3](architecture/0003-diagnostics-name-configuration-keys-and-never-values.md) records the decision.

## Route by operation, never by retry

Each operation selects its credential before the call, from configuration. A denial ends the operation. The broker never tries a second, broader token to make a failed call succeed, because the fallback would make every grant as wide as the widest token.

Every GitHub route is one entry of `githubIdentities`, with the same keys and rules ([ADR 5](architecture/0005-use-one-github-route-shape-with-a-per-route-classic-token.md)). One shape means one grant rule and one set of checks for the broker, its documentation, and any program that writes `config.json`. A grant names its owner, `OWNER/REPO` or `OWNER/*`, so one route can serve its login's repositories and an organization's when its token can reach both. The token's own resource owner and permissions still decide what GitHub allows.

This rule gives each route's two GitHub tokens distinct jobs:

- The **fine-grained token**, `credential`, does daily work in the route's granted repositories: Git over HTTPS and `gh`, including gist REST requests through `gh`. Outside the grants, the daemon uses it for one read, [an Actions job log](#job-logs-use-the-daily-token), and never releases it there.
- The optional **classic token**, `upstreamCredential`, does work that the fine-grained token cannot. GitHub does not let a fine-grained token [contribute to a public repository](https://docs.github.com/en/authentication/keeping-your-account-and-data-secure/managing-your-personal-access-tokens#fine-grained-personal-access-tokens-limitations) where its user is not a member, so any login may need one. The classic token posts as the route's login. It requires `public_repo`, accepts `notifications`, and accepts `gist` only when the route has the gist grant. A repository that the route itself grants always goes through the daily token, so the classic token never stands in for it.

A route holds at most one classic token, which serves both its upstream writes and, with the gist grant, gist Git. A user never needs two classic tokens for one route. Any route's classic token could write to a public repository, so the target cannot choose the account that posts: with several routes, `gh-agent upstream` needs `--route NAME`, and `identity` needs a route name.

An OAuth App token is not a substitute for the classic token. Some organizations block OAuth Apps by policy.

The [repository lists](reference.md#githubidentities) keep a fixed remote `HEAD` check separate from operations that hand tokens to callers.

The [gist grant](reference.md#githubidentities) opts one route into Git authentication for `gist.github.com` and releases only that route's classic token. Git can omit the path, so the host grant cannot identify a gist or check its owner. GitHub enforces ownership and write permission. A refusal never selects a different token, and the gist host never receives a daily token.

On 2026-11-27 the owner chose to let Git use the classic token to publish binary files to owned gists. This opt-in weakens the earlier **never the token** decision for the classic token. Any process that can reach the broker socket can request it under the gist grant. Once returned, the classic token can be used for whatever its GitHub scopes allow, not just for gists.

A fine-grained token cannot serve gist Git. On 2026-11-30 a live test with throwaway secret gists of a personal account measured the fine-grained path:

- A fine-grained daily token with Gists write created a gist (`201`) and deleted one (`204`) over REST through the route's wrapped `gh`.
- GitHub refused that token's Git push to the same gist with `404 Repository not found`, both with the route's `login` and with `x-access-token` as the user name. Git sent no credential erase, so GitHub accepted the credential and refused the push.
- Secret gists clone anonymously, so an authenticated Git read through the grant adds nothing.
- An Enterprise Managed User account gets `403 Gists are unavailable for Enterprise Managed Users` for any token: such an account has no gists at all.

GitHub documents the fine-grained Gists permission for [REST endpoints only](https://docs.github.com/en/rest/authentication/permissions-required-for-fine-grained-personal-access-tokens#user-permissions-for-gists), and the test matches that. A daily-token gist Git grant would release a token that cannot push, so the broker has none. This measurement supersedes the earlier record of 2026-11-27, one refusal with no status or message recorded.

Before returning the classic token for a gist, the broker checks its classic PAT format and asks GitHub to confirm the route's login and the token's scopes. It checks each request instead of caching the result, and the credential's isle must renew before the new grant can use an existing binding.

[Credential roles](reference.md#credential-roles) keep classic tokens, signing passphrases, and App keys out of other roles. Comparing names and locators catches aliases without an unlock. GitHub routes can share a daily token only for the same login. A repository's owner can be an organization rather than the authenticated user, so matching owners is not the right test. GitHub and Bitbucket never share a binding, even if one person owns both accounts.

The matrix applies to a shared name or locator. `Account` means same-provider account sharing: routes with the same login, or Bitbucket Git and read for the same account. `Key` means that routes that name the same signing credential and key pair share that signer. `Self` means one role instance, with no sharing between distinct instances: a route's classic token is its own and conflicts with another route's classic token. The gist grant uses the route's classic-token role, not a second binding.

| Role | GH route | GH upstream | App key | BB Git | BB read | Signer |
| --- | --- | --- | --- | --- | --- | --- |
| GH route | Account | No | No | No | No | No |
| GH upstream | No | Self | No | No | No | No |
| App key | No | No | Self | No | No | No |
| BB Git | No | No | No | Self | Account | No |
| BB read | No | No | No | Account | Self | No |
| Signer | No | No | No | No | No | Key |

An App installation token is not a store binding. The daemon mints it from the App key for one installation and permission set. The matrix does not compare secret bytes from different locators. The one exception is a route's classic token and the same route's daily token: at unlock, the broker rejects equal values when both are available, once per route. If you put the same provider secret in two distinct store fields, configure them as one role rather than relying on duplicate detection.

The role tests exercise conflicting names and locator aliases in Keeper, 1Password, and Keychain, plus allowed GitHub and Bitbucket sharing. The checkout fixtures exercise the shared work signer. The two-isle tests exercise locator, account, and purpose changes, including a previously minted App token.

Unifying the GitHub routes changed four earlier rules. The owner approved each, on the condition that a user never needs two classic tokens for one route:

- **Any route may grant any owner and use wildcards** (2026-11-29). The unnamed `githubIdentity` route allowed only exact repositories of its own login. That ban came with the first commit and had no recorded reason, and a named route could already grant `OWNER/*`. One route shape needs one grant rule.
- **The classic token belongs to a route** (2026-11-29). The `githubUpstream` token always acted as the unnamed route's login, so a second account could not post upstream. The two tokens keep distinct jobs within each route, and the equal-value check compares each classic token with its own route's daily token.
- **The daily-token gist grant goes** (2026-11-30). Identity gist grants had stayed for compatibility. The measurement above shows that they cannot push, so the gist grant now releases only the route's classic token.
- **Each route names its own signer, and the personal signer goes** (2026-11-30). The top-level `gitSigningCredential` and `gitSigningKey` signed only for the removed unnamed route. This removes the rule that a work route cannot share the personal key or its credential: routes that name the same pair share one signer, and a pair is otherwise distinct.

## GitHub App tokens are minted, not stored

An App route loads the App's private key into the lease and mints short-lived installation tokens from it. The key never leaves the daemon. Each token is limited to the route's repositories and to one permission set. The `default` set serves plain Git and `gh` in the App's checkouts. A named set, such as one with `workflows: write`, mints a token for one command and asks GitHub to revoke it when that command ends.

Lock, expiry, a renewal that changes an App's scope, and a graceful daemon exit ask GitHub to revoke the affected unexpired App tokens. Revocation runs in the background, so a lock does not wait for GitHub. Stored personal access tokens and API tokens have no such call: a lock clears them from memory, and a copy stays valid until it expires or you revoke it.

An App's exact repository takes precedence over a GitHub route's wildcard for Git credentials and `gh`. If the App's isle is locked or minting fails, the request stops without using the wildcard route. An exact route grant or another App cannot overlap an App's repository, so no repository has two exact owners.

## Public reads are anonymous

[`gh-agent public`](reference.md#gh-agent-public) calls GitHub's REST API without a credential. It does not contact the daemon or read `config.json`. GitHub answers an anonymous request for a private repository the same way it answers for a missing repository, so the command needs no separate visibility check.

The real `gh` uses GraphQL for views and lists, and GraphQL requires authentication. With no token in the environment, `gh` can look for a stored login. Lending the daily token instead would let callers get a credential for a repository that the owner did not grant.

The separate command keeps [anonymous reads and approved writes](setup.md#allow-upstream-posts) under different permission rules. The command follows no redirect and never retries, even when GitHub reports a spent rate limit.

`pr checks` reads a pull request's CI from three sources, because none is complete alone. A workflow run that waits for a maintainer's approval has no jobs and creates no check run. GitHub's combined status is `pending` when the commit has no status at all. An app can add check runs that pass while no workflow ran. The command therefore omits GitHub's combined state and computes one `conclusion` from the items. It claims `success` only when every item passed and at least one is a status or an Actions run. A completed conclusion that it does not know counts as `failure`, so a new value never reads as a pass.

`--watch` repeats the snapshot on a fixed schedule: 180 seconds, at most 10 rounds of four requests. That is 40 of the 60 anonymous requests per hour per IP address, which leaves room for other reads. The interval and rounds are fixed, like every other part of the form, so a permission rule can allow the command as a pattern and a caller cannot spend the limit faster. The watch stops before a round that the remaining limit cannot pay for, so every snapshot it prints is complete. A repeated round is polling, not a retry: a refused request ends the command.

## Job logs use the daily token

GitHub refuses an anonymous request for an Actions job log, even in a public repository, so `gh-agent upstream run log` needs a credential. A fine-grained token reads any public repository but cannot write where its user is not a member, so the route's daily token serves this read, and the classic token stays limited to writes. The daemon checks anonymously that the repository is public, sends the token only to `api.github.com`, and follows GitHub's redirect to the signed download address without a credential. It returns only the end of the log, never the token. The command sits under `gh-agent upstream` so that the host's approval covers every use of a credential against another owner's repository. The owner approved this use of the daily token on 2026-12-01.

## An unlock is not an approval

An unlock makes credentials available for a period. It says nothing about any single action. Routine work in your own granted repositories needs no further click.

A write to another owner's repository reaches other people, so it gets its own approval. The shell permission prompt shows the literal command. `gh-agent upstream` takes the repository, the title or number, and the body inline and accepts no file, so what the person reads is what the broker sends.

That approval belongs to the host, not to the daemon, which cannot tell an approved caller from any other process. In OpenChamber, safety net mode sends permission prompts to a classifier that can answer them; the owner who wants to see every upstream prompt selects **Ask every time**.

## A write happens once

An upstream create, comment, or review reply sends one POST request. An edit, a close, or a reopen sends one PATCH, and a comment change one PATCH or DELETE, after the broker reads the target and confirms that the route's login authored it and, for a comment, that it belongs to the named repository. GitHub may allow other edits, so provider permission alone does not prove authorship.

GitHub's REST API cannot change a pull request's draft state, so `pr draft` and `pr ready` send one GraphQL mutation after the same REST read. GraphQL answers HTTP 200 even when a mutation fails, so the broker requires an empty error list and the asked state in the response. A pull request already in the asked state gets no write.

The broker follows no redirect and never retries a write. It confirms the actor before the write and the URL and author after it. For an edit, it also requires the response to contain the intended item number and each field exactly as sent. If the broker cannot confirm the outcome, it tells the caller to check the target before another attempt. A retry could post twice or overwrite an intervening edit.

For `gh` and `bkt`, the broker starts the real CLI at most once. The CLI owns its provider requests, its result, and its exit code.

## Agent shells route granted checkouts by default

An OpenCode shell served by OpenChamber uses the broker for every remote whose fetch and push URLs are all granted, in a checkout at any path. Routing by default means no per-checkout setup step that an agent or a person can forget. Only the shell's environment names the route's include file, so your terminal and your Git configuration stay unchanged.

In a routed GitHub checkout, a public upstream fetch uses the fork route's lease. Git asks the broker before connecting, even though GitHub needs no token for the read. The daemon checks the fork grant in its active configuration and the current lease binding; it returns only an authorization decision. A locked isle, an ambiguous route or an unreachable broker stops the fetch. Git never borrows the classic token, the fork's daily credential or a desktop credential for a public read. [What a route sets](#what-a-route-sets) explains the Git settings.

The OpenCode plugin checks the saved route before each shell. If the route is missing or stale, the plugin runs the installed Go broker directly. This lets a running plugin use a replacement broker without launching a second JavaScript runtime. The builder and `checkout-route show` use the same local grants and Git settings. Neither needs a running daemon or a credential.

The route builder checks that the Git the shell resolves on `PATH` supports proactive authentication. Git 2.46 added both that setting and the empty-value reset of a remote's URL list, so one capability proves both. The cache records the path and executable stamp, so an upgrade at the same path refreshes a cached refusal. In supported POSIX shells, a startup file that changes which Git would run stops the command. Plain Git runs directly, without a broker process in front of it.

That check, and the removal of `gh` and `bkt` startup functions, must run in the command's own shell after its startup files. The plugin therefore adds one line that sources `bin/routed-shell.sh`, because the host shows the rewritten command and inline checks would bury it. Running the file as a script could not change the calling shell's functions or `PATH`. The plugin passes its values in the environment because `dash` ignores arguments to `.`. The line names the stable command path, the same one as the wrappers that the file checks, so pruning an older build does not remove the file from a plugin that still runs from that build.

A route follows the Git common directory, so a linked worktree takes the route of its original repository wherever the worktree lives. An exclusion follows the same directory and survives edits to `config.json` and to the remotes.

An invalid configuration edit keeps the saved route, whichever build wrote it, until the file validates. A saved route holds only the settings in [What a route sets](#what-a-route-sets), so reusing it is safe.

A locked lease does not switch a routed checkout to desktop credentials. Git stops and the person unlocks. A silent switch would send work through an identity that nobody chose for it.

A checkout has one signer. If its granted remotes resolve to different signers, counting no signer as one, the broker refuses those remotes and signs with a refused key instead of picking one. Fetch, push, and signed commits then fail with a message that names the remotes. An unsigned commit reaches no credential and stays local. An App route counts as its own signer even though it turns signing off, so an App remote and any other granted remote cannot share a checkout. Excluding the checkout restores its own configuration.

The `gh` and `bkt` wrappers choose the credential from the named target or from the checkout's single routed repository on that host. A named target is every repository that the command's arguments name, not only `--repo`: a repository argument, a URL, or a REST endpoint path. A command that uses several repositories runs only if one credential grants them all. The wrappers never fall back to the checkout's repository for a target that they cannot read. They read arguments with per-command tables, because only the CLI's own flag definitions tell a repository argument from a flag's value, a branch, or a path. They isolate each CLI's configuration and its global Git configuration path. Commands such as `gh repo set-default` can still write the checkout's own Git configuration. The wrappers are not a sandbox for commands that CLI aliases expand to or for code that extensions run.

The private global Git configuration also keeps a user's HTTPS-to-SSH rewrite from sending the CLI's clones and fetches to their own SSH key. `gh` runs fetch, pull, push, and clone with a reset of Git's helper list and its own helper, which answers with the token that the wrapper selected ([cli/cli `git/client.go`](https://github.com/cli/cli/blob/trunk/git/client.go)). `bkt` adds no helper, so its launcher supplies the reset and the broker helper in Git's environment. An explicit App command checks Git support before requesting its token.

Both wrappers resolve their launch links before naming the credential helper. The helper starts as the broker, not as a provider wrapper, whether the executable is beside the links or inside the app bundle.

When Git itself calls the `gh` wrapper as `gh auth git-credential`, the wrapper serves Git's request directly through the broker helper, even from an unrouted clone. The real `gh` helper would use its supplied token without checking the request against the broker's repository grants. The wrapper instead checks Git's target and ignores the checkout and the CLI's target flags and environment.

## What a route sets

Each granted remote's URL lists become an alias that `url.<URL>.insteadOf` rewrites to the canonical HTTPS URL. Git applies one rewrite per URL, so a user's HTTPS-to-SSH rule cannot rewrite the alias again, and the URL carries no user name or password. For each granted URL, an empty `credential.<URL>.helper` clears the helpers that Git collected from system and global configuration, such as Apple Git's `osxkeychain` and the helper that `gh auth setup-git` writes. The broker helper follows, with `useHttpPath` so that it sees the repository. On a denial it answers `quit=true`, which stops Git before another helper or a prompt. `http.<URL>.proactiveAuth` set to `basic` makes Git ask the helper before it connects, so libcurl does not send a matching `~/.netrc` entry first.

Git children of `gh` use the helper that `gh` adds, with the selected token. Git children of `bkt` and explicit App Git reset the helper list and use the broker helper. App Git also turns SSH off and rewrites the SSH forms of its granted remotes to HTTPS.

A shell routed to the route with the gist grant sets `http.https://gist.github.com/.proactiveAuth` to `basic` in its environment, outside the checkout include. Shells routed to other routes do not. A tool can then reset the helpers and select `!gh auth git-credential` for a push from a temporary clone. Git asks the broker before libcurl can send a netrc credential. The shell setting does not change the clone's remotes or select a helper.

Everything else in Git configuration applies as configured. [Non-goals](non-goals.md) lists what the broker leaves alone.

## Signing uses a private SSH agent

Each signing key stays on the Mac, and only its passphrase is in the store. Git names the public key that it needs, and the daemon selects the signer by that path. At the first signature after the isle unlocks, the daemon starts a private `ssh-agent` with just that key and adds the key with a lifetime that ends at the isle's deadline.

The agents are separate from the desktop SSH agent and from each other. Each route names its own signing pair or none. Routes that name the same pair share one signer. A signing credential cannot name two keys, and a key cannot use two credentials. Locking, renewing, or expiring an isle stops only the agents whose passphrases it holds. If the daemon is killed before it can clean up, each key's lifetime still ends at its isle's deadline.

## An install never overwrites a running binary

Each install builds the extension in a directory of its own, even when the package version has not changed. One link gives your terminal and new routes a stable command path. The service starts the daemon from its own release directory. Overwriting a signed executable in place can kill a macOS process that is still using it.

OpenChamber stores the folder behind the link, so a later build needs an explicit reinstall in OpenChamber. Installation does not prune earlier directories: OpenChamber and the daemon may still use them. Pruning follows activation.

The running daemon reports an unsupported socket operation with HTTP 501. Clients also recognize the fixed HTTP 200 errors that older daemons returned for unknown endpoints or commands. This lets supported operations continue across builds and ties the restart message to the daemon that actually received the request. No version probe, replay, or credential fallback follows the refusal.

Git helpers, provider wrappers, GitHub App commands, and the signing client require the daemon to confirm the credential policy on the same socket reply before using a successful result. The header records which selection rules the daemon implements. A correctly shaped reply alone cannot distinguish, for example, the daily token an older daemon gave to Git for a gist from the verified classic token the current policy requires. Change the policy version whenever a successful reply could be mistaken for one produced under different credential rules. Requests from older clients can omit the header.

## Known limits

- The broker runs only on macOS. It routes checkouts only for `github.com` and Bitbucket Cloud. Gist Git access uses an explicit helper, not a checkout route.
- With a signed build, `keychain-set` run from a shell started by OpenChamber or OpenCode can fail to add an item with **The Keychain store could not read this isle.**; the cause is not yet established. Replacing an existing item is therefore tested only against a stub. A failed replacement leaves the old value in place.
- Routing applies only in OpenCode shells served by OpenChamber. Git in a command that reaches another checkout with `cd` or `git -C` does not get that checkout's route. Start a shell in the target checkout.
- The shell hook removes `gh` and `bkt` startup functions and checks the selected Git after startup only in `sh`, `bash`, `zsh`, `dash`, and `ksh`. In other shells, neither routed Git nor `gh` and `bkt` check which Git runs.
- A plain `git clone` from an agent shell uses the user's normal Git helpers, even for a granted URL, including the desktop keychain helper. The new clone has no route until an agent shell starts inside it.
- Lock and expiry stop new operations. A CLI that is already running keeps the token that it received.
- If the daemon is killed with SIGKILL or the Mac loses power, no App token is revoked. Each expires on GitHub's schedule, within an hour.
- `tools/check-shell-routes.mjs` does not check which signer is in effect.
- A `gh api graphql` query, or another endpoint outside `repos/OWNER/REPO`, runs with the base repository's credential whatever repository it reaches.
- A repository that a CLI picks without naming it in its arguments is not checked: the head fork that `gh pr checkout` can fetch, and the Git remote that `bkt` 0.41 reads from the working directory to fill an omitted workspace or repository.
