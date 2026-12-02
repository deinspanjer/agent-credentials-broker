# 5. Use one GitHub route shape with a per-route classic token

Date: 2026-12-01

## Status

Accepted

## Context

The broker described GitHub access in three shapes, each with its own rules: an unnamed route for the user's own account, named routes for other accounts or organizations, and a separate upstream route for writes to other owners' public repositories. The upstream route always posted as the unnamed route's login, so a second account could not post upstream, and a program that writes `config.json` had to handle all three. GitHub does not let a fine-grained token contribute to a public repository where its user is not a member, so any account may need its own classic token.

## Decision

Every GitHub route is one entry of `githubIdentities`, with the same keys and rules. A grant names its owner, `OWNER/REPO` or `OWNER/*`. A route may hold one classic token, `upstreamCredential`, which serves its upstream writes and, when the route sets `gistGitCredential`, gist Git. The route's daily token serves the route's own grants, and a repository that the route grants never goes through its classic token. With several routes, a command that could act as any of them, such as `gh-agent upstream`, takes the route by name.

## Alternatives considered

- **Keep the three shapes.** Each kept its own grant and naming rules, and the upstream route stayed tied to one login.
- **One upstream route with a login per target.** The target repository cannot choose the account that posts, because any route's classic token could write to any public repository.
- **A second classic token for gists.** Every route that pushes to gists would need two classic tokens, while one token with `public_repo` and `gist` serves both jobs.

## Consequences

Setup programs, checks, and documentation handle one shape. A route gains upstream writes by adding its own classic token, and no route needs two. The change broke every earlier `config.json` that used the removed keys; such a file fails the unknown-setting check and is rewritten by hand. A host permission rule that matches an exact upstream command must include `--route` once a second route exists.
