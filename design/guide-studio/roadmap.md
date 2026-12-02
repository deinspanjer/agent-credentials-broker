# Guide studio: a roadmap in stages

The guide studio is rebuilt in small stages. Each stage is one OpenSpec change and one pull request that a reviewer reads in one sitting, and each ends with a pass that needs no explaining: automatic checks for the first two stages, which have nothing worth showing yet, and from stage 3 on something that can be shown in two minutes. An early stage delivers little of the final tool; that is intended.

This roadmap names the stages, their order, and what each carries. It is not a spec. Three files work together:

- **This file.** Per stage: the checks or the demo that end it, what it adds, what it leaves as a stub, which requirements and decisions it carries, and what it depends on.
- **[requirements.md](requirements.md).** The wording of every requirement that the planning settled, grouped by stage. Nothing that was agreed is dropped: each requirement sits under exactly one stage.
- **[design-notes.md](design-notes.md).** The jobs (J1 to J13), the outcomes (R1 to R19), sketches of the screens, and the mechanisms that were thought through. Notes, to be settled per stage.

## How a stage is built

1. Just before a stage is built, it is proposed as its own OpenSpec change, against the code as it then is. Its requirements come from requirements.md; its design settles only that stage's mechanisms, using the notes.
2. The stage is built and tested, and ends with its automatic pass or its demo.
3. Its change is archived, and this roadmap is corrected where building it taught something.

Stage 1 is the change `add-studio-scaffold`, and stage 2 is `add-studio-open-guide`.

**The new studio replaces the old one in stage 1.** There is no time with two studios. From stage 1 until stage 14 the studio cannot author a guide; each stage's entry says what it can do by then. Stage 1 removes each requirement of `add-guide-studio` that the new studio does not meet yet, and requirements.md lists where each returns or what replaces it.

Stages 1 and 2 have no demo. **Demos**, from stage 3 on, use a provider's real site with the presenter's own account, or the hand-made pages of `testdata/guide-pages/` where a stage's test set-up serves them. No demo creates a token before stage 16.

## The decisions that the stages carry

| No. | Decision | Stages |
| --- | --- | --- |
| D1 | Pair authoring: a person captures and verifies, an agent or the studio drafts, the recipe file is the hand-off, rare constructs stay in the file. | 7, 8, 17, 18 |
| D2 | One window: the studio's left column beside the provider's page, which each open builds afresh ([ADR 7](../../docs/architecture/0007-host-the-guide-studio-and-a-fresh-guide-for-each-open-in-one-window.md)). | 3 |
| D3 | Saving is apart from verifying: a draft outside `guides/`, each step verified on its live page, the guide written only when all are. | 2, 7, 12, 14 |
| D4 | Offline checks against saved pages as a quick check and for variants; live stays the authority. | 19 |
| D5 | Variants are captures with expected outcomes; no alternatives in the recipe format until two real variants need them. | 20 |
| D6 | A test run stops before any click that submits; a full run is asked for. | 15, 16 |
| D7 | One profile per site (interruptions, their routes, scrub rules) in `guides/sites/SITE.json`, merged by the engine. | 13 |
| D8 | A missing app value is a gap with a stand-in; authoring lists the code changes it needs. | 22 |
| D9 | Privacy evidence: the saved page shown, a search for any value, and a second look at earlier captures when a value is learned. | 6 |
| D10 | All studio-only code in packages that the signed app links is compiled out of the app with a build tag; the app's tests run on the build that ships. | 1, 3, 5 |
| D11 | Drafts and captures live in a store for the user, outside the clone; another program works on checked copies under `.studio/handoff/`. | 2, 4, 7, 17, 18 |
| D12 | In a test run a click that submits is held back and explained, with **Submit for real** sending that one held thing once. | 16 |
| D13 | **Write guide** does not wait for a test token's deletion; the studio reminds until the author settles it. | 16 |
| D14 | Mapping an example address may load the page once per parameter. | 21 |
| D15 | The new studio replaces the old one in stage 1; there is no second studio beside it. | 1, 14 |

