# Design

## Context

See proposal.md, Why. As stage 7 left the studio:

- **The guide's host.** `internal/guide`'s `Host` decides which page-script calls to make, checks each reply, and keeps the last accepted reading of the page as a `snapshot`: the interruptions and steps whose `recognize` marker finds exactly one element, and each recognized step's readings. A reading is `null` in the reply when its control does not find exactly one element; the host keeps it as not known. `current()` is the first recognized step whose Done conditions do not all hold. The host reads the page when a document commits and again each second (`Tick`), and discards a reply whole when `parseRead` finds anything that the recipe does not allow. It then shows "The page does not match the guide." and keeps no reason. Readings never return a field's text: `set`, `count`, `date`, `selection` (an option key), and `match` (`equal`, or the missing items of a list).
- **The studio's mode of the host.** `host_studio.go`, tagged `studio`, adds `NoRelay`, `Reload`, `NextAction` (the index of the current step when the guide would offer its next action now, or -1), and `OnOrigin`. `host_unstudio.go` holds the untagged stubs of the hooks that the shared host calls.
- **The page script's matcher.** `internal/guide/script/matcher.js` defines `guideMatcher.find`, which both the guide's page script and the studio's page calls load. It finds only rendered elements, only inside an open modal dialog when one is open, and marks a scoped result as ambiguous when the scope does not find exactly one element.
- **The studio's page calls.** `internal/studio/page.go` builds one call body from the matcher, `listen.js`, `decoded.js`, and `capture.js`. `Window.Run` runs it in the guide's content world on any page of the recipe's origin. `capture.js`'s `guideStudioPage` serves `collect`, `pick`, `take`, `capture`, and `cancel`. It collects personal values with the site's scrub rules before every call but `pick` and `cancel`, and scrubs text with the session's values. Marking outlines the hovered element with a `data-guide-studio="pick"` box in the page's document, which a capture leaves out.
- **The work.** `internal/studio`'s `workWindow` holds the open work's recipe and its `workView`, which `studio.work` returns. A written guide's file is polled every 500 milliseconds through the `after` function of `NewControls`, and `Window.PanelChanged` tells the left column to ask `studio.work` again. `studio.Window` has `Run`, `Reload`, `PanelChanged`, `DocumentRevision`, `Address`, `Closed`, and `Close`; the tests of `internal/studio` use `fakeWindow` in `work_test.go`.
- **The work screen.** In order: the last action's result, the notices, **What is left**, **Outline**, **Recipe file**, and **Flow**. Interface tests in `test/studio-shell.test.js` run the left column in Playwright's WebKit at 400 by 600 points with a stub router, and write screenshots where `STUDIO_SCREENSHOTS` names a directory.
- **Recipes as written.** The recipes of `testdata/guide-pages/` locate parts by label and by role and text, which predate D17. GitHub's pages, as `design/guide-studio/roadmap.md` records, locate fields best by `name` within their form. The recipe format already holds each of D17's locators: `named` scoped `within` a form, or `css` for a `name` and value, a link target, a form's action, an id, or a test id.

## Goals / Non-Goals

**Goals:**

- On any page of the open site, the panel says what the guide sees there, part by part, in the page's words, from the guide's own host and matcher.
- A part that does not match says what the guide looked for, in words, and how many elements it found, and the page outlines them.
- The author plays a guide in order. The panel names the step that the play expects, tells a page in between from a broken step without calling either a failure, and names a step that the guide passed over.
- What only the recipe file can express is described and verified, so that a construct that the panel will never edit is still visible.

**Non-Goals:**

- Repair. Stage 9 adds **Point at it**. Here the panel tells the author to change the locator in the recipe file and press **Take in**. Between steps this advice sits under a disclosure.
- Choosing a locator. Stage 9 chooses one by D17 from a pick. Here the panel only describes the locators that the recipe holds, in D17's terms.
- A record of a play. The play lives in memory for the open site. Stage 15 keeps a run's verdicts in the store; stage 17 writes them to the status file.
- Verified steps. Stage 12. A step that passes in a play is not marked verified.

## Decisions

### Two pull requests under one change

