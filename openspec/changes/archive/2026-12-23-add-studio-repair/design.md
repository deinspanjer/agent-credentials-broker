# Design

## Context

See proposal.md, Why. As stage 8 left the studio:

- **The page report.** `internal/studio`'s page watch reads the guide host's `Seen` after each read and sends one `inspect` call. From the reply it builds `page`, which `studio.work` returns: the first line, and one row per distinct locator of the shown step (`pagePart` in `page_report_studio.go`). A row has its jobs (`roles`: Marker, Fills, Reads, Next, Token), its count, its reading, its verdict (`ok`, `differs`, `none`, `many`), `lookedFor`, and `notes`. Locators are described by D17's shapes in `page_words_studio.go` (`locatorWords`, `cssWords`). `locatorNotes` flags a locator that names one account or token by its number, or that holds a value of the session. A failing row ends with "To fix it, change this locator in the recipe file, then press Take in."
- **The play.** `play_studio.go` keeps the play's progress by step ID on the `workWindow`. `replaceRecipe(work, outline, takenIn)` in `page_watch_studio.go` swaps the running recipe. On a take-in, `recheckEdited` reopens a passed step whose marker, fills, readings, Done conditions, or next action changed. Between steps, the play's `marker` view feeds **If this page should show it**, whose advice sends the author to the recipe file. While the page still shows a finished step and the expected step's marker finds nothing, the play line ends with "Continue until the next step appears.", and there is no `marker` view. Off the routes, the advice says to check the routes.
- **Pick mode.** `listen.js` installs capture listeners on the window at document start. They forward every pointer, mouse, touch, click, and key event to `state.pick` while one is set. `capture.js`'s `pick` call outlines the hovered element's `subject`: a label's control, or the closest interactive element. A click blocks the event and resolves with the element's value sources, scrubbed with the session's values. **Esc** and a change of address end it. In Go, `studio.mark.start`, `studio.mark.result`, `studio.mark.cancel`, and `studio.mark.take` drive it through `pageTools.mark`, a `pendingMark` that ends when the document's revision changes.
- **Drafts and take-in.** A draft's `recipe.json` in the store is a recipe file, read with `guide.ParseDraft`, which keeps an incomplete recipe and its failures ([ADR 9](../../../docs/architecture/0009-use-the-guide-recipe-format-for-studio-drafts.md)). `takeRecipeIn` in `handoff.go` checks a file with `checkHandoffRecipe` and the session's personal values. It writes the file under the store's lock (`beginWrite`, `storeForWrite`, `saveHandoff`), swaps the recipe, and calls `Window.Reload`, which runs the new recipe on the loaded page without a navigation. Taking a written guide's file in starts its draft with a `base.json` that holds the version and the digest of the `guides/` file that went out. A written guide that has a draft refuses **Take in** with "This guide has a draft. Open the draft to take a file in." `writeRecipeOut` refuses to replace a work-area file that differs from the recipe unless the author asks.
- **The recipe format.** A `guide.Matcher` holds exactly one of `label`, `role` with `text`, `named`, or `css`, and may be scoped `within` another matcher. `named` and every other kind find only rendered elements, and only inside an open modal dialog when one is open (`internal/guide/script/matcher.js`). The guide's page script fills an option through a `select`, a container with radios, or a container that holds exactly one popup button, and fills a date through a date field or the one date field that its control shows (`internal/guide/script/page.js`, `apply`). So D17's locators, a container among them, need no change of `internal/guide`.
- **The hand-made pages.** `testdata/guide-pages/sites/guide.test/tokens/new` has a form without an action. `cases/menus` has an expiry menu button inside `#token-expiration`, which also holds the Custom date field. `cases/tokens` has forms whose actions hold a token's number and a login. The visual walk of stage 8, `TestStudioPlayVisualWalk` in `app/webkit/play_visual_studio_test.go`, plays a fixture recipe whose title, service, and site differ.

## Goals / Non-Goals

**Goals:**

- Where the panel reports that a part does not match, or that its locator names one account or token or holds a value of the session, the author points at the element, and the part is found again.
- Where the play expects a step that this page does not show, or passed a step over, the author says that this page should show it by pointing at the step's marker.
- The studio chooses each locator by D17 and proves on the live page that it finds exactly that element. It never writes a value of the session or a number that names one account or token into a recipe.
- A repair changes only locators. Everything else in the draft's file, constructs that only the file holds included, stays byte for byte as it was.

**Non-Goals:**

- New parts and new steps from the page: stages 10 and 11. A repair re-points what the recipe already has.
- Pointing at an interruption's marker, a `count` reading, a list `match`, or a scrub rule's control. An interruption is stage 10's question and stage 13's profile. A count or a list finds many elements by design, so one picked element cannot say what it should find. Their rows keep stage 8's advice to edit the file. A `count` that shares its locator with a part that is repaired moves with that part.
- Moving a part that matches by its label or its text to D17's order. Stage 8's design left that to this stage, and the owner moved it to stage 11; see "Where pointing is offered".
- Routes. On a page off the routes, pointing at a marker would not make the guide read the page. Stage 10 derives routes.
- Verification. Stage 12 adds it, and then a repair unverifies only its own step. Here a repair reopens only its own step in the play.
- An undo. The result names the old locator's words, and the author can point again or take the file in.

## Decisions

### Four pull requests under one change

1. **Point at a part.** Task groups 1 to 3: the archive of stage 8, the page's `point` call with D17's candidates for every job but the marker, the chooser in Go, the repair of a draft and of a written guide, the work area's copy, the three actions, **Point at it** on a row of the shown step, and a visual review of these states.
2. **Point at a marker.** Task groups 4 and 5: the marker's candidates, **Point at it** on a marker row, **Point at its marker** for the step that the play expects and for each step passed over, the documentation, a visual review with the marker states added, and the owner's demo.
3. **Select on page.** Group 6: stable selection zones, a preflight of usable controls, page feedback, and selection that continues after an unusable click. Keep the panel layout for this pull request.
4. **One step in the panel.** Group 7: the tabs and step view, action results at their source, and fill-stop feedback. Stack it on the selection pull request. Rebase onto main when the token guide exposes the structured fill result.

