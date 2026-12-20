# Spec Delta

## MODIFIED Requirements

### Requirement: An App's exact repository takes precedence over a wildcard identity
In an agent shell, Git through the broker's helper and plain `gh` SHALL use the route's `default`-set token for a repository that `githubApps` grants, even when a named identity grants `OWNER/*`. They SHALL never use another identity's token for that repository; when the App's isle is locked or a mint fails, they SHALL stop, with code 75 for a locked isle. `show` and `github-app status` SHALL name each identity whose wildcard the route overrides.

#### Scenario: A checkout under a work wildcard
- **WHEN** `githubIdentities.work` grants `EXAMPLE-ORG/*`, `githubApps.bot` grants `EXAMPLE-ORG/REPO`, the checkout is not excluded, and an agent runs `git push` and `gh pr list` there
- **THEN** both use the `default`-set token of `githubApps.bot`
- **AND** the work token is not sent

#### Scenario: The App's isle is locked
- **WHEN** the isle that maps `githubApps.bot.credential` is locked, the work isle is unlocked, and an agent runs `git push` in that checkout
- **THEN** the push fails with a line that names the App's isle
- **AND** the work token is not sent

#### Scenario: The overlap is shown
- **WHEN** the owner runs `agent-credentials-broker checkout-route show CHECKOUT` for that checkout
- **THEN** the output names `githubApps.bot` and says that it overrides `githubIdentities.work`
