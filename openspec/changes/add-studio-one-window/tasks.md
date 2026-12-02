# Tasks

Run `bun install --frozen-lockfile` once before the first test, and `bunx playwright-core install webkit` once for the interface tests. Each task ends with these checks passing: `go build ./...`, `go vet ./...`, and `go test -race ./...`, each without and with `-tags studio`, and `bun run test`. No test loads a provider's page. Page tests serve `testdata/guide-pages/` at `guide.test` in hidden windows. Go tests of `internal/studio` use a temporary store and a recording opener. Tests that run the built program set `GUIDE_STUDIO_STATE` to a temporary directory.

Names, texts, and sizes are those of design.md. Groups 1 and 2 are the first pull request. Groups 3 to 6 are the second.

## 1. Untagged extension points

- [x] 1.1 In `app/webkit/guide_darwin.{h,m}`, add `presentContent:visible:` and `dismiss` to `GuideWindow`, move the body of `windowWillClose:` into `finishClosing`, and make `guide_close` call `dismiss`. The base class keeps today's behavior. Add `Closed()` to the Go `GuideWindow`. In `webkit_darwin.{h,m}`, export `mainMenu` as a function with its contents unchanged. Name no studio feature. Verify with the untagged page tests of `app/webkit`, unchanged, including `TestTheConfigurationAppsWindowInjectsOnlyThePageScript` with two views. Verify that stage 3's tagged panel tests still pass on `GuidePanelWindow`. Make `finishClosing` release the views as design.md says. Add untagged tests:
  - `Closed()` is false while the window is open and true after `OnClose` runs.
  - `TestAClosedGuideReleasesItsPage`: a weak reference to a closed guide window's page view is `nil` after the close and one turn of the run loop. It fails on the baseline.

## 2. The studio's window

- [x] 2.1 Add `studio_window_darwin.{go,h,m}` with `//go:build studio`. They hold `StudioWindow`, with the left view moved from `GuidePanelWindow`'s panel configuration, the right side, the note that nothing is open, the sizes, and the separator. They also hold `Studio` and `RunStudio`, and tagged cgo test helpers that open a hidden studio window in the test loop. Verify with tagged page tests on a hidden studio window, a test interface, and a recording handler:
  - `TestTheLeftViewFindsOnlyItsHandler`: with nothing open, the left view sees only `broker`.
  - `TestTheLeftViewsFilesReachOnlyIt`: the left view shows its first file, and cannot navigate to `https://guide.test/`. The `broker-panel` scheme is registered on the left view only.
  - `TestTheLeftViewAnswersOnlyItsMainFrame`: ported from `TestThePanelAnswersOnlyItsMainFrame`.
  - `TestTheEmptyRightSide`: the right side holds no web view and shows the note, and the window's title is the studio's.
  - `TestTheLeftColumnKeepsItsWidth` with nothing open: after the window grows 200 points and shrinks 300, the column is 400 points wide, and the right side changed by the same amounts. The window's sizes are those of design.md, clipped to the screen.
