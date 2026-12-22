# Design

## Context

See proposal.md, Why. As stage 8 left the studio:

- **The page report.** `internal/studio`'s page watch reads the guide host's `Seen` after each read and sends one `inspect` call. From the reply it builds `page`, which `studio.work` returns: the first line, and one row per distinct locator of the shown step (`pagePart` in `page_report_studio.go`). A row has its jobs (`roles`: Marker, Fills, Reads, Next, Token), its count, its reading, its verdict (`ok`, `differs`, `none`, `many`), `lookedFor`, and `notes`. Locators are described by D17's shapes in `page_words_studio.go` (`locatorWords`, `cssWords`). `locatorNotes` flags a locator that names one account or token by its number, or that holds a value of the session. A failing row ends with "To fix it, change this locator in the recipe file, then press Take in."
- **The play.** `play_studio.go` keeps the play's progress by step ID on the `workWindow`. `replaceRecipe(work, outline, takenIn)` in `page_watch_studio.go` swaps the running recipe. On a take-in, `recheckEdited` reopens a passed step whose marker, fills, readings, Done conditions, or next action changed. Between steps, the play's `marker` view feeds **If this page should show it**, whose advice sends the author to the recipe file. Off the routes, the advice says to check the routes.
- **Pick mode.** `listen.js` installs capture listeners on the window at document start. They forward every pointer, mouse, touch, click, and key event to `state.pick` while one is set. `capture.js`'s `pick` call outlines the hovered element's `subject`: a label's control, or the closest interactive element. A click blocks the event and resolves with the element's value sources, scrubbed with the session's values. **Esc** and a change of address end it. In Go, `studio.mark.start`, `studio.mark.result`, `studio.mark.cancel`, and `studio.mark.take` drive it through `pageTools.mark`, a `pendingMark` that ends when the document's revision changes.
- **Drafts and take-in.** A draft's `recipe.json` in the store is a recipe file, read with `guide.ParseDraft`, which keeps an incomplete recipe and its failures ([ADR 9](../../../docs/architecture/0009-use-the-guide-recipe-format-for-studio-drafts.md)). `takeRecipeIn` in `handoff.go` checks a file with `checkHandoffRecipe` and the session's personal values. It writes the file under the store's lock (`beginWrite`, `storeForWrite`, `saveHandoff`), swaps the recipe, and calls `Window.Reload`, which runs the new recipe on the loaded page without a navigation. Taking a written guide's file in starts its draft with a `base.json` that holds the version and the digest of the `guides/` file that went out. A written guide that has a draft refuses **Take in** with "This guide has a draft. Open the draft to take a file in." `writeRecipeOut` refuses to replace a work-area file that differs from the recipe unless the author asks.
- **The recipe format.** A `guide.Matcher` holds exactly one of `label`, `role` with `text`, `named`, or `css`, and may be scoped `within` another matcher. `named` and every other kind find only rendered elements, and only inside an open modal dialog when one is open (`internal/guide/script/matcher.js`). The guide's page script fills an option through a `select`, a container with radios, or a container that holds exactly one popup button, and fills a date through a date field or the one date field that its control shows (`internal/guide/script/page.js`, `apply`). So D17's locators, a container among them, need no change of `internal/guide`.
- **The hand-made pages.** `testdata/guide-pages/sites/guide.test/tokens/new` has a form without an action. `cases/menus` has an expiry menu button inside `#token-expiration`, which also holds the Custom date field. `cases/tokens` has forms whose actions hold a token's number and a login. The visual walk of stage 8, `TestStudioPlayVisualWalk` in `app/webkit/play_visual_studio_test.go`, plays a fixture recipe whose title, service, and site differ.

## Goals / Non-Goals

**Goals:**

- Where the panel reports that a part does not match, or that its locator names one account or token or holds a value of the session, the author points at the element, and the part is found again.
- Where the play expects a step that this page does not show, the author says that this page should show it by pointing at the step's marker.
- The studio chooses each locator by D17 and proves on the live page that it finds exactly that element. It never writes a value of the session or a number that names one account or token into a recipe.
- A repair changes only locators. Everything else in the draft's file, constructs that only the file holds included, stays byte for byte as it was.

**Non-Goals:**

