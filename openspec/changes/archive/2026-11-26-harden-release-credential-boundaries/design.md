# Design

## Context

Checkout routing appends an include to Git configuration without editing the checkout or the user's files. The daemon validates configuration for both offline checks and Work Status. The service and Go clients dial the socket independently. The Keychain CLI already uses a password-authenticated context, and both paths to `gh` share an argument parser.

## Goals / Non-Goals

Enforce the five boundaries at their entry points. Keep ordinary Git and `gh` commands working in granted checkouts. Do not add a provider, change the socket location, change the Touch ID setup command, or try to sandbox an agent that already runs as the owner.

## Decisions

1. Append an empty `http.<canonical URL>.extraHeader` for each routed fetch and push target. [Git's HTTP configuration](https://git-scm.com/docs/git-config#Documentation/git-config.txt-httpextraHeader) supports URL matching and an empty value that resets the whole header list, not a single named header. This keeps Git running, unlike refusing every checkout with an inherited header, and leaves other URLs alone. A bad edit can keep a complete route from the same build. A route from an earlier build may lack current credential isolation, so refuse the shell if invalid configuration prevents rebuilding it.
2. Validate credential roles once, after validating route shape. Count personal and named GitHub identity credentials and the Bitbucket Git credential as Git or CLI token roles, including GitHub credentials used for `remote-head`. Keep App keys exclusive across all routes, including the daemon-only `bitbucketRead` check and other Apps. Do not require distinct names among token routes or split two grants that share the same signer. Keep the existing personal-versus-work signing checks and the unlock-time comparison of the upstream and daily token values. The new check compares configured names, not contents or aliases in a secret store.
3. Use `lstat` on the socket's containing directory on each service call. Match the Go check for UID, directory type, and permissions. Keep the default service's cold start when the directory is absent, but do not start on a directory rejection. Use an explicit fixed diagnostic at the service and panel boundary rather than displaying transport errors.
4. Replace an existing item's data with one password-authenticated [`SecItemUpdate`](https://developer.apple.com/documentation/security/secitemupdate(_:_:)). Changing only the value leaves the existing access control in place. Deleting and adding instead can lose the item if the add fails. Use an add only to create a missing item.
5. Inspect the [status command's token-display flag](https://cli.github.com/manual/gh_auth_status), including short clusters and explicit boolean values as defined by [pflag](https://github.com/spf13/pflag#command-line-flag-syntax). Preserve `--hostname` and `-h` values, output formatting flags, and `-t` where it means something else. Refuse a token-display flag even when its explicit value is false. Do not mute CLI output or block ordinary status.

## Risks / Trade-offs

- An exact URL reset discards non-authorization headers for that URL too. Git offers a list reset, not removal by header name. Leave unrelated URLs unchanged rather than resetting headers for the whole checkout.
- The directory check has the same trust boundary as the Go check. It rejects unsafe directory entries, not another process running as the same user.
- The macOS data protection keychain limits access to the application's [signed access group](https://developer.apple.com/documentation/security/sharing-access-to-keychain-items-among-a-collection-of-apps). The `keychain-check` command reports whether an item can be read without displaying its value.
