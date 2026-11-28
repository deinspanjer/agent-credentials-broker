## Why

The `gh` and `bkt` wrappers read a command's target only from `--repo` (and `--workspace` for `bkt`) or `GH_REPO`. A command such as `gh repo fork OTHER-OWNER/REPO` names its repository as an argument, so the wrapper fell back to the checkout's repository and gave its token to a request aimed at a repository that no route grants. The provider's own permissions were the only stop.

## What Changes

- The wrappers read every repository that a command names: `--repo` and `-R` before or after the subcommand, a repository argument (`gh repo view|clone|fork|sync|edit|delete|archive|unarchive|set-default|create`, `gh extension install`, `gh skill install|preview`, `bkt repo view|browse|clone|create`, `bkt skill install|preview`), a repository option (`gh repo sync --source`, `gh repo create --template`, `gh issue develop --branch-repo`), a second repository argument (`gh issue transfer`, `gh label clone`), a whole github.com URL argument, and a REST repository endpoint given to `gh api` or `bkt api`.
- Each named repository goes through the existing grant rules before the real CLI starts. A command that names an ungranted repository, or one the wrapper cannot read as a single repository, exits `77` with the existing message. It never falls back to the checkout's repository.
- A command that uses several repositories runs only when every one is granted with the same credential. Otherwise it exits `77` with a new message: `the named repositories need different credentials; name one repository per command.`
- `github-app run NAME SET -- gh` checks the same named repositories against the App's repositories.
- `gh api` with a `repos/OWNER/REPO` endpoint is checked. GraphQL and other endpoints name no repository and still use the base repository's credential, as documented.
- **BREAKING:** Commands that worked before and are now refused: a repository argument without its owner (`gh repo create NAME`), a whole-URL argument for a repository that needs a different credential, and a command that names repositories granted to different identities.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `provider-clis`: The target repository comes from every place a command names one, each named repository is checked, an unreadable or ungranted one is refused without fallback, and several repositories need one credential.
- `github-apps`: `github-app run -- gh` applies the same named targets to the App's repositories.

## Impact

Only the wrapper side of the broker executable changes. The socket protocol, `config.json`, and the daemon do not change. A named repository costs one credential request each, and the wrapper uses a credential only when every request returns the same one. Documentation changes in `docs/reference.md`, `docs/usage.md`, `docs/troubleshooting.md`, and `docs/design.md`.