| Outcome | Stages | | Outcome | Stages |
| --- | --- | --- | --- | --- |
| R1 verdicts in the page's words | 8 | | R11 test values; gaps | 11, 22 |
| R2 a walk with a verdict per step | 12, 15, 16 | | R12 an agent's draft, verified | 7, 17, 18 |
| R3 a failure names what is missing | 8 | | R13 situations | 20 |
| R4 a failing recipe still opens | 7 | | R14 offline checks | 19 |
| R5 repair by pointing | 3, 9 | | R15 one summary before the write | 14 |
| R6 no recipe syntax to type | 9, 10, 11, 21 | | R16 a known site's profile | 4, 13 |
| R7 capture without a recipe | 4 | | R17 prefill from an example | 21 |
| R8 what a capture still holds | 6 | | R18 proposed words | 11 |
| R9 the next action, always | 3, 10 | | R19 last verified | 14 |
| R10 work survives | 2, 7 | | | |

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
- **Leaves stubbed.** The panel shows the address and the guide's outline and has no tools for the page.
- **Carries.** D2, and D10 for the panel. R5 and R9, the place where results and the next action will show. From requirements.md, stage 3.
- **Depends on.** Stages 1 and 2.

### Stage 4: Capture pages

- **Demo.** Explore a site, sign in, press **Capture this page** on two pages. The panel's flow lists both in order, each with what the scrub replaced. Mark your login on the page; capture a third page: its report names the login's placeholder. Quit and start again: the site lists three captures. Show that neither `guides/` nor `testdata/` changed.
- **Adds.** Capturing a page without a guide, scrubbed in the page and checked before it is written, into the store; the flow of a site; the studio's own scrub rules for a known site; marking a personal value on the page.
- **Leaves stubbed.** A capture cannot be looked at or searched. No step exists.
- **Carries.** R7, R16 for a known site's rules, D11 for captures. From requirements.md, stage 4.
- **Depends on.** Stage 3.

### Stage 5: Old studio parts leave the app's build

- **Demo.** Show the test that asks the Go tool which files the configuration app's build selects from `app/webkit` and `internal/guide`: none is a studio file, and a studio build selects each. Show the configuration app's suite passing without the tag and the studio's with it. Show a studio's page test that uses one of those parts passing with the tag.
- **Adds.** The studio-only parts that the two packages have had since `add-guide-studio` (page calls for the studio, start scripts, the reload of a running recipe, the next-action question, the mode that relays no click) move into files that only the studio's build compiles.
- **Leaves stubbed.** Nothing new for the author.
- **Carries.** D10 in full. From requirements.md, stage 5.
- **Depends on.** Stage 1. Placed here so that it is done before more of the engine is touched; it can move earlier.

### Stage 6: Privacy evidence

- **Demo.** Open a capture of stage 4: the saved page shows, with nothing loaded from the network. Type your own name into **Check for a value**: the studio says how many captures hold it. Mark a value on the page that an earlier capture holds: that capture now holds its placeholder, and the panel says so.
- **Adds.** The saved page shown; the search over captures and fixtures; the second look at earlier captures when the session learns a value.
- **Leaves stubbed.** A finding does not yet hold a write, and a scrubbed capture does not yet unverify a step: neither exists before stages 12 and 14.
- **Carries.** D9. R8. From requirements.md, stage 6.
- **Depends on.** Stage 4.

### Stage 7: Drafts that last

