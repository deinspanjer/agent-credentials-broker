# Tasks

## 1. Snapshot

- [x] 1.1 Accept `pr checks NUMBER --repo OWNER/REPO [--watch]` in `parseGitHubPublic` and the usage text; verify with `TestGitHubPublicArguments` that `--watch` on another form and a repeated `--watch` exit 64 with no request.
- [x] 1.2 Read the pull request, check the head SHA's form, then read check runs, the combined status, and Actions runs for that SHA with one page of 100 each; verify with a stub server that a snapshot sends exactly those four requests in order and that a malformed SHA ends with the unreadable-response message after one request.
- [x] 1.3 Build the output object and the `conclusion`; verify with stub responses for `action_required`, `pending`, `none`, `checks_only`, `incomplete`, `failure` (including `cancelled`), and `success`, and with the incident shape: 2 passing check runs, no status, 6 Actions runs of which 5 are `action_required`.
- [x] 1.4 Mark a `cancelled` Actions run `superseded` when a later run of the same workflow and event exists, and leave it out of the conclusion; verify that `cancelled` then `success` gives `success`, that `failure` or `cancelled` then `skipped` gives `failure`, and that a cancelled `push` run is not replaced by a `pull_request` run.
- [x] 1.5 Add `pr checks` to the no-credential test so that it runs with `GH_TOKEN`, `GITHUB_TOKEN`, an unlocked fixture lease, and a `~/.netrc` entry; verify that no request carries `Authorization` or a fixture token and that the daemon socket gets no connection.
- [x] 1.6 Document the form, its output fields, the conclusion values, and the request cost in `docs/reference.md` and lead the CI section of `docs/usage.md` with it; verify that the examples match the usage text.

## 2. Watch

- [x] 2.1 Repeat the snapshot every 180 seconds for at most 10 rounds, printing the first, each changed, and the final snapshot with `round` and `watchEnded`; verify with an injected wait that a settling run prints two lines after eight requests and that a run that never settles ends at round 10 with `round_limit` after 40 requests.
- [x] 2.2 Read the pull request again each round; verify with a stub whose head SHA changes after round 1 that round 2's three CI requests name the new SHA.
- [x] 2.3 Stop before a round when the last response reports fewer than four remaining requests, and end with exit 69 on any refused request; verify `X-RateLimit-Remaining: 3` gives `watchEnded: rate_limit`, the reset time on standard error, and no further request, and that HTTP 401 in round 2 ends with the fixed status message and exit 69.
- [x] 2.4 Document the watch, its bounds, its rate-limit stop, and running it as a background command in `docs/reference.md` and `docs/usage.md`; add the rate-limit stop message to `docs/troubleshooting.md`; explain the conclusion and the bounds in `docs/design.md`.

## 3. Guidance

- [x] 3.1 Name `gh-agent public pr checks NUMBER --repo OWNER/REPO` for CI in the `gh` refusal for an ungranted repository; verify the exact text in `TestProviderCLIStopsBeforeExecOrCredentialRequest`.
- [x] 3.2 Remove the claim that `gh-agent public` does not read CI from `docs/usage.md` and `docs/troubleshooting.md`; verify with a search for `does not read checks`.

## 4. Verification

- [x] 4.1 Run `go vet ./...`, `go test -race ./...`, `bun install --frozen-lockfile && bun run test`, and `bun run build && bun run openchamber-guest-check .`; verify that each exits 0.
- [x] 4.2 Run one anonymous `pr checks` snapshot of a public pull request with the built binary, without the daemon or its state directory; verify that the output's three listings match the pull request's checks page.