1. **The panel reads the page.** Task groups 1 to 2: the archive of stage 7, `Seen` and the discard reasons, the page call, locators and readings in words, the page report with the next action, the page watch, and **What the guide sees on this page** in the panel.
2. **The author plays the guide.** Task groups 3 to 4: the play, its actions and marks, the expected step's marker on any page, the documentation, the visual review, and the owner's demo.

Each pull request leaves the studio working end to end, and the first is useful alone: it already names what does not match on the page in the window. The change is archived after the second merges, as the first task of the next stage.

Alternative: the engine for both in the first pull request and the interface for both in the second. Lost: the first would add `studio.work` fields that nothing shows, and its review could not judge the words that the author reads.

### Stage 7 is archived first

`add-studio-drafts-that-last` has every task done. Task 1.1 archives it before anything else, as stage 7 archived stage 5: it judges that change's two candidate ADRs by the bar under "Decision records" in `AGENTS.md`, writes an ADR only for one that clears it, runs `openspec archive add-studio-drafts-that-last --yes`, and commits; a following commit deletes the archived directory. This change's spec delta modifies only "The scaffold submits nothing on the provider", which stage 7 does not touch.

### The page report runs whenever steps run; the play adds the expectation

The page report is on for any open draft or guide whose recipe runs a step, with or without a play. It answers "what does the guide see here", which the author needs while taking a file in or reading a page, not only while playing. The play adds one thing on top: the step that the author expects next, and what the steps before it did.

Alternative: report only during a play. Lost: the author would press **Play** only to learn why the strip shows no step, and the play's place would then mean nothing.

### The verdicts come from the guide's host; the page call only counts and names

Every judgment in the panel is the guide's own: which steps the page shows, which is current, what each reading holds, and whether each condition holds. The studio takes them from the host that runs the strip. The page call adds only what the host does not keep: how many elements each locator finds, and what the page calls them.

`internal/guide/seen_studio.go`, tagged `studio`, adds:

```go
// Seen returns what the guide read on the loaded page, for the studio's
// panel. It holds no field's text and no token.
func (h *Host) Seen() Seen

type Seen struct {
	Reads     uint64              // rises with each reply that the host takes or discards
	Place     string              // "loading", "outside", "elsewhere", or "page"
	Discarded *Discard            // why the last reply was discarded, when it was
	Lang      string              // the page's language, as the last reply named it
	Supported bool                // the recipe lists that language
	States    []string            // the interruptions whose marker the page shows
	Steps     map[string]StepSeen // the steps whose marker the page shows once
	Current   int                 // the current step's index, or -1
	Offers    bool                // the guide would offer the current step's next action now
}

type StepSeen struct {
	Done      bool
	Readings  map[string]ReadingSeen
	DoneHolds []bool // one per Done condition, in the recipe's order
	WhenHolds []bool // one per condition of the next action
}

type ReadingSeen struct {
	Known     bool // false when its control did not find exactly one element
	Set       bool
	Count     int
	Date      string // YYYY-MM-DD
	Selection string // an option key of the recipe, or ""
	Equal     bool
	Missing   []string
}

type Discard struct {
	Reason  int    // one of the reasons below
	Step    string // the step's id, where the reason concerns one
	Reading string // a checked reading key when the value is of the wrong kind
}
```

- `Seen` copies under the host's lock what `current`, `done`, `holds`, and `NextAction` already compute. It adds no rule.
- `parseRead`, in the untagged `reply.go`, returns a reason beside its result: `discardShape` (not the reply's JSON shape, or an unknown member), `discardLanguage`, `discardState` (an interruption that the recipe lacks, or one named twice), `discardStep` (a step that the recipe lacks), `discardReading` (a reading that its step lacks), and `discardValue` (a value that is not of its reading's kind). `Result` adds `discardFailed` when the call failed in the page. These are integers; the untagged host passes them to `noteRead`, a hook that `host_unstudio.go` stubs and `host_studio.go` keeps with `Reads`. The configuration app's behavior, strip, and failures stay as they are.
- `app/webkit`'s tagged `guide_studio_darwin.go` adds `GuideWindow.Seen()`, which returns `w.host.Seen()`.
- `studio.Window`, declared in the untagged `work.go`, stays as it is, so that `internal/studio` still builds without the tag. A tagged file of `internal/studio` declares `pageWindow`: `Window` plus `Seen() guide.Seen`. The tagged opener's windows and `fakeWindow` satisfy it, and the page watch, which tagged code passes to `show` as stage 7's file poll is passed, asserts it. The inspect call, the words, the page report, the watch, and the play are all in tagged files of `internal/studio`.
- The signed-build test's markers gain `guide.(*Host).Seen`.