- New parts and new steps from the page: stages 10 and 11. A repair re-points what the recipe already has.
- Re-pointing an interruption's marker, a `count` reading, a list `match`, or a scrub rule's control. An interruption is stage 10's question and stage 13's profile. A count or a list finds many elements by design, so one picked element cannot say what it should find. Their rows keep stage 8's advice to edit the file.
- Routes. On a page off the routes, pointing at a marker would not make the guide read the page. Stage 10 derives routes.
- Verification. Stage 12 adds it, and then a repair unverifies only its own step. Here a repair reopens only its own step in the play.
- An undo. The result names the old locator's words, and the author can point again or take the file in.

## Decisions

### Two pull requests under one change

1. **Point at a part.** Task groups 1 to 3: the archive of stage 8, the page's `point` call with D17's candidates for every job but the marker, the chooser in Go, the repair of a draft and of a written guide, the work area's copy, the three actions, and **Point at it** on a row of the shown step.
2. **Point at a marker.** Task groups 4 and 5: the marker's candidates, **Point at it** on a marker row, **Point at its marker** in the play's disclosure, the documentation, the visual review, and the owner's demo.

The first is useful alone: a renamed field, a menu, a radio, a button, and a link can each be repaired by pointing. Markers need their own candidates, and the play's disclosure, so they form the second. The change is archived after the second merges, as the first task of the next stage.

Alternative: the page's candidates and the chooser in the first pull request, and every interface in the second. Lost: the first would add actions that nothing calls, and its review could not judge what the author reads.

### Stage 8 is archived first, and its candidate ADR judged

`add-studio-play` has every task done. Task 1.1 judges its candidate ADR, "The studio judges a page with the guide's own host and matcher; its page call only counts and names", by the bar under "Decision records" in `AGENTS.md`. Then it runs `openspec archive add-studio-play --yes` and commits, and a following commit deletes the archived directory.

The expected judgment, which the task confirms against what was built: it clears the bar. Reversing it means rewriting the page report, the play, and this stage's pick, which counts each candidate with the guide's matcher. A second engine in the studio lost. Stages 10, 12, and 15 build on the same view. No accepted ADR records it; only the bullet "The guide's host judges the page" in docs/design.md does. So the task writes it with `VISUAL=true adr new "Judge a page with the guide's own host and matcher"`. It links the new record from that bullet in the same commit and names any declined candidate in the pull request.

This change's spec delta modifies four requirements that stage 8 adds. So the archive comes before any code of this change.

### Where pointing is offered

A row of the page report gets `point`, an opaque token that names the step's ID and the row's locator, when all of these hold:

- the row's step is the shown step;
- the row is a part that a pick can repair: a fill's control, a reading of a single value (`set`, `date`, `selection`, or a text `match`), the next action, the token field, or, from the second pull request, the marker;
- and the guide requires the row to find exactly one element and its verdict is `none` or `many`, or its locator has a note of stage 8 (it names one account or token, or it holds a value of the session).

A `count` reading, a list `match`, and a scrub rule's control get no `point`, and keep stage 8's advice to edit the file. From the second pull request, the play's `marker` view gets `point` on a page of the guide's routes, for the expected step's marker. Off the routes it gets none, and its advice stays "Check the guide's routes in the recipe file, then press Take in."

A row's jobs decide what the pick looks for. The strictest job of the row decides, in this order:

| Job | When | The element must be |
| --- | --- | --- |
| `marker` | the row is the step's marker, or the expected step's marker | any rendered element |
| `token` | the row is the token field | any rendered element; no words, no text locator |
| `text` | a fill sets text, or a text `match` reads the row | a text field: an `input` that takes text, or a `textarea` |
| `date` | a fill sets a date | a date field, or, for a fill with an option, the element that shows the option's menu |
| `check` | a fill checks a box | a checkbox or a radio, as an input or by its role |
| `choose` | a fill chooses an option, or a `selection` reads the row | a `select`, a radio of a group, a popup button, or an element that holds radios or exactly one popup button |
| `next` | the row is the next action | a button or a link |
| `read` | a `set` or `date` reading that no fill names | any rendered element |

A pick whose element cannot serve the job changes nothing, and the result says so in one of these fixed texts:

| Job | Text |
| --- | --- |
| `text` | The guide cannot type into this element. Point at a text field. |
| `date` | The guide cannot set a date with this element. Point at the date field or its menu. |
| `check` | The guide cannot check this element. Point at a checkbox or a radio. |
| `choose` | The guide cannot choose an option with this element. Point at the menu, the list, or one of its choices. |
| `next` | This element does not move the page on. Point at a button or a link. |

