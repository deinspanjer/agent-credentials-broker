# Proposal

## Why

The broker has three GitHub route shapes for one job: `githubIdentity` for the user's own account, `githubIdentities.NAME` for any other account or organization, and `githubUpstream` for writes to other owners' public repositories. Each has its own rules. The unnamed route accepts no wildcard and only its login's repositories, a named route needs an `owner`, and the upstream route always posts as the unnamed route's login. A user with two GitHub accounts cannot give the second one upstream writes, and a setup program that creates routes must handle three shapes. GitHub does not let a fine-grained token contribute to a public repository where its user is not a member ([fine-grained token limitations](https://docs.github.com/en/authentication/keeping-your-account-and-data-secure/managing-your-personal-access-tokens#fine-grained-personal-access-tokens-limitations)), so any account may need its own classic token for upstream writes.

## What Changes

- **BREAKING. One route shape.** `githubIdentity` is removed. Every GitHub route is `githubIdentities.NAME`, with `login`, `credential`, `gitRepositories`, `gitCredentialRepositories`, and optional `upstreamCredential`, `upstreamRepositories`, `gistGitCredential`, `signingCredential`, and `signingKey`.
- **BREAKING. Grants name their owners.** `owner` is removed. A grant is `OWNER/REPO` or `OWNER/*` for any owner, so one route can grant the user's own repositories and an organization's. The rule that the unnamed route accepts no wildcard goes with that route.
- **BREAKING. One classic token per route.** `githubUpstream` is removed. A route's optional `upstreamCredential` is its one classic token. It holds `public_repo`, plus `gist` when the route's gist grant releases it, with optional `notifications`, and it serves both `gh-agent upstream` writes and, when chosen, the route's gist Git grant. `upstreamRepositories` replaces `githubUpstream.repositories`. A repository that the route's own `gitCredentialRepositories` grant is served by its daily token, never by its classic token. The scope checks are unchanged. At unlock the classic token must differ from the same route's daily token.
- **BREAKING. The gist grant names which of the route's tokens it releases.** `gistGitCredential` becomes `"credential"` or `"upstreamCredential"`. `"credential"` releases the route's daily fine-grained token with exactly the checks that release it for the route's repository grants today, and makes no provider call. `"upstreamCredential"` requires `upstreamCredential` and releases that classic token after the existing format, login, and scope checks. One request gets one token, with no fallback to the other, and at most one route opts in. No route ever needs a second classic token for gists. The daily-token grant stays as a choice: GitHub documents a Gists permission for fine-grained tokens and does not document Git push to gists either way, and the one recorded refusal on 2026-11-27 has an undetermined cause; design.md gives the sources.
- **BREAKING. Each route names its signer.** `gitSigningCredential` and `gitSigningKey` are removed. A route signs with its own `signingCredential` and `signingKey` pair, or leaves signing to the checkout. `signing-status` reports every configured signer, and `signing-agent` needs the public key path.
- **A name only when it is needed.** `identity NAME` and `gh-agent upstream ... --route NAME` take a route name only when `githubIdentities` has more than one route. With one route, they use it. `--route` takes its value as the next argument and may appear once, anywhere among the command's flags.
- **Documentation.** `docs/reference.md`, `docs/setup.md`, `docs/usage.md`, `docs/troubleshooting.md`, `docs/design.md`, and `config.example.json` describe the one route shape.

Not in this change:

- `githubApps` and the Bitbucket routes. Their keys and rules stay as they are.
- A migration of an existing `config.json`. Prerelease configuration is not carried forward: a file with a removed key fails `config-check` with the unknown-setting diagnostic, and the user rewrites it from the reference.

## Rules this change touches

The owner approved each of these on 2026-11-29 and 2026-11-30. The owner's constraint for all of them: a user never needs two classic tokens for one route.

- **A route may grant any owner and use wildcards.** `docs/design.md` and the `github-identities` spec allowed a wildcard only on named routes and kept the unnamed route to its own login's exact repositories. That ban came with the first commit and has no recorded reason, and a named route could already grant `OWNER/*`. One route shape needs one grant rule.
- **The classic upstream token is per route.** `docs/design.md` gives "the two GitHub tokens for your own account" distinct jobs, and the upstream route always acts as the unnamed route's login. The jobs stay distinct per route: the daily token serves the route's own grants, and the classic token serves only upstream writes and, when the gist grant names it, gist Git. The equal-value check at unlock now compares each classic token with its own route's daily token.
- **Each route names its own signer; the personal signer goes.** The top-level `gitSigningCredential` and `gitSigningKey` signed only for the removed unnamed route. Every route now has the same optional `signingCredential` and `signingKey` pair, with no default key path. This removes the `docs/design.md` rule that a work route cannot share the personal key or its credential: routes that name the same pair share one signer, and a pair is otherwise distinct. Approved by the owner on 2026-11-30.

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
- **Credentials:** each operation still selects one credential from configuration before the call. A route's daily token serves its granted repositories and, when the gist grant names it, gist Git; its classic token serves only upstream writes and, when the gist grant names it, gist Git. A gist request gets the one token that the grant names. A denial stops the operation and tries neither another token nor another route.
- **Who can trigger it:** unchanged. Any process that runs as the owner can ask the socket, as today. An upstream write still needs the host's permission prompt.
- **Users:** every existing `config.json` with a GitHub route must be rewritten. A host permission rule that matches the exact `gh-agent upstream` form needs `--route` once a second route exists.
