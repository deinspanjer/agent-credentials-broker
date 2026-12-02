# Set up the broker

This guide takes you from a fresh clone to an unlocked lease and a routed checkout. The configuration app does most of it in three steps: [Set up in the configuration app](#set-up-in-the-configuration-app). [Set up by hand](#set-up-by-hand) covers the same work without the app, and the settings that the app does not make yet. Every store and every provider is optional. Configure only the ones that you use.

## Check the prerequisites

You need:

- macOS.
- OpenChamber 2.7.2 or later, serving your OpenCode sessions.
- Go 1.24 or later with cgo enabled, Bun, and Node.js.
- At least one secret store: a Keeper account, a 1Password account, or, for the Keychain store, an [Apple Developer Program](https://developer.apple.com/programs/) membership.

Some features need more:

| Feature | Needs |
| --- | --- |
| Checkout routing | Git 2.46 or later on the agent shell's `PATH`. The broker checks that it supports `http.proactiveAuth` before applying a route. Node.js on the OpenCode server's `PATH` or in `/opt/homebrew/bin` or `/usr/local/bin`. |
| Keeper unlock on the Mac | Keeper Commander, installed as `keeper` in `/opt/homebrew/bin` or `/usr/local/bin`, or at the path in `tools.keeper`. It runs with `PATH` set to `/usr/bin:/bin`. |
| 1Password unlock on the Mac | The 1Password desktop app, signed in. |
| Routed `gh` | The GitHub CLI in `/opt/homebrew/bin` or `/usr/local/bin`, or at the path in `tools.gh`. |
| Routed `bkt` | The Bitbucket CLI, version 0.39.0 or later, in the same places or at the path in `tools.bkt`. |
| Commit signing | A passphrase-protected SSH key, registered at the provider as a signing key. |

## Install the extension

1. Clone `agent-credentials-broker` and open the clone in a terminal.
2. The configuration app and the Keychain store need a signed build. To get them, follow steps 1 to 4 of [Keychain](#keychain) instead. Otherwise, build and install the extension:

	```sh
	bun run install-extension
	```

3. Set the command path for this terminal:

	```sh
	BROKER_BIN="$HOME/.local/opt/agent-credentials-broker/current/bin"
	```

	If you passed `--prefix DIR`, use `DIR/current/bin` instead.

4. In OpenChamber on the Mac, open **Settings → Extensions → Add**. Enter the absolute path to `~/.local/opt/agent-credentials-broker/current`, not the source checkout. Use the `current` path under your chosen prefix if it differs.
5. Approve access to the broker socket and permission to start `agent-credentials-broker`. Enable the shell plugin.
6. Open **Work Status**. The **Agent Credentials Broker** section shows **Locked**. Until you write `config.json`, it also reports that it cannot open the file.

If the daemon is not running, Work Status starts it. The daemon always starts locked.

On a Mac without a harness such as OpenChamber, install a signed build with `-- --standalone` added to the install command. The configuration app then starts the daemon with a launch agent, and you skip steps 4 to 6.

Use a folder install. OpenChamber runs it in place. A Git install does not build the repository, and this repository does not contain the built files. A ZIP install cannot carry this package: OpenChamber caps it at 20 MB compressed and 40 MB unpacked, and the extractor writes neither executable bits nor symbolic links.

## Set up in the configuration app

The configuration app comes with a signed install, at `~/Applications/Agent Credentials Broker.app`. It sets up one GitHub account for agents: one store item, one isle, and one route.

1. Open **Agent Credentials Broker** from `~/Applications`, or select **Open configuration** in Work Status. Without a `config.json`, the app opens on the **Store** step.
2. **Store.** Every store has a row that says how it unlocks on this Mac. Select **Use** on one:
	- **Keeper** unlocks in one step when Keeper Commander is installed, and with a One-Time Share link each time otherwise. **Set up** shows how to install Commander. **Check again** looks for it again.
	- **1Password** unlocks in one step through the desktop app, and with a service account token each time otherwise. For the app, enter the account name from the top of its sidebar, and approve its prompt.
	- **macOS Keychain** is built in. It shows **Unavailable** and the reason when the app is not signed for the broker's Keychain access group.

	**Use** on a one-step store checks that the app can reach it. If the check fails, the row names the cause, shows the store's setup steps, and offers the each-time method. The app tries no other method by itself.
3. **Token.** Enter the GitHub username of the account that agents work as. To create the token, open **Create it by hand**: the list links to GitHub's token page and names the settings, **All repositories** and **Contents**, **Issues**, and **Pull requests**, each read and write. Then, by store:
	- **Keychain.** Paste the token, and set a new isle password twice. Leave **Unlock with Touch ID on this Mac** on to unlock with Touch ID, or with the Mac login password or Apple Watch while Touch ID is unavailable.
	- **Keeper with Commander, or 1Password.** Paste the token to save it as a new record or item, or into a field that you pick. Or leave the token empty and pick the field that already holds it. Without the 1Password app, first enter a service account token and select **List vaults**.
	- **Keeper without Commander.** Save the token in a Keeper record yourself, then type the field's kind and exact label.

	**Continue** saves the item, then `config.json`: the isle `agents`, the credential `github-LOGIN`, and the route `githubIdentities.LOGIN`, which grants `LOGIN/*`. If a `config.json` exists, the app replaces it, and says so on the Store step.
4. **Unlock.** Unlock the isle with the store's method. If the broker is not running, the step says how this installation starts it; a standalone install offers **Start**. The app then asks GitHub whose token it is, and shows the store, **GitHub account: LOGIN**, the token's expiry, and the time at which the isle locks. A token for another account leaves the isle locked: select **Back** and enter the right token.
5. Select **Finish**. The done screen shows the command to run in a new agent shell, `git fetch`, and what you can add later.

With a 1Password service account, the app keeps the token from the Token step in memory for the first unlock and then clears it. Each later unlock asks for the token.

## Set up by hand

The rest of this guide sets up the broker without the app. It also covers what the app does not set up yet: several isles, other owners' public repositories, signing keys, Bitbucket, and GitHub Apps.

## Create the credentials for agents

Create credentials that are meant for agent work, separate from the ones that you use yourself. For your own GitHub account:

- A fine-grained personal access token for the repositories that agents work in. Grant **Contents**, **Issues**, and **Pull requests**, read and write.
- Optionally, a classic personal access token with `public_repo`, for issues, pull requests, and comments in other owners' public repositories. The token may also have `notifications`. Add `gist` only if you [enable gist Git access](usage.md#push-files-to-a-gist). The broker refuses all other scopes. One classic token per GitHub route serves both jobs.
- Optionally, an SSH signing key for agent commits, such as `~/.ssh/agent_credentials_broker_signing`, the path in the example configuration. Set a passphrase, and register the `.pub` file at GitHub as a **Signing key**:

	```sh
	mkdir -p -m 700 "$HOME/.ssh"
	ssh-keygen -t ed25519 -f "$HOME/.ssh/agent_credentials_broker_signing"
	```

[Add work routes](#add-work-routes) covers organization tokens, Bitbucket, GitHub Apps, and work signing keys. Every GitHub account, yours or a work account, gets the same kind of route.

## Put the credentials in a store

Each store holds one or more isles. An isle is a set of credentials that you unlock, renew, and lock together, with one deadline. A single isle is usually named `default`. To unlock work and personal credentials separately, make one isle for each.

### Pick or save in the configuration app

The configuration app fills in each locator, so you do not copy record UIDs, labels, or references by hand.

- **Pick an existing field.** The app lists what a store holds, as names: vaults, items, and fields in 1Password, and records and fields in Keeper. Each level is listed after you pick the level above it. Type in the search box to narrow a long list of items or records. A record or item with no field that can hold a secret is listed, but you cannot pick it. The app stores your pick: for 1Password, an `op://` reference by IDs, which survives a rename; for Keeper, the record UID and a `{"custom": "LABEL"}` or `{"standard": "TYPE"}` mapping.
- **Save a new credential.** The app saves a token that you created during setup as a new item: a 1Password API Credential item with one concealed field, or a Keeper login record with the token as its Password. It can also save the token in place of a field that you picked, and leaves the other fields of that item as they were. For the Keychain, it saves the item under the isle's password and, when you leave the Touch ID option on, the Touch ID item.

Listing and saving use your own access to the store: Keeper Commander's login, the 1Password desktop app with its approval prompt, a 1Password service account token that you enter in the app, or the Keychain isle's password. They unlock no isle. A listing shows names, never a value. If the store declines, the list stays empty and the app tries no other method. If the store refuses a save, the field keeps its earlier value and the app keeps the token, so you can try again. If the app cannot confirm whether a save happened, it says so: check the item in the store before you try again, so that a second save does not make a duplicate.

Keeper listing needs Keeper Commander installed with Python, such as from Homebrew, and logged in as [Let Keeper Commander log in without a terminal](#let-keeper-commander-log-in-without-a-terminal) describes. Without Commander, or with a Commander version that the app does not support, type the field's exact label, or choose a standard field and its type. A One-Time Share link cannot list a record: it opens the record once, for the unlock that redeems it.

### Keeper

1. Create one Keeper record for each isle.
2. Add one field per credential: a custom field with a unique label, or the record's standard Password field. Give each field a single value.
3. Check each custom label for leading or trailing spaces. The broker matches labels exactly.

A One-Time Share grants every field in the record, not only the fields that the isle maps. Keep only credentials that you unlock together in one record, and keep work credentials in a work-only record.

#### Let Keeper Commander log in without a terminal

The Mac unlock runs Keeper Commander in the background, so Commander must log in without asking for input. Skip this step if you unlock only with One-Time Share links.

1. Run Keeper Commander with `shell` and log in.
2. At the `My Vault>` prompt, run `biometric register --name "Mac Touch ID"`.
3. Run `this-device register`.

### 1Password

To unlock on the Mac:

1. In the 1Password desktop app, open **Settings → Developer**. Under **Integrate with 1Password SDKs**, turn on **Integrate with other apps**.
2. Note the account name from the app's sidebar. An account UUID also works.
3. For each concealed field, copy its **Copy Secret Reference**, or run `op item get ITEM --format json` to find the vault, item, section, and field IDs. Prefer the ID form `op://VAULT_ID/ITEM_ID/SECTION_ID/FIELD_ID`. Omit the section if the field has none.

To unlock from a phone, also create a service account with read-only access to a dedicated vault, and move the items there. A service account cannot read the built-in Personal, Private, or Employee vault or the default Shared vault. Moving an item changes its ID, so copy its references again after the move. Save the service account token in 1Password, where your phone can copy it. The token never goes in `config.json`.

### Keychain

The Keychain store needs a signed build. The build signs two programs: the broker, and the configuration app, which saves Keychain items for the broker. Each needs its own App ID and provisioning profile. Below, `BUNDLE_ID` is a bundle ID that you choose for the broker, such as `com.example.agent-credentials-broker`, and `TEAMID` is your team ID.

1. In Apple Developer, open **Certificates, IDs & Profiles → Identifiers** and register two explicit macOS App IDs: `BUNDLE_ID` for the broker and `BUNDLE_ID.config` for the configuration app. Enable no capabilities. Keychain sharing needs none: the provisioning profile authorizes the access groups.
2. Create a **Developer ID** provisioning profile for each App ID, and download both to the Mac.
3. Check that each profile authorizes your team's access groups:

	```sh
	security cms -D -i /absolute/path/to/broker.provisionprofile | plutil -extract Entitlements.keychain-access-groups xml1 -o - -
	```

	The output lists `TEAMID.*`. Run the same command for the configuration app's profile. Both programs use the access group `TEAMID.BUNDLE_ID`, so the broker reads the items that the app saves. The build refuses a profile that does not authorize that group.

4. Install with your **Developer ID Application** identity and both profiles:

	```sh
	BROKER_SIGNING_IDENTITY='Developer ID Application: YOUR NAME (TEAMID)' \
	BROKER_PROVISIONING_PROFILE='/absolute/path/to/broker.provisionprofile' \
	BROKER_CONFIG_PROVISIONING_PROFILE='/absolute/path/to/config.provisionprofile' \
	bun run install-extension
	```

	The install puts the configuration app at `~/Applications/Agent Credentials Broker.app`.

5. Set `BROKER_BIN` and add the extension from [Install the extension](#install-the-extension). Then store each credential from the terminal. Replace `default` with your isle name. Enter the same isle password for every item. The first item asks for it twice.

	```sh
	"$BROKER_BIN/agent-credentials-broker" keychain-set default 'ITEM NAME'
	```

6. Check the items:

	```sh
	"$BROKER_BIN/agent-credentials-broker" keychain-check default 'ITEM NAME'
	```

Keep the same team ID and bundle ID for every rebuild. They identify the keychain access group, and a build with other IDs cannot read the existing items. To test a build without replacing the installed one, use [`--out`](reference.md#build).

To add Touch ID as an unlock method on the Mac, run `"$BROKER_BIN/agent-credentials-broker" keychain-touchid default on`, enter the isle password, and set `"touchID": true` for the isle in `config.json`. The password method stays available.

## Write config.json

1. Create the state directory:

	```sh
	mkdir -p -m 700 ~/.local/state/agent-credentials-broker
	```

2. Copy [`config.example.json`](../config.example.json) to `~/.local/state/agent-credentials-broker/config.json`. The example configures one Keeper isle, your own GitHub repositories, upstream posts, and commit signing.
3. Configure your isle under `stores`. For Keeper, set `record` to the record UID and replace the placeholder labels in each `{"custom": "LABEL"}` mapping under `fields`. To map a standard field, such as the record's Password, write `{"standard": "password"}`. Keep the credential names, such as `github.daily`, unless you also change the routes that reference them. For 1Password or the Keychain, replace the `keeper` entry as [`stores`](reference.md#stores) describes, and map each name to a secret reference or an item name.
4. Under `githubIdentities`, rename the route `your-login` to a name of your choice, such as your login. Replace its `login` and the placeholder entries in `gitCredentialRepositories`. See [the GitHub route settings](reference.md#githubidentities) before adding any other grant. If you have no classic token or signing key, delete `upstreamCredential`, or `signingCredential` and `signingKey`.
5. Delete the routes that you do not use and remove their unused mappings from `fields`. Check [which roles need separate credentials](reference.md#credential-roles).
6. Run `"$BROKER_BIN/agent-credentials-broker" config-check`. Fix any reported rule and run it again. You do not need to restart the broker.

The file holds names, labels, field mappings, and repository lists. Never put a token, a passphrase, or a share link in it. [`testdata/onepassword/config.json`](../testdata/onepassword/config.json) shows a Keeper and a 1Password isle side by side.

## Unlock for the first time

1. In **Work Status → Agent Credentials Broker**, select the main unlock button, such as **Unlock w/ Keeper**, **Unlock w/ 1Password**, or **Unlock w/ Keychain password**. Approve the prompt on the Mac if one appears.
2. Wait for **Unlocked until** and a time.
3. If you configured a GitHub route, confirm the GitHub account:

	```sh
	"$BROKER_BIN/agent-credentials-broker" identity
	```

	After GitHub confirms that the token belongs to your login, the command prints it as `{"login":"YOUR_LOGIN"}`. With several routes in `githubIdentities`, add the route name: `identity NAME`.

With several isles, the labels differ. [Unlock on the Mac](usage.md#unlock-on-the-mac) describes them, and [Unlock from a phone](usage.md#unlock-from-a-phone) covers the phone methods.

## Route a checkout

New OpenCode shells route every checkout whose remotes are granted in `config.json`. Check a checkout before you start agents in it:

1. If another tool manages a checkout's credentials, or you want agents there to use its own Git configuration, [exclude it](usage.md#exclude-a-checkout) first.
2. Inspect the route:

	```sh
	node "$BROKER_BIN/checkout-route.mjs" show /absolute/path/to/checkout
	```

	The output lists each routed remote with its HTTPS URL and signer.

3. Open a new OpenCode shell in the checkout, and run `git fetch`. Git uses HTTPS and the broker's helper for the granted remotes. If the route names a signer, commits are signed with that key.

From the broker's source checkout, you can test the shell hook without contacting a provider. Run [`tools/check-shell-routes.mjs`](reference.md#toolscheck-shell-routesmjs) against the installed binaries:

```sh
node tools/check-shell-routes.mjs --bin "$BROKER_BIN" /absolute/path/to/checkout origin
```

## Install the provider CLIs

For `bkt`, install the `bitbucket-cli` formula from `avivsinai/tap`. The `dimo414/bkt` formula also installs a command named `bkt`, but it is not a Bitbucket CLI.

If a routed shell says **cannot select supported Git**, put a compatible Git first on the OpenCode server's `PATH` and start a new agent shell. In `sh`, `bash`, `zsh`, `dash`, and `ksh`, startup files must leave that Git selected.

In a routed shell, the broker's `gh` and `bkt` wrappers must come first on `PATH`. The plugin removes `gh` and `bkt` startup functions in `sh`, `bash`, `zsh`, `dash`, and `ksh`. In other shells, guard anything that defines them, such as the 1Password shell plugin. This POSIX example skips the plugin when the broker's `gh` wrapper is first on `PATH`. If you installed with `--prefix DIR`, use `DIR/current/bin/gh` in the comparison:

```sh
if [ "$(command -v gh)" != "$HOME/.local/opt/agent-credentials-broker/current/bin/gh" ]; then
	. "$HOME/.op/plugins.sh"
fi
```

## Allow upstream posts

Every write to another owner's public repository needs your approval of the exact command. Set this up once for creation, comments, and edits:

1. In your OpenCode permissions, set the `shell` rule `gh-agent upstream *` to `ask`. This rule covers every upstream form, including edits, deletes, and `run log`.
2. Set `gh-agent public *` to `allow` for anonymous reads. Leave the upstream rule set to `ask`.
3. Optional: in safety net mode, OpenChamber's classifier decides whether to show you the prompt or answer it. To see every upstream prompt yourself, select **Ask every time** for the session.

To limit the target repositories, list them in the route's [`upstreamRepositories`](reference.md#githubidentities). With several GitHub routes, each command needs `--route NAME`. A permission rule that matches an exact `gh-agent upstream` command must then include it.

## Add work routes

[`testdata/work/config.json`](../testdata/work/config.json) shows personal and work isles with an organization on GitHub, a Bitbucket workspace, and a shared work signer. After each change, renew the isle that holds the credential.

### GitHub organization

1. Create a fine-grained token scoped to the organization and the repositories that agents need. Grant **Contents** read to fetch and write to push or merge. Grant **Pull requests** read to list and view, and write to create, comment, and review. Grant **Issues** read or write for issue work. The organization may require approval of the token.
2. Store the token in the work isle.
3. Add a route under [`githubIdentities`](reference.md#githubidentities) with the token's `login`, and grant the organization's repositories as `OWNER/REPO` or `OWNER/*`. If the same token also serves your own repositories, add those grants to the same route instead.
4. After the next unlock, check the token with `"$BROKER_BIN/agent-credentials-broker" identity NAME`.

### Bitbucket Cloud

1. Create a workspace-limited Atlassian API token. Grant `read:repository:bitbucket` to fetch and `write:repository:bitbucket` to push. Add `read:pullrequest:bitbucket` for reads and comments, and `write:pullrequest:bitbucket` to create, approve, and merge pull requests.
2. Store the token in the work isle.
3. Add [`bitbucketGit`](reference.md#bitbucketgit) with the repositories, as `WORKSPACE/REPO` or `WORKSPACE/*`, and the account email. `bkt` needs the email.
4. Optionally, add [`bitbucketRead`](reference.md#bitbucketread) to check read access to one private repository with `"$BROKER_BIN/agent-credentials-broker" bitbucket-read`. Both routes can name the same credential.

If the stored value is the `accessToken` of the OpenChamber Bitbucket extension, set `format` to `openchamber-basic` in both routes.

### GitHub App

1. Grant the App every repository permission that its sets use, including `metadata: read`. Install the App and grant it the repositories.
2. Put the RSA private key PEM in a Keeper field that keeps line breaks, such as a `secret` field, and map it in the isle as `{"custom": "LABEL"}`. Never paste the PEM into `config.json`.
3. Add [`githubApps.NAME`](reference.md#githubapps) with the App and installation IDs, the repositories, the permission sets, and the bot's commit identity. [`testdata/github-app/config.json`](../testdata/github-app/config.json) shows the shape.
4. Unlock the isle, then check the route with `"$BROKER_BIN/agent-credentials-broker" github-app status NAME`.

### Work signing key

1. Generate a separate work key, with a passphrase:

	```sh
	mkdir -p -m 700 "$HOME/.ssh"
	ssh-keygen -t ed25519 -f "$HOME/.ssh/WORK_SIGNING_KEY"
	```

2. Store the passphrase in the work isle.
3. In each work route, set `signingCredential` to the passphrase's credential name and `signingKey` to the key path. Routes that use the same pair share one signer. A credential cannot name two keys, and a key cannot use two credentials.
4. Register the `.pub` file as a signing key with each provider.

## Update the extension

After each update install, add the same `current` path in **Settings → Extensions → Add** and choose **Reinstall**. Restart the broker daemon and unlock again. OpenCode does not need a restart in managed-file mode.

Folder installs have no **Update** button. OpenChamber saves the resolved version directory, not the `current` link. Switching the link, reloading, or restarting OpenCode does not change that saved path.

1. Close Work Status and end old agent shells. In **Settings → Extensions**, disable the old extension so its service cannot start the old daemon again.
2. Update the source clone. Run `bun run install-extension` again with the same prefix and, if applicable, the same signing settings. The install leaves the running daemon and the previous package intact.
3. Stop the old `agent-credentials-broker serve` process gracefully. This ends every lease.
4. In **Settings → Extensions → Add**, enter the same absolute `current` path again. Select **Reinstall** when prompted. Enable the extension and approve the permissions if prompted.
5. If OpenChamber manages OpenCode's config file, wait for OpenCode to load the plugin. No OpenCode restart is needed. If agent shells remain unrouted, follow [Agent shells are unrouted after Reinstall](troubleshooting.md#agent-shells-are-unrouted-after-reinstall). If Settings says the plugin loads on restart, restart OpenCode. If you put the old plugin in global config, remove that path in **Settings → Plugins** and use **Add to global config** for the new package.
6. Open **Work Status** to start the new daemon. Unlock the isles you need and start a new agent shell.
7. Once no older package is in use, run `bun run install-extension -- --prune` from the clone. Do not prune while another install is running. If you installed with `--prefix DIR`, pass the same option after `--prune`. The command keeps the current and one previous build.
