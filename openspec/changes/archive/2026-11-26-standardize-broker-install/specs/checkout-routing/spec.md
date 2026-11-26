## MODIFIED Requirements

### Requirement: A checkout can be excluded
The installed `node PREFIX/current/bin/checkout-route.mjs exclude CHECKOUT` SHALL stop routing for that checkout and its linked worktrees in every later agent shell, and `include CHECKOUT` SHALL reverse it. Both SHALL exit with code 0 when `CHECKOUT` is a Git checkout and with a non-zero code otherwise. An exclusion SHALL survive changes to `config.json` and to the checkout's remotes.

#### Scenario: Exclude a granted checkout
- **WHEN** a checkout's `origin` is granted and the owner runs the installed `exclude CHECKOUT`
- **THEN** a new OpenCode shell there uses the checkout's own configuration

#### Scenario: Include it again
- **WHEN** the owner excluded a granted checkout and then runs the installed `include CHECKOUT`
- **THEN** a new OpenCode shell there is routed again

#### Scenario: A path that is not a checkout
- **WHEN** the owner runs the installed `exclude /tmp/EXAMPLE` and that directory is not inside a Git checkout
- **THEN** the command exits with a non-zero code

### Requirement: show reports a checkout's route
The installed `node PREFIX/current/bin/checkout-route.mjs show CHECKOUT` SHALL print, without contacting a provider or changing any route, one of: each routed remote with its HTTPS URL and signer, `excluded`, `refused` with the conflicting remotes, or `not routed` with the reason. It SHALL print no credential value.

#### Scenario: A routed checkout
- **WHEN** a checkout's `origin` is granted by `bitbucketGit` and the owner runs `show CHECKOUT`
- **THEN** the output names `origin`, `https://bitbucket.org/WORKSPACE/REPO.git`, and the route's signer

#### Scenario: A checkout with no granted remote
- **WHEN** no remote of a checkout is granted and the owner runs `show CHECKOUT`
- **THEN** the output says `not routed` and that no remote is granted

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
- **WHEN** the owner runs the installed `show CHECKOUT` for a checkout whose `origin` `githubApps.bot` grants
- **THEN** the output names `origin`, `https://github.com/EXAMPLE-ORG/REPO.git`, `githubApps.bot`, and that commits are unsigned as the route's `commitIdentity`
