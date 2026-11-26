# Design

## Context

See proposal.md, Why. Today the broker defends around Git at four places:

- **The checkout route** (`tools/checkout-route.mjs`) writes an include file per checkout and checks it with the selected Git before publishing it.
- **The shell hook** (`plugin/index.js`) adds the include through `GIT_CONFIG_COUNT`, pins the Git executable, and prefixes POSIX commands with checks for `git`, `gh`, and `bkt`.
- **The CLI wrappers** (`provider_cli.go`, `tools/gh-git.sh`) parse `gh` and `bkt` arguments, isolate the CLI's state, and control the Git helpers of the CLI's children.
- **Direct App Git** (`github_app_command.go`, `app_git_probe.go`) builds a Git environment for one App command and probes Git's effective configuration before launch.

The design document's "Ambient authentication sources" table records about twenty further sources, each marked neutralized, refused, or a limit.

## Goals / Non-Goals

**Goals:**

- Each remaining defense handles something that happens in an ordinary setup of a person who uses the broker, and its reason names that ordinary cause.
- Where Git's own mechanism gives the guarantee, the broker sets that mechanism and does not inspect Git around it.
- The design document says in a few sentences what a route sets and why. A separate short document lists what the broker leaves alone.

**Non-Goals:**

- New protection. This change removes and simplifies. It adds no route, check, or refusal.
- Changes to the daemon's socket protocol, the stores, signing, or upstream posts.

## Decisions

### The test for a defense

A defense stays when an ordinary setup triggers it: a configuration that Git, macOS, Homebrew, a provider CLI, or common developer guidance creates without the user setting out to change authentication. A defense goes when it needs a deliberate or exotic configuration, or when it guards against an agent that goes looking for another credential. The broker keeps agents on the credentials chosen for them. It is not a sandbox, and the README already says so.

### What stays, with its ordinary cause

