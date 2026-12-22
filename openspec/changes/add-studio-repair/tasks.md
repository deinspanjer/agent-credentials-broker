# Tasks

Run `bun install --frozen-lockfile` once before the first test, and `bunx playwright-core install webkit` once for the interface tests. Each task ends with these checks passing: `go build ./...`, `go vet ./...`, and `go test -race ./...`, each without and with `-tags studio`, and `bun run test`. No test loads a provider's page. Page tests serve `testdata/guide-pages/` at `guide.test` in hidden windows. Go tests of `internal/studio` use a temporary store, a temporary clone, and `fakeWindow` of `work_test.go`, which gains scripted `point` replies and records `Run`, `Reload`, and `PanelChanged`. Every test sets `GUIDE_STUDIO_STATE` to a temporary directory.

Names, texts, and shapes are those of design.md. Groups 1 to 3 are the first pull request; groups 4 and 5 are the second. Start each pull request from a `main` that holds every merged wording change of the studio's existing screens, and write the new texts in that wording.

## 1. Before the change

- [ ] 1.1 Archive `add-studio-play`, whose tasks are all checked. First judge its candidate ADR by what was built and by the bar under "Decision records" in `AGENTS.md`, as design.md's "Stage 8 is archived first" describes. If it clears the bar, write it with `VISUAL=true adr new "Judge a page with the guide's own host and matcher"`, link it from the bullet "The guide's host judges the page" in `docs/design.md` in the same commit, and name any declined candidate with its reason in the pull request. Run `openspec archive add-studio-play --yes`. The synced "The scaffold submits nothing on the provider" exceeds strict validation's 500 characters; compact its description in `openspec/specs/guide-studio/spec.md`, wording only, keep the archived delta verbatim, and say so in the commit message. Commit; delete the archived directory in a following commit. Verify with `openspec validate --specs --strict`, `openspec validate add-studio-repair --strict`, and `node tools/check-doc-links.mjs`.

## 2. The page proposes locators

- [ ] 2.1 Give the form of `testdata/guide-pages/sites/guide.test/tokens/new.html` the action `/settings/tokens`, keeping `onsubmit="return false"`. Add `cases/point.html` with:
  - a form with the action `/settings/tokens` holding a text field named `description` and a `type="submit"` button;
  - an edit form whose action is `/settings/tokens/7654321`, with a field named `note`;
  - a link to `/example-user` with the text `example-user` and the id `profile`;
  - two identical unnamed buttons outside any form;
  - a popup menu button whose id `assets/point.js` generates with digits on each load, inside an element with the test id `expiry`;
  - a heading inside no form;
  - a link and a submit button whose clicks `assets/point.js` records in `window.clicks` and `window.submits`.

  Describe both pages in `testdata/guide-pages/README.md`. Verify that every existing test passes with its assertions unchanged.
- [ ] 2.2 Turn `pageTools.mark` into a pending pick with a purpose, mark or point, and cancel either one when the other starts. Add the `point` call to `guideStudioPage` in `internal/studio/page/capture.js`, for every job but `marker`. It outlines the element that a click would take, ends on **Esc**, on a change of address, and on a new revision, and answers with the element and its candidates, scrubbed and counted as design.md says. Verify with tagged page tests in `app/webkit`:
  - `TestPointCandidatesFollowD17`: a table of picks, each comparing the candidates' shapes, matchers, counts, and `target` with the expected list:
    - on `tokens/new`, the token name field (`text`), the All repositories radio (`check` and `choose`), and the expiry `select` (`choose`);
    - on `cases/menus`, the expiry menu button (`choose`, and `date` with its Custom option), which gives `#token-expiration` first;
    - on `cases/point`, the submit button (`next`), the profile link (`next`), which gives `#profile` as the first candidate with a matcher, the edit form's field (`text`), the generated-id menu (`choose`), which gives the `expiry` test id and no id candidate, and one of the identical buttons (`next`), whose candidates all fail `target` or count.
  - `TestPointKeepsValuesInThePage`: with `example-user` marked as a login, the profile link's `link` candidate arrives held as `value`, and a link whose text holds the login gives no `text` candidate but a held one. The edit form's action gives the prefix `/settings/tokens/`. On `cases/tokens`, the edit form's action, which holds a token's number and then the login, gives the prefix `/settings/personal-access-tokens/`, which finds both of its forms. After the token name field holds a typed name, no reply holds it. A `token` pick on `tokens/created` has no `text` candidate and no element name.
  - `TestAPointKeepsTheClickFromThePage`: pointing at the link and at the submit button of `cases/point` leaves `window.clicks` and `window.submits` empty and the address unchanged. **Esc** answers cancelled, and the next click reaches the page.
  - `TestAMarkCancelsAPoint`: a mark started during a point ends the point, and the reverse.
  - `TestThePageFindsNothingOfTheStudio` passes with a point pending.
