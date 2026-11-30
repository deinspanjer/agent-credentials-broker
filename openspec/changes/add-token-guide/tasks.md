# Tasks

Run `bun install --frozen-lockfile` once before the first test. Each task ends with `go test -race ./...`, `go vet ./...`, and `bun run test` passing. Page tests run the page script against captured fixtures in a headless WebKit view; none loads a live provider page. Group 6 is a live check.

## 1. Capture GitHub's pages

- [ ] 1.1 Capture, in English, GitHub's new fine-grained token form opened from the prefill URL of design.md and opened without parameters, the list of fine-grained tokens, one token's page, its regenerate page, and the page that shows a new token, each signed in and with every personal value replaced by a placeholder. Commit them under `testdata/token-guide/github/`. Verify with a test that fails on any `github_pat_` or `ghp_` value or any email address in the fixtures.

## 2. The step engine

- [ ] 2.1 Define the guide and step types of design.md in Go and compile the GitHub new-token and review definitions into the app. Generate the page script's per-step tables from them. Verify with a test that every step has Recognize, Read, Done, and By hand, and that renaming a step's label changes the strip and step list fixtures.
- [ ] 2.2 Write the page script: recognize the current step, read states only, fill one control at a time on exactly one match, and relay one click. Verify against each fixture: the current step is recognized; a reading holds no field text; two matching controls stop the fill; a fill never presses a button named in a list of forbidden labels; a navigation during a fill discards its result.
- [ ] 2.3 In the host, check each reply against the step's allowed reads and discard any other, inject the script only on the definition's origin and routes, load only HTTPS, and expose only the guide's commands to the strip. Verify with fixtures for a wrong-step reply, a federated sign-in origin, and an HTTP address.

## 3. The guide window

- [ ] 3.1 Add the guide window to the Objective-C layer: a strip view and a page view with `WKWebsiteDataStore.nonPersistentDataStore`, the page host in the window title, and the one strip button with the labels of design.md. Verify with a test that two guide windows share no cookie and that closing a window leaves no website data on disk.
- [ ] 3.2 Hold a read token in a non-printable, non-serializable type, accept only `github_pat_` values, and clear it on save or discard. Verify with tests that the interface receives only a held flag, that formatting the type prints no value, and that the clipboard is untouched.

## 4. The GitHub guides

- [ ] 4.1 Implement the new-token guide: build the prefill URL with `name`, `expires_in`, `contents=write`, `issues=write`, and `pull_requests=write`; make **Name and expiry** and **Permissions** verify steps; keep **Repository access** with **All repositories** and **Generate token**; apply the defaults of 90 days and `agent-credentials-broker YYYY-MM-DD`, at most 40 characters and 366 days. Verify against the prefilled fixture that no fill runs for the verify steps, against the unprefilled fixture that the verify steps fill only the differing fields, and for a name of 41 characters and Metadata added by GitHub.
- [ ] 4.2 Implement the review guide: pick by name on the list, read repository access, permissions, and expiry, list differences, fill what is missing without removing anything, relay **Update**, and offer **Regenerate** within 7 days of expiry. Verify against the token page fixture with one missing permission, an expired token, and a token that needs nothing.

## 5. App integration and documentation

- [ ] 5.1 Start the new-token guide from the Token step and the review guide from the home screen, and save a held token through `internal/items`. Verify with interface tests that **Cancel** leaves nothing held, that **I have a token** offers the entry field, and that **Discard token** says the token stays valid at GitHub.
- [ ] 5.2 In `docs/setup.md`, describe both guides and their by-hand paths. In `docs/design.md`, record the decisions of design.md and the approved narrowing of proposal.md with its date. Verify with `node tools/check-doc-links.mjs`.

## 6. Live check

- [ ] 6.1 With the owner's agreement, on a signed build: create a token with the new-token guide, save it, and unlock with it; then review it, fill one removed permission, and update it. Delete the test token at GitHub afterwards.
