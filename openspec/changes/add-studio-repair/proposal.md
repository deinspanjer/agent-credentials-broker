# Proposal

## Why

An author who plays a guide learns which part stopped matching, but cannot fix it from the page. Stage 8 names the field that the guide did not find, the count, and what the guide looked for, and then sends the author to the recipe file: change the locator by hand, then press **Take in**. To write that locator, the author reads the page's markup in another tool and chooses between a label, a `name`, an id, and a link target, with nothing to tell which one lasts. A provider's page often makes the obvious choice wrong. A radio's `name` is shared by its whole group. A menu button's text is the value it shows. A link to the author's profile holds the author's login, and an edit form's action holds one token's number.

Stage 9 of the [Guide studio roadmap](../../../design/guide-studio/roadmap.md#stage-9-repair-by-pointing) adds repair by pointing. Where the panel reports that a part does not match, the author presses **Point at it** and clicks the element on the page. The studio chooses the locator by the order of D17: what the page submits first, text last. It uses the first locator that finds exactly one element on the live page. It never uses one that holds a value of the session, and it turns an account's or a token's number into a prefix. The studio writes the locator into the draft and applies it to the running guide at once. Where the play expects a step that this page does not show, the author can say that this page should show it and point at the step's marker.

## What Changes

- **Point at it.** A row of the page report whose part the guide requires to find exactly one element, and which finds none or several, offers **Point at it**. So does a row whose locator stage 8 notes as naming one account or token, or as holding a value of the session, and a next action that finds nothing while its step counts the same button. The panel enters pick mode, as marking a value does. The page outlines what the pick would take, and the click reaches only the studio. **Esc** or **Cancel** ends pick mode with nothing changed.
- **This page should show it.** While a play expects a step that the page on the routes does not show, **If this page should show it** offers **Point at its marker**, also while the page still shows the finished step before it. So does each step that the play passed over on this page, which is how a broken marker shows on a one-page form. The play then expects the repaired step.
- **The locator by D17.** In the page, the pick builds the candidates for the picked element in D17's order for the part's job. A single-value field is located by its `name` within its form. A choice of a group is located by its `name` and value, or by the group's container. A control that shows its own value, such as a menu button named for its chosen item, is located by the element around it that has a stable id or test id. A button or a link is located by its link target, its form's action, or a test id. A marker is located by its form's action, a test id, or a field `name`, and text comes last for each job. The page counts each candidate with the guide's matcher and scrubs it with the session's values before it leaves the page. Go drops every candidate that holds a value of the session, an email address, a token form, or an account's or a token's number, or that another step or interruption already uses as its marker. It takes the first one left that finds exactly one element.
- **A repair changes one locator and nothing else.** The repair replaces the locator in each place of the step that used it, such as a fill's control and its reading's control, and keeps every other byte of the draft's file. The part keeps its kind, its value, its options, and its place in the Done condition. The draft is checked with the session's values before it is saved, as **Take in** checks a file. Then the running guide reloads the recipe without reloading the page, and the play reopens only the repaired step.
- **A written guide's repair starts its draft.** A repair of a written guide that has no draft starts the guide's draft from its file, records that file as the draft's base, and leaves `guides/` as it was. A written guide that has a draft refuses repair, as it refuses **Take in**.
- **The work area's copy follows the repair.** If the work area holds the recipe file that matches the draft before the repair, the studio writes the repaired recipe there too. If another program changed that file, also in that moment, the studio leaves it, and the panel says that the file differs from the draft.
- **The panel says what it chose.** The result names the part, the locator in D17's words, and the element in the page's words. It also says why each earlier candidate was not used: it finds several elements, it holds a value of the session, or it names one account or token. A pick that finds no usable locator, or an element that cannot serve the part, changes nothing and says why.

Not in this change: a new part or a new step from the page (stages 10 and 11); pointing at an interruption's marker, a count, or a list (stages 10 and 13; the file edits them); moving a part that still matches by its label or its text to D17's order (stage 11, as the owner decided); routes (stage 10); verification (stage 12); the opening address (stage 9a); the status file for another program (stage 17).

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `guide-studio`: repair by pointing, pick mode for a locator with D17's order on the live page, edits that apply live, the repair of a written guide in its draft, and the work area's copy kept in step. Rows that do not match offer **Point at it**, and the marker's disclosure offers **Point at its marker**. "The author opens a draft or a guide", "A failure says what is missing", "Marker diagnostics are under a disclosure", "The panel describes a locator by what it names", "The panel shows and verifies what it does not edit", "A new guide's name follows the rule and is not in use", "The work area stays out of the repository", and "The scaffold submits nothing on the provider" change accordingly.
- The page report and play describe pages off the routes as part of the walk. Marker details stay closed until the author asks, or until there is ambiguity on a page the guide checks for steps.

## Rules this change touches

- **No secret at rest** (`AGENTS.md`). Kept. The pick's candidates are scrubbed in the page with the session's values before they leave WebKit, and Go drops any candidate with a finding. The repaired draft passes the recipe file's check with the session's values before it is saved, and so does the work area's copy before it is written. Nothing new is stored but the draft and that copy.
- **Fixed error text** (`AGENTS.md`). Kept. Each refusal and each reason for skipping a candidate is a fixed text. The chosen locator, the page's words, and the reasons reach the panel as data, never inside an error, after the check that hides a value of the session.
- **The signed app links no studio code** ([ADR 4](../../../docs/architecture/0004-compile-development-isolation-in-with-a-build-tag-not-a-runtime-switch.md)). Kept. The pick call lives in `internal/studio/page/capture.js`, which only the studio's page calls carry, and the chooser and the repair are in tagged files of `internal/studio`. `internal/guide` does not change.
- **Tools act on the page through the open guide** ([ADR 7](../../../docs/architecture/0007-host-the-guide-studio-and-a-fresh-guide-for-each-open-in-one-window.md)). Kept. **Point at it** is in the left column, and the pick runs in the guide's content world, as marking does.
- **Scrub before data leaves WebKit, check in Go** ([ADR 8](../../../docs/architecture/0008-scrub-captured-pages-before-they-leave-webkit.md)). Kept and applied to locators. Stage 8 applies it to names, and this change applies it to the attribute values that a candidate locator holds.
- **Drafts use the recipe format** ([ADR 9](../../../docs/architecture/0009-use-the-guide-recipe-format-for-studio-drafts.md)). Kept. A repair edits the draft's recipe file in place, so a draft that fails the check keeps its failures and every construct that only the file holds.
- **The checkout gets checked copies on the author's action** (docs/design.md; stage 7, "The work area stays out of the repository"). Widened, as the owner accepted on 2026-12-22. A repair is the author's action, but the author does not ask for the write into the checkout. The studio updates only the recipe file that the author wrote out, only while it still holds the draft before the repair, and after the same check. A stale copy would undo the repair on the next **Take in**. [ADR 6](../../../docs/architecture/0006-keep-guide-drafts-in-a-per-user-store-outside-checkouts.md) holds: the store keeps the draft.
- **The studio submits nothing on the provider.** Kept. A click in pick mode reaches only the studio, as marking's click does. A repair reloads the recipe in the running guide and does not load the page.

## Depends on

- `add-studio-play` (stage 8), whose tasks are done. Task 1.1 archives it.

## Impact

- **Program:** `internal/studio/page/capture.js` gains the `point` call: pick mode that outlines and returns the picked element's kind, its page words, and its candidate locators, each counted and scrubbed. `internal/studio` gains, in tagged files, the chooser that gates and picks a candidate, the repair that replaces a locator in the draft's file, the start of a written guide's draft by a repair, the work area's copy kept in step, `studio.point.start`, `studio.point.result`, and `studio.point.cancel`, and `point` on page rows and the play's marker. Marking and pointing share one pick at a time. `cmd/guide-studio/ui` gains **Point at it**, **Point at its marker**, the pick-mode line, and the repair's result. `internal/guide` and `app/webkit`'s untagged files do not change.
- **Configuration app:** none. Its executable holds none of the new names.
- **Files:** the draft's `recipe.json` in the store; a written guide's new draft and its `base.json`, as **Take in** writes them; the work area's `recipe.json` when it still holds the draft before the repair.
- **Credentials:** none of the broker's. The pick reads no field's value and no token.
- **Who can trigger it:** a developer who runs the studio from a clone. The provider's page cannot start a pick, and it sees only the outline, which holds no value.
- **Documentation:** `docs/reference.md` (`cmd/guide-studio`), `docs/design.md` (the guide studio section), `design/guide-studio/requirements.md`, `design/guide-studio/roadmap.md`, `design/guide-studio/design-notes.md`, `testdata/guide-pages/README.md`, and the LikeC4 model's page tools.
- **Review:** two pull requests, as design.md describes.
