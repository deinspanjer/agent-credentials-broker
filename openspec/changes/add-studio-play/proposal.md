# Proposal

## Why

An author who repairs or writes a guide plays it on the provider's live site and needs to know, on each page, what the guide sees there. Today the studio runs the guide, but the left column only shows the address, the outline, and the recipe's failures. The strip shows the current step, or "The page shows no open step of the guide", and nothing says why. When a provider renames a field, the author sees that a step no longer fills, but not which part stopped matching, what the guide looked for, or how many elements it found. When the guide shows no step, the author cannot tell a page between steps from a step whose marker broke. When the host discards the page's reply, the strip says only "The page does not match the guide."

Stage 8 of the [Guide studio roadmap](../../../design/guide-studio/roadmap.md#stage-8-play-a-guide) adds the play. The panel reports what the guide sees on the page in the window, part by part and in the page's words. The author presses **Play**, and the studio keeps for the open site the steps that it has seen pass and the step that it expects next. On a page that does not show that step, the panel says so without reporting a failure. Where a part no longer matches, the panel says what the guide looked for and how many elements it found, and outlines them on the page. Repair by pointing follows in stage 9. Until then the panel says that the part's locator is changed in the recipe file, which stage 7 lets the author write out and take back in.

## What Changes

- **The guide's own view of the page.** The guide's host gains, in a file that only the studio's build compiles, `Seen`: the place of the loaded page, the interruptions and steps whose markers the page shows, each step's readings and whether each of its Done and next-action conditions holds, the current step, whether the guide would offer the next action now, and why the last reply was discarded. The host already computes all of this for the strip; `Seen` only exposes it. No field's text and no token is part of it.
- **The reason for a discarded reply.** The host's check of a read reply returns which rule the reply broke, beside the step and the reading that it concerns. The configuration app discards a reply as it does today and shows the same strip. Only the studio's build holds the words for each reason.
- **Counts and words from the page.** A new call of the studio's page script finds each locator that the studio asks about, with the guide's own matcher code. It returns how many elements each locator finds and, for up to three of them, their role and accessible name in the page's words. The page script scrubs each name before the reply leaves the page, as a capture is scrubbed. Go checks each name again with the session's personal values and hides any name that holds a value. The call never returns a field's value, and returns no words for the token field. It outlines the elements that the studio asks it to outline, and removes the outlines that it drew before.
- **The page report.** For a draft or a guide whose steps run, the work screen gains **This page**. It names the step that the guide shows, or says that the guide shows none and why: loading, another site, off the guide's routes, an interruption, a language that the recipe does not list, or a discarded reply with its reason. For the shown step it lists one row per element that the step locates: the marker, each field, each reading, what the page adds by itself, the next action, and the token field. Each row names the element by what the page shows. It says whether the guide finds the element, what the guide reads from it, and whether that is as the guide wants. A row whose element is not found, or found more than once, says in words what the guide looked for and how many it found, and that the locator is changed in the recipe file. The panel refreshes after each read of the guide's host.
- **Locators in words.** Each locator is described by the shapes of D17: a field by its `name` within its form, a choice by its group's `name` and its value, an element by its id or test id, a link by its target, a form by its action, and a label or text last. A CSS selector of another shape is described as written by hand. A link target or a form action that ends in an all-digit segment, matched exactly, is noted as naming one account or token. A locator that holds a personal value of the session is noted too.
- **What only the file edits.** A locator scoped to another element, a CSS selector written by hand, a fill that first chooses an option to show a date field, a next action offered under a condition or only after a fill, what the page adds by itself, a Done condition other than the page showing the app's value, a preset of the opening address, and a scrub rule's pattern are each described in words on the row they belong to. Each is verified on the page as any other part, and the row says that it is edited in the recipe file.
- **The next action.** Where the guide would offer a next action, the panel names the one element that the configuration app's guide would click, says how many elements match it, and outlines them on the page. The studio still presses nothing.
- **The play.** **Play** starts a play of the open draft or guide; **Play again** starts it over; **End play** ends it. A play keeps, for the open site, the steps that it has seen pass and the step that it expects next. It moves on as the author clicks through the provider's pages. A step that the guide passes over to show a later one, because the play never saw its marker, is named as passed over. On a page that does not show the expected step, the panel says so without a failure, and shows what that step's marker looked for and how many elements it found here. The play lasts until the author ends it, starts it again, or leaves the site. A recipe that changes on **Take in** or on disk keeps the play's place. The outline marks each step as passed, passed over, or expected.

Not in this change: pointing at an element to repair a part or a marker, and saying that this page should show the expected step (stage 9); the question about an unknown page (stage 10); verifying a step (stage 12); the signed-in signal (stage 13); a walk in which the studio fills each step (stage 15); keeping a play's verdicts in the store (stage 15); the status file for another program (stage 17).

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `guide-studio`: the page report in the page's words, the reason for a discarded reply, locators and constructs described in words, the next action outlined, and the play with the step it expects. "The scaffold submits nothing on the provider" gains the outline of the element that the guide's next action would click.

## Rules this change touches

- **No secret at rest** (`AGENTS.md`). Kept. The play and the page report live in the studio's memory for the open site, and nothing of them is written to a file. The page call returns counts, roles, and names, and never a field's value. It returns no words for the token field, which the studio still never reads. Each name is scrubbed in the page and checked again in Go before it reaches the panel.
- **Fixed error text** (`AGENTS.md`). Kept. Each reason for a discarded reply is a fixed text; its location holds a step's number and a reading's name, which are keys of the recipe, never a value of the page.
- **The signed app links no studio code** ([ADR 4](../../../docs/architecture/0004-compile-development-isolation-in-with-a-build-tag-not-a-runtime-switch.md)). Kept. `Seen` and the words for each reason are in tagged files of `internal/guide`. The untagged host gains only a reason code beside its check, which the configuration app ignores. The signed-build test gains `guide.(*Host).Seen` as a marker.
- **One window; tools act on the page through the open guide** ([ADR 7](../../../docs/architecture/0007-host-the-guide-studio-and-a-fresh-guide-for-each-open-in-one-window.md)). Kept. The page call runs in the guide's content world through the open guide's window, as capture and marking do. Its outlines are elements of the page's document, marked as the studio's, like the outline that marking draws today. They carry no handler, and the provider's page still finds no message handler of the studio.
- **Scrub before data leaves WebKit, check in Go** ([ADR 8](../../../docs/architecture/0008-scrub-captured-pages-before-they-leave-webkit.md)). Kept and applied to the page's words. ADR 8 decides this for captures. This change sends short names of single elements, never a page, and follows the same order: the page script scrubs each name with the capture's rules and the session's values, and Go checks it independently. A name with a finding is replaced with a fixed text, never stored.
- **The studio submits nothing on the provider.** Kept. The page call finds, counts, and outlines; it clicks nothing and changes no control. **Fill this step** keeps what stage 3 allows.

## Depends on

- `add-studio-drafts-that-last` (stage 7), whose tasks are done. Task 1.1 archives it.

## Impact

- **Program:** `internal/guide` gains `Seen` and the reason words in tagged files. Its untagged check of a read reply returns a reason code. `internal/studio` gains the page call's input and reply, locators and readings in words, the page report, the play, a page watch that follows each read of the host, `studio.play.start` and `studio.play.end`, and `page` and `play` in `studio.work`. `studio.Window` gains `Seen`. `internal/studio/page/capture.js` gains the `inspect` call. `app/webkit` gains `GuideWindow.Seen` in a tagged file. `cmd/guide-studio`'s interface gains **This page**, **Play**, **Play again**, **End play**, and the play's marks in **Outline**.
- **Configuration app:** no change of behavior. Its host discards the same replies and shows the same strip.
- **Files:** none. Nothing of the play or the page report is written.
- **Credentials:** none of the broker's. The studio reads no token; the page call returns no words for the token field.
- **Who can trigger it:** a developer who runs the studio from a clone. The provider's page cannot call the studio. It can see the outline elements, which hold no value of the session.
- **Documentation:** `docs/reference.md` (`cmd/guide-studio`), `docs/design.md` (the guide studio section), `design/guide-studio/requirements.md`, `design/guide-studio/roadmap.md`, and `design/guide-studio/design-notes.md`. The LikeC4 model does not change.
- **Review:** two pull requests, as design.md describes.