Each pull request yields a usable flow. The first two establish the repair and marker rules. The selection and panel sections below supersede their interaction and copy where they differ. Archive the change after the fourth merges.

Alternative: the page's candidates and the chooser in the first pull request, and every interface in the second. Lost: the first would add actions that nothing calls, and its review could not judge what the author reads.

### Select the visible control, then choose its locator

At selection start, enumerate rendered controls in the guide's matching scope. Use the part's jobs and the guide's accepted control kinds. For a menu or choice group, show the popup button or group, even if the locator needs a surrounding element. Separate three answers: a usable control, a control of the right kind with no safe locator, and space outside a control's zone.

- For a pointer position, walk outward to the first element that contains exactly one control of the needed kind. Two or more controls at that point give no selection. A label, an `aria-labelledby` reference, an `aria-describedby` hint, or a group legend leads to its control. Blank space around a single control belongs to it until another field, menu, checkbox, or choice enters the zone. A plain button or link does not count as another field, and clicking one does not select the nearby field. A single-control list item or table row can be a zone. Stop at form, section, dialog, and a cell with another field, or about 200 points from the control. A few points around a control still belong to it.
- Starting at that control, find the first usable ID or test ID on an element that still contains only that control. An unusable candidate can give way to a safe enclosing candidate. Field name, or radio name and value, comes first for those kinds. Generated IDs stay out. A menu that reveals a date field requires the same option-and-date container on a fresh load, including while its date field is hidden.
- For a marker-only repair, usable forms and headings get marks. A form's zone covers the form, apart from independently selectable headings. A marker shared with a field still requires that field. When one usable form is present, the prompt names the step and says to click in the form; a usable heading still works. An unusable or reserved form never gets a form highlight. For a token or generic reading, offer form fields first and allow the nearest text element the studio can safely locate. Never show its value.

In preflight the page counts candidates with the guide's matcher and sends scrubbed candidates to Go. Go uses the same chooser and the same full-recipe marker conflict gate as a repair. The page receives decisions keyed to its controls, with no selector or personal value needed for display. Recompute after a relevant page change and recheck on click and before saving. A selection lives only on the document revision and recipe that started it. Retain the existing click shield and cancellation rules. A wrong click must not activate the page and must leave the author selecting.

Mark up to twelve usable controls with thin teal outlines. When more qualify, use only hover highlights and tell the author to move over the page. An off-screen marked control adds a count at the corresponding edge. Put the solid highlight on the visible control and place its label where it does not cover the control's own text. Outside a zone show a short kind hint without a highlight. For an unusable control, show a neutral hint and put the reason and a short next action in the panel. If none qualifies, keep the page usable and tell the author whether the required kind was absent or its controls could not be saved. Only fixed words and recipe names screened for privacy go into the page DOM. The transient **Esc to exit selection** pill is centered at the top of the page area, takes no clicks, and disappears after about two seconds. Reduce motion by removing it without a fade. Both selection and **Mark a personal value** accept Escape from the page or the panel. **Cancel** needs no hint.

Keep the repair available as **Select again** for the browser window's draft, including across **Play again**. Match it to the edited part, so a different part does not acquire it on a refresh. Do not compare the chosen control's page name against the recipe label or check for an option during selection. **Fill this step** reports an unavailable option.

### A panel for the step the author can act on

**This page**, **Recipe**, and **Captures** separate the author's three tasks. Open **Recipe** when no step can run and show its outstanding count on the tab. Switching tabs cancels selection. A site with no guide has **Start a guide** and the capture tools without tabs. Work-wide conflicts and version notices stay above the tabs. Each other instruction and result stays by its action: step or row selection, **Recipe file**, **Capture this page**, **Write captures out**, **Mark a personal value**, or **Start a guide**.

**This page** shows the unfinished step the guide sees; otherwise it shows the play's expected step. Keep the play controls and position together. Say what to do: go on, finish an earlier step, sign in, repair a named step or part, try **Fill this step**, or restart a completed play. On a route where the expected step is absent, say “The guide can’t find ‘LABEL’ on this page.” and offer **Select on page** with one short conditional instruction. Off the routes, say to go on and put the route diagnosis under **Already on the step’s page?**. A passed-over step retains its own offer, and two marker matches or containers say what prevents the guide from deciding.

Rows use the recipe's name. A working row says **ready**, **repaired**, or **set correctly** when the available reading supports it. A read-only task tells the author what to set by hand; a token field's status never reveals its contents. A known different option may be named, but unknown values are not guessed. Show repair counts, missing parts, ambiguous counts or containers, and the next action. Keep rows that need the author visible even when working rows beyond the eighth are folded. Use the guide's `Seen().FillStop` by step and field ID, its reason, optional configured option label, and `Repairable()` result. Use the existing report for control counts. Never derive a row from the strip's prose. A cleared or superseded stop has no row warning.

One closed **Technical details** for the step holds “Page element selector: …”, prior selectors, skipped candidates, and recipe-only conditions and checks. Refer to what the guide recognizes a step by with that step's name, including in refusals and details. No per-row fold, page-name mismatch warning, repeated default counts, or repeated desired values from the strip. **Recipe** holds what is missing, steps and play marks, and the recipe file actions. **Captures** holds capturing, marking, personal values, and captured pages. Keep the capture address until the address bar supplies it. The strip's behavior and stage 9a's address and open-step controls are separate changes.

### Stage 8 is archived first, and its candidate ADR judged

`add-studio-play` has every task done. Task 1.1 judges its candidate ADR, "The studio judges a page with the guide's own host and matcher; its page call only counts and names", by the bar under "Decision records" in `AGENTS.md`. Then it runs `openspec archive add-studio-play --yes` and commits, and a following commit deletes the archived directory.

