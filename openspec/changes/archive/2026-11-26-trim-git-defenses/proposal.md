# Proposal

## Why

The broker exists to keep agents on the credentials chosen for agent work, so that they have no easy path to the owner's own. It is not a sandbox against code that goes looking for another credential. Several defenses around Git and the provider CLIs guard against configurations that an ordinary user of the broker does not have: passwords embedded in remote URLs, authorization headers in Git configuration, redirects, and token display. They cost code, tests, and Git processes at every App Git command, they refuse ordinary commands, and one of them breaks fetches from renamed repositories. Git's credential helper mechanism already gives the guarantee that matters, so the broker can rely on it and stop inspecting Git around it.

## What Changes

- **Direct App Git stops inspecting Git before launch.** `github-app run NAME SET -- git` no longer probes remotes, branch defaults, rewrites, arguments, and the merged configuration for password-bearing URLs. It runs Git once with the App's helper, HTTPS rewrites, and identity settings, and no longer exits with **cannot isolate Git authentication.** **BREAKING** for a caller that relied on the refusal.
- **Routes and App commands stop resetting HTTP headers and redirect settings.** The checkout route and App Git no longer set `http.URL.extraHeader`, `http.followRedirects`, or `http.emptyAuth`, and App commands no longer scan Git configuration to override URL-scoped `http.*` keys. Git's default redirect handling applies again, so a fetch or push to a renamed repository's old URL works.
- **`gh` Git children use the GitHub CLI's own helper.** The private `gh-git` shim goes. Git that routed `gh` or App `gh` starts to fetch, pull, push, or clone authenticates with the token that `gh` received, through the helper that `gh` adds for those commands. `bkt` keeps the broker helper reset in its Git environment.
- **`gh auth status` may show its token.** The `--show-token` and `-t` refusal, the short-flag cluster parser, and the value-flag table go. The wrapper reads `--repo`, `-R`, `--workspace`, and the `auth` subcommand only. The rule that `auth` runs only `status` stays.
- **Route building checks capability, not its own output.** The builder stops re-reading the generated remote URLs through Git. It still checks that the selected Git supports proactive authentication, remote URL list resets, and configuration-defined hooks.
- **Repository paths with percent escapes are not routed.** Matching no longer decodes percent-encoded characters. A remote URL whose path contains `%` keeps the checkout's own configuration.
- **The credential helper accepts any standard input and output, and any requested username.** The pipe check goes. The helper returns its own username for a granted repository whatever username Git sends, so a URL such as `https://USER@bitbucket.org/WORKSPACE/REPO.git` authenticates with the broker's credential.
- **A refused checkout loses its commit hook.** Its refused remotes and refused signing key stay, so fetch, push, and signed commits still fail. The routing floor drops from Git 2.54 to Git 2.46.
- **`gh` and `bkt` no longer compare the Git on `PATH` with the route.** The POSIX shell prefix still does.
- **An invalid `config.json` keeps the saved route,** whichever build wrote it.
- **App Git drops only inherited author and committer variables** from its environment.
- **Documentation.** The "Ambient authentication sources" table in `docs/design.md` becomes a short account of what a route sets and why. A new `docs/non-goals.md` lists, in plain sentences, what the broker does not defend against. README and `docs/reference.md` match.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `checkout-routing`: removes the inherited-header and commit-hook requirements, lowers the Git floor, drops percent decoding from target matching, narrows the refused-commit rule to signed commits, and keeps an invalid configuration on the saved route.
- `bitbucket-git`: a URL carrying an account name gets the broker's credential.
- `github-identities`: the helper no longer refuses a request for naming another username.
- `provider-clis`: removes the token-display refusal and lets `gh` Git children use the GitHub CLI's helper.
- `github-apps`: removes the direct App Git launch checks, the header scenario, and the App token-display refusal, and restates the netrc and helper guarantees as two requirements.

## Impact

- **Code removed:** `app_git_probe.go`, the Git probe helpers and HTTP setting scan in `git_guard.go`, `tools/gh-git.sh` and its build and install steps, `tools/measure-git-entry.mjs`, `tools/measure-shell-hook.mjs`, the refused route's commit hook, the CLI launcher's Git check, the token-display and flag-table parsing in `provider_cli.go`, and percent decoding in `git_credential.go`.
- **Tests removed or reduced:** `app_git_probe_test.go`, the direct App Git, header, shim, and token-display cases in `test/checkout-route.test.js` and `provider_cli_test.go`.
- **Credentials:** every operation keeps the credential that configuration selects for it. Routed and App Git still reset Git's helper list for their URLs and answer only through the broker. A Git child of `gh` now uses the token selected for that `gh` command for any `github.com` URL that the child contacts, rather than a separate broker selection per URL. This replaces the design decision that only `gh` gets a private Git shim. No invariant in `AGENTS.md` is weakened: no token is retried, no desktop credential is reached, and nothing is written to disk.
- **Users:** a password embedded in a remote URL, an `Authorization` header in Git configuration, and a URL-scoped `http.*` override are used by Git as Git would use them. `docs/non-goals.md` says so.