- **Demo.** Write a draft out to the checkout, add a step to the file with an editor, and take it in: the draft's outline shows the step. Take in a file with your login in a sentence: the draft stays, and the panel names the line. Start the studio in a second worktree: the draft and the captures are there; while the first studio runs, the second says where the site is open. Remove the first worktree: nothing is lost. Open a draft whose step lacks a by-hand sentence: it opens and names what is missing.
- **Adds.** The draft as the studio's saved state; one studio per site; what a draft started from; a draft out to a file and back in on the author's action, checked; a draft or a written guide that fails the recipe check still opens; a written guide's file that changes on disk is applied.
- **Leaves stubbed.** The panel still cannot change a step. Another program's edits are taken in only on the author's action.
- **Carries.** D3, D11, and D1 in its simplest form. R4, R10, R12 in part. From requirements.md, stage 7.
- **Depends on.** Stages 2 and 4.

### Stage 8: What the page shows

- **Demo.** Open a draft with steps (taken in from a file) on its page: the panel names the step that the guide sees and lists each part as found, read, and as wanted, in the page's words. Go to another page of the guide: the earlier step is listed as on another page, without a failure. Change a step's marker in the file so that it no longer matches, and take the file in: the panel says that this page should show the step, what it looked for, and which elements could take its place; pointing at one outlines it on the page.
- **Adds.** Verdicts per part in the page's words; a step on another page told apart from a broken one, from what each capture recorded; what was looked for, where it was on the saved page, and candidates; the reason for a discarded reply; a sentence for each construct that only the file holds.
- **Leaves stubbed.** A candidate cannot be chosen yet.
- **Carries.** R1, R3, D1 for what stays in the file. From requirements.md, stage 8.
- **Depends on.** Stages 4 and 7.

### Stage 9: Repair by pointing

- **Demo.** On the broken step of stage 8, press **Use** on a candidate: the part is found again and keeps what it means. Press **Point at it** and click a menu button whose text is its chosen value: the panel names the element around it. Click a submit button in pick mode: the page does not submit.
- **Adds.** Re-pointing a part from a candidate or a pick; the pick choosing the element or the one around it by itself, described in words.
- **Leaves stubbed.** New parts and new steps cannot be added from the panel.
- **Carries.** R5, R6 for matchers. From requirements.md, stage 9.
- **Depends on.** Stage 8.

### Stage 10: Build: pages

- **Demo.** Start a guide on a site and land on its sign-in page: the panel asks what this page is; answer that it interrupts. Sign in and go to the token form; answer that the guide works here: a step appears with the page's heading as its marker, found once. Answer the same on a wizard's second page: a second step, and the draft has a route for it. Move a step up; remove one. The panel names the next action throughout.
- **Adds.** The one question about an unknown page; steps and interruptions with proposed markers and derived routes and ids; reordering and removing steps and parts; the next action and the list of what is left.
- **Leaves stubbed.** A step has a marker and nothing to fill.
- **Carries.** R9, R6 for routes and ids. From requirements.md, stage 10.
- **Depends on.** Stages 7 and 9.

### Stage 11: Build: parts

- **Demo.** On a step, pick the token name field: the panel offers to type an app value there; choose the token name. Pick a menu of levels: the panel asks which of the page's options means read and which means write. Pick a button: it offers to press it to move on. The strip now shows **Fill this step**, and pressing it fills the field. The panel proposes the step's label and by-hand sentence. The test values show only the values that this guide uses.
- **Adds.** What the guide does with a picked element, by its kind; the options of a choice mapped by choosing; the reading and the Done condition derived; proposed words; test values of the open guide only.
- **Leaves stubbed.** A step is not yet marked as verified, and nothing is written to `guides/`.
- **Carries.** R6, R11 for test values, R18. From requirements.md, stage 11.
- **Depends on.** Stage 10.

### Stage 12: Verify a step

- **Demo.** On a step with a field to fill, press **Verify this step**: the studio fills it, lists each part's verdict, and marks the step verified, with a capture taken before the fill and one after. On a page that already shows the wanted value, the panel says to change the test value first. Change the step's by-hand sentence: it stays verified. Change its marker: it is unverified. Start the studio in another worktree: the step is still verified.
- **Adds.** A step verified on its live page by one action, each part judged by what it is; captures before and after its fill; a preset step verified from both pages; what unverifies a step.
- **Leaves stubbed.** A verified draft still cannot be written. The studio walks no guide by itself.
- **Carries.** D3. R2 in part. From requirements.md, stage 12.
- **Depends on.** Stages 6 and 11.

