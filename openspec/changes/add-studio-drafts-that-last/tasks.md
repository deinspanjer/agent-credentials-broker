# Tasks

Run `bun install --frozen-lockfile` once before the first test, and `bunx playwright-core install webkit` once for the interface tests. Each task ends with these checks passing: `go build ./...`, `go vet ./...`, and `go test -race ./...`, each without and with `-tags studio`, and `bun run test`. No test loads a provider's page. Page tests serve `testdata/guide-pages/` at `guide.test` in hidden windows. Go tests of `internal/studio` use a temporary store, a temporary clone, and the fake window of the existing tests, which records `Reload` and `PanelChanged`. Every test sets `GUIDE_STUDIO_STATE` to a temporary directory. A test that needs Git runs `git init` in its temporary clone; the studio itself runs no Git command.

Names, texts, and shapes are those of design.md. Groups 1 to 4 are the first pull request. Groups 5 to 8 are the second.

## 1. Before the change

- [x] 1.1 Archive `compile-studio-parts-out-of-app`, whose tasks are all checked. First read its design's candidate ADRs and judge each by the bar under "Decision records" in `AGENTS.md`; write an ADR only for one that clears it, with the commands given there, and name each declined candidate with its reason in the pull request. Run `openspec archive compile-studio-parts-out-of-app --yes` and commit; delete the archived directory in a following commit. Verify with `openspec validate --specs --strict` and `openspec validate add-studio-drafts-that-last --strict`.

## 2. The lenient parse

- [x] 2.1 Make the untagged `decode` return the recipe it built beside its problems, with `Parse` still returning nil on any problem. Add `ParseDraft` in `internal/guide/parse_studio.go`, tagged `studio`, as design.md describes. Add `guide.ParseDraft` to the markers of `test/signed-build.bun.js`. Verify with tagged Go tests in `internal/guide`:
  - `TestParseDraftAgreesWithParse`: each recipe of `testdata/guide-pages/` gives the recipe that `Parse` gives, no failure, and `ok`.
  - `TestParseDraftKeepsWhatIsMissing`: for each required value of a recipe, a step, a state, a fill, a reading, a next action, and a scrub rule, removing it gives `ok`, a recipe that keeps the step or part, and a failure at its path; none panics.
  - `TestParseDraftRefusesWhatIsNotARecipe`: an unknown key, a repeated key, a wrong type, a step that is a string, and half a file each give no recipe and `ok == false`, with the strict parse's failure.
  - `TestAStageTwoDraftParses`: `{"name", "origin", "steps": []}` gives `ok`, no step, and no failure at any `steps.N`.
  - `TestAnEmptyOptionLabelIsAFailure`: an empty option label gives `ok` and a failure at its path.
  - The untagged tests of `internal/guide` pass unchanged: `Parse` and `Check` report what they reported before.
  - `TestStudioFilesAreOnlyInTheStudioBuild` finds `parse_studio.go` in the studio build only, and the signed-build test fails when the marker is misspelled.

## 3. A recipe that fails the check opens

- [x] 3.1 Read drafts with `ParseDraft` in `internal/studio`, replacing the `draft` type. Build the runnable recipe and the failures in words as design.md describes, and add `failures` and `runs` to `studio.work` and `failureCount` to each draft entry of `studio.state`. Verify with Go tests that use the fake window:
  - `TestAFailingDraftRunsItsCompleteSteps`: a draft whose second of three steps lacks its by-hand sentence opens; the recipe that the opener gets has the first and third steps in order; `failures` reads `Step 2 “…”, by-hand sentence: a required value is missing`.
  - `TestADraftWithoutRoutesRunsNoStep`: a draft with steps and a failure at `routes`, and one at `languages`, each give a recipe with no step, `runs == false`, and the failure.
  - `TestAFailingScrubRuleReachesNoPage`: a draft with a valid and an invalid scrub rule sends only the valid one in a capture's page call.
  - `TestFailuresReadInWords`: a failure of an interruption, a nested fill control, and the recipe's `tokenForm` each read as design.md's words, with indexes from 1.
  - The existing tests of stage 2 to 4 drafts pass with their assertions unchanged but for the new fields: tests that compare a whole `entry` or `studio.work` answer, such as those of `catalog_test.go`, `start_test.go`, and `work_test.go`, gain `failureCount`, `failures`, and `runs` as a stage 2 draft has them. A draft that is not a recipe, or whose name or origin differs, is still listed as unreadable and refused at open.