| Defense | Ordinary cause |
| --- | --- |
| Granted remotes are replaced by credential-free aliases that `url.<URL>.insteadOf` rewrites to canonical HTTPS. | Remotes are commonly SSH. A global rule that rewrites `https://github.com/` to SSH is common guidance for private Go modules. Git applies one rewrite per URL, so the alias cannot be rewritten again. |
| `credential.<URL>.helper` is reset and set to the broker, with `credential.<URL>.useHttpPath`. | Apple Git configures the `osxkeychain` helper in its system configuration, and `gh auth setup-git` adds a global helper. An empty helper value clears the list that Git has collected so far, including entries from less specific scopes ([git-config](https://git-scm.com/docs/git-config#Documentation/git-config.txt-credentialhelper)). |
| The helper answers `quit=true` on a denial. | Editors and terminals set `GIT_ASKPASS`, and Git prompts on a terminal. `quit` is Git's own signal to stop asking ([git-credential](https://git-scm.com/docs/git-credential)). |
| `http.<URL>.proactiveAuth` is `basic`. | A `~/.netrc` entry for `github.com` is documented guidance for Go's private modules ([Go FAQ](https://go.dev/doc/faq#git_https)). Without proactive authentication, libcurl can send that entry before Git asks a helper. |
| The builder checks that the selected Git lists `http.proactiveAuth` in `git help --config`. The cache keys on that Git's path and stamp. | An older Git can come first on `PATH`, and an upgrade at the same path must refresh a cached refusal. Git 2.46 added both proactive authentication and the empty-value reset of a remote's URL list ([2.46 release notes](https://github.com/git/git/blob/v2.46.0/Documentation/RelNotes/2.46.0.txt), [remote.&lt;name&gt;.url](https://git-scm.com/docs/git-config#Documentation/git-config.txt-remoteltnamegturl)), so one key proves both. |
| The POSIX prefix removes `gh` and `bkt` functions, puts `bin/` first again, and stops if `git` resolves elsewhere. | `op plugin init gh` defines a `gh` function. macOS `path_helper` and startup files reorder `PATH`. |
| A checkout whose granted remotes need different signers is refused. An App remote commits unsigned as its bot. | A checkout can have a personal and a work remote. A user's global configuration can turn signing on. |
| `gh` and `bkt` replace `GH_TOKEN`, `GITHUB_TOKEN`, the Enterprise variables, and every `BKT_*`, and use private `GH_CONFIG_DIR`, `BKT_CONFIG_DIR`, and XDG paths. | Shell profiles export provider tokens. The owner's own CLI login lives in that configuration and its keyring. |
| `gh` and `bkt` point `GIT_CONFIG_GLOBAL` at a private file. | A global rule that rewrites `https://github.com/` or `https://bitbucket.org/` to SSH would otherwise send the CLI's clones and fetches to the user's own SSH key. |
| `gh auth` and `bkt auth` run only `status`. | An agent whose command failed tends to run `gh auth login` or `gh auth setup-git`, and `setup-git` writes the user's global Git configuration. |
| The `bkt` launcher resets Git's helper list and adds the broker helper in the CLI's Git environment. | `bkt` adds no helper of its own, so a clone outside the route would reach the system keychain helper. |
| The CLI launcher adds the route include for the checkout it resolved. | An agent can `cd` into another routed checkout in the same shell and run `gh pr checkout` there. |
| App Git turns SSH off, rewrites SSH forms of granted remotes to HTTPS, resets the helper list to the App helper, turns signing off, and sets the bot identity. | The same SSH remotes, keychain helper, and global signing as above. |
| The helper accepts only HTTPS, reads `host` and `path` once each, strips `/info/lfs`, and matches `.git`, a trailing slash, and provider case rules. | These are the forms that Git and Git LFS send. |
| For a remote whose configured URL is not granted, the builder asks Git for the rewritten URL. | A shorthand such as `gh:OWNER/REPO` with a matching `insteadOf` rule would otherwise leave the checkout unrouted without a word. |
| App Git drops inherited `GIT_AUTHOR_*` and `GIT_COMMITTER_*` variables. | Tools and scripts set them, and they would override the bot identity. |

### What goes

- **Direct App Git launch probes.** The probes refuse password-bearing URLs in remotes, legacy remote files, branch defaults, rewrites, arguments, and every configuration key and value. A password in a remote URL needs the user to put it there, and an agent that types one into a command is going looking. The probes start five to eight Git processes per command, and one more temporary repository when a rewrite applies. They refuse any Git global option that the parser does not know, such as `git --version`. The App environment already gives the guarantee for configured remotes: the helper list holds only the App helper, so Git asks only the broker.
- **HTTP header resets.** `http.<URL>.extraHeader` in a route, the App's generic and per-repository resets, and the App's scan of `git config --list` to override URL-scoped `http.*` keys. An `Authorization` header in Git configuration is a CI runner pattern, not a desktop one. The scan also costs one Git process per App `gh` command.
- **`http.followRedirects=false` and `http.emptyAuth=false`.** Git's default, `initial`, follows a redirect only for the first request of an operation ([git-config](https://git-scm.com/docs/git-config#Documentation/git-config.txt-httpfollowRedirects)), and the helper still answers for the URL that Git asks about. GitHub keeps fetch and push working at a renamed repository's old URL ([GitHub Docs](https://docs.github.com/en/repositories/creating-and-managing-repositories/renaming-a-repository)), which the `false` setting breaks. `emptyAuth=true` matters only for Kerberos-style servers, which `github.com` and Bitbucket Cloud are not.
- **The `gh` Git shim.** `gh` runs fetch, pull, push, and clone with `-c credential.helper=` followed by its own helper ([cli/cli `git/client.go`](https://github.com/cli/cli/blob/trunk/git/client.go)). That reset already removes the system keychain helper, and the helper that `gh` adds answers with `GH_TOKEN`, which is the token the broker selected for the command. The shim only swapped that token for a per-URL broker selection, at the cost of a shell script, a lookup for the shim directory, a build step, and an extra process per Git child.
- **Token display refusal and the flag table.** `--show-token` and `-t` on `gh auth status` print a token that the agent's own `gh` process already holds. The pflag cluster parser and the table of value-taking flags existed so that a flag value spelled like `--repo` would not change the target. The wrapper keeps reading `--repo VALUE`, `--repo=VALUE`, `-R VALUE`, `-RVALUE`, `--workspace`, and the first two positional words.
- **The private CLI configuration's file-type check.** The wrapper refused a `gitconfig` in its own `0700` directory that was not a regular file. Only the broker writes that directory.
- **Route output verification.** The builder ran `git remote get-url` with the generated include to confirm the URLs. The aliases are credential-free by construction, and the capability check already confirms that this Git resets URL lists.
- **Percent decoding.** No ordinary remote URL percent-encodes its repository path. Matching now treats a path that contains `%` as no match, which also removes the rule about encoded separators. Git decodes the path it sends to the helper, so the helper is unaffected.
- **The helper's pipe check.** Any process that can run the helper can pipe into it, so the check stopped nothing.
- **"Route inputs changed during the build".** The builder records the inputs it read before building. A concurrent edit makes the next shell rebuild, so the current shell can publish its result instead of failing.
- **The mixed-signer commit hook.** A refused route also added a configuration-defined `prepare-commit-msg` hook. The refused remotes already stop fetch and push, and the refused signing key already stops a signed commit with the refusal message. An unsigned local commit reaches no credential. The hook was also the only reason the routing floor was Git 2.54; the floor is now Git 2.46.
- **The CLI launcher's Git check.** `gh` and `bkt` compared the Git on `PATH` with the route's path and stamp. The POSIX prefix checks the selected Git already. An agent shell other than `sh`, `bash`, `zsh`, `dash`, or `ksh` gets no Git check, which "Known limits" states.
- **Refusing an earlier build's route when `config.json` is invalid.** The saved route holds no setting that this change relies on, so reusing it while the file is being fixed is safe, and a typo right after an upgrade no longer stops every agent shell.
- **The helper's username check.** The helper refused a request whose `username` was not empty, the token user, or the identity's login. Git replaces the username with the one the helper returns ([git-credential](https://git-scm.com/docs/git-credential)), so a URL in the form Bitbucket's web interface gives, `https://USER@bitbucket.org/WORKSPACE/REPO.git`, now authenticates with the broker's credential for a granted repository.
- **App Git environment scrubbing other than author and committer.** App Git no longer removes `GIT_CONFIG_PARAMETERS`, `GIT_ALLOW_PROTOCOL`, `GIT_SSL_NO_VERIFY`, the askpass variables, inactive `GIT_CONFIG_KEY_N` entries, or provider token variables, and no longer sets askpass and terminal prompt variables. The helper's `quit=true` already stops Git after a denial.
- **`tools/measure-shell-hook.mjs`.** Nothing runs or links it.

Alternative considered: keep the removed defenses and only shorten the documentation. That leaves the runtime cost and the false refusals, and every future Git change has to keep the probes current.

### Text for docs/design.md

Replace "Ambient authentication sources" with a section named "What a route sets", in three short paragraphs:

1. A route uses Git's own mechanisms, and only for granted URLs: the URL alias and its `insteadOf` rewrite, the helper reset with the broker helper and `useHttpPath`, and proactive Basic authentication, each with its reason from the table above.
2. `gh` children use the helper that `gh` adds with the selected token. `bkt` children and App Git use the broker helper after a reset.
3. Everything else in Git configuration applies as configured. Link `docs/non-goals.md`.

In "Agent shells route granted checkouts by default", delete the sentences about isolating headers and the `gh` shim, and say that the builder checks capability. Move the plain `git clone` limit from the deleted table into "Known limits", and add that `gh` and `bkt` check the selected Git only through the POSIX prefix.

### docs/non-goals.md

One heading and one list of plain sentences, each saying what the broker leaves alone and what Git then does:

- A process that runs as the user and looks for another credential on purpose.
- A password embedded in a URL that a command names, or that a rewrite adds after the route is built.
- HTTP headers, cookies, client certificates, proxies, custom certificate authorities, and disabled TLS verification set in Git configuration.
- Settings passed on Git's command line or by a parent Git process, which apply after the route.
- Git LFS netrc lookup, custom LFS endpoints, and custom transfer programs.
- Git aliases, custom remote helpers, CLI aliases, and CLI extensions that bring their own credentials.
- Git tracing with redaction turned off.
- A Git child of `gh`, which uses the `gh` command's token for every `github.com` URL it contacts.
- Edits to files that a checkout's Git configuration includes, which do not rebuild the route until `config.json` or the checkout's `config` changes.

The page ends with one sentence of today's behavior, not a non-goal: plain `git clone` in an agent shell, and Git in a checkout reached with `cd`, use the user's normal Git credential helpers.

## Risks / Trade-offs

- [A user relied on the App Git refusal of a password-bearing URL] → `docs/non-goals.md` states that Git uses such a URL as written. The App helper still answers only for granted repositories.
- [A `gh` Git child sends the selected token to a fork that configuration does not grant] → The provider's scopes limit the token. That token was already in the child's environment.
- [Older routes in the cache still contain the removed settings] → The build ID changes with the installed build, so each checkout rebuilds at its next agent shell.

## Migration Plan

Install the new build and start new agent shells. The daemon's socket API does not change, so the running daemon keeps its lease. A checkout rebuilds its route at the next agent shell. With an invalid `config.json`, a checkout keeps its saved route until the file validates.

## Open Questions

- **Plain clone in an agent shell.** `git clone` of a granted HTTPS URL in an agent shell, or Git in a checkout reached with `cd`, uses the user's normal helpers, including `osxkeychain` and the helper that `gh auth setup-git` writes. Host-scoped `credential.https://github.com.helper` and `credential.https://bitbucket.org.helper` entries in every agent shell's environment would close this with Git's own mechanism and would let the `bkt` launcher drop its reset. That changes the rule that a shell outside a checkout keeps its environment, so it belongs in its own change.