Alternatives:

- **The studio's own reading of the page**, a second engine that walks the recipe in the page call. Lost: two engines would disagree on what a step is, and the panel would report the studio's judgment, not the guide's that the user runs.
- **Reasons as text in the untagged host.** Lost: the signed app would carry studio-only text, against D10.

### The page call counts and names in the page, and scrubs the names there

`capture.js`'s `guideStudioPage` gains the call `inspect`. It skips the pass of the site's scrub rules that collects personal values, so that a call each second costs no such pass, and scrubs with the session's values that its input carries, after the patterns for them are built. Its input:

```json
{
  "call": "inspect",
  "origin": "https://SITE",
  "personal": [{"kind": "login", "value": "…", "placeholder": "login-placeholder"}],
  "probes": [{"id": "p1", "matcher": {"named": "user_programmatic_access[name]"}, "words": true}],
  "outline": ["p7"]
}
```

`personal` is the session's personal values for the site, as a capture gets them. For each probe, the call runs `guideMatcher.find(matcher)` and answers:

```json
{"page": "ok", "probes": {"p1": {"count": 1, "ambiguous": false, "words": [{"role": "textbox", "name": "Token name", "hidden": []}]}}}
```

- `count` is the number of elements found, at most 100. `ambiguous` is the matcher's own flag for a scope that does not find exactly one element.
- `words` lists, for at most the first three elements found, the element's `role` and `accessibleName` from `guideMatcher`, each name normalized and scrubbed with the capture's `scrub` and the session's values, then cut to 80 characters. A probe with `words: false` gets none. The studio sends `words: false` for the token field. A second probe that finds the same element also gets no name for it.
- A probe with `whole: true` searches as the capture's `collectRules` does: a CSS locator without a scope over the whole document, unrendered elements included, and any other locator with `find(…, {all: true})`. The studio sends it for each scrub rule's control, which often names an unrendered element such as a `meta` tag.
- `accessibleName` reads a label, `aria-label`, `aria-labelledby`, a legend, an image's `alt`, a button input's label, or the text of an element whose role takes its name from its content. It never reads a text field's value. The studio also withholds a button input's value-based label if the control is credential-bearing or was a password field, and withholds an option's name when the capture would protect its value.
- For each probe that `outline` names, the call draws a box around each element found, at most ten in all, with `pointer-events:none` so the author's click reaches the element under it. A box for an element inside an open modal dialog is hosted in that dialog, because a modal dialog sits in the browser's top layer above every other element of the page; any other box is hosted on the root element. Its `data-guide-studio="play"` host has no client rect and keeps the box in a shadow root. The studio detaches the hosts while the guide script runs and while the capture or collect looks up scrub rules, so a host cannot change a structural selector such as `:last-child`. Each box stays on its element when the page scrolls. The call first removes every box that it drew before. An `outline` of `[]` removes them all. A capture leaves out every `data-guide-studio` element, as it does today.
- On a page outside the origin, `Window.Run` refuses the call, and the studio reports the page as on another site.

Go checks each name of the reply with `inspectText` in its `contentField` mode and the session's personal values, as it checks a capture's fields. A name with a finding is replaced with "(hidden)". When the page scrub replaces a session value in a name, its reply keeps the scrubbed placeholder and identifies the kind of value it replaced. The panel keeps the recipe's label as the row title and hides the whole page name, with a secondary line that says, for example, "Page name (hidden: login)" or "Page name (hidden: name)". It never shows the placeholder. A role outside the set that the studio has words for is shown as "element". The reply is parsed strictly; a reply that does not parse leaves the parts without counts, and the panel says "The studio could not read this page." with no failure of the guide.

Alternatives:

- **Raw names to Go, scrubbed there.** Lost: [ADR 8](../../../docs/architecture/0008-scrub-captured-pages-before-they-leave-webkit.md) puts the scrub in the page so that a value never leaves WebKit unscrubbed; a name is a small piece of the page and follows the same rule.
- **A separate call body for `inspect`.** Lost: it needs the capture's scrub and its personal-value patterns, which live in `capture.js`; a second body would copy them.
- **Outlines in an overlay outside the page, drawn by the native view.** Lost: the native view does not know where the page's elements are without a page call anyway, and marking already draws in the page's document.

