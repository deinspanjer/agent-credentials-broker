# Tasks

Run `bun install --frozen-lockfile` once before the first test, and `bunx playwright-core install webkit` once for the interface tests. Each task ends with `go build ./...`, `go vet ./...`, and `go test -race ./...`, each without and with `-tags studio`, and `bun run test` passing. No test loads a provider's page: page tests serve `testdata/guide-pages/` at `guide.test` in hidden windows, Go tests of `internal/studio` pass a temporary store and a recording opener, and tests that run the built program set `GUIDE_STUDIO_STATE` to a temporary directory.

Names, texts, and paths below are those of design.md. Groups 1 and 2 are the first pull request; groups 3 to 6 are the second.

## 1. Archive stage 2

- [x] 1.1 Archive `add-studio-open-guide` as `add-studio-scaffold` was archived: settle its candidate ADR by the bar in `AGENTS.md`, "Decision records", run `openspec archive add-studio-open-guide --yes` to sync its requirements into `openspec/specs/guide-studio/spec.md`, and commit; then delete the archived directory in a following commit. Verify that `openspec validate --all --strict` passes and that `! openspec validate add-studio-open-site --strict 2>&1 | grep -q 'Archive would refuse'` exits with status 0.
  - Proof: the archive and removal are separate commits. ADR 6 records the store decision. The strict checks validate the synced spec and show no archive refusal for this change.

## 2. The panel in `app/webkit`

- [x] 2.1 Add the untagged extension points of design.md to the guide window: move the window's interface into a header, make the window through a function that takes its class, and give the class methods for its content sizes, its layout, a change of the page's address, and closing, which the base class implements as today. Name no studio feature in them. Extend `guide_test_page` to report the number of views in the window's content. Verify with the untagged page tests of `app/webkit`, unchanged, and with `TestTheConfigurationAppsWindowInjectsOnlyThePageScript` expecting two views.
  - Proof: `go test -race ./app/webkit` exercises the base window, including the two-view assertion.
- [x] 2.2 Add `Panel` and `OpenGuideWithPanel` in `guide_panel_darwin.go` and the subclass `GuidePanelWindow` in `guide_panel_darwin.m`, both with `//go:build studio`: the layout and sizes, the panel's configuration with its data store, the `broker-panel` scheme, the `broker` handler with a reply and its checks, the navigation policy, and `window.guidePanel?.navigated()` after the Go window records each address. Put the test helpers that need cgo, such as an evaluation in the panel view and a resize, in a tagged file outside the tests. Verify with tagged page tests that open a panel of test files with a recording handler:
  - `TestThePageFindsNoHandlerOfTheStudio`: the page's page world has no `window.webkit`; the strip's has only `guide`; the panel's has only `broker`.
  - `TestThePanelsFilesReachOnlyThePanel`: the panel shows its first file; a fetch of `broker-panel://panel/` in the strip fails; a page navigation to it leaves the page where it was; the panel cannot navigate to `https://guide.test/`.
  - `TestThePanelAnswersOnlyItsMainFrame`: a message from the panel's main frame reaches the handler and its reply returns to the panel; one from a frame inside the panel is refused and the handler records nothing.
  - `TestThePanelFollowsThePagesAddress`: after the page goes from `/tokens/new` to `/settings`, `guidePanel.navigated` has run and `Address()` ends in `/settings`.
  - `TestThePanelKeepsItsWidth`: after the window is made 200 points wider and then 300 narrower, the panel is 400 points wide and the page's width changed by the same amounts.
  - `TestEachPanelWindowHasItsOwnSession`: a cookie set on `guide.test` in one window is absent in the next after the first closes.
  - Proof: `go test -race -tags studio ./app/webkit` runs all six tests against hidden WebKit views. The navigation test reads the real delegate's cancellation so a failed page load cannot count as a refusal.
- [x] 2.3 Prove that the configuration app's build compiles no panel file. Add `TestThePanelIsOnlyInTheStudioBuild`, untagged: `go list -f` over `app/webkit` without the tag selects neither `guide_panel_darwin.go` nor `guide_panel_darwin.m`, and with `-tags studio` selects both. Verify that it passes, and that it fails when the build line is removed from either file.
  - Proof: the selection check covers the implementation, header, and cgo test helpers. Removing the build line from either implementation file through a Go overlay makes the untagged case fail for that file. ADR 4 governs the build boundary.

