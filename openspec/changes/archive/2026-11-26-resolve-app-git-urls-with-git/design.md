# Design

## Context

The launcher currently models Git's URL lists and rewrites. It can disagree with Git even on an ordinary invocation. The App selection and credential helper do not change.

## Decisions

**Pass the global options through unchanged.** Recognize only enough syntax to find the subcommand boundary. An unrecognized or incomplete option stops the launch. Use the selected executable, working directory, and repository and configuration environment for the offline probes. The requested command receives its original arguments. Disable paging and probe tracing without changing repository discovery or configuration precedence.

**Use Git for URL resolution.** Get the checkout and legacy directory paths from [`git rev-parse`](https://git-scm.com/docs/git-rev-parse). Enumerate configured names with `git remote`. Also enumerate candidate filenames in the Git-reported `remotes` and `branches` directories: Git 2.54 can resolve those names without listing them in `git remote`. Ask Git for each name's full fetch and push lists with [`git remote get-url --all`](https://git-scm.com/docs/git-remote). Do not parse the legacy file contents. If Git lists a name but cannot report all its URLs, refuse rather than approximate from `remote -v`, which lists only the first fetch URL.

**Ask Git to rewrite arguments.** Inspect literal URLs and ask Git to resolve URL arguments or rewrite aliases for both directions. A temporary remote in command configuration lets `git remote -v` show both forms. Use a disposable bare repository and pass the original context's effective rewrite entries in memory to Git, in order. Synthetic remotes must not activate `includeIf.hasconfig` in the original checkout. An invalid repository override is not a no-repository context.

**Share grant normalization.** Use one Go normalizer for provider host, supported port, repository spelling, and path boundaries. Let the JavaScript route builder batch candidates through the broker's offline normalization entry point, instead of copying the rules into JavaScript. Split at real path boundaries and decode only unreserved characters. The credential helper shares the repository normalizer, but Git can deliver an already-decoded path. The launcher still has the URL and can refuse an ambiguous password-bearing provider target rather than treating an encoded separator as a grant boundary.

## Limits

The check reads a launch-time snapshot. It does not lock Git configuration. A change after the check, a URL introduced by a subcommand, an alias or custom remote helper, or a later Git invocation in a different repository is outside that snapshot. The reference and the authentication inventory must describe those limits and the refusal when Git cannot report the full URL list. Do not forward probe output, which can contain passwords.
