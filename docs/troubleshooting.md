# Troubleshooting

Find the message that you see, then follow its row. Many messages from Git and from commands start with `agent-credentials-broker:`. The tables leave that prefix out. [Exit codes](reference.md#exit-codes) lists what each exit code means.

## Messages in Work Status

| Message | Cause | What to do |
| --- | --- | --- |
| **Broker unavailable** and **Check the extension’s service permission and that the broker is running on the Mac.** | Work Status cannot read the broker's state. | Reload the extension in **Settings → Extensions** and approve its permissions. Check that an `agent-credentials-broker serve` process runs. |
| **The broker socket directory must be owned by this user with mode 0700 and must not be a symbolic link.** | Work Status refused to connect. | Check the [state directory](reference.md#files) on the Mac. Use a real directory owned by your macOS user. If only its permissions are wrong, run `chmod 700 ~/.local/state/agent-credentials-broker`. |
| **No store in config.json.** | The file is valid but `stores` is empty. | To unlock, [configure an isle](setup.md#write-configjson). |
| **The broker is not set up.** | No `config.json` exists. | Select **Open configuration** and [run the first run](setup.md#set-up-in-the-configuration-app), or [write the file by hand](setup.md#write-configjson). |
| **This installation has no configuration app. Install a signed build to get it.** | The install is unsigned, so it has no app to open. | Install a signed build as [Keychain](setup.md#keychain) describes, or set up [by hand](setup.md#set-up-by-hand). |
| **The configuration app did not open.** | `open` could not find or start the app. | Check that `Agent Credentials Broker.app` is installed, such as in `~/Applications`, and open it from the Finder once. |
| **This command and the running broker are incompatible; restart the broker with the installed build.** | The running daemon does not support the command. | [Restart the broker](#restart-the-broker), then unlock the isle you need. |
| **Private input needs a secure OpenChamber connection.** | The page cannot encrypt the input. | Open OpenChamber over HTTPS. |
| **This input is too long.** | The input is over 4,096 UTF-8 bytes. Nothing was sent. | Check what you pasted. |
| **The action could not be confirmed. Check the current broker state.** | Work Status did not get a confirmation for the request. | Check the lease before you try again. If you submitted a share link, use a fresh one. |
| **Could not unlock the isle. Check the configuration and try again.** | The unlock failed without a specific configuration or store diagnostic. | Check the isle's settings and its state. If you submitted a share link, use a fresh one. |

### Restart the broker

A restart ends every lease.

- **OpenChamber:** Follow [Update the extension](setup.md#update-the-extension). If you already installed the new build, skip only the build and install step. Close **Work Status** and disable the old extension before stopping the daemon. Reinstall `current` in OpenChamber before reopening **Work Status**.
- **Standalone:** Stop the old `agent-credentials-broker serve` process on the Mac. Select **Start** in the configuration app.

Unlock the isle you need.

### Configuration

[`config-check`](reference.md#config-check) and Work Status show every failure as `RULE-ID PATH TEXT`, and the configuration app's home screen shows each path and text. Find the rule below and fix the setting at the path. You do not need to restart the daemon. An invalid edit does not end an existing lease.

| Rule | Text | What to do |
| --- | --- | --- |
| `config-open` | `cannot open broker config.json` | Check that [the file](reference.md#files) exists and that you can read it. |
| `account-home` | `cannot locate account home` | A signing key starts with `~/` and macOS did not report your home directory. Write the key as an absolute path, or check the account. |
| `invalid-config` | `invalid broker config.json` | Check that the file holds one JSON object and nothing after it. |
| `duplicate-key` | `config.json repeats an object key; remove the duplicate` | Remove the repeated key at the path. Only one value can stay. |
| `unknown-setting` | `config.json has an unknown setting` | Compare the key at the path with [config.json](reference.md#configjson) and remove keys not listed there. An older file with `githubIdentity`, `githubUpstream`, `gitSigningCredential`, `gitSigningKey`, or a route's `owner` needs rewriting: move each GitHub account to a route under [`githubIdentities`](reference.md#githubidentities), its classic token to that route's `upstreamCredential`, and its signer to that route's `signingCredential` and `signingKey`. Lock every isle before the edit, then unlock. |
| `setting-case` | `config.json uses a different case for a setting` | Write the key at the path with the spelling in [config.json](reference.md#configjson). |
| `stores-required` | `config.json needs a stores object` | Add `stores` at the top level. |
| `stores-object` | `stores and isles must be objects` | Use objects for `stores` and for each store's `isles`. |
| `unsupported-store` | `unsupported secret store type` | Use `keeper`, `onepassword`, or `keychain`. |
| `store-settings` | `invalid secret store settings` | Compare the setting at the path with the section for its [store](reference.md#stores). |
| `isles-required` | `a secret store needs at least one isle` | Add a named isle under `isles`, or remove the store. |
| `isle-name` | `invalid isle name` | Choose a non-empty name without slashes or control characters. |
| `lease-hours` | `leaseHours must be a whole number from 1 to 2562047` | Set `leaseHours` to an integer in that range, written without a fraction or exponent, or remove it to use the default. |
| `keeper-mapping-required` | `Keeper needs at least one field mapping` | Map at least one credential name to `{"custom": "LABEL"}` or `{"standard": "TYPE"}`. |
| `keeper-mapping` | `invalid Keeper field mapping` | Use a non-blank credential name and one object with exactly one key: `{"custom": "LABEL"}` with the exact label, or `{"standard": "TYPE"}` such as `{"standard": "password"}`. A string label from an earlier version fails here: write it as `{"custom": "LABEL"}`. |
| `keychain-mapping-required` | `Keychain needs at least one item mapping` | Map at least one credential to an exact item name. |
| `keychain-mapping` | `invalid Keychain item mapping` | Use a non-blank credential name and an item name without control characters. |
| `onepassword-account` | `1Password account must be a non-empty string` | Set `account` to the desktop account name or ID, or remove it. |
| `onepassword-service-account` | `1Password serviceAccount must be a boolean` | Set `serviceAccount` to `true` or `false`. |
| `onepassword-method` | `1Password needs an account or serviceAccount enabled` | Set `account`, set `serviceAccount` to `true`, or do both. |
| `onepassword-mapping-required` | `1Password needs at least one reference mapping` | Map at least one credential to an `op://` reference. |
| `onepassword-mapping` | `invalid 1Password field mapping` | Use a reference of the form `op://Vault/Item/Field` or `op://Vault/Item/Section/Field`. |
| `tool-path` | `a tool path must be absolute` | Use only the keys in [`tools`](reference.md#tools). Set each to an absolute path. |
| `github-route` | `a GitHub route needs a login and a credential name` | Check the [GitHub route](reference.md#githubidentities) at the path: a valid name, a `login`, and a `credential`. |
| `github-grant` | `a GitHub grant must be OWNER/REPO or OWNER/*` | Write each grant as one repository or every repository of one owner. Patterns such as `*/*` or `OWNER/api-*` are invalid. `upstreamRepositories` takes exact repositories only. |
| `github-upstream` | `upstreamRepositories and gistGitCredential need upstreamCredential; gistGitCredential is true or false` | Add the route's classic token as `upstreamCredential`, or remove `upstreamRepositories` and `gistGitCredential`. Set `gistGitCredential` to `true` or `false`. |
| `github-app` | `invalid GitHub App route` | Check the required keys, the whole-number IDs, and the repository list in [`githubApps`](reference.md#githubapps). |
| `github-app-set` | `each GitHub App set needs a valid name and metadata: read` | Check the set name and `metadata: read`. |
| `github-app-permission` | `invalid GitHub App repository permission or level` | Check the permission names and levels. |
| `bitbucket-read` | `bitbucketRead needs an account email, workspace/repository and credential name` | Fill in the [read route](reference.md#bitbucketread). |
| `bitbucket-git` | `bitbucketGit needs a credential name, workspace grants and an email for openchamber-basic` | Check the [Git route](reference.md#bitbucketgit), including grant form, email, and `format`. |
| `signing-pair` | `signingCredential and signingKey go together; signingKey must be absolute or start with ~/` | Set both [signing keys](reference.md#githubidentities) of the route, or remove both. |
| `mapping-duplicate` | `a credential is mapped by more than one isle` | Give each mapped credential name to one isle across all stores. |
| `unmapped-credential` | `no isle maps this credential` | Map the credential name at the path in an isle, or correct the name. |
| `grant-owner` | `GitHub App repositories must be exact repositories of one owner` | List repositories of one owner in each App route. |
| `github-identity-overlap` | `GitHub repository grants overlap across routes` | Grant the repository through one route in each list. Check wildcards as well as exact entries. |
| `github-upstream-grant` | `an upstream repository is granted by the same route` | Remove the entry. The route's daily token serves its own grants through `gh`. |
| `github-gist-overlap` | `gistGitCredential can be enabled for only one GitHub route` | Keep the gist grant on one route. |
| `github-app-overlap` | `GitHub App repository grants overlap` | Grant an exact repository through one App. |
| `github-app-identity-overlap` | `GitHub App repository overlaps an exact route grant` | Grant an exact repository through one App or GitHub route. An App can overlap a route's wildcard. |
| `signing-pair-conflict` | `each signing key and credential must name only one signer` | Give each signer its own combination of key and passphrase. Routes can share a signer by using the same pair. |
| `credential-role-conflict` | `a credential name cannot be shared between these routes or signing roles` | Check the [credential role rules](reference.md#credential-roles) and give conflicting roles different credential names. |
| `locator-role-conflict` | `a store locator cannot be shared between these routes or signing roles` | Check the [credential role rules](reference.md#credential-roles) and give conflicting roles different store locators. |

An unlock can also refuse a valid file:

| Message | What to do |
| --- | --- |
| `a route's upstreamCredential needs a separate value from its credential` | The unlock found the same token in a route's `credential` and `upstreamCredential`. Store the classic token in its own field. Every isle keeps its earlier lease. |

### Keeper

| Message | Cause | What to do |
| --- | --- | --- |
| **Keeper Commander could not read the configured fields. Check the Mac login and record.** | Commander cannot log in without a terminal, or a label does not match. | Follow [Let Keeper Commander log in without a terminal](setup.md#let-keeper-commander-log-in-without-a-terminal). Compare each `custom` label in `fields` with Keeper, including spaces, and check that each `standard` field has one value. |
| **Keeper Commander needs a record UID.** | The isle has no `record`. | Set `record`, or unlock with a share link. |
| **Keeper Commander not found; set tools.keeper.** | Commander is not in the configured or the standard locations. | Set [`tools.keeper`](reference.md#tools) to its absolute path and unlock again. |
| **Paste a Keeper One-Time Share link.** | The input does not have the link form, or it names an unsupported host. | Copy a fresh link in the [supported form](reference.md#keeper-one-time-share-links). |
| **Keeper did not unlock. Verify the configured fields and use a fresh share link.** | The link is spent or expired, or a label does not match. | Create a fresh **One-Time Share** link and compare the labels. |

### 1Password

| Message | Cause | What to do |
| --- | --- | --- |
| **The 1Password desktop app did not approve. Check its prompt and that Integrate with 1Password SDKs is on.** | The desktop app did not authorize the read or was not available. | Check the `account` and the [desktop setup](setup.md#1password), then approve the prompt on the Mac. |
| **1Password did not accept the service account token.** | 1Password could not authenticate the token. | Check that the token is current and belongs to the service account for the vault. |
| **A 1Password reference in this isle matched no field, more than one, or an empty value.** | A reference is wrong, ambiguous, or empty, or the method cannot read its vault. A service account cannot read the built-in vaults. | Check the vault access and copy the reference again. Prefer IDs. |
| **1Password is limiting requests. Try again later.** | 1Password reported a rate limit. | Wait, then try again. |
| **Paste a 1Password service account token.** | The input does not have the token form. | Copy the `ops_` token from 1Password. A share link does not work. |
| **1Password could not read this isle.** | The read failed without a specific cause. | Check the references and the vault access of the method that you used. |

### Keychain

| Message | Cause | What to do |
| --- | --- | --- |
| **The password did not open this isle.** | The isle password is wrong. | Enter it again exactly, including leading and trailing spaces. If it is lost, [reset the isle's items](usage.md#reset-a-keychain-isle). |
| **An item in this isle is missing or empty. Run agent-credentials-broker keychain-check.** | A mapped item does not exist or has no value. | Run `keychain-check ISLE`, then `keychain-set` for each missing item. |
| **Touch ID was cancelled.** | The macOS prompt was cancelled or failed. | Try again, or unlock with the isle password. |
| **Touch ID is not set up for this isle. Run agent-credentials-broker keychain-touchid.** | `touchID` is `true`, but no Touch ID password is saved. | Run `keychain-touchid ISLE on`. |
| **The Keychain store needs the signed build.** | The running build has no Keychain entitlement. | [Build with a signing identity](setup.md#keychain) and restart the broker. |
| **The Keychain store needs a logged-in user session.** | No user is logged in on the Mac. | Log in on the Mac. |
| **The Keychain store could not read this isle.** | Another Keychain error, including the [known `keychain-set` add failure](design.md#known-limits). | Run `keychain-check ISLE` in a terminal on the Mac. If an item replacement failed, see the [`keychain-set` behavior](reference.md#keychain-setup-commands) before you retry. |

### GitHub App key

| Message | Cause | What to do |
| --- | --- | --- |
| `GitHub App key must be one unencrypted RSA private key of at least 2048 bits in PKCS#1 or PKCS#8 PEM.` | The mapped field does not hold an accepted private key. | Check the label and the PEM, including its line breaks. |

## Messages in the configuration app

| Message | Cause | What to do |
| --- | --- | --- |
| **This token belongs to a different GitHub account than the one you entered.** | GitHub confirmed the token for another login. The isle stays locked. | Select **Back**. Enter the username of the token's account, or a token of the account that you entered. |
| **GitHub rejected the token.** | GitHub did not accept the token: it is expired, revoked, or copied incompletely. The isle stays locked. | Select **Back** and enter a new token. |
| **Enter a fine-grained personal access token. It starts with github_pat_.** | The token that you entered is a classic or another kind of token. Nothing was saved. | Create a fine-grained token as **Create it by hand** describes. |
| **The check failed, and the app could not lock the isle. Lock it on the home screen or in Work Status.** | The identity check failed, and the lock that follows it did not complete. | Lock the isle before agents use it. |
| **Enter the service account token and list the vaults again.** | The first unlock used the service account token, and the app no longer holds it. | Enter the token and select **List vaults** before you save again. |
| **GitHub did not confirm the token. Try again.** | The identity check did not complete. The isle stays locked. | Check the network, then unlock again. |
| **This build is not signed for the broker's Keychain access group. Install a signed build to use the Keychain.** | The running app does not hold the broker's access group. | Install a signed build as [Keychain](setup.md#keychain) describes, or choose another store. |
| **Enter the 1Password account name that the app's sidebar shows.** | The account field is empty. | Enter the account name from the top of the 1Password sidebar. An account UUID also works. |
| **config.json changed while setup ran. Run setup again.** | Another program or an edit changed `config.json` after the first run started. Nothing was saved. | Select **Run setup again**, or check the file first. |
| **Could not save config.json. Check the broker's state directory.** | The app could not write the file. | Check the [state directory](reference.md#files): a real directory owned by you, with mode `0700`. |

Store messages, such as **1Password declined. Check its prompt and that Integrate with 1Password SDKs is on.**, name the store's own setting. The app tries no other method after one.

## Messages from Git and commands

### Locks and the daemon

| Message | Cause | What to do |
| --- | --- | --- |
| `TYPE/NAME is locked. Unlock it in Work Status or the configuration app, then run the command again.` | The isle that holds the credential is locked or expired. The command exits 75. | Follow [Continue after the lease ends](usage.md#continue-after-the-lease-ends). |
| A message that ends with `check GitHub before retrying the write.` | The lease ended while a write was in progress. The write may have succeeded. | Check the issue or pull request before you run the command again. |
| `the broker is not running.` | The command could not reach the daemon. It exits 69. | Open Work Status to start the daemon, or check that it runs. |
| `unknown isle` from `lock` | No configured, active, or pending isle matches the name. The command exits 77. | Use `TYPE/NAME` from [`stores`](reference.md#stores). |
| `lock needs an isle in TYPE/NAME form` | The argument has the wrong form. The command exits 64. | Specify `TYPE/NAME`, or omit it to lock every isle. |
| `credential helper ... told us to quit` from Git | The broker's helper refused the request. Git does not ask another helper. | Read the broker's line above Git's message. |

### Checkout routes

#### Agent shells are unrouted after Reinstall

After an extension **Reinstall**, OpenCode can miss the plugin reload for directories that are already open. Agent shells in those directories can use your own Git and `gh` credentials instead of the broker.

In a new agent shell in a checkout that the broker grants, run:

```sh
command -v gh
type gh
env | cut -d= -f1 | grep '^GIT_CONFIG_'
```

`command -v gh` and `type gh` should identify the broker's `current/bin/gh`, under your install prefix. If they identify your own command or shell function, and no `GIT_CONFIG_` names appear, the plugin may not have reloaded. The last command exits with no output when there are no matching variables.

1. In **Settings → Extensions**, disable Agent Credentials Broker.
2. Wait about 10 seconds, then enable the extension again.
3. Start a new agent shell in the checkout and repeat the checks.

OpenCode's log should also show `loading plugin` with the new `versions/<build>/plugin` path for each open directory. If the checks still fail, restarting OpenCode also reloads the plugin, but it cuts off running sessions.

| Message | Cause | What to do |
| --- | --- | --- |
| `config.json grants no credential for this repository.` | No route grants the repository. For `bkt`, the target can also be a repository argument or a `bkt api` path, and a slug that contains `/` is refused. | Check the grant and the remote URL. Start the shell in a routed checkout. For Bitbucket, also check `bitbucketGit.email`. |
| `config.json grants no credential for this repository. For another owner's public repository, read with gh-agent public ...` | `gh` found no grant for a target. The repository is not granted and your login does not own it, or the checkout is not routed. The target can be a repository argument, a URL, or a `gh api repos/OWNER/REPO` path, not only `--repo`. The same message means that the command named a repository without its owner, such as `gh repo create NAME`, or gave more arguments than the command accepts. | For your own repository, check the grant and the remote URL, and start the shell in a routed checkout. For another owner's public repository, see [Read another owner's public repository](usage.md#read-another-owners-public-repository), [Read the CI of another owner's pull request](usage.md#read-the-ci-of-another-owners-pull-request), or [Post to another owner's public repository](usage.md#post-to-another-owners-public-repository). Do not use `gh api` with that repository's endpoint paths: it sends this checkout's token. |
| `checkout refused; granted remotes need different signers` | The checkout's granted remotes select different signers, or only some select one. | Run [`checkout-route show`](reference.md#checkout-route) to see the conflict. Make the routes agree, or exclude the checkout. |
| `could not build the checkout route.` | The shell hook could not build a route or restore a missing Git include. | Run [`config-check`](reference.md#agent-credentials-broker). Fix any errors so the next shell can rebuild the route. Run [`checkout-route show`](reference.md#checkout-route). Check that the installed package includes `bin/agent-credentials-broker` and `bin/routed-shell.sh`. After an upgrade, reinstall the extension in OpenChamber to load the matching plugin. |
| `GitHub App Git commands require Git with http.proactiveAuth support.` | The `git` on `PATH` does not advertise the setting that prevents netrc fallback. | Put Git 2.46 or later first on `PATH`. |
| `cannot validate broker config.json` | `show` cannot read a valid `config.json`. | Run [`config-check`](reference.md#agent-credentials-broker) to see the rule that failed. |
| `could not select the broker CLI wrappers.` | A shell startup file still shadows `gh` or `bkt`. | Remove or guard the definition. See [Install the provider CLIs](setup.md#install-the-provider-clis). |

### gh and bkt

| Message | Cause | What to do |
| --- | --- | --- |
| `several repositories are routed on this host; add --repo.` | The checkout does not identify one target. | Name the target with `--repo`. For `bkt`, also pass `--workspace`. |
| `the named repositories need different credentials; name one repository per command.` | The command uses two repositories, such as `gh issue transfer` or a pull request URL beside the checkout's repository, and different routes grant them. | Run the command with `--repo` set to the URL's repository, or split it into one command per repository. A body that is only a URL names that repository; add text around it or use `--body-file`. |
| `this auth command is not available through the broker.` | The broker supplies the login. The CLI cannot change it. | Unlock or renew in Work Status. Manage your own CLI login in your terminal. |
| `could not prepare isolated CLI configuration.` | The broker could not create or open its private CLI directory. | Check the owner and the mode `0700` of the [CLI state directory](reference.md#files). |
| `invalid CLI credential response.` or `invalid CLI credential request` | The wrapper and the daemon do not agree. | Check that the running daemon and the installed build match. |
| `GitHub CLI not found; set tools.gh.` | `gh` is not in the configured or the standard locations. | Set [`tools.gh`](reference.md#tools) to its absolute path and renew the isle. |
| `Bitbucket CLI not found; set tools.bkt.` | `bkt` is not in the configured or the standard locations. | Set [`tools.bkt`](reference.md#tools) to its absolute path and renew the isle. |
| `Bitbucket CLI needs bitbucketGit.email in config.json.` | The route has a raw API token and no account email. | Set [`bitbucketGit.email`](reference.md#bitbucketgit) and renew the isle. |

### Commit signing

| Message | Cause | What to do |
| --- | --- | --- |
| `no Git signing credential in this lease` | The route's signing credential is not set or not mapped. | Map the passphrase and renew the isle. |
| `no Git signer configured for the requested public key` | The route's public key is not in the daemon's active configuration. | Renew the signing isle and start a new shell. |
| `SSH signing requires one public key path (-f)` | The signing program got no usable public key path. | Check `user.signingKey` with `show`. |

### GitHub routes and upstream posts

| Message | Cause | What to do |
| --- | --- | --- |
| `unknown GitHub route` | No route has that name. | Use a key of `githubIdentities`. |
| `no GitHub route in config.json` | `githubIdentities` is absent or empty. | Add a [GitHub route](reference.md#githubidentities). |
| `config.json has several GitHub routes; run identity NAME` or `config.json has several GitHub routes; name one with --route NAME` | `githubIdentities` has more than one route, and the command named none. | Add the route name. |
| `this GitHub route has no upstreamCredential` | The selected route holds no classic token. | Add `upstreamCredential` to the route, or select another route with `--route NAME`. |
| `this route grants the repository; use gh in a routed checkout` | The target is in the route's `gitCredentialRepositories`. | Use `gh` in a routed checkout, which uses the route's daily token. |
| `upstream target is not enabled` | The route's `upstreamRepositories` do not list the repository, or `--head` names another login's branch. | Add the repository, or push the branch to the route's login. |
| `GitHub did not confirm the expected account` | The token belongs to another login. | Check `login` and the token in the isle. |
| `repository not enabled for Git remote HEAD` | No route lists the repository in `gitRepositories`. | Add it and renew the isle. |
| The identity check passes, but a private read or a push is denied. | The organization has not approved the token, or the token lacks **Contents** access. | Ask for approval. If only pushes fail, check **Contents** write. |
| A message that ends with `check the target before retrying` or `inspect GitHub before retrying` | The broker could not confirm an upstream operation. | Check the target issue or pull request before another attempt. |
| `upstream credential may have only public_repo and optional notifications` | The classic token has another scope and its route does not grant gist Git access. | Remove the extra scopes at GitHub, or [enable gist Git access](usage.md#push-files-to-a-gist) if the extra scope is `gist` and you want the broker to hand the token to Git. |
| `upstream credential may have only public_repo, notifications, and gist` | The route's gist grant is enabled, but the token has another scope. | Remove the extra scopes at GitHub. |
| `gist Git access requires the configured login's classic token with public_repo and gist, optionally notifications.` | The broker could not verify the token's format, login, or scopes. | Check the [classic token requirements](reference.md#githubidentities). If these match, check whether GitHub is reachable. |
| `upstream credential must be a classic personal access token` | GitHub did not report OAuth scopes. A fine-grained token cannot serve as the upstream credential. | Use a classic PAT with `public_repo` and optionally `notifications`. Keep the daily fine-grained token separate. |
| `expected issue/pr create, comment, or edit with explicit repo, inline arguments, and an optional --route NAME` or `invalid upstream arguments` | The command does not match the [upstream forms](reference.md#gh-agent-upstream). | Fix the command and pass the body inline. |
| `GitHub did not confirm an edit target authored by the expected login` | The target does not match the requested item, or its author does not match the route's login. | Check the repository, item type, number, and author. |

### Anonymous GitHub reads

| Message | Cause | What to do |
| --- | --- | --- |
| `gh-agent public: GitHub found no such public repository, issue, or pull request.` | The target is missing or not public. | Check the repository name and item number. For a private repository, use `gh` in a checkout with a grant. |
| `gh-agent public: GitHub's anonymous rate limit is spent until RESET. This command sends no credential and does not retry.` or `gh-agent public: GitHub's anonymous rate limit is spent. This command sends no credential and does not retry.` | Requests from your IP address spent the anonymous limit. GitHub may omit the reset time. | Wait for the limit to reset. If the message gives a time, it is in UTC. |
| `gh-agent public: GitHub's anonymous rate limit leaves too few requests for another round until RESET. The watch stops; it sends no credential.` or the same message without `until RESET` | `pr checks --watch` stopped because GitHub's last response left fewer than the four requests that a round needs. The last line on standard output is a complete snapshot with `watchEnded` set to `rate_limit`. | Report that snapshot. Run the command again after the reset, which is in UTC. |
| `gh-agent public: GitHub rejected the search. Check the query; the repository may not be public.` | GitHub refused the search query or could not search the named repository anonymously. | Check the [query rules](reference.md#gh-agent-public) and the repository's visibility. |
| `gh-agent public: GitHub refused the request with HTTP STATUS.` | GitHub returned a redirect or another status that the command does not accept. | For a redirect, check whether the repository moved. For a server error, check GitHub's availability. |

### GitHub Apps

| Message | Cause | What to do |
| --- | --- | --- |
| `GitHub rejected the App's JWT; check appId, clientId, the key, and the Mac's clock.` | GitHub did not accept the App's authentication. | Check the IDs, the key, and the clock. |
| `GitHub did not find the App installation.` | GitHub does not know the installation for this App. | Check `installationId` and the installed App. |
| `GitHub refused the requested repositories or permissions.` | The installation cannot grant what the route asks for. | Check the installation's repositories and permissions. |
| `GitHub did not issue an installation token.` | Minting did not finish or returned an unusable answer. | Check GitHub's availability and the installation. |
| `GitHub issued a token broader than the request; the broker requested revocation.` | GitHub's token exceeds the requested repositories or permissions. | Check the installation. Run `github-app status NAME` to see whether revocation failed. |
| `GitHub App route, permission set, or repository is not granted.` | No configured grant matches. | Check the route name, the set name, and the repository. |
| `Invalid inherited Git configuration for GitHub App command.` | The shell's `GIT_CONFIG_COUNT` is invalid. | Start a new agent shell. |
| `Could not start the GitHub App command.` | Git or `gh` could not start. | Check the program and run the [command](reference.md#github-app) again. |