- [ ] 2.3 Add the `submit` shape to `locatorWords`. Verify with a case of `TestLocatorWords`: `[type="submit"]` within `form[action="/settings/tokens"]` reads "the submit button inside the form that posts to /settings/tokens".
- [ ] 2.4 Add the chooser of design.md in a tagged file of `internal/studio`: the jobs of a row, the element kinds that each job accepts, the gates in order, the reasons, and the held shapes' words. Verify with Go table tests on scripted replies:
  - `TestTheChooserTakesTheFirstThatPasses`: a candidate that passes after held, noted, leaking, ambiguous, and wrong-target ones is chosen, and each earlier one reports its first failed gate's text.
  - `TestTheChooserRefusesWhatNoGatePasses`: the refusal text with every reason.
  - `TestAJobRefusesAnElement`: each row of the job table refuses the kinds it does not accept with its fixed text.
  - `TestTheChooserNeverWritesASessionValue`: a candidate whose matcher holds a marked login, an email address, or a token form, sent unheld by a faulty page, is skipped.

## 3. The author repairs a part

- [ ] 3.1 Add the in-place replacement of design.md's step 4 in a tagged file of `internal/studio`. Verify with Go tests:
  - `TestARepairChangesOnlyTheMatcher`: for each recipe of `testdata/guide-pages/` and each place kind (`recognize`, a fill's control, a reading's control, `next.control`, `token`), the patched file differs from the original only within that value's bytes, and parses to the expected recipe.
  - `TestARepairKeepsADraftsFailures`: a draft without a step's by-hand sentence and with a next action's condition keeps both, and its failures are the same.
  - `TestARepairKeepsTheFilesLayout`: a file with keys in another order and two-space or tab indentation keeps both outside the replaced value.
- [ ] 3.2 Add `studio.point.start`, `studio.point.result`, and `studio.point.cancel`, and the repair of design.md's steps 1 to 7 for a draft and a written guide. Verify with Go tests that use `fakeWindow`:
  - `TestARepairAppliesLive`: one `Reload` with the repaired recipe, no navigation, and the draft's file in the store holds the new matcher.
  - `TestARepairReplacesEachPlaceOfTheRow`: a fill and its reading that share a locator are both repaired; a reading of another step with the same locator is not.
  - `TestARepairReopensOnlyItsStep`: with the first two steps passed, a repair of the first reopens only it.
  - `TestARepairOfAWrittenGuideStartsItsDraft`: the draft and its `base.json` with the guide's version and digest; `guides/` byte for byte as it was; the view is a draft's.
  - `TestARepairOfAGuideWithADraftIsRefused`, `TestARepairAfterTheRecipeChangedIsRefused` (a take-in between start and result), and `TestARepairThatLeaksIsRefused` (the session learns a value that the new matcher holds before the result).
  - `TestARepairRespectsTheSiteLock`: a second studio that holds the site refuses the repair as it refuses **Take in**.
- [ ] 3.3 Keep the work area's copy in step as design.md describes. Verify with Go tests: `TestARepairUpdatesAnUntouchedCopy` (after **Write out**, a repair, then **Take in** answers unchanged, and the draft keeps the repair); `TestARepairLeavesAChangedCopy` (the copy stays byte for byte, and `handoffDiffers` is set); `TestARepairWritesNoNewCopy` (with no copy, the clone is unchanged, and `git status --porcelain --ignored` shows what it showed before).
- [ ] 3.4 Add `point` to rows as design.md's "Where pointing is offered" says, for every job but `marker`, and send `outline: []` while a pick is pending. Verify with Go tests: `TestWhichRowsOfferPointing` (rows that do not match, rows with a note, and none of a passing row, a `count` reading, a list `match`, or a scrub rule's control); `TestAPendingPickHidesThePlaysOutlines`.
- [ ] 3.5 Add **Point at it**, the pick-mode line with **Cancel**, the repair's result, and the work area's notice to `cmd/guide-studio/ui`, and describe them in `docs/reference.md`. Verify with interface tests in `test/studio-shell.test.js` at 400 by 600 points, each writing a screenshot when `STUDIO_SCREENSHOTS` names a directory:
  - **Point at it** sends `studio.point.start` with the row's token, then the pick-mode line shows. **Cancel** sends `studio.point.cancel`, and the line goes.
  - A repair's result, a refusal for the element's kind, and a refusal with skipped candidates each show their words at the top of the column. The repaired row shows as found.
  - The advice line of a pointable row names **Point at it**; a `count` row keeps the file's advice.
  - `guidePanel.changed()` during pick mode keeps the line, the scroll position, and typed text.

  Render the states, check each image against `docs/ui-review.md`, fix each finding, and attach the final images to the first pull request.
