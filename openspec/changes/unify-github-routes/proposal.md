# Proposal

## Why

The broker has three GitHub route shapes for one job: `githubIdentity` for the user's own account, `githubIdentities.NAME` for any other account or organization, and `githubUpstream` for writes to other owners' public repositories. Each has its own rules. The unnamed route accepts no wildcard and only its login's repositories, a named route needs an `owner`, and the upstream route always posts as the unnamed route's login. A user with two GitHub accounts cannot give the second one upstream writes, and a setup program that creates routes must handle three shapes. GitHub does not let a fine-grained token contribute to a public repository where its user is not a member ([fine-grained token limitations](https://docs.github.com/en/authentication/keeping-your-account-and-data-secure/managing-your-personal-access-tokens#fine-grained-personal-access-tokens-limitations)), so any account may need its own classic token for upstream writes.

## What Changes

- **BREAKING. One route shape.** `githubIdentity` is removed. Every GitHub route is `githubIdentities.NAME`, with `login`, `credential`, `gitRepositories`, `gitCredentialRepositories`, `gistGitCredential`, and optional `upstreamCredential`, `upstreamRepositories`, `signingCredential`, and `signingKey`.
- **BREAKING. Grants name their owners.** `owner` is removed. A grant is `OWNER/REPO` or `OWNER/*` for any owner, so one route can grant the user's own repositories and an organization's. The rule that the unnamed route accepts no wildcard goes with that route.
- **BREAKING. Upstream writes belong to a route.** `githubUpstream` is removed. A route's optional `upstreamCredential` is a classic token for `gh-agent upstream`, with `upstreamRepositories` in place of `githubUpstream.repositories`. A repository that the route's own `gitCredentialRepositories` grant is served by its daily token, never by its classic token. The upstream scope checks are unchanged. At unlock the classic token must differ from the same route's daily token.
- **BREAKING. The gist grant uses the upstream token.** `gistGitCredential` on a route grants that route's `upstreamCredential` for Git requests to `gist.github.com` and requires it. The daily-token gist grant is removed: GitHub's fine-grained Gists permissions cover the REST API, not Git push, and the grant remained only for compatibility.
- **BREAKING. Each route names its signer.** `gitSigningCredential` and `gitSigningKey` are removed. A route signs with its own `signingCredential` and `signingKey` pair, or leaves signing to the checkout. `signing-status` reports every configured signer, and `signing-agent` needs the public key path.
- **A name only when it is needed.** `identity` and `gh-agent upstream` take a route name only when `githubIdentities` has more than one route. With one route, they use it.
- **Documentation.** `docs/reference.md`, `docs/setup.md`, `docs/usage.md`, `docs/troubleshooting.md`, `docs/design.md`, and `config.example.json` describe the one route shape.

Not in this change:

- `githubApps` and the Bitbucket routes. Their keys and rules stay as they are.
- A migration of an existing `config.json`. Prerelease configuration is not carried forward: a file with a removed key fails `config-check` with the unknown-setting diagnostic, and the user rewrites it from the reference.

## Rules this change touches

The owner approved each of these on 2026-11-29 and 2026-11-30.

- **A route may grant any owner and use wildcards.** `docs/design.md` and the `github-identities` spec allowed a wildcard only on named routes and kept the unnamed route to its own login's exact repositories. That ban came with the first commit and has no recorded reason, and a named route could already grant `OWNER/*`. One route shape needs one grant rule.
- **The classic upstream token is per route.** `docs/design.md` gives "the two GitHub tokens for your own account" distinct jobs, and the upstream route always acts as the unnamed route's login. The jobs stay distinct per route: the daily token serves the route's own grants, and the classic token serves only upstream writes and, with the gist grant, gist Git. The equal-value check at unlock now compares each classic token with its own route's daily token.
- **The gist grant no longer accepts the daily token.** `docs/design.md` keeps "identity grants for compatibility". Without compatibility for prerelease capabilities, that grant goes.

## Needs the owner's confirmation

- **The personal signer.** The decisions remove the unnamed route, and the top-level `gitSigningCredential` and `gitSigningKey` exist only to sign for it. This change removes them and gives every route the same optional signer pair. That also removes the rule that a work route cannot share the personal key or its credential: with no personal signer, routes that name the same pair share one signer, and a pair is otherwise distinct. `docs/design.md` records the personal and work split as a decision, so this narrowing is not yet approved. The alternative keeps a top-level default signer for routes that name none, which changes today's behavior for named routes, whose commits then follow the checkout's own configuration.
- **How `gh-agent upstream` takes the route name.** This change uses one flag, `--route NAME`, accepted anywhere among the command's flags. A host permission rule that matches the exact command form needs the flag added once a second route exists.

## Depends on

Nothing. `add-config-api`, `add-store-item-access`, `add-config-app`, and `add-token-guide` follow this change and use its route shape.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `github-identities`: one route shape; grants for any owner; per-route upstream credential and gist grant; a route name only when several routes exist.
- `github-comments`: upstream comments use the selected route's classic token and login.
- `github-upstream-edits`: edits use the selected route's classic token and login.
- `commit-signing`: each route names its own signer; the personal signer is removed.
- `checkout-routing`: signer resolution and the gist host setting follow the one route shape.
- `provider-clis`: the refusal message and examples follow the one route shape.
- `secret-stores`: examples follow the one route shape.
- `config-diagnostics`: credential roles name one GitHub route role, a per-route upstream role, and one signer role.

## Impact

- **Daemon and CLI:** configuration decoding and checks, route selection for Git, `gh`, `remote-head`, `identity`, `gh-agent upstream`, the gist helper, the credential role matrix, and the signers. The unlock's equal-value check moves to each route.
- **Checkout routing:** `tools/checkout-route.mjs` stops special-casing `githubIdentity` and `owner`.
- **Credentials:** each operation still selects one credential from configuration before the call. A route's daily token serves its granted repositories, and its classic token serves only upstream writes and its gist grant. A denial stops the operation and tries no other route.
- **Who can trigger it:** unchanged. Any process that runs as the owner can ask the socket, as today. An upstream write still needs the host's permission prompt.
- **Users:** every existing `config.json` with a GitHub route must be rewritten. `gh-agent upstream` permission patterns need `--route` once a second route exists.