The expected judgment, which the task confirms against what was built: it clears the bar. Reversing it means rewriting the page report, the play, and this stage's pick, which counts each candidate with the guide's matcher. A second engine in the studio lost. Stages 10, 12, and 15 build on the same view. No accepted ADR records it; only the bullet "The guide's host judges the page" in docs/design.md does. So the task writes it with `VISUAL=true adr new "Judge a page with the guide's own host and matcher"`. It links the new record from that bullet in the same commit and names any declined candidate in the pull request.

This change's spec delta modifies requirements that stage 8 adds. So the archive comes before any code of this change.

### Where pointing is offered

A row of the page report gets `point` when it belongs to the shown step, a pick can repair it, and one of these is evidence of a problem:

- the guide requires the row to find exactly one element, and its verdict is `none` or `many`;
- its locator names one account or token by its number, or holds a value of the session, as stage 8's two notes say;
- it is the next action, its locator finds no element, and a `count` reading of the step uses the same locator. A provider that renames such a button makes the count 0, so the step reads as done and stage 8 reports no failure. A button that is gone because the author pressed it looks the same, so this row offers **Point at it** with "If the page still has this button, point at it.", and calls nothing broken.

A part that matches by its label or its text, and matches, gets no `point`. The owner decided this on 2026-12-22. Rows that pass stay quiet, as docs/ui-review.md asks, and a label that breaks moves to D17 when it is repaired. Moving a part that still matches goes to stage 11, which picks parts anew; task 5.1 records it there. Alternative: offer pointing on each such row too, with a note that says why. It would move an older recipe to D17 in one play. Lost: most rows of such a recipe would carry a control with nothing wrong to fix.

A located part whose only unmet checks still await the wanted value says “found once · not set yet, expected …” in the ordinary text color. This describes the status of the wanted value, not the current contents. A text comparison cannot distinguish a blank field from another value. Missing or multiple matches still warn; a different option the guide actually reads retains its comparison.

A pick can repair a fill's control, a reading of a single value (`set`, `date`, `selection`, or a text `match`), the next action, the token field, and, from the second pull request, the marker. A row that holds only a `count` reading, a list `match`, or a scrub rule's control gets no `point` and keeps stage 8's advice to edit the file.

From the second pull request, on a page of the guide's routes, the play offers pointing for the marker of:

- the expected step, in the play's `marker` view. The play gains that view in one more state: the page shows a step, the expected step's marker finds nothing, and the shown step is finished or comes after the expected one. The first case is a broken marker of the next step on a one-page form, where "Continue until the next step appears." would otherwise leave the author with nothing to do. The second is a file taken in mid-play that broke an earlier step's marker: the play waits to check that step again, so it never passes it over. The line stays, and **If this page should show it** starts closed below it, as between steps. While the page shows an earlier step that is not finished and the expected marker finds nothing, the play gives no view, because the page may show the next step only later;
- each step passed over on this document, in the play's `passedOver` view. On a one-page form the guide shows a later step at once when an earlier step's marker breaks, so the play passes the earlier step over and no longer expects it. Without this, the commonest broken marker could be repaired only in the file.

Off the routes the play offers no pointing, and its advice stays to check the guide's routes in the recipe file.

`point` is a handle that the work window gives out for a step ID and a locator of the current recipe: a generation number and an ordinal. The generation comes from one counter of the running studio, and rises with each open and each recipe change, so a stale panel's handle never names a part of another recipe. It holds no part of the locator, which can hold a value of the session. The same pair keeps its handle while the recipe stays, so an unchanged page gives an unchanged `studio.work`.

A written guide that has a draft gets no `point`. Its rows and markers say "This guide has a draft. Go back to Home and open the draft to repair it." The work looks for the draft when the guide opens, and the repair checks again before it saves.

### What a pick must serve

A handle's jobs come from the recipe, not from the row or the marker that the author pressed: they are the jobs of every place of the step that uses the locator, which are the places that the repair replaces, without a `count` or a list. When a locator is both a step's marker and its field and it breaks, the guide does not show the step, so no row lists the field. The author then points from the play's marker, and the pick must still take a field.

The element must serve every job. The first job in this table gives the candidates, so that a marker never loosens a fill:

| Job | When | The element must be |
| --- | --- | --- |
| `dateOption` | a fill sets a date and names an option that shows the date field | a container that holds both, as "The container of a control" says |
| `choose` | a fill chooses an option, or a `selection` reads the row | a `select`, a radio of a group, a popup button, or an element that holds radios or exactly one popup button; for a fill, the radios are `input` elements |
| `check` | a fill checks a box | an `input` of type checkbox or radio |
| `text` | a fill sets text | a text field, as the page script's `textInput` has it |
| `date` | a fill sets a date without an option | an `input` of type date, or an element that holds exactly one |
| `next` | the row is the next action | a button or a link |
| `token` | the row is the token field | any rendered element; its words never leave the page |
| `set` | a `set` reading that no fill names | a checkbox, a radio, a `select`, a text field, or an element with `aria-checked` |
| `read` | a `date` reading or a text `match` that no fill names | any rendered element |
| `marker` | a step's marker uses the locator | any rendered element |

These conditions are the ones that `apply`, `isSet`, `dateOf`, `valueOf`, and `selectionOf` of `internal/guide/script/page.js` place on a control. An ARIA checkbox, for example, is refused for `check`, because the guide would stop at it. Pointing and the guide use the same disabled test for a control the guide would act on. A disabled or read-only field can mark a step on its own, but cannot also be the field the guide fills.

The `point` call distinguishes a `choose` fill from a selection reading. The guide can read one radio but fills a radio choice through a container that holds the inputs. When a locator serves both, a point must take the container.

A pick whose element cannot serve a job ends pick mode and changes nothing. The result starts with "Nothing changed." and gives the instruction to start a new pick before clicking:

| Job | Text |
| --- | --- |
| `dateOption` | The guide cannot choose the option and set the date with this element. Press Point at it again, then click the menu that shows the date field. |
| `choose` | The guide cannot choose an option with this element. Press Point at it again, then click the menu, the list, or one of its choices. |
| `check` | The guide cannot check this element. Press Point at it again, then click a checkbox or a radio. |
| `text` | The guide cannot type into this element. Press Point at it again, then click a text field. |
| `date` | The guide cannot set a date with this element. Press Point at it again, then click the date field. |
| `next` | This element does not move the page on. Press Point at it again, then click a button or a link. |
| `set` | The guide cannot read whether this element is set. Press Point at it again, then click a field, a checkbox, or a list. |

### One pick at a time, shared with marking

`pageTools.mark` becomes `pageTools.pick`, a pending pick with its purpose. The purpose is a mark, or a point with its step ID, its locator, its jobs, and the recipe it was started on. Starting either one cancels the other, in Go and in the page, where both use `state.pick`. `studio.mark.result` answers `cancelled` for a pick that is a point, and `studio.point.result` answers `cancelled` for one that is a mark.

`studio.point.start` first runs `collect`, as `studio.mark.start` does, so that the session knows the values that the site's scrub rules find on this page before a candidate is built. Then it sends the new call `point` of `capture.js`. Like `pick`, the call ends on **Esc**, on a change of address, and on a new document revision, and blocks every event that it handles. It differs in three ways:

- On hover it outlines the element that the click would take, which is the container for a control that needs one. The outline is solid, as marking's is, where the play's outlines are dashed. It is hosted as the play's outlines are, inside an open modal dialog when the element is in one, so that it shows above the page's top layer.
- On a click it answers with the element and its candidates instead of value sources.
- Its input carries the pick's jobs in the table's order.
- After the click, the page also checks the current values of the scrub rules, honoring **Ignore** as collection does. A value that appeared while the author was choosing can hide a candidate or the element's name, and is used only in the page. Token controls already named by the recipe are kept out of accessible names for other jobs, including when a label refers to one.

An embedded document cannot serve a pick. The guide's matcher stays in the main document, and an embedded document's clicks do not bubble to the main document's listeners. While pointing, a transparent top-layer element receives pointer events and looks underneath itself for the element in the main document. This also shields frames inside closed shadow roots. The studio hosts the shield inside an open native modal dialog when one is active, and checks that WebKit actually hit-tests the shield before arming. It removes the shield while the guide or inspector looks up elements, before finishing a pick, and when canceled. If the shield cannot receive the gesture, the pick does not start or ends.

While a pick of either purpose is pending, the page watch sends `outline: []` with each `inspect`, so that the pick's outline is the only one on the page.

```json
{"call": "point", "origin": "https://SITE", "revision": "42", "personal": [], "jobs": ["text", "marker"]}
```

```json
{
  "page": "ok",
  "element": {"kind": "text", "role": "textbox", "name": "Token name", "hidden": []},
  "candidates": [
    {"shape": "formField", "matcher": {"named": "token_name", "within": {"css": "form[action=\"/settings/tokens\"]"}}, "count": 1, "ambiguous": false, "target": true},
    {"shape": "id", "held": "value"}
  ]
}
```

An element that cannot serve a job answers `{"page": "ok", "refused": JOB}`.

- `element.kind` is one of `text`, `date`, `checkbox`, `radio`, `select`, `popup`, `choices` (it holds radios or one popup button), `button`, `link`, or `other`; `role` and `name` follow `inspect`'s words. The name is scrubbed in the page and cut to 80 characters. For a pick with the `token` job, `name` is empty.
- Each candidate has a `shape` from the list below. `count` and `ambiguous` come from `guideMatcher.find(matcher)`, as the guide finds. `target` is true when the one element found is the one that the pick took.
- The page scrubs every string of a candidate with the capture's `scrub` and the session's values. Hyphens and underscores are value boundaries when pointing, so a login embedded in a compound ID or attribute stays in the page. Go uses those boundaries for the candidate, repair, and result checks too. A candidate in which the scrub replaced anything is sent held, as `{"shape": …, "held": "value"}`, without its matcher. A link target or an action whose prefix cut (below) leaves nothing is held too, as `"value"` or `"number"` for what came first.
- Go parses the reply strictly. A reply that does not parse ends the pick with "The studio could not read this element. Point again."

Alternatives:

- **Go builds the candidates from raw attributes.** Lost: the attributes of a link or a form can hold the author's login, and [ADR 8](../../../docs/architecture/0008-scrub-captured-pages-before-they-leave-webkit.md) keeps such a value in the page. The page also has the document that proves a candidate finds one element.
- **The page chooses alone.** Lost: the check for a session's values, an email address, a token form, and a number that names one account or token is Go's, as stage 8's notes are. One gate in Go keeps the page's rules and the panel's notes from drifting.
- **A separate call body for `point`.** Lost: it needs the scrub, the personal-value patterns, and the pick mode that `capture.js` already has.

### The candidates, in D17's order

The page builds candidates in this order for the pick's first job. It skips a shape that the element does not have.

| Job and element | Candidates in order |
| --- | --- |
| `text`; `date`, `set`, `read`, or `token` on a form control; `choose` on a `select` | `formField`; `field`; `id`; `testId`; `label` |
| `check` or `set` on a radio, or on a checkbox that shares its `name` | `formNameValue`; `nameValue`; `id`; `testId`; `label` |
| `check` on a checkbox alone | as `text` |
| `choose` or `dateOption` on a container | `id`; `testId`; `text` |
| `choose` on a popup button without a usable container | `id`; `testId` |
| `next` on a link | `link`; `testId`; `id`; `text` |
| `next` on a button | `submit` within its form; `testId`; `id`; `text` |
| `date`, `set`, `read`, or `token` on another element | `testId`; `id` |
| `marker` | `form`; `testId`; `field`; `text` |

For a pick with the `token` job, `label` and `text` are never built, whatever its first job is.