Alternative: offer pointing on every row, including one that passes with a text or label locator, so that a recipe written before D17 can be moved to it. Lost for now: it puts a repair control on rows that pass, which the checklist in [docs/ui-review.md](../../../docs/ui-review.md) asks to show only with evidence of a problem. The owner is asked; see Open Questions.

### One pick at a time, shared with marking

`pageTools.mark` becomes `pageTools.pick`, a pending pick with its purpose. The purpose is a mark, or a point with its step ID, its locator, its job, and the recipe it was started on. Starting either one cancels the other, in Go and in the page, where both use `state.pick`. `studio.mark.result` answers `cancelled` for a pick that is a point, and `studio.point.result` answers `cancelled` for one that is a mark.

`capture.js` gains the call `point`. Like `pick`, it skips the scrub rules' collect pass, ends on **Esc**, on a change of address, and on a new document revision, and blocks every event that it handles. It differs in three ways:

- On hover it outlines the element that the click would take: the `subject`, or, for a control that shows its own value, the container that the rules below choose. The outline is hosted as stage 8's play outlines are, inside an open modal dialog when the element is in one, so that it shows above the page's top layer.
- On a click it answers with the element and its candidates (below) instead of value sources.
- Its input carries the job.

While a pick of either purpose is pending, the page watch sends `outline: []` with each `inspect`, so that the play's outlines do not compete with the pick's.

```json
{"call": "point", "origin": "https://SITE", "revision": "42", "personal": [], "job": "text"}
```

```json
{
  "page": "ok",
  "element": {"kind": "text", "role": "textbox", "name": "Token name", "hidden": []},
  "candidates": [
    {"shape": "formField", "matcher": {"named": "token_name", "within": {"css": "form[action=\"/settings/tokens\"]"}}, "count": 1, "ambiguous": false, "target": true},
    {"shape": "link", "held": "value"}
  ]
}
```

- `element.kind` is one of `text`, `date`, `check`, `select`, `popup`, `button`, `link`, `group`, `other`; `role` and `name` follow `inspect`'s words. The name is scrubbed in the page and cut to 80 characters. For the `token` job, `name` is empty.
- Each candidate has a `shape` from a fixed list (below). `count` and `ambiguous` come from `guideMatcher.find(matcher)`, as the guide finds. `target` is true when the one element found is the element that the pick took.
- The page scrubs every string of a candidate with the capture's `scrub` and the session's values. A candidate in which the scrub replaced anything is sent as `{"shape": …, "held": "value"}` without its matcher, so that no value of the session leaves WebKit, not even as a placeholder. A link target or an action whose prefix cut (below) leaves nothing is sent held too, with `"value"` or `"number"` for what the cut removed first.
- Go parses the reply strictly. A reply that does not parse ends the pick with "The studio could not read this element. Point again."

Alternatives:

- **Go builds the candidates from raw attributes.** Lost: the attributes of a link or a form can hold the author's login, and [ADR 8](../../../docs/architecture/0008-scrub-captured-pages-before-they-leave-webkit.md) keeps such a value in the page. The page also has the document that proves a candidate finds one element.
- **The page chooses alone.** Lost: the check for a session's values, an email address, a token form, and a number that names one account or token is Go's, as stage 8's notes are. One gate in Go keeps the page's rules and the panel's notes from drifting.
- **A separate call body for `point`.** Lost: it needs the scrub, the personal-value patterns, and the pick mode that `capture.js` already has.

### The candidates, in D17's order

For the element that the pick took, the page builds candidates in this order. It skips a shape that the element does not have.

| Job | Candidates in order |
| --- | --- |
| `text`, `date` (a date field), `token`, `read` (a form control) | `formField`: `named` within its form; `field`: `named`; `id`; `testId`; `label` (not for `token`) |
| `check`, a control of a group | `nameValue` within its form; `nameValue`; `id`; `testId`; `label` |
| `check`, a control alone | as `text` |
| `choose`, a `select` | as `text` |
| `choose`, a radio of a group | the group's container: `id`; `testId`; `text` by the container's role and name |
| `choose` or `date`, a control that shows its own value | its container: `id`; `testId`; then its own `id`; `testId`; then `text` by the container's role and name |
| `next`, a link | `link`; `testId`; `id`; `text` by role and name |
| `next`, a button | `submit` within its form; `testId`; `id`; `text` by role and name |
| `marker` | `form`; `testId`; `field`; `text` by role and name |
| `read`, not a form control | `testId`; `id`; `text` by role and name |