- [ ] 3.6 Verify end to end with a tagged page test in `app/webkit`, `TestPointingRepairsAFieldThatNoLongerMatches`. In a hidden studio window, the real router and opener open a draft taken in from a copy of `form.json` whose token name fill and reading use the label “Token title”. The row says that the field was not found. `studio.point.start` and a click on the field give a repair by `named: token_name` within `form[action="/settings/tokens"]`. The next `studio.work` lists the row as found once, **Fill this step** fills the field, and the page received no click from the pick.

## 4. The author repairs a marker

- [ ] 4.1 Add the `marker` job to the `point` call and the gate against another step's or interruption's marker. Verify with tagged page tests: `TestPointCandidatesForAMarker` (on `tokens/new`, a field gives the form by its action first; on `cases/point`, the edit form gives the prefix, and the heading inside no form gives `text` by role and name only); a Go case of `TestTheChooserTakesTheFirstThatPasses` in which the form's candidate is another step's marker and is skipped with its text.
- [ ] 4.2 Add `point` to a marker row and to the play's `marker` view on a page of the routes, and none off the routes. Verify with Go tests: `TestTheExpectedMarkerOffersPointing` (between steps on the routes, with a count of 0 and of 2) and `TestNoMarkerPointingOffTheRoutes`.
- [ ] 4.3 Add **Point at its marker** to **If this page should show it**, and describe it in `docs/reference.md`. Verify with interface tests at 400 by 600 points, with screenshots: the button sends `studio.point.start` with the marker's token; the disclosure off the routes shows the routes advice and no button; after the repair's result, the play line says that the page shows the expected step. Render, review against `docs/ui-review.md`, fix, and attach to the second pull request.
- [ ] 4.4 Verify end to end with `TestPointingAMarkerShowsTheStep` in `app/webkit`. A play of a copy of `form.json` whose name step's heading is “Name and expiration” expects that step on `tokens/new`, and the page does not show it. Pointing at a field of the form gives the marker `form[action="/settings/tokens"]`, the play lists the step's parts, and the second step keeps its marks.

## 5. Documentation, review, and demo

- [ ] 5.1 Update the documentation, then verify with `node tools/check-doc-links.mjs`, `npx --yes likec4@1.61.1 validate docs/architecture --max-warnings 0`, and `npx --yes likec4@1.61.1 format docs/architecture --check`:
  - **`docs/design.md`, the guide studio section.** Add that a repair changes one locator in the draft's file, in place, chosen in the page by D17 and gated in Go, with the alternatives that lost: re-encoding the recipe, and labels proven on saved pages.
  - **`design/guide-studio/requirements.md`.** Under stage 9, say that the change `add-studio-repair` holds the wording as built. The scenario "The other steps", which names verification, becomes the play's pass here; stage 12's "A change unverifies only the steps it touches" already carries the verified part. Every standing requirement still sits under exactly one stage.
  - **`design/guide-studio/roadmap.md`.** Name stage 9's change in "How a stage is built". In stage 9's entry, say what the demo shows live and what the tests show on hand-made pages, as design.md's demo does.
  - **`design/guide-studio/design-notes.md`.** In "A repair changes where a part is, and nothing else", settle what this design changed: the row as the unit of a repair, the page's candidates and Go's gates, the in-place edit, and the work area's copy.
  - **`docs/architecture/broker.c4`.** The page tools' description and the column's relationship, as design.md's "Architecture model" gives them.
- [ ] 5.2 Before the owner's demo, render every state of tasks 3.5 and 4.3 again from the merged code. Add `TestStudioRepairVisualWalk` in `app/webkit`, skipped unless `STUDIO_WINDOW_SCREENSHOTS` names a directory. It renders the panel and the guide above the page side by side for each state of design.md's visual review, on the fixture whose title, service, and site differ. Check each image against `docs/ui-review.md`, including its paragraph on plays. Record findings about older text apart. Fix each finding, render the affected states again, and attach the final images to the second pull request.
- [ ] 5.3 Run the owner's demo of design.md after the second pull request's checks pass. Before and after it, an agent runs `git status --porcelain` in the clone and confirms that it prints nothing. Report what the owner judges before the next stage starts.
