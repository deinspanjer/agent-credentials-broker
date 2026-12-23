# Guide studio: a roadmap in stages

The guide studio is rebuilt in small stages. Each stage is one OpenSpec change and one pull request that a reviewer reads in one sitting, and each ends with a pass that needs no explaining: automatic checks for the first two stages, which have nothing worth showing yet, and from stage 3 on something that can be shown in two minutes. An early stage delivers little of the final tool; that is intended.

This roadmap names the stages, their order, and what each carries. It is not a spec. Three files work together:

- **This file.** Per stage: the checks or the demo that end it, what it adds, what it leaves as a stub, which requirements and decisions it carries, and what it depends on.
- **[requirements.md](requirements.md).** The wording of every requirement that the planning settled and that still stands, grouped by stage, and a list of the requirements that the owner's model of 2026-12-05 withdrew. Each standing requirement sits under exactly one stage.
- **[design-notes.md](design-notes.md).** The jobs (J1 to J13), the outcomes (R1 to R19), sketches of the screens, and the mechanisms that were thought through. Notes, to be settled per stage.

## How a stage is built

1. Just before a stage is built, it is proposed as its own OpenSpec change, against the code as it then is. Its requirements come from requirements.md; its design settles only that stage's mechanisms, using the notes.
2. The stage is built and tested, and ends with its automatic pass or its demo.
3. Its change is archived, and this roadmap is corrected where building it taught something.

Stage 1 is the change `add-studio-scaffold`, stage 2 is `add-studio-open-guide`, stage 3 is `add-studio-one-window`, stage 4 is `add-studio-capture-pages`, stage 5 is `compile-studio-parts-out-of-app`, stage 7 is `add-studio-drafts-that-last`, stage 8 is `add-studio-play`, and stage 9 is `add-studio-repair`.

**The new studio replaces the old one in stage 1.** There is no time with two studios. From stage 1 until stage 14 the studio cannot author a guide; each stage's entry says what it can do by then. Stage 1 removes each requirement of `add-guide-studio` that the new studio does not meet yet, and requirements.md lists where each returns or what replaces it.

Stages 1 and 2 have no demo. **Demos**, from stage 3 on, use a provider's real site with the presenter's own account, or the hand-made pages of `testdata/guide-pages/` where a stage's test set-up serves them. No demo creates a token before stage 16.

## The owner's model of 2026-12-05

On 2026-12-05, after stage 4 was built, the owner settled how the studio is used. The stages below follow it; "What changed on 2026-12-05" lists what it did to each stage.

- **A user who meets a failure authors a recipe.** The user runs the studio and makes a new recipe that captures the flow that works for them. They keep it for their own users or contribute it back, and the maintainer reviews the recipe. No user hands over pages, sanitized or not. Keeping it for their own users means that the configuration app loads a recipe from outside its bundle (D22), which is a change of its own, outside the stages.
- **Authoring and repair are live.** The author plays the recipe on the provider's live site. The studio says which part that the recipe expects no longer matches. The author points at the new element, or adds a step, and that repairs the recipe. The recipe stores only the locators of the parts that it uses.
- **Locators follow what the page submits.** A form control's `name` is what the provider's backend reads, so it is not translated, and for a single-value control it is unique within its form. A field is located by its `name` within its form. A button or a link is located by its link target, its form's action, or a test id, and by its text only where none of those works. The studio does not design for translated labels as locators, and no saved page has to prove that a locator is unique: the live page does.
  - *Refined in this revision, and confirmed by the owner on 2026-12-05 (D17):* radios and checkboxes of one group share one `name`, and a provider's own widget often carries its `name` on a hidden input, which the guide's matchers do not see. So a choice in a group is located by `[name=…][value=…]` or by the group's container, and a widget by a stable id or test id of its container. A step's marker follows the same order: the step's form by its action, a test id, or a field `name` that only that page has, and heading text last.
  - A locator built from a link target or a form's action keeps no part that names one account or one token: an all-digit segment or a value of the session becomes a prefix match, or the locator is not used.
- **One-time pages stay simple.** A page that shows once, such as the token that was just created, a sudo prompt, or an interstitial, gets a simple step. If it breaks, making a couple of test tokens or entering the sudo password a few times to teach the flow again is acceptable.
- **Common patterns, and an escape hatch.** The studio knows the common patterns of values and controls. Where no pattern fits, the guide tells the user what to do on the page, and the user presses **Next** in the strip, which marks that step done until the page reloads.
- **Signed in is a signal.** The studio knows that the session is signed in from a signal that every signed-in page carries, such as GitHub's `user-login` meta tag, and not from reaching a landing page. The signal is the studio's; the configuration app's guide does not use it.
- **A variant is a conditional step.** Where some accounts see a page that others do not, a repair adds a step that applies only when its marker shows, such as "if this control is present, click the link first".
- **Tests use synthetic pages.** The engine's behaviors are tested on the hand-made pages of `testdata/guide-pages/`. A saved provider page proves nothing about the live site and is not a test fixture. The GitHub guides are tested on hand-made pages modelled on GitHub's, with the recipe check and a live test run.

