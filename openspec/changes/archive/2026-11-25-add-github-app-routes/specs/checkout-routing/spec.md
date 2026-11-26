# Spec Delta

## ADDED Requirements

### Requirement: An App-routed remote commits unsigned as the App
In an agent shell, a `github.com` remote whose repository `githubApps` grants SHALL route through the broker's credential helper to that App route. Commits and tags there SHALL be unsigned, with the route's `commitIdentity` as author and committer, whatever the user, system, or checkout Git configuration sets for signing and identity. For "A checkout has exactly one signer", such a remote SHALL count as its own signer, distinct from every key and from no signer.

#### Scenario: The owner's global configuration signs
- **WHEN** the owner's global Git configuration sets `commit.gpgSign` and `tag.gpgSign` to `true` with a signing key and sets the owner's `user.name` and `user.email`, a checkout's `origin` is `EXAMPLE-ORG/REPO`, `githubApps.bot` grants it, and an agent runs `git commit -m 'Message'` and `git tag -a v0.0.0 -m 'Tag'` in a new OpenCode shell there
- **THEN** the commit and the tag are unsigned
- **AND** the commit's author and committer and the tag's tagger are the route's `commitIdentity`
- **AND** no broker signer, no signer of the owner, and no signer of the checkout runs

#### Scenario: A checkout that signs with a work key
- **WHEN** a checkout's own configuration sets `commit.gpgSign` with a work signing key, its `origin` is granted by `githubApps.bot`, and an agent runs `git commit -m 'Message'` in a new OpenCode shell there
- **THEN** the commit is unsigned and its author is the route's `commitIdentity`

#### Scenario: An App remote beside a work remote
- **WHEN** a checkout has `origin` granted by `githubApps.bot` and `work` granted by `bitbucketGit` with or without a `signingCredential`
- **THEN** the checkout is refused

#### Scenario: show names the bot
- **WHEN** the owner runs `node tools/checkout-route.mjs show CHECKOUT` for a checkout whose `origin` `githubApps.bot` grants
- **THEN** the output names `origin`, `https://github.com/EXAMPLE-ORG/REPO.git`, `githubApps.bot`, and that commits are unsigned as the route's `commitIdentity`
