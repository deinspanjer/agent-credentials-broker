# Tasks

Run `bun install --frozen-lockfile` once before the first test. Each task ends with `go test -race ./...`, `go vet ./...`, and `bun run test` passing. Page tests run the page script in a headless WebKit view with every network request blocked except the test HTTPS origin that serves the pages: groups 1 to 3 use the hand-made pages in `testdata/guide-pages/`, and group 5 uses the fixtures that the guide studio saves in `testdata/guides/`. None loads a live provider page. Group 7 is a live check.

Groups 1 to 3 come first, because `add-guide-studio` links their recipe package, page script, host checks, and guide window. Group 4 is the work of the studio's roadmap, `design/guide-studio/roadmap.md`. Groups 5 to 7 follow it.

## 1. Recipes and the step engine

- [x] 1.1 In `internal/guide`, define the recipe types of design.md, the fixed list of app values, and the recipe check with fixed failure text at a path. Verify with Go tests that the check names the path of: an unknown key, a step without Recognize, Read, Done, or By hand, a fill naming an unknown app value, a preset field whose parameter the opening address lacks, an `http:` route, and a token field on a step other than the last.
- [x] 1.2 Add `testdata/guide-pages/`: a one-page form and a two-page wizard, each with a test recipe, and pages with two matching controls, a disabled control, a token page, a sign-in page, and a page in another language. Implement the engine: the current step as the first recognized step whose Done is false, unrecognized earlier steps as passed, page states, verify steps, and Done operators. Verify against these pages that each page's current step is recognized, that the wizard's second page shows its own step and the first page's step as done, that going back shows the first page's step again, that a prefilled verify step needs no fill and a differing one fills only the differing field, and that renaming a step's label in a test recipe changes the strip and step list fixtures.

## 2. The page script and the host's checks

- [x] 2.1 Write the page script: take the recipe's tables as data, recognize the current step, read states only, fill one control at a time on exactly one match, and relay one click. Verify against the hand-made pages: the current step is recognized; a reading holds no field text; a match of a wrong name returns only not equal, and a match of a repository list returns only the host's missing items; two matching controls stop the fill; a fill never presses a button named in a list of forbidden labels; a navigation during a fill discards its result.
- [x] 2.2 In the host, check each reply against the step's allowed reads and discard any other, inject the script only on the recipe's origin and routes, load only HTTPS, and expose only the guide's commands to the strip. Verify with hand-made pages for a wrong-step reply, a federated sign-in origin, and an HTTP address.

## 3. The guide window

- [x] 3.1 Add the guide window to `app/webkit`: a strip view and a page view with `WKWebsiteDataStore.nonPersistentDataStore`, the page host in the window title, and the one strip button with the labels of design.md. It takes the parsed recipe and the scripts to inject from its caller. Verify with a test that two guide windows share no cookie, that closing a window leaves no website data on disk, and that a window opened by the configuration app injects only the page script.
- [x] 3.2 Hold a read token in a non-printable, non-serializable type, accept only values of the recipe's token form, and clear it on save or discard. Verify with tests that the interface receives only a held flag, that formatting the type prints no value, and that the clipboard is untouched.

## 3a. GitHub's own controls

The owner's snapshots of GitHub's pages on 2026-12-01 showed custom menus, a date field behind a menu choice, a confirmation dialog that repeats **Generate token**, and a token page that edits in place.

- [x] 3a.1 Scope every matcher to an open modal dialog; choose in a menu or list that a popup button opens, never unchoosing a chosen item and closing a list that stays open; read a popup button's choice; fill a date behind the option that shows its field and read the date that an element shows; let a fill follow another fill's reading; list what the page adds as added; keep a step without a fill and without Done open while the page shows it; offer a next action only after a fill when the recipe says so. Verify with Go tests of the check and the host, and with page tests on the hand-made pages `cases/menus` and `cases/token` built like GitHub's: the prefilled form needs no fill and lists Metadata as added; the form that lost its presets gets Custom and the date, Issues' level, and missing permissions through Add permissions, clicking only the menus' buttons and items; a missing menu choice stops; the dialog's button is the one relayed; Update is offered after a fill and not after the page loads again.

## 4. The GitHub recipes

- [ ] 4.1 Complete the change that the last stage of the studio's roadmap, the GitHub guides, proposes, which authors `guides/github-new-token.json` and `guides/github-review-token.json` with the guide studio and writes their fixtures in `testdata/guides/` and GitHub's profile in `guides/sites/`. Verify with the studio's fixture test, which runs the recipe check on each file in `guides/` with its site's profile.

## 5. The GitHub guides

- [ ] 5.1 Add the `guides` package, `guides/guides.go`, which embeds the recipes, `*.json`, and the site profiles, `sites/*.json`, and whose test runs the check on each recipe with its site's profile, and make `tools/build.mjs` run `go test ./guides` before it compiles the configuration app. The configuration app takes its recipes only from this package. Verify with a `tools/build.mjs` fixture where a bad recipe stops the build before the app compiles, and with a test that no action of the configuration app's router takes a recipe or a file path.
- [ ] 5.2 Implement the new-token guide on `guides/github-new-token.json`: build the prefill URL with `name`, `expires_in`, `contents=write`, `issues=write`, and `pull_requests=write`; make **Name and expiry** and **Permissions** verify steps; keep **Repository access** with **All repositories** and **Generate token**; apply the defaults of 90 days and `agent-credentials-broker YYYY-MM-DD`, at most 40 characters and 366 days. Verify against the studio's fixtures that no fill is pending for the verify steps on the prefilled pages, that on the `unprefilled` fixtures the guide lists only the differing fields as to fill, that on a test-side edit of a prefilled fixture with one preset field changed, named in its test, it lists only that field, and for a name of 41 characters and Metadata added by GitHub. A fixture has no scripts, so the fills themselves are proven on the hand-made pages of task 3a.1 and on the live page when the guides are authored, in the last stage of the studio's roadmap.
- [ ] 5.3 Implement the review guide on `guides/github-review-token.json`: pick by name on the list, read repository access, permissions, and expiry, list differences, fill what is missing without removing anything, relay **Update**, and offer **Regenerate** within 7 days of expiry. Verify against the token page fixture and test-side edits of it, each named in its test: one missing permission, an expired token, and a token that needs nothing.

## 6. App integration and documentation

- [ ] 6.1 Start the new-token guide from the Token step and the review guide from the home screen, and save a held token through `internal/items`. Verify with interface tests that **Cancel** leaves nothing held, that **I have a token** offers the entry field, and that **Discard token** says the token stays valid at GitHub.
- [ ] 6.2 In `docs/architecture/broker.c4`, add `broker.configApp -> github` with the text of design.md, "Architecture model". Verify with `npx --yes likec4@1.61.1 validate docs/architecture --max-warnings 0` and `npx --yes likec4@1.61.1 format docs/architecture --check`.
- [ ] 6.3 In `docs/setup.md`, describe both guides and their by-hand paths. In `docs/design.md`, record the decisions of design.md, including that recipes are embedded at build and the app reads none from disk, and the approved narrowing of proposal.md with its date. Verify with `node tools/check-doc-links.mjs`.

## 7. Live check

- [ ] 7.1 With the owner's agreement, on a signed build: create a token with the new-token guide, save it, and unlock with it; then review it, fill one removed permission, and update it. Delete the test token at GitHub afterwards.