### Stage 13: Site profiles

- **Demo.** Mark a page as an interruption: it lands in the site's profile, with its route. Start a second guide on the same site: its sign-in page is recognized at once, and the second draft's file has no state of its own. Mark your login in the page's header: the studio proposes a rule that reads it from a meta tag; accept it, and the next page collects it. Show the engine test: on a route that only the profile has, the guide shows no step.
- **Adds.** `guides/sites/SITE.json`, read with a recipe by the engine in every build; interruptions and their routes shared by a site's guides; scrub rules proposed from a marked value; GitHub's rules moved into GitHub's profile.
- **Leaves stubbed.** A profile is not written to `guides/` before stage 14.
- **Carries.** D7. R16. From requirements.md, stage 13, including three requirements of `token-guide`.
- **Depends on.** Stages 10 and 12. Its three requirements of `token-guide` are written into `add-token-guide`'s spec, which is still an open change then, so this stage waits for no archive.

### Stage 14: Write guide

- **Demo.** With one step unverified, **Write guide** is not available and the panel names the step. Verify it. The summary lists each file that the write adds, replaces, or removes, and each fixture's scrub report; confirm. `guides/NAME.json`, its fixtures, its manifest, and the site's profile are there, and the project's tests pass. Repair one step of the written guide, verify it, and write again: the version is one higher and only that step's fixture is replaced. The home screen says when the guide was last verified.
- **Adds.** The one write, its conditions, its summary, and its putting back on a failure; the manifest; a privacy finding that holds the write.
- **Removes.** The branch `archive/guide-studio-classic`: with this stage the last part of the old studio is rebuilt, and the branch is deleted.
- **Leaves stubbed.** Nothing of the core. With this stage the studio can author a guide again, and better than the old one could.
- **Carries.** D3, and the end of D15. R15, R19. From requirements.md, stage 14.
- **Depends on.** Stages 6, 12, and 13. Its change has the task to delete the branch `archive/guide-studio-classic`, on the remote and in each clone that has it.

### Stage 15: Test runs

- **Demo.** Press **Test run** on a written guide: the studio fills each step in turn, asks for the click where the page moves on, and lists a verdict per step, down to the step whose next action submits, where it stops and names the steps it did not reach. Quit, start in another worktree: the run's verdicts are still listed.
- **Adds.** The walk of a whole guide with a verdict per step; the run's verdicts kept in the store.
- **Leaves stubbed.** The run does not guard the submitting button: until stage 16 the panel only says that the next click submits.
- **Carries.** D6 in part. R2. From requirements.md, stage 15.
- **Depends on.** Stage 14.

### Stage 16: The submit guard

- **Demo.** In a test run, click the page's submitting button: nothing is sent, and the panel says that the click was held back and why. Press **Stay in the test run**. Click it again, then **Submit for real**: the button receives one click, and the run goes on as a full run. Quit at once and start again: the studio reminds of what the run may have made. Write the guide: the reminder does not stop it. Press **Deleted**: it goes.
- **Adds.** The guard on a guide's page, the explanation, **Submit for real**, the full run, and the reminder.
- **Leaves stubbed.** Nothing of runs.
- **Carries.** D6, D12, D13. It narrows "The scaffold submits nothing on the provider". From requirements.md, stage 16.
- **Depends on.** Stage 15.

### Stage 17: Hand-off: the draft