| Shape | Matcher |
| --- | --- |
| `formField` | `{"named": N, "within": FORM}` |
| `field` | `{"named": N}` |
| `formNameValue` | `{"css": "input[name=\"N\"][value=\"V\"]", "within": FORM}` |
| `nameValue` | `{"css": "input[name=\"N\"][value=\"V\"]"}` |
| `id` | `{"css": "#ID"}` |
| `testId` | `{"css": "[data-testid=\"T\"]"}`, or `data-test-id`, or `data-test`, whichever the element has |
| `link` | `{"css": "a[href=\"P\"]"}`, or `a[href^="P"]` for a prefix |
| `form` | `{"css": "form[action=\"A\"]"}`, or `form[action^="A"]` for a prefix |
| `submit` | `{"css": "[type=\"submit\"]", "within": FORM}` |
| `label` | `{"label": L}` |
| `text` | `{"role": R, "text": T}` |

FORM is the `form` shape of the element's form. A form without a usable action gives no FORM, and the candidates that need one are skipped. A marker-only pick outlines the clicked element's closest form, or the element itself when it is in none. The `form` candidate's target is that form. Each other candidate's target is the element the author clicked, even when it is inside an interactive element. An attribute value that holds a quote, a backslash, or a control character gives no candidate, because stage 8's patterns read a quoted value as it stands.

**A stable id.** An id is used only when it matches `^[A-Za-z][A-Za-z_-]*$`: no digit, nothing that CSS would need to escape. A page that generates an id on each load almost always puts a number or a hash in it. A test id is used only when it matches `^[A-Za-z0-9_-]+$` and holds no run of four or more digits as a whole part, as stage 8's note has it.

**The container of a control.** The pick takes an element around the clicked one in three cases. Each container lies below the body, and "stable" means that it has an id or a test id that passes the rule above.

- **A popup button, for `choose`.** Such a button, whose `aria-haspopup` is set and not `false`, is named for its chosen item, such as "30 days". The pick takes the closest stable ancestor that holds exactly one rendered popup button. With none, it takes the button itself, by its own stable id or test id and never by its text, which changes with the value.
- **A radio, for `choose`.** The pick takes the closest stable ancestor that holds every rendered radio of that `name` and no other radio. With none, it takes the closest ancestor of role `group` or `radiogroup` that does.
- **A `dateOption` pick, on the menu, one of its choices, or the date field.** The pick takes the closest stable ancestor that holds the option's control, which is one popup button or radios, and an `input` of type date, rendered or not. A provider's page often hides the date field until its option is chosen. A locator for the date field itself would find nothing on the next load, and the guide's `apply` would not choose the option. With no such ancestor, the pick is refused with the job's text.

These are the containers that the guide's `apply` and `selectionOf` already accept. A clicked element that is already such a container is taken as it is.

**Prefixes.** For a link target or a form's action, the page drops the query and the fragment and, where it dropped either, matches by prefix. It then cuts the path before its first segment that is all digits, or that the scrub with the session's values would change, and matches by that prefix. A cut that leaves only `/`, or nothing, gives a held candidate, so that the panel can say why the link target or the action was not used. For example, `/settings/tokens/7654321/edit` gives `form[action^="/settings/tokens/"]`. Every attribute value is used as the page wrote it, relative or absolute.

**Text.** A `text` or `label` candidate takes the accessible name or the label text as `guideMatcher` reads it. A name that is empty or longer than 80 characters gives no candidate, and neither does a role that the page script does not compute. An element whose text is what the guide reads there, such as a date, gets no `text` candidate: the next value would break it.

### Go chooses the first candidate that passes every gate

Go goes through the candidates in order and takes the first that passes all of these:

1. It has a matcher: it is not held.
2. It has exactly the form that the shape's row above gives, its scope included, and the recipe check would accept it: a role of `guide.Roles()`, and a role with a text.
3. It names no account or token by its number and holds no value of the session, by the two tests behind stage 8's notes.
4. `RecipeLeaks` on its JSON with the session's values finds nothing: no email address, no token form, no credential-bearing text.
5. When the pick has the `marker` job, no other step and no interruption in the full recipe has the same marker. An incomplete step or interruption reserves its marker too.
6. `count` is 1, `ambiguous` is false, and `target` is true.

`locatorNotes` serves gate 3 and the page report. It becomes two tested predicates, by number and by session value, and the notes built from them. Its notes about a scoped locator and a hand-written selector are no failure of a gate.

Each candidate before the chosen one is reported with the first gate that it failed. One that failed gate 1, 3, or 4 is named by its shape's words and never by its locator, which is what it must not show:

| Gate | Text |
| --- | --- |
| held as `value`, or 3 by a value | It contains a personal value from this session. |
| held as `number`, or 3 by a number | It names one account or token by its number. |
| 2 | The studio does not write this kind of locator. |
| 4 | It contains text that a recipe must not keep. |
| 5 | Step N “LABEL” uses it as its marker. (or: The interruption “LABEL” uses it.) |
| 6, no element | It finds no element here. |
| 6, several | It finds N elements here. |
| 6, an ambiguous scope with fewer than two results | Its container matches several elements here. |
| 6, another element | It finds another element here. |

| Shape | Words |
| --- | --- |
| `formField` | its `name` within its form |
| `field` | its `name` |
| `formNameValue` | its `name` and value within its form |
| `nameValue` | its `name` and value |
| `id` | its ID |
| `testId` | its test ID |
| `link` | its link target |
| `form`, `submit` | its form's action |
| `label` | its label |
| `text` | its text |

When no candidate passes, nothing changes. The answer holds the fixed text "No locator finds only this element. Press Point at it again to try another element, or change the locator in the recipe file.", with the reasons as data beside it. An error never carries them. An element without any candidate gives the same text and no reason.

Alternative: offer the candidates and let the author choose. Lost: D17 fixes the order, and the live page decides the rest. A choice would ask the author to judge locators, which the requirement keeps from them.

