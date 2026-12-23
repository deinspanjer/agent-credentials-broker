# Reference

This document describes the broker's files, configuration, commands, exit codes, Work Status labels, and checkout routes. `STATE` means `~/.local/state/agent-credentials-broker`. `PREFIX` defaults to `~/.local/opt/agent-credentials-broker`, and `BROKER_BIN` is `PREFIX/current/bin`.

## Files

| Path | Content |
| --- | --- |
| `STATE/` | State directory. It must be a real directory, owned by you, with mode `0700`. The broker refuses any other owner, mode, or a symbolic link. |
| `STATE/config.json` | Configuration. |
| `STATE/broker.sock` | The daemon's Unix socket, mode `0600`. |
| `STATE/daemon.lock` | Lock file. One daemon runs at a time. |
| `STATE/config.lock` | Lock file. Programs that save `config.json` through the configuration package take turns, and each saves only over the file that it read. |
| `STATE/routes/default/` | Route results (`.json`), granted Git settings (`.gitconfig`), agent-shell settings for public upstream reads (`.shell.gitconfig`), and exclusion markers (`.exclude`), named by the SHA-256 of the checkout's real Git common directory. |
| `STATE/cli/` | Private configuration directories for `gh` and `bkt`. Neither stores a login token. |
| `STATE/sign-*/` | Socket directory of a private SSH agent. It exists only while that signer runs. |
| `PREFIX/versions/VERSION-BUILD/` | Immutable package. The manifest ID is `agent-credentials-broker`. |
| `PREFIX/current` | Symbolic link to the latest installed package. |
| `PREFIX/starter` | How this installation starts the daemon: `harness`, where a harness such as OpenChamber starts and stops it, or `launch-agent`, where the configuration app's launch agent starts it. Each install writes it. |
| `BROKER_BIN/` | Installed `agent-credentials-broker`, `gh`, `bkt`, `gh-agent`, `broker-ssh-keygen`, `git-remote-agent-credentials-broker-refused`, `keeper-recipient`, and `routed-shell.sh`. A signed build adds `AgentCredentialsBroker.app`. |
| `~/Applications/Agent Credentials Broker.app` | The configuration app, from a signed install. A harness opens it by its bundle ID, `BROKER_BUNDLE_ID.config`, wherever you move it. |
| `~/Library/LaunchAgents/BROKER_BUNDLE_ID.daemon.plist` | The launch agent that the configuration app registers when the starter is `launch-agent`. It runs `PREFIX/current/bin/agent-credentials-broker serve` at login. `BROKER_BUNDLE_ID` is the broker's bundle ID. |

## Build

`bun run install-extension [-- [--standalone] [--prefix DIR]]` installs locked build dependencies, publishes a complete package in a new directory, switches `current`, and writes `PREFIX/starter`: `harness`, or `launch-agent` with `--standalone`, for a Mac without a harness. A signed install also installs the configuration app at `~/Applications/Agent Credentials Broker.app`, and replaces an installed app only after the new bundle verifies. The install does not activate the package in OpenChamber. `bun run install-extension -- --prune [--prefix DIR]` retains `current` and one previous build. It does not check which packages other processes still use.

For local development, `bun run build` writes programs to the checkout's `bin/` and the Work Status page to `status/`. `bun run build -- --out DIR` writes the programs to `DIR` and the page to `DIR/status/` for testing. `--prefix DIR` names the installation whose `starter` and `current` a signed build's configuration app uses; it defaults to `~/.local/opt/agent-credentials-broker`. Neither command installs the extension.

Without signing variables, the build requests no Keychain entitlement and builds no configuration app. To build for the Keychain store, set all three variables. Setting only some fails the build.

| Variable | Value |
| --- | --- |
| `BROKER_SIGNING_IDENTITY` | The **Developer ID Application** signing identity. |
| `BROKER_PROVISIONING_PROFILE` | Path to the Developer ID provisioning profile for the broker's explicit App ID, `BROKER_BUNDLE_ID`. |
| `BROKER_CONFIG_PROVISIONING_PROFILE` | Path to the Developer ID provisioning profile for the configuration app's explicit App ID, `BROKER_BUNDLE_ID.config`, in the same team. |

A signed build puts the executable in `AgentCredentialsBroker.app`, and `agent-credentials-broker` links to it. The command paths are unchanged. It also builds the configuration app, `Agent Credentials Broker.app`. Both bundles are signed for exactly one Keychain access group, the broker's `TEAM_ID.BROKER_BUNDLE_ID`, and the build refuses a profile that does not authorize it. A build without those variables has no such bundles and does not support the Keychain store. If signing or signature verification fails, the previous output and `current` stay unchanged.

## config.json

