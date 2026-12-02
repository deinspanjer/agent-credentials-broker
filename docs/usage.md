# Use the broker

These tasks assume that you finished [Set up the broker](setup.md). For commands in your own terminal, set `BROKER_BIN` as in [Install the extension](setup.md#install-the-extension). In a routed agent shell, the installed `bin/` directory is first on `PATH`, so `agent-credentials-broker`, `gh`, `bkt`, and `gh-agent` run from there.

## Unlock in the configuration app

Once `config.json` exists, the configuration app opens on its home screen. It lists each isle with its store and its state: **Locked**, or **Unlocked until** and a time.

- To unlock an isle, select **Unlock with LABEL** for a method that needs no input, or enter the input, such as the isle password, and select its **Unlock with LABEL** button. The app seals the input for the daemon and clears the field.
- While an isle is unlocked, its buttons read **Renew with LABEL**, and **Lock** locks that isle.
- If the broker is not running, the screen says how this installation starts it. A standalone install offers **Start**.
- If `config.json` fails the check, the home screen lists each failure's path and text in place of the isles. Fix the file, then reopen the app.

**Add when needed** lists what you can add later, and **Run setup again** starts the first run over. Finishing it replaces `config.json`.

## Unlock on the Mac

1. Open **Work Status → Agent Credentials Broker**.
2. Select the main button, such as **Unlock w/ Keeper**, **Unlock w/ 1Password**, or **Unlock w/ Touch ID**. Approve the prompt on the Mac if one appears.
3. Wait for **Unlocked until** and a time.

With several isles, the status line shows **N of M isles unlocked** and the soonest deadline. Select **Unlock all on this Mac** to unlock every locked isle through its local method, in configuration order. Work Status reports each failure by isle name and continues with the next isle. To unlock one isle, open the arrow and select **NAME: Unlock w/ LABEL**. If a locked isle has no local method, the main button is **Unlock…**, which opens the same menu.

## Unlock from a phone

Each method sends its secret through a private Work Status form, sealed for the daemon. It needs a secure connection to OpenChamber. Never paste the secret into a chat. With several isles, choose the method for the isle that you want, such as **NAME: Unlock w/ one-time-share**, and repeat for each isle.

### Keeper One-Time Share

1. In the Keeper app, create a read-only **One-Time Share** link for the isle's record, and copy it. Do not open it: the first device that opens a link becomes its only recipient.
2. In Work Status, open the arrow beside the main button and select **Unlock w/ one-time-share**.
3. Paste the link and select **Submit**.

Create a new link for every unlock. If an unlock fails after the broker opened the link, that link is spent.

### 1Password service account token

This method needs `serviceAccount` set for the isle, and a service account that can read every mapped reference.

1. In the 1Password app on your phone, copy the service account token.
2. In Work Status, select **Unlock w/ service account token**.
3. Paste the token and select **Submit**.
4. Clear the token from your clipboard.

Unlike a One-Time Share, the token stays valid until you revoke or rotate it.

### Keychain isle password

Select **Unlock w/ Keychain password** and enter the isle password exactly, including any leading or trailing spaces.

## Read Work Status

Besides the lease and its controls, Work Status shows:

- Each `config.json` failure as one line, `RULE-ID PATH TEXT`, while the file fails the check. The lease stays, and no unlock method is offered until you fix the file.
- **The broker is not set up.** when no `config.json` exists. **Open configuration** is then the only action.
- **Open configuration**, which opens the configuration app on the Mac. It works on an install with the app, which is a signed install.

Work Status shows no isle mapping, route, or store locator.

## Renew or lock

With one isle unlocked, the main button is **Lock now**, and the arrow offers that isle's **Renew w/ LABEL** methods. With several isles, use the menu: **NAME: Renew w/ LABEL** or **NAME: Lock**.

- A renewal reads `config.json` again and starts a new lease for that isle only. A failed renewal leaves the isle's credentials and deadline in place.
- **Lock now** locks every isle. From your terminal, `"$BROKER_BIN/agent-credentials-broker" lock` does the same. Add `TYPE/NAME` to lock one isle.
- Closing Work Status does not end a lease. Restarting the daemon locks every isle.

To check the lease from a shell:

```sh
"$BROKER_BIN/agent-credentials-broker" status
"$BROKER_BIN/agent-credentials-broker" signing-status
```

`status` prints JSON with `"state":"locked"` or `"state":"unlocked"`, and while unlocked, each isle's deadline. `signing-status` lists each configured signer by its key path, with whether its key is loaded.

## Work in a routed checkout

New OpenCode shells route each remote whose fetch and push URLs are granted in `config.json`. Linked worktrees use the route of their repository. Use ordinary commands:

```sh
git fetch
git commit -m 'Message'
git push
```

Git fetches and pushes granted repositories over HTTPS with the token that grants the repository. In a checkout with a granted GitHub fork, use ordinary `git fetch origin` or `git pull` to read its public upstream, even if its URL uses SSH. The fork's isle must be unlocked. The upstream receives no token. If it needs authentication, the read stops. Your terminal still uses its configured transport.

If the route names a signer, `git commit` signs with that key. The broker loads the key into a private SSH agent at the first signature after the unlock. A route without a signer leaves the checkout's own signing configuration alone.

For pull requests and issues, use the provider's CLI. The same credential that Git uses grants the target:

```sh
gh pr create --title 'Title' --body 'Body'
gh pr comment 7 --body 'Comment text'
bkt pr create --title 'Title' --source BRANCH --target main
```

If the checkout routes several repositories on one host, name the target with `gh … --repo OWNER/REPO` or `bkt … --workspace WORKSPACE --repo REPO`. A repository that a command names in another way, such as `gh repo fork OWNER/REPO`, a pull request URL, or `gh api repos/OWNER/REPO/...`, gets the same check, and a command that uses two repositories needs both granted to one credential. Write a repository argument with its owner: `gh repo create OWNER/NAME`, not `gh repo create NAME`. Each command can do what the token's permissions allow. A routed fork is the default target, not its upstream. To work with an ungranted public GitHub repository, [write with `gh-agent upstream`](#post-to-another-owners-public-repository), [read with `gh-agent public`](#read-another-owners-public-repository), or [read its CI](#read-the-ci-of-another-owners-pull-request).

## Push files to a gist

GitHub refuses a fine-grained token's Git push to a gist, so Git pushes with a route's classic token. Give the route's [`upstreamCredential`](reference.md#githubidentities) the scopes `public_repo` and `gist`. This gives Git the full classic token when it asks for credentials at `gist.github.com`.

1. Set `"gistGitCredential": true` on the route that holds the classic token. Only one route can set it.
2. Unlock or renew the isle that holds the classic token.
3. Open a fresh routed shell in a checkout granted to that route. Normal calls such as `gh gist create` and `gh gist clone` still use the route's daily token. Give that token **Gists** access for REST requests.

An Enterprise Managed User account has no gists, whatever the token.

Tools that select `!gh auth git-credential` can push from a temporary HTTPS gist clone in that shell. To select the same helper yourself, replace `CLONE` with the path to that clone:

```sh
git -C CLONE -c credential.helper= -c 'credential.helper=!gh auth git-credential' push
```

If GitHub denies the push, stop and check the classic token's `gist` scope and whether the route's login owns the gist. Do not retry with a different credential.

## Post to another owner's public repository

A fine-grained token cannot contribute to a public repository of which you are not a member. `gh-agent upstream` uses the route's classic token instead, one approved command at a time, and posts as the route's login. The approval setup is in [Allow upstream posts](setup.md#allow-upstream-posts).

1. To open a pull request, push the branch to your fork first. In a routed checkout, `git push` does that with the daily token.
2. Have the agent run the command with every value written out:

	```sh
	gh-agent upstream pr create --repo OWNER/REPO --title 'Title' --body 'Body' --base main --head YOUR_LOGIN:BRANCH
	gh-agent upstream issue create --repo OWNER/REPO --title 'Title' --body 'Body'
	gh-agent upstream issue comment 12 --repo OWNER/REPO --body 'Comment text'
	gh-agent upstream pr comment 7 --repo OWNER/REPO --body 'Comment text'
	gh-agent upstream issue edit 12 --repo OWNER/REPO --body 'Full replacement body'
	gh-agent upstream pr edit 7 --repo OWNER/REPO --title 'New title'
	```

	Other forms manage your own items. Add `--draft` to `pr create` to open a draft.

	```sh
	gh-agent upstream pr draft 7 --repo OWNER/REPO
	gh-agent upstream pr ready 7 --repo OWNER/REPO
	gh-agent upstream pr close 7 --repo OWNER/REPO
	gh-agent upstream issue reopen 12 --repo OWNER/REPO
	gh-agent upstream pr reply 7 --comment-id 99 --repo OWNER/REPO --body 'Fixed in the next push.'
	gh-agent upstream comment edit 555 --repo OWNER/REPO --body 'Corrected text'
	gh-agent upstream comment delete 555 --repo OWNER/REPO
	```

	With several GitHub routes, add `--route NAME` to choose the account that posts. A repository that the route grants is not an upstream target: use `gh` in a routed checkout.

3. In the permission prompt, read the full command. For an edit, check that the item is yours and that each text is the entire replacement, not just the lines you want to add. A comment delete cannot be undone.
4. Select **Allow once**, or deny. A denial ends the agent's turn before the command runs.

Do not approve a command that uses a shell substitution, a path alias, or a file in place of text, and do not save the approval.

The broker writes once and prints the confirmed URL. If the result is uncertain, look at the target before you run the command again.

## Read another owner's public repository

Use `gh-agent public` to read GitHub without a credential, even when the broker is locked or stopped. Replace `OTHER-OWNER/REPO` with the public repository:

```sh
gh-agent public issue view 12 --repo OTHER-OWNER/REPO --comments
gh-agent public issue list --repo OTHER-OWNER/REPO
gh-agent public pr view 7 --repo OTHER-OWNER/REPO
gh-agent public pr list --repo OTHER-OWNER/REPO
gh-agent public pr diff 7 --repo OTHER-OWNER/REPO
gh-agent public pr checks 7 --repo OTHER-OWNER/REPO
gh-agent public pr reviews 7 --repo OTHER-OWNER/REPO
gh-agent public search issues 'timeout is:open' --repo OTHER-OWNER/REPO
```

A view prints a JSON object. Add `--comments` to either view for up to 200 conversation comments, oldest first. Lists print an array of up to 30 open items. Search prints a JSON object with up to 30 matches. A diff prints text and stops at 1 MiB. `pr reviews` prints the reviews and up to 100 of the newest review comments; a reply to one takes its `id` as `--comment-id`. See the [output fields](reference.md#gh-agent-public).

GitHub allows 60 anonymous REST requests per hour per IP address, with a separate limit of 10 searches per minute. Each command uses one request, plus up to two for comments. `pr reviews` uses two, and `pr checks` four. If GitHub reports a spent limit, wait for the reset. The command does not retry.

The `gh` wrapper refuses `gh api repos/OTHER-OWNER/REPO/...` for an ungranted repository. Do not reach one with `gh api graphql` or another endpoint either: the wrapper cannot read a repository from a GraphQL query, so the request carries this checkout's token.

### Read the CI of another owner's pull request

`gh-agent public pr checks` reads the pull request's current head commit, then that commit's check runs, commit statuses, and Actions runs, without a credential. Replace `OTHER-OWNER/REPO` and `7`:

```sh
gh-agent public pr checks 7 --repo OTHER-OWNER/REPO
```

Report the `conclusion`, not one listing. Only `success` means that every reported item passed:

- `action_required` means that a maintainer must approve the runs. They have no jobs yet.
- `checks_only` means that check runs passed but no Actions run or status exists. Workflows that have not run produce no check runs.
- `none` means that GitHub reports no CI for the commit yet.

See all [conclusion values](reference.md#gh-agent-public).

Right after a push, GitHub can still report the previous head commit. Check that `headSha` is the commit you pushed, and run the command again if it is not.

To read why a job failed, pass the check run's `id` to `gh-agent upstream run log`. GitHub serves job logs only to signed-in callers, so this command uses the route's daily token inside the daemon and asks for approval like an upstream write. It prints the last 1 MiB of the log:

```sh
gh-agent upstream run log 4242 --repo OTHER-OWNER/REPO
```

To follow CI until it settles, add `--watch`. It takes a snapshot every 3 minutes for up to 10 rounds and follows a push to the pull request. It stops early when the anonymous rate limit cannot pay for another round. A watch can take about 27 minutes, so run it as a background command. A snapshot uses 4 of the 60 anonymous requests per hour, and a full watch uses 40.

Each Actions run has a `url` for its page and a `jobsUrl` that lists its jobs without a credential. Replace `JOBS_URL`:

```sh
curl -fsS --netrc-file /dev/null -H 'Accept: application/vnd.github+json' 'JOBS_URL'
```

`--netrc-file /dev/null` keeps curl from sending a `~/.netrc` entry. Run and job logs return HTTP 403 without a credential, so report that limit instead of reading the logs another way.

## Work as a GitHub App bot

In a checkout that a `githubApps` route grants, plain `git` and `gh` use the App's `default` permission set. Commits and tags carry the bot's name and email and are unsigned.

For a task that needs more permissions, name the route and a permission set:

```sh
agent-credentials-broker github-app run bot workflows -- git push origin BRANCH
```

The token lasts for that one command. To see the route's isle, the cached token's expiry, and any failed revocation, run `agent-credentials-broker github-app status bot`.

## Check access

These commands confirm that a credential works, without changing anything:

```sh
"$BROKER_BIN/agent-credentials-broker" identity NAME
"$BROKER_BIN/agent-credentials-broker" remote-head OWNER/REPO
"$BROKER_BIN/agent-credentials-broker" bitbucket-read
```

- `identity NAME` confirms that the token of the route `githubIdentities.NAME` belongs to its `login`. With one route, `NAME` is optional. A matching login does not prove that an organization approved the token.
- `remote-head OWNER/REPO` confirms that the route that lists the repository in `gitRepositories` can read it.
- `bitbucket-read` confirms that the `bitbucketRead` credential can read its private repository. It does not test push or pull request permissions.

In a routed shell, run `gh auth status` to check the selected GitHub login. See [which auth options the wrappers allow](reference.md#gh-and-bkt).

## Exclude a checkout

To keep a checkout's own Git configuration in agent shells, for example because another tool manages its credentials, exclude it:

```sh
node "$BROKER_BIN/checkout-route.mjs" exclude /absolute/path/to/checkout
```

The exclusion covers the checkout's linked worktrees and survives edits to `config.json`. To route the checkout again, run `node "$BROKER_BIN/checkout-route.mjs" include /absolute/path/to/checkout`. Either change applies to new agent shells. To see what a new shell would get, run the same command with `show`.

## Continue after the lease ends

When an isle is locked or expired, an operation that needs it stops and names the isle:

```text
agent-credentials-broker: keeper/work is locked. Unlock it in Work Status or the configuration app, then run the command again.
```

Git stops without falling back to your desktop credentials. Commands such as `gh-agent upstream` exit 75.

1. Unlock the named isle in Work Status or on the configuration app's home screen.
2. If the interrupted command was a write, check the target first. The write may have succeeded. A message that ends with `check GitHub before retrying the write.` says so.
3. Run the command again.

## Change a Keychain item

Run `"$BROKER_BIN/agent-credentials-broker" keychain-set ISLE 'ITEM NAME'` with the isle password. Renew the isle in Work Status only after the command succeeds. If it fails, see [Keychain troubleshooting](troubleshooting.md#keychain).

To turn off Touch ID, run `"$BROKER_BIN/agent-credentials-broker" keychain-touchid ISLE off` and remove `touchID` from the isle's settings.

## Reset a Keychain isle

If you lose an isle password, delete each of its items and set them up again:

1. For each item, run `"$BROKER_BIN/agent-credentials-broker" keychain-delete ISLE 'ITEM NAME'`. Deletion asks for no password. Make sure you can replace the credentials first.
2. Set up the items again with a new isle password, as [Keychain](setup.md#keychain) describes. The first `keychain-set` removes the old Touch ID setup.
3. If you use Touch ID, run `keychain-touchid ISLE on` again.
4. Unlock the isle in Work Status.

## Remove the launch agent

A standalone install, `bun run install-extension -- --standalone`, starts the daemon with a launch agent that the configuration app registers. macOS lists it under **System Settings → General → Login Items**. An install without `--standalone` does not unload an agent that is already loaded: it keeps starting the daemon at login, and `daemon.lock` keeps a harness from starting a second one.

To remove the agent, for example before you switch to a harness such as OpenChamber, run the following in a terminal. Replace `BROKER_BUNDLE_ID` with the broker's bundle ID. Removing the agent stops the daemon, which locks every isle.

```sh
launchctl bootout "gui/$(id -u)/BROKER_BUNDLE_ID.daemon"
rm ~/Library/LaunchAgents/BROKER_BUNDLE_ID.daemon.plist
```