### A repair replaces the locator in the draft's file, in place

`studio.point.result`, once the pick answers and Go has chosen, repairs the recipe under the same locks as **Take in**:

1. Resolve the handle against the work's current recipe. If the recipe changed since the pick started, refuse with "The recipe changed. Point again."
2. Collect the places: each of that step's `recognize`, `fill.N.control`, `read.NAME.control`, `next.control`, and `token` whose matcher's JSON equals the row's locator. That includes a `count` reading, although a row of its own shows it and offers no pointing. In one step, one locator means one element: a "Next" link and a Done condition that counts that link must move together, or the count would find nothing and the step would pass at once. No other step's place changes.
3. Read the file that the work runs: the draft's `recipe.json` from the store, or, for a written guide, `guides/NAME.json`. Its digest must equal the work window's `recipeDigest`, set on open and updated when Take in, a repair, or the written guide's file watch applies a recipe. Otherwise refuse as in step 1.
4. Replace each place's value in the file's bytes with the chosen matcher. A tagged helper of `internal/studio` walks the file's JSON tokens to find each value's byte span. It writes the matcher as `guide.Format` would at that depth and leaves every other byte as it was. The patched file must parse with `guide.ParseDraft`; its recipe must equal the old one with the new matcher at each place, and it must have no failure that the old one lacks. Otherwise refuse with "The studio could not change the recipe. Nothing was saved.", and write nothing.
5. Check the patched file with `checkHandoffRecipe` and the session's personal values. A finding refuses the repair as it refuses a take-in, with each kind and line. The new matcher can take more lines than the old one, so the studio gives each line as it is in the file that step 3 read, which is the text that the author edits. A finding inside a new matcher has no such line. It arises only when the session learned the value after the choice, and refuses with "The new locator contains a personal value from this session. Point again." and no lead. For a draft, the panel leads with "Draft not repaired. Remove the values below in an edited copy at the path under Recipe file, then press Take in." For a written guide, it leads with "Guide not repaired. Remove the values below from the open guide’s file under guides/, then point again."
6. Save it. A draft's file replaces the old one, as `saveHandoff` replaces it; a write that fails refuses with the text of step 4. A written guide with no draft gets its draft under the guide's name, with `base.json` holding the version and the digest of the `guides/` file that the repair read. The refusals of `saveHandoff` hold: a guide that has a draft, and a name that a draft of another site has.
7. Swap the recipe with `replaceRecipe`. The repair names its step, so the play re-checks that step alone, whether it had passed or was passed over, and expects it again. Comparing steps, as **Take in** does, would miss the token field, which `samePlayStep` leaves out, and a step passed over, which `recheckEdited` leaves alone. The other steps passed over on this document stay in the play's `passedOver` view. `replaceRecipe` clears that list today, so an author with two broken markers on one page would lose the second button with the first repair, or with any file taken in. It now carries the list over on every recipe change, matched by step ID, until the document changes. A carried step leaves the list when the recipe no longer has it, when the play no longer marks it as passed over, or when the guide recognizes its marker. An edit of its marker alone does not remove it, because the new marker can fail too. Then call `Window.Reload`. The view becomes a draft's, with the base notice of stage 7, as after **Take in**.
8. Keep the work area's copy in step (next section).

The old locator is gone from every place of the step that used it, so the recipe keeps only the locators that its parts use.

WebKit's page revision still invalidates a pending pick on any navigation. The play keys its passed-over entries to the committed document instead. A fragment or history change within that document can cancel a pick without losing the step's diagnosis. A provisional navigation keeps the preceding document's identity while the play drains accepted reads. If WebKit retains that document, its entries stay. A new document starts without the old entries.

Alternatives:

- **Encode the edited recipe with `guide.Format`.** Lost: a draft that fails the check would gain empty values in place of missing ones, and an author's or an agent's file would lose its key order and layout. The next **Write out** would hand another program a file rewritten in full for a one-locator repair.
- **A repair through the work area: write the file out, patch it, take it in.** Lost: it would write into the checkout on every repair, even for an author who never writes out, and it would need the file to pass through the clone to reach the store.

### The work area's copy follows the repair

After the save, the studio opens `.studio/handoff/SITE/NAME/` without creating anything. There are three cases:

- `recipe.json` holds the bytes that the repair read in step 3. The studio checks the repaired file as **Write out** does, stages it beside the copy, and swaps the two names in one step (`RENAME_SWAP`). It then reads what the swap took out. If another program changed the file in between, the bytes differ from step 3's, and the studio swaps them back. It checks the identity and bytes of the file each restoration displaced. If a newer rename or edit arrived, the studio restores that copy, or leaves it alone if the editor's update is already at the live name. For a written guide, whose repair starts a draft, `base.json` stays as **Write out** wrote it.
- The file holds other bytes. The studio leaves it, and the work view gains `handoffDiffers`. The panel says "recipe.json in the work area differs from the repaired draft. Under Recipe file, press Write out, then Replace the file, to keep this repair. Or press Take in to use the work area’s copy instead."
- There is no such file. The studio writes nothing into the clone.

A failure here does not undo the repair, which is saved. The panel shows the second case's text. If restoration fails or concurrent renames keep winning the swap, the studio keeps the displaced file beside `recipe.json`. It never unlinks a file that could hold the latest editor save.

This widens stage 7's rule, and docs/design.md's, that the clone gets only what the author writes out. The owner accepted that on 2026-12-22, for a file that no other program has changed. The author's repairs and another program's edits then build on the same recipe. Task 5.1 updates the bullet in docs/design.md.

Alternative: leave the copy alone, and always show the second case's text. It keeps the rule as it was. Lost: after each repair the author would have to press **Write out** and **Replace the file** before another program could go on, or a later **Take in** would undo the repair.

### The panel

