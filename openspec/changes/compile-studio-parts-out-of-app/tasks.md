# Tasks

Run `bun install --frozen-lockfile` once before the first test. Each task ends with these checks passing:

- `go build ./...`, `go vet ./...`, and `go test -race ./...`, each without and with `-tags studio`.
- `bun run test`, which includes the signed-build test.

No test loads a provider's page. Page tests serve `testdata/guide-pages/` at `guide.test` in hidden windows. Names, files, and signatures are those of design.md, "Where each part goes".

Each move keeps the behavior of the code it moves. A task is wrong if it changes an existing test's assertion for any reason except how the test builds a studio guide or where the test lives.

## 1. Before the change

- [x] 1.1 Archive `add-studio-capture-pages`, as its design asks the next stage to do. Do this only when every task in that change is checked: its second pull request has merged and its owner demo has been reported. If any task is still open, stop and report: this change waits for it (design.md, "Stage 5 is built after stage 4 is finished"). Run `openspec archive add-studio-capture-pages --yes`. Verify with `openspec validate --specs --strict` and `openspec validate compile-studio-parts-out-of-app --strict`.

## 2. The parts move

- [x] 2.1 Move the host's studio parts and the window's Go side together. Doing both in one task means the untagged build never calls a part that is gone.
  - **In `internal/guide`:**
    - Add `studioMode` to `host_studio.go` and `host_unstudio.go`, and embed it in `Host`.
    - Move `NoRelay`, `textNoRelay`, `textNoToken`, `Reload`, and `NextAction` to `host_studio.go`, and add `OnOrigin` there.
    - Replace the mode's branch in `strip()` with `studioRelayStrip`.
    - Update the comment on `Host.address`.
  - **In `app/webkit`:**
    - Add the tagged file `guide_studio_darwin.go`, with `StudioGuide` and `openStudioGuide`.
    - Give `openGuide` its host parameter, and remove `Guide.NoRelay`, `Guide.StartScripts`, and `GuideWindow.origin`.
    - Move `Run`, `runs`, `goGuideRun`, and `Reload` into the new file, with `Run` checking `OnOrigin`. Move `DocumentRevision` and `goStudioDocumentActivated` there from `studio_window_darwin.go`.
    - Move `guide_run`, which calls `goGuideRun`, in the same task: declare it in `studio_window_darwin.h`, and define it in `studio_window_darwin.m`. Declare `pageRevision` and `evaluatePage:input:completion:` in `guide_darwin.h`. Without the tag, `_cgo_export.h` no longer declares `goGuideRun`, so the untagged `guide_darwin.m` must not call it after this task.
    - For this task, `openStudioGuide` still passes the start scripts through `guide_open_options.start`, which task 2.2 removes.
  - **Callers:** update `OpenGuideInStudio`, `openTestStudioGuide`, `TestStudio.Open`, `internal/studio/opener.go`, the `open` parameter of `studioControls` in `cmd/guide-studio/main.go`, `cmd/guide-studio/work_test.go`, and the tagged tests of `app/webkit` to build a `StudioGuide`.
  - **Tests:**
    - Move `TestANoRelayHostRelaysNoClickAndReadsNoToken` and `TestReloadReadsTheSamePageWithTheNewRecipe` to `host_studio_test.go`.
    - Split `TestTheStudiosStripShowsTheGuidesTexts` as design.md says.
    - Add the tagged table test of `OnOrigin` from design.md.

  Verify:
  - The moved tests pass with the tag, with unchanged assertions. The untagged table test asserts each row's app button. The `OnOrigin` cases pass.
  - `TestTheConfigurationAppsWindowInjectsOnlyThePageScript` and the other untagged tests of `app/webkit` and `internal/guide` pass unchanged.
  - `TestTheWorkWindowRelaysNoClick`, `TestTheStudioOpensAGuideWithAnExplicitDefaultPort`, the capture tests, and the studio window tests pass with the tag, with assertions unchanged.
