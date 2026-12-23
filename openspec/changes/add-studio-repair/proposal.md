# Proposal

## Why

An author who plays a guide learns which part stopped matching, but cannot fix it from the page. Stage 8 names the field that the guide did not find, the count, and what the guide looked for, and then sends the author to the recipe file: change the locator by hand, then press **Take in**. To write that locator, the author reads the page's markup in another tool and chooses between a label, a `name`, an id, and a link target, with nothing to tell which one lasts. A provider's page often makes the obvious choice wrong. A radio's `name` is shared by its whole group. A menu button's text is the value it shows. A link to the author's profile holds the author's login, and an edit form's action holds one token's number.

Stage 9 of the [Guide studio roadmap](../../../design/guide-studio/roadmap.md#stage-9-repair-by-pointing) lets an author repair a part by selecting it on the page. The studio chooses a locator by D17: what the page submits first, text last. It uses the first safe candidate that finds exactly the intended element, writes it into the draft, and applies it at once. The author can also repair the marker of an expected step.

Two parts of that flow need to work together. An author should be able to select the control they see without knowing which wrapper holds its identifier. The panel should keep the next action beside the affected step or part, with selectors available when the author needs them.

## What Changes

- **Select on page.** A missing, ambiguous, or account-specific part offers selection when it can be repaired. A control, its label, and its nearby wrappers select the same control. The page marks usable controls, and an unusable click keeps selection active with advice. **Esc** from either pane or **Cancel** ends selection without a change.
- **Repair a step.** On a page of the routes that should show an expected or passed-over step, **Select on page** also repairs its marker. The play then expects the repaired step. Pages off the routes are part of the walk, with route advice available on request.
- **The locator by D17.** In the page, the pick builds the candidates for the picked element in D17's order for the part's job. A single-value field is located by its `name` within its form. A choice of a group is located by its `name` and value, or by the group's container. A control that shows its own value, such as a menu button named for its chosen item, is located by the element around it that has a stable id or test id. A button or a link is located by its link target, its form's action, or a test id. A marker is located by its form's action, a test id, or a field `name`, and text comes last for each job. The page counts each candidate with the guide's matcher and scrubs it with the session's values before it leaves the page. Go drops every candidate that holds a value of the session, an email address, a token form, or an account's or a token's number, or that another step or interruption already uses as its marker. It takes the first one left that finds exactly one element.
- **A repair changes one locator and nothing else.** The repair replaces the locator in each place of the step that used it, such as a fill's control and its reading's control, and keeps every other byte of the draft's file. The part keeps its kind, its value, its options, and its place in the Done condition. The draft is checked with the session's values before it is saved, as **Take in** checks a file. Then the running guide reloads the recipe without reloading the page, and the play reopens only the repaired step.
- **A written guide's repair starts its draft.** A repair of a written guide that has no draft starts the guide's draft from its file, records that file as the draft's base, and leaves `guides/` as it was. A written guide that has a draft refuses repair, as it refuses **Take in**.
- **The work area's copy follows the repair.** If the work area holds the recipe file that matches the draft before the repair, the studio writes the repaired recipe there too. If another program changed that file, also in that moment, the studio leaves it, and the panel says that the file differs from the draft.
- **A panel for the step at hand.** **This page**, **Recipe**, and **Captures** put each action and its result together. **This page** shows the step to act on, one row per part, and one **Technical details** area for selectors, skipped candidates, and recipe-only checks. A repaired part keeps **Select again** while the draft is open. Fill failures come from the guide's structured stop reason.

Not in this change: new parts and steps (stages 10 and 11), selecting an interruption's marker or a count or list locator, deriving routes (stage 10), verification (stage 12), the address bar or opening a step's page (stage 9a), changing the fill engine or strip (`add-token-guide`), and the status file (stage 17).

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `guide-studio`: repair by selecting a part or marker, preview usable controls before selection, apply an edit live, repair a written guide in a draft, keep its written-out copy in step, and report the current step in a focused view.
- The page report and play describe pages off the routes as part of the walk. Marker details stay closed until the author asks, or until there is ambiguity on a page the guide checks for steps.

## Rules this change touches

- **No secret at rest** (`AGENTS.md`). Kept. The pick's candidates are scrubbed in the page with the session's values before they leave WebKit, and Go drops any candidate with a finding. The repaired draft passes the recipe file's check with the session's values before it is saved, and so does the work area's copy before it is written. Nothing new is stored but the draft and that copy.
- **Fixed error text** (`AGENTS.md`). Kept. Each refusal and each reason for skipping a candidate is a fixed text. The chosen locator, the page's words, and the reasons reach the panel as data, never inside an error, after the check that hides a value of the session.
- **The signed app links no studio code** ([ADR 4](../../../docs/architecture/0004-compile-development-isolation-in-with-a-build-tag-not-a-runtime-switch.md)). Kept. The pick call lives in `internal/studio/page/capture.js`, which only the studio's page calls carry, and the chooser and the repair are in tagged files of `internal/studio`. `internal/guide` does not change.
- **Tools act on the page through the open guide** ([ADR 7](../../../docs/architecture/0007-host-the-guide-studio-and-a-fresh-guide-for-each-open-in-one-window.md)). Kept. Selection and marking run in the guide's content world. The page sees only fixed words and recipe labels safe for display, never personal values.
- **Scrub before data leaves WebKit, check in Go** ([ADR 8](../../../docs/architecture/0008-scrub-captured-pages-before-they-leave-webkit.md)). Kept and applied to locators. Stage 8 applies it to names, and this change applies it to the attribute values that a candidate locator holds.
- **Drafts use the recipe format** ([ADR 9](../../../docs/architecture/0009-use-the-guide-recipe-format-for-studio-drafts.md)). Kept. A repair edits the draft's recipe file in place, so a draft that fails the check keeps its failures and every construct that only the file holds.
- **The checkout gets checked copies on the author's action** (docs/design.md; stage 7, "The work area stays out of the repository"). Widened, as the owner accepted on 2026-12-22. A repair is the author's action, but the author does not ask for the write into the checkout. The studio updates only the recipe file that the author wrote out, only while it still holds the draft before the repair, and after the same check. A stale copy would undo the repair on the next **Take in**. [ADR 6](../../../docs/architecture/0006-keep-guide-drafts-in-a-per-user-store-outside-checkouts.md) holds: the store keeps the draft.
- **The studio submits nothing on the provider.** Kept. A click in pick mode reaches only the studio, as marking's click does. A repair reloads the recipe in the running guide and does not load the page.

## Depends on

- `add-studio-play` (stage 8), whose tasks are done. Task 1.1 archives it.
- The panel uses the token guide's structured fill-stop state. It takes that change from main before the panel pull request is finalized.

## Impact

- **Program:** the studio's page calls inspect targets and draw the selection; tagged Go code gates locators, applies repairs, and reports results; `cmd/guide-studio/ui` shows the step and its actions. Marking and selection share one interaction at a time. The guide's fill engine and strip are outside this change.
- **Configuration app:** none. Its executable holds none of the new names.
- **Files:** the draft's `recipe.json` in the store; a written guide's new draft and its `base.json`, as **Take in** writes them; the work area's `recipe.json` when it still holds the draft before the repair.
- **Credentials:** none of the broker's. The pick reads no field's value and no token.
- **Who can trigger it:** a developer who runs the studio from a clone. The provider's page cannot start a pick, and it sees only the outline, which holds no value.
- **Documentation:** `docs/reference.md` (`cmd/guide-studio`), `docs/design.md` (the guide studio section), `design/guide-studio/requirements.md`, `design/guide-studio/roadmap.md`, `design/guide-studio/design-notes.md`, `testdata/guide-pages/README.md`, and the LikeC4 model's page tools.
- **Review:** four pull requests, as design.md describes. Archive the change after the panel pull request merges.
