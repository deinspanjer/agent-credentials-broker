# Spec Delta

## REMOVED Requirements

### Requirement: The 1Password route takes its settings from config.json
**Reason**: The `onepassword` store type replaces the earlier single-token route. A 1Password isle maps any number of credentials, unlocks on the Mac through the desktop app and from a phone with a service account token, and supplies credentials to routes by name like every other isle. `unlock-mac`, `unlock-card`, and the top-level `account`, `bootstrap`, and `own` keys are removed. The Mac unlock no longer reads a service account token first.
**Migration**: While the daemon is stopped, move `account` to `stores.onepassword.isles.NAME.account`, map each credential to its secret reference under that isle's `fields`, and set `githubIdentity.credential` to the GitHub token's credential name. Delete `bootstrap` and `own`. Set `"serviceAccount": true` only for an isle whose references name a vault that the service account can read. Unlock the isle from Work Status.
