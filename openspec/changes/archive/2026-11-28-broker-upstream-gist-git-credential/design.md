# Design

## Context

The gist helper selects by host because Git can omit the path. The upstream route already checks the token's actor and OAuth scopes before writes. See [the proposal](proposal.md) for the reason to use the upstream token.

## Goals and non-goals

Use the existing helper, upstream store binding, and checkout routing. Do not grant repository credentials or CLI access to the upstream token.

## Decisions

1. **An explicit upstream grant.** Add the same boolean to `githubUpstream` rather than defining a new credential role or falling back after a failed identity request. Keep identity grants for compatibility: they use the same helper and need no new provider check. Use the selected route's login for gist Git requests.
2. **A shared actor and scope check.** Require the [classic PAT prefix `ghp_`](https://docs.github.com/en/authentication/keeping-your-account-and-data-secure/about-authentication-to-github#githubs-token-formats) before sending an upstream gist check. A prefix identifies the format, not the actor or scopes. Reuse `GET /user` from the upstream write path and require `gist` before handing the token to Git. For ordinary upstream writes, `gist` remains optional when the grant is enabled. Check every gist request so a renewal or a provider-side scope change cannot reuse an earlier result.
3. **Renew for expanded access.** Treat giving this token to Git as an additional credential purpose. A different isle's renewal cannot expose an existing upstream lease to Git. An in-flight check cannot release the token after its binding or lease ends.
4. **Reuse personal shell routing.** Apply the existing gist host setting in personal routed shells. `gh gist create` and other normal CLI commands still select the personal identity. A separate shell or new helper would duplicate the existing path.

## Risks and trade-offs

The upstream token leaves the daemon when the owner enables the grant. The broker can restrict when it releases the token but cannot limit what callers do with a copy. The allowed scopes, one host grant, and no fallback keep the opt-in bounded.

## Migration plan

To move the gist grant, remove it from the identity and enable it on `githubUpstream`. Renew the upstream isle and start a fresh personal routed shell. Remove the new key before rolling back to a build that does not recognize it.

Apply the specs from `broker-gist-git-credentials` and `edit-own-upstream-bodies` before syncing this change. This change updates requirements introduced by both.
