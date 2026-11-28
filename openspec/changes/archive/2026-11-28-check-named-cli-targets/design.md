# Design

## Context

The wrapper selects one credential before it starts the real CLI, and passes the CLI's original arguments unchanged. GitHub CLI and Bitbucket CLI commands use cobra and pflag. A flag can come before or after the subcommand, a short flag can take its value in the same word (`-Rvalue`), and words after `--` are positional arguments. `gh` reads a repository argument over `GH_REPO`. `bkt` reads a repository argument over `--repo`. Both keep the last value of a repeated `--repo`. See [the proposal](proposal.md) for the need.

## Goals / Non-Goals

**Goals:** Every repository that a command's arguments name passes the grant rules before the CLI starts, through the same entry points as today: the routed wrappers and `github-app run -- gh`.

**Non-Goals:**

- Repositories that a CLI chooses on its own rather than from its arguments: the head fork that `gh pr checkout` fetches, the source that `gh skill update` reads from installed metadata, and the Git remote that `bkt` reads from the working directory to fill an omitted workspace or repository.
- Commands that an alias expands to, and code that an extension runs.
- Targets that are not one repository: GraphQL queries, search, notifications, and owner, organization, or user endpoints and options such as `gh repo list OWNER` or `--org`. These run with the base repository's credential, and the token's own permissions limit them.

## Decisions

- **A table per command, from the CLI's own help.** Only some commands take a repository argument, and the position of that argument depends on which flags take a value. The wrapper keeps, for each such command, the flags that take a value, the argument that names a repository, and how many arguments the command accepts. The tables follow `gh help reference` for gh 2.106 and `--help` for bkt 0.41. A generic rule that treated every `OWNER/REPO`-shaped word as a repository would refuse branch names and file paths such as `feature/x` and `docs/a.md`.
- **A stale table refuses.** A value flag missing from the table reads as a boolean, so its value counts as an argument. It then fills the repository argument, where it must resolve to a granted repository, or it pushes the count past what the command accepts. A command with more arguments than it accepts is refused before any credential request. cobra rejects an unknown flag before the command runs.
- **URLs are read anywhere.** `gh` accepts a pull request or issue URL in place of a number in many commands. A whole argument whose host is `github.com` names the repository in its first two path segments. This needs no per-command table. A body or title that contains a URL as part of its text names nothing. A body that is only a URL names that repository, which can refuse a comment. `--body-file` avoids it.
- **Replace or add.** A repository argument such as `gh repo fork OWNER/REPO` replaces the base repository, as it does in the CLI, so it also disambiguates a checkout with several routed repositories. A second repository, such as the destination of `gh issue transfer`, the source of `gh repo sync --source` or `gh label clone`, or a URL argument, is used beside the base repository. Both must be granted.
- **Several repositories, one credential.** The wrapper sends one credential request per repository and starts the CLI only if every reply carries the same token, account, and CLI path. The first refusal ends the command. Keeping the socket request to one repository leaves the daemon unchanged, so the fix takes effect with the new wrapper build and no daemon restart. A request that lists several repositories would need a daemon change and a restart for a check that the wrapper can make itself.
- **`gh api` checks REST repository paths.** `repos/OWNER/REPO/...`, with or without a leading slash or the `https://api.github.com` prefix, names that repository. `{owner}/{repo}` placeholders mean the base repository. A GraphQL query can name a repository anywhere in its text or variables, so the wrapper cannot check it reliably. Refusing GraphQL would break routine reads of the checkout's own repository, such as review threads. GraphQL remains a documented limit. `bkt api` applies the same rule to `repositories/WORKSPACE/REPO`.
- **A name without an owner refuses.** `gh repo view NAME` and `gh repo create NAME` add the authenticated user's login. The wrapper does not know which login the selected token belongs to before it selects it, so it refuses and the caller writes `OWNER/NAME`.
- **App commands check against the App's repositories.** `github-app run -- gh` sends the first named repository to the daemon as today. The daemon checks it and returns the App's repositories. The wrapper then requires every other named repository to be among them before `gh` starts.

## Risks / Trade-offs

- [A future CLI version adds a value flag or a repository argument] → A missing value flag refuses, as described above. A new command that takes a repository argument is not checked until a table lists it. The tables name the CLI versions they follow.
- [A body that is only a URL refuses a comment] → Use `--body-file` or add text around the URL.
- [Requests for a second repository load a credential that is not used] → The wrapper discards it in memory and starts no CLI.

## Migration Plan

No configuration change. Installing the new build updates the wrappers. The running daemon serves them without a restart.