### Which locators the studio probes

After each read of the host, the studio sends one `inspect` with:

- each interruption's marker, and each step's marker, so that a step's marker on any page of the origin, off the routes included, has a count;
- for the shown step (see "The page report"), each distinct locator of its fills, readings, next action, token field, and the scope of each scoped locator;
- with a play running, each distinct locator of the expected step when it differs from the shown step;
- `outline`: the next action's locator when `Seen.Offers` is set, and the shown step's locators that the guide requires to find one element. The latter carry `outlineMany`, so they draw boxes only when the same call sees more than one match or an ambiguous scope. There is no second call to draw the boxes.

Locators are distinct by their JSON and whole-page mode. A recipe has a few dozen at most. Token locators and both recipe and site scrub-rule controls are probed without words. Other probes cannot read a protected text source, including through a label reference, or use a protected attribute that supplies a name. A scrub-rule control can contain a newly rendered value that the session has not collected yet. An attribute such as a form's action does not hide its public button labels. Only the recipe's own scrub rules get rows.

### The page watch

`internal/studio` runs a page watch for each open draft or guide, in its own goroutine, which ends when the work closes, as the file poll of stage 7 does. Every 500 milliseconds, through `after`, it reads `Seen()`, `Address()`, and `DocumentRevision()`. When `Reads`, the address, or the revision changed since its last inspect, or the recipe or the play changed, it sends one `inspect`, with at most one in flight. Each call in flight belongs to the address and revision that it was sent for. WebKit need not deliver the result of a call whose document is replaced, as `markResult` in `actions.go` already allows for, so when the address or the revision changes, the watch forgets the call in flight, ignores its reply if one comes, and sends a new one. From the reply it builds the page report and the play's view. When either differs from what `studio.work` last returned, it stores them and calls `PanelChanged()`.

During a play the host also queues the recognized step IDs and their Done results. The watch takes this evidence in read order, so a navigation between polls does not turn a visited step into a passed-over step. A recipe change takes the pending reads for the outgoing recipe before replacing it; a late read for a replaced recipe cannot change progress. The queue keeps neither page values nor a saved page. A late inspection of an earlier step on the same document does not replace the parts of the newly shown step.

While no step runs, the watch sends no call. On a page outside the origin it sends none, and the report says that the page is on another site.

The page drops inspections waiting for document readiness when a recipe reload clears the old outlines. A collect or another page action waiting for a reply stops waiting when its document changes or closes, so a dropped reply cannot prevent a later inspect.

Alternatives:

- **A hook that the host calls after each read.** Lost: it would call into the studio from inside the host's result handling, under or beside its lock, and add a callback to a shared path; a poll of a copied view follows the stage 7 file poll and its test clock.
- **The left column polls `studio.work`.** Lost: stage 7 rejected it; a change would show late, and an unchanged page would cost a redraw.

### Locators in words

`internal/studio` describes each `guide.Matcher` by D17's shapes, in D17's order:

| Locator | Words |
| --- | --- |
| `named: N` | the field named `N` |
| `named: N` within `css: form[action="A"]` | the field named `N` in the form that posts to A |
| `css: [name="N"][value="V"]`, optionally after `input` | the choice `V` of the group named `N` |
| `css: #ID` | the element with id `ID` |
| `css: [data-testid="T"]`, `[data-test-id="T"]`, or `[data-test="T"]` | the element with test id `T` |
| `css: a[href="P"]` or `[href="P"]` | the link to P |
| `css: a[href^="P"]` | a link whose target starts with P |
| `css: form[action="A"]` | the form that posts to A |
| `css: form[action^="A"]` | the form whose action starts with A |
| `label: L` | the field labelled “L” |
| `role: R, text: T` | the R “T”, with R in words: the heading “Name and expiry”, the button “Generate token” |
| `css` of any other shape | the elements that the CSS selector `S` finds, written by hand |
| any locator with `within` | its words, then "inside" and the scope's words |

The shapes are matched whole with fixed patterns; quotes may be single or double. A role without words, such as `menuitemradio`, shows as "the element with role menuitemradio “T”".

Two notes follow a locator's words:

