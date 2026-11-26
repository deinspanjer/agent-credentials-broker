# Design

## Context

See `proposal.md` for the motivation and `specs/github-apps/spec.md` for the behavior. Default routing of agent shells is in the `checkout-routing` spec, and the routed `gh` and `bkt` in the `provider-clis` spec; both already exist. What exists in the source:

- **A lease holds strings.** An isle's unlock returns `map[string]string` (`stores.go`, `readIsle`). The Keeper helper accepts any custom field whose value is exactly one non-blank string and returns it untrimmed (`service/keeper-recipient.cjs`, `selectFields`). It does not check the field type. `clear(l.values)` on lock drops references; Go gives no guarantee that the bytes are overwritten, for this key or any credential today.
- **An unlock can refuse a configuration that only its values reveal.** `broker.unlock` already fails an unlock when `githubUpstream` and `githubIdentity` hold the same token, and keeps the isle's earlier lease.
- **Two endpoints hand out tokens.** `/git-credential` (`git_credential.go`) and `/cli-credential` (`cli_credential.go`) select a credential through `config.gitIdentity(repo, gitCredential)`, which checks `githubIdentity` and then named identities. Validation (`git.go`, `validateGitHubGrants`) rejects any overlap between identities.
- **Route results come from `shell-grants`.** `route_config.go` prints each route's host, owner, repositories, and public key. `tools/checkout-route.mjs` (`select`) takes the first grant that matches. A remote with an empty key has no signer, and the include then writes no signing settings, so the checkout's own signing applies. A user's global Git configuration may turn signing on, so a no-signer remote would sign with the user's own key.
- **The daemon has no log.** `service/main.js` starts `serve` with `stdio: 'ignore'`. Nothing the daemon prints reaches anyone.
- **The HTTP server bounds each request.** `serve` sets `WriteTimeout` to the request timeout plus five seconds, and `socketClient` disables keep-alives.
- **`serve` locks on exit.** It defers a `lock` request and stops on `SIGINT` or `SIGTERM`.

### GitHub facts this design relies on

Each was read from the source named, in November 2026.