The shapes and the matchers that they write:

| Shape | Matcher |
| --- | --- |
| `formField` | `{"named": N, "within": FORM}` |
| `field` | `{"named": N}` |
| `nameValue` | `{"css": "input[name=\"N\"][value=\"V\"]"}`, within FORM first |
| `id` | `{"css": "#ID"}` |
| `testId` | `{"css": "[data-testid=\"T\"]"}`, or `data-test-id`, or `data-test`, whichever the element has |
| `link` | `{"css": "a[href=\"P\"]"}`, or `a[href^="P"]` for a prefix |
| `form` | `{"css": "form[action=\"A\"]"}`, or `form[action^="A"]` for a prefix |
| `submit` | `{"css": "[type=\"submit\"]", "within": FORM}` |
| `label` | `{"label": L}` |
| `text` | `{"role": R, "text": T}` |

FORM is the `form` shape of the element's form. A form without a usable action gives no FORM, and the candidates that need one are skipped. For a `marker`, the form is the element itself when it is a form, else its closest form. A field `name` for a marker comes from the element when it is a named form control.

**A stable id.** An id is used only when it matches `^[A-Za-z][A-Za-z_-]*$`: no digit, nothing that CSS would need to escape. A page that generates an id on each load almost always puts a number or a hash in it. A test id is used only when it matches `^[A-Za-z0-9_-]+$` and holds no run of four or more digits, as stage 8's note has it.

**A control that shows its own value.** A popup button, a button whose `aria-haspopup` is set and not `false`, names itself by its chosen item, such as "30 days". So does an element of role `combobox` that is not an `input` or a `select`. Its text changes with the value, so the pick takes the element around it: the closest ancestor below the form or the body that has a stable id or test id and holds exactly one rendered popup button. For a `date` fill with an option, that ancestor must also hold the date field when one is rendered. This is the container that the guide's `apply` and `selectionOf` already accept.

**The group's container.** For a radio of a group, the container is the closest ancestor that holds every rendered radio of that `name`.

**Prefixes.** For a link target or a form's action, the page drops the query and the fragment and, where it dropped either, matches by prefix. It then cuts the path before its first segment that is all digits, or that the scrub with the session's values would change, and matches by that prefix. A cut that leaves only `/`, or nothing, gives a held candidate, so that the panel can say why the link target or the action was not used. For example, `/settings/tokens/7654321/edit` gives `form[action^="/settings/tokens/"]`. Every attribute value is used as the page wrote it, relative or absolute.

**Text.** A `text` or `label` candidate takes the accessible name or the label text as `guideMatcher` reads it. Such a name is at most 80 characters, and a longer one gives no candidate. A `text` candidate is never built for the `token` job.

### Go chooses the first candidate that passes every gate

Go goes through the candidates in order and takes the first that passes all of these:

1. It has a matcher: it is not `held`.
2. `locatorWords` reads it as one of D17's shapes, not as a CSS selector written by hand.
3. `locatorNotes` gives it no note: it names no account or token by its number and holds no value of the session.
4. `RecipeLeaks` on its JSON with the session's values finds nothing: no email address, no token form, no credential-bearing text.
5. For the `marker` job, no other step and no interruption of the recipe has the same marker.
6. `count` is 1, `ambiguous` is false, and `target` is true.

Each candidate that comes before the chosen one is reported with the first gate that it failed, in a fixed text after its words, or after the shape's words when it was held:

| Gate | Text |
| --- | --- |
| held as `value`, or 3 by a value | It holds a value of your session. |
| held as `number`, or 3 by a number | It names one account or token by its number. |
| 4 | It holds text that a recipe must not keep. |
| 5 | Step N “LABEL” uses it as its marker. (or: The interruption “LABEL” uses it.) |
| 6, no element | It finds no element here. |
| 6, several | It finds N elements here. |
| 6, another element | It finds another element here. |
| 2 | The studio does not write this kind of locator. |