- **It names one account or token.** A link target or a form action whose path holds an all-digit segment, whether matched exactly or by a prefix that reaches past the number; or an id, a test id, a `name`, or a value that holds a run of four or more digits as a whole part between `/`, `_`, `-`, `.`, `:`, `[`, or `]`: "This locator names one account or token by its number. Match the part before the number in the recipe file." A prefix that stops before the number is not noted. D17 keeps no such id in a locator.
- **It holds a value of your session.** A locator whose text holds a personal value of the session, by the same check as the recipe file's: "This locator holds a value of your session." The recipe check refuses such a draft on **Write out** and **Take in**; a written guide opened from `guides/` has not passed through either.

Alternative: show the locator's JSON. Lost: the requirement keeps the author from reading a locator, and D17's shapes each have a plain meaning.

### Readings and wants in words

A part's reading comes from `Seen`, its want from the step's Done conditions on that reading, with the studio's test values:

| Reading | Read as |
| --- | --- |
| not known | no reading shown |
| `set` | set, or not set |
| `count` | the number, or none |
| `date` | the date, YYYY-MM-DD |
| `selection` | the option's label in the recipe, or no recognized option |
| `match` of a text | the value that the guide wants, or a blank or different value |
| `match` of a list | all of them, or missing and the items |

| Condition | Wants |
| --- | --- |
| `set` | set |
| `equals` with an app value | the test value, such as “guide-studio test 2026-12-21”, or its option's label |
| `equals` with a fixed value | the value, or its option's label |
| `includesAll` | all of the items |
| `atLeast` | at least the number |
| `before` | before the date that the days give |
| any with `not` | "not", then its words |

A part is **as wanted** when every Done condition on its reading holds, and **differs** otherwise; a reading with no Done condition is listed with what was read and no want. A text field's value never appears: a text `match` says only whether it is the value that the guide wants.

### The page report

`studio.work` gains `page` while a draft or guide whose steps run is open. It also sends a `pagePath` without its query or fragment. The current path is hidden if it contains sensitive text or a known personal value. The report's status comes from `Seen`:

| Condition | First line |
| --- | --- |
| no reply yet | Reading the page… |
| another origin | This page is on another site. The guide reads nothing here. |
| the origin, off the routes | This page is not on the guide's routes. |
| a discarded reply | The guide discarded the page's reply: REASON |
| no declared language | The page did not say what language it uses. |
| an unlisted language | This page is in LANGUAGE, which the recipe does not support. If there is no display name: The recipe does not support this page’s language. |
| an interruption shows | This page is the interruption “LABEL”. |
| a current step | The guide above the page shows step N “LABEL”. |
| recognized steps, all done | Step N “LABEL” is done on this page. (N is the last recognized step) |
| no step | The guide above the page shows no open step. |

The reasons, with the step's number from 1 where the reason concerns a specific step:

| Reason | Text |
| --- | --- |
| `discardShape` | The reply is not in the form that the guide reads. |
| `discardFailed` | The page script failed on this page. |
| `discardLanguage` | The page did not report a valid language. |
| `discardState` | The reply names an interruption that the recipe lacks, or one twice. |
| `discardStep` | The reply names a step that the recipe lacks. |
| `discardReading` | The page reported a check that step N does not define. |
| `discardValue` | The page reported a value of the wrong type for a check in step N. |

Reading keys do not appear in the diagnostic.

The **shown step** is the current step, or, when every recognized step is done, the last recognized one. For it, `page.parts` lists one row per distinct locator of the step, in this order: the marker, the fills in the recipe's order, the readings that no fill names, what the page adds, the next action, and the token field. Each row has:

- `name`: the element's name in the page's words when exactly one is found, without a trailing ` *`. Otherwise use the part's recipe label or describe the reading's locator. A shared row lists other recipe labels, when present.
- `kind`: field, menu, list, choice, checkbox, button, link, heading, group, form, or element, from the found element's role, else from the part.
- `roles`: the jobs of the row, such as **Marker**, **Fills**, **Reads**, and **Next**.
- `found`: the count, with the scope's count when a scope does not find exactly one.
- `read` and `wants` in words, as above.
- `verdict`: `ok` (found as the guide requires, and as wanted or read only), `differs`, `none`, or `many`.
- Whether a count is a failure follows what the guide requires of the locator. A marker, a fill's control, a reading of a single value (`set`, `date`, `selection`, or a text `match`), the next action, and the token field must find exactly one element: 0 is `none`, and more than one is `many`. A `count` reading and a list `match` take any number: the number is what the guide reads, and the row is judged only by its Done conditions from `Seen`. A scrub rule's control, probed whole, is listed as found or not found on this page, never as a failure, because a rule applies only on the pages that hold its value.
- `lookedFor`: what failed to match and the next action. “To fix it, change this locator in the recipe file, then press Take in.”
- `notes`: the locator's notes, and each construct that only the file edits (see below).

