# About the design

This document explains why the broker works the way it does: each decision, its reason, and the alternatives that lost. Read it before you change how a credential is loaded, selected, or used. The [README](../README.md#what-it-protects) states what the broker protects and what it does not.

## The problem

An agent that pushes commits and opens pull requests needs credentials many times an hour. A password manager that asks for a desktop approval each time makes remote work impossible: the person is on a phone, and the prompt is on the Mac. Tokens saved to disk remove the prompt, but they stay available to every process at all times, and agents tend to find and use whatever credentials the machine has.

The broker sits between the two. One deliberate unlock makes a chosen set of credentials available in memory, for named operations, until a fixed deadline. The goal is guardrails for agents: an agent uses the credentials that the owner chose for agent work, with the scopes that the owner gave them, and has no reason to reach for the owner's personal ones.

## What a caller can get during a lease

The daemon listens on a Unix socket that is private to your macOS user. It does not authenticate callers. It cannot tell an agent's Git from any other process that runs as you, and a check that pretended to would be a false comfort. What protects a credential is therefore what the socket will give out for it:

| Credential | What a caller can get |
| --- | --- |
| GitHub token for your own account | The token, for a repository in `githubIdentity.gitCredentialRepositories`. The result of an identity check or a remote `HEAD` read. |
| GitHub token of a named identity | The token, for a repository in that identity's `gitCredentialRepositories`. The result of an identity check or a remote `HEAD` read. |
| Classic GitHub token for upstream posts | One issue, pull request, or comment in an allowed public repository per call. Never the token. |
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

One Keeper record with one custom field per credential meets it. On the Mac, Keeper Commander reads the record by UID. On the phone, a Keeper One-Time Share link carries the whole record, and the broker redeems the link as its first and only recipient.

The alternatives lost for these reasons:

- **One record per credential** allows separate sharing and rotation, but a phone cold start then needs one share per record. Fields in one record still rotate one at a time.
- **Keeper Secrets Manager** is the product built for machine access. It needs an extra license.
- **A dedicated Keeper user** needs a seat, and its login still depends on multi-factor or single sign-on policy.
- **Sending the master password** is ruled out, and it would not pass multi-factor login anyway.
- **A Self-Destruct share** deletes the source record when it expires. A One-Time Share only expires.
- **An encrypted bundle on disk**, opened by a secret from the phone, is a second copy of every credential to refresh at each rotation.

Two properties of this choice need care. First, a Keeper folder organizes records and limits nothing: Commander, logged in as you, can read your whole vault. The broker asks for one record and keeps only the mapped fields. Second, a share grants every field in the record, so the record must hold only credentials that you intend to unlock together.

A share returns a record UID that differs from the UID in the owner's vault, so the broker selects fields by label and does not filter a shared record by UID. Labels match exactly. A stray space belongs fixed in Keeper, not tolerated in the lookup, because a tolerant match could pick the wrong field. Notes in the record are for people, and the broker does not read them.

## The 1Password store

On the Mac, the desktop app can read mapped references in every vault the person can read, including Private. Its approval prompt is the guardrail. From a phone, a service account reads only the vaults granted to it, and 1Password does not let a service account read the built-in vaults. Each method uses its own access and never falls back to the other, so a reference that only one method can read fails under the other.

The SDK resolves only the mapped references. A missing, ambiguous, or empty value fails the whole unlock. The lease never holds the service account token: a short-lived worker process holds the SDK client for one unlock and exits after its reads. The token itself stays reusable until you rotate or revoke it, which is why it travels only through the sealed Work Status input.

A 1Password item share link cannot unlock an isle. The APIs can create such a link but give no supported way to redeem it, and scraping the browser viewer would depend on private behavior.

## The Keychain store

The data protection keychain limits access to the broker's signed access group. Each item also requires the isle's password, which lets the owner unlock from a phone without a macOS dialog on the Mac. The broker erases the password after reading the items, and only the item values enter the lease. The keychain keeps the items on the Mac that created them.

A separate keychain file would also give an isle its own password, but it depends on deprecated APIs. An ordinary item in the login keychain would be readable after login without the isle's password, so the broker could read it again after a restart without a new unlock.

Updating the value in place keeps the existing access control. Deleting and adding a replacement instead could lose the item if the add failed.
The CLI tests verify replacement with a stub and verify that a failed replacement leaves the old value intact. They do not verify replacement in the signed macOS Keychain.

The Keychain cannot offer an application password and Touch ID as alternatives on the same item. Instead, the optional Touch ID item holds the isle's password behind `userPresence`. After macOS confirms the user's presence, the broker uses the recovered password to read the same items. `userPresence` accepts Touch ID, a paired Apple Watch, or the Mac login password, and adding a fingerprint does not invalidate the saved password.

## Private input travels sealed

A phone unlock sends a secret, a share link or a token, through OpenChamber. Work Status seals it before it leaves the page: it encrypts 1 to 4,096 UTF-8 bytes with a fresh AES-256-GCM key and a 12-byte nonce, and wraps the key with the daemon's RSA-2048 public key using OAEP and SHA-256. Only the wrapped key, the nonce, and the authenticated ciphertext pass through the host and the extension service. The page clears the input field and overwrites its key and input bytes. The daemon clears the unwrapped key and the plaintext after use.

Each store checks the decrypted input's form before it makes a request. The Keeper helper redeems a link with in-memory storage and returns only the mapped fields over a private pipe. The page never receives store values.

The OpenChamber host delivers both the page and the public key, so the host is trusted. Use an authenticated, secure connection to it. Work Status is the only place that takes unlock input. A chat would put the secret in front of the agent and in the session history.

The service uses the Go clients' [directory rule](reference.md#files) before each connection. Checking before both the key request and submission prevents an unsafe socket directory from supplying its own key or receiving an unlock. An absent default directory still permits first startup.

## Route by operation, never by retry

Each operation selects its credential before the call, from configuration. A denial ends the operation. The broker never tries a second, broader token to make a failed call succeed, because the fallback would make every grant as wide as the widest token.

This rule gives the two GitHub tokens for your own account distinct jobs:

- The **fine-grained token** does daily work in your own repositories: Git over HTTPS and `gh`.
- The **classic token** does only what a fine-grained token cannot. GitHub does not let a fine-grained token contribute to a public repository where you are not a member. The upstream route accepts a classic token with `public_repo`, optionally with `notifications`, and refuses any other scope, so the token stays narrow.

An OAuth App token is not a substitute for the classic token. Some organizations block OAuth Apps by policy.

The [repository lists](reference.md#githubidentity) keep a fixed remote `HEAD` check separate from operations that hand tokens to callers.

[Credential roles](reference.md#credential-roles) keep upstream tokens, signing passphrases, and App keys out of other roles. Comparing names and locators catches aliases without an unlock. GitHub daily and named routes can share a token for the same login. A repository's owner can be an organization rather than the authenticated user, so matching owners is not the right test. GitHub and Bitbucket never share a binding, even if one person owns both accounts.

The matrix applies to a shared name or locator. `Account` means same-provider account sharing. `Key` means the same work signing credential and key pair. `Self` means one role instance, with no sharing between distinct instances.

| Role | GH daily | GH named | GH upstream | App key | BB Git | BB read | Personal signer | GH work signer | BB work signer |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| GH daily | Self | Account | No | No | No | No | No | No | No |
| GH named | Account | Account | No | No | No | No | No | No | No |
| GH upstream | No | No | Self | No | No | No | No | No | No |
| App key | No | No | No | Self | No | No | No | No | No |
| BB Git | No | No | No | No | Self | Account | No | No | No |
| BB read | No | No | No | No | Account | Self | No | No | No |
| Personal signer | No | No | No | No | No | No | Self | No | No |
| GH work signer | No | No | No | No | No | No | No | Key | Key |
| BB work signer | No | No | No | No | No | No | No | Key | Self |

An App installation token is not a store binding. The daemon mints it from the App key for one installation and permission set. The matrix does not compare secret bytes from different locators. The one existing exception is the upstream token and the daily token: the broker rejects equal values when both are available. If you put the same provider secret in two distinct store fields, configure them as one role rather than relying on duplicate detection.

The role tests exercise conflicting names and locator aliases in Keeper, 1Password, and Keychain, plus allowed GitHub and Bitbucket sharing. The checkout fixtures exercise the shared work signer. The two-isle tests exercise locator, account, and purpose changes, including a previously minted App token.

## GitHub App tokens are minted, not stored

An App route loads the App's private key into the lease and mints short-lived installation tokens from it. The key never leaves the daemon. Each token is limited to the route's repositories and to one permission set. The `default` set serves plain Git and `gh` in the App's checkouts. A named set, such as one with `workflows: write`, mints a token for one command and asks GitHub to revoke it when that command ends.

Lock, expiry, a renewal that changes an App's scope, and a graceful daemon exit ask GitHub to revoke the affected unexpired App tokens. Revocation runs in the background, so a lock does not wait for GitHub. Stored personal access tokens and API tokens have no such call: a lock clears them from memory, and a copy stays valid until it expires or you revoke it.

An App's exact repository takes precedence over a named identity's wildcard for Git credentials and `gh`. If the App's isle is locked or minting fails, the request stops without using the wildcard identity. An exact identity grant or another App cannot overlap an App's repository, so no repository has two exact owners.

## An unlock is not an approval

An unlock makes credentials available for a period. It says nothing about any single action. Routine work in your own granted repositories needs no further click.

A post to another owner's repository reaches other people, so it gets its own approval. The shell permission prompt shows the literal command. `gh-agent upstream` takes the repository, the title or number, and the body inline and accepts no file, so what the person reads is what the broker sends.

That approval belongs to the host, not to the daemon, which cannot tell an approved caller from any other process. In OpenChamber, safety net mode sends permission prompts to a classifier that can answer them, so a prompt that a person must see needs **Ask every time**.

## A write happens once

An upstream create or comment sends one POST request. The broker follows no redirect and never retries. It confirms the actor before the post and the URL and author after it. If it cannot confirm the outcome, it says so, and the person checks the target before another attempt. A retry after an uncertain write could post twice to someone else's repository.

For `gh` and `bkt`, the broker starts the real CLI at most once. The CLI owns its provider requests, its result, and its exit code.

## Agent shells route granted checkouts by default

An OpenCode shell served by OpenChamber uses the broker for every remote whose fetch and push URLs are all granted, in a checkout at any path. Routing by default means no per-checkout setup step that an agent or a person can forget. Only the shell's environment names the route's include file, so your terminal and your Git configuration stay unchanged.

The include file replaces only the granted remotes' URL lists. Git rewrites each alias to HTTPS once, so a global HTTPS-to-SSH rule cannot reapply. The [route settings](reference.md#checkout-routes) isolate the helper and headers for each granted URL. This keeps ordinary fetch and push working instead of refusing checkouts with inherited headers. Git can clear the header list but cannot clear just one header by name.

The route builder checks the Git that the shell resolves on `PATH`. It verifies proactive authentication support and checks the effective fetch and push URLs with that executable. The cache records the path and executable stamp. In supported POSIX shells, a startup file that changes which Git would run stops the command. Plain Git runs directly, without a broker process in front of it.

A route follows the Git common directory, so a linked worktree takes the route of its original repository wherever the worktree lives. An exclusion follows the same directory and survives edits to `config.json` and to the remotes.

An invalid configuration edit can retain a complete route from the same build. An earlier build's route could lack the current credential isolation, so the shell fails if the new build cannot replace it.

A locked lease does not switch a routed checkout to desktop credentials. Git stops and the person unlocks. A silent switch would send work through an identity that nobody chose for it.

A checkout has one signer. If its granted remotes resolve to different signers, counting no signer as one, the broker refuses those remotes and stops commits instead of picking one. An App route counts as its own signer even though it turns signing off, so an App remote and any other granted remote cannot share a checkout. Excluding the checkout restores its own configuration.

The `gh` and `bkt` wrappers choose the credential from the named target or from the checkout's single routed repository on that host. They isolate each CLI's configuration and its global Git configuration path. Commands such as `gh repo set-default` can still write the checkout's own Git configuration. The wrappers are not a sandbox for code that CLI aliases or extensions run.

The CLI wrappers check that Git on `PATH` matches the validated route before requesting the token. An explicit App command checks Git support before requesting its token. Only `gh` gets a private Git shim on `PATH`. The shim replaces the helper settings that `gh` adds with a reset and the broker helper. This prevents both the API token and a system helper from answering Git for a different URL. `bkt` does not add helper arguments, so its launcher supplies the reset and the broker helper in Git's environment.

Both wrappers resolve their launch links before naming the credential helper. The helper starts as the broker, not as a provider wrapper, whether the executable is beside the links or inside the app bundle.

The [auth status restriction](reference.md#gh-and-bkt) blocks explicit token display rather than blocking the status command or filtering the CLI's output. The short flag `-t` keeps its meaning on other commands, such as selecting an output template.

## Ambient authentication sources

The broker steers ordinary Git and provider CLI invocations for granted targets. It protects the chosen identity without removing normal Git features. Direct App Git also refuses a provider password anywhere in its effective Git configuration because Git can select a destination outside the named remotes. The tests use fixture values and loopback or stub endpoints.

| Source | Classification | Treatment, evidence, or exact limit |
| --- | --- | --- |
| Git helpers, caches, credential stores, and macOS keychain | Neutralized | Plain Git resets the helper only for routed URLs inside the routed Git directory and its linked worktrees. Git children of routed `gh`, routed `bkt`, and explicit App `gh` reset helpers even outside that directory. Explicit App Git uses the selected App helper. Loopback fixtures use a fake system helper and verify the credential on a granted clone and denial on an ungranted clone or fork fetch. |
| Plain Git outside the routed Git directory | Limit | Plain Git uses the normal helper chain for a URL without route settings. This includes a fresh `git clone` of a granted URL from an agent shell. The new clone has no checkout route until an agent shell starts inside it. Apple or Homebrew Git can supply `osxkeychain` through system Git config, so plain Git can consult the desktop keychain in these cases. |
| Git `http.extraHeader` at system, global, local, worktree, and `GIT_CONFIG_COUNT` scopes | Neutralized | The checkout route appends its reset after inherited indexed entries, at the canonical HTTPS URL with and without `.git`. Explicit App Git also resets GitHub URL selectors. The HTTPS fixture checks global and local headers, fetch and push, URL variants, and App `gh`. |
| `GIT_CONFIG_PARAMETERS` from a parent Git process | Limit | Git reads this serialized `-c` configuration after `GIT_CONFIG_COUNT`. A matching header can override the checkout route's reset. In plain routed Git and `bkt` Git children, a later `credential.helper` entry can also extend or replace the helper list. Git sends `store` to every effective helper, so an appended helper can receive a broker credential it did not supply. Explicit App commands remove the inherited variable. |
| Git's `~/.netrc` | Limit | For routed URLs and explicit App Git, proactive Basic obtains the broker credential before libcurl's netrc lookup. Real Git tests cover `machine` and `default` entries in those cases. An ordinary CLI child using a URL outside the route may have no proactive-auth setting for that URL. Then libcurl can use a matching netrc entry before any Git helper. The daemon's fixed `remote-head` uses no user home or inherited Git config. |
| HTTP user info in fully granted named remotes and rewrites | Neutralized | The route writes credential-free canonical HTTPS aliases. The direct and `insteadOf` fixture verifies fetch and push URLs and redacted route output. |
| HTTP username and password in direct App Git | Refused | The launcher checks URLs Git resolves from named and legacy remotes, the current fetch default, branch destinations, `remote.pushDefault`, and arguments. It refuses passwords on granted targets, ambiguous password-bearing `github.com` targets, and passwords in URL arguments or their rewrites. It also scans every key and value in Git's merged configuration listing for password-bearing `github.com` URLs, including ungranted repositories, unrelated settings, and entries superseded by later values or resets. The scan alone does not refuse passwords for other hosts. The Git probes still catch URLs assembled by rewrites, URLs stored in legacy files, and URL arguments. Unrecognized global options and failed or unreadable probes also refuse, including when Git cannot report a listed remote's full URL lists. These rules apply even to local commands. The fixed diagnostic contains no URL. |
| URLs outside the direct App Git launch snapshot | Limit | The check uses separate offline Git queries. It cannot lock configuration between queries and the real command. A later edit or include, a subcommand that adds configuration (such as `clone -c`), or an alias, custom remote helper, submodule, or child Git that supplies a new URL can go beyond the snapshot. The broker compares the original reported URL without decoding separators. Git can hand the credential helper an already-decoded path, from which the helper cannot recover the URL's original boundaries. |
| HTTP username and password outside the built route | Limit | Plain Git and Git children of a provider CLI do not inspect transport URLs at launch. A literal URL supplied later, or a later rewrite that embeds a username and password, can authenticate without asking the broker helper. A named remote with a mix of granted and ungranted URLs does not get canonicalized. |
| `GIT_ASKPASS`, `SSH_ASKPASS`, `core.askPass`, and terminal prompts | Neutralized | Explicit App commands disable prompts. The routed helper tells Git to quit on denial instead of asking another program, including for internal fetches. The locked HTTPS fixture records that neither the inherited helper nor askpass ran. |
| `http.cookieFile` and `http.saveCookies` | Limit | A cookie with a domain and path that match the granted HTTPS URL can accompany the broker header. If the provider accepts that cookie for authentication, it can select that session. Other-domain cookie files keep working. The HTTPS fixture verifies broker authorization with a cookie file present. |
| `http.sslCert`, `http.sslKey`, and TLS environment equivalents | Limit | If a certificate applies to the granted URL and the origin requests and accepts it as an identity, it can identify the client separately from the broker token. The HTTPS fixture verifies broker authorization with a certificate and key configured. |
| Authenticated proxies and proxy TLS identity (`http.proxy`, `remote.NAME.proxy`, proxy environment variables, and `http.proxySSLCert` or `http.proxySSLKey`) | Limit | A normal CONNECT proxy authenticates the client to the proxy, not the origin. A proxy changes origin authentication only if it terminates TLS under a CA the client trusts and injects or replaces origin credentials. The HTTPS fixture records proxy authorization separately from the broker's origin header. |
| HTTP integrated authentication and redirects | Neutralized | The route uses proactive Basic, disables empty authentication, and does not follow redirects. The HTTPS fixture observes Basic authorization for routed and App requests. |
| `GH_TOKEN`, `GITHUB_TOKEN`, Enterprise equivalents, and `BKT_*` | Neutralized | The CLI launchers replace inherited values and supply the selected token and target. `TestProviderCLISelectsAndExecsOnce` and `TestGitHubAppRunScopesTokenToConnection` check the actual child environment. |
| Provider CLI config, context, and desktop keyring | Neutralized | The CLI gets private config and XDG paths plus an explicit token. `TestProviderCLISelectsAndExecsOnce` verifies separation from owner config and checkout-local edits. |
| CLI aliases, extensions, custom CLI executables, and deliberate auth flags | Limit | A configured alias, extension, or replacement executable can use its own credentials. An explicit authorization header can override CLI selection. The broker does not inspect requests made by custom code. |
| SSH remotes, `SSH_AUTH_SOCK`, `IdentityAgent`, and keys | Neutralized | Granted named remotes route to HTTPS, and explicit App Git disables SSH. Ungranted SSH remotes still use their own setup. Signing uses a separate broker agent. Checkout routing and signing tests verify both paths. |
| Git LFS netrc, custom endpoint, and alternate LFS transfer programs | Limit | [Git LFS checks netrc](https://github.com/git-lfs/git-lfs/blob/main/creds/netrc.go) before Git's helper. A matching entry for the LFS endpoint host can supply a different identity for objects. A custom LFS URL or transfer program can also select credentials outside the route. Otherwise LFS can use the broker helper. Tests send `OWNER/REPO.git/info/lfs` through Git's credential protocol and verify the repository grant and locked-isle behavior. They do not run a real LFS transfer. |
| Unsupported Git on `PATH` | Refused | The builder checks proactive authentication, config-defined hooks, and the generated fetch and push URLs. An older Git may handle remote URLs but lack the hook that prevents an unsigned commit in a mixed-signer checkout. The diagnostic points to the [Git requirement](setup.md#check-the-prerequisites). POSIX startup and CLI fixtures verify refusal before the command or token request. In other shells, or if a command changes `PATH` after startup, plain Git can use a different executable. |
| Git aliases, submodules, partial clones, and explicit Git overrides | Limit | Aliases and lazy fetches can use the route's normal Git settings. An alias or helper that names another executable or supplies its own URL or auth can select another identity. A submodule that fetches from a separate Git directory uses its own remotes until that checkout has a route. Fixtures verify an ordinary alias, recursive local submodule update, and broker authorization on a real lazy fetch. |
| Git tracing and OS trust | Limit | Tracing stays available. A caller who sets `GIT_TRACE_REDACT=0` along with curl tracing can expose authentication in diagnostics. Custom CAs, disabled TLS verification, and modified executables are explicit trust choices. The proxy fixture verifies that Git tracing reaches the real fetch. |
| Route cache and other checkouts | Limit | Edits only to a global or nested Git include, or to `config.worktree`, do not invalidate the saved route. A newly granted rewrite added only there can use the original Git settings until the route is rebuilt. Entering a different checkout does not load its route. Cache and worktree fixtures verify the scope. |

## Signing uses a private SSH agent

Each signing key stays on the Mac, and only its passphrase is in the store. Git names the public key that it needs, and the daemon selects the signer by that path. At the first signature after the isle unlocks, the daemon starts a private `ssh-agent` with just that key and adds the key with a lifetime that ends at the isle's deadline.

The agents are separate from the desktop SSH agent and from each other. Work routes can share one work signer but cannot share the personal key or its credential. Locking, renewing, or expiring an isle stops only the agents whose passphrases it holds. If the daemon is killed before it can clean up, each key's lifetime still ends at its isle's deadline.

## An install never overwrites a running binary

Each install builds the extension in a directory of its own, even when the package version has not changed. One link gives your terminal and new routes a stable command path. The service starts the daemon from its own release directory. Overwriting a signed executable in place can kill a macOS process that is still using it.

OpenChamber stores the folder behind the link, so a later build needs an explicit reinstall in OpenChamber. Installation does not prune earlier directories: OpenChamber and the daemon may still use them. Pruning follows activation.

## Known limits

- The broker runs only on macOS. It routes only `github.com` and Bitbucket Cloud.
- With a signed build, `keychain-set` run from a shell started by OpenChamber or OpenCode can fail to add an item with **The Keychain store could not read this isle.**; the cause is not yet established. Replacing an existing item is therefore tested only against a stub. A failed replacement leaves the old value in place.
- Routing applies only in OpenCode shells served by OpenChamber. Git in a command that reaches another checkout with `cd` or `git -C` does not get that checkout's route. Start a shell in the target checkout.
- The shell hook removes `gh` and `bkt` startup functions and checks the selected Git after startup only in `sh`, `bash`, `zsh`, `dash`, and `ksh`.
- Lock and expiry stop new operations. A CLI that is already running keeps the token that it received.
- If the daemon is killed with SIGKILL or the Mac loses power, no App token is revoked. Each expires on GitHub's schedule, within an hour.
- `tools/check-shell-routes.mjs` does not check which signer is in effect.