| Shape, when held | Words |
| --- | --- |
| `formField`, `field` | its `name` |
| `nameValue` | its `name` and value |
| `id` | its id |
| `testId` | its test id |
| `link` | its link target |
| `form` | its form's action |
| `submit` | its form's action |
| `label` | its label |
| `text` | its text |

When no candidate passes, nothing changes, and the result says "No locator finds only this element. Point at another element, or change the locator in the recipe file." with the reasons.

Alternative: offer the candidates and let the author choose. Lost: D17 fixes the order, and the live page decides the rest. A choice would ask the author to judge locators, which the requirement keeps from them.

### A repair replaces the locator in the draft's file, in place

`studio.point.result`, once the pick answers and Go has chosen, repairs the recipe under the same locks as **Take in**:

1. Resolve the pick's step ID and locator against the work's current recipe. If the step is gone, or none of its places uses that locator, refuse with "The recipe changed. Point again."
2. Collect the places: each of the step's `recognize`, `fill.N.control`, `read.NAME.control`, `next.control`, and `token` whose matcher's JSON equals the row's locator, as stage 8 groups a row.
3. Read the file that the work runs: the draft's `recipe.json` from the store, or, for a written guide, `guides/NAME.json`. Its digest must equal the one that the work last applied: `draftDigest`, or, for a written guide, the digest of the file that the guide's file poll last applied, which the work starts keeping. Otherwise refuse with "The recipe changed. Point again."
4. Replace each place's value in the file's bytes with the chosen matcher. A tagged helper of `internal/studio` walks the file's JSON tokens to find each value's byte span. It writes the matcher as `guide.Format` would at that depth, and leaves every other byte as it was. The patched file must parse with `guide.ParseDraft` as before. Its recipe must equal the old recipe with the new matcher at each place, and its failures must be the old ones. Otherwise the repair is refused with stage 7's draft write error, and nothing is written.
5. Check the patched file with `checkHandoffRecipe` and the session's personal values. A finding refuses the repair as it refuses a take-in, with each kind and line.
6. Save it. A draft's file replaces the old one, as `saveHandoff` replaces it. A written guide with no draft gets its draft under the guide's name, with `base.json` holding the version and the digest of the `guides/` file that the repair read. A written guide that has a draft refuses with "This guide has a draft. Open the draft to change it."
7. Swap the recipe with `replaceRecipe(work, outline, true)`, so that `recheckEdited` reopens only the repaired step if it had passed, and call `Window.Reload`. The view becomes a draft's, with the base notice of stage 7, as after **Take in**.
8. Keep the work area's copy in step (next section).

A repair changes only matchers, so the recipe keeps only the locators that its parts use: the old matcher is gone from every place that used it, and no other place had it.

Alternatives:

- **Encode the edited recipe with `guide.Format`.** Lost: a draft that fails the check would gain empty values in place of missing ones, and an author's or an agent's file would lose its key order and layout. The next **Write out** would hand another program a file rewritten in full for a one-locator repair.
- **A repair through the work area: write the file out, patch it, take it in.** Lost: it would write into the checkout on every repair, even for an author who never writes out, and it would need the file to pass through the clone to reach the store.

### The work area's copy follows the repair

After the save, the studio opens `.studio/handoff/SITE/NAME/` without creating anything. If `recipe.json` there holds the bytes that the repair read in step 3, the studio checks the repaired file as **Write out** does and replaces the copy. If the file holds other bytes, another program has changed it. The studio leaves it, and the work view gains `handoffDiffers`, which the panel shows as "The recipe file in the work area differs from the draft. **Write out** replaces it. **Take in** replaces the draft, and this repair with it." If there is no such file, the studio writes nothing into the clone.

Alternative: leave the copy alone. Lost: the copy would still hold the old locator. A later **Take in**, the stage 8 habit, would put it back without a word, and another program would go on editing a recipe that the draft has left. Stage 17's watched copy keeps both sides' changes; until then the studio updates only a copy that it can prove nobody else changed.

### The panel

| Action | Body | Answer |
| --- | --- | --- |
| `studio.point.start` | `{"point": TOKEN}` | none; the page is in pick mode |
| `studio.point.result` | none | waits for the pick; `{"cancelled": true}`, or `{"repair": RESULT}` with the new `studio.work`, or a refusal |
| `studio.point.cancel` | none | none |

`RESULT` holds the step's number and label, the row's name, the chosen locator's words, the element's kind, role, and name in the page's words, the old locator's words, and the skipped candidates with their reasons.