When `Seen.Offers` is set, the **next action** row names the action and gives its match count when available. The studio draws dashed outlines around the matches. A count other than one adds “The guide needs exactly one match for this action.” When the guide would not offer it yet, the row says when it will: after the step's fields are done, only when its conditions hold, or only after a fill.

The **token field** row gives the count only, and says "The studio reads no token." If the count is wrong, it names the token field generically rather than exposing its locator's label.

### What only the file edits

Each of these is described on the row it belongs to, with “To change this, edit the recipe file, then press Take in.” The panel verifies it on the page as it does the rest of the row:

| Construct | Words | Verified by |
| --- | --- | --- |
| a scoped locator | the scope's words after "inside" | the scope's count |
| a CSS selector of another shape | "hand-written CSS selector", with the selector | its count |
| a date fill with an option | "chooses OPTION, then types the date" | its control's count |
| a next action with conditions | "The guide offers this action only if" and each check with its locator in words | each condition's result from `WhenHolds` |
| a next action after a fill | "The guide offers this action only after it fills a field on this page." | — |
| what the page adds | "the page adds LABEL by itself" | whether its reading is set |
| a Done condition on a fixed value or a count | its words, as in the table above | its result from `DoneHolds` |
| a preset | "The guide can set this field from P in the opening address." | — |
| a scrub rule's pattern | under the step, "scrub rule N collects KIND from LOCATOR with a pattern" | its control's count, probed with the step's locators |

A construct that cannot be verified on the page says so in its words, and no verdict is shown for it.

### The play

`studio.play.start` starts a play of the open work, or starts it over; `studio.play.end` ends it. Both answer the new `studio.work`. A play needs an open draft or guide whose steps run; otherwise `studio.play.start` refuses with "No step of this guide runs yet." or, with nothing open, "Open a draft or a guide first."

A play is kept on the `workWindow`, in memory:

- `passed` and `passedOver`: step IDs. The panel numbers them by the current outline.
- `seen`: the step ids whose marker the play has seen the page show, in any read.
- `expected`: the index of the first step that is neither passed nor passed over; equal to the number of steps when every step is.

After each accepted read on a guide page, with no interruption showing and a supported language, the studio adds the recognized steps to `seen` and advances from `expected`:

1. A step that the page shows and whose Done holds is **passed**.
2. A step that the page shows and whose Done does not hold stops the walk: it is the step that the page shows for the play.
3. A step that the page does not show, while the page shows a later step, is **passed** when it is in `seen`: the page showed it before, and the author moved on. It is **passed over** when it is not in `seen`: the guide showed a later step, and the play never saw this one's marker.
4. A step that the page does not show, with no later step shown, stops the walk.

A read that shows only steps before `expected` leaves progress where it is. The panel lists the shown step's parts and says if a step that passed earlier is open again. A recipe change keeps progress by step ID and drops IDs removed from the recipe. On **Take in**, changing a passed step's marker, fills, readings, Done conditions, or next action clears that step's pass. A label or by-hand sentence alone keeps it. The play recomputes `expected` among runnable steps. A later page does not pass over the edited step before the play sees it again. The page report numbers runnable steps like the guide above the page. **Outline** still lists every step in recipe order. A play ends when the author ends it, starts it again, or closes the open site session. Navigation, including a sign-in redirect to another origin within the session, keeps the play. No read outside the guide's origin changes its progress.

`studio.work` gains `play` while one runs:

| Field | Meaning |
| --- | --- |
| `expects` | the expected step's number from 1, or 0 when every step passed or was passed over |
| `shown` | true when the page shows the expected step |
| `between` | true on a page between steps or off the routes |
| `steps` | one entry per step of the outline: `passed`, `passedOver`, `expected`, or empty |
| `passedOver` | each step passed over on the current document: its number, label, marker, and count here |
| `marker` | between steps or off the routes: the expected marker's words, count, and repair advice |