- [x] 3.2 Open a guide in `guides/` that is a recipe and fails the check, on its opening address or the root of its site as design.md says, and list it with `failureCount`; list a file that is not a recipe with the problem "This file is not a recipe." and refuse its open. Verify with Go tests: `TestAFailingGuideOpens` (a guide whose second step lacks its marker opens on its opening address, with that one failure, and its other steps run); `TestAFailingOpeningAddressOpensTheRoot`; `TestAFileThatIsNotARecipeDoesNotOpen`. Verify with a tagged page test in `app/webkit`, `TestAFailingRecipeShowsItsFirstStep`: a copy of `form.json` whose second step lacks its by-hand sentence, run as the studio runs it, shows the first step on `/tokens/new`.

## 4. The open guide's file applied live

- [x] 4.1 Add `panelChanged` to `StudioGuideWindow` and `GuideWindow.PanelChanged()` in the tagged files of `app/webkit`, and `PanelChanged()` to `studio.Window`. Add `guidePanel?.changed` to the markers of `test/signed-build.bun.js`. Verify with a tagged page test, `TestPanelChangedReachesTheLeftColumnOnly`: after `PanelChanged()`, the left view's `guidePanel.changed` has run once, and the page's and the strip's worlds have no `guidePanel`.
- [x] 4.2 Poll the open guide's file and apply a change, as design.md says, with the `after` function of `NewControls`; add `fileChange` to `studio.work` and call `PanelChanged` after each change. Verify with Go tests that drive the poll with a test clock:
  - `TestASavedGuideIsApplied`: a save by rename and a save in place each give one `Reload` with the new recipe and one `PanelChanged`; an unchanged file gives none.
  - `TestABrokenSaveKeepsTheGuide`: half a file, and a file with another name, give no `Reload`, and `fileChange` holds the failure; the next good save is applied.
  - `TestARemovedGuideFileKeepsTheGuide`: `fileChange` says that the file is gone, and no `Reload` follows.
  - `TestTheWatchEndsWithTheWork`: after the work closes, a save gives no `Reload`, and the poll's goroutine has ended.
  - A tagged page test in `app/webkit`, `TestAChangedLabelReachesTheStrip`: the real router and opener in a hidden studio window open a test guide written into a temporary clone's `guides/`; after the file's first step label changes and the test clock ticks, the strip shows the new label, `Address()` is unchanged, and a cookie set before is still set.
- [x] 4.3 In `cmd/guide-studio/ui`, add **What is left** to the work screen, the notice of a changed guide file, the column's `guidePanel.changed()`, which asks `studio.work` again, and the home rows' failure counts and "not a recipe". Verify with interface tests in `test/studio-shell.test.js`, at 400 by 600 points, with a stub router:
  - **What is left** lists each failure in words above a 40-step outline, and says when no step runs.
  - `guidePanel.changed()` sends `studio.work` and redraws, and keeps a typed name and a chosen mark part.
  - A home row shows "fails the recipe check: 2 failures" with **Open**, and a file that is not a recipe shows "not a recipe" with no **Open**.

## 5. The check and the site's lock

- [x] 5.1 Add `RecipeLeaks` to `internal/studio`, as design.md says. Verify with Go tests:
  - `TestRecipesPassTheRecipeCheck`: each recipe of `testdata/guide-pages/` gives no finding with a session login of `fixturelogin`.
  - `TestTheRecipeCheckFindsEachKind`: a login in a by-hand sentence, an email address in a label, a GitHub token in a matcher's text, `access_token=` in the opening address, a user ID as a number, and a string that holds JSON with a `password` member are each found at their line, of their kind.
  - `TestOnlyFixedRecipeKeysAreExempt`: a credential-named member of an author-supplied `options` map is a finding, even when its value has no known token form.
  - `TestARecipeFindingHoldsNoValue`: the JSON of each finding holds no part of the value. Assert each absence with `AssertFixtureAbsent`, and record it in `testdata/captureprobes/absent.golden`.
- [x] 5.2 Add the site's lock of design.md: `STUDIO/sites/SITE/open` under `flock`, taken at an open when the store exists and otherwise before the first write. After the work closes, keep the lock until every admitted store write finishes or is cancelled. Add `openElsewhere` in `studio.work`, the refusal of capture, **Start guide**, and **Take in** while another studio holds it, and the retry at each of them. Verify with Go tests:
  - `TestTwoStudiosOnOneSite`: two `Controls` on one store and two clones; the second's `studio.work` names the first's clone; a capture and a start are refused with the text of design.md; no file of the store changes; a mark still works.
  - `TestTheSecondStudioTakesOver`: after the first closes its work, the second's next capture is written.
  - `TestClosingKeepsTheLockThroughAnAdmittedWrite`: close the first window while its admitted capture waits to write. The window closes, and the second studio's capture is refused until the first write finishes or is cancelled.
  - `TestALockEndsWithItsProcess`: a helper process that holds the lock is killed, and the next open takes the lock at once.
  - `TestTheLockListsNoSite`: a site whose directory holds only `open` is not listed by `studio.state`, and the lock file is `0600`.
  - `TestOpeningCreatesNoStore`: exploring a site with no store creates none, and the existing tests that a refused capture or start creates no store pass unchanged.