| Action | Body | Answer |
| --- | --- | --- |
| `studio.point.start` | `{"point": HANDLE}` | `{"name": NAME}`; the page is in pick mode |
| `studio.point.result` | none | waits for the pick; `{"cancelled": true}`, `{"repair": RESULT}` with the new `studio.work`, `{"unusable": TEXT, "skipped": [...]}`, or a refusal |
| `studio.point.cancel` | none | none |

`RESULT` holds the step's number and label, the part's NAME, every job that changed, the chosen locator's words, the element's role and name in the page's words, the old locator's words, and the skipped candidates with their reasons. Each text passes `safePageText` with the session's values, as every row's words do, so an old locator that held a login shows as "(hidden)". NAME is the part's label in the recipe, "the token field", "the step's marker", or, for a reading without a label, "the step's check". The report names such a reading by its locator or by the page, and the locator is what changes.

`studio.point.start` refuses with "This page is not on the guide's site. Go to a page of the site first." when no page of the open site is loaded, and with stage 4's "The page changed. Try again." while the page is changing. It refuses a handle that is not of the current recipe with "The recipe changed. Point again." The site lock refuses as **Take in** does when another studio has the site open.

On the work screen:

- A row with `point` shows **Point at it** after its notes. Each advice to change its locator or the locator's container in the recipe file gives way to one line, "To fix it, press Point at it and click the element on the page." The note about a number keeps only "This locator names one account or token by its number.", and the note about a scope or a hand-written selector keeps only "Looks for WORDS." Notes about what pointing does not change, such as a completion check, keep the file's advice.
- While a point is pending, the prompt above the scrolling report shows "Click the element on the page that the guide should use for NAME. To stop, press Escape or choose Cancel." with **Cancel**. NAME is the one that `studio.point.start` answers. The row being repaired hides its pointing advice and button until the pick ends. **Point at it** on another row starts a new pick in its place.
- The last action's result, stage 7's region at the top of the column, shows the repair: "Repaired step N “LABEL”: NAME is now located by WORDS. The page calls it ROLE “PAGE NAME”." When a row's jobs or a count changed with it, the next line names them. **How the studio chose**, a disclosure that starts closed, holds the old locator's words and each skipped candidate. A refusal shows in the same place, with its reasons in view.
- From the second pull request, **If this page should show it** and each step passed over show **Point at its marker**. In place of the advice to edit the file, they say "Point at an element that only this step's page shows, such as its form or its heading." When the marker's locator is also a part of the step, the line is "This marker is also LABEL. Point at that element."
- Refusals from those marker buttons say **Point at its marker** when they tell the author how to retry. The disclosure keeps the match count and the play keeps the expected step while picking. The pick prompt replaces the instruction to go on for that marker until the pick ends. A step passed over stays visible on the same document even if the page temporarily shows no step. This keeps the repair available across the reload after an edit.
- Pages on the guide's site but off its routes are part of the walk. During a play the panel names the expected step and tells the author to go on. Without a play it says “Open the token page.” A match off the routes does not show that a step belongs there. Keep the route diagnosis and match count in the closed disclosure for an author who believes it does. Only ambiguity on a page the guide checks for steps opens the disclosure by itself. On another site the panel says the guide reads nothing there. During sign-in it names the state the guide shows, without diagnosing step markers.

### A locator that pointing writes is no longer the file's

Stage 8 adds "Looks for WORDS. To change this, edit the recipe file, then press Take in." to every scoped locator and every hand-written selector. Pointing writes some of these, so the note would send the author to the file for what they just chose on the page.

- `cssWords` reads `[type="submit"]` as "the submit button", so it is no longer hand-written, and the `submit` candidate reads "the submit button inside" and its form's words, such as the submit button inside the form that posts to “/settings/tokens”.
- `locatorNotes` leaves out the note about a scope when the locator has the form of `formField`, `formNameValue`, or `submit` within a form by its action. Any other scope, and any other selector, keeps its note.

The spec's "The panel shows and verifies what it does not edit" changes with it.

### The stage is proven by tests and a demo

| Claim | Proof |
| --- | --- |
| The page builds D17's candidates and keeps values in the page. | Tagged page tests in `app/webkit` that point on `tokens/new`, `cases/menus`, `cases/tokens`, and a new `cases/point`, as tasks.md lists, each comparing the candidates' shapes, matchers, counts, and `target` with the expected list; a link that holds a marked login and an action that holds one arrive held; no reply holds a field's value. Every element that a job accepts is one that the guide's own page script then fills or reads. |
| A click in pick mode reaches only the studio. | Tagged page tests: a pointed link, a submit button, and a button of a form leave `window.clicks` and `window.submits` empty and the address as it was; **Esc** ends the pick, and the next click reaches the page. |
| Go chooses by the gates. | Go table tests of the chooser with scripted replies: each gate, the order, the reasons, the held words, and the answer when none passes. No answer, handle, or reason holds a session value; `absent.golden` records it. |
| A repair changes only locators. | Go tests on copies of the recipes of `testdata/guide-pages/` and on a draft with failures: the patched file differs only in the matcher's bytes, parses to the expected recipe, and keeps its failures. |
| A repair applies live and reopens one step. | Go tests with `fakeWindow`: one `Reload`, no navigation, only the repaired step is checked again, whether it had passed or was passed over. A tagged page test runs the real router and opener: a draft taken in from a copy of `form.json` whose name field's label is changed; **Point at it** and a click on the field give a row found once and a strip that fills the field. |
| A written guide's repair starts its draft; the work area follows. | Go tests: the draft and its base, `guides/` unchanged, the refusal with a draft, and the work area's copy replaced, left, put back after a change during the swap, or never made, as each case requires. |
| The interface. | Interface tests in Playwright's WebKit with a stub router, with screenshots for the visual review. |
| The walk to the token form shows progress through pages off the routes. | `TestStudioPlayVisualWalk` follows the sign-in state, the sign-in redirect, Home, Settings, Developer settings, and the token list to the form. Only the sign-in and step pages are on the routes. Until the form, the panel shows no missing match, warning color, or repair instruction unless the author opens the disclosure. |