- [x] 2.2 Move the start script's injection.
  - Drop `start` from `guide_open_options` and from `openURL:`, in `GuideWindow` and in `StudioGuideWindow`'s override.
  - Add `pageUserScripts` to `GuideWindow`, returning an empty array. In `openURL:`, add each returned script to the page configuration's user content controller. Do this right after `self.world` is set, before the lines that set the page's data store and preferences, and before the page view is created.
  - Give `StudioGuideWindow` `startScript` and an override of `pageUserScripts`. It returns the `WKUserScript` as today, at document start, main frame only, in `self.world`, or none when `startScript` is nil.
  - Make `OpenGuideInStudio`, `studio_open_guide`, and `studio_test_guide` take `const char *start` and copy it before they return. Have `openStudioGuide` pass it through them.

  Verify:
  - `TestAMarkKeepsTheClickFromThePage`, on `cases/shared`, passes with the tag: the start script still registers before the page's own listeners.
  - The capture tests pass with the tag.
  - `TestTheConfigurationAppsWindowInjectsOnlyThePageScript` still reports `userScripts=0` without the tag.
  - `GUIDE_STUDIO_SELF_CHECK=1 GUIDE_STUDIO_STATE=$(mktemp -d) go run -tags studio ./cmd/guide-studio` exits 0 and prints the clone.
- [x] 2.3 Add the tagged page test of `Reload` from design.md, unless stage 4's task 4.1 already added a page test of `Reload`. Verify that the new label shows, and that `Address()` is unchanged.

## 3. The proof

- [x] 3.1 Replace `TestTheStudioWindowIsOnlyInTheStudioBuild` in `app/webkit/studio_window_build_test.go` with `TestStudioFilesAreOnlyInTheStudioBuild`, as design.md describes.
  - It covers `.` and `../../internal/guide`.
  - Its explicit list holds today's five files, `guide_studio_darwin.go`, `host_studio.go`, and `host_unstudio.go` as untagged only.
  - It applies the rule to every `//go:build studio` file.

  Add the markers of design.md to `test/signed-build.bun.js`. Verify:
  - Both tests pass on this branch.
  - Every marker is in the studio build. Drop or replace a marker that is not, and say why in the pull request.
  - A misspelled marker makes the signed-build test fail.
  - In a temporary worktree of `origin/main`, the two new test files fail. The file test fails because `guide_studio_darwin.go` is missing. The signed-build test fails because the app holds at least `The studio relays no click.`, `The studio reads no token.`, `goGuideRun`, and `initWithSource:injectionTime:forMainFrameOnly:inContentWorld:`. Keep that output for the pull request, then remove the worktree.
  - Run `go list -tags= -f '{{.ImportPath}} {{.GoFiles}} {{.CgoFiles}} {{.MFiles}} {{.HFiles}}' ./app/webkit ./internal/guide`, and the same with `-tags=studio`. Keep both outputs for the pull request.

## 4. Documentation

- [ ] 4.1 Update the documentation, then verify with `node tools/check-doc-links.mjs`.
  - **`docs/design.md`.** Extend the bullet "A separate program, never in the signed bundle", as design.md says, and link ADR 4.
  - **`design/guide-studio/requirements.md`.** Give stage 5's requirement and its scenario "The panel's code" the spec's wording, without the repeated sentence on build settings.
  - **`docs/design.md`, the bullet "One window hosts a fresh guide on each open".** Name the guide window's untagged extension points, `pageDocumentDidActivate` and `pageUserScripts` among them. Say three things:
    - The hooks hand over no page check, and `pageUserScripts` gets no configuration.
    - Tagged overrides can still reach the page view through `page`.
    - In the studio, the page checks and the no-handler rule therefore rest on review and on `TestThePageFindsNothingOfTheStudio`.

    Follow design.md's "This extends ADR 7 without changing its decision". ADR 7 stays as written.
  - **`design/guide-studio/design-notes.md`.** Under "Studio-only code is compiled out of the app", note that package helpers that the app never calls stay untagged, and that tests prove the Go-only parts by the files that each build selects.

## 5. Report

- [ ] 5.1 In the pull request:
  - List each moved part with its new file, as design.md's table does.
  - Include the baseline failures and the `go list` outputs of task 3.1.
  - Name the tests that moved to the tagged suite.
  - Include the output of both suites.
  - Say that there is no owner demo, and why, as design.md says.

  Verify that `git status --porcelain` is empty after the last commit, and that `openspec validate compile-studio-parts-out-of-app --strict` passes.
