# Design

## Context

Git can omit the path from an HTTPS credential request. The broker can authorize a repository on `github.com` only with a granted path. A gist clone, by contrast, uses `gist.github.com` and can name only the gist ID in its URL, so the helper cannot infer an owner.

## Goals and non-goals

Use one existing GitHub identity for gist Git requests. Keep repository routing, upstream posts, and the owner's saved logins separate. Do not route gist checkouts as repositories or add a new credential purpose.

## Decisions

1. **One host grant.** Add `gistGitCredential` to personal and named identity entries. Validate that at most one entry sets it. A separate Gist credential would add a new store binding and a second choice to reconcile with the token that `gh gist create` already uses in the source checkout. A repository list does not work when Git omits the path.
2. **One Git helper.** Recognize the exact helper command at the wrapper entry, before resolving the checkout. Delegate the three Git actions to the existing helper. Running the real `gh` with `GH_TOKEN` would let its helper answer for `github.com` without the repository grant check.
3. **Host-specific proactive authentication.** Carry the opt-in from the selected checkout route into the shell environment. Git's `http.<url>.proactiveAuth` setting makes Git ask for authentication before connecting. The script's helper reset alone does not keep libcurl from using netrc. Unlike the checkout include, the host setting must survive `git -C` into another clone. The caller still chooses its helper.

## Risks and trade-offs

- A process that can call the broker socket can get the opted-in token for the gist host. The grant is explicit, and the provider's token permissions decide which gists it can modify. A request for `github.com` still needs a repository grant.
- GitHub decides whether a specific token can push to a gist. A refusal ends the operation. The broker does not fall back to a broader credential.

## Migration

Existing configurations need no edit. Stop an older daemon before you add the new key. Remove the key before you roll back to a build that does not recognize it.