`studio.point.start` refuses with "This page is not on the guide's site. Go to a page of the site first." when no page of the open site is loaded, and with stage 4's "The page changed. Try again." while the page is changing. It refuses with "The recipe changed. Point again." when the token names no pointable row of the current recipe. A written guide that has a draft refuses as step 6 does. The site lock refuses as **Take in** does when another studio has the site open.

On the work screen:

- A row with `point` shows **Point at it** after its notes. Its advice line changes from "To fix it, change this locator in the recipe file, then press Take in." to "To fix it, press Point at it and click the element on the page."
- While a pick of purpose point is pending, the report's top shows "Click the element on the page that the guide should use for NAME. Press Esc or Cancel to stop." with **Cancel**. **Point at it** on another row starts a new pick in its place.
- The last action's result, stage 7's region at the top of the column, shows the repair: "Repaired step N “LABEL”: NAME is now located by WORDS. The page calls it ROLE “PAGE NAME”." Then come the old locator's words and each skipped candidate. A refusal shows in the same place.
- From the second pull request, **If this page should show it** shows **Point at its marker** with "Point at an element that only this step's page shows, such as its form or its heading."

The wording of the studio's existing screens may change in a separate pass before this stage is built. The new texts follow that pass's wording, and the tables above give their meaning.

### Locators in words: the submit button of a form

`locatorWords` gains one shape: `css: [type="submit"]` or `[type=submit]` reads "the submit button". With stage 8's rule for `within`, the `submit` candidate reads "the submit button inside the form that posts to /settings/tokens". Every other shape that the pick writes already has its words.

### The stage is proven by tests and a demo

| Claim | Proof |
| --- | --- |
| The page builds D17's candidates and keeps values in the page. | Tagged page tests in `app/webkit` that point on `tokens/new`, `cases/menus`, `cases/tokens`, and a new `cases/point`, as tasks.md lists, each comparing the candidates' shapes, matchers, counts, and `target` with the expected list; a link that holds a marked login and an action that holds one arrive held; no reply holds a field's value. |
| A click in pick mode reaches only the studio. | Tagged page tests: a pointed link, a submit button, and a button of a form leave `window.clicks` and `window.submits` empty and the address as it was; **Esc** ends the pick, and the next click reaches the page. |
| Go chooses by the gates. | Go table tests of the chooser with scripted replies: each gate, the order, the reasons, the held words, and the refusal when none passes. |
| A repair changes only locators. | Go tests on copies of the recipes of `testdata/guide-pages/` and on a draft with failures: the patched file differs only in the matcher's bytes, parses to the expected recipe, and keeps its failures. |
| A repair applies live and reopens one step. | Go tests with `fakeWindow`: one `Reload`, no navigation, only the repaired step loses its pass. A tagged page test runs the real router and opener: a draft taken in from a copy of `form.json` whose name field's label is changed; **Point at it** and a click on the field give a row found once and a strip that fills the field. |
| A written guide's repair starts its draft; the work area follows. | Go tests: the draft and its base, `guides/` unchanged, the refusal with a draft, and the work area's copy replaced, left, or never made, as each case requires. |
| The interface. | Interface tests in Playwright's WebKit with a stub router, with screenshots for the visual review. |

**The visual review.** Render the panel states at 400 by 600 points from the interface tests with `STUDIO_SCREENSHOTS` set. Render the panel and the guide above the page together in the native window with `STUDIO_WINDOW_SCREENSHOTS` and a repair walk beside stage 8's: `TestStudioRepairVisualWalk`, on the fixture whose title "Create a deployment token", service "orchard", and site `guide.test` differ. It walks from signed out to the form and renders, side by side:

- a row that does not match, with **Point at it**;
- pick mode, with the hover outline on the page;
- the repair's result, with the row found and the strip on the repaired step;
- a refused pick;
- a marker repaired from **If this page should show it**;
- a file taken in mid-play after a repair, once unchanged and once with another step edited, so that every region still agrees.

Apply [docs/ui-review.md](../../../docs/ui-review.md) to each image, the play's paragraph included. Read every sentence as a first-time author, and keep findings about older text apart. Fix the findings, render again, and attach the final images to the pull request.