## 3. The strip in the studio's mode

- [x] 3.1 In `internal/guide/host.go`, remove the texts and overrides of the old studio, and show for a recipe without steps "This guide has no steps yet." or, without a name, "No guide yet." on its origin, as design.md says. Keep the replaced offers of a next action and a token. Replace `TestABlankRecipeReadsThePageAndTheStudioNamesItsNextAction` with `TestTheStudiosStripShowsTheGuidesTexts`, which compares the strip of a host with and without `NoRelay` for the hand-made replies of `form.json`, `wizard.json`, and `menus.json` and finds them equal except for the two offers, and `TestARecipeWithoutStepsSaysSo`, which checks both texts on the origin, the outside text off it, and that no call of the page script is made. Keep `TestANoRelayHostRelaysNoClickAndReadsNoToken` passing.
  - Proof: `go test -race -tags studio ./internal/guide`. The strip comparison and the no-step status tests both fail against the old strip.

## 4. Work windows

- [x] 4.1 In `internal/studio`, add `Work`, `Window`, and `Opener`, pass the opener to `Handlers`, and keep at most one work window. Make `studio.draft.open` and `studio.guide.open` open work windows, and `studio.explore` open the explored address before it answers with the proposal. Serve `studio.work` on a router of its own for the panel. Add the test values. Verify with Go tests that use a recording opener and a fake window:
  - `TestADraftOpensOnTheRootOfItsSite`: the work is a draft whose recipe has the draft's name and origin, no routes, no steps, and the opening address `https://example.com/`.
  - `TestAGuideOpensOnItsOpeningAddress`: the recipe is the parsed guide, and the values are the test values, with the token name `guide-studio test` and the date.
  - `TestExploringOpensTheAddressAndProposesAName`: `https://example.com/settings` opens a site work on that address and answers `example-`; `http://example.com/tokens` opens nothing.
  - `TestOneWorkWindowAtATime`: with a window open, each opening action is refused with its fixed text and opens nothing, an explore proposes nothing, and `studio.work` still answers what the first window holds; after `closed` runs, the next open succeeds.
  - `TestThePanelAnswersWhatIsOpen`: `studio.work` answers the kind, the site, the fake window's address, and the outline of each kind, and is refused when no window is open; the home screen's router does not serve it.
  - `TestAFailingGuideOpensNoWindow`.
  - `TestWorkWindowsWriteNothing`: opening a draft and an explored address, changing the fake window's address to one with a path and a query, and closing leave every path, mode, and content digest of the store and of a scratch clone as they were, and no file holds the address.
  - Proof: `go test -race ./internal/studio`. The scratch clone and store snapshots include every path and file digest after the work windows close.
  - `TestExplicitDefaultPortDraftsUseOneSite` checks that new drafts omit `:443` from the key and origin and old drafts with that key still open without a rewrite.
- [x] 4.2 In `cmd/guide-studio`, open a work window as `app.GuideWindow` with `NoRelay` set through `webkit.OpenGuideWithPanel`, with `panel.html` and the panel's router; clear the outcome's token and call `closed` when it closes. Build the guide and the panel first and hand both to an open function, `webkit.OpenGuideWithPanel` in the program, as design.md describes. Verify with `TestTheWorkWindowIsTheConfigurationAppsGuideWindow`, tagged, which gives the program's opener a recording open function that returns a fake window, opens a draft through `studio.draft.open`, and checks what the open function received:
  - the guide: the page script alone, the work's recipe and values, and `NoRelay`;
  - the panel: `Panel.Page` is `panel.html`, and `fs.ReadFile(Panel.Files, Panel.Page)` returns the embedded `ui/panel.html`;
  - `Panel.Handle` with the message `{"action":"studio.work"}` answers the draft's kind, site, and outline with the fake window's `Address()`, and answers the new address after the fake window's address changes.

  Verify with tagged page tests in `app/webkit`'s external test package:
  - `TestTheStudioShowsTheSameStepAsTheApp`: `form.json` through `app.GuideWindow`, once as the configuration app opens it and once with `NoRelay` and a panel, on the same page: both strips show the same step, and **Fill this step** sets the same fields.
  - `TestTheWorkWindowRelaysNoClick`: on the token form with its fields done, the strip offers no button for **Generate token** and says to press it on the page; a press of the strip adds nothing to the page's `window.clicks`.
  - `TestTheStudioFillUsesOnlyNonSubmittingMenus`: the literal `write` presets apply on load, and a fill sets the test values through menu clicks and records no submission.
  - Proof: `go test -race -tags studio ./cmd/guide-studio ./app/webkit`. The wiring test calls the real `Panel.Handle` and reads its embedded entry page. `TestTheWorkPanelLoadsItsInterface` uses the real panel router with a native window on `guide.test` and compares **This page** with `GuideWindow.Address()` before and after navigation.

