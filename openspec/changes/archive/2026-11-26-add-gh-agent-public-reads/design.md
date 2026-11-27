# Design

## Context

See `proposal.md` for the need. Three facts shape the approach:

- In a routed shell, `gh` gets a token only for a granted repository. For any other target, the wrapper or the daemon returns the 77 refusal, and the real CLI never starts.
- `gh-agent` is the broker executable under another name. `gh-agent upstream` asks the daemon to post with the classic upstream token. It has no read forms.
- GitHub serves public repository data to anonymous REST callers, at 60 requests an hour per IP address, and 10 a minute for search ([REST rate limits](https://docs.github.com/en/rest/using-the-rest-api/rate-limits-for-the-rest-api), [search rate limit](https://docs.github.com/en/rest/search/search#rate-limit)). Its GraphQL API needs authentication ([forming GraphQL calls](https://docs.github.com/en/graphql/guides/forming-calls-with-graphql#authenticating-with-graphql)).

## Goals / Non-Goals

**Goals:**

- Give agents a fixed, bounded way to read the public repositories they contribute to, with no credential in the path.
- Keep reads and posts apart, so that a host permission rule can allow one and ask for the other.

**Non-Goals:**

- Feature parity with `gh issue` and `gh pr`. The forms cover what a contributor reads before a post.
- Reads of ungranted private repositories. Those need a grant.
- Raising the anonymous rate limit.

## Decisions

### A separate `public` subcommand

`gh-agent public` sits beside `gh-agent upstream`. A host permission rule matches on the command prefix, so the owner can set `gh-agent public *` to allow while `gh-agent upstream *` stays on **Ask every time**.

Folding reads into `upstream` would put reads and posts under one rule: either every read asks, or posts lose their approval.

### Anonymous REST requests from the CLI process

The command builds its requests in the CLI process and sends them to `api.github.com` with no `Authorization` header. It does not look up a token, contact the daemon, or read `config.json`. A read works while every isle is locked or the daemon is stopped.

Alternatives weighed:

- **Run the real `gh` without a token.** `gh issue view`, `gh pr view`, and the list commands query GraphQL ([cli/cli `pkg/cmd/issue/view`](https://github.com/cli/cli/tree/trunk/pkg/cmd/issue/view)), which refuses anonymous callers. A tokenless `gh` also looks for a stored login in its configuration and the system keyring. The broker cannot prove for every subcommand and every `gh` release that no path reaches the owner's own login.
- **Lend the daily token for reads.** The daemon would hand the fine-grained token out for repositories that no grant lists. That changes what the socket gives out, and the token's reach would become the limit for any caller.
- **Read with the upstream classic token.** The daemon would have to read on the caller's behalf and return provider content, which widens the upstream route from one confirmed post per call. Its `public_repo` scope adds nothing to a public read.
- **Send the anonymous request from the daemon.** It gains nothing, because no credential is involved, and it would make reads stop when the daemon stops.

The request uses the broker's usual proxy settings from the environment, as its other GitHub requests do. A proxy sees only the TLS tunnel, and any proxy credential belongs to the network, not to GitHub. Go's HTTP client reads no `~/.netrc`, and the command sets no credential header, so the tests prove absence rather than rely on a filter.

### No separate public check

Anonymity already limits the command to public repositories: GitHub answers an anonymous request for a private repository with 404, as it does for a missing one. The command maps 404 to one fixed message, "not found or not public", and makes no extra request to read the repository's visibility. An extra request would cost one more call from a 60-an-hour budget and decide nothing that the first answer does not.

### Fixed forms and an explicit `--repo`

The parser accepts six exact forms, in the manner of the upstream parser. `--repo` is always required, and the command never infers a target from the checkout, so the command line names what it reads. Flags and values that the forms do not list exit 64 before any request. Passing other `gh` flags through would bring back an open-ended surface with no tests behind it.

A search query may not carry `repo:`, `org:`, or `user:`. The command appends `repo:OWNER/REPO` itself, and GitHub would combine a second repository qualifier with it ([search scope](https://docs.github.com/en/rest/search/search#access-errors-or-missing-search-results)). The 256-character limit is GitHub's own ([query length](https://docs.github.com/en/rest/search/search#limitations-on-query-length)).

### Requests and bounds

| Form | Requests |
| --- | --- |
| `issue view N` | `GET /repos/OWNER/REPO/issues/N` |
| `pr view N` | `GET /repos/OWNER/REPO/pulls/N` |
| either `view` with `--comments` | the item, then `GET /repos/OWNER/REPO/issues/N/comments?per_page=100&page=1`, and `page=2` only when the item's comment count exceeds 100 |
| `issue list` | `GET /repos/OWNER/REPO/issues?state=open&per_page=30` |
| `pr list` | `GET /repos/OWNER/REPO/pulls?state=open&per_page=30` |
| `pr diff N` | `GET /repos/OWNER/REPO/pulls/N` with `Accept: application/vnd.github.diff` ([media types](https://docs.github.com/en/rest/pulls/pulls#get-a-pull-request)) |
| `search issues Q` | `GET /search/issues?q=Q+repo:OWNER/REPO&per_page=30` |

Every request carries `Accept: application/vnd.github+json` unless the table says otherwise, and `User-Agent: agent-credentials-broker`, which GitHub requires and which names no login. The client follows no redirect, sends each request once, and has a 30-second timeout per request.

The bounds follow from the rate limit. A view with comments costs at most three of the 60 hourly requests, two of them for up to 200 comments; `commentsTruncated` says when an issue has more. The comment count in the item decides the second page, so the request count is known before the first comment request. Pull request comments are the conversation comments, from the issues endpoint. Reviews and review comments would need more requests per call and stay out.

The REST issues list includes pull requests ([list repository issues](https://docs.github.com/en/rest/issues/issues#list-repository-issues)), so `issue list` drops items that carry `pull_request` and can return fewer than 30.

The command reads up to 8 MiB of JSON or 1 MiB of diff text, plus one byte to detect overflow. A larger JSON response fails with the unreadable-response message. A larger diff prints its first 1 MiB with a notice on standard error, because a partial diff still answers most review questions.

### Output

Output uses camelCase names, close to `gh --json`, and only the fields in the spec. `author` is the login string, or `null` for a deleted account. `labels` is a list of names. `base` and `head` are the branch label strings that GitHub reports. Go's JSON encoder escapes control characters, so item text cannot carry terminal escapes into a JSON line.

The invariant on fixed error text covers errors and diagnostics. The successful output is the public content that the caller asked for, parsed into a fixed field set; the command never prints a raw JSON response. A diff is printed as text, because the diff is the content.

### Fixed messages and exit codes

| Condition | Exit | Standard error |
| --- | --- | --- |
| Arguments outside the forms | 64 | the `gh-agent public` usage |
| HTTP 404 | 69 | `gh-agent public: GitHub found no such public repository, issue, or pull request.` |
| HTTP 403 or 429 with `X-RateLimit-Remaining: 0` | 69 | `gh-agent public: GitHub's anonymous rate limit is spent until RESET. This command sends no credential and does not retry.` |
| HTTP 422 for a search | 69 | `gh-agent public: GitHub rejected the search. Check the query; the repository may not be public.` |
| Any other non-success status | 69 | `gh-agent public: GitHub refused the request with HTTP STATUS.` |
| No response | 69 | `gh-agent public: the GitHub request did not complete.` |
| Unreadable or oversized JSON | 69 | `gh-agent public: GitHub's response could not be read.` |
| Diff over 1 MiB | 0 | `gh-agent public: the diff is longer than 1 MiB; output stops there.` |
| Standard output write failure | 74 | none |

`RESET` is the `X-RateLimit-Reset` epoch time formatted as RFC 3339 in UTC. When that header is missing or invalid, the message reads "is spent." without a time. GitHub sends both headers with a primary rate-limit refusal ([REST rate limits](https://docs.github.com/en/rest/using-the-rest-api/rate-limits-for-the-rest-api#exceeding-the-primary-rate-limit)).

Code 69 covers every GitHub outcome, as it does for upstream posts. Code 75 means a locked isle elsewhere in the broker, and a read has no isle to unlock.

On an argument, request, or response failure, standard output stays empty, even when an earlier request of the same command succeeded. A view without its requested comments would look complete. Once the result is ready, a standard output write failure can leave bytes the writer already accepted.

### The 77 refusal names both commands

The text for an ungranted repository of another owner becomes: `config.json grants no credential for this repository. For a public repository of another owner, use gh-agent upstream to post and gh-agent public to read.` The daemon returns this text for routed requests, and the wrapper prints it for unrouted checkouts.

### Changes to docs/design.md

- "What a caller can get during a lease" gains the row **Public reads (`gh-agent public`)**: Nothing; the command uses no credential.
- A short section, "Public reads are anonymous", records the decisions above: the command holds no credential; real `gh` without a token needs GraphQL and its stored-login fallback cannot be proven unused; lending the daily token would change what the socket gives out.

### Testability

The request function takes its base URL as a parameter. The `gh-agent public` entry point passes `https://api.github.com`, and the tests pass an `httptest` server URL. No environment variable or configuration key changes the base URL.

## Risks / Trade-offs

- [Several agents or a shared network address spend the 60-an-hour budget quickly] → The rate-limit message gives the reset time, and the bounds keep each command at three requests or fewer. A routed checkout of a granted fork still reads its own repository with `gh`.
- [GitHub changes what it serves anonymously or what `/search/issues` requires] → The command fails with a fixed message and never retries or tries a credential. A form change is a new change.
- [Public content can contain instructions aimed at agents] → The command returns data, as any read does. The output format keeps the content inside JSON string fields.
- [A diff cut at 1 MiB can end mid-line] → Standard error says that the output stops there.

## Migration Plan

The command runs in the CLI process, so a new build provides it at once. The 77 refusal for routed requests comes from the daemon, so a running daemon keeps the old text until its next restart. Batch that restart with other changes that need one, since a restart locks every isle.