## 6. The work area and the hand-off

- [x] 6.1 Add the work area and **Write out**: `.studio/.gitignore`, the path with no link, staging, modes, and `studio.handoff.write` with its `differs` answer and `replace`. Add `/.studio/` to the project's `.gitignore`. Verify with Go tests in a temporary clone after `git init`:
  - `TestWriteOutWritesTheRecipe`: a draft and a written guide each go out to their path byte for byte; the guide's `base.json` holds its version and the digest of those bytes, and a draft writes no `base.json`.
  - `TestTheWorkAreaIsIgnored`: after **Write out**, with and without the project's rule in the clone's `.gitignore`, `git status --porcelain` lists nothing of `.studio/`, and `--ignored` lists `.studio/`; a `.studio/.gitignore` that holds another rule is replaced with `*`.
  - `TestALinkInTheWorkAreaIsRefused`: a link at `.studio`, at `handoff`, at `SITE`, and at `NAME`, each pointing into the clone's `guides/`, refuses with the text of design.md and changes no file of the clone.
  - `TestWriteOutChecksTheRecipe`: a draft that holds a value that the session learned after it was saved is not written, and the finding names its line.
  - `TestWriteOutChecksTheExactFile`: replace the open guide's file with half a recipe, a recipe of another name, or a recipe of another origin. **Write out** refuses those bytes, even with `replace`, and leaves the work area unchanged.
  - `TestWriteOutKeepsAChangedFile`: a file that differs is not replaced without `replace`, and is replaced with it.
  - `TestWriteOutChangesNoStore`: the store is byte for byte as before, also in a studio that does not hold the site's lock.
- [x] 6.2 Add **Take in**, `studio.handoff.take`, and the base, as design.md says. Verify with Go tests:
  - `TestARoundTripChangesNothing`: write out and take in answer `unchanged`.
  - `TestTakeInMakesTheFileTheDraft`: a file with one more step becomes the draft byte for byte; `Reload` gets the runnable recipe; the answer's outline shows the step.
  - `TestTakeInRefusesAndKeepsTheDraft`: a login in a sentence, an email address, half a file, a file of another name or origin, a file over 1 MiB, a missing file, and a file through a link each leave the draft byte for byte and answer the failure, the findings, or the text of design.md.
  - `TestTakingInAGuideStartsItsDraft`: with a written guide at version 7 open, a file with one more step makes the draft, under the guide's name, with the base that **Write out** wrote; `guides/` is unchanged; a second take-in with the guide open is refused.
  - `TestTheBaseIsWhatWentOut`: after the guide goes out at version 7 and the checkout's file changes to version 8, take-in records version 7, and `base` in `studio.work` names version 8 for this checkout.
  - `TestTheRecipeCheckRefusesEachKind`: a recipe with a GitHub token in a label, an email address in a by-hand sentence, `access_token=` in the opening address, and the session's login in a matcher's text, each alone, is refused whole by **Write out** and by **Take in**. Nothing is written to the work area or the store.
  - `TestAGuideTakeInNeedsItsBase`: a missing, malformed, or linked `base.json` refuses with the text of design.md.
  - `TestAGuideDraftNameIsUnique`: a draft of that name on another site refuses the take-in with "A guide or a draft already has this name."
  - `TestADraftOutlivesItsCheckout`: a draft taken in from one clone opens from a second clone after the first is deleted, with its steps and its base.
  - `TestTakeInNeedsTheSiteLock`: in a studio that does not hold the site's lock, take-in is refused and nothing in the store changes.
