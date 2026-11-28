## MODIFIED Requirements

### Requirement: github-app run gives gh the token for a granted repository
`github-app run NAME SET -- gh ARGS` SHALL run the GitHub CLI once with the route's token and with the inherited GitHub credentials and configuration removed, as the routed `gh` does. The targets SHALL be the repositories that the command names, as for the routed `gh`, or else `GH_REPO` or the route's only repository. A target that the route does not grant SHALL exit with code 77, and several repositories without a named target with code 64, before `gh` starts.

#### Scenario: A pull request from an excluded checkout
- **WHEN** a checkout of `EXAMPLE-ORG/REPO` is excluded and an agent runs `github-app run bot default -- gh pr create --title 'Title' --body 'Body'`
- **THEN** GitHub creates the pull request as the App's bot account
- **AND** the owner's own `gh` login and the work token are not used

#### Scenario: Another repository
- **WHEN** an agent runs `github-app run bot default -- gh issue list --repo EXAMPLE-ORG/OTHER`
- **THEN** the command exits with code 77 and `gh` does not start

#### Scenario: Another repository as an argument
- **WHEN** `githubApps.bot.repositories` is `["EXAMPLE-ORG/REPO"]` and an agent runs `github-app run bot default -- gh repo fork OTHER-OWNER/REPO`
- **THEN** the command exits with code 77 and `gh` does not start

#### Scenario: A URL of another repository
- **WHEN** `githubApps.bot.repositories` is `["EXAMPLE-ORG/REPO"]` and an agent runs `github-app run bot default -- gh pr view https://github.com/OTHER-OWNER/REPO/pull/7`
- **THEN** the command exits with code 77 and `gh` does not start