The panel's play line:

| Condition | Line |
| --- | --- |
| the page shows the expected step | The play expects step N “LABEL”. This page shows it. |
| it recognizes the expected marker but shows an earlier step | The play expects step N “LABEL”. Finish the earlier step on this page first. |
| a page between steps with no marker match | The play expects step N “LABEL”. Go on to the page that shows it. |
| multiple marker matches, or a page off the routes | The play expects step N “LABEL”, with the diagnosis visible below. |
| a step passed over | Passed over step N “LABEL”: its marker was not found. |
| every step passed | The play has seen every step pass. |
| every runnable step passed, with incomplete steps in the outline | The play has seen every runnable step pass. |
| no step remains expected and at least one was passed over | The play reached the end of the guide. |

Between steps, **If this page should show it** holds the marker count and repair advice. The disclosure starts closed except for multiple matches or a page off the routes. In those cases, the open diagnosis gives the marker count and the recipe change to make instead of telling the author to go on. **What is left** is unchanged.

If an earlier step becomes incomplete again while the expected marker is visible, keep the play's expectation and the guide's report for the earlier step. The latter tells the author why the strip returned there.

Alternatives:

- **A step passes only when its Done is seen holding.** Lost: a step with no Done condition, which stays open while the page shows it, would never pass, and a step whose fields the author set and left within one second would be called passed over.
- **Follow the author back.** When the page shows an earlier step, the play would move its expectation back. Lost: the author goes back to look as often as to redo, and **Play again** starts over in one press.
- **End the play on a recipe change.** Lost: the requirement keeps the play until the author ends it, and an author who repairs a step's locator wants to stay on that step.

### The work screen

The work screen of stage 7 gains, for a draft or a guide whose steps run:

1. **What the guide sees on this page**, after the notices and before **What is left**. Its header holds **Play**, or **Play again** and **End play** while a play runs. It opens with the scrubbed path and a sentence about the report, then the play and the page status. Each row shows its job, name, count, and reading together. Missing matches have no reading. For a reading with several matches that requires one, the row says “Can’t read it: found N”. Notes and repair advice sit below the row. A list of parts folds after 8 under a count.
2. **Outline** rows show "passed earlier", "passed over", or "expected" beside the label, never only a color.

During a play, **Take in** brings the report to the top so the author sees the new result beside the guide above the page. With no step that runs, the page report is absent, and **What is left** says why, as in stage 7. The report never repeats a failure that **What is left** lists. **Capture and mark** holds the address and the existing capture and mark controls.

| Action | Body | Answer |
| --- | --- | --- |
| `studio.work` | none | as in stage 7, plus `page` (`line`, `parts`, and `discarded` when a reply was discarded) and `play` (above) |
| `studio.play.start` | none | the new `studio.work` |
| `studio.play.end` | none | the new `studio.work` |

The new fixed texts are those of the tables above, and:

| Refusal | Text |
| --- | --- |
| No step runs | No step of this guide runs yet. |
| Nothing open that has a recipe | Open a draft or a guide first. (stage 7's text) |

### The stage is proven by tests and a demo

| Claim | Proof |
| --- | --- |
| `Seen` is the host's own view, and the app is unchanged. | Tagged Go tests of `internal/guide` with recorded replies: `Seen` agrees with `Strip` and `Steps` on the current step, each reading, each condition, and `Offers`; each discarded reply gives its reason, step, and reading. The untagged tests pass unchanged. The signed-build test finds no `guide.(*Host).Seen` in the app. |
| The page call counts as the guide counts, and keeps values in the page. | Tagged page tests in `app/webkit` on `testdata/guide-pages/`: counts agree with the guide's recognition on `form.json`, `cases/two` (two controls), `cases/shared` (a scope), and a modal on `cases/menus`; no text field's value appears in a reply; the token field gets no words; a name that holds a marked login arrives scrubbed; outlines appear, are replaced, and are removed; a capture after an `inspect` holds no outline; the page world finds no handler. |
| Locators and readings read in words. | Go table tests of every shape above, the two notes, and every reading and condition kind. |
| The page report is right on each kind of page. | Go tests with `fakeWindow`, a scripted `Seen`, and scripted replies: each first line, each verdict, the shown step when all are done, the next action outlined only when offered, the token row without words, a name with a finding hidden, each construct described. |
| The panel follows the page. | Go tests with a test clock: a new read gives one `inspect` and one `PanelChanged`; an unchanged view gives none; one `inspect` at a time; the watch ends with the work. A tagged page test runs the real router and opener on `form.json`: the panel lists the name step's parts as found and as wanted; after the file's name field is relabelled “Token title” and the file is taken in, the row says that the field labelled “Token title” was not found. |
| The play follows the author. | Go tests of the walk: each scenario of the spec, the earlier step shown, a recipe change kept by id, end and start over, and leaving the site. A tagged page test on `wizard.json`: after the first step passes and the author's click moves the page, the play expects the second step and lists its parts. |
| The interface. | Interface tests in Playwright's WebKit with a stub router, with screenshots for the visual review. |

**The visual review.** Before any owner look, render the panel states at 400 by 600 points from the interface tests with `STUDIO_SCREENSHOTS` set. Set `STUDIO_WINDOW_SCREENSHOTS` and run `TestStudioPlayVisualWalk` to render the panel and guide together in the native window, from signed out through **Take in**, completion, restart, and end. Also render `tokens/new` with an `inspect` outline and `cases/menus` with the outline on Generate token in the open confirmation dialog, at 1000 by 700 in Playwright's WebKit. Apply [docs/ui-review.md](../../../docs/ui-review.md), fix findings, render again, and attach the final images to the pull request.

**The owner's demo** holds only what tests cannot prove. Every other check above, and `git status --porcelain` before and after, is run by an agent. The demo creates no token.

1. Run `go run -tags studio ./cmd/guide-studio`. Explore `https://github.com/`, start a guide named `demo-play`, and press **Write out**. An agent replaces `.studio/handoff/github.com/demo-play/recipe.json` with a draft of GitHub's fine-grained token form whose fields are located by D17, and the owner presses **Take in**.
2. Press **Play**, sign in, and walk to the new fine-grained token form. Judge whether the lines on the pages in between and the rows on the form read clearly in GitHub's words. *Needs the owner: a live sign-in with the owner's own account, and GitHub's real page words, which no hand-made page holds.*
3. An agent changes the token-name fill and reading locators in the work area's file so they no longer match. The marker and step ID stay unchanged. Press **Take in** and judge whether the report says what the guide could not find and what to do next. *Needs the owner: a judgment of look and feel on the live page. The tests already prove the behavior.*
4. Leave the form without pressing **Generate token**. Afterwards an agent removes `STUDIO/drafts/github.com/demo-play/` once the owner agrees.

### Architecture model

No element or relationship changes. The studio already acts on the page through the open guide; the page call is one more of those calls.

## Risks / Trade-offs

- **An `inspect` each second on a guide page.** It runs a few dozen `find` calls, as the guide's own read does each second, and draws at most ten boxes. → One in flight at a time; none on a page off the origin or while no step runs.
- **The page report and the host's read are a moment apart.** A count can describe a page one read later than `Seen`. → Each read triggers its own `inspect`, so a disagreement lasts one read; the guide's decision always comes from `Seen`.
- **A page sees the outline boxes.** They are elements of its document. → They hold only a style and the studio's attribute, no handler and no value; marking already draws one. The provider's page still finds no handler of the studio.
- **A name from the page can hold a value that the session does not know.** → It is scrubbed in the page with the capture's rules, checked in Go, kept in memory only, and shown only in the author's own panel.
- **"Passed over" for a step that sits on a page the author skipped.** → It is a line, not a failure, and names the marker that was not found; stage 20 adds steps that are meant to be passed over.
- **A recipe of label and role locators.** The panel describes them as text locators, which D17 puts last. → Stage 9 re-points them by D17; stage 8 only describes.

## Migration Plan

None. No file changes shape, and nothing is stored.

## Open Questions

None. No accepted ADR is replaced: ADR 4, ADR 7, and ADR 8 hold as the proposal's "Rules this change touches" explains.

## Candidate ADRs

- **The studio judges a page with the guide's own host and matcher; its page call only counts and names.** A second engine in the studio lost; stages 12 and 15 build verification and test runs on the same view.
