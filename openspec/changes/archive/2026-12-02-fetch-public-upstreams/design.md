# Design

## Context

`tools/checkout-route.mjs` already knows the granted remotes and builds a Git configuration include for agent shells. Git asks its credential helper before connecting to a granted URL. Today a fetch whose target has no grant skips both steps and can reach the owner's SSH agent.

## Goals / Non-Goals

Apply the same operation-time lock boundary to public upstream reads. Keep branch selection, integration and object transfer in Git. No public-read route for a standalone, excluded or otherwise unrouted checkout. No change to the existing `gh-agent public` REST command or to host-initiated server Git.

## Decisions

1. **Select the route from the fork; check its binding on every read.** Collect distinct GitHub routes from already-granted remotes. Two remotes for the same fork give one route. A unique route authorizes reads; conflicting signers, ambiguous routes or an unavailable daemon must not send the operation back to SSH. Carry a granted fork repository as well as the upstream target in the helper request. Under the daemon lock, expire leases, resolve that fork against current grants with normal App precedence, reject a now-granted upstream, and check the route's current daily-token binding (or App key binding). Return a decision with the usual locked-isle diagnostic. No mint, secret lookup from a store or token in the reply. A cached `unlocked` flag at shell startup would outlive a lock.

2. **Use the lease for authorization and no GitHub credential for transport.** Git's [proactive HTTP authentication](https://git-scm.com/docs/git-config#Documentation/git-config.txt-httpproactiveAuth) makes it ask the helper *before* contacting the upstream. On denial the helper returns `quit=true`; on authorization it can satisfy Git with empty username and password fields. Explicitly suppress the origin `Authorization` header at the transport layer: [libcurl treats `Authorization:` as a request to omit the header](https://curl.se/libcurl/c/CURLOPT_HTTPHEADER.html). Clear inherited origin headers and cookies for this read; disallow credential redirects or retries. A server that needs an identity does not serve a public read. Keep the read distinct from the existing helper mode that returns credentials, including its `store` and `erase` handling.

   Releasing the fork's daily token would extend its release beyond granted targets. The classic `public_repo` token can write and is optional; requiring it would make public reads depend on upstream-write setup. [ADR 5](../../../docs/architecture/0005-use-one-github-route-shape-with-a-per-route-classic-token.md) keeps those roles separate. An ungated HTTPS rewrite would still work after a lock. A separate proxy or pack protocol implementation is unnecessary when Git can call the gate itself.

3. **Scope the transport to the named fetch.** Reuse the existing GitHub URL normalizer and route include. Apply fetch-only settings to a dedicated URL context; never apply them to all of `github.com`. Preserve effective push destinations, including explicit `pushurl` and Git's default of deriving push from fetch. Never persist raw URLs containing passwords to reconstruct a push destination. Keep public fetch targets separate from granted remotes in route metadata, so CLI selection and signer checks still see only grants. `show` describes the effective fetch and its gate without checking the lease. No change to the owner's Git files, and no new C4 component or relationship.

## Risks / Trade-offs

If an upstream has no explicit `pushurl` and an implicit push destination contains a credential, refuse the agent push locally. The include must not copy that credential. The fetch still uses the public read gate. Explicit push URLs stay in the original Git configuration.

- **Git consults ambient credentials or sends an empty Basic header.** Check the actual HTTP requests as well as helper invocation. Cover a public server and a server that challenges, using synthetic credential sources.
- **A stale include misclassifies a granted repository.** The daemon rechecks both repositories; refusal ends the operation. A fresh shell picks up grant changes through the existing route cache.
- **Git can prompt or update refs after a failure.** Exercise an actual fetch and fast-forward pull in a disposable fork checkout; assert the locked or denied fetch has no effect on its refs. A lease authorizes an operation at its start, consistent with existing in-flight Git operations.

## Candidate ADRs

None. This extends lease enforcement to another Git operation without changing credential roles or introducing another transport.