The file is one JSON object. The broker reads it at each unlock, renewal, and status request, and at each new agent shell. It rejects unknown keys and routes that name a credential that no isle maps. While the file is invalid, Work Status shows every failure, as [`config-check`](#config-check) lists them, and offers no unlock method. Every unlocked isle keeps its lease.

A valid change to routes takes effect at the next successful unlock or renewal. To move a credential to another isle, or to change which secret a route uses, lock every isle before the edit, then unlock the isles that you need.

| Example | Shows |
| --- | --- |
| [`config.example.json`](../config.example.json) | One Keeper isle for your own GitHub repositories, upstream posts, and commit signing. |
| [`testdata/work/config.json`](../testdata/work/config.json) | Personal and work isles, a GitHub organization, a Bitbucket workspace, and a shared work signer. |
| [`testdata/onepassword/config.json`](../testdata/onepassword/config.json) | A Keeper isle beside a 1Password isle with both unlock methods. |
| [`testdata/github-app/config.json`](../testdata/github-app/config.json) | A GitHub App route with two permission sets. |
| [`testdata/bitbucket/config.json`](../testdata/bitbucket/config.json) | A Bitbucket read check only. |

### leaseHours

Optional whole number of hours, from 1 to 2,562,047. The default is 8. An isle's own `leaseHours` overrides it for that isle.

### stores

Required object. The keys are store types: `keeper`, `keychain`, and `onepassword`. Use `{}` to configure no store.

Each store type holds a required `isles` object with at least one named isle. The broker names an isle `TYPE/NAME`. An isle name cannot contain a slash or a control character. Each isle has a `fields` object that maps credential names of your choice to locators in that store. A credential name can be mapped by only one isle across all stores.

Each locator must resolve to exactly one non-empty value. Otherwise the unlock fails, and the isle keeps its earlier values and deadline. The broker loads only the mapped values.

### stores.keeper.isles.NAME

| Key | Type | Meaning |
| --- | --- | --- |
| `record` | string | The 22-character record UID from your vault. Required for the Keeper Commander method. A One-Time Share does not use it. |
| `fields` | object | Credential names mapped to field mappings. At least one. |
| `leaseHours` | integer | Optional lease length for this isle. |

Each mapping is an object with exactly one key:

- `{"custom": "LABEL"}` selects the custom field with that label. The label matches exactly as written, including case and spaces.
- `{"standard": "TYPE"}` selects the record's standard field of that type, such as `password` for the Password of a login record.

```json
"fields": {
  "github.daily": {"custom": "EXACT LABEL OF THE TOKEN FIELD"},
  "github.upstream": {"standard": "password"}
}
```

Each mapping must select exactly one field with one non-empty value. A standard field and a custom field with the same label stay distinct. Both unlock methods read both kinds. A string, an object with both keys or with no key, and any other key fail [`keeper-mapping`](troubleshooting.md#configuration).

### stores.onepassword.isles.NAME

| Key | Type | Meaning |
| --- | --- | --- |
| `account` | string | Desktop app account name or UUID. Enables the **1Password** method on the Mac. |
| `serviceAccount` | boolean | When `true`, enables the **service account token** method. |
| `fields` | object | Credential names mapped to secret references. At least one. |
| `leaseHours` | integer | Optional lease length for this isle. |

The isle needs `account`, `serviceAccount`, or both. A reference has the form `op://VAULT/ITEM/FIELD` or `op://VAULT/ITEM/SECTION/FIELD`, where each part is a non-empty name or ID. Queries, fragments, and control characters are not accepted. The broker sends the reference as written. 1Password matches names without regard to case, and IDs survive a rename. A field that you pick in the configuration app is stored by IDs: `op://VAULT_ID/ITEM_ID/FIELD_ID`, or `op://VAULT_ID/ITEM_ID/SECTION_ID/FIELD_ID` for a field in a section.

| References in | **1Password** on the Mac | **service account token** |
| --- | --- | --- |
| The built-in Personal, Private, or Employee vault, or the default Shared vault | Works if the signed-in person can read the vault. | Not readable. |
| A vault granted to the service account | Works if the signed-in person can read the vault. | Works. |

An unlock uses only the method that you select. It never retries through the other method.

### stores.keychain.isles.NAME

The Keychain store needs the [signed build](#build) and a logged-in macOS user session.

| Key | Type | Meaning |
| --- | --- | --- |
| `fields` | object | Credential names mapped to exact item names in this isle. At least one. |
| `touchID` | boolean | Optional, default `false`. When `true`, Work Status offers **Touch ID** before **Keychain password**. |
| `leaseHours` | integer | Optional lease length for this isle. |

Item names are case-sensitive and belong to the isle. Every item in an isle uses the same isle password, 1 to 190 bytes of UTF-8. The password is not a configuration setting.

### Credential roles

Each route's `upstreamCredential`, each signing passphrase, and each `githubApps` private key need separate names and store locators from one another and from every `githubIdentities.NAME.credential`, `bitbucketGit.credential`, and `bitbucketRead.credential`. Two routes cannot share an `upstreamCredential`. Routes that name the same signing pair [share one signer](#githubidentities) and its passphrase.

GitHub routes can share a `credential` only for the same login. Bitbucket Git and read can share a token for the same account when both routes read its stored format. GitHub and Bitbucket cannot share a token binding. See the [role matrix](design.md#route-by-operation-never-by-retry).

The broker compares locators without reading the store:

- **Keeper:** the same record UID and the same mapping: a custom field's exact label, or a standard field's type. Without a record UID, a mapping identifies a locator only within its isle.
- **1Password:** the same exact `op://` reference, even across isles. Different references to the same field, such as a title and an ID, are not detected offline.
- **Keychain:** the same exact item name within the same isle.

### tools

Optional object with up to three keys: `gh`, `bkt`, and `keeper`, the absolute paths to the GitHub CLI, the Bitbucket CLI, and Keeper Commander. A configured path wins. Without one, the broker looks in `/opt/homebrew/bin`, then `/usr/local/bin`. It never searches `PATH`. A relative path or a bare program name is invalid.

A path takes effect for an isle at its next unlock or renewal. A missing program fails only the operations that need it: a One-Time Share does not need Keeper Commander, and Git does not need `gh`.

### GitHub terms

The GitHub settings below use three terms.

- **Login:** the GitHub account that a token belongs to, such as `deinspanjer`. Every personal access token belongs to exactly one login. The broker asks GitHub which login a token belongs to, so that it can refuse a token that belongs to another login.
- **Owner:** the first half of a repository name: `deinspanjer` in `deinspanjer/agent-credentials-broker`, or the organization `acme` in `acme/billing`. An owner can be your login or an organization, so the owner equals your login only for repositories in your personal account.
- **Grant:** a list entry that names repositories. `OWNER/REPO` grants one repository. `OWNER/*` grants every repository of that owner.

### githubIdentities

Optional object of GitHub routes, keyed by a route name of your choice, such as your login or `work`. A name is non-empty, with no slash or control character. Every GitHub operation that needs a token selects one route.

| Key | Type | Meaning |
| --- | --- | --- |
| `credential` | string | A mapped credential that holds a fine-grained token. Required. |
| `login` | string | The GitHub login that `credential` belongs to. Required. |
| `gitRepositories` | string list | Grants that `remote-head` may read. |
| `gitCredentialRepositories` | string list | Grants for which Git and the routed `gh` receive `credential`. |
| `upstreamCredential` | string | Optional. A mapped credential that holds the route's classic token. It serves [`gh-agent upstream`](#gh-agent-upstream) and, with `gistGitCredential`, Git requests to `gist.github.com`. Its value must differ from the value of the route's `credential`. |
| `upstreamRepositories` | string list | Optional, only with `upstreamCredential`. Public `OWNER/REPO` targets for `gh-agent upstream`. Without the key, any public repository that the route's `gitCredentialRepositories` do not grant is allowed. An empty list allows none. An entry that the route's `gitCredentialRepositories` grant is invalid. |
| `gistGitCredential` | boolean | Optional, only with `upstreamCredential`. When `true`, the Git helper releases `upstreamCredential` for HTTPS requests to `gist.github.com`. Default: `false`. |
| `signingCredential` | string | Optional. A mapped credential that holds the passphrase of the route's signing key. |
| `signingKey` | string | Path to the route's private signing key, absolute or starting with `~/`. Required with `signingCredential` and rejected without it. |

Each list accepts `OWNER/REPO` and `OWNER/*` for any owner, without regard to case. A broader pattern, such as `*/*` or `OWNER/api-*`, is invalid. One route can grant your own repositories and an organization's, such as `LOGIN/*` and `EXAMPLE-ORG/REPO`; the token's own access still decides what GitHub allows. A wildcard routes every matching checkout that is not excluded. Two routes cannot grant the same repository in the same kind of list. An exact `githubApps` repository may fall under a route's `OWNER/*` but not under an exact route grant. The App's route wins, even while its isle is locked.

Routes can name the same `credential` only when they have the same `login`. See [credential roles](#credential-roles).

**The classic token.** GitHub does not let a fine-grained token contribute to a public repository where its user is not a member, so a route that posts upstream needs a classic personal access token. It needs the `public_repo` scope. The `notifications` scope is optional, `gist` is allowed only when `gistGitCredential` is `true`, and the broker refuses any other scope. A repository that the route's `gitCredentialRepositories` grant always uses `credential`, never `upstreamCredential`.

**The gist grant.** At most one route can set `gistGitCredential` to `true`. The grant applies to the host, not to individual gists. It grants no repository on `github.com` and does not route a gist checkout. For each gist Git request, the broker requires a classic PAT (`ghp_`), and one `GET /user` confirms the route's `login` and the scopes `public_repo` and `gist`, with optional `notifications`. On failure the helper prints `quit=true`, reports a fixed diagnostic, and returns no token. It does not use another credential, and it never releases a route's `credential` for the gist host. The grant gives the caller the full token, not a gist-only copy. A fine-grained token with the Gists permission still serves gist REST requests, such as `gh gist create`, through the routed `gh`; the grant does not govern those.

**Signing.** A route with `signingCredential` signs commits in its checkouts with the key at `signingKey`. The public key is the same path plus `.pub`. There is no default path. Routes that name the same pair, including [`bitbucketGit`](#bitbucketgit), share one signer. A credential cannot name two keys, and a key cannot use two credentials. A route without a pair leaves signing to the checkout. A change of `signingKey` applies to new agent shells, and to the daemon's signer at the next unlock or renewal of the isle that maps `signingCredential`.

### githubApps

Optional object of named GitHub App routes.

| Key | Type | Meaning |
| --- | --- | --- |
| `credential` | string | The mapped credential that holds the App's private key. Required. See [credential roles](#credential-roles). |
| `appId` | integer | The App ID. Required. |
| `installationId` | integer | The installation ID. Required. |
| `clientId` | string | Optional. The App's client ID, used as the JWT issuer. Without it, the issuer is the App ID. |
| `repositories` | string list | 1 to 500 exact `OWNER/REPO` entries, all of one owner. No two App routes may share a repository. |
| `permissionSets` | object | Named sets of repository permissions. A `default` set is required. Every set includes `metadata: read`. |
| `commitIdentity` | object | Non-empty `name` and `email` for the bot's unsigned commits and tags. Required. |

Route and set names cannot contain a slash or a control character. The private key must be one unencrypted RSA key of at least 2,048 bits, in PKCS#1 or PKCS#8 PEM.

A permission takes `read` or `write`, with these exceptions: `metadata` takes only `read`, `workflows` takes only `write`, and `repository_projects` also takes `admin`. The accepted permissions are:

`actions`, `administration`, `artifact_metadata`, `attestations`, `checks`, `code_quality`, `codespaces`, `contents`, `dependabot_secrets`, `deployments`, `discussions`, `environments`, `interaction_limits`, `issue_fields`, `issues`, `merge_queues`, `metadata`, `packages`, `pages`, `pull_requests`, `repository_custom_properties`, `repository_hooks`, `repository_projects`, `secret_scanning_alerts`, `secrets`, `security_events`, `single_file`, `statuses`, `vulnerability_alerts`, `workflows`.

### bitbucketRead

Optional object. Configures the `bitbucket-read` check.

| Key | Type | Meaning |
| --- | --- | --- |
| `credential` | string | A mapped credential name. Required. |
| `email` | string | The Atlassian account email. Required. |
| `repository` | string | `WORKSPACE/REPO` of one private repository. Required. |
| `format` | string | Absent for an Atlassian API token. `openchamber-basic` for the `accessToken` of the OpenChamber Bitbucket extension, the Base64 form of `email:token`. With this format, the embedded email must equal `email`, without regard to case. |

### bitbucketGit

Optional object. Grants Git over HTTPS and `bkt` for Bitbucket Cloud repositories. It may name the same credential as `bitbucketRead`.

| Key | Type | Meaning |
| --- | --- | --- |
| `credential` | string | A mapped credential name. Required. |
| `repositories` | string list | One or more `WORKSPACE/REPO` or `WORKSPACE/*` grants. Required. |
| `format` | string | Absent for an Atlassian API token. `openchamber-basic` for the Base64 form of `email:token`. |
| `email` | string | The Atlassian account email. Required with `openchamber-basic`, where it must match the stored email. `bkt` needs it in both formats. |
| `signingCredential` | string | Optional. A mapped credential that holds the signing key's passphrase. |
| `signingKey` | string | The signing key's path. Required with `signingCredential` and rejected without it. The [signing rules](#githubidentities) of GitHub routes apply. |

Git receives the user name `x-bitbucket-api-token-auth` and the token alone, in both formats.

## agent-credentials-broker

```text
agent-credentials-broker serve|status|signing-status|bitbucket-read
agent-credentials-broker config-check [FILE]
agent-credentials-broker lock [TYPE/NAME]
agent-credentials-broker identity [NAME]
agent-credentials-broker remote-head OWNER/REPO
agent-credentials-broker signing-agent PUBLIC_KEY
agent-credentials-broker credential get|store|erase
agent-credentials-broker keychain-set|keychain-delete ISLE ITEM
agent-credentials-broker keychain-check ISLE [ITEM...]
agent-credentials-broker keychain-touchid ISLE on|off
agent-credentials-broker github-app status NAME
agent-credentials-broker github-app run NAME SET -- git|gh ARGS...
```

Unlock and renew isles in Work Status. There is no command for either.

`config-check [FILE]` validates the file without a daemon or store. Without `FILE` it reads `STATE/config.json`. It prints `config.json is valid` and exits 0, or prints [every failure](#config-check) on standard error and exits 69.

The commands in the next table send one request to the daemon and print one JSON object. On failure, a command prints one line to standard error and exits with an [exit code](#exit-codes).

| Command | Effect |
| --- | --- |
| `serve` | Runs the daemon in the foreground. It starts locked and locks on exit. It exits 69 if another daemon runs. |
| `status` | Prints `state`, `locked` or `unlocked`, and `methods`, the unlock methods of the current configuration. If the file fails validation, it prints empty `methods` and `configErrors`, one `{ rule, path, text }` per failure in the order that `config-check` prints them. Without a `config.json`, it prints empty `methods` and `configMissing` set to `true`. While an isle is unlocked, it also prints `expires`, the soonest deadline in UTC, and `isles`, one `{ isle, expires }` per unlocked isle. |
| `lock [TYPE/NAME]` | Locks the named isle, or every isle when no name is given. Cancels pending unlocks in the same scope and stops the signers whose passphrases the isle holds. Prints the resulting state. An unknown isle exits 77 if the configuration is valid; an active or pending isle can be locked even with invalid configuration. |
| `identity [NAME]` | Asks GitHub whose token the route `githubIdentities.NAME` holds and prints `login` if it matches the route's `login`. When GitHub's reply carries the `github-authentication-token-expiration` header, it also prints `tokenExpires`, the token's expiry in UTC. `NAME` is optional when `githubIdentities` has one route. With several routes, a missing `NAME` exits 64. An unknown name exits 77. |
| `remote-head OWNER/REPO` | Prints `head`, the commit ID of the remote `HEAD`, read with the route that lists the repository in `gitRepositories`. Git runs outside any checkout, with no user or system Git configuration. |
| `bitbucket-read` | Confirms that Bitbucket reports the `bitbucketRead` repository as private and readable, and prints `repository`. |
| `signing-status` | Prints `signers`, one `{ signingKey, signingState }` per configured signer, with the resolved private key path. `loaded` means the signer's agent holds the key. `not-loaded` means its isle is locked or nothing has signed since the unlock. `unavailable` means its isle is unlocked, but the signer waits for a renewal after a `config.json` change. |
| `signing-agent PUBLIC_KEY` | Prints `signingSocket` of the signer whose public key path is `PUBLIC_KEY`, and starts its agent if needed. Without `PUBLIC_KEY`, it exits 64. |

### config-check

`config-check [FILE]` checks the file in three tiers. A tier runs only when every tier before it passes:

1. **Parse.** The file is one JSON value with no trailing text, and no object repeats a key.
2. **Schema.** Shapes, types, ranges, names, and each store's settings. The tier ends with the daemon's own decode, so a whole number written as `8.0` or `1e5` fails under its setting's rule.
3. **Relations.** Cross-references, uniqueness, overlaps, [credential roles](#credential-roles), and signing pairs.

For each failure, the command prints one line on standard error and then exits 69:

```text
RULE-ID PATH TEXT
```

`RULE-ID` is a stable identifier from the table below, and `TEXT` is that rule's fixed text. `PATH` is the keys from the top of the file to the setting, joined with `.`, such as `stores.keeper.isles.work.leaseHours`. A list entry's key is its index, starting at 0. A key that holds anything other than ASCII letters, digits, `_`, and `-` is written as a JSON string with spaces and control characters escaped, such as `fields."github.daily"`. A failure of the whole file has the path `.`. Lines follow the order of the file.

A path holds keys from the file, including a misspelled or unknown key, and never a value. A key written as a secret therefore appears in the output.

| Rule | Tier | Text |
| --- | --- | --- |
| `config-open` | File | cannot open broker config.json |
| `account-home` | File | cannot locate account home |
| `invalid-config` | Parse | invalid broker config.json |
| `duplicate-key` | Parse | config.json repeats an object key; remove the duplicate |
| `unknown-setting` | Schema | config.json has an unknown setting |
| `setting-case` | Schema | config.json uses a different case for a setting |
| `stores-required` | Schema | config.json needs a stores object |
| `stores-object` | Schema | stores and isles must be objects |
| `unsupported-store` | Schema | unsupported secret store type |
| `store-settings` | Schema | invalid secret store settings |
| `isles-required` | Schema | a secret store needs at least one isle |
| `isle-name` | Schema | invalid isle name |
| `lease-hours` | Schema | leaseHours must be a whole number from 1 to 2562047 |
| `keeper-mapping-required` | Schema | Keeper needs at least one field mapping |
| `keeper-mapping` | Schema | invalid Keeper field mapping |
| `keychain-mapping-required` | Schema | Keychain needs at least one item mapping |
| `keychain-mapping` | Schema | invalid Keychain item mapping |
| `onepassword-account` | Schema | 1Password account must be a non-empty string |
| `onepassword-service-account` | Schema | 1Password serviceAccount must be a boolean |
| `onepassword-method` | Schema | 1Password needs an account or serviceAccount enabled |
| `onepassword-mapping-required` | Schema | 1Password needs at least one reference mapping |
| `onepassword-mapping` | Schema | invalid 1Password field mapping |
| `tool-path` | Schema | a tool path must be absolute |
| `github-route` | Schema | a GitHub route needs a login and a credential name |
| `github-grant` | Schema | a GitHub grant must be OWNER/REPO or OWNER/* |
| `github-upstream` | Schema | upstreamRepositories and gistGitCredential need upstreamCredential; gistGitCredential is true or false |
| `github-app` | Schema | invalid GitHub App route |
| `github-app-set` | Schema | each GitHub App set needs a valid name and metadata: read |
| `github-app-permission` | Schema | invalid GitHub App repository permission or level |
| `bitbucket-read` | Schema | bitbucketRead needs an account email, workspace/repository and credential name |
| `bitbucket-git` | Schema | bitbucketGit needs a credential name, workspace grants and an email for openchamber-basic |
| `signing-pair` | Schema | signingCredential and signingKey go together; signingKey must be absolute or start with ~/ |
| `mapping-duplicate` | Relations | a credential is mapped by more than one isle |
| `unmapped-credential` | Relations | no isle maps this credential |
| `grant-owner` | Relations | GitHub App repositories must be exact repositories of one owner |
| `github-identity-overlap` | Relations | GitHub repository grants overlap across routes |
| `github-upstream-grant` | Relations | an upstream repository is granted by the same route |
| `github-gist-overlap` | Relations | gistGitCredential can be enabled for only one GitHub route |
| `github-app-overlap` | Relations | GitHub App repository grants overlap |
| `github-app-identity-overlap` | Relations | GitHub App repository overlaps an exact route grant |
| `signing-pair-conflict` | Relations | each signing key and credential must name only one signer |
| `credential-role-conflict` | Relations | a credential name cannot be shared between these routes or signing roles |
| `locator-role-conflict` | Relations | a store locator cannot be shared between these routes or signing roles |

[Troubleshooting](troubleshooting.md#configuration) says what to do for each rule.

### credential

Git runs `credential` as its helper in a routed checkout.

- `credential get` reads Git's request. For an HTTPS GitHub repository that `gitCredentialRepositories` or a `githubApps` route grants, it returns `x-access-token` and the token. For an HTTPS Bitbucket repository that `bitbucketGit.repositories` grants, it returns `x-bitbucket-api-token-auth` and the API token. It returns its own user name whatever user name the request names, so a URL such as `https://USER@bitbucket.org/WORKSPACE/REPO.git` authenticates with the broker's credential. On refusal, it prints `quit=true` so that Git stops, and a line on standard error that says why: a locked isle, an unreachable daemon, or an ungranted repository.
- For an HTTPS request to `gist.github.com`, `credential get` returns the `upstreamCredential` of the route that sets [`gistGitCredential`](#githubidentities), with the route's `login` as the user name, after it checks the token. Git can omit the path.
- A Git LFS credential path such as `OWNER/REPO.git/info/lfs` uses the grant for `OWNER/REPO`. This applies when LFS asks Git's helper, not when LFS uses its own netrc entry.
- `credential erase` tells the daemon to drop a cached App token that Git rejected.
- `credential store` accepts and discards Git's input.

### Keychain setup commands

These commands run in the terminal, without the daemon, and need a terminal on standard input. They read secrets with echo off and never print a password or an item value.

| Command | Effect |
| --- | --- |
| `keychain-set ISLE ITEM` | Reads the isle password and the item value. For an isle's first item, asks for the password twice and clears any saved Touch ID password. Otherwise, checks the password against an existing item, then adds or replaces the item. Replacement changes only the value. On failure, the old value and access control remain intact. |
| `keychain-delete ISLE ITEM` | Deletes the item. It asks for no password. |
| `keychain-check ISLE [ITEM...]` | Reads the isle password and prints `NAME ok`, `NAME missing`, or `NAME empty` per item. Without item names, it checks each credential that `config.json` maps for the isle. |
| `keychain-touchid ISLE on` | Checks the password against an existing item, then saves it behind a macOS user-presence prompt. |
| `keychain-touchid ISLE off` | Deletes the saved Touch ID password. It asks for no password. |

They exit `0` on success, `64` for invalid usage or input, including no terminal, and `69` for a failed Keychain operation, an invalid `config.json`, or a check in which any item is not `ok`.

### github-app

`github-app status NAME` prints the route's state without credentials: `route`, `isle`, `state`, `expires`, `tokenExpires` of the cached default token, `commands`, the number of open elevated commands, `revocationFailure` with `set`, `at`, and `validUntil` for the latest failed revocation, and `overrides`, the GitHub route wildcards that the App route takes precedence over. It exits `0` while the isle is unlocked, `75` while it is locked, `77` for an unknown route, and `69` if the daemon is unreachable.

`github-app run NAME SET -- git|gh ARGS...` runs one command with a token from the permission set `SET`. It needs no routed checkout.

- Git, found on `PATH`, must support `http.proactiveAuth`. SSH is turned off, granted GitHub SSH URLs are rewritten to HTTPS, the helper chain is reset to the broker, `http.proactiveAuth` is `basic`, signing is turned off, and the route's `commitIdentity` is the author. Inherited `GIT_AUTHOR_*` and `GIT_COMMITTER_*` variables are removed. The helper supplies no token for an ungranted URL. Git runs once with the original arguments.
- `gh` runs with the [routed `gh` environment](#gh-and-bkt) and the App lease's `tools.gh`. Its targets are the repositories that the command [names](#gh-and-bkt), else `GH_REPO` or the route's only repository. Each must be one of the route's repositories. Before requesting a token, the broker checks the Git on `PATH` for `http.proactiveAuth`. Git children of `gh` use the helper that `gh` adds, which answers with the App token.

`run` exits `64` for invalid usage, an ambiguous `gh` target, a refused [`gh auth` command](#gh-and-bkt), unsupported Git, or an invalid inherited `GIT_CONFIG_COUNT`, `69` if the daemon or the CLI is unavailable or GitHub refuses the mint, `75` while the App's isle is locked, and `77` for an unknown route or set, an ungranted target, or a token broader than requested. Once the command starts, `run` returns its exit code, or 128 plus the signal number.

The `default` set's token is cached and reused while at least 15 minutes remain. Any other set mints a token per command and asks GitHub to revoke it when the command ends. Lock, expiry, and a graceful daemon exit ask GitHub to revoke every unexpired token under the affected lease. `status` shows a failed revocation with the token's expiry.

## gh and bkt

In a [routed agent shell](#checkout-routes), `gh` and `bkt` are the broker's wrappers. Each runs the real CLI with the credential that the same grants as Git select.

- The targets are the repositories that the command names, read as the CLI reads its arguments, with flags before or after the subcommand:
  - `--repo` or `-R`, the last one given. `bkt` also takes `--workspace`. If only one of the two is given, `bkt` takes the other part from the routed repository.
  - A repository argument. For `gh`, write it as `OWNER/REPO`, `github.com/OWNER/REPO`, or a URL: `gh repo view`, `clone`, `fork`, `sync`, `edit`, `delete`, `archive`, `unarchive`, `set-default`, and `create`, `gh extension install` other than `.`, `gh skill install` without `--from-local`, and `gh skill preview`. For `bkt`, write a slug for `bkt repo view`, `browse`, `clone`, and `create`, and `WORKSPACE/REPO` or a URL for `bkt skill install` without `--from-local` and `bkt skill preview`.
  - A repository that the command uses beside its base repository: the destination of `gh issue transfer`, the source of `gh label clone`, `gh repo sync --source`, `gh repo create --template`, and `gh issue develop --branch-repo`.
  - A whole argument that is a `github.com` URL, such as a pull request or issue link. Text that contains a URL names no repository.
  - A REST endpoint under `repos/OWNER/REPO` for `gh api`, or `repositories/WORKSPACE/REPO` for `bkt api`, as a path or an `https://api.github.com` or `https://api.bitbucket.org/2.0` URL. In `gh api`, `repos/{owner}/{repo}` means the base repository.
- Without a named target, `gh` uses `GH_REPO`, and otherwise the checkout must have exactly one routed repository on the CLI's host. A named target never falls back to the checkout's repository.
- Every target must be granted, and all of them must select the same credential. The wrapper requests the credential once per target.
- A command that names no repository runs with the base repository's credential, and the token's own permissions limit it. This includes `gh api graphql`, other API endpoints, search, and owner or organization options such as `gh repo list OWNER` or `--org`.
- The argument forms follow gh 2.106 and bkt 0.41. A command that takes a repository argument in a later CLI version is not checked until the broker lists it.
- Words after `--` count as arguments, not flags, as the CLIs read them. The arguments, standard streams, working directory, and `HOME` pass to the real CLI unchanged.
- Git children of `gh` use the helper that `gh` adds for fetch, pull, push, and clone, which answers with the selected token. Git children of `bkt` use only the broker helper, even for a clone outside the checkout route.

The wrapper replaces inherited GitHub authentication and routing variables and every `BKT_*` variable. Each CLI gets a private directory under `STATE/cli/`. `GIT_CONFIG_GLOBAL` points to that directory's `gitconfig`, and the XDG configuration, data, and cache paths point into it. The checkout's own Git configuration stays available for commands such as `gh repo set-default`.

| CLI | Variables set |
| --- | --- |
| `gh` | `GH_TOKEN`, `GH_HOST=github.com`, `GH_REPO`, `GH_CONFIG_DIR`, `GH_PROMPT_DISABLED=1`, `GH_NO_UPDATE_NOTIFIER=1`, `GH_NO_EXTENSION_UPDATE_NOTIFIER=1` |
| `bkt` | `BKT_TOKEN`, `BKT_USERNAME` (the account email), `BKT_AUTH_METHOD=basic`, `BKT_HOST=https://bitbucket.org`, `BKT_WORKSPACE`, `BKT_REPO`, `BKT_CONFIG_DIR` |

Under `auth`, only `auth status` reaches the real CLI, with any flags it accepts. The `gh` wrapper handles exactly `gh auth git-credential get`, `gh auth git-credential store`, and `gh auth git-credential erase` itself. The helper uses the target that Git sends on standard input, even outside a routed checkout. A `github.com` request still needs a granted repository path. On denial, lock, or an unavailable daemon, `get` returns `quit=true` on standard output and the Git helper diagnostic on standard error. `store` and `erase` do not persist credentials. Other `auth` forms exit `64` before requesting a token. The explicit `github-app run` command still only accepts `auth status`.

Before the real CLI starts, a wrapper exits `64` for an ambiguous target or a refused `auth` command, `69` if the daemon, the CLI, or the private configuration is unavailable, `75` while the isle is locked, and `77` outside a routed checkout, in a refused checkout, for an ungranted target, for a named target that it cannot read as one repository, such as a name without its owner, for more arguments than the command accepts, or for targets that need different credentials. Once the CLI starts, it owns the exit code. The broker does not retry.

## gh-agent

`gh-agent` is `agent-credentials-broker` under another name. It exits `64` if the subcommand is missing or unknown.

### gh-agent upstream

`gh-agent upstream` writes to another owner's public repository with a route's classic personal access token, its [`upstreamCredential`](#githubidentities). `run log` instead reads with the route's daily `credential`.

```text
gh-agent upstream issue create --repo OWNER/REPO --title TEXT --body TEXT [--route NAME]
gh-agent upstream pr create --repo OWNER/REPO --title TEXT --body TEXT --base BRANCH --head LOGIN:BRANCH [--draft] [--route NAME]
gh-agent upstream issue|pr comment NUMBER --repo OWNER/REPO --body TEXT [--route NAME]
gh-agent upstream issue|pr edit NUMBER --repo OWNER/REPO [--title TEXT] [--body TEXT] [--route NAME]
gh-agent upstream issue|pr close NUMBER --repo OWNER/REPO [--route NAME]
gh-agent upstream issue|pr reopen NUMBER --repo OWNER/REPO [--route NAME]
gh-agent upstream pr draft NUMBER --repo OWNER/REPO [--route NAME]
gh-agent upstream pr ready NUMBER --repo OWNER/REPO [--route NAME]
gh-agent upstream pr reply NUMBER --comment-id ID --repo OWNER/REPO --body TEXT [--route NAME]
gh-agent upstream comment edit ID --repo OWNER/REPO --body TEXT [--route NAME]
gh-agent upstream comment delete ID --repo OWNER/REPO [--route NAME]
gh-agent upstream run log JOB_ID --repo OWNER/REPO [--route NAME]
```

- Each form takes exactly the flags shown. An edit needs `--title`, `--body`, or both; the other bracketed flags are optional. Each flag takes its value as the next argument, except `--draft`, and can appear once, anywhere among the flags. Create commands accept `-R` for `--repo`.
- `--route NAME` selects `githubIdentities.NAME`. It is required when `githubIdentities` has more than one route. With one route, the command uses it.
- `NUMBER` is a positive issue or pull request number. `ID` is a comment ID: the number after `issuecomment-` in a conversation comment's URL, or a review comment's `id` from [`gh-agent public pr reviews`](#gh-agent-public). `JOB_ID` is a check run's `id` from `gh-agent public pr checks`.
- Text is inline. A body cannot be empty or come from a file. A title cannot be blank.
- `--head` names a branch of the route's `login`.
- The repository must be public and not granted by the route's `gitCredentialRepositories`. Work in a granted repository goes through the routed `gh` with the route's `credential`.
- Every form except `run log` needs the route's `upstreamCredential`, a repository that the route's `upstreamRepositories` allow, and a classic token that belongs to the route's `login`.
- `edit`, `close`, `reopen`, `pr draft`, and `pr ready` act only on an item that the route's `login` authored. Before writing, the broker confirms the item type, number, repository, and author. An edit replaces each named field in full and leaves the others. `pr draft` and `pr ready` need an open pull request; one already in the asked state gets no write.
- `comment edit` and `comment delete` act only on a conversation comment that the route's `login` wrote in `OWNER/REPO`.
- `run log` prints the end of an Actions job's log. GitHub serves job logs only to signed-in callers, so the daemon reads the log with the route's `credential` and never returns the token. The route needs no `upstreamCredential`, and `upstreamRepositories` does not apply. Output stops at the last 1 MiB, starting at a whole line, and standard error says when it is cut.

The broker sends one write request: POST for creation, comments, and review replies, PATCH for edits, closes, reopens, and comment edits, DELETE for comment deletes, and one GraphQL mutation for `pr draft` and `pr ready`. It follows no redirect and never retries. It prints a URL only after it confirms the result:

- For a create, it checks the URL and the author, and with `--draft`, that the pull request is a draft.
- For a comment or a review reply, it checks the repository, the number, the comment ID, and the author.
- For an edit, close, or reopen, it checks HTTP `200`, the item number, the URL, the author, and each field or state exactly as sent.
- For `pr draft` and `pr ready`, it checks that GitHub reports no error and the same number, repository, author, and the asked draft state.
- For a comment edit, it checks the ID, the URL, the author, and the exact body. For a delete, it checks HTTP `204` and prints the URL of the issue or pull request.

If the broker cannot confirm the result, the error says to check the target before you try again.

`gh-agent upstream` exits `64` when its arguments are missing or when several routes exist and `--route` is missing, `77` for an unsupported command form, an unknown route, a route without `upstreamCredential`, or a disallowed repository, and `75` while the isle of the credential that the form uses is locked. A refusal sends no request. It exits `69` if the daemon is unreachable, a GitHub check fails, or the broker cannot confirm the write or read the log.

### gh-agent public

`gh-agent public` reads a public GitHub repository without a credential. It does not contact the daemon or read `config.json`.

```text
gh-agent public issue view NUMBER --repo OWNER/REPO [--comments]
gh-agent public issue list --repo OWNER/REPO
gh-agent public pr view NUMBER --repo OWNER/REPO [--comments]
gh-agent public pr list --repo OWNER/REPO
gh-agent public pr diff NUMBER --repo OWNER/REPO
gh-agent public pr checks NUMBER --repo OWNER/REPO [--watch]
gh-agent public pr reviews NUMBER --repo OWNER/REPO
gh-agent public search issues QUERY --repo OWNER/REPO
```

- `NUMBER` is a positive whole number. `OWNER/REPO` is a GitHub repository name, not a URL.
- `--repo` is required. On a `view`, `--comments` can come before or after `--repo OWNER/REPO`, and so can `--watch` on `pr checks`. Each flag can appear only once.
- `QUERY` is one non-empty argument of at most 256 characters. It cannot contain `repo:`, `org:`, or `user:`, regardless of letter case.

| Form | Standard output |
| --- | --- |
| Either `view` | One JSON object with `number`, `title`, `state`, `author`, `createdAt`, `updatedAt`, `closedAt`, `labels`, `body`, `url`, and `commentCount`. `issue view` adds `isPullRequest`. `pr view` adds `draft`, `merged`, `base`, and `head`. |
| `view` with `--comments` | The same object plus `comments` and `commentsTruncated`. The `comments` array contains up to 200 entries, oldest first. Each has `author`, `createdAt`, `body`, and `url`. |
| Either `list` | A JSON array of up to 30 open items, newest first. Each has `number`, `title`, `state`, `author`, `updatedAt`, and `url`. `issue list` omits pull requests. |
| `search issues` | One JSON object with `totalCount`, `incompleteResults`, and up to 30 `items`. Each item has the list fields plus `isPullRequest`. |
| `pr diff` | Diff text, up to 1 MiB. A longer diff prints a notice on standard error. |
| `pr checks` | One JSON object with the pull request's `number`, `state`, `url`, and `headSha`, a `conclusion`, and the head commit's `checkRuns`, `statuses`, and `actionsRuns`. Each listing has GitHub's `totalCount` and up to 100 `items`. A check run has `id`, `name`, `status`, `conclusion`, and `url`. A status has `context`, `state`, and `url`. An Actions run has `id`, `name`, `event`, `status`, `conclusion`, `url`, and `jobsUrl`, plus `superseded` when it was cancelled and a later run of the same workflow and event, not a skipped one, replaced it. |
| `pr reviews` | One JSON object with `reviews`, `reviewsTruncated`, `reviewComments`, and `reviewCommentsTruncated`. Up to 100 reviews, oldest first, each with `id`, `author`, `state`, `submittedAt`, `body`, and `url`. Up to 100 of the newest review comments, oldest first, each with `id`, `reviewId`, `inReplyToId`, `author`, `createdAt`, `path`, `line`, `body`, and `url`. A truncation field is `true` only when GitHub reports a further page. |
| `pr checks --watch` | JSON Lines: the same object for the first round, for each round that changed, and for the last round. Each line adds `round`; the last adds `watchEnded`. |

An `author` is the GitHub login or `null` for a deleted account. `labels` contains label names. `base` and `head` are GitHub's branch labels.

`pr reviews` sends two requests: the reviews and the review comments.

`pr checks` sends four requests: the pull request, then its head commit's check runs, combined status, and Actions runs. The `conclusion` is the first of these that applies:

| `conclusion` | Meaning |
| --- | --- |
| `failure` | A status is `failure` or `error`, or a completed run has a conclusion other than `success`, `neutral`, `skipped`, or `action_required`, such as `cancelled`. |
| `action_required` | An Actions run waits for a maintainer to approve it. It has no jobs and no check runs yet. |
| `pending` | An item is queued, in progress, waiting, or pending. |
| `incomplete` | A listing's `totalCount` is larger than the 100 items that the command reads. |
| `none` | The head commit has no check run, status, or Actions run. |
| `checks_only` | Check runs passed, but the commit has no status and no Actions run, so nothing shows that its workflows ran. |
| `success` | Every item completed successfully, and at least one is a status or an Actions run. |

A `superseded` run does not count. Any other earlier run counts, so an older failure stays a `failure`. The `conclusion` covers only what GitHub reports to anonymous callers. It cannot tell which checks the repository requires.

`--watch` repeats the snapshot every 180 seconds, for at most 10 rounds and 40 requests. Each round reads the pull request again, so it follows a push. `watchEnded` is one of these values:

| `watchEnded` | Meaning |
| --- | --- |
| `settled` | The round found at least one item, nothing pending, and no `incomplete` listing. `action_required` settles, because approval waits on a person. `none` does not, because CI can start after a push. |
| `round_limit` | Round 10 ended without settling. |
| `rate_limit` | GitHub's last response left fewer than four anonymous requests. Standard error names the reset time. |

A refused request ends the watch with exit `69` and its error message. The lines that were already printed stay on standard output.

| Exit code | Meaning |
| --- | --- |
| `0` | Success, including a diff that stops at 1 MiB and a watch that ends on any `watchEnded` value. |
| `64` | The arguments do not match a supported form. The command prints usage before sending a request. |
| `69` | GitHub refused the request, the request did not complete, or the response could not be read. |
| `74` | The result could not be written to standard output. |

## broker-ssh-keygen

`broker-ssh-keygen` is `agent-credentials-broker` under another name. A routed checkout sets it as `gpg.ssh.program`.

- `-Y sign` sends the `-f` public key path to the daemon, then runs `/usr/bin/ssh-keygen` against the matching private agent only. The reserved refusal key path exits 77 without contacting the daemon.
- `-Y verify`, `-Y find-principals`, and `-Y check-novalidate` run `/usr/bin/ssh-keygen` unchanged.
- Any other use, or a missing or repeated `-f`, exits 64.

## Exit codes

The Go programs use these exit codes. The Node tools exit 1 on failure.

| Code | Meaning |
| --- | --- |
| 0 | Success. |
| 64 | Wrong usage or an invalid request. |
| 69 | The daemon is unreachable, its reply is unusable, the configuration is invalid, or a store or a provider failed or denied the call. |
| 74 | The result could not be written to standard output. |
| 75 | The credential's isle is locked or expired, the lease ended during the call, or an unlock is in progress. The message names the isle. |
| 77 | The operation or repository is not granted, the checkout is refused, or the named isle is unknown. |
| 78 | The user account's home directory could not be found. |

## Work Status

The status line shows **Checking broker…**, **Locked**, **Unlocked until** and a local time, or **Broker unavailable**. With several isles, it shows **N of M isles unlocked** and the soonest deadline.

With one isle, the main button is **Unlock w/ LABEL** for the isle's first local method while it is locked, and **Lock now** while it is unlocked. The other methods are under the arrow beside it, labeled **Other unlock methods** or **Renewal methods** for assistive technology.

| Isle | Main unlock button | Under the arrow |
| --- | --- | --- |
| Keeper | **Unlock w/ Keeper** | **Unlock w/ one-time-share** |
| 1Password with `account` | **Unlock w/ 1Password** | **Unlock w/ service account token**, if `serviceAccount` is `true` |
| 1Password with only `serviceAccount` | **Unlock w/ service account token** | Nothing |
| Keychain with `touchID` | **Unlock w/ Touch ID** | **Unlock w/ Keychain password** |
| Keychain without `touchID` | **Unlock w/ Keychain password** | Nothing |

With several isles, the main button is **Lock now** when every isle is unlocked, **Unlock all on this Mac** when every locked isle has a local method, and **Unlock…** otherwise. **Unlock all on this Mac** unlocks the locked isles in configuration order through their local methods. It reports each failure with the isle name and continues. The **Isle actions** menu lists **NAME: Unlock w/ LABEL**, **NAME: Renew w/ LABEL**, and, for an unlocked isle, **NAME: Lock**.

While an operation runs, Work Status shows **Unlocking…**, **Renewing…**, **Submitting…**, or **Locking…**. An input method opens a private form with the method's prompt, such as **Keeper One-Time Share link**, and a **Submit** button. The form refuses input over 4,096 UTF-8 bytes with **This input is too long.**

When `config.json` has a valid empty `stores` object, Work Status shows **No store in config.json.** If the file fails the check, Work Status shows each failure as a line, `RULE-ID PATH TEXT`. Without a `config.json`, the status line reads **The broker is not set up.**, and **Open configuration** is the only action. **Open configuration** asks the extension service to run `/usr/bin/open -b BROKER_BUNDLE_ID.config`, which opens the configuration app wherever you moved it. The service reads the bundle ID from the installed broker bundle and takes no argument from the page. Work Status shows no isle mapping, route, or store locator. When the daemon cannot handle a socket operation, the client reports an incompatibility and asks you to restart. Reporting the message does not end a lease. [Troubleshooting](troubleshooting.md#messages-in-work-status) lists the failure messages.

### Keeper One-Time Share links

A link has the form `https://HOST/vault/share/#` followed by 43 characters. The accepted hosts are `keepersecurity.com`, `keepersecurity.eu`, `keepersecurity.com.au`, `keepersecurity.ca`, `keepersecurity.jp`, and `govcloud.keepersecurity.us`. The broker redeems a link at its own host.

## Checkout routes

At each new agent shell in a checkout, the plugin builds or reuses an include file for the remotes whose fetch and push URLs are all granted. The broker recognizes GitHub and Bitbucket Cloud remotes in SSH, `ssh://`, and HTTPS form, including `ssh.bitbucket.org`. The include sets:

| Setting | Value |
| --- | --- |
| `remote.NAME.url`, `remote.NAME.pushurl` | Reset, then aliases of the granted HTTPS URLs. |
| `url.URL.insteadOf` | Rewrites each alias to its HTTPS URL, so that broader user rewrite rules do not apply. |
| `http.URL.proactiveAuth` | `basic`. Git obtains the broker username and password before connecting, so libcurl does not use netrc. |
| `credential.URL.helper` | Reset, then the broker's `credential` command. |
| `credential.URL.useHttpPath` | `true` for each routed URL. |
| `commit.gpgSign`, `gpg.format`, `user.signingKey`, `gpg.ssh.program` | SSH signing through `broker-ssh-keygen`, set only when the routes name a signer. |

The plugin adds the include through `GIT_CONFIG_COUNT` for the checkout and its linked worktrees and puts `bin/` first on `PATH`. It leaves the push default and the owner's Git configuration files unchanged.

An ungranted GitHub fetch in a routed GitHub checkout gets a separate HTTPS URL context. `show CHECKOUT` identifies the public fetch and the GitHub route whose lease authorizes it. The helper checks the fork grant and lease before Git connects. It releases no token; the transport suppresses origin authorization headers and cookies and does not follow redirects. Several remotes on one route count as one; several possible routes refuse the read. Push keeps the original destination, except that Git refuses an implicit upstream push whose URL contains a credential rather than copy it into the broker's include. Push to the granted fork instead. An explicit `pushurl` stays in the checkout's configuration.

A shell routed to the route that sets `gistGitCredential` also sets `http.https://gist.github.com/.proactiveAuth` to `basic` in its environment. Shells routed to any other route do not. The setting does not select a helper for gist requests.

An App route instead sets `user.name` and `user.email` to its `commitIdentity` and turns off `commit.gpgSign` and `tag.gpgSign`.

If the granted remotes need different signers, counting no signer and an App route each as a signer, the checkout is refused. The include replaces the granted remotes' URLs with `agent-credentials-broker-refused::NAME` URLs and sets a refused signing key. Fetch, push, and signed commits then fail with a message that names the remotes and the `exclude` command. An unsigned commit stays local.

In `sh`, `bash`, `zsh`, `dash`, and `ksh`, the plugin adds one line before each command in a routed or refused shell:

```sh
. 'BROKER_BIN/routed-shell.sh' || exit 64
```

The sourced file runs after the shell's startup files. It removes startup functions named `gh` and `bkt` and puts `bin/` back at the front of `PATH` if a startup file replaced it. It exits `64` if the CLI wrappers do not resolve or if startup selects a different Git. The plugin passes the `bin/` directory and the checked Git path in `AGENT_CREDENTIALS_BROKER_BIN` and `AGENT_CREDENTIALS_BROKER_GIT`. If the file is missing, the shell does not start and reports **could not build the checkout route.**

Routed Git runs directly from `PATH` and must meet the [checkout routing requirements](setup.md#check-the-prerequisites): the broker checks that it supports `http.proactiveAuth`. Fully granted named remotes use credential-free HTTPS even if the original URL or its rewrite contains credentials. [Non-goals](non-goals.md) lists what the route leaves to Git.

A plain `git clone` from an agent shell still uses normal Git helpers, even for a granted URL. The newly created Git directory does not receive a route until an agent shell starts inside it. A Git clone started by routed `bkt` uses the broker helper instead, and one started by routed or App `gh` uses the helper that `gh` adds.

The plugin rebuilds the route when the selected Git path, its executable stamp, the installed build, `config.json`, or the Git common directory's `config` changes. Stamps use device, inode, size, and modification time. Edits to files that the Git `config` includes, or to `config.worktree`, do not trigger a rebuild on their own. An invalid `config.json` keeps the saved route, from any build, until the file validates.

## Tools

### checkout-route

```text
"$BROKER_BIN/agent-credentials-broker" checkout-route show CHECKOUT
"$BROKER_BIN/agent-credentials-broker" checkout-route exclude CHECKOUT
"$BROKER_BIN/agent-credentials-broker" checkout-route include CHECKOUT
```

- `show` prints the route from the current configuration, without writing a route or contacting a provider: `excluded`, `not routed: REASON`, `refused: REASON`, or `routed` followed by one line per remote URL with its route.
- `exclude` writes an exclusion marker for the checkout and its linked worktrees.
- `include` removes the marker.

Each command fails for a path that is not inside a Git working tree.

### tools/check-shell-routes.mjs

```text
node tools/check-shell-routes.mjs [--bin DIR] CHECKOUT REMOTE [OTHER_CHECKOUT ...]
```

Runs the shell hook with temporary state and a copy of `STATE/config.json`. It checks the HTTPS push URL of `REMOTE` and the program path, checks that excluding the checkout restores its own configuration, and checks that each `OTHER_CHECKOUT` is unchanged. It contacts no provider and runs no credential helper. `--bin DIR`, given first, tests a build in `DIR`.

### tools/check-install.mjs

`node tools/check-install.mjs PREFIX` checks a scratch install. Run it with the `HOME` that the install used. It prints the package tree, checks `PREFIX/starter`, checks that a signed install put the configuration app in `~/Applications` and an unsigned one did not, and exercises the installed service, plugin, route commands, and wrappers through `PREFIX/current`. The service uses a stub daemon and temporary state. The check contacts no provider.

### tools/keeper-field-labels.cjs

Redeems the One-Time Share in the environment variable `KEEPER_LABEL_SHARE` and prints the record's custom field labels as JSON, without values. It withholds a label that looks like a secret. Redeeming the link spends it.

### cmd/guide-studio

```text
go run -tags studio ./cmd/guide-studio
```

**Guide studio** opens one window. The 400-point left column starts on Home. The right side says **Nothing is open** until you open a guide, open a draft, or explore a site.

**Broker checkout** shows the agent-credentials-broker checkout that the studio runs in. Written guides come from its `guides/` folder. The studio writes only into the `.studio/` work area, which Git ignores. Drafts stay in your studio store. Home lists guides, drafts, and every site with a guide, draft, or capture. Each site row shows its capture count. **Explore** on that row opens the site’s root. Written guides show their service, version, and step count. Drafts show their site and step count. The list counts recipe failures and marks files that are not recipes.

**Explore a site** takes an HTTPS address. **Explore** opens that address on the right and proposes a name based on the site's host. On the work screen, finish the name under **Start a guide** and press **Start guide**. The studio checks the draft for session values before saving it. The strip switches to the new guide without navigating or clearing cookies. A name uses lowercase letters and digits, in parts joined by single hyphens. It must be unused among the clone's guides and among drafts on all sites. New drafts omit the default HTTPS port (`443`) from the site key and origin and keep non-default ports. Existing drafts saved under an explicit default port still open. A new draft starts with no steps.

**Open** on a draft opens the root of its site. **Open** on a written guide substitutes test values where the recipe references them: a token name of `guide-studio test YYYY-MM-DD` using the local date, seven days until expiry, read access for each permission, and selected repositories with none listed. Literal presets in the guide's opening address apply as written on page load. Check the provider's permissions and repository access before creating a token by hand.

Each open starts a fresh, signed-out session. The guide sits above the provider’s page on the right. The work panel replaces Home on the left. A draft’s heading ends in **(draft recipe)** and identifies the site on a separate line. **Back to Home** has a tooltip that says what happens to the site session. **Capture and mark** shows the page's current address. **Outline** labels the provider and version when present, then lists the interruptions and steps in recipe order. **Fill this step** can press menu buttons and choices to set fields. The guide relays no next action, presses no submitting control, and reads no token.

**What the guide sees on this page** appears above **What is left** while a guide or draft has a runnable step. It starts with the scrubbed page path and refreshes as the guide above the page reads again. The report can say:

- “Reading the page…”
- “This page is on another site. The guide reads nothing here.”
- “Open the token page.” On the guide's site, no step runs on a page off the routes.
- “This page is in French, which the recipe does not support.” If a reported language has no display name, the panel says “The recipe does not support this page’s language.” If the page has not declared a language, it says “The page did not say what language it uses.”
- “This page shows ‘LABEL’.” The guide has recognized a named state such as sign-in.
- “The guide above the page shows step N ‘LABEL’.” If every recognized step is done, it names the last one: “Step N ‘LABEL’ is done on this page.”
- “The guide above the page shows no open step.”
- “The guide discarded the page's reply:” followed by a fixed reason.

| Discard reason | Message |
| --- | --- |
| Reply shape | The reply is not in the form that the guide reads. |
| Page script error | The page script failed on this page. |
| Language | The page did not report a valid language. |
| Interruption | The reply names an interruption that the recipe lacks, or one twice. |
| Step | The reply names a step that the recipe lacks. |
| Unknown reading | The page reported a check that step N does not define. |
| Reading value | The page reported a value of the wrong type for a check in step N. |

Each row names a part and its job, such as **Marker**, **Fills**, **Reads**, or **Next**. The row shows its match and reading together, for example “Token name field · found once · not set yet, expected X”. This neutral status means the guide has not confirmed the expected value. It does not tell whether a text field is blank or contains another value. A missing match has no reading. If a part must match exactly once and finds none or several, the report highlights the warning and describes its locator. The page gives multiple matches a dashed outline. List and count readings can match any number of elements. An absent scrub-rule control is not a failure. The panel folds a list of more than eight parts under a count. If the studio cannot interpret the counts or names, it says “The studio could not read this page.” and leaves the counts blank. The guide's reading still stands.

**Select on page** appears when a marker, a fill, a single-value reading, a next action, or the token field has a locator the studio can repair. The row reports a missing or duplicate match, a locator that contains a session value or an account or token number, or a missing next action that the step also counts. A locator shared with the marker must still serve all the part's jobs. Rows for only a count, a list, or a scrub rule use the recipe file.

During selection, thin marks show the usable controls. With more than twelve, only hover highlights appear. A control, its label, and its nearby blank space highlight the same control. An unusable click keeps selection active and makes no change on the page. If no control can be used, the panel explains why without starting selection. **Escape** in either pane or **Cancel** ends selection. A repair updates the locator wherever the step uses it, applies the draft on the loaded page, and reopens the step in a play. **Select again** stays on a repaired row while its draft is open in the window. **How the studio chose** lists the former locator and why earlier candidates were skipped. A written guide with no draft starts one; if it already has a draft, the panel directs you to open it.

If the work area's `recipe.json` is unchanged, it gets the same repair. If the work area's copy differs, the panel reports the difference and leaves the copy in place. **Take in** uses that copy in place of the repair. **Write out** offers to replace it.

When the guide offers a next action, the guide above the page names the button to press on the page. The panel names the button and shows its match count. The studio gives matches a dashed outline on the page, including in a modal. The page's keyboard focus ring remains visible. If the count is not one, the row adds “The guide needs exactly one match for this action.” Before the guide offers the action, the row says whether it waits for the step's fields, for conditions, or for a fill. Parts with settings the panel cannot change direct you to edit the recipe file, then press **Take in**. A preset or an after-fill condition also says what the page cannot confirm.

The report contains no text field value. Its token row shows the match count and says “The studio reads no token.” The page scrubs names before sending them to Go. For a hidden page name, the row keeps the recipe's label and gives the kind below it, for example “Page name (hidden: login)” or “Page name (hidden: name)”. If Go independently finds sensitive text, the line says “Page name (hidden)”. The report stays in memory.

**Play** in **What the guide sees on this page** starts at the first runnable step. **Play again** clears progress and starts over. **End play** clears the play and its marks from **Outline**. A play survives navigation in the open window, including sign-in redirects. **Back to Home** closes the session and ends the play. When you press **Take in**, a step that passed is checked again if you changed its marker, fills, readings, Done conditions, or next action. Changing only a label or by-hand sentence keeps its pass.

Between steps without a marker match or ambiguity, the play tells you to go on to the page that shows the expected step. It also tells you to go on when you are on the guide's site but off its routes, even if the marker matches something there. **If this page should show it** starts closed. Off the routes, opening it shows the marker count and advice for checking the recipe's routes if you expected the step on this page.

On the routes, the disclosure opens by itself if the marker or its container finds multiple matches on a page the guide checks for steps. It shows the diagnosis in place of the instruction to go on. **Select on page** is available there and on each step passed over on the page. A repair makes the play expect the repaired step. When a marker is also a field or another part, the advice names the part to select. Missing and passed-over markers do not add anything to **What is left**.

**Outline** marks each step **expected**, **passed earlier**, or **passed over** when applicable. A shown step passes when its Done conditions hold, or when it disappears and the page shows a later step. If the current page shows a completed step and the play expects another, the panel says to continue until the next step appears. A step the play has never seen is passed over when the page shows a later step. Its marker entry stays on that document across edits until the step is removed, reopens, or its marker is recognized. A step reopened by **Take in** waits until the play sees it again. An interruption, an unsupported language, or a discarded read does not advance the play. If no step runs, the **Play** control is absent; a request to start returns “No step of this guide runs yet.”

A draft or written guide can open even if its recipe has missing requirements. **What is left** lists failures outside steps and points to marked steps in **Outline**, directly below it. Each marked row shows its own failures. The guide runs the complete steps when the recipe has a usable origin, routes, and languages. A recipe with no usable HTTPS origin opens for inspection without loading a site. A file that is not a recipe cannot open.

While a written guide is open, the studio checks `guides/NAME.json` twice a second. It applies a saved recipe without reloading the page and reports the change. If the file disappears, is unreadable, or no longer describes the same guide and site, the studio reports the problem and keeps the running guide.

**Capture this page** saves the current document on the open site, even without a draft. The page replaces personal values and credentials before sending its HTML, address, and title to the studio. Go checks the result independently. A refusal says the page was not captured, lists each finding’s kind, location, and line, and groups findings with the same next step. There is no override.

**Mark a personal value** lets you select an element without activating it. Select a source, the whole source or a part, and a kind, then press **Take value**. **Escape** from either pane, **Cancel**, navigation, or leaving the site ends marking. The page briefly shows the Escape key when marking or selection starts. **Personal values** lists marks individually and folds collected values by kind. **Forget** removes a mark. **Ignore** skips a collected value for the rest of the studio run. Neither changes earlier captures. Values apply across sites until quit, except a value equal to a label of the current hostname. The list marks it “not replaced on this site.”

On GitHub, rules collect the signed-in login, name, organizations, token names and descriptions, and repositories. Numeric account, token, and repository IDs use the `id` kind. The studio treats editable text in the public-profile form as personal, including social links, custom pronouns, and new text fields. Fixed choices such as a locale menu stay intact. The email scrub also covers addresses in the public email menu. Site rules run alongside an open guide’s own rules as each document becomes active and before each capture or mark. Starting a draft does not copy these rules.

`STUDIO` is the studio store directory. It defaults to `~/.local/state/agent-credentials-broker-studio`. The `GUIDE_STUDIO_STATE` environment variable overrides that path and must name an absolute directory outside the clone.

**Flow** lists each capture’s number, title, date, and total replacements by kind. `STUDIO/sites/SITE/NNN-NAME.html` holds the scrubbed page. Its name comes from the scrubbed path, or `home` at the root. `STUDIO/sites/SITE/captures.json` lists those files in capture order with the scrubbed address, title, date, and replacement report (kinds, placeholders, and counts). Capturing the same page again adds a file. Guides on the site share this flow.

**Recipe file** shows the path `.studio/handoff/SITE/NAME/recipe.json`. **Write out** checks and copies the exact recipe bytes. If the work area already holds different bytes, the studio offers **Take in**, **Replace the file**, and **Cancel**. **Take in** checks the edited recipe and saves those bytes as the draft. It applies the runnable steps without reloading the page. The result confirms the draft was updated from `recipe.json` and counts the steps and any recipe problems. An identical file shows “Nothing new in recipe.json: it matches the saved draft.” The privacy check gives the kind and line of each finding.

For a written guide, **Write out** also writes `.studio/handoff/SITE/NAME/base.json`. **Take in** records that base at `STUDIO/drafts/SITE/NAME/base.json`. It holds the version, or `null` for an unversioned recipe, and the digest of the exact guide bytes that went out. The work panel reports when this checkout's `guides/NAME.json` differs or is missing. A draft without a base started from nothing.

**Write captures out** under **Flow** checks the site's saved captures against the session's current personal values. It replaces `.studio/handoff/SITE/_captures/` with the captures that pass and their `captures.json` index. The result gives the count and names each refusal. The studio reads no captures back from this directory. `.studio/.gitignore` keeps these copies out of Git even if the checkout lacks its own rule.

`STUDIO/sites/SITE/open` holds the checkout and process ID of the studio that has the site's lock. Another studio can view the work, mark personal values, and write out copies. **Start guide**, **Capture this page**, and **Take in** require the lock. When the first studio closes the work and its admitted writes finish, the second studio can take the lock on its next write attempt.

| Handoff or site lock refusal | Message |
| --- | --- |
| No site is open for captures out | Open a site, draft, or guide first. |
| No recipe is open | Open a draft or a guide first. |
| The recipe file is missing | No file to take in. Write the recipe out first. |
| The recipe exceeds 1 MiB | The file is larger than a recipe can be. |
| The recipe has another name or origin | The file names another guide or site. |
| The guide already has a draft | This guide has a draft. Open the draft to take a file in. |
| Another studio has the site | This site is open in another studio. Go back to Home there, or quit it, first. |
| The store was replaced while the site was open | The studio's store changed. Go back to Home, then open the site again. |
| The guide's base is missing or invalid | Write the guide out first, then take the file in. |
| A link or unexpected file type occupies a work area path | The work area holds something that the studio did not write. Remove .studio/ and try again. |
| A work area write failed | The studio could not write into the work area. |

| Capture, mark, or start refusal | Message |
| --- | --- |
| No page of the open site | This page is not on the open site. Capture a page of the site. |
| The page changed or the call could not finish | The page changed. Try again. |
| Invalid personal value or selection | Choose a personal value of at least two characters that is not a token or a placeholder. |
| Value matches a label of the site's host | The studio cannot scrub a part of the site's address. |
| Duplicate value | The session already has this value. |
| Capture store unavailable | The studio could not read or write the site's captures. |
| No explored site | Explore a site before starting a guide. |
| Invalid guide name | A guide's name has lowercase letters and digits, in parts joined by single hyphens. |
| Duplicate guide name | A guide or a draft already has this name. |
| Draft write failed | The studio could not start the draft. |

**Back to Home** and ⌘W end the site's session and return to Home. An unconfirmed guide name stays in memory for the next time you explore the same site. Home has no guide-name field. A saved draft stays in the store. Closing a site does not save its current address. A second open is refused: “A site is open. Go back to Home before you open another.” The red window close button and ⌘Q quit the studio even with a site open. With nothing open, ⌘W also quits. See the [Guide studio roadmap](../design/guide-studio/roadmap.md) for the stages of the rebuild.

The studio creates the store on the first write. New store directories use mode `0700`, files use `0600`, and missing parents use `0755` or stricter permissions under the process umask. An existing store must belong to the user running the studio and grant no permission to group or others. The studio checks this at startup and before making a draft. It never changes an existing store's permissions. The studio does not check macOS access control lists (ACLs), so use a store whose ACL grants no access to other users.

The project action **Guide studio** runs the command in the worktree that starts it. The extension build and install do not include the studio.

`GUIDE_STUDIO_SELF_CHECK=1` opens the same window and exits without waiting for anyone to close it:

```text
GUIDE_STUDIO_SELF_CHECK=1 go run -tags studio ./cmd/guide-studio
```

| Executable status | Condition and output |
| --- | --- |
| `0` | The window showed the clone's directory. The self-check prints the directory to standard output. |
| `1` | The window did not show the clone's directory within 20 seconds. The self-check prints a diagnostic to standard error. |
| `1` | The working directory's `go.mod` is missing or names another module. The studio prints a diagnostic and opens no window. |
| `1` | The store was refused. `GUIDE_STUDIO_STATE` was not absolute, the store was inside the clone, or its directory was inaccessible, owned by another user, or shared. The studio prints a diagnostic and opens no window. |
| `2` | The executable was built without `studio`. It prints the tagged command to standard error. |
| `2` | The tagged executable was given an argument. It prints that it takes no arguments to standard error. |

`go run` reports a nonzero executable status as `exit status N` and itself returns 1. To use the executable's status directly, run a binary built with `go build`.

### tools/dev-config-app.mjs

```text
node tools/dev-config-app.mjs
```

Runs the configuration app and a daemon from the clone, isolated from the installed broker, so you can try setup end to end. The project action **Configuration app (isolated)** runs it in the worktree that starts it. It builds both programs with the Go build tag `brokerdev`, and the Keeper recipient, into the clone's `.dev-config-app/bin/`, starts the daemon against the clone's isolated state directory, waits until the daemon answers on its socket, and opens the app. It prints the daemon's process ID and socket path.

| Path | Content |
| --- | --- |
| `.dev-config-app/bin/` | The development builds, `agent-credentials-broker` and `agent-credentials-broker-config-dev`, and `keeper-recipient`, which the daemon starts for a Keeper unlock. Git ignores the directory. |
| `TMPDIR/acb-dev-ID/` | The isolated state directory, laid out as `STATE/`. `ID` is the first 12 hex digits of the SHA-256 of the clone's real path, so each clone has its own and finds it again on the next run. Delete it to start over. |

A development build takes its state directory only from `AGENT_CREDENTIALS_BROKER_DEV_STATE` and exits 78 when that is not an absolute path. It never calls the Keychain, so the Keychain store shows as unavailable. It reads no `PREFIX`, so **Start** refuses, and it writes no launch agent. Keeper and 1Password are your real stores: setup lists and saves with your own access, as the installed app does. The programs get only `HOME`, `USER`, `LOGNAME`, `PATH`, `TMPDIR`, and `LANG` from your environment.

Closing the app stops the daemon, which locks every isle. Stopping the runner with `SIGINT`, `SIGTERM`, or `SIGHUP` stops both. A development build also stops when its standard input closes, so neither outlives a runner that is killed; run one only through the runner. Two runs in the same clone share one state directory, and the second fails because the daemon lock is taken.

A shipped build, from `bun run build` or `bun run install-extension`, contains none of this and ignores the variable.

### tools/build-status.mjs

`bun run build` runs it. It bundles `status/ui.js` into `controls-<hash>.js`, writes `index.html` from `status/frame.template.html`, and deletes older bundles in the output directory.