- **Demo.** Open a draft: its copy and a status file appear under `.studio/handoff/`. Change a step in the copy with an editor and save: the panel shows the change at once, that step unverified, and the status file names it. Save the copy with your login in a sentence: the draft stays, and the panel names the line. Change a label in the panel while a script saves another step into the copy: both are in the draft.
- **Adds.** The watched copy of the open draft, its checked way in, both changes kept, and the status file for another program.
- **Leaves stubbed.** Another program still reads no capture.
- **Carries.** D1, D11. R12. It makes automatic what stage 7 does on the author's action. From requirements.md, stage 17.
- **Depends on.** Stages 7 and 14.

### Stage 18: Hand-off: captures

- **Demo.** Start the studio in a checkout that holds copies of captures from the last session: they are gone until the first signed-in page has loaded, then back. Mark a value that one capture holds: the capture and its copy hold the placeholder, in this checkout and in a second one. Put a capture from another studio into `incoming/`: it is listed as from elsewhere. Put a page saved by a browser there: it is refused.
- **Adds.** Copies of captures for another program, only after the session's check, kept in step in every checkout; captures that come in from another studio.
- **Leaves stubbed.** Nothing of the hand-off.
- **Carries.** D11, D9. R12. From requirements.md, stage 18.
- **Depends on.** Stages 6 and 17.

### Stage 19: Offline checks

- **Demo.** Without signing in, check a written guide against its fixtures: the panel gives a verdict per saved page, marked as from a saved page, and no step changes its verified state. A fill on a menu that a script draws is reported as inconclusive; one on a saved menu without its option as failed. Show the test behind a recording proxy: showing a saved page sends no request.
- **Adds.** A saved page shown in the guide window in place of a live one, compiled only into the studio's build; the check of a guide against saved pages; a scrubbed capture that keeps its step verified when the check still shows the step.
- **Leaves stubbed.** A saved page has no expected outcome yet.
- **Carries.** D4. R14. From requirements.md, stage 19.
- **Depends on.** Stages 5, 12, and 14.

### Stage 20: Situations

- **Demo.** Capture a form opened without presets and name its situation; say what the guide should show on it. Write the guide: the manifest lists the fixture with its situation and its outcome. Change a marker so that the outcome changes: the offline check and `go test` both report it. Change an interruption so that it is found on another guide's page: **Write guide** names that guide's fixture.
- **Adds.** A capture's situation and expected outcome; the same comparison as a test over `testdata/guides/`; a changed profile written only when every guide's saved pages still agree.
- **Leaves stubbed.** Alternatives inside one step of a recipe, which no stage plans.
- **Carries.** D5. R13. From requirements.md, stage 20.
- **Depends on.** Stages 13 and 19.

### Stage 21: Prefill mapping

- **Demo.** On a guide whose steps pass, give an example address with two parameters: the panel says how many loads it takes, maps each parameter to the field that it changes, and asks what each carries. Confirm: the opening address is built, and both steps are verified from the prefilled and the plain page. A parameter that changes nothing is reported as not mapped.
- **Adds.** The opening address built from one example, in place of naming query parameters by hand.
- **Leaves stubbed.** Nothing.
- **Carries.** D14. R17, R6 for the opening address. From requirements.md, stage 21.
- **Depends on.** Stage 12.

### Stage 22: Value gaps

- **Demo.** Pick a field that needs a value the app does not provide; name it and give a stand-in. **Verify this step** fills the stand-in. The panel lists the gap as the change that the app needs, and **Write guide** is not available while it is open.
- **Adds.** Gaps with stand-ins in a draft, resolved only in the studio's build; the list of changes that the app needs.
- **Leaves stubbed.** The app value itself, which is a change of the app.
- **Carries.** D8. R11. From requirements.md, stage 22.
- **Depends on.** Stages 11 and 14. It is needed before a guide for a provider whose values the app lacks.

### Stage 23: The GitHub guides

- **Demo.** The studio's home screen lists `github-new-token` and `github-review-token` as written, each with its last verification; the project's tests pass with their fixtures; `add-token-guide`'s remaining groups can start.
- **Adds.** The two guides of `add-token-guide`, authored with the studio on GitHub's live pages, with GitHub's profile. The notes list what the authoring must do, such as the test token that the review guide needs.
- **Leaves stubbed.** Nothing.
- **Carries.** Group 6 of `add-guide-studio`, which was withdrawn there. It adds no requirement.
- **Depends on.** Stage 14 at the least. It is last, after the stages that make the authoring easier.