- [x] 2.2 Add `StudioGuideWindow` and `OpenGuideInStudio` to the same files. Add a test helper that opens a guide in a given studio window, and helpers that read the right side, the title, and the first responder. Make the ⌘W item **Back to Home** while a guide is open and **Close** otherwise, leave the window's close button closing the window, and make the page view first responder on open and the left view on close. Verify with tagged page tests that open `form.json` in a hidden studio window:
  - `TestThePageFindsNoHandlerOfTheStudio`, ported: the page sees no `window.webkit`, the strip sees only `guide`, and the left view sees only `broker`.
  - `TestTheStudiosFilesReachNeitherThePageNorTheStrip`: a fetch of `broker-panel://panel/` in the strip fails, a page navigation to it leaves the page where it was, and neither the page's nor the strip's configuration has a `broker-panel` handler.
  - `TestTheLeftColumnFollowsThePagesAddress`: ported. The studio window's title names the guide and the host.
  - `TestTheLeftColumnKeepsItsWidth` gains a case with a guide open: the strip and the page take the change.
  - `TestClosingClearsTheRightSide`: after `Close()`, the right side holds no web view and shows the note, `guidePanel.closed` has run in the left view, `Closed()` is true, `OnClose` ran once, the title is the studio's again, and the left view is first responder. A second `Close()` changes nothing.
  - `TestAGuideThatClosesItselfClearsTheRightSide`: the strip posts `{"command":"copied"}` on a hosted guide, and the checks of `TestClosingClearsTheRightSide` pass.
  - `TestBackToHomeLeavesTheSite`: the ⌘W item is titled **Back to Home** with a guide open, closes the guide, and keeps the window. With nothing open, it is titled **Close** and closes the window.
  - `TestTheCloseButtonQuitsWithASiteOpen`: `performClose:` on the studio window with a guide open closes the window, and `OnClose` runs once.
  - `TestOpeningFocusesThePage`: after an open, the page view is first responder.
  - `TestEachOpenHasItsOwnSession`: a cookie set on `guide.test` is absent after a close and a second open in the same studio window.
  - Proof: `go test -race -tags studio ./app/webkit`.
- [x] 2.3 Extend `TestThePanelIsOnlyInTheStudioBuild`, renamed `TestTheStudioWindowIsOnlyInTheStudioBuild`, with `studio_window_darwin.{go,h,m}` and their cgo test helpers. Add `StudioWindow`, `StudioGuideWindow`, and `OpenGuideInStudio` to the markers of `test/signed-build.bun.js`. Verify that each check fails when one file's build line is removed through a Go overlay, or when one marker is misspelled.

## 3. One set of actions

- [x] 3.1 In `internal/studio`, make `Handlers` return one set of actions. Add `Closed()` and `Close()` to `Window`. Make `studio.work` answer `null` when nothing is open or the open window reports `Closed()`. Add `studio.work.close`. Change the refusal of a second open to "A site is open. Go back to Home before you open another." Free the place when the window reports `Closed()`, as well as on the `closed` callback. Verify with Go tests that use a fake window:
  - `TestOneOpenAtATime`, from `TestOneWorkWindowAtATime`: each open is refused while something is open, and nothing new opens. That includes an open that arrives while the opener has not yet returned, with no call on a nil window. After the fake window reports `Closed()`, and before its callback runs, the next open succeeds.
  - `TestTheLeftColumnAsksWhatIsOpen`, from `TestThePanelAnswersWhatIsOpen`: `studio.work` answers each kind, and answers `null` with nothing open.
  - `TestClosingWaitsForThePage`: `studio.work.close` sent while the opener has not yet returned waits for the window. It calls `Close()` once and answers `null` only after `Closed()` is true. With nothing open, it answers `null` and calls nothing. A window that never closes is refused after the time limit; use an injected clock.
  - `TestOpeningAndClosingWriteNothing`, from `TestWorkWindowsWriteNothing`: the stage 3 assertions, with `studio.work.close` in the sequence.
  - Proof: `go test -race ./internal/studio`.

## 4. The program and its interface