**The owner's demo** holds only what tests cannot prove. An agent runs every other check above, and `git status --porcelain` before and after. The demo creates no token. Its recipe holds a sign-in interruption written by hand, because the studio learns that the session is signed in only from stage 13's signal. With it, the play names the sign-in page as an interruption, not as a page in between.

1. Run `go run -tags studio ./cmd/guide-studio`. Explore `https://github.com/`, start a guide named `demo-repair`, and press **Write out**. An agent replaces `.studio/handoff/github.com/demo-repair/recipe.json` with a draft of GitHub's new fine-grained token form whose parts are located by D17, with the sign-in interruption, and with four locators broken on purpose: the form step's marker, the token name, the expiry, and the All repositories choice. Press **Take in**.
2. Press **Play**, sign in, and walk to the token form. The play says that this page does not show the expected step. Open **If this page should show it**, press **Point at its marker**, and click a field of the form. Judge whether the studio chose a lasting marker and says so clearly. *Needs the owner: a live sign-in with the owner's own account, and GitHub's real markup, which decides whether D17's order finds the form by its action. No hand-made page can stand in for it.*
3. On the token name's row, press **Point at it** and click the field. Then do the same for the expiry menu and for the All repositories radio. Judge each choice and its words: the field by its `name` within the form, the element around the expiry menu, and the radio by its `name` and value. *Needs the owner: whether GitHub's real form gives each part a lasting locator (a form action, `name`s, and a stable container for its menu) is what only the live page shows, and the words are a judgment of how the panel reads.*
4. Leave the form without pressing **Generate token**. Afterwards an agent removes `STUDIO/drafts/github.com/demo-repair/` and the work area's `github.com/demo-repair/` once the owner agrees.

The tests show the rest on hand-made pages: a link that holds the login, an edit form whose action holds a token's number, a click on a submit button in pick mode, **Esc**, a written guide's repair, and the work area's copy.

### Architecture model

The page tools component gains a duty. In `docs/architecture/broker.c4`, `pageTools`' description becomes "Serialize and scrub the live page, pick personal values, and propose locators in the guide’s isolated content world." The relationship `column -> pageTools` becomes "Requests captures, marked values, and locators". No element or relationship is added or removed.

## Risks / Trade-offs

- **A locator unique on one account may not be unique on another.** → D17 prefers what the page submits, which is the same for every account. Prefixes keep numbers and session values out. Stage 20's variants and stage 12's verification on the author's account cover the rest; the live page is the authority.
- **A stable id that the page generates without digits.** → The rule keeps ids that look written by hand; a generated id without a digit would pass. The next play shows it at once as not found, and the author points again. Stage 8's notes flag the commonest case, a number.
- **The work area's copy changes between the read and the replace.** → The studio reads, compares, and renames within one action. Another program's write in that window would be replaced. The window is milliseconds, and the author started the repair; stage 17 removes it with the watched copy.
- **A repair of a shared locator changes every job of its row.** → The row is the unit that the panel shows, and the result names the jobs that changed. A marker that shares a field's locator is repaired with the field, as the panel lists them together.
- **Pick mode while the page watch inspects.** → The watch sends no outline while a pick is pending, and the pick's own outline is the only box on the page.

## Migration Plan

None. A draft's file keeps its format; a repair changes only matcher values.

## Open Questions

- **Should pointing also be offered on a row that passes with a text or label locator?** This is a choice of scope for the owner. Options:
  - **A. Only rows with evidence of a problem** (recommended): rows that do not match, and rows whose locator stage 8 notes as naming one account or token, or as holding a value of the session. Rows that pass stay quiet, as the checklist in docs/ui-review.md asks.
  - **B. Also rows that pass with a text or label locator**, with the note "D17 locates this by what the page submits. Point at it to change." It moves a pre-D17 recipe to D17 by pointing, at the cost of a control on every such row. The difference is one condition in "Where pointing is offered" and one note.

  The design is written for A.

No accepted ADR is replaced. ADR 4, 6, 7, 8, and 9 hold as the proposal's "Rules this change touches" explains.

## Candidate ADRs

- **Locate a recipe's parts by what the page submits, chosen on the live page.** Labels and accessible names, proven unique on saved pages, lost. Stages 10 and 11 propose markers and parts by the same order, and every recipe that the studio writes depends on it.
- **A studio edit changes the draft's file in place.** Encoding the whole recipe again lost. Stages 10 to 12 add and remove parts and steps in the same file, and whether they patch or re-encode is decided here.