## 5. The interface

- [x] 5.1 Add `ui/panel.html` and `ui/panel.js` as design.md describes, using `screens/outline.js`, with `window.guidePanel.navigated` calling `studio.work` again. Verify with interface tests in `test/studio-panel.test.js` that load the panel at 400 by 600 points with a stub router:
  - a draft, a guide, and an explored site each show their name, kind, site, address, and outline, and the panel has no control that changes them;
  - after `guidePanel.navigated()`, the panel shows the new address that `studio.work` answers;
  - with a guide of 40 steps scrolled to its end, a refused `studio.work` after `guidePanel.navigated()` shows its text inside the visible part of the panel;
  - the panel requests nothing from another origin.
  - Proof: `node --test test/studio-panel.test.js`. The tests also send replies out of order and verify that the older address does not return.
- [x] 5.2 Change the home screen: **Open** opens a work window and shows a refusal beside its row, the address button is **Explore**, and the outline screen and **Home** are gone. Every refusal of a home-screen action shows on the home screen beside that action. Update `test/studio-shell.test.js`: **Open** sends its action and stays on the home screen; a refusal of **Open** with "A work window is open. Close it before you open another." shows beside that row; **Explore** sends `studio.explore`, shows the proposal, and keeps the typed name after a refused **Start draft**. Replace "a written guide opens its read-only outline without taking the typed address" with a test in which the author types an address under **Explore a site**, presses **Open** on a guide whose action succeeds, then **Open** on a guide whose action is refused: after each, the address field holds the typed address, and no `studio.draft.start` was sent. Remove the other tests of the outline screen.
  - Proof: `node --test test/studio-shell.test.js` exercises both guide opens, a draft open, and the field and row refusals with stub replies.
- [x] 5.3 Add `broker-panel`, `GuidePanelWindow`, and `OpenGuideWithPanel` to the markers of `test/signed-build.bun.js`, which the app's executable must not hold and the studio build must. Verify with `bun run test`, and that the test fails when one marker is misspelled.
  - Proof: `bun run test` checks the studio executable and configuration app signed with fixture tools. Substituting `OpenGuideWithPnael` makes `bun test ./test/signed-build.bun.js` fail at the studio marker assertion.
  - The same test checks both new strip texts. Before the host logic moves behind the build tag, the signed app contains `This guide has no steps yet.` and the test fails.

## 6. Documentation and demo

- [x] 6.1 In `docs/reference.md`, section `cmd/guide-studio`, describe the work window, the panel, where each work window opens, the one window at a time and its refusal, the test values, and that closing a work window ends the provider's session; remove the outline screen. In `docs/design.md`, under "The guide studio authors recipes on the live page", add the decision of one window with the panel compiled only into the studio's build, and extend "A separate program, never in the signed bundle" with the panel. Verify with `node tools/check-doc-links.mjs` and with a subtest of `TestTaggedStudio` whose `checkReference` finds "A work window is open. Close it before you open another." and `guide-studio test` in the reference.
  - Proof: `node tools/check-doc-links.mjs` checks the links. `TestTaggedStudio/documents_work_windows` checks the refusal and token name in the reference.
- [x] 6.2 Run the owner's demo of design.md on a provider's real site with the owner's own account, after the second pull request's checks pass. It needs no token and changes no file of the clone. Verify that `git status --porcelain` is empty afterwards. If the window misbehaves, report it and the two choices of design.md to the owner before stage 4 starts.
  - Proof: The owner confirmed that exploring, opening the draft, signing in, navigating and pasting, resizing, and reopening signed out all worked. `go test -race -tags studio -count=1 -run TestThePageFindsNoHandlerOfTheStudio ./app/webkit` passed, and `git status --porcelain` was empty before and after the demo.