## Order and dependencies

```
1 Scaffold
+- 2 Open or start a guide
|  +- 3 Open the site
|     +- 4 Capture pages
|        +- 6 Privacy evidence
|        +- 7 Drafts that last
|           +- 8 What the page shows
|              +- 9 Repair by pointing
|                 +- 10 Build: pages
|                    +- 11 Build: parts
|                       +- 12 Verify a step (also 6)
|                          +- 13 Site profiles
|                          |  +- 14 Write guide (also 6)
|                          |     +- 15 Test runs -- 16 The submit guard
|                          |     +- 17 Hand-off: the draft -- 18 Hand-off: captures (also 6)
|                          |     +- 19 Offline checks (also 5) -- 20 Situations
|                          |     +- 22 Value gaps
|                          |     +- 23 The GitHub guides
|                          +- 21 Prefill mapping
+- 5 Old studio parts leave the app's build
```

Stages 1 to 14 are a line: each needs the one before it, but for stages 5 and 6, which only need to be done before the stages that name them. After stage 14 the remaining stages are independent of each other except as drawn, and their order is a matter of what is wanted first.

## Where the old studio's code goes

Stage 1 deletes the old studio from the tree: `cmd/guide-studio`'s interface, the package `internal/guidestudio`, the tests of both, the page tests in `app/webkit` that exist only for the old studio, and its documentation. Nothing of it stays behind, unreachable or behind a build tag. What the configuration app uses stays as it is: the guide's engine in `internal/guide` and its window in `app/webkit`, with the few parts there that only a studio calls, which stage 5 deals with.

**For reference, the old studio is on the branch `archive/guide-studio-classic`**, which points at the last commit of `main` before stage 1. Read a file of it with `git show archive/guide-studio-classic:internal/guidestudio/pick.js`, or list it with `git ls-tree -r --name-only archive/guide-studio-classic internal/guidestudio`. A stage that rebuilds a part reads the old code there and writes its own; nothing is merged from the branch.

| Old code on the branch | Of use to |
| --- | --- |
| The pick script: picking, counting, proposals | Stages 4, 8, and 9 |
| The pick script's serializer and scrub; the check for token forms, email addresses, and personal values | Stage 4 |
| The studio's own scrub rules for GitHub | Stage 4, then stage 13 |
| The file watcher | Stage 7 |
| The edits of a recipe: steps, parts, routes | Stages 10 and 11 |
| The values the app fills in | Stage 11 |
| The opening address and its presets | Stage 11, then stage 21 |
| The writer of a recipe, its fixtures, and its manifest | Stage 14 |

The branch is temporary. Stage 14, **Write guide**, rebuilds the last part, and its change has the task to delete the branch.

Alternatives that lost: leaving the old Go code in the tree, unlinked, for later stages to move, because code that nothing runs still has to be read, built, and kept passing; and keeping the old studio runnable beside the new one, because two studios would have to be explained and maintained until the new one caught up.

## What became of the single plan

The rebuild was first planned as one OpenSpec change, `redesign-guide-studio`. It was too large to settle before any of it was built: each correction of one part unsettled another. That change is withdrawn. Its requirements are in requirements.md, each under its stage, and its design and the checks it named are in design-notes.md. No requirement or decision of it was dropped.

## The changes that this roadmap touches

- **`add-guide-studio`** is archived as built, before the first stage's change. Its group 6, the GitHub recipes, moved to stage 23.
- **`add-token-guide`**: its groups 4 to 7 follow stage 23, the GitHub guides. Stage 13 changes three requirements of `token-guide`; it writes them into `add-token-guide`'s spec while that change is open.
