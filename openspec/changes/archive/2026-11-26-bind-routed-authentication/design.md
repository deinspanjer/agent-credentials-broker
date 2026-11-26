# Design

## Context

Git's transport configuration and the daemon's credential leases enforce different parts of the same boundary. The transport must consult the broker, and the broker must check that the selected value was loaded for the current binding.

## Decisions

- Group ordinary tokens by provider. GitHub routes may share a token for the same login across disjoint grants, including organizations. The login is the authenticated account; the repository owner is not necessarily that account. Bitbucket routes may share a token for the same account. Keep upstream tokens and App keys separate, and share a work passphrase only for one signing key.
- Record the credential's locator, purpose, and identity when its isle reads it. Compare against the active routing configuration before returning a lease value, signing, or minting. Updating a different isle publishes routing but cannot bless older values for new bindings.
- Resolve and stamp the Git on the agent shell's `PATH`. On a cache miss, require proactive authentication and verify the generated fetch and push URLs using that Git. A supported POSIX shell checks that startup did not change the selected executable. Plain Git needs no wrapper. Routed provider CLIs check the selected executable against the route before requesting a token.
- `gh` passes its own helper via `git -c`, which takes precedence over the broker's environment settings. Give only `gh` a private shell shim that removes its injected helper pair. The Git child then uses the credential selected for the actual URL, including a fork remote. `bkt` uses the checked Git directly.
- Normalize fully granted named remotes to credential-free HTTPS, including recognized rewrites, before publishing the route. Direct App Git checks the selected transport URL at launch and refuses a password-bearing granted URL. A password-bearing plain Git argument or rewrite introduced later is outside the route.
- Keep aliases, submodules, recursive transport, partial clone lazy fetch, proxies, cookies, client certificates, and tracing available. Apply narrow authentication resets and document the configurations that can select another provider identity.
- Let LFS use Git's broker helper when it reaches that helper. [Git LFS reads netrc independently](https://github.com/git-lfs/git-lfs/blob/main/creds/netrc.go) and can use a matching entry first. Its [configuration reference](https://github.com/git-lfs/git-lfs/blob/main/docs/man/git-lfs-config.adoc) does not document a per-URL switch to disable netrc.

## Risks / Trade-offs

Routing steers supported commands; it is not a sandbox for user code, custom helpers, or binaries invoked by absolute path.
