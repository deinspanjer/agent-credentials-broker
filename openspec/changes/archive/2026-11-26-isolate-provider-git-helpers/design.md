# Design

- Replace GitHub CLI's leading helper settings with a command-level reset and the broker helper. Apply the broker helper even when `gh` invokes Git without its own settings. Merely removing the pair leaves Git's system helpers available outside the checkout route. [Git documents the empty helper reset](https://git-scm.com/docs/gitcredentials#Documentation/gitcredentials.txt-credentialhelper).
- Ordinary routed CLIs use the daemon's URL selection. A named App invocation uses the helper for that App and permission set. It does not broaden access to other broker grants.
- Give `bkt` the same reset at launch through Git's environment configuration. Bitbucket CLI calls Git with [ordinary fetch and clone arguments](https://github.com/avivsinai/bitbucket-cli/tree/v0.41.0/pkg/cmd) and does not add a competing helper.
- Leave system Git configuration available for settings unrelated to helper selection. Keep the helper changes in provider CLI children so plain Git retains the existing checkout boundary and startup cost.
- Separate transport URL and credential path parsing from grant comparison. Strip trailing slashes and a transport `.git` suffix before exact or wildcard matching. Git LFS asks for the endpoint path, so strip the terminal `/info/lfs` in credential requests only.
- Resolve Git fetch groups through `remotes.NAME` and use the same remote set for `git remote update`. Check each selected effective fetch URL before direct App Git can start.
- Require config-defined hooks during checkout route validation. [Git 2.54 introduced this support](https://git-scm.com/docs/git-hook/2.54.0). A proactive-auth check alone cannot prove that Git refuses unsigned commits in a mixed-signer checkout.