**The visual review.** Render the panel states at 400 by 600 points from the interface tests with `STUDIO_SCREENSHOTS` set. Render the panel and the guide above the page together in the native window with `STUDIO_WINDOW_SCREENSHOTS` and a repair walk beside stage 8's: `TestStudioRepairVisualWalk`, on the fixture whose title "Create a deployment token", service "orchard", and site `guide.test` differ. It walks from signed out to the form and renders, side by side:

- a row that does not match, with **Point at it**;
- pick mode, with the hover outline on the page;
- the repair's result, with the row found and the strip on the repaired step;
- a refused pick;
- a marker repaired from **If this page should show it**, between steps and while a finished step is still shown, and one of a step passed over;
- a file taken in mid-play after a repair, once unchanged and once with another step edited, so that every region still agrees.

Apply [docs/ui-review.md](../../../docs/ui-review.md) to each image, the play's paragraph included. Read every sentence as a first-time author, and keep findings about older text apart. Fix the findings, render again, and attach the final images to the pull request.

**The owner's demo** holds only what tests cannot prove. An agent runs every other check above, and `git status --porcelain` before and after. The demo creates no token. Its recipe holds a sign-in interruption written by hand, with the sign-in page's route, because the studio learns that the session is signed in only from stage 13's signal. The panel names that state on the sign-in page and tells the author to go on from the off-route settings pages.

1. **Agent:** From a clean clone at the second pull request's code, build `./cmd/guide-studio` with `-tags studio` into a temporary directory outside the clone. Run `go test -tags studio ./internal/studio -run '^TestMarkerDemoRecipePassesTheCheck$'`. The agent can prepare the executable and the checked draft without a live window. The demo recipe at `testdata/studio-demo/demo-repair.json` has a hand-written sign-in interruption on `/login`. Four distinct selectors deliberately contradict themselves, so they pass the recipe check but can never match. Only the token-name selector uses a confirmed field name, `user_programmatic_access[name]`. The route for the form is the page address, not the form's submit action. None of the broken selectors assumes the real action, expiry, or radio attributes.
2. **Agent and owner:** At demo time, the agent starts the prepared executable from the clone with an isolated studio state directory outside it. The owner explores `https://github.com/`, starts a guide named `demo-repair`, and presses **Write out**. The agent copies the prepared recipe over `.studio/handoff/github.com/demo-repair/recipe.json`. The owner presses **Take in** and keeps that window open. This only sets up the window that the owner will sign in to. A fresh open starts signed out.
3. **Owner:** Press **Play** and sign in. Navigate through **Settings** → **Developer settings** → **Personal access tokens** → **Fine-grained tokens**, then open the new-token form. Open **If this page should show it**, press **Point at its marker**, and click the token name field. The step should appear. Judge whether the result explains the locator the studio chose. Only the owner's signed-in page can show whether GitHub exposes a usable form action and what the next candidate is if it does not.
4. **Owner:** Press **Point at it** on each of the token name, expiration, and **All repositories** rows, then click the corresponding control. Look for a field by its name within the form, a stable container for the menu, and the radio by its name and value when the page exposes those shapes. Judge whether the outline and results are clear on GitHub's live form. Leave the form without pressing **Generate token**.
5. **Agent:** With the owner's permission, remove only the demo's draft and handoff directory. The agent checks `git status --porcelain` again and records what the owner judged. The owner only decides whether the demo files may be removed.

The tests show the rest on hand-made pages: a link that holds the login, an edit form whose action holds a token's number, a step passed over, a click on a submit button in pick mode, **Esc**, a written guide's repair, and the work area's copy.

### Architecture model

The page tools component gains a duty. In `docs/architecture/broker.c4`, `pageTools`' description becomes "Serialize and scrub the live page, pick personal values, and propose locators in the guide’s isolated content world." The relationship `column -> pageTools` becomes "Requests captures, marked values, and locators". The relationship `codingAgent -> studio` says that the author writes the recipe files out and that a repair keeps an unchanged copy in step. No element or relationship is added or removed.

## Risks / Trade-offs

- **A locator unique on one account may not be unique on another.** → D17 prefers what the page submits, which is the same for every account. Prefixes keep numbers and session values out. Stage 20's variants and stage 12's verification on the author's account cover the rest; the live page is the authority.
- **A stable id that the page generates without digits.** → The rule keeps ids that look written by hand; a generated id without a digit would pass. The next play shows it at once as not found, and the author points again. Stage 8's notes flag the commonest case, a number.
- **Another program writes the work area's file during a repair.** → The swap keeps both files, and the studio puts the other program's bytes back. A program that holds the file open and writes into it after the check would write into the file that was swapped out. Editors and agents that save by rename are not affected, and stage 17's watched copy replaces this.
- **A repair of a shared locator changes every place of its step that used it.** → The element must serve every job of the row, and the result names each job that changed.
- **A `next` row on a step that is done can offer pointing after the author pressed the button.** → It says "If the page still has this button", and calls nothing broken.
- **Pick mode while the page watch inspects.** → The watch sends no outline while a pick is pending, and the pick's own outline is the only box on the page.

## Migration Plan

None. A draft's file keeps its format; a repair changes only matcher values.

## Open Questions

None. The owner settled both on 2026-12-22: pointing shows only with evidence of a problem ("Where pointing is offered"), and a repair may update the written-out recipe file that no other program has changed ("The work area's copy follows the repair").

No accepted ADR is replaced. ADR 4, 6, 7, 8, and 9 hold as the proposal's "Rules this change touches" explains.

## Candidate ADRs

- **Locate a recipe's parts by what the page submits, chosen on the live page.** Labels and accessible names, proven unique on saved pages, lost. Stages 10 and 11 propose markers and parts by the same order, and every recipe that the studio writes depends on it.
- **A studio edit changes the draft's file in place.** Encoding the whole recipe again lost. Stages 10 to 12 add and remove parts and steps in the same file, and whether they patch or re-encode is decided here.