- [x] 6.3 Show the base: compare a draft's `base.json` with this checkout's `guides/NAME.json` at open and after each change that the poll sees, and add `base` to `studio.work`. Verify with Go tests: `TestTheBaseIsTheCheckoutsFile` (no notice); `TestTheBaseNamesAnotherVersion` (version 7 against 6, and against a file that is not a recipe); `TestTheBaseNamesAMissingFile`; and that the poll never changes the draft.
- [x] 6.4 Add **Write captures out** and `studio.captures.write`, as design.md says. Verify with Go tests:
  - `TestCapturesGoOutChecked`: each capture that passes has its copy and its entry in `captures.json`, in order.
  - `TestACaptureMarkedSinceStaysIn`: a capture that holds a value marked after it was taken is not written, is named with its kind and line, and its earlier copy is gone.
  - `TestNothingReadsTheCopies`: after the copies are replaced with other text, `studio.work`, a capture, **Write out**, and **Take in** answer as before.
  - `TestCapturesOutChangeNoStore`: the store is byte for byte as before.

## 7. The left column

- [x] 7.1 In `cmd/guide-studio/ui`, add the notices of another studio and of the base, **Recipe file** with **Write out**, **Take in**, and the state for a file that differs, and **Write captures out** under **Flow**. Change the home screen's text about the checkout to say that the studio writes only into the work area `.studio/`, which Git ignores. Verify with interface tests in `test/studio-shell.test.js`, at 400 by 600 points, with a stub router:
  - Each result and refusal of the three actions shows in the message area without scrolling above a 40-step outline, with each finding's kind and line.
  - A `differs` answer shows **Take in**, **Replace the file**, and **Cancel**; **Replace the file** sends `studio.handoff.write` with `replace`.
  - The notice of another studio names its checkout, and the base notice names both versions.
  - **Write captures out** shows how many went out and each refused capture.
  - The home screen shows the new text about the checkout.
  - No request goes to another origin.
- [x] 7.2 Wire the actions in `cmd/guide-studio`. Verify with a tagged page test in `app/webkit` that runs the real router and opener in a hidden studio window, starts a draft on `guide.test`, sends `studio.handoff.write`, adds a step to the file, sends `studio.handoff.take`, and finds the strip showing that step on its page; and with `GUIDE_STUDIO_SELF_CHECK=1 GUIDE_STUDIO_STATE=$(mktemp -d) go run -tags studio ./cmd/guide-studio`, which exits 0.

## 8. Documentation, model, and demo

- [x] 8.1 Update the documentation, then verify with `node tools/check-doc-links.mjs`:
  - **`docs/reference.md`, section `cmd/guide-studio`.** The work area and its files, **Write out**, **Take in**, **Write captures out**, a recipe that fails the check, the live apply of the open guide's file, another studio on the site, the base, `STUDIO/drafts/SITE/NAME/base.json`, `STUDIO/sites/SITE/open`, and each new refusal's text. Replace "The studio writes nothing here."
  - **`docs/design.md`, the guide studio section.** Add that the checkout gets only checked copies in a Git-ignored work area, written and taken in on the author's action, and that a recipe file is checked string by string, each with its lost alternatives.
  - **`design/guide-studio/requirements.md`.** Under stage 7, say that the change `add-studio-drafts-that-last` holds the wording as built. Move what this stage cannot do yet, each to the stage that holds the behavior: the verified state in "A draft outlives its checkout", and the unverifying of the steps that a taken-in file changes, to stage 12; the panel's words for a construct that it does not edit to stage 8; a change that the author makes in the studio applying to the running guide at once to stages 9 to 11; **Write guide**'s wait for the author's choice where the base differs to stage 14; the scenario "A draft built from scratch" to stage 10. Each moved part keeps its wording at its new stage, so that every standing requirement still sits under exactly one stage. Under stage 9, note that a written guide's draft already starts when its file is taken in.
  - **`design/guide-studio/roadmap.md`.** Name stage 7's change in the list of change names.
  - **`design/guide-studio/design-notes.md`.** Where this design settled a mechanism otherwise: the captures' directory replaced whole on each write, a draft without `base.json` started from nothing, the site's lock by `flock`, and the recipe file's check.
- [x] 8.2 In `docs/architecture/broker.c4`, add the relationship of design.md. Verify with `npx --yes likec4@1.61.1 validate docs/architecture --max-warnings 0` and `npx --yes likec4@1.61.1 format docs/architecture --check`.
- [x] 8.3 Run the owner's demo of design.md after the second pull request's checks pass. Before and after it, an agent runs `git status --porcelain` in the clone and confirms that it prints nothing. Report what the owner judges before the next stage starts.
  - Demo run 2026-12-21. **Take in**, **Write out**, and **Write captures out** worked. `git status --porcelain` was clean before and after.
  - Findings 1–6 fixed in PR #42: Take in confirms the action with counts; the result does not cover content; Outline moves above Recipe file and marks failing steps; Flow groups replacement counts; the shared strip says “Open the token page”; the window title shows the host once.