So a **capture** is an optional aid: a scrubbed real page that an agent or an author can study without signing in. No step, repair, verification, write, or test depends on one. What protects a recipe that a user contributes is the check that refuses a draft, a file that goes out, and a recipe that holds a token form, an email address, or a personal value of the session ([stage 4](#stage-4-capture-pages)), and the maintainer's review. The check is only as good as the values that the session knows, so **Write guide** waits until the session knows the author's login on the site ([stage 14](#stage-14-write-guide)).

## The decisions that the stages carry

| No. | Decision | Stages |
| --- | --- | --- |
| D1 | Pair authoring: a person plays and verifies on the live site, an agent or the studio drafts, the recipe file is the hand-off, rare constructs stay in the file. Captures are an optional aid for the agent. | 7, 8, 17 |
| D2 | One window: the studio's left column beside the provider's page, which each open builds afresh ([ADR 7](../../docs/architecture/0007-host-the-guide-studio-and-a-fresh-guide-for-each-open-in-one-window.md)). Stage 9a puts the address bar above the page and supersedes the ADR's rule that every studio control is in the left column (owner, 2026-12-22). | 3, 9a |
| D3 | Saving is apart from verifying: a draft outside `guides/`, each step verified on its live page, the guide written only when all are. | 2, 7, 12, 14 |
| D4 | Withdrawn on 2026-12-05. It was: offline checks against saved pages as a quick check and for variants. | none |
| D5 | Variants are conditional steps that a live repair adds; the recipe format needs no alternatives. Changed on 2026-12-05; it was: variants are captures with expected outcomes. | 20 |
| D6 | A test run stops before any click that submits; a full run is asked for. Kept as planned on 2026-12-05, with D12 and D13, though the owner accepts making test tokens to teach a one-time page again: the guard is about an accidental submit during a test run. | 15, 16 |
| D7 | One profile per site (interruptions, their routes, scrub rules, the signed-in signal) in `guides/sites/SITE.json`, merged by the engine. | 13 |
| D8 | A missing app value is a gap with a stand-in; authoring lists the code changes it needs. | 22 |
| D9 | Withdrawn on 2026-12-05. It was: privacy evidence, with the saved page shown, a search for any value, and a second look at earlier captures when a value is learned. | none |
| D10 | All studio-only code in packages that the signed app links is compiled out of the app with a build tag; the app's tests run on the build that ships. | 1, 3, 5, 9a |
| D11 | Drafts and captures live in a store for the user, outside the clone; another program works on checked copies under `.studio/handoff/`. | 2, 4, 7, 17 |
| D12 | In a test run a click that submits is held back and explained, with **Submit for real** sending that one held thing once. | 16 |
| D13 | **Write guide** does not wait for a test token's deletion; the studio reminds until the author settles it. | 16 |
| D14 | Mapping an example address may load the page once per parameter. | 21 |
| D15 | The new studio replaces the old one in stage 1; there is no second studio beside it. | 1, 14 |
| D16 | Authoring and repair are live: the author plays the recipe, the studio names what no longer matches, and pointing or adding a step repairs it. No step depends on a capture. | 8, 9, 10, 12, 20 |
| D17 | A single-value field is located by its `name` within its form; a choice in a group by its `name` and value or its group's container; a widget by a stable id or test id; a button or link by its link target, its form's action, or a test id; a step's marker by its form's action, a test id, or a field `name` of that page; text last. No locator keeps an account's or a token's id. The live page decides that a locator finds one element. The recipe keeps only the locators of the parts it uses. Confirmed by the owner on 2026-12-05. | 9, 10, 11 |
| D18 | Common patterns propose what a control does; where none fits, the step is an instruction that the user follows on the page. The strip then offers **Next**, which marks that step done until the page reloads, so that the guide offers the next step on the same page; this changes the guide of the configuration app in every build (owner, 2026-12-05). | 11, 20 |
| D19 | A user who meets a failure authors a recipe and keeps or contributes it; the maintainer reviews the recipe; no pages are handed over. The check of each draft, file out, and recipe for the session's values protects it. | 4, 7, 14, 17 |
| D20 | The studio knows that the session is signed in from a signal in the site's profile, not from a landing page. The signal is the studio's only: the configuration app's guide does not use it (owner, 2026-12-05). | 13 |
| D21 | Engine behaviors are tested on synthetic pages; no saved provider page is a test fixture, and **Write guide** writes no fixtures. The GitHub guides of `add-token-guide` are tested on hand-made pages modelled on GitHub's, with the recipe check and a live test run (owner, 2026-12-05). | 14, 23 |
| D22 | The configuration app may load a recipe from outside its bundle, so that a user can keep a recipe for their own users (owner, 2026-12-05). It contradicts the requirement that the app runs only recipes embedded at build, so it is its own OpenSpec change with a new ADR, outside the stages; see "Outside recipes". | none |
| D23 | A draft opens at its recipe's opening address, as a written guide does, and **Play** and **Play again** load that address; where the page shows no step and the next one is the first step or was found on that page, a button in the strip opens the opening address. This replaces stage 3's rule that a draft opens at its site root. Stage 10 sets a plain opening address from the page of the guide's first step. Restarting from the first signed-in page waits for the signed-in signal (owner, 2026-12-22). Amended on 2026-12-23: in every stage, where the recipe knows a page's address, the reader gets a button that opens it, never only an instruction to go there. Whether a step keeps an address of its own is a question for stage 10. | 9a, 10, 13 |
| D24 | The studio calls a part by its name in the recipe, and a repair keeps that name. What the guide recognizes a step by goes by the step's name, and no text that the author reads says "marker". A new part is selected and then named, with the page's own label proposed, or named and then selected. The action that starts a selection reads **Select on page**, not "Point at it" (owner, 2026-12-23). | 9, 11 |

| Outcome | Stages | | Outcome | Stages |
| --- | --- | --- | --- | --- |
| R1 verdicts in the page's words | 8 | | R11 test values; gaps | 11, 22 |
| R2 a walk with a verdict per step | 8, 12, 15 | | R12 an agent's draft, verified | 7, 17 |
| R3 a failure names what is missing | 8 | | R13 variants | 20 |
| R4 a failing recipe still opens | 7 | | R14 withdrawn | none |
| R5 repair by pointing | 3, 9 | | R15 one summary before the write | 14 |
| R6 no recipe syntax to type | 9, 10, 11, 21 | | R16 a known site's profile | 4, 13 |
| R7 capture without a recipe | 4 | | R17 prefill from an example | 21 |
| R8 withdrawn | none | | R18 proposed words | 11 |
| R9 the next action, always | 3, 9a, 10 | | R19 last verified | 14 |
| R10 work survives | 2, 7 | | | |

## What changed on 2026-12-05

| Stage | Before | After |
| --- | --- | --- |
| 1 to 3 | Built. | Unchanged. |
| 4 Capture pages | Built. Captures were the start of every later stage: the record of which steps a page showed, the saved page of a failure, fixtures, and offline checks. | Unchanged as built. Captures are an optional aid that nothing later depends on. |
| 5 | Being built. | Built since, by `compile-studio-parts-out-of-app` (#37). Unchanged by this revision. |
| 6 Privacy evidence | A capture shown, a search over captures and fixtures, and a second look at earlier captures when a value is learned. | Removed. See its entry. |
| 7 Drafts that last | Draft and captures out to a file and back; captures as the first thing an agent reads. | Kept. Writing captures out is optional and checked as each goes out. |
| 8 What the page shows → Play a guide | Verdicts of the current page; a step on another page told apart from a broken one by what each capture recorded; candidates and the saved page of a failure. | The author plays the guide; the play names the step it expects and each part that no longer matches. No capture decides anything; the author points. |
| 9 Repair by pointing | Re-pointing from a candidate or a pick; a matcher by label, accessible name, or `name`. | Re-pointing by a pick, with D17's locators, unique on the live page. No candidates. |
| 10 Build: pages | The question about an unknown page. | Kept. The question also offers "the step that the play expects is here". |
| 11 Build: parts | What the guide does with a picked element. | Kept, with common patterns and the by-hand escape hatch (D18). |
| 12 Verify a step | Verified on its live page, with captures before and after the fill as fixtures; a scrubbed capture unverifies its step. | Verified when it passes in the play on its live page. No captures; an unchanged step of a written guide stays verified. |
| 13 Site profiles | Interruptions, routes, and scrub rules shared by a site's guides. | Kept, and the profile names the signed-in signal (D20). |
| 14 Write guide | Recipe, profile, fixtures, and manifest in one write, with each fixture's scrub report. | Recipe and profile only. Last verified is kept in the store. |
| 15 Test runs | A walk of the whole guide with verdicts kept. | Kept, as a play that records a verdict per step. |
| 16 The submit guard | Held clicks and **Submit for real**. | Unchanged. |
| 17 Hand-off: the draft | The watched copy of the draft for another program. | Kept. It carries the agent's half of pair authoring. |
| 18 Hand-off: captures | Copies of captures in every checkout, kept in step, and captures from other people's studios. | Removed. See its entry. |
| 19 Offline checks | A guide checked against saved pages, without a sign-in. | Removed. See its entry. |
| 20 Situations → Variants | Captures named by situation, with expected outcomes, compared offline and in `go test`. | A repair adds a conditional step, verified live on an account that shows it. |
| 21 Prefill mapping | The opening address from one example. | Unchanged. |
| 22 Value gaps | Gaps with stand-ins. | Unchanged. |
| 23 The GitHub guides | Authored with the studio, with fixtures. | Authored live, without fixtures. |

## The stages

### Stage 1: Scaffold

- **Automatic pass.** No demo. The stage passes when its tests and its build test show, without anyone looking at a window:
  - Built without the tag, the program prints how to run the studio and exits with status 2.
  - Built with the tag, the program opens its window, and the window names the clone it runs in. The program's self-check proves it: it opens the window, reports what the window shows, and exits.
  - The old studio is gone from the tree, and the branch `archive/guide-studio-classic` holds it.
  - The configuration app's executable holds nothing of the studio, also when the build environment sets the tag.
- **Adds.** The studio's own build tag, a program that explains itself without it, the new studio's shell (its window, one state call, the layout of its interface and tests), and a build of the configuration app that chooses its own tags.
- **Removes.** The old studio from the tree: its interface, its Go package, its tests, and its documentation, and with them every requirement of `add-guide-studio` that the new studio does not meet yet. Nothing of it stays runnable or reachable. Its code is kept for reference on a branch; see "Where the old studio's code goes". The guide's engine and window, which the configuration app uses, are not touched.
- **Leaves stubbed.** Everything else. The window lists nothing, and the studio cannot author a guide until stage 14.
- **Carries.** D10, for the program. D15. Requirements in `add-studio-scaffold`.
- **Depends on.** `add-guide-studio`, as built.

### Stage 2: Open or start a guide

- **Automatic pass.** No demo. The stage passes when its tests show:
  - The home screen lists the guides in `guides/` and the drafts in the store.
  - An HTTPS address under **Explore a site** starts a draft with a proposed name; an address that is not HTTPS, and a name in use or outside the name's rule, are refused.
  - A draft that was made is listed and opens after the studio starts again, with its name, its site, and no steps; a written guide opens with its outline, read only.
  - Making a draft changes no file of the clone; the draft is in the store for the user.
  - At most two screenshots, of the home screen with the draft listed and of the opened draft, are taken from the interface tests and attached to the stage's pull request. They are temporary and are not committed.
- **Adds.** The home screen with guides and sites; the store for the user and its place; a draft that is made, listed, and opened; the outline of a written guide, read only.
- **Leaves stubbed.** No page opens. A draft cannot be changed. Nothing is captured.
- **Carries.** D3 and D11, the draft and the store. R10. From requirements.md, stage 2.
- **Depends on.** Stage 1.

### Stage 3: Open the site

- **Demo.** Open the draft of stage 2: one window shows the provider's page, the strip above it, and the studio's panel beside it. Sign in on the page. Go to another page: the panel shows the new address. Resize the window: the panel keeps its width. Show the test: a script of the page finds no handler of the studio. The demo creates no token. When opening a written guide separately, check the provider's permissions and repository access before creating a token by hand: literal presets can apply on page load.
- **Adds.** One studio window, compiled only into the studio's build. Home and the work panel share the fixed left column. Each open creates a fresh page and strip on the right. **Back to Home** and ⌘W leave the site. The window’s close button and ⌘Q quit.
- **Since 2026-12-22.** Built as planned, with a draft opened at its site root. Stage 9a opens a draft at its recipe's opening address instead, as a written guide opens, and moves the page's address from the panel to a bar above the page (D23).
- **Leaves stubbed.** The panel shows the address and the guide's outline and has no tools for the page.
- **Carries.** D2, and D10 for the panel. R5 and R9, the place where results and the next action will show. From requirements.md, stage 3.
- **Depends on.** Stages 1 and 2.

### Stage 4: Capture pages

- **Demo.** Explore a site, sign in, press **Capture this page** on two pages. The panel's flow lists both in order, each with what the scrub replaced. Mark your login on the page; capture a third page: its report names the login's placeholder. Quit and start again: the site lists three captures. Show that neither `guides/` nor `testdata/` changed.
- **Adds.** Capturing a page without a guide, scrubbed in the page and checked before it is written, into the store; the flow of a site; the studio's own scrub rules for a known site; marking a personal value on the page. The check that refuses a capture, a flow entry, or a draft that holds a token form, an email address, or a personal value of the session; later stages apply it to every file that the studio writes.
- **Since 2026-12-05.** Built as planned. A capture is now an optional aid: no later stage reads one to judge, repair, verify, write, or test a guide. The personal values that the session marks and collects stay essential, because the check uses them.
- **Leaves stubbed.** A capture cannot be looked at in the studio; the author opens its file. No step exists.
- **Carries.** R7, R16 for a known site's rules, D11 for captures, D19 for the check. From requirements.md, stage 4.
- **Depends on.** Stage 3.

### Stage 5: Old studio parts leave the app's build

- **Demo.** Show the test that asks the Go tool which files the configuration app's build selects from `app/webkit` and `internal/guide`: none is a studio file, and a studio build selects each. Show the configuration app's suite passing without the tag and the studio's with it. Show a studio's page test that uses one of those parts passing with the tag.
- **Adds.** The studio-only parts that the two packages have had since `add-guide-studio` (page calls for the studio, start scripts, the reload of a running recipe, the next-action question, the mode that relays no click) move into files that only the studio's build compiles.
- **Leaves stubbed.** Nothing new for the author.
- **Carries.** D10 in full. From requirements.md, stage 5.
- **Depends on.** Stage 1. Placed here so that it is done before more of the engine is touched.

### Stage 6: Removed (was: privacy evidence)

- **What it was for.** Captures were to become fixtures in the repository, copies that an agent reads in every checkout, captures from other people's studios, and the saved pages on which steps were verified. A capture written before the session learned a value would carry that value into all of them. So stage 6 showed each capture, searched every capture and fixture for a value, and scrubbed earlier captures again whenever the session learned a value.
- **Why it no longer is.** Since 2026-12-05 no capture reaches the repository or another person, no step is verified on a capture, and no capture is a fixture. A capture leaves the store only when the author writes it out to the checkout's work area (stage 7), where it is checked with the session's values at that moment, and the author can write it out again after learning a value. What protects a recipe is the check of the recipe itself. An author who wants to read a capture opens its file.
- **What survives.** Nothing of the stage. Its requirements are listed as withdrawn in requirements.md.

### Stage 7: Drafts that last

- **Demo.** Write a draft out to the checkout, add a step to the file with an editor, and take it in: the draft's outline shows the step. Take in a file with your login in a sentence: the draft stays, and the panel names the line. Write the site's captures out too: each passes the check with the session's values, and one that holds a value marked since is not written and is named. Start the studio in a second worktree: the draft and the captures are there; while the first studio runs, the second says where the site is open. Remove the first worktree: nothing is lost. Open a draft whose step lacks a by-hand sentence: it opens and names what is missing.
- **Adds.** The draft as the studio's saved state; one studio per site; what a draft started from; a draft out to a file and back in on the author's action, checked; the site's captures out to the work area on the author's action, each checked as it goes out, as an aid for an agent; a draft or a written guide that fails the recipe check still opens; a written guide's file that changes on disk is applied.
- **Leaves stubbed.** The panel still cannot change a step. Another program's edits are taken in only on the author's action.
- **Carries.** D3, D11, D19, and D1 in its simplest form. R4, R10, R12 in part. From requirements.md, stage 7.
- **Depends on.** Stages 2 and 4.

### Stage 8: Play a guide

- **Demo.** Open a draft with steps taken in from a file and press **Play**. Sign in and walk to the token form. On the pages in between, the panel names the expected step and tells you to go on to the page that shows it. On the form, the panel lists the step's parts as found, read, and as wanted, in the page's words. Go through a wizard's two pages and see the play move to the second step. Change a field's locator in the file so it no longer matches. Take the file in and play again. The panel says which field it did not find and tells you to change the locator in the recipe file, then press **Take in**. If you break the step's marker instead, open **If this page should show it** for the same advice.
- **Adds.** A play of a draft or a guide on the live site, kept for the open site: the steps it has seen pass and the step it expects next. Verdicts per part in the page's words. What a part that does not match was looked for as, and how many it found. The reason for a discarded reply. A sentence for each construct that only the file holds.
- **Since 2026-12-05.** Before, this stage was "What the page shows". It told a step on another page apart from a broken one by the record that each capture kept of the steps it showed, and offered candidates from the page and the part's place on its saved page. The author was not assumed to be present. Now the author plays the live guide in order. The play names the expected step; stage 9 adds the pointing controls. No capture records or decides anything.
- **Leaves stubbed.** Pointing does not yet repair: until stage 9 the panel says that the part does not match and that the file holds its locator.
- **Carries.** R1, R2 in part, R3. D1 for what stays in the file, D16. From requirements.md, stage 8.
- **Depends on.** Stage 7.

### Stage 9: Repair by pointing

- **Demo.** Sign in to GitHub and walk to the new fine-grained token form. In a draft with deliberately broken locators, repair the marker, token name, expiry, and **All repositories** by pointing. Judge the result on GitHub's live page without creating a token. Tests on hand-made pages show the rest: a link that holds a login, an edit form whose action holds a token's number, a step passed over, a click on a submit button in pick mode, **Escape**, a written guide's repair, and the work area's copy.
- **Adds.** Re-pointing a part or a marker by a pick; the locator chosen by D17 and found once on the live page; the pick choosing the element or the one around it by itself, described in words; a locator that would hold a personal value is not used, and one that would hold an all-digit id matches by prefix.
- **Since 2026-12-05.** Before, a part was re-pointed from a list of candidates or a pick, and a matcher preferred a label, an accessible name, or a `name` attribute over a CSS path. Now the author points, and the locator follows what the page submits. The recipe format already holds each such locator: `named` within a form, or `css` for a `name` and value, a link target, a form action or its prefix, or an id or test id. `named` finds only rendered elements, so a hidden input's `name` locates nothing, and a group's shared `name` finds each of its controls.
- **Leaves stubbed.** New parts and new steps cannot be added from the panel.
- **Carries.** R5, R6 for locators. D16, D17. From requirements.md, stage 9.
- **Depends on.** Stage 8.

### Stage 9a: Start where the recipe starts

- **Demo.** Three looks on GitHub's live site, each for a reason that the stage's tests cannot cover. Open a draft whose recipe's opening address is GitHub's new fine-grained token form, and press **Play**: GitHub asks you to sign in and then returns to the form, without a walk through Settings. This needs you because only GitHub's live site, with your account, shows its sign-in and its return to the address that the studio opened. Go to Settings: the strip above the page offers **Open the token page**; press it, then press **Play again** from another page: each time the form loads, and you are still signed in. This needs you because whether the button is easy to find and reads as the next thing to do is a judgment in a real play. Watch the address bar above the page as you go: it follows each page as a browser's does. This needs you because it is a judgment of how the window looks and feels. The tests show the rest on hand-made pages: a draft without an opening address, or with one that fails the check, opens at its site root; **Play** and **Play again** load the opening address and send nothing else; the strip offers no button for a step that is neither the first step nor found on the page at the opening address, and nothing in the place of its button leads away from a page that may show a token once; and the page has no handle on the address bar.
- **Adds.** A draft opens at its recipe's opening address, with test values, as a written guide does, and at its site root only where it has no opening address or that address fails the check. This replaces stage 3's rule that every draft opens at its site root, which the owner changed on 2026-12-22 after the demo of stage 8 (D23). A draft that **Explore a site** starts has no opening address, so it still opens at its site root. **Play** and **Play again** load the opening address in the open session, so the author stays signed in. These loads, the strip's, and the bar's are the author's own actions, as a click on the page is: each loads one address and sends nothing else, which widens stage 8's rule that only the author's click on the page moves the page on. When the page shows no step and the recipe has an opening address that passes the check, a button in the strip above the page opens the next step's page. The owner moved it from the panel to the strip on 2026-12-23, and the configuration app's guide gets it too, through the spec of `add-token-guide`. The recipe names a page only through its opening address, so the button covers the next step only when it is the guide's first step, or when the guide found its marker on the page at the opening address, as for a later step of a one-page form. For any other step the strip says which fields to look for. The strip's button is the stage's first pull request. An address bar above the page, as in a browser, that follows the page's address and loads an HTTPS address typed into it, with `https://` added where the author typed no scheme, as **Explore a site** then does too; the page's address leaves the panel. The bar is a change of the studio's native window, compiled only into the studio's build. It is a studio control on the right side, where [ADR 7](../../docs/architecture/0007-host-the-guide-studio-and-a-fresh-guide-for-each-open-in-one-window.md) keeps every studio control in the left column. The owner chose on 2026-12-22 to keep the bar above the page, so the stage's change records a new ADR that supersedes ADR 7 (`adr new -s 7`) and corrects its section of docs/design.md.
- **Leaves stubbed.** Restarting a play from the first signed-in page: the studio cannot tell which page that is before stage 13's signed-in signal, so stage 13 adds it. A page of its own for any other step: it needs a new key in the recipe format, which the configuration app's guide also reads, so this stage's design leaves it out, and stage 10's design takes up the question. Setting the opening address in the studio: until stage 10 sets it from the page of the guide's first step, the recipe file sets it, and stage 11 adds preset fields to it. The configuration app's guide window gains no address bar.
- **Carries.** D23. D10 for the address bar, and the change of D2 and ADR 7 above. R9 for the button. From requirements.md, stage 9a.
- **Depends on.** Stage 8, and stage 9 with its three last pull requests: selecting on the page, the panel in three tabs, and the strip's texts. It comes after stage 9 and before stage 10 by the owner's choice of 2026-12-22, so that the plays of the stages after it start where the recipe starts.

### Stage 10: Build: pages

- **Demo.** Start a guide on a site, sign in, and play it: on each page the panel asks what this page is. Go to the token form and answer that the guide works here: a step appears with a marker chosen by D17, such as the form by its action, found once, and the heading only where nothing else locates the page. Answer the same on a wizard's second page: a second step, and the draft has a route for it. Reach GitHub's confirm-access page and answer that it interrupts: the draft gains an interruption. Move a step up; remove one. The panel names the next action throughout.
- **Adds.** The one question about a page on which the guide sees nothing, which also offers that the step the play expects is here; steps and interruptions with proposed markers and derived routes and ids; reordering and removing steps and parts; the plain opening address, set from the page of the guide's first step, so that stage 9a's plays and button work on a draft built in the studio; the next action and the list of what is left.
- **To settle in its design.** Whether a step whose page has a fixed address keeps it, so that a button can open that page too. [design-notes.md](design-notes.md#open-questions) has the question and a recommendation.
- **Leaves stubbed.** A step has a marker and nothing to fill.
- **Carries.** R9, R6 for routes and ids. D16, D17 for markers. D23 for the opening address. From requirements.md, stage 10.
- **Depends on.** Stage 9. Stage 9a comes before it.

### Stage 11: Build: parts

- **Demo.** On a step, pick the token name field: the panel asks for its name, with the page's label Token name proposed, and proposes typing the token name there, from the field's `name`. Then start a part by typing the name Expiration: the studio asks you to select the element for Expiration, and does not ask for its name again. Pick a menu of levels: the panel proposes which of the page's options means read and which means write, for the author to confirm. Pick a button: it offers to press it to move on. Pick a control that no pattern fits: the panel offers a by-hand instruction; write it, and the strip shows the sentence with **Next**. The strip now shows **Fill this step**, and pressing it fills the field. The panel proposes the step's label and by-hand sentence. The test values show only the values that this guide uses.
- **Adds.** A name for each part, given before or after it is selected, by which the studio then calls it everywhere; what the guide does with a picked element, proposed from common patterns of values and controls; the options of a choice mapped by choosing; the reading and the Done condition derived; the escape hatch, a by-hand instruction that the user follows before pressing **Next**; proposed words; test values of the open guide only.
- **Picking again.** A part that still matches by its label or text moves to D17's locator order when the author picks it again.
- **Since 2026-12-05.** Common patterns and the escape hatch are new (D18). **Next** on a by-hand step is a change of the guide that the configuration app runs, in every build: the strip gains it, so that a by-hand step on a one-page form no longer stays current while the page shows it. The owner chose it on 2026-12-05 (D18). Like stage 13, this stage writes that change into `add-token-guide`'s spec while that change is open, unless the follow-up revision of `add-token-guide` has already done so.
- **Leaves stubbed.** A step is not yet marked as verified, and nothing is written to `guides/`.
- **Carries.** R6, R11 for test values, R18. D17, D18, D24. From requirements.md, stage 11, including one requirement of `token-guide`.
- **Depends on.** Stage 10.

### Stage 12: Verify a step

- **Demo.** Play a draft: on a step with a field to fill, press **Verify this step**: the studio fills it, lists each part's verdict, and marks the step verified. On a page that already shows the wanted value, the panel says to change the test value first. Change the step's by-hand sentence: it stays verified. Change its marker: it is unverified. Start the studio in another worktree: the step is still verified.
- **Adds.** A step verified on its live page by one action in the play, each part judged by what it is; a preset step verified from both pages; what unverifies a step; an unchanged step of a written guide counted as verified.
- **Since 2026-12-05.** Before, verifying a step also captured the page before and after its fill, as the step's fixture and its saved page, and a later scrub of that capture unverified the step. Now the verified state is the date and a digest of the step, and no capture is taken.
- **Leaves stubbed.** A verified draft still cannot be written. The studio walks no whole guide by itself.
- **Carries.** D3, D16. R2 in part. From requirements.md, stage 12.
- **Depends on.** Stage 11.

### Stage 13: Site profiles

- **Demo.** Mark a page as an interruption: it lands in the site's profile, with its route. Start a second guide on the same site: the interruption is recognized at once, and the second draft's file has no state of its own. Mark your login in the page's header: the studio proposes a rule that reads it from a meta tag, and proposes that tag as the site's signed-in signal; accept both. Sign out and play: the panel says to sign in, not that the expected step is missing. Sign in, walk on, and press **Play again**: it offers to start at the first page that the play saw signed in. Show the engine test: on a route that only the profile has, the guide shows no step.
- **Adds.** `guides/sites/SITE.json`, read with a recipe by the engine in every build; interruptions and their routes shared by a site's guides; scrub rules proposed from a marked value; the signed-in signal, which tells the studio that the session is signed in and which value it carries; GitHub's rules and signal moved into GitHub's profile; **Play again** at the first page that the play saw signed in, which stage 9a leaves to this stage (D23).
- **Since 2026-12-05.** The signed-in signal is new (D20). It is the studio's: the play and the checks use it. The configuration app's guide does not use it (owner, 2026-12-05): its sign-in page state stays as it is.
- **Leaves stubbed.** A profile is not written to `guides/` before stage 14.
- **Carries.** D7, D20, D23 for restarting after the sign-in. R16. From requirements.md, stage 13, including three requirements of `token-guide`.
- **Depends on.** Stage 12. Its three requirements of `token-guide` are written into `add-token-guide`'s spec, which is still an open change then, so this stage waits for no archive.

### Stage 14: Write guide

- **Demo.** With one step unverified, **Write guide** is not available and the panel names the step. Verify it. The summary lists each file that the write adds or replaces, and the result of the check of each; confirm. `guides/NAME.json` and the site's profile are there, and the project's tests pass. Repair one step of the written guide in a play, verify it, and write again: the version is one higher. Put your login into a by-hand sentence in the draft's file and take it in: it is refused before any write can hold it. On a site where the session knows no login yet, **Write guide** is not available and says to sign in or mark the login. The home screen says when the guide was last verified.
- **Adds.** The one write of the recipe and the profile, its conditions, its summary, and its putting back on a failure; the check of the written files with the session's values, which refuses the write; the condition that the session knows a login-kind value of the site, so that the check is not blind; the date of the last verification, kept in the store; for a changed profile, the site's other guides named as to be played again.
- **Since 2026-12-05.** Before, the write also wrote a fixture per verified step and situation, the interruptions' fixtures, and a manifest, and showed each fixture's scrub report. The project tested the guides against those fixtures. Now the engine's behaviors are tested on synthetic pages (D21), so the write writes the recipe and the profile only.
- **Removes.** The branch `archive/guide-studio-classic`: with this stage the last part of the old studio that is still wanted is rebuilt, and the branch is deleted.
- **Leaves stubbed.** Nothing of the core. With this stage the studio can author a guide again, and better than the old one could.
- **Carries.** D3, D19, D21, and the end of D15. R15, R19. From requirements.md, stage 14.
- **Depends on.** Stages 12 and 13. Its change has the task to delete the branch `archive/guide-studio-classic`, on the remote and in each clone that has it.

### Stage 15: Test runs

- **Demo.** Press **Test run** on a written guide: the play fills each step in turn, asks for the click where the page moves on, and lists a verdict per step, down to the step whose next action submits, where it stops and names the steps it did not reach. Quit, start in another worktree: the run's verdicts are still listed.
- **Adds.** A play of a whole guide in which the studio fills each step and records a verdict per step; the run's verdicts kept in the store; a test token name that no earlier run used.
- **Since 2026-12-22.** The demo of stage 8 showed that GitHub checks whether a token name is free only when the name field loses focus. The guide's fill sends only `input` and `change` and never moves the focus (`internal/guide/script/page.js`, `setValue`), so GitHub does not check a name that the guide filled, and a name in use shows only when GitHub refuses the submit. The fill stays as it is, because sending focus and blur would change the configuration app's fill in every build. So each run fills a test token name of its own: today's test value, `guide-studio test` with the date, repeats within a day.
- **Leaves stubbed.** The run does not guard the submitting button: until stage 16 the panel only says that the next click submits.
- **Carries.** D6 in part. R2. From requirements.md, stage 15.
- **Depends on.** Stage 14.

### Stage 16: The submit guard

- **Demo.** In a test run, click the page's submitting button: nothing is sent, and the panel says that the click was held back and why. Press **Stay in the test run**. Click it again, then **Submit for real**: the button receives one click, and the run goes on as a full run. Quit at once and start again: the studio reminds of what the run may have made. Write the guide: the reminder does not stop it. Press **Deleted**: it goes.
- **Adds.** The guard on a guide's page, the explanation, **Submit for real**, the full run, and the reminder.
- **Leaves stubbed.** Nothing of runs.
- **Since 2026-12-05.** Unchanged: the owner kept it as planned (D6).
- **Since 2026-12-22.** **Submit for real** and a full run send the token name that the guide filled, and GitHub has not checked it after the fill (stage 15). The run's own name, unique per run, keeps a full run from failing on a name that an earlier run's token still holds, and lets the reminder name the one token to delete.
- **Carries.** D6, D12, D13. It narrows "The scaffold submits nothing on the provider". From requirements.md, stage 16.
- **Depends on.** Stage 15.

### Stage 17: Hand-off: the draft

- **Demo.** Open a draft: its copy and a status file appear under `.studio/handoff/`. Change a step in the copy with an editor and save: the panel shows the change at once, that step unverified, and the status file names it. Save the copy with your login in a sentence, and with a link target that holds your login: the draft stays, and the panel names each line. Change a label in the panel while a script saves another step into the copy: both are in the draft. Play the draft: the status file names, per step, what passed and what was looked for and not found.
- **Adds.** The watched copy of the open draft, its checked way in, both changes kept, and the status file for another program.
- **Since 2026-12-05.** This stage carries the agent's half of pair authoring and the check that keeps a session's values out of a recipe that may be contributed. An agent reads captures only as stage 7 writes them out; stage 18 no longer follows.
- **Leaves stubbed.** Nothing of the hand-off.
- **Carries.** D1, D11, D19. R12. It makes automatic what stage 7 does on the author's action. From requirements.md, stage 17.
- **Depends on.** Stages 7 and 14.

### Stage 18: Removed (was: hand-off: captures)

- **What it was for.** An agent was to read the site's captures from every checkout, so copies had to follow each later scrub in every checkout, wait at the start of a session until the session had its personal values, and come back only after a signed-in page. A user under another account or policy was to hand over captures through an `incoming/` place, so the studio had to check and refuse what came in.
- **Why it no longer is.** Since 2026-12-05 a user who meets a failure authors their own recipe and hands over no pages, so nothing comes in. Captures are an optional aid: the author writes them out to the checkout on their own action, checked then (stage 7). Copies that follow later scrubs, the wait for a session's values, and the list of checkouts that hold copies have nothing left to protect.
- **What survives.** Nothing of the stage. Its requirements are listed as withdrawn in requirements.md.

### Stage 19: Removed (was: offline checks)

- **What it was for.** A guide was to be checked against its fixtures and captures without a sign-in, as a quick check and to check variants that the author's account cannot show. The same comparison was to run in `go test` over `testdata/guides/`. It needed a saved page shown in the guide window in place of a live one, with every request blocked.
- **Why it no longer is.** Since 2026-12-05 a saved provider page proves nothing about the live site: the provider's page is the authority, and a guide is judged by playing it. The engine's behaviors are tested on the hand-made pages of `testdata/guide-pages/`, which keep their scripts. A variant is a conditional step that is verified live on an account that shows it (stage 20). No fixtures are written to compare.
- **What survives.** Nothing of the stage. The saved-page view is not built, so the signed app has one studio-only part fewer to keep out. Its requirements are listed as withdrawn in requirements.md.

### Stage 20: Variants

- **Demo.** Play a guide whose steps are verified on an account whose page shows an extra control before the token form, such as a notice that asks to click through: the panel says that the play expects the form's step and that this page does not show it. Press **Add a step before** and point at the notice as the marker and at its link as the action: the new step shows, and the link is its next action. Click it: the play goes on to the form. Play on an account without the notice: the guide passes over the new step, and no failure is reported for it.
- **Adds.** A step added in front of the step the play expects, from the page in the window: a marker that the page shows only in that variant, and the action that leads on. The play's verdict for a conditional step that the page does not show: passed over, without a failure.
- **Since 2026-12-05.** Before, this stage was "Situations": a capture was named by its situation, with what the guide should show on it, and the comparison ran offline and in `go test`. A changed profile was written only when every guide's saved pages still agreed. Now a variant is a step that the engine already passes over where its marker does not show, so the recipe format needs nothing new, and the step is verified live on an account that shows it. A variant whose action stays on the same page uses **Next** of stage 11 (D18), or a Done condition, so that it does not stay current.
- **Leaves stubbed.** Alternatives inside one step of a recipe, which no stage plans.
- **Carries.** D5, D16, D18 for a variant on the same page. R13. From requirements.md, stage 20.
- **Depends on.** Stages 10 and 12.

### Stage 21: Prefill mapping

- **Demo.** On a guide whose steps pass, give an example address with two parameters: the panel says how many loads it takes, maps each parameter to the field that it changes, and asks what each carries. Confirm: the opening address is built, and both steps are verified from the prefilled and the plain page. A parameter that changes nothing is reported as not mapped.
- **Adds.** The opening address built from one example, in place of naming query parameters by hand.
- **Leaves stubbed.** Nothing.
- **Carries.** D14. R17, R6 for the opening address. From requirements.md, stage 21.
- **Depends on.** Stage 12.

### Stage 22: Value gaps

- **Demo.** Pick a field that needs a value the app does not provide; name it and give a stand-in. **Verify this step** fills the stand-in. The panel lists the gap as the change that the app needs, and **Write guide** is not available while it is open.
- **Adds.** Gaps with stand-ins in a draft, resolved only in the studio's build; the list of changes that the app needs.
- **Leaves stubbed.** The app value itself, which is a change of the app. Until it exists, the author can instead make the field a by-hand instruction (stage 11) and write the guide.
- **Carries.** D8. R11. From requirements.md, stage 22.
- **Depends on.** Stages 11 and 14. It is needed before a guide for a provider whose values the app lacks.

### Stage 23: The GitHub guides

- **Demo.** The studio's home screen lists `github-new-token` and `github-review-token` as written, each with its last verification; the project's tests pass; `add-token-guide`'s remaining groups can start.
- **Adds.** The two guides of `add-token-guide`, authored by playing them on GitHub's live pages, with GitHub's profile. The notes list what the authoring must do, such as the test token that the review guide needs.
- **Since 2026-12-05.** The guides are written without fixtures. `add-token-guide` planned to test them against the studio's fixtures in `testdata/guides/` (its tasks 4.1, 5.2, and 5.3); the owner chose on 2026-12-05 to test them on hand-made pages modelled on GitHub's, with the recipe check and a live test run (D21). The revision of `add-token-guide` that "Follow-up edits of `add-token-guide`" lists comes before this stage.
- **Leaves stubbed.** Nothing.
- **Carries.** Group 6 of `add-guide-studio`, which was withdrawn there. D21. It adds no requirement.
- **Depends on.** Stage 14 at the least. It is last, after the stages that make the authoring easier.

## Order and dependencies

```
1 Scaffold
+- 2 Open or start a guide
|  +- 3 Open the site
|     +- 4 Capture pages
|        +- 7 Drafts that last
|           +- 8 Play a guide
|              +- 9 Repair by pointing
|                 +- 9a Start where the recipe starts (needs only 8)
|                    +- 10 Build: pages
|                       +- 11 Build: parts
|                          +- 12 Verify a step
|                             +- 13 Site profiles
|                             |  +- 14 Write guide
|                             |     +- 15 Test runs -- 16 The submit guard
|                             |     +- 17 Hand-off: the draft
|                             |     +- 22 Value gaps (also 11)
|                             |     +- 23 The GitHub guides
|                             +- 20 Variants (also 10)
|                             +- 21 Prefill mapping
+- 5 Old studio parts leave the app's build
```

Stages 6, 18, and 19 were removed on 2026-12-05, and their numbers are not reused, so that the stage numbers that the open changes and the documentation cite still hold. For the same reason stage 9a, which the owner added on 2026-12-22, takes a letter instead of a number, as `add-token-guide` inserts its task groups 3a and 3b.

Stages 1 to 14 are a line: each needs the one before it, but for stage 5, which only needs to be done before more of the engine is touched, and stage 9a, which needs only stage 8 and comes before stage 10 by the owner's choice. After stage 14 the remaining stages are independent of each other except as drawn, and their order is a matter of what is wanted first. Stages 20 and 21 need only a verified step, so either can come before stage 14.

## Where the old studio's code goes

Stage 1 deletes the old studio from the tree: `cmd/guide-studio`'s interface, the package `internal/guidestudio`, the tests of both, the page tests in `app/webkit` that exist only for the old studio, and its documentation. Nothing of it stays behind, unreachable or behind a build tag. What the configuration app uses stays as it is: the guide's engine in `internal/guide` and its window in `app/webkit`, with the few parts there that only a studio calls, which stage 5 deals with.

**For reference, the old studio is on the branch `archive/guide-studio-classic`**, which points at the last commit of `main` before stage 1. Read a file of it with `git show archive/guide-studio-classic:internal/guidestudio/pick.js`, or list it with `git ls-tree -r --name-only archive/guide-studio-classic internal/guidestudio`. A stage that rebuilds a part reads the old code there and writes its own; nothing is merged from the branch.

| Old code on the branch | Of use to |
| --- | --- |
| The pick script: picking and counting | Stages 4, 8, and 9 |
| The pick script's matcher proposals | Stage 9, which replaces their order of preference with D17's |
| The pick script's serializer and scrub; the check for token forms, email addresses, and personal values | Stage 4 (built) |
| The studio's own scrub rules for GitHub | Stage 4 (built), then stage 13 |
| The file watcher | Stages 7 and 17 |
| The edits of a recipe: steps, parts, routes | Stages 10 and 11 |
| The values the app fills in | Stage 11 |
| The opening address and its presets | Stage 11, then stage 21 |
| The writer of a recipe | Stage 14 |
| The writer of fixtures and their manifest | No stage: since 2026-12-05 the studio writes no fixtures |

The branch is temporary. Stage 14, **Write guide**, rebuilds the last part that is still wanted, and its change has the task to delete the branch.

Alternatives that lost: leaving the old Go code in the tree, unlinked, for later stages to move, because code that nothing runs still has to be read, built, and kept passing; and keeping the old studio runnable beside the new one, because two studios would have to be explained and maintained until the new one caught up.

## What became of the single plan

The rebuild was first planned as one OpenSpec change, `redesign-guide-studio`. It was too large to settle before any of it was built: each correction of one part unsettled another. That change is withdrawn. Its requirements are in requirements.md, each under its stage, and its design and the checks it named are in design-notes.md. No requirement or decision of it was dropped until the owner's model of 2026-12-05, which withdrew the ones that requirements.md lists as withdrawn, with the reason for each.

## The owner's answers of 2026-12-05

The model of 2026-12-05 contradicts no decision in [docs/design.md](../../docs/design.md) or in an accepted ADR: [ADR 6](../../docs/architecture/0006-keep-guide-drafts-in-a-per-user-store-outside-checkouts.md) allows, and does not require, captures beside the drafts, and [ADR 7](../../docs/architecture/0007-host-the-guide-studio-and-a-fresh-guide-for-each-open-in-one-window.md) and [ADR 4](../../docs/architecture/0004-compile-development-isolation-in-with-a-build-tag-not-a-runtime-switch.md) hold as written. The revision asked the owner six questions, and the owner answered each the same day. Each answer is a decision in "The decisions that the stages carry".

1. **Next on an instruction step.** The strip offers **Next** on a by-hand step, which marks it done until the page reloads. It changes the configuration app's guide in every build. D18; stages 11 and 20.
2. **How the GitHub guides are tested.** `add-token-guide` tests them on hand-made pages modelled on GitHub's, with the recipe check and a live test run, and not on studio fixtures. D21; stage 23, after the revision of `add-token-guide` below.
3. **The signed-in signal.** It is the studio's only; the configuration app's guide does not use it. D20; stage 13.
4. **The submit guard.** Stage 16 stays as planned. D6, D12, D13.
5. **Keeping a recipe for one's own users.** The configuration app loads recipes from outside its bundle. D22; a change of its own, described under "Outside recipes".
6. **The locator rule.** The refined D17: `name` for a single-value field; `name` and value, or the group's container, for a choice in a group; a stable id or test id for a widget; the step's form by its action, a test id, or a field `name` of that page for a marker; text last. Stages 9 to 11.

None of the six is open.

## Outside recipes

D22 lets the configuration app run a recipe that is not built into it, so that a user who authored one can keep it for their own users. It contradicts `add-token-guide`'s requirement "Recipes are checked at build and embedded in the app", which says that the app runs only embedded recipes and reads none from disk. So it is not a stage of this roadmap: it is an OpenSpec change of its own, for example `load-outside-recipes`, with a new ADR.

- **Its ADR supersedes nothing today.** No accepted ADR requires embedded recipes: ADR 4 is about behavior that only a developer may reach, ADR 6 about where drafts live, and ADR 7 about the page checks of the guide window, which say nothing of where a recipe comes from. [docs/design.md](../../docs/design.md) keeps authoring out of the signed app and says nothing of where recipes come from. The rule lives in the open change `add-token-guide`, in several places: its requirement "Recipes are checked at build and embedded in the app", its design decision "The configuration app runs only embedded recipes", its candidate ADR "Guide recipes are data embedded at build; the app never loads one at run time", its proposal, task 5.1's test that no action of the app's router takes a recipe or a file path, and task 6.3, which writes into docs/design.md that the app reads no recipe from disk. Archiving `add-token-guide` as written would make that candidate an accepted ADR before this change runs. So the follow-up revision of `add-token-guide` (below) words each of these as the first version, which ships only embedded recipes and which D22 extends, not as a permanent rule. If `add-token-guide` is archived with its candidate ADR as written all the same, this change's ADR supersedes that one, and this change also corrects the text that task 6.3 wrote into docs/design.md.
- **Its dependencies.** `add-token-guide`'s requirement and its `guides` package (its task 5.1) must exist for the change to modify them, so it follows `add-token-guide`, or is written as a delta against it while it is open. It needs stage 13's site profiles, because a recipe runs with its site's profile, and stage 14's **Write guide**, which makes the files that a user would install. Nothing in the stages depends on it.

The change must decide, and this roadmap does not:

- **Where outside recipes come from and who may install them.** A place on disk, a file the user opens, or an address; whether installing one needs the user's own confirmation in the app, and whether anything else on the Mac can install one.
- **How the app trusts one.** A recipe drives the guide on the provider's sign-in and token pages. The change decides what an outside recipe may not do that a built-in one may, and whether a signature or a known author is required. What a hostile recipe could do with the format as it is:
  - Choose the token's scopes and permission levels, its repositories, its owner (GitHub's `target_name`), or its expiry, or name another origin.
  - Work on any page of the provider's origin, not only its token pages: the recipe check accepts any route on the origin. There it could check boxes and choose options by fixed labels that the recipe writes, which need no app value, and relay a click on any button or link, such as Delete, Revoke, or Regenerate. Whether a next action submits is only the recipe's own claim: it decides whether the strip compares values first, and the page script never checks it against the element.
  - Put any text into the app's own strip: the labels of steps, states, and next actions, and the by-hand sentences. The strip's button shows the recipe's label for a relayed click, which is never compared with the element's own name, so "Continue" can stand on a destructive button. An instruction step with **Next** (D18) can show any sentence, such as one that asks the user to paste a secret, with the app's authority behind it.
  - So the change also decides which origins and routes an outside recipe may name, and how its text and its relayed labels are bound to the page or marked in the strip as the recipe's, not the app's.
- **How it is checked before it runs.** At least the recipe check that a build runs, with the app's fixed list of values, run again at each load; what happens to a recipe written for an older or newer recipe format; and whether its site profile comes with it or must be built in.
- **How the user tells built-in from outside recipes.** In the Token step's list of guides, in the strip while one runs, and before the first run.
- **How an outside recipe is updated or removed**, and what happens when one shares a name or an origin with a built-in recipe.

## Follow-up edits of `add-token-guide`

Answers 1, 2, and 5 require a revision of the open change `add-token-guide`, as a separate change update after this roadmap's pull request. This pull request does not edit it. The revision:

- **For answer 1, Next on an instruction step.**
  - Its spec's "A step without a fill can stay open while the page shows it" gains **Next** on a step that the recipe marks as an instruction, which counts the step as done until the page reloads, with a scenario on a one-page form. The wording is in requirements.md, stage 11.
  - Its spec's "The strip's one button follows the step" names **Next** among the strip's buttons.
  - Its spec's "The current step is read from the page", which says that the guide SHALL NOT assume the current step from the last action, gains the one exception: an instruction step that the user marked done with **Next** stays done until the page reloads. The engine rule that its task 1.2 states, the current step as the first recognized step whose Done is false, gains the same exception, in the design and in the engine.
  - Its design's recipe format says how a step is marked as an instruction, a field of its own or a derived rule, and its tasks gain a task with a page test on a hand-made one-page form in both builds.
- **For answer 2, tests on hand-made pages.**
  - Its design section "Hand-made pages first, then the studio's fixtures", and the sentence after it about no canary, test the GitHub guides on hand-made pages modelled on GitHub's in `testdata/guide-pages/`, with the recipe check and a live test run in the studio, and not on fixtures in `testdata/guides/`. Its risk "GitHub changes its page" says that the fix is a repaired recipe and a new build, without new fixtures.
  - Its spec's "One recipe file drives every part of a guide" drops "and the fixtures" from what follows the recipe.
  - Its tasks.md drops "group 5 uses the fixtures that the guide studio saves in `testdata/guides/`" from its opening paragraph. Task 4.1 completes stage 23 without fixtures, verified by the recipe check and a test run. Tasks 5.2 and 5.3 verify against hand-made pages modelled on GitHub's new-token form and token page, and against test-side edits of them.
  - Its proposal's verification, project files, and "Depends on", and its design's mentions of the studio's fixtures and of the `scrub` section that the studio "replaces in fixtures", say the same. The comment on `Recipe.Scrub` in `internal/guide/recipe.go` follows in the code.

- **For answer 5, outside recipes.** Its design decision "The configuration app runs only embedded recipes", its candidate ADR "Guide recipes are data embedded at build; the app never loads one at run time", its proposal, task 5.1's test, and task 6.3's sentence for docs/design.md describe shipping only embedded recipes as the first version, which a later change extends (D22), so that archiving it writes no permanent rule for `load-outside-recipes` to supersede. Its requirement "Recipes are checked at build and embedded in the app" stays as it is until that change modifies it.

## The changes that this roadmap touches

- **`add-guide-studio`** is archived as built, before the first stage's change. Its group 6, the GitHub recipes, moved to stage 23.
- **`add-studio-capture-pages`**, stage 4, which stage 5 archived as written (its requirements are in `openspec/specs/guide-studio`). Its design sent work on to stages 6, 8, and 18 and to fixtures at stage 14, and its first risk, a personal value that no rule names and the author did not mark, leans on stage 6. Those pointers are superseded by this revision: that risk now rests on the check of each capture as it goes out (stage 7), the check of the recipe at **Write guide** (stage 14), and the owner's demo of stage 4.
- **`add-token-guide`**: its groups 4 to 7 follow stage 23, the GitHub guides. Stage 13 changes three requirements of `token-guide`, and stage 11 one more, **Next** on a by-hand step; each writes them into `add-token-guide`'s spec while that change is open. Before stage 23 it needs the revision that "Follow-up edits of `add-token-guide`" lists.
- **`load-outside-recipes`**, a change of its own with a new ADR, follows `add-token-guide` and stages 13 and 14; see "Outside recipes".