| Fact | Source |
| --- | --- |
| A JWT for an App must be signed with RS256. `iat` is the creation time; GitHub recommends 60 seconds in the past against clock drift. `exp` must be no more than 10 minutes in the future. `iss` is the client ID or the app ID; GitHub recommends the client ID. A JWT goes in `Authorization: Bearer`. | [Generating a JSON Web Token (JWT) for a GitHub App](https://docs.github.com/en/apps/creating-github-apps/authenticating-with-a-github-app/generating-a-json-web-token-jwt-for-a-github-app) |
| `POST /app/installations/{installation_id}/access_tokens`, authenticated by a JWT, takes `repositories` (repository **names**, up to 500) or `repository_ids`, and `permissions`, a map of permission name to level. A token cannot get repositories or permissions that the installation lacks. Without `permissions`, it gets all of the App's permissions; without `repositories`, all of the installation's repositories. Success is 201; failures are 401, 403, 404, and 422. | [Create an installation access token for an app](https://docs.github.com/en/rest/apps/apps#create-an-installation-access-token-for-an-app) |
| The 201 answer holds `token`, `expires_at`, `permissions`, `repository_selection` (`all` or `selected`), and `repositories` (each with `full_name`). Installation tokens expire one hour after creation. | Same page; [Authenticating as a GitHub App installation](https://docs.github.com/en/apps/creating-github-apps/authenticating-with-a-github-app/authenticating-as-a-github-app-installation) |
| Permission names and levels for the token. Repository permissions: `actions`, `administration`, `artifact_metadata`, `attestations`, `checks`, `code_quality`, `codespaces`, `contents`, `dependabot_secrets`, `deployments`, `discussions`, `environments`, `interaction_limits`, `issue_fields`, `issues`, `merge_queues`, `metadata`, `packages`, `pages`, `pull_requests`, `repository_custom_properties`, `repository_hooks`, `repository_projects`, `secret_scanning_alerts`, `secrets`, `security_events`, `single_file`, `statuses`, `vulnerability_alerts`, `workflows`. Levels are `read` and `write`, except `workflows` (`write` only) and `repository_projects` (`read`, `write`, `admin`). The rest of the list (`members`, `organization_*`, `enterprise_*`, `custom_properties_for_organizations`, `email_addresses`, `followers`, `git_ssh_keys`, `gpg_keys`, `profile`, `starring`) are organization, enterprise, or account permissions. | Same page, body parameter `permissions`; the four classes from [Choosing permissions for a GitHub App](https://docs.github.com/en/apps/creating-github-apps/registering-a-github-app/choosing-permissions-for-a-github-app) |
| `DELETE /installation/token`, authenticated by the token itself, revokes it; success is 204. | [Revoke an installation access token](https://docs.github.com/en/rest/apps/installations#revoke-an-installation-access-token) |
| Git over HTTPS takes an installation token as the password with the username `x-access-token`, and needs the **Contents** permission. Editing `.github/workflows` needs the **Workflows** permission. | [Authenticating as a GitHub App installation](https://docs.github.com/en/apps/creating-github-apps/authenticating-with-a-github-app/authenticating-as-a-github-app-installation); [Choosing permissions](https://docs.github.com/en/apps/creating-github-apps/registering-a-github-app/choosing-permissions-for-a-github-app) |
| Since October 2026 every new installation token has the stateless form `ghs_APPID_JWT`, about 520 characters, of varying length. Permissions, repository scoping, the one-hour expiry, and the endpoint are unchanged. Clients must treat tokens as opaque. | [Stateless GitHub App installation tokens rolled out](https://github.blog/changelog/2026-10-02-stateless-github-app-installation-tokens-rolled-out/); [Notice about upcoming new format](https://github.blog/changelog/2026-04-24-notice-about-upcoming-new-format-for-github-app-installation-tokens/) |
| The REST version header in current examples is `X-GitHub-Api-Version: 2026-03-10`. | The JWT and installation pages above |

`DELETE /installation/token` invalidates a stateless token at once: the next request with that token gets a 401.

## Goals / Non-Goals

**Goals:**

- Plain `git` and `gh` in an agent shell in the App's checkout act as the bot with its default set, commit unsigned as the bot, and never use another identity's token.
- The recipes' elevated commands get a token of their set for one command through `github-app run`.
- The App key stays in the daemon; only installation tokens leave it.
- Every token the daemon hands out is no broader than its request and at most one hour long, and is revoked when its isle locks.

**Non-Goals:**

- Policy signing, file-set integrity approvals, a command guard, an event log, file attachments, phone mode and pairing, a menu bar, and a per-call Touch ID for workflows.
- User-to-server App tokens, App webhooks, and GitHub Enterprise Server.
- Handing out an arbitrary secret, or delivering a token in a file.

## Decisions

### Configuration shape

```json
"githubApps": {
  "bot": {
    "credential": "work.app-key",
    "appId": 123456,
    "clientId": "Iv23EXAMPLECLIENTID",
    "installationId": 7654321,
    "repositories": ["EXAMPLE-ORG/REPO"],
    "permissionSets": {
      "default": { "contents": "write", "pull_requests": "write", "metadata": "read" },
      "workflows": { "contents": "write", "workflows": "write", "metadata": "read" }
    },
    "commitIdentity": { "name": "EXAMPLE-APP[bot]", "email": "BOT_USER_ID+EXAMPLE-APP[bot]@users.noreply.github.com" }
  }
}
```

The isle maps the credential to the key's field, for example `"work.app-key": "KEY_FIELD_LABEL"` in the work isle's `fields`.

- Route and set names follow the identity-name rule: non-empty, no slash, no control character.
- `repositories` are exact and share one owner, because the endpoint takes repository names within the installation's account.
- `default` is a reserved set name, not a separate `defaultSet` key: one less key, and a recipe that says `default` reads as what it gets.
- Every set maps `metadata` to `read`. GitHub gives every installation token metadata read, so a set without it would be refused after minting by the answer check. The broker rejects such a set at configuration load instead, and `docs/setup.md` says so.
- `commitIdentity` is required, with `name` and `email`. Both the route and `github-app run` set it as author and committer, so a bot commit never carries the user's name.
- The route has no signing keys, and the unknown-key rule rejects `signingCredential` and `signingKey`. That is how a work signing key never attaches through an App route.
- The permission list is the repository subset of GitHub's list, pinned in the source, plus `issue_fields`, which GitHub accepts for a repository-scoped installation token although its published API description does not list it. Organization and account permissions would reach past the route's repositories, so they are refused. When GitHub adds a repository permission, the broker needs an update before a set can name it.

### The key: any store, checked at unlock, used only to sign

The key is an ordinary credential name mapped by any isle. A Keeper isle maps it to a custom field of any type that holds the PEM with its line breaks, such as one of type `secret`. The 1Password store works the same way if its reference resolves to the PEM, which costs nothing to support.

At unlock or renewal, before the new values replace the lease, the daemon parses each App key that the isle maps. It trims surrounding whitespace, then requires exactly one unencrypted PEM block and nothing else: `RSA PRIVATE KEY` (PKCS#1) or `PRIVATE KEY` (PKCS#8) holding an RSA key of at least 2048 bits. A failure fails that unlock with fixed text and keeps the earlier lease, as the upstream-token check does. The parsed key lives on the lease beside its values and is dropped with them.

Validation also refuses a key credential that any other route names. Without that rule, a mistyped `credential` in a named identity would hand the PEM to Git as a password.

### Minting

The JWT header is `{"alg":"RS256","typ":"JWT"}`. Claims: `iat` = now − 60 s, `exp` = now + 9 min (inside GitHub's 10-minute limit with a minute of margin), `iss` = `clientId`, else the decimal `appId`. The daemon signs with `crypto/rsa` PKCS#1 v1.5 over SHA-256.

The request: `POST https://api.github.com/app/installations/INSTALLATION_ID/access_tokens`, headers `Authorization: Bearer JWT`, `Accept: application/vnd.github+json`, `X-GitHub-Api-Version: 2026-03-10`, body `{"repositories": [NAMES], "permissions": SET}`. No redirect, a 15-second timeout, a 1 MiB answer limit, one attempt. Lock detaches the mint immediately. The bounded HTTP request can still finish so the daemon can revoke a token GitHub already issued. The caller gets 75, never that token.

Fixed messages, exit 69, by status: 401 "GitHub rejected the App's JWT; check appId, clientId, the key, and the Mac's clock."; 404 "GitHub did not find the App installation."; 403 or 422 "GitHub refused the requested repositories or permissions."; anything else "GitHub did not issue an installation token." No GitHub body is forwarded.

### Checking GitHub's answer

GitHub promises a token no broader than the installation, not one no broader than the request. The daemon checks the request itself:

- Every key in `permissions` is in the set at an equal or lower level (`read` < `write` < `admin`).
- `repository_selection` is `selected`, and each `repositories[].full_name` matches a route repository, case-insensitively. A missing `repositories` fails.
- `expires_at` is in the future and no later than 61 minutes after the request was sent. GitHub sets it one hour after its own mint time, which is always later than the send time by the request's latency, so an exact one-hour bound would refuse every token. The extra minute absorbs latency and clock drift.
- `token` is non-empty and has no control character. Its form and length are not checked; GitHub says to treat it as opaque.

A failure requests revocation of the token (one DELETE) and returns 77 with “GitHub issued a token broader than the request; the broker requested revocation.” The diagnostic records failures. The message does not claim that GitHub confirmed revocation.

### The default set is cached; concurrent callers share one mint

A cache entry per route holds the `default` token, its expiry, and the isle it came from. A request reuses it while at least 15 minutes remain, so a command that starts with it has at least that long. A request that finds a mint in flight waits for it. A renewal keeps the cache. A Git `erase` for the cached token, which Git sends after GitHub rejects it, drops the entry, so a token revoked outside the broker is replaced at the next request. A configuration change that alters a route's App, installation, repositories, or `default` set, applied at the next unlock or renewal, revokes and drops that route's entry.

"No token outlives its isle's lease" is met by revocation at the lease's end, not by refusing to mint. GitHub fixes the lifetime at one hour, so a token minted in the last hour of a lease would otherwise outlive it. Refusing to mint then would make the bot unusable for the last hour of every lease.

### A non-default token is held by its command's connection

`github-app run NAME SET -- ...` for a set other than `default` opens `POST /github-app/command` on the socket and keeps it open for the life of the command. The daemon returns the fresh token to `run` for either tool and holds the connection. When the connection closes or the isle ends, the daemon revokes the token. The handler lifts the server's write deadline for this route. There is no lease ID, release call, or command timer.

For these sets, `run` stays the parent of Git or `gh`: it starts the child, forwards `SIGINT`, `SIGTERM`, and `SIGHUP`, waits, and exits with the child's code. The process group and terminal are unchanged.

`run` receives the token over its own connection and hands it to its child through the child's environment, for Git as for `gh`. For `gh` that is `GH_TOKEN`, as in the routed wrapper. For Git, `run` sets a per-command credential helper, scoped to the route's repository URLs, that is the broker's own helper in a form that reads the token from its environment and makes no request to the daemon. That helper applies the same host and repository checks as the routed helper and prints `quit=true` for anything else. The daemon therefore never serves a per-command token to a helper that connects on its own: `credential --github-app NAME SET` with a set other than `default` always gets `quit=true`.

The token is visible to the command and to every process it starts, which is also true of `GH_TOKEN` for `gh` and of any token that Git receives. It ends when the command's connection closes.

Alternatives:

- **A lease ID with acquire, release, and a fallback timer.** A recipe must release in a trap, and a timer either revokes a token in the middle of a slow push or adds nothing over the token's own hour. Not chosen.
- **The daemon identifies the helper by its peer process** and walks its parent processes to find the open command. It keeps the token out of Git's environment, but every child of the command passes the same check, so it protects nothing that the environment does not, and it adds process inspection and a second daemon request to every Git operation. Not chosen.

The broker adds no prompt. The daemon cannot tell who calls it; the harness's permission prompt on the recipe is the gate.

### Revocation

Lock, expiry, and renewal-with-change detach the affected tokens under the mutex, then revoke them in the background: one `DELETE https://api.github.com/installation/token` per token, authorized by that token, 10-second timeout, no retry. 204 and 401 count as revoked. Anything else is a failure. Expired tokens are skipped. On `SIGINT` or `SIGTERM`, `serve` locks and then waits at most 10 seconds for these requests.

The daemon keeps the latest failure per route in memory: set, time, and the token's expiry. `github-app status` reports it; the next lock or unlock does not clear it, only a daemon restart does. It is not written to disk. A file would be a new kind of state, read by nobody else, and a failure at daemon exit could still not be reported before the process ends. The one-hour expiry bounds a failed revocation. `SIGKILL` and power loss revoke nothing.

Stored tokens keep today's behavior. A lock clears them from memory and revokes nothing at their provider; a copy made during the lease stays valid until it expires or the user revokes it.

### github-app run

```text
agent-credentials-broker github-app run NAME SET -- git ARGS...
agent-credentials-broker github-app run NAME SET -- gh ARGS...
agent-credentials-broker github-app status NAME
```

No other program follows `--`. `run` reads no route result, so it works in an excluded checkout and outside the default route.

**Git.** `run` appends command-scoped entries through `GIT_CONFIG_COUNT`, which outrank every configuration file:

| Setting | Value |
| --- | --- |
| `protocol.ssh.allow` | `never` |
| `url.https://github.com/OWNER/REPO.git.insteadOf` | `git@github.com:OWNER/REPO.git`, `git@github.com:OWNER/REPO`, `ssh://git@github.com/OWNER/REPO.git`, `ssh://git@github.com/OWNER/REPO`, for each route repository |
| `credential.helper` | Reset, then the App helper for the chosen set. The helper stops Git for any ungranted URL. |
| `credential.https://github.com.useHttpPath` | `true` |
| `commit.gpgSign`, `tag.gpgSign` | `false` |
| `user.name`, `user.email` | `commitIdentity` |
| `http.followRedirects`, `http.extraHeader` | Disable redirects and clear inherited authorization headers. |

For `default`, the helper asks the daemon for the named route's cached token. For another set, the child helper uses the connection's token and exact URL grants from its environment and makes no daemon request. Either helper returns `x-access-token` only for a granted `https://github.com/OWNER/REPO` URL. Otherwise it prints `quit=true`. Git runs from the shell's `PATH`.

The credential-helper reset applies to every URL, not just GitHub. Otherwise a different URL could reach the user's own helper. The parent also disables interactive credential prompts. Other Git arguments and checkout-local effects stay native.

A separate helper form for recipes was not chosen: a recipe would have had to write the same six settings itself, and getting one wrong (an SSH remote, a leftover helper) sends the push as the user.

**gh.** `run` selects the target from `--repo`, `-R`, `GH_REPO`, or the route's only repository, with the parser of the routed `gh`. It builds the environment with the routed `gh`'s cleaning and `STATE/cli/gh`, sets `GH_TOKEN`, `GH_HOST=github.com`, and `GH_REPO`, and runs `tools.gh`. For `default` it replaces itself with `gh`; for another set it stays the parent. Commands that need a user, such as `gh pr list --author @me` or `gh auth status`'s login, fail with an installation token, as they would for any bot.

### Exit codes and messages

| Code | When |
| --- | --- |
| 64 | Wrong usage, a program other than `git` or `gh`, or several route repositories and no named `gh` target. |
| 69 | The daemon is unreachable ("the broker is not running", no isle named), the answer is unusable, `tools.gh` is missing, or a mint failed. |
| 75 | The key's isle is locked or expired, or the lease ended during the mint. The line names the isle and says to unlock it in Work Status. The locked reply carries the isle and the operation `github-app`, so `request-isle-unlock` applies unchanged. |
| 77 | Unknown route or set, an ungranted target, or a token broader than the request. |

These are the codes in `docs/reference.md` today. A transport failure is never reported as 75.

### github-app status, and no event log

```json
{"route":"githubApps.bot","isle":"keeper/work","state":"unlocked","expires":"2026-11-25T17:00:00Z",
 "tokenExpires":"2026-11-25T15:30:00Z","commands":0,
 "revocationFailure":{"set":"workflows","at":"2026-11-25T14:02:11Z","validUntil":"2026-11-25T14:55:03Z"},
 "overrides":["githubIdentities.work"]}
```

`tokenExpires`, `revocationFailure`, and `overrides` appear only when they apply. The command exits 0 when unlocked and 75 when locked; it prints the object in both cases, so a locked route still shows an earlier failure. It is a diagnostic for people. No program reads it, and its fields are not a stable interface.

A log line per mint, reuse, lease, release, and revoke was not added. The daemon has no log sink: its output is discarded, and a log file would be new state on disk. The events that matter already surface: a refusal or failure prints its line to the command that hit it, `status` carries the only event that outlives its command (a failed revocation), and GitHub attributes each action to the bot.

### An exact App repository beats a wildcard identity

- **Validation** becomes the rule in the `github-identities` delta: an App repository may overlap only a named identity's `OWNER/*`.
- **Lookup**: the credential helper and `/cli-credential` check `githubApps` before `config.gitIdentity`. A match never falls through: a locked App isle answers 75.
- **Stale lease protection:** the App checkout's helper and routed `gh` identify the App they expect from the checkout route. If configuration on disk changed before the daemon applied it, the daemon refuses a mismatch instead of serving the work wildcard's token.
- **Route results**: `shell-grants` lists App grants first, with `route: "githubApps.NAME"`, the commit identity, and a reserved signer marker. `select` in `tools/checkout-route.mjs` then matches the exact App grant before the wildcard. The marker makes the remote its own signer, so an App remote beside any other remote refuses the checkout, as in the `checkout-routing` delta.
- **The include for an App remote** sets `commit.gpgSign=false`, `tag.gpgSign=false`, `user.name`, and `user.email` from `commitIdentity`. These settings are load-bearing: without them a user's global configuration that turns signing on signs with the user's key under the user's name.
- **Reporting**: `show` prints `githubApps.NAME (overrides githubIdentities.work)` for the remote with `unsigned as NAME <EMAIL>`, and `status` lists `overrides`.

An exception list on a named identity (`exceptRepositories`) was not chosen: it is a second way to say the same thing, and the App route still has to name the repository.

### What a caller can obtain

As for every credential, the daemon does not authenticate callers; this is the reach of any process that runs as the user during the key's lease.

| Credential | What a caller can get |
| --- | --- |
| App private key | Nothing. Never the key or a JWT. |
| App installation token | The `default` token, for Git or `gh`, scoped to the route's repositories and the set. A token for another set, to a process inside one open `run` command. Each at most one hour, revoked at lock. |

## Risks / Trade-offs

- [A token in `gh`'s environment is readable by processes that run as the user, and Git's helper output reaches Git] → The same reach as the identity tokens today, with a shorter life and narrower scope.
- [A child of a `run` command can get that command's token] → The same reach as `gh`'s environment. The token is revoked when `run` ends.
- [The cached `default` token outlives a lock if revocation fails] → `status` reports it with its expiry. At most one hour.
- [A clock off by more than a minute fails every mint, through the JWT or the expiry check] → The 401 message names the clock. macOS keeps time by NTP.
- [GitHub adds a repository permission the broker does not know] → The broker rejects it until its permission list is updated.
- [The App's installation loses a repository or permission] → GitHub answers 422 and the command exits 69; the message names repositories or permissions.
- [`SIGKILL` of the daemon revokes nothing] → Tokens expire within an hour; `docs/design.md` lists it under known limits.
- [`GIT_AUTHOR_*` or `GIT_COMMITTER_*` set in a command's environment outrank `user.name` and `user.email`] → Only an explicit choice in that command sets them; agent shells do not inherit them from the route.
- [Including the checkout sends its plain Git and `gh` to the bot] → That is the intent. `show` names the override before the user includes it.
- [A long-lived Bun process reused the old route generator after a signed rebuild] → The tool's new file stamp correctly invalidated the route, but Bun reused the old module at that path despite a different import-URL query. The old code consumed the new App grant as a signer. On a cache miss, the plugin now runs the installed generator in a fresh Node.js process. It uses the existing `buildRoute` export and writes no runtime code files. The warm path still starts no subprocess. OpenCode 2.4.1 watches and reloads the local plugin entry itself, so later generator rebuilds only need a new agent shell.