- [x] 4.1 In `cmd/guide-studio`, run `webkit.RunStudio` with `index.html`, the embedded `ui` files, and one router. Open each guide with `webkit.OpenGuideInStudio` and `NoRelay`. Clear the outcome's token and call `closed` on close. Port `TestTheWorkWindowIsTheConfigurationAppsGuideWindow` to `TestTheStudioOpensTheConfigurationAppsGuide`: the open function gets the page script alone, the work's recipe and values, and `NoRelay`. The one router answers `studio.state`, `studio.draft.open`, `studio.work`, and `studio.work.close`. Verify that `TestTaggedStudio/reports_the_clone_from_the_native_window` passes through the new window.
- [x] 4.2 Merge the work panel into `cmd/guide-studio/ui`. Make `main.js` choose the home screen or the work screen from `studio.work`, add `screens/work.js` with **Back to Home**, its accessible name, the line about going back to Home, and **Start a guide** for an explored site, and define `window.guidePanel.navigated` and `closed`. Rename **Clone** to **Broker checkout** and add its help line. Style the home screen for a 400-point column. Merge `test/studio-panel.test.js` into `test/studio-shell.test.js`, and load the interface at 400 by 600 points with a stub router:
  - The stage 3 panel tests, now on the work screen: each kind's header and outline, the address after `navigated()`, out-of-order replies, the refusal above a 40-step outline, and no request to another origin.
  - **Open** shows the work screen, which has no **Open** or **Explore**. **Back to Home** sends `studio.work.close` and shows the home screen with the state read again. The work screen has no control labelled **Close**.
  - `guidePanel.closed()` shows the home screen. A second call changes nothing.
  - Focus: after **Open**, the work screen's heading has focus. After a close, the closed row's **Open** button has focus, or the **Explore a site** address field after an explored site.
  - An address typed under **Explore a site** survives an **Open** and a **Back to Home**, and survives a refused **Open**, with the refusal beside the row.
  - After **Explore**, the work screen shows the proposal. A changed name survives **Back to Home** and shows on the home screen. **Start draft** in the work screen shows the saved message and removes the form.
  - The home screen shows **Broker checkout**, the path, and the help line, with no horizontal scroll at 400 points for a 120-character path.
  - Proof: `node --test test/studio-shell.test.js`.
- [x] 4.3 Port `TestTheWorkPanelLoadsItsInterface` to `TestTheStudioWindowLoadsItsInterface`. It runs the real interface and router in a hidden studio window, explores `HTTPS://GUIDE.TEST:443/settings`, and compares **This page** with `Address()` before and after a navigation. It then presses **Back to Home** in the left view and finds the home screen and an empty right side. Port `TestTheStudioShowsTheSameStepAsTheApp`, `TestTheStudioOpensAGuideWithAnExplicitDefaultPort`, `TestTheWorkWindowRelaysNoClick`, and `TestTheStudioFillUsesOnlyNonSubmittingMenus` to open the studio's guide in a studio window.

## 5. Remove the stage 3 panel

- [x] 5.1 Delete `guide_panel_darwin.{go,h,m}`, `guide_panel_testing_darwin.{go,m}`, `guide_panel_test.go`, `ui/panel.html`, `ui/panel.js`, `Panel`, and `OpenGuideWithPanel`. Fold `initialContentSize` and `minimumContentSize` into the base `presentContent:visible:`. Remove the panel's names from the build test, and `GuidePanelWindow` and `OpenGuideWithPanel` from the signed-build markers. Keep `broker-panel`. Verify that `rg -n 'GuidePanelWindow|OpenGuideWithPanel|panel\.html' app cmd internal test` finds nothing, and that the checks of group 2 still pass.

## 6. Documentation and demo

- [x] 6.1 In `docs/reference.md`, section `cmd/guide-studio`, describe the one window, the left column's two screens, **Broker checkout**, the right side and its note, **Back to Home** and ⌘W, the window's close button and ⌘Q, which quit, and the refusal of a second open. Remove the work window. In `docs/design.md`, replace the bullet "One work window keeps the page and its outline together" with the one window and the guide's views built per open, compiled only into the studio's build. Update `design/guide-studio/design-notes.md`, "One window", and its open question about the home window, and the roadmap's stage 3 entry. Verify with `node tools/check-doc-links.mjs`. Change the `checkReference` assertions of `TestTaggedStudio` to find "A site is open. Go back to Home before you open another." and **Broker checkout**.
- [ ] 6.2 Run the owner's demo of design.md on GitHub with the owner's account, after the second pull request's checks pass. It creates no token and changes no file of the clone. Verify that `git status --porcelain` is empty before and after. Report any misbehavior, with its step, to the owner before stage 4 starts.
