# Design notes for the studio's stages

These are notes, not a design. They keep what the planning of the studio's redesign worked out, for the stage of [roadmap.md](roadmap.md) that reaches each subject: the jobs and outcomes that the roadmap names (J1 to J13, R1 to R19), sketches of the screens, the decisions that were taken, and the mechanisms that were thought through. The mechanisms were written before any of the code and were still being corrected; a stage's own OpenSpec change settles them against the code that exists by then, and where it and these notes disagree, the change wins. "This change" below means the redesign as a whole, which the roadmap now builds in stages. The last section lists the checks that the plan named for each part.

## Context

See proposal.md, Why. The studio of `add-guide-studio` runs the real guide in the configuration app's guide window, picks elements without the click reaching the page, scrubs a page inside the page, and refuses to write a file that holds a token form, an email address, or a known personal value. Those parts work and stay.

What fails is the model that its interface asks the author to hold. The interface is one long form over the recipe file: a card per step with a JSON matcher per control, editors for Done conditions, presets, routes, and scrub rules, and four levels of commitment for every change (typed, applied, saved, written). On a recipe of six steps that is more than a hundred fields over five window heights, in a second window that the provider's window covers when it opens. A count of zero beside a matcher means either that the step belongs to another page or that it broke. Nothing that is not yet verified survives a quit. A page can be saved only inside a named recipe, so mapping an unknown site starts with inventing one.

Constraints that shape the approach:

- The configuration app runs only checked, embedded recipes, and its signed build contains none of the studio's packages, interface, or pick script (`add-guide-studio`, `add-token-guide`).
- The studio presses nothing on the provider's page and reads no token.
- An unscrubbed page never leaves the page's process, and no personal value is written to a file.
- Errors are fixed text.

## Goals / Non-Goals

**Goals:**

The jobs an author brings to the studio, and the outcomes that each needs. Tasks name these by number.

| Job | The author wants to | Done when |
| --- | --- | --- |
| J1 Verify | walk a guide on the live site and get a verdict per step | every step reads pass or fail in the page's words, and the author knows whether a real token exists |
| J2 Locate | see what the guide can no longer find, read, or set, and what is there instead | the author can point at the element without reading the recipe |
| J3 Repair | re-point the broken part and confirm the step, without redoing the rest | the step passes live, its saved page is new, the other steps are as they were |
| J4 Extend | add a field, a scope, or a permission to a step | the guide fills and verifies it, or the missing app value is named |
| J5 Situations | record a page that only some accounts see, and decide what the guide does there | each known situation has a saved page and an outcome that stays checked |
| J6 Hand over | know what changed and that nothing personal is in it | changed files are listed, the check passes, and the author saw what the scrub left |
| J7 Map | walk a site from where its user starts and save each page | an ordered set of clean pages exists, for a person and an agent |
| J8 Inventory | learn what the guide must set and which of it the app supplies | each value has a place on a page, an app value, or a named gap |
| J9 Build | say, per page, what marks it, what to fill, and what to press | the strip walks the page as its user would |
| J10 Prefill | open the form prefilled, once the plain flow works | the steps verify instead of fill |
| J11 Protect | keep their identity out of every file | there is evidence per saved page |
| J12 Resume | go on after a quit, a timeout, or a week | nothing verified is lost, and what is left is listed |
| J13 Pair | give an agent pages and take its draft | the draft is verified step by step with no retyping |

| No. | Outcome | Jobs | Priority |
| --- | --- | --- | --- |
| R1 | One place says, for the current page, which step the guide sees and pass or fail per part, in the page's words. A step on another page is not a broken step. | J1, J2 | must |
| R2 | A walk of the whole guide gives a verdict per step that outlasts the session. By default it stops before any click that submits. | J1, J12 | must |
| R3 | A failure names the element, shows what was expected and what could replace it, and gives the reason. | J2 | must |
| R4 | A recipe that fails the check can still be opened. | J2 | must |
| R5 | A repair is: point at the element, see it pass. Results show where the author works. | J3 | must |
| R6 | The author never has to type or read matcher syntax, routes, ids, option keys, patterns, or query strings. The recipe's text stays reachable. | J3, J4, J9 | must |
| R7 | Capturing a page needs no recipe, name, or address beyond the site. Captures form an ordered flow. | J7 | must |
| R8 | Every capture shows what remains as well as what was replaced. A value learned later is looked for in earlier captures. | J11, J6 | must |
| R9 | From a blank start the studio always shows the next action and what is missing, in view of the page. | J9, J12 | must |
| R10 | Work in progress survives a quit, a closed window, and a sign-in that timed out. | J12 | must |
| R11 | The test values shown are those the open guide uses. A value the app lacks is a named gap, not a refusal. | J4, J8 | must |
| R12 | A draft that an agent wrote is verified step by step with no retyping, and saved pages are safe for an agent to read. | J13 | must |
| R13 | A situation has a saved page and an expected outcome, and can be checked without the account that produced it. | J5 | should |
| R14 | A guide can be checked against saved pages without a sign-in, marked as weaker than a live check. | J1, J5 | should |
| R15 | One summary before the write: changed files, check result, privacy evidence, a test token left over. | J6 | should |
| R16 | A new guide on a known site starts with that site's interruptions and personal-value rules. | J7, J11 | should |
| R17 | Prefill is offered only after the flow works, and the studio maps the parameters by trying an address. | J10 | should |
| R18 | The studio drafts a step's label and by-hand sentence. | J9 | could |
| R19 | A guide shows when it was last verified, and in which situations. | J1 | could |

**Non-Goals:**

- A change of what the guide does for its user. The engine, the page script, and the strip of the configuration app behave as before.
- Alternatives inside one step. A situation is a saved page with an expected outcome, and a guide handles it with a step of its own or leaves it by hand.
- A studio that presses the provider's buttons. Every click that moves the page on stays the author's.
- An editor in the panel for every construct of the recipe format.

## Decisions

### The author works with pages; the recipe format is derived

The panel uses the words of someone who walks through a provider's pages:

| The author sees | What it is in the files |
| --- | --- |
| **Site** | An origin. Its profile is `guides/sites/SITE.json`. |
| **Flow** | The pages of a site in the order they were visited, and the guide's steps on them. |
| **Page the guide works on** | One or more steps of the recipe that the page shows. |
| **Interruption** | A page state: a page that can come at any time and that the guide waits on, such as a sign-in. |
| **Part** of a step | Its marker (Recognize), a field it fills, something it reads, the button that moves on (next action), or the token field. |
| **Capture** | A scrubbed, saved page. A fixture is a capture that was written with a guide. |
| **Situation** | The label of a capture that shows the same page in another condition, with what the guide should do there. |
| **Draft** | A guide in progress, in the studio's store for the user, outside the clone. |
| **Gap** | An app value that the guide needs and the app does not provide, with a stand-in. |
| **Verified** | The studio saw the step pass on its live page. |

The recipe format of `add-token-guide` keeps its steps, page states, readings, fills, and conditions. The studio derives them. A fill still gets its reading and its Done condition from the answer, as the studio already does; the panel now shows the three as one part, "types the token name into Token name; done when the page shows it".

Alternative: keep steps and page states as what the author adds first. Lost: the author had to choose **Add a step** or **Add a page state** before saying anything about the page, and a sign-in page that came first needed a state held in memory.

### One window: the guide window takes a panel from its caller

The guide window of `app/webkit` has two views, the strip and the page. It gains an optional third, the panel, at a fixed width at the window's right edge, full height; the strip and the page take the rest and follow a resize. The caller passes the panel's files and the handler of its messages, as it passes the page scripts today. The studio passes its interface and its router. The panel exists only in a build with the tag `studio`; see "Studio-only code is compiled out of the app". The configuration app's build has the window it has now.

```
+------------------------------------------------------------+-----------------------+
| strip: what the guide's user sees                          |                       |
+------------------------------------------------------------+        panel          |
|                                                            |   (the caller's own   |
|                 the provider's page                        |    files and message  |
|                                                            |       handler)        |
+------------------------------------------------------------+-----------------------+
```

Each view has its own configuration. A message handler belongs to one view's user content controller ([WKUserContentController](https://developer.apple.com/documentation/webkit/wkusercontentcontroller)), so the panel's handler exists in the panel's view only: the provider's page and the strip cannot call it. The window accepts a panel message only from the panel view's main frame on the panel's own origin, serves the panel's files only to the panel's view, and lets the panel navigate nowhere else. The handler's code can run the studio's page calls on the page view of the same window, which is how a click in the panel picks an element on the page.

The strip stays above the page. It shows what the guide's user will see, which is the result that authoring is for. In the studio's mode it no longer names the studio's next action; the panel does.

The studio's first window remains as the home screen. It needs no attention while a work window is open: it shows only which site or guide is open.

The window opens no wider than the screen, with the panel at 400 points and the page no narrower than 760.

Alternatives:

- **Two windows placed side by side**, with the strip pointing into the studio's window. This is the fallback if the panel does not hold up in a visible window. Lost as the first choice: the author's eyes and pointer cross windows for every pick, and two windows drift apart when one is moved or resized.
- **The page inside the studio's own window.** Lost: the guide window's checks of origin, routes, and HTTPS, and its data store that ends with the window, would need a second home.

### Studio-only code is compiled out of the app

`app/webkit` and `internal/guide` are linked by the configuration app, and the studio needs things of them that the app never uses. Until now those sat in the app's build, unused by the app: page calls for the studio (`Run`), start scripts, the reload of a running recipe without a navigation, the question which step's next action the guide would relay, and the host's mode that relays no click. This change would add the panel, the saved page, the lenient parse, stand-ins for gaps, and the reason for a discarded reply.

All of it is compiled only with the build tag `studio`:

- Each studio-only part lives in files that carry `//go:build studio`. Go applies a build constraint to every source file of a package, Objective-C files included ([go command, build constraints](https://pkg.go.dev/cmd/go#hdr-Build_constraints)), so the panel's view, handler, and layout are absent from an untagged build, not merely unused.
- The untagged window and host keep small extension points, such as which window class to make and a step that lays out its views. A tagged file fills them. They name no studio feature.
- `cmd/guide-studio` and the studio's page tests carry the tag. Built without it, `cmd/guide-studio` is a program that says how to run it, `go run -tags studio ./cmd/guide-studio`, and exits with status 2, so `go build ./...` and `go vet ./...` work in both builds.
- `tools/build.mjs` builds the configuration app with an explicit, empty list of build tags. A flag on the command line takes precedence over `GOFLAGS` ([go command, environment variables](https://pkg.go.dev/cmd/go#hdr-Environment_variables)), so a build environment that sets the tag cannot bring a studio part into the app.

What ships is what is tested:

- `go test -race ./...`, without the tag, runs every test of the engine, the host, the page script, and the guide window on the build that the app ships. No test of the guide that the app runs needs the tag.
- `go test -race -tags studio ./...` runs those tests again and the studio's own. A test that needs a studio part carries the tag.
- A test asks the Go tool which Go, cgo, and Objective-C files the app's build selects from the two packages, and fails when one of them is a studio file. It asks the same of a studio build and finds each studio file, so the question can fail.
- The signed-build test searches the app's executable for the names of each studio-only part, such as the panel's handler, the lenient parse, and their exported functions, and finds none, also when the build ran with the tag in `GOFLAGS`. It searches a studio build for the same names and finds each.
- The test that the configuration app links none of the studio's packages keeps its control, that the studio does link them, by asking for the studio's dependencies with the tag.

Alternative: leave studio-only options in the app's build, unset, as `Run` and the start scripts were. Lost: the signed app would carry a view with a message handler, and a way to show saved text as a provider's page, with only the absence of a caller between them and a user's session. A build tag costs a second test run and a second build of two packages; the shared tests run in both.

### The screens

These are sketches of content and order, not of looks. The left part of each work-window sketch is the provider's page and is left out after the first.

**Home.** Guides, sites, and one field.

```
+--------------------------------------------------------------------------------+
| Guide studio                                                                   |
|                                                                                |
| ! A full run submitted "Generate token" at example.com. A test token           |
|   "guide-studio test 2026-12-01" may exist. Delete it there.                   |
|                                              [ Deleted ]  [ Nothing was made ] |
|                                                                                |
| GUIDES                                                                         |
|  example-new-token     v7   6 steps   verified 2026-12-01, 2 situations [Open] |
|  example-review-token  v2   5 steps   draft: 2 things left              [Open] |
|  other-token           new  3 steps   draft: 5 things left              [Open] |
|                                                                                |
| SITES                                                                          |
|  example.com   3 interruptions, 19 personal-value rules   13 captures   [Open] |
|  other.org     no profile yet                              2 captures   [Open] |
|                                                                                |
| Explore a site  [ https://                                      ] [ Open ]     |
|  Any page of the provider's site. Sign in there and capture pages as you go.   |
+--------------------------------------------------------------------------------+
```

**Exploring a site.** No guide exists. The panel records the flow.

```
+----------------------------------------------------+---------------------------+
| other.org                                          | other.org · exploring     |
| No guide yet.                          (the strip) |---------------------------|
+----------------------------------------------------+ NEXT                      |
|                                                    | Capture this page, or go  |
|                                                    | on to the token page.     |
|                                                    |  [ Capture this page ]    |
|                                                    |                           |
|              the provider's page                   | FLOW                      |
|                                                    |  1 Sign in     interrupts |
|                                                    |  2 Settings    captured   |
|                                                    |  3 API tokens  this page  |
|                                                    |                           |
|                                                    | PERSONAL VALUES   3 found |
|                                                    |  [ Mark one on the page ] |
|                                                    |  [ Check for a value ]    |
|                                                    |                           |
|                                                    |  [ Start a guide here ]   |
+----------------------------------------------------+---------------------------+
```

**A page that the guide does not know.** One question, then one per pick.

```
---------------------------+        ---------------------------+
 other-token · draft       |         other-token · draft       |
---------------------------|        ---------------------------|
 WHAT IS THIS PAGE?        |         YOU PICKED                |
 "Create API token"        |         the field "Token name"    |
                           |                                   |
 ( ) The guide works here  |         WHAT DOES THE GUIDE DO?   |
 ( ) It interrupts: a      |         (o) Types a value here    |
     sign-in, a code, a    |             [ token name     v ]  |
     confirmation          |         ( ) Only checks it shows  |
 ( ) Neither; just         |         ( ) Something personal    |
     capture it            |                                   |
                           |          [ Add ]  [ Pick again ]  |
---------------------------+        ---------------------------+
```

For a menu or a group of choices set from an app value, the second question is which option means each value, as a choice among the options that the page shows:

```
 the menu in "Contents"
 Chooses the option for  [ contents level  v ]
   read   means  [ Read-only       v ]
   write  means  [ Read and write  v ]
   none   means  [ No access       v ]
```

**A known page: verdicts, a failure, and its repair.**

```
---------------------------------+
 example-new-token · v7 + draft  |
---------------------------------|
 NEXT                            |
 Repair "Expiry" below, or run   |
 the guide.        [ Test run ]  |
                                 |
 THIS PAGE                       |
 1 Name and expiry        FAILS  |
   ok  marked by the heading     |
       "New token"               |
   ok  Token name: found,        |
       as wanted                 |
   !!  Expiry: not found         |
       looked for the element    |
       with the id               |
       "token-expiration"        |
       [ Show on the saved page ]|
       Could be:                 |
        > the group "Expiration" |
        > the menu "30 days"     |
       [ Use ] [ Point at it ]   |
 2 Repository access      passes |
 3 Permissions            passes |
 4 Generate token         passes |
   presses "Generate token";     |
   creates a token               |
                                 |
 NOT ON THIS PAGE                |
 5 Confirm   shows after step 4  |
 6 Use the token   another page  |
                                 |
 WHAT IS LEFT (1)                |
  - verify step 1 on this page   |
---------------------------------+
```

Pointing at an entry under "Could be" outlines that element on the page. **Use** or **Point at it** changes only where the part is.

**A run.** A test run, and what the panel says when the author clicks the button that it guards.

```
---------------------------------+     ---------------------------------+
 TEST RUN        stops before a  |      TEST RUN                        |
                 click that      |      !! Your click on "Generate      |
                 submits         |         token" was held back.        |
 1 Name and expiry    verified   |         A test run stops before a    |
   filled 2 fields, both as      |         click that submits. Nothing  |
   wanted                        |         was sent to example.com.     |
 2 Repository access  verified   |                                      |
 3 Permissions        verified   |         This button submits the      |
   also without presets          |         form. From here a real token |
 4 Generate token     found      |         named "guide-studio test     |
   The run stops here: the next  |         2026-12-01" may be created.  |
   click submits the form.       |         [ Submit for real ]          |
   A click on that button is     |         [ Stay in the test run ]     |
   held back and explained here. |                                      |
 5 Confirm            not reached|      4 Generate token     found      |
 6 Use the token      not reached|      5 Confirm            not reached|
                                 |      6 Use the token      not reached|
 [ Run again ] [ Full run... ]   |                                      |
---------------------------------+     ---------------------------------+
```

**A capture's privacy evidence.**

```
---------------------------------+
 CAPTURE 3  API tokens           |
 REPLACED                        |
  login "example-user"  x 23     |
  user id "1234567"     x 6      |
   (values show only while the   |
    session knows them)          |
  session values        x 41     |
  email addresses       x 1      |
 WHAT REMAINS                    |
  [ Show the saved page ]        |
  Check for a value:             |
  [ Example Person          ]    |
   found in 0 of 13 captures     |
 Later values are looked for     |
 here too.                       |
---------------------------------+
```

**Write guide.** The token's reminder shows here too and does not hold the write.

```
---------------------------------+
 ! A full run submitted          |
   "Generate token" at           |
   example.com. A test token     |
   "guide-studio test            |
   2026-12-01" may exist. Delete |
   it there.                     |
   [ Deleted ] [ Nothing made ]  |
---------------------------------|
 WRITE GUIDE  example-new-token  |
  ok  recipe check passes        |
  ok  6 of 6 steps verified      |
  ok  no gap                     |
  ok  13 captures, no finding    |
 FILES                           |
  replaces guides/example-new-   |
           token.json  v7 -> v8  |
  replaces testdata/.../name-    |
           expiry.html           |
      replaced: login x 23,      |
      session values x 41        |
      [ Show the saved page ]    |
  adds     testdata/.../name-    |
           expiry--unprefilled   |
           .html                 |
 [ Write guide ]                 |
---------------------------------+
```

### What the panel says about a page

For each count of the page the studio already asks the page script's matcher code how many elements each matcher finds. The panel turns that into a verdict per part and per step, and it describes a part by what its matcher names: "the field labelled Token name", "the button Generate token in the dialog New personal access token", "the element with the id token-expiration". The matcher itself shows under the part's details.

**Should this page show the step?** Each capture that was taken with a guide open records that guide and every step and interruption of it whose marker the page showed, whichever step the strip offered; the strip offers one step of a form that shows four. A capture taken while exploring records that no guide looked at it and decides nothing here. The manifest carries the record for a fixture. Before the panel reports a step that the guide does not find, it looks at the saved pages of the same page as the one in the window: those with the same page key. The key is the scrubbed address's path with each placeholder reduced to its kind, because a placeholder's number depends on the order in which a session met its values, and with every other segment as it is, so that a wizard's `/wizard/1` and `/wizard/2` stay two pages. A route is too wide for this: one route, such as `/wizard/*`, covers both.

- The step showed on every such saved page: this page should show it. Not found means broken.
- It showed on some: it shows only in some conditions, such as a dialog after a click. Not found means not showing yet.
- No saved page with that key shows it: it is on another page.
- A step with no saved page at all, as in a draft that another program wrote, is listed as not yet seen.

Alternative: treat every unrecognized step as passed, as the engine does for its user. Lost for the studio: it is right for a user on a wizard's second page and wrong for an author who needs to learn that a marker broke.

**The reason for a discarded reply.** The host discards a reply of the page script that breaks one of its rules, and the strip then says only that the page does not match the guide. In the studio's mode, which exists only in a build with the tag, the host also keeps which rule it was, as one of a fixed list of texts with the step's and the reading's names from the recipe, and never a value from the page. The configuration app's strip does not change.

**Candidates.** For a part that is not found, the pick script lists elements of the same kind as the part's saved element (a text field for a text field, a button for a button), ranked by shared label words, the same section, and position, and returns a description and a matcher for each, never an element's value.

### A repair changes where a part is, and nothing else

Re-pointing replaces the part's matcher. A fill's own reading follows it, as today. The step becomes unverified; the panel offers to verify it on the spot, which fills it and judges it as a run does for one step.

A click in the panel that starts a pick puts the page into pick mode; the pick's result shows in the panel. **Pick a container** and **Use as the scope of the next pick** go away as choices. The pick script tries the element, then the element around it, and prefers a matcher that does not hold the control's current value: a menu button named for its chosen item, such as "30 days", is matched by the element around it or by its label. It still scopes a matcher to the step's marker when the plain one finds several.

### What the panel edits, and what stays in the file

The panel has a control for: a page's marker; a field that the guide fills by typing text or a date, choosing an option for an app value or a fixed option, or checking a box; a thing that the guide only checks is shown; the button that moves on, and whether it submits; the token field; a step's label and by-hand sentence; the order of steps; removing a step or a part; an interruption; a personal value.

Everything else of the format is written in the draft's file: a matcher scoped by hand or written as CSS, a fill that prepares another, an option that shows a date field, a next action's conditions, an action offered only after a fill, what the page adds by itself, a Done condition with another operator, and a scrub rule's pattern beyond what marking a part derives. The panel describes each in a sentence, verifies it with the rest, and names the file. An agent or a person writes them there; see "The hand-off with another program".

The guide runs only on its routes, so a route is added when a page gains a step, before the step runs there: the page's path with each all-digit segment as `*`. The studio's own count runs on any page of the origin. When it finds a step's marker of another program's draft on a page that no route covers, the panel offers to add the page.

Alternative: a panel control for every construct, as the first studio had. Lost: every pick asked eight questions so that a few guides could answer two of them, and the author still needed the format's rules to answer.

### The store holds the work; the clone holds checked copies

Drafts and captures are the author's work and must survive a removed worktree, so both live in the studio's store for the user. A program that works in a checkout sees neither: it sees copies that the studio puts into that checkout after its checks.

**The store** is `STUDIO`, which is `~/.local/state/agent-credentials-broker-studio`: the project's place for a user's state, beside the broker's own state directory and apart from it, so that the studio never touches what the daemon keeps. `GUIDE_STUDIO_STATE`, an absolute path, names another directory; the tests always set it. Only the studio writes the store, and it makes its directories readable by the user alone.

| Path in the store | What it is |
| --- | --- |
| `STUDIO/sites/SITE/captures.json` | The site's flow: per capture, its file, its scrubbed address, its place in the order, the steps and interruptions that the guide showed on it, its situation and expected outcome, where it came from, and its scrub report as kinds, placeholders, and counts. |
| `STUDIO/sites/SITE/NNN-NAME.html` | A capture: a page scrubbed in the page and checked before it was written. |
| `STUDIO/sites/SITE/profile.json` | The working copy of the site's profile, when it differs from `guides/sites/SITE.json`. |
| `STUDIO/sites/SITE/open` | Which studio has the site open: its process and its checkout's path. |
| `STUDIO/sites/SITE/checkouts.json` | The checkouts that hold copies of this site's files. |
| `STUDIO/drafts/SITE/NAME/recipe.json` | The draft: a recipe file as `guides/NAME.json` would hold it, which may be incomplete, plus `gaps`. |
| `STUDIO/drafts/SITE/NAME/verified.json` | Per step: the date it was verified, the digest of what was verified, and its captures by name and digest. A capture that is scrubbed again takes its new digest here. |
| `STUDIO/drafts/SITE/NAME/last-run.json` | The verdicts of the guide's last run: per step, what passed, each failing part with what was looked for, and what was not reached. Kept for a written guide too, and through **Write guide**. |
| `STUDIO/drafts/SITE/NAME/base.json` | What the draft started from: the version and a digest of the written recipe and of the profile, or that it started from nothing. |
| `STUDIO/test-tokens.json` | Each full run that the author has not yet settled: its guide, its site, its date, the labels of the submitting actions that it was about to send and that it saw sent, and the test token's name where it filled one. |

**The clone** keeps one directory of the studio's, the work area `.studio/`, which Git ignores by the project's `.gitignore` and by a `.gitignore` of `*` that the studio writes into it. It holds only what another program needs, all of it under `.studio/handoff/`, and it goes when the checkout goes:

| Path in the clone | What it is |
| --- | --- |
| `.studio/handoff/SITE/NAME/recipe.json` | The copy of the open draft for another program to read and change. |
| `.studio/handoff/SITE/NAME/status.json` | Written by the studio only: per step, verified or not, with the date and the capture's name; each failing part with what was looked for; what is left; each gap. |
| `.studio/handoff/SITE/profile.json` | The copy of the site's profile, likewise to read and change. |
| `.studio/handoff/SITE/captures/` | Copies of the site's captures and of `captures.json`, to read. |
| `.studio/handoff/SITE/incoming/` | Where a person puts a capture that another studio made. |

Beside these, the clone holds what **Write guide** writes: `guides/` and `testdata/guides/`.

**A capture's copy comes after the check.** A capture reaches the store only scrubbed and checked. Its copy reaches a checkout only after a check with the personal values of the session that copies it:

- A capture made in this session is copied when it is written: it was just checked with what the session knows.
- A capture from an earlier session is copied only once this session has its personal values and has looked through the store with them (see "Privacy evidence"). A session has its values when the profile's rules found at least one on a loaded page, which a sign-in page does not give, or when the author says in the panel that the site shows nothing personal, as for a site without a sign-in. When a studio opens a site in a checkout, it first removes the copies of that site's captures there, also those that the last session left, and puts them back after that look. Until then the panel says how many captures wait and for what. So every copy that is there while a studio runs has passed that session's check.
- When a later look scrubs a capture again, the studio replaces its copy; when a capture has a finding that the look cannot remove, the studio removes its copy. It does this in every checkout that `checkouts.json` lists and that still exists, so a copy in another worktree does not keep a value that the store no longer holds.

**How a draft finds its checkout again.** It does not need to. Drafts and captures are keyed by their site and the guide's name, and the studio, which starts only in a clone of this project, reads the store from whichever clone or worktree it runs in. Removing a worktree removes its copies and leaves the store: the draft opens in the next checkout with its steps still verified, because their captures are in the store.

**Two clones.** They share the store, so two things keep them apart:

- **One studio per site.** A studio that opens a site, or a guide of it, writes `open`. A second studio that finds it, with its process still running, says in which checkout the site is open and shows its drafts and captures without changing them or the profile. A file of a process that is gone is taken over. The marker is per site because the guides of a site share its profile and its captures.
- **The draft's base.** A draft of a written guide records the version and a digest of the recipe and the profile it was copied from. In a checkout whose written files are others, on another branch or at an older commit, the panel says which version each has, and **Write guide** waits until the author chooses to write over that checkout's files. Which steps the draft changes is always worked out against the checkout at hand.

**One writer, and a checked way in.** The store has one writer, the studio that has the site open, so a change of the author's is a read, a change, the check for token forms, email addresses, and personal values, and a rename, with nothing to race. Another program never writes the store. It changes the copy in the work area, and the studio takes that change in:

1. The watcher sees that the copy is not what the studio last put there.
2. The studio decodes it and checks it as it checks its own writes. Text that is not a recipe, or that holds a token form, an email address, or a personal value, is not taken in: the draft stays, and the panel names the failure or each kind and line. The copy stays as the other program left it, in the clone, for that program to fix.
3. Otherwise the copy's content becomes the draft, and the steps it changed become unverified.

A change of the author's must not undo this. Before the studio puts a new copy in place, it exchanges the staged copy with the file in one step and looks at what it took out; macOS swaps two files atomically on a file system that supports it (`renamex_np` with `RENAME_SWAP`, in the macOS manual page `rename(2)`). If what it took out is what it last put there, it is done. If not, another program finished a write in between, and that content is in the studio's hands: it goes through steps 2 and 3, the author's action applies again on top of it, and the copy is exchanged again. If the action no longer fits, such as a new label for a step that the other program removed, the other program's content becomes the draft and the copy, and the action is refused with fixed text. So a finished write of another program is never lost and never passes unchecked. On a file system without the exchange, the studio cannot keep that promise, so it does not make it: the copies are for reading only, the watcher takes no change of a draft's or a profile's copy, and the panel and the status file say so.

Opening a written guide makes no draft. The first change copies `guides/NAME.json` into a draft; a run's verdicts make only `last-run.json` and the status file. **Write guide** removes the draft's recipe, its base, and its record of verified steps, and only when the draft is still the one that it wrote; a change taken in during the write stays a draft. `last-run.json` stays until the guide's next run.

A written guide's files can change on disk while the studio runs it, by an editor or a branch switch. The studio applies a file that is a recipe: all of it when it passes the check, its complete steps when a step fails, with the failures listed. A file that is not a recipe, such as half a save, leaves the guide running as it was. With a draft open, the changed files become what the draft is compared with, and the draft stays.

A draft may fail the recipe check. The studio parses a draft with a lenient parse of `internal/guide`, compiled only with the tag: it rejects text that is not a recipe, an unknown key, and a wrong type, each as a failure at its path, as the strict parse does. Where the strict decoder gives up on a step that lacks a required field, such as its by-hand sentence, the lenient one keeps the step and records the failure. It then sorts the check's failures by step. The engine runs the steps without a failure; the others are listed as incomplete. A copy that is not a recipe at all leaves the draft as it was. The configuration app has only the strict parse.

Alternatives:

- **A draft under `guides/`**, with a loosened check. Lost: a build would embed an unfinished guide.
- **A draft in the clone's work area.** Lost: a worktree is removed when its branch is done, and unfinished work went with it.
- **A link from the work area into the store**, so that another program edits the draft itself. Lost: its write would reach the store before any check for personal values, outside the clone, and it would race the studio's own writes with nothing to settle the race.
- **Captures in the clone's work area**, with only drafts in the store. Lost: a draft would outlive its worktree and its verified steps would not, so a removed worktree would cost a walk of every guide in progress.
- **Captures in the store, read from there by other programs.** Lost: a program would read a saved page that no check of the running session has seen. The copies cost disk space and a list of checkouts to keep in step.
- **A store per clone**, keyed by the clone's path. Lost: a new worktree has a new path, which is the case the store is for.
- **A draft that Git tracks**, in a directory the build ignores. Lost: it would tie a draft to a branch, and a draft is finished by being written, not by being merged.

### Verification, runs, and the one write

**Verified** is a fact about one step's content on a live page, defined in the spec, with captures in the store to show for it. The studio judges each part by what it is, with the rules that decide today whether a step may be saved: a count and a list reading may find any number, and a part that an earlier fill of the step brings up may be absent before that fill. A step that only names what to do by hand is verified when the guide shows it.

A fill is judged by the guide's own bookkeeping, not by the step's whole Done condition, which may wait for more than the fills, as a wizard's step that is done only when its Next link is gone. The host calls for a fill when a Done condition on the fill's reading fails, and the page script reports whether a fill set its field. A step's fills are proven when, on a live page, the host called for each of them at least once, the studio ran it, the script reported its field set, and the host then called for none. Two fills may share a reading: one that adds a permission's row and one that sets the row's level. The first is proven by the second's control being there after it, not by the shared reading, which still differs until the level is set. A fill that the host does not call for is not proven, also when the page is in a state that the step accepts: a fill that chooses All repositories is not called for while the page shows another choice that Done allows, and the panel says which state to put the page in. The next action is checked apart, as found and offered.

A fill is proven only from a page that needs it. Where the page already shows what the guide wants, as a form whose expiry opens at the test value, the guide offers no fill, and the panel says how to give it work: change the test value, or set the field to something else on the page.

The studio captures a fill step twice: as the fill finds the page, which is the step's fixture and what a test runs the fill on, and when its fills have finished. For a preset step the page as the opening address shows it is the fixture, and the plain page before the fill is its situation `unprefilled`.

The studio records the fact with a digest of what decides whether and how the step runs: the step, its place among the steps that a page shows together, the recipe's origin, the route of its page, and, for a step with preset fields, the opening address. The guide offers the first step that is not done, so moving a step changes what the guide offers on a page that shows several: the moved step and each step it passed become unverified. A change of any of these, by the panel or by another program, makes exactly those steps unverified. A step of a written guide that the draft does not change is verified by its fixture, with the manifest's date.

A **run** is the guide's own walk, driven for the author: on each page the studio reads the page, presses **Fill this step** itself where the step has fields to set, which presses nothing on the page that submits, and records the verdict. The author makes each click that moves the page on, when the panel says so. A guide with preset fields is walked twice, once from the opening address and once from the same page without its parameters, which the studio loads as it loads **Open with presets** today.

A **test run** stops at the first step whose next action the recipe marks as submitting, and stays open there. Its guard does not depend on which step the guide offers at the moment. When the run opens, and again as each document starts, the studio gives the pick script's listeners what they need to decide by themselves at the moment of an event: the markers of the recipe's steps and of the interruptions, and the matchers of every submitting next action of the recipe. At a click or a submission, the listener looks at the page as it then is. If it shows a step's marker and no interruption's, the listener holds a click on a control that submits a form, by its effective type and the form it belongs to, which may be named by an attribute and not by position; the submission of a form, as the Enter key in a field causes; and a click on an element that one of the submitting matchers finds, which covers a button that submits by script. A click on a submit control is held as a click, so no submission follows it. The recipe's one next action is not enough: a page can have a second button that submits the same form, and the author can click a later step's button early. The listener keeps what it held in the guide's content world, the clicked element, or the form with the control that caused its submission, if any, and reports the hold to the studio. The panel says at once what was held back, why, and that nothing was sent, so a click never just disappears. It says what is known, that this submits; whether this click or a later one creates the token depends on the provider. On a page that shows an interruption or no step, nothing is held, so the author signs in as on any page. A button that submits by script and that the recipe does not name is not held; the panel says so before a draft's first run.

**Submit for real** is offered with that message, and only then. It says that it submits to the provider and what may follow. On the author's one click, the studio first writes to the run's reminder which action it is about to send, and the pick script then sends what it kept, once, and forgets it: a click on the kept element, or, for a held submission, a request to the kept form to submit with the kept control, which runs the page's own validation and handlers as the Enter key would have. If the element or form is no longer in the document, because the page drew itself again or moved on, the script sends nothing, and the panel says to click the button on the page. The host stays in the mode that relays nothing, and the script uses no matcher to find a target again, so neither the strip nor a changed page can send the click elsewhere. This is the one thing that the studio sends: the author's click, on a button whose name says what it does, of something that the author already did on that very page.

A **full run** goes on past that step, by **Submit for real** or, when the author asked for a full run by name, by the author's own click on the page with nothing held back. The reminder is written when the full run starts, so a quit right after the click does not lose it. Every run fills a test token name, `guide-studio test` with the date, through the token name's test value, so a token that a run creates is always named as a test. Not every guide creates one: a review guide's **Update** changes the token that the author opened, and only **Regenerate** gives it a new value. So the reminder says which submitting actions the run was about to send and which it then saw sent, by their labels, and the test token's name where the run filled one. A click that only opens a dialog and a quit before the page answered both read as "may have been sent"; it names no token that the author opened, because that name is a personal value. The studio reads no token. The reminder stays in `STUDIO/test-tokens.json`, on the home screen and at the top of the panel, until the author says that what was made is deleted or undone, or that nothing was made. It does not hold **Write guide**: a guide whose steps are verified is no less correct while a test token exists.

**Write guide** is the only write into `guides/` and `testdata/guides/`. Its conditions are in the spec. Before it writes, its summary shows each fixture's scrub report, as kinds and counts, and offers the saved page; this is where a fixture is reviewed before it reaches the repository. The writer refuses before touching anything and stages every file beside its place. It then replaces, in this order, the guide's fixture directory, the site's fixture directory, the profile, and the recipe, and keeps what each replaced until the last one succeeded. When a replacement fails, it puts the kept files back in reverse order. If putting back fails too, it names each file that was written and each that was not, and the fixture test fails on the mismatch until a write succeeds. It writes:

| File | Content |
| --- | --- |
| `guides/NAME.json` | The recipe, version raised by one when it changed. |
| `guides/sites/SITE.json` | The profile, when it changed. |
| `testdata/guides/NAME/STEP.html` | The capture on which the step was verified. |
| `testdata/guides/NAME/STEP--SITUATION.html` | Each further capture of the step with a situation. |
| `testdata/guides/NAME/manifest.json` | Per fixture, as before, plus its situation and expected outcome. |
| `testdata/guides/sites/SITE/` | The fixtures and manifest of the profile's interruptions. |

A changed profile reaches every guide of its site, and a page state is recognized before a step. So a profile is written only when the offline comparison of "Situations and offline checks" still gives each fixture of each guide of the site its expected outcome. That comparison is from saved pages, so it is not enough alone: a new or changed interruption is unverified until the studio finds it on a live page, and **Write guide** waits for that as it waits for a step. An interruption that the author marks or re-points on the page is verified at that moment; one that another program changes in the profile's file waits until its page comes up.

A run of a written guide in which every step passes changes no recipe; **Write guide** then offers the new captures as fixtures with their dates, so the manifest shows when the guide was last verified.

Alternatives:

- **Keep the save per step.** Lost: it forced the order save, route, write on every change, and a page state before the first step had to be held in memory.
- **Let a draft be written with unverified steps marked as such.** Lost: the configuration app would embed a step that no page had shown to work.

### Captures, flows, and site profiles

A capture is what a fixture and a snapshot were: the page serialized and scrubbed in the page, checked again in Go, with a report. It no longer needs a recipe. It belongs to a site, takes its name from the page's heading and its scrubbed path, and takes the next number in the site's flow. A second capture of the same page is a new file.

A **site profile** is `guides/sites/SITE.json`: the site's name, its origin, its page states, the routes of the pages that show them, and its `scrub.collect` rules. A recipe uses the profile whose origin is its own; it names no profile. `internal/guide` parses a recipe together with its profile: the profile's page states come first, then the recipe's own, with ids unique across both, and the scrub rules are joined. A guide runs only on its routes, so without the profile's routes a guide that is sent to the site's sign-in page would run nothing there. The profile's routes are kept apart from the recipe's. On a route that only the profile has, the host lets the page script run and the script looks for page states only: it reports no step, so the guide shows none, fills nothing, and relays nothing there, whatever the page shows. Steps stay on the recipe's own routes. This is a change of the page script and of the host, in every build: the host knows a third kind of place, a page on a profile's route only, on which it reads page states and shows nothing else, decided before anything that could name a step, the notice for a page in an unsupported language included. The check of the opening address and the studio's proposal of a route for a step use the recipe's own routes only. When the author answers that a page interrupts, the profile gains that page's route with the interruption. The host, the page script, and the strip take the result as they take a recipe now. The `guides` package embeds the profiles with the recipes.

The studio's own rules for GitHub move into GitHub's profile. A site without a profile gets an empty working copy when it is first explored, which fills as the author answers that a page interrupts and marks personal values.

**A rule from a marked value.** When the author marks a value, the pick script looks for the same value in the places that stay the same from page to page: meta tags, and attributes of elements that a stable selector names. It proposes a rule for each place, with a pattern derived from the text around the value where the value is only part of the attribute. The author accepts the proposals by their description, "the login, from the page's user-login meta tag". A rule that needs more than that is written in the profile's file.

Alternatives:

- **The profile's states and rules stamped into each recipe at the write**, with a test that the copies agree. Lost: every recipe of a site would carry a copy, each interruption's fixture would be saved once per guide, and a repaired sign-in marker would need every guide of the site written again.
- **Rules kept in the studio's own code**, as GitHub's were. Lost: a site added by an author would have nowhere to keep its rules.

### Privacy evidence

The scrub's report says what was replaced. A personal value shows in a report only in the session that knows it: the files of the store and of the work area hold the report as kinds, placeholders, and counts. Three things say what was not:

- **The saved page, shown.** The panel shows a capture in a sandboxed frame from the saved text, with scripts off and every request blocked by the frame's content security policy. It shows the page's text as a reader would meet it. It lacks the provider's stylesheets, which is fine for this purpose.
- **A search.** The author types any value; the studio searches every capture and fixture of the site in the forms that its check knows (HTML, URL, and JSON escapes) and answers with a count per file. The value joins the session's personal values, in memory.
- **A second look.** Whenever the session gains a personal value, by a mark, a rule, or a search, the studio looks for it in every capture of the site in the store, in the site's fixtures, in the site's drafts and profile, and in the copies in the work area. A capture that holds it is scrubbed again, in Go, with the patterns of the check, and marked as changed, and its copies follow in every checkout that has one. A step that was verified on that capture becomes unverified with that reason, unless the offline comparison of the scrubbed capture still shows the step; only then does the studio record the capture's new digest with the step and keep it verified. A scrub can take away what a matcher needs, such as a login in a heading that marks a step. Until the offline comparison exists, a scrubbed capture always unverifies its step. A scrub changes a capture in place; it is the only thing that does. A fixture in `testdata/guides/`, a draft, or a profile that holds the value is a privacy finding: the studio names the file and line, and **Write guide** waits until it is gone. The studio rewrites no history.

Personal values stay in memory. They come back in a later session when the profile's rules find them on the first signed-in page, and the second look runs then.

A capture that another person's studio made, such as one from an account under another policy, comes in through `.studio/handoff/SITE/incoming/`. The studio takes only a page as it saves one: a file with a script element, an inline handler, or a frame, which the serializer always removes, is refused, and so is one that fails the check with the session's values. A page saved by a browser is not a capture. What it takes, it writes to the store as a capture from elsewhere and removes from `incoming/`; what it refuses stays there with the reason in the panel.

### Situations and offline checks

A capture's situation is a short name, such as `unprefilled`, `menu-open`, or `org-policy`. Its expected outcome names what the strip shows on that page as it is saved, with the step or the interruption it is about: `step` with a step (the guide shows that step, with whatever it offers there), `by-hand` with a step (the guide shows that step's by-hand sentence), `waits` with an interruption, or `no-step` (the guide shows no step, as on a page that it should leave alone). The manifest carries the situation, the outcome, and that id. Losing the expected step is therefore a changed outcome, not a pass. Whether the step can be finished from there is not part of the outcome: a saved page cannot always tell.

An **offline check** shows a saved page in the guide window as the page at its recorded address and runs the guide's read on it. The guide window gains a second studio-only part, compiled only with the tag: a saved page in place of a live one. WebKit loads given HTML as the response to a request for an address ([loadSimulatedRequest](https://developer.apple.com/documentation/webkit/wkwebview/loadsimulatedrequest(_:responsehtml:)), macOS 12), so the page script and the host see the provider's origin and route, and a content rule list ([WKContentRuleListStore](https://developer.apple.com/documentation/webkit/wkcontentruleliststore)) blocks every request the document would make. The first task of that group proves with a recording proxy that no request leaves. If the simulated load does not hold, the check uses what the page tests use: a local HTTPS server for the origin behind a proxy that refuses every other host, trusted by one generated certificate.

The check reports, per saved page, the step that the guide sees, each part's verdict, which fields the guide would fill, and whether the outcome is the expected one. A saved page has no scripts, so a fill on a native control shows and a fill on a menu that the provider's script draws does not. A fill's verdict is therefore apart from the outcome: set, where the saved page shows its effect; failed, where the saved page shows that it cannot work, as a native menu without the option; and inconclusive where the page cannot tell. So a provider's saved pages prove what the guide recognizes and which fields it finds differing, and the hand-made pages, which keep their scripts, and the live page prove that a fill works. No offline result verifies a step.

The same comparison runs as a page test over `testdata/guides/`, so a recipe change that breaks a situation's outcome fails `go test` as well.

### Gaps and test values

The app values are a fixed list in Go, and the recipe check refuses any other name. That stays for a written guide. A draft may declare `gaps`: a name, a kind from the kinds that app values have, a stand-in, and a note. The lenient parse accepts a gap's name where an app value goes, and the host resolves it to the stand-in; both exist only in a build with the tag. The strict parse knows no `gaps` key, so a draft with a gap cannot be written.

The panel lists each gap as the change that the app needs: the value's name and kind, the steps that use it, and a line for the configuration that must supply it. The status file holds the same list. When a later build of the studio knows the name, the gap closes on the next load.

A stand-in is text of the draft and is checked for personal values as any of it.

The test values in the panel are the values that the open guide names, with the configuration app's defaults, and its gaps. A guide for another provider no longer shows GitHub's permissions.

### The hand-off with another program

An agent cannot sign in or see the live page. It can read the copies of the captures in `.studio/handoff/SITE/captures/` and read and change the copy `.studio/handoff/SITE/NAME/recipe.json`. It never reads or writes the store. The loop:

1. The author explores the site and captures its pages.
2. The agent reads the captures and writes or changes the copy, including the constructs that the panel does not edit.
3. The studio checks the copy, takes it in as the draft, and runs it at once. Each step is unverified; the panel lists them, and a test run walks them.
4. The status file says, per step, what passed and what was looked for and not found, with the names of the captures. The agent reads it and changes the copy; only the changed steps become unverified again.

The status file names recipe parts and capture files. The check that guards every write keeps personal values out of it.

### The opening address comes last

A draft opens on the address the author explored, and its opening address stays plain until its steps pass. Then the author gives one example address with the provider's parameters, from the provider's documentation.

A reading returns a state, never a field's text. A text field's reading says only whether it equals the app's value, so it is the same for an empty field and for the example's `name=demo`; and a provider may show a parameter in another form: GitHub shows a date for `expires_in=30`. So the studio compares neither values nor readings. The pick script computes, in the page, a digest of what each fill's control shows: its text, and the live value and state of each control inside it, such as the date field in an expiry's element, with a state of its own for a control that is absent. The digest is salted with a random value that the studio makes for this mapping and forgets after it. The studio loads the page once without parameters and once with each parameter alone, and maps a parameter to the one field whose digest differs from the plain page's. A parameter that changes no field is not mapped: it sets nothing, or it sets what the page shows anyway, as `expires_in=30` does on a form that opens with 30 days, and the panel says to try another value. A parameter that changes several fields is not mapped either. What the studio cannot map, the draft's file can still state. Only digests leave the page. Loading each parameter alone also keeps two parameters with the same value, such as two permissions set to `write`, apart. For each mapped parameter the studio proposes what it carries: an app value whose text, with the current test values, is the example's value, or else the example's text as fixed text. The author confirms or chooses another app value, such as the expiry in days for `expires_in`. The proof is the verification that a preset step needs anyway: the built address, with the test values, must bring the step to done without a fill.

The mapped fields become preset fields, and their steps are verified from both the prefilled and the plain page.

Alternative: try guessed parameter names against the provider. Lost: it loads the provider's page many times to learn what one line of its documentation says.

### Architecture model

No change. The studio is a developer tool that the C4 model in `docs/architecture` does not show, and the configuration app's relationship to the provider is as `add-token-guide` adds it.

## Risks / Trade-offs

- **The store holds saved pages of a provider, outside any repository.** → A page reaches it only scrubbed in the page and checked in Go; every later look scrubs or flags what a new value shows; the directories are readable by the user alone; and `GUIDE_STUDIO_STATE` moves the store for anyone who wants it elsewhere. Deleting a site's directory in the store deletes its captures.
- **Copies in several checkouts fall out of step.** → The store lists the checkouts that hold copies, and a look that changes or flags a capture replaces or removes its copies in each that still exists. A checkout that was moved keeps stale copies until a studio runs there or it is removed.
- **Two checkouts share one store.** → One studio at a time changes a draft, and a draft whose base is not the checkout's written guide waits for the author's choice before it writes.
- **Earlier captures are not copied until a page of the site has loaded.** → An agent that starts before the author has opened the site reads no capture of an earlier session; the panel says what is waiting and why.
- **Two builds of two packages.** A studio-only part could be added without the tag, or a shared test could pass only with it. → The untagged test of what the window and the host may have, the signed-build search for each part's names, and the shared tests running in both builds.
- **The studio sends one click.** → Only from **Submit for real**, which the panel offers only after it held something of the author's, and only to that very element or form, once.
- **A profile change reaches every guide of a site.** → A profile holds only page states and scrub rules. The fixture tests of each guide run with the profile, and an interruption's fixture is checked when it changes.
- **A derived matcher is not the one a person would choose.** → The panel says what it matches in words and outlines it on the page, the step must pass before it is verified, and the draft's file can hold any matcher.
- **An offline check passes where the live page would fail.** → Every offline verdict is marked as from a saved page, and none verifies a step.
- **The test run's guard cannot see a button that submits by script and that the draft does not name.** → It holds every form submission and every control that submits by its markup, and the panel says what it cannot see before a draft's first run. A token made that way still carries the test name; the author tells the studio.
- **Mapping an example address loads the provider's page once per parameter.** → The loads are of the form's own address in the author's session, their number is the example's parameters plus one, and the panel says how many before it starts.
- **Another program writes the copy at the moment the studio replaces it.** → The exchange hands the studio whatever the file held, so a finished write is checked, taken in, and kept. A program that writes through a descriptor it opened before the exchange and finishes after the studio looked can still lose that write; an editor or an agent that saves a file whole does not work that way. A checkout on a file system without the exchange has no hand-off back to the studio, only copies to read.
- **Another program writes something personal into a copy.** → The copy is in the clone's work area, which Git ignores, and the studio takes nothing of it into the store or the repository until it passes the check. The studio cannot keep another program from writing a file in the clone.
- **The second scrub in Go differs from the scrub in the page.** → It replaces exactly what the Go check finds, and the check runs again afterwards. The Go check already decides what may be written.
- **A panel in a visible window behaves differently from a hidden one**: focus between three views, the edit menu, a small screen. → The first task group opens it visibly; the fallback is two windows side by side.

## Migration Plan

No guide has been written with the first studio, so no recipe or fixture moves. The project's `.gitignore` gains `/.studio/` and drops `/.studio-snapshots/`; a clone that has that directory can delete it. GitHub's scrub rules move from the studio's code into `guides/sites/github.json`. The studio is run with `go run -tags studio ./cmd/guide-studio`; the project action and `AGENTS.md`, which names the test commands, change with it.

## Open Questions

- The panel's width and the smallest screen on which the window is usable are settled when the window is first opened visibly.
- Whether the home window hides while a work window is open, or only stays behind it.

## Candidate ADRs

- **A guide is drafted in a store for the user, outside the repository, with its saved pages, and written whole when every step is verified on its live page; another program works only on checked copies in the clone.** A save per step into `guides/`, a loosened check, a draft in the clone, and a store that other programs read all lost, and every later authoring feature builds on the store, the copies, and the draft's base.
- **A site's shared page states and scrub rules live in one profile file that the build embeds with the recipes.** Copies per recipe lost, and the choice changes what a guide is for every later provider.
- **Code that only a developer tool uses, in a package that the signed app links, is compiled only with a build tag, and the app's tests run without it.** Unset options in the app's build lost, and the rule binds every later tool that reuses the guide window or the host.

## Checks that the plan named

Grouped as the single plan had them. The numbers are only labels here; each stage's change writes its own tasks.

Run `bun install --frozen-lockfile` once before the first test. Each task ends with `go test -race ./...` and `go vet ./...`, each without and with `-tags studio`, and `bun run test` passing. A test that needs a studio-only part carries the tag; no test of the guide that the configuration app runs does. Every test sets `GUIDE_STUDIO_STATE` to a scratch directory. Page tests load the hand-made pages and test recipes in `testdata/guide-pages/` at a test HTTPS origin, in a headless guide window with every other network request blocked. Interface tests load the panel's interface in Playwright's WebKit with a stub router. None loads a live provider page. Group 11 works on the live provider.

Each group removes the interface and the code that it replaces, and updates `docs/reference.md`, `cmd/guide-studio`, for what the author now does. R numbers are the outcomes in design.md.

### 1. The build tag and one window (R5, R9)

- 1.0 Compile what only the studio uses in `app/webkit` and `internal/guide` only with the build tag `studio`: move the studio's page calls with their callback, the start scripts with their injection, the reload of a running recipe, the question which next action the guide would relay, and the host's mode that relays no click into files with the tag, Go and Objective-C, behind extension points that name no studio feature; give `cmd/guide-studio` and the studio's page tests the tag, and an untagged `cmd/guide-studio` that says how to run it and exits with status 2. Make `tools/build.mjs` build the configuration app with an explicit, empty list of build tags. Change the project action for the studio and the commands in `AGENTS.md` and `docs/reference.md`. Split each test that mixes assertions of the guide with assertions of the studio's mode, so that the guide's run untagged. Verify that `go build ./...`, `go vet ./...`, and `go test -race ./...` pass without and with the tag, and that no test of the guide's engine, host, page script, or window carries the tag; with a test that asks the Go tool for the Go, cgo, and Objective-C files that the app's build selects from the two packages and finds no studio file, and finds each in a studio build; by extending the signed-build test to search the app's executable for the names of each studio-only part, also when the build runs with the tag in `GOFLAGS`, and to find each of them in a studio build; and by giving the test that the app links no studio package the tag for its control, that the studio links them.
- 1.1 Give the guide window of `app/webkit`, in files with the tag, an optional panel: files and a message handler from the caller, a fixed width at the window's right edge, the strip and the page beside it. Accept a panel message only from the panel view's main frame on the panel's origin, serve the panel's files only to the panel's view, and let the panel navigate nowhere else. Verify with page tests: the panel shows the caller's files; a message of the panel reaches the caller's handler, which runs a call on the page of the same window and answers the panel; the page's and the strip's scripts find no panel handler, and each view finds its own; the strip cannot load a panel file; the panel keeps its width when the window is resized; an untagged window has two views and no panel handler, and the panel's names are among those that the signed-build test searches for.
- 1.2 Load the studio's interface in the panel of each work window, with the studio's router as its handler, and keep the first window as the home screen, which shows only what is open while a work window is open. Open the work window no wider than the screen, the panel at 400 points and the page at least 760. Stop naming the studio's next action in the strip. Verify with an interface test of the home screen in both states, a Go test of the host that the studio's mode shows the guide's own strip texts, the signed-build test's markers and the dependency test of the configuration app, and by opening a work window visibly on a hand-made page: typing in the panel, a pick on the page, and copy and paste in each view work. If the visible window does not hold up, stop and report before group 2; the fallback of design.md needs the owner's choice.
- 1.3 In `docs/design.md`, record the one window and the build tag, each with its lost alternatives, and change "A separate program, never in the signed bundle" to say what the tag keeps out of the app; in `docs/reference.md` describe the window and how to run the studio. Verify with `node tools/check-doc-links.mjs`.

### 2. The store, the work area, and drafts (R4, R9, R10, R12)

- 2.1 Add the work area `.studio/` with its own `.gitignore` of `*`, replace `/.studio-snapshots/` with `/.studio/` in the project's `.gitignore`, add the store `STUDIO` of design.md with `GUIDE_STUDIO_STATE` and directories that only the user can read, and keep a draft as `STUDIO/drafts/SITE/NAME/recipe.json`, which only the studio writes: each action reads it, applies its one change, checks the result for token forms, email addresses, and personal values, and renames it into place. Copy a written guide into a draft at its first change. Remove Apply, Save step, Save recipe, Write, held page states, and the choice between the file and unsaved work. Verify with Go tests in a scratch clone and a scratch store: a marker survives a restart of the studio; an action on a step that the draft no longer has is refused; a personal value in a by-hand sentence is not saved; nothing under `guides/` or `testdata/` changes; Git ignores the work area both by the project's rule and by its own; a relative or missing `GUIDE_STUDIO_STATE` in a test is refused; the store's directories have no permission for group or others.
- 2.1a Keep a draft apart from its checkout: record what it started from, mark which studio has the site open, name each verified step's captures by file and digest, and list in the store the checkouts that hold copies. Verify with Go tests in two scratch clones that share one store: a draft made in the first opens in the second after the first is deleted; a second studio is told where the site is open and changes neither a draft of it nor its profile, also for another guide of that site, and takes over when the first process is gone; a draft started from another version of the written guide keeps **Write guide** away until the author chooses; a step verified in the first clone is verified in the second, with its captures.
- 2.1b Keep the copies of the open draft and of the site's profile in `.studio/handoff/`, take a change of a copy into the store only after decoding and the check, and exchange the copy as design.md says, so that a finished write of another program is neither lost nor taken in unchecked. Verify with Go tests: a copy that another program writes becomes the draft; a copy with a personal value, and one that is half a file, leave the store's draft byte for byte as it was and are named in the state; a write of the copy that lands between the studio's read and its exchange, and one just before the exchange, are both in the draft afterwards with the author's change; a write that removes the step that the author's action changes stays, in the draft and in the copy, and the action is refused; on a file system without the exchange, which the test names by a switch, the watcher takes no change of the draft's or the profile's copy, the guide runs none, and the state and the status file say that the copies are for reading only.
- 2.2 Add the lenient parse to `internal/guide`, in files with the tag: reject text that is not a recipe, an unknown key, and a wrong type as the strict parse does, keep a step that lacks a required field with its failure, sort the check's failures by step, and give the steps without a failure as the recipe that runs. Run a draft with it. Verify with Go tests: a draft whose second step lacks a by-hand sentence, which the strict decoder gives up on, runs its first step and names the failure with its step; an unknown key is a failure at its path and nothing runs; the strict parse refuses the same draft; and the file test of task 1.0 shows that the app's build has no lenient parse.
- 2.2a Open a guide in `guides/` that fails the recipe check, with the lenient parse, and list it on the home screen with its failures. Apply a change of a written guide's recipe on disk to the running guide without a restart and without reloading the page: all of it when it passes the check, its complete steps when a step fails, and nothing when the file is not a recipe; when the guide has a draft, take the change as the written file that the draft is compared with, and leave the draft. Verify with Go tests in a scratch clone: a written guide whose fill step lacks a Done condition opens and names the failure; a changed label in `guides/NAME.json` reaches the running guide and sends no navigation; half a file leaves the guide running as it was and names the failure; with a draft open, a changed written file leaves the draft byte for byte and changes which steps the draft is said to change.
- 2.3 Write the status file in `.studio/handoff/` after each change and each reading of the page: per step whether it is verified, each failing part with what was looked for, and what is left. Keep the verdicts of a guide's last run in the store. Show in the panel one next action and the list of what is left. Verify with Go tests of the list for a blank draft, a draft with one failing part, and a draft that fails the check; that neither the status file nor the kept verdicts hold a personal value of the session; that a run's verdicts, with a failing part and the steps not reached, are listed in a second scratch clone after the first is deleted; and with interface tests of the next action and the list.
- 2.4 In `docs/design.md`, replace "Authoring on disk, shipping by build", "Page states before the first step", and "A hand edit never drops unsaved work" with the draft, its file as the studio's state, the store outside the clone for drafts and captures, the checked copies in the clone, and what two checkouts share, and the date of the owner's approval; in `docs/reference.md`, describe the files of the work area and of the store, and `GUIDE_STUDIO_STATE`. Verify with `node tools/check-doc-links.mjs`.

### 3. Sites, captures, and profiles (R7, R16)

- 3.1 Parse a recipe together with its site's profile in `internal/guide`, in every build: the profile's page states first, ids unique across both, the profile's routes kept apart from the recipe's, scrub rules joined; a recipe uses the profile whose origin is its own. Give the host a place of its own for a page on a route that only the profile has: the page script runs there and looks for page states only, and the host shows nothing of a step there, decided before the notice for an unsupported language. Keep the check of the opening address and the studio's proposal of a route for a step on the recipe's own routes. Read profiles from `guides/sites/`, and apply a changed profile file to the running guide as task 2.2a does for a recipe. Move GitHub's scrub rules from the studio's code into `guides/sites/github.json`. Verify with Go tests: two test recipes of one origin show the profile's sign-in state; a shared state id fails at its path in the recipe; a profile on another origin is not used; a profile's route off its origin fails the check; an opening address on a route that only the profile has fails the check; the profile file passes the check; a changed interruption label in the profile's file reaches the running guide; and page tests with a recipe whose own routes do not cover the hand-made sign-in page and that has no state of its own: the strip shows the profile's sign-in state there, without the profile the guide runs nothing on that page, and on a page under a profile-only route that shows no page state and an element that a step's marker finds, the strip shows no step and no fill or relay is offered, also when that page is in a language that the recipe does not list.
- 3.2 Add **Explore a site**: an HTTPS address and nothing else opens a work window without a guide. Capture the page in the window with one action into `STUDIO/sites/SITE/`, scrubbed and checked as a fixture is, named from the page, numbered in the order visited, and listed in `captures.json` with its scrubbed address, the guide that was open and every step and interruption of it whose marker the page showed, or that no guide looked at it, and its report as kinds, placeholders, and counts. Give a site without a profile an empty working copy. Remove **New recipe** and **Snapshot this page**. Verify with Go tests: two captures of one page are two files; a capture off the site's origin is refused; a capture that still holds a token form, an email address, or a personal value writes nothing; a login in the page's path reaches no file name; no file of the work area or the store holds a marked or a collected value after a capture whose report names both; captures made in a clone that is then deleted are listed in a second clone; with a page test on the hand-made settings and scrub pages; and with interface tests of the flow's list.
- 3.2a Copy a capture into `.studio/handoff/SITE/captures/` when it is written, after its check with the running session's personal values, and remove the copies of a site's captures from a checkout when a studio opens the site there. Verify with Go tests: a capture of this session has its copy; a studio that starts again in the same clone, whose work area holds the last session's ten copies, holds none of them; no test reads a capture from the store through the work area.
- 3.3 Start a guide from a site: propose the name from the site, refuse a name in use or outside the name's rule, and open the draft on the page in the window. Verify with Go tests of the name and with an interface test.
- 3.4 When the author marks a personal value, propose a rule for the site's profile from each stable place that holds the value, with a derived pattern where the value is part of an attribute, described in words; write the accepted rules to the profile's working copy. Verify with page tests on the hand-made token list: a login marked in the header yields a rule on the meta tag that collects it on the next page; a token id marked in a link yields a rule with a pattern that collects each token's id; and with an interface test of the proposal.
- 3.5 In `docs/design.md`, replace "The studio knows a site's personal values" and "Snapshots outside the fixtures" with site profiles, captures in the store, and their checked copies in the clone; in `docs/reference.md`, describe **Explore a site**, captures, and profiles. Verify with `node tools/check-doc-links.mjs`.

### 4. Privacy evidence (R8)

- 4.1 Show a capture's report and the capture itself, in a frame with scripts off and every request blocked. Verify with an interface test whose router records each request before it answers: showing a capture that links a stylesheet, an image, and a script on another host records no request for them and runs no script; and that the report lists each kind with its count.
- 4.2 Add **Check for a value**: search every capture and fixture of the site in the forms that the write check knows, answer with a count per file, and keep the value as a personal value of the session. Verify with Go tests for a value in HTML, URL, and JSON forms, for a value that no file holds, and that no file written afterwards holds the searched value.
- 4.3 When the session gains a personal value, look for it in every capture of the site in the store, in the site's fixtures, drafts, and profile, and in the copies: scrub a capture again with the check's patterns, in place, mark it, unverify each step that was verified on it, and replace its copy in every checkout that the store lists and that exists; remove the copies of a capture with a finding that the look cannot remove; and name a fixture, a draft, or a profile as a privacy finding that **Write guide** waits on. Put the copies of earlier sessions' captures back only once the session has its personal values, by a value that the rules found on a loaded page or by the author's word that the site shows none, and say in the panel how many wait and for what. Take a capture from `.studio/handoff/SITE/incoming/` into the store as from elsewhere after the same look, and refuse one that holds a script element, an inline handler, or a frame. Verify with Go tests: three captures taken before a login is marked hold its placeholder afterwards and pass the check; a step verified on one of them is unverified with that reason; ten earlier captures stay uncopied after the hand-made sign-in page loads, on which the rules find nothing, and are copied after a page on which the rules find the login, each scrubbed first where it held it; the author's word copies them on a site whose rules find nothing; a fixture and a draft that hold the value are each named with their line; the copy of a scrubbed capture in a second scratch clone holds the placeholder too, and a listed checkout that no longer exists is dropped; an incoming capture is listed as from elsewhere and looked through before any check uses it; a page with a script element is refused and stays in `incoming/`.
- 4.4 In `docs/design.md`, extend "The scrub runs in the page" with the three kinds of evidence; in `docs/reference.md`, describe them. Verify with `node tools/check-doc-links.mjs`.

### 5. What the panel says about a page (R1, R3)

- 5.1 Report, for the page in the window, each step that the guide sees and each of its parts in the page's words, built from the part's matcher, with found, read, and as wanted. Verify with Go tests of the wording for each matcher kind and a scoped one, and with page tests on the hand-made form: a passing step, a field that differs, and two matches.
- 5.2 Decide per step whether this page should show it, from the records of task 3.2 for the saved pages of the same page, those with the same page key: the scrubbed address's path with each placeholder reduced to its kind. List the step as broken, not showing yet, on another page, or not yet seen. Verify with Go tests of the key (two placeholders of one kind with different numbers give one key; `/wizard/1` and `/wizard/2` give two) and with page tests on the hand-made wizard, with both of its pages saved under its one route (the second page's step is on another page, on the first page and with the first page's step broken alike), the form, whose saved pages show all of its steps' markers while the guide offers one (a renamed marker of a later step is broken), the menus page with the form and the open dialog saved (the dialog's step is not showing yet), and a draft without saved pages, and that a capture taken while exploring decides nothing.
- 5.3 In the studio's mode, in files with the tag, keep which rule a discarded reply broke, as fixed text with names from the recipe, and show it. Verify with Go tests of the host for each rule, that the text holds no value from the page, and that the configuration app's strip text is as before.
- 5.4 For a part that is not found or found more than once, show where it was on the saved page and offer candidates from the page: elements of the same kind, ranked, each with a description and a matcher and no value, outlined on the page from the panel. Verify with page tests on a hand-made form with a renamed label and with two matches, that no message to Go holds a field's value, and with an interface test.

### 6. Repair and picking (R5, R6)

- 6.1 Re-point a part from a candidate or a pick: replace its matcher, keep everything else, and show at once whether the guide finds and reads the part. Verify with Go tests that the part keeps its kind, value, options, and Done condition, and with a page test from a renamed label to a part that is found.
- 6.2 Make the pick script choose the element or the element around it by itself, preferring a matcher that does not hold the control's current value, and describe the choice in words. Remove **Pick a container** and the scope of the next pick. Verify with page tests on the hand-made menus page (the expiry's container by its own id) and the shared-label page (a scoped matcher), and that a picked submit button and a picked link do nothing on a recording page.

### 7. Verification, runs, and the write (R2, R15, R19)

- 7.1 Mark a step verified as the spec defines it, judging each part by what it is, with the date, its captures before and after its fill, and a digest of the step, its place among the steps that a page shows together, the origin, the route of its page, and, for a preset step, the opening address; unverify exactly the steps that one of these changes; treat an unchanged step of a written guide as verified by its fixture; offer to verify one step on the spot after a repair; and say how to give a fill work where the page already shows what the guide wants. Verify with Go and page tests of each rule: a fill that the host called for, that the page script reports as set, and after which the host calls for none, with one capture taken before the fill and one when the fills have finished; the wizard's first step, whose Done condition also waits for the page to move on, verified once its fill set the name and its Next link is found; the menus page, whose expiry opens at the test value, not verified until the test value changes; a preset step that was only ever prefilled, and its `unprefilled` capture taken before the fill; a step with only a by-hand sentence; a count and a list reading that find several; on the menus page, the fill that adds a permission's row proven by the row's control being there after it, while the reading that it shares with the level's fill still differs; on the form, the fill that chooses All repositories not proven while the page shows the other choice that Done accepts, and proven from a page with neither chosen; a change of one step; a step moved before another on the same page, which unverifies both; a removed route; a changed opening address; a change by another program; a repaired step leaves the other steps verified.
- 7.2 Add the test run: walk the steps in order, press the guide's own fill, record a verdict per step, wait for the author's click where the page moves on, walk a guide with presets a second time without its parameters, fill the test token name in every run, stop at the first submitting next action and stay open there. Give the pick script's listeners, when the run opens and as each document starts, the markers of the steps and interruptions and the matchers of every submitting next action, so that they decide at the event from the page as it then is. On a page that shows a step and no interruption, hold a click on a control that submits a form, the submission of a form, and a click on an element that a submitting matcher finds; keep what was held, the element, or the form with the control that caused the submission, in the guide's content world; and say in the panel at once what was held back and why. Hold nothing on a page that shows an interruption or no step. Offer **Submit for real** with that message and only then: say that it submits to the provider, write to the run's reminder which action is about to be sent, send what was kept once, a click on the kept element or a request to the kept form to submit with its kept control, without finding either again by a matcher, and go on as a full run; send nothing and say so when it is no longer in the document. Keep the host in the mode that relays nothing. Verify with page tests on the hand-made form, wizard, menus, token, and sign-in pages, with a recorder of click and submit events that the test adds to each page: verdicts per step; on the form, a click on Generate token is held while the guide still offers the first step; on the menus page, a click on the dialog's Generate token is held after the dialog opened without a navigation; on the token page, a click on each of its two Update buttons is held, though the recipe names one, and **Submit for real** clicks the one that was clicked, also the one that belongs to the form by an attribute; the Enter key in the form's name field gives the page no submit event and is named as held, and **Submit for real** then gives the page one submit event with its validation; the sign-in page's form receives its submit event during a test run; **Submit for real** sends once when it is pressed twice; after the menus page draws its form again, it sends nothing and the state says that the page changed; without something held the studio's action is refused; the strip's button relays nothing throughout; the reminder is on disk before the click; the steps after the button are listed as not reached; and with interface tests of the message and its two buttons.
- 7.3 Add the full run: ask by name, write the run's reminder when it starts, hold nothing back, read no token, and keep the reminder in `STUDIO/test-tokens.json`, on the home screen and at the top of the panel, with the labels of the submitting actions that the run was about to send and that it saw sent, and the test token's name where the run filled one, until the author says that what was made is deleted or undone, or that nothing was made. Verify with page tests on the hand-made token page that no message to Go holds the token; with Go tests that the reminder outlasts a restart, the writing of the guide, and the removal of its draft, that it does not keep **Write guide** away, that a run which sent only Update names Update and no token, that a quit between the reminder and the page's answer leaves the action as about to be sent, that it holds no personal value, and that each of the two answers removes it; and with interface tests.
- 7.4 Add **Write guide**: its conditions, but for the profile's, which task 9.3 adds, the list of files it adds, replaces, and removes, each fixture's scrub report as kinds and counts with its saved page to look at, and one write of the recipe, the profile when changed, the fixtures from the verified captures, the interruptions' fixtures under `testdata/guides/sites/`, and the manifest with each entry's file, step or interruption, service, recipe version, date, scrubbed address, the steps and interruptions that the guide showed on it, situation, and expected outcome, then remove the draft when it still is what was written. Stage every file, replace in the order of design.md, and put back what was replaced when a later replacement fails. Extend the fixture test to profiles and their fixtures. Show on the home screen when and in which situations each guide was last verified. Verify with Go tests: each unmet condition keeps the write away and is named; a fixture that appears before the confirmation stops the write; a repaired step's write raises the version by one and replaces only its fixture; a failure at each replacement, of the guide's fixtures, the site's fixtures, the profile, and the recipe, leaves every file as before the write; a failure to put back names each file written and not written; a removed step's fixtures are listed and removed; a written manifest has each field; a run without a recipe change writes new fixtures and no new version; a change taken in from the copy during the write leaves the draft in place; the last run's verdicts are still listed after the write, on the home screen and when the guide is opened again.
- 7.5 In `docs/design.md`, record verification per step, the runs, and the one write, narrow "The studio relays no click" by **Submit for real** with the date of the owner's approval, and replace "No write replaces a file unseen" with the capture and write rules; in `docs/reference.md`, describe the runs and the files that **Write guide** writes. Verify with `node tools/check-doc-links.mjs`.

### 8. Building a guide (R6, R9, R11, R18)

- 8.1 On a page where the guide sees nothing, ask what the page is, and add a step, or an interruption with the page's route in the site's profile, each with a proposed marker, or only capture it. Derive step ids from labels and fixture names from ids. Add a route when a page gains a step, before the step runs there, and offer to add a page on which the studio's count finds a step's marker of a draft and that no route covers. Remove **Add a step**, **Add a page state**, the route question, and the recipe's own fields from the interface. Verify with page tests from a blank draft on the hand-made sign-in page to an interruption, and on the wizard's second page, which no route of the draft covers, to a step that runs there under a new route; with a Go test of the offer for a draft from another program; and with interface tests.
- 8.2 After a pick, ask what the guide does with the element, offering what fits its kind, and ask which of the page's options means each value of a choice. Derive the reading and the Done condition. Verify with interface tests for a text field, a menu, a group of radio buttons, a checkbox, a button, and the token field, and with Go tests that each answer builds a recipe that passes the check.
- 8.3 Describe in words, verify, and mark as edited in the file: a scoped or CSS matcher, a fill that prepares another, an option that shows a date field, a next action's conditions, an action after a fill, what the page adds, and a Done condition with another operator. Remove their editors. Verify with Go tests of each sentence on the hand-made menus recipe and with an interface test that none has an input.
- 8.4 Show the test values that the open guide names, and no other. Add gaps: a name, a kind, a stand-in, and a note in the draft; accept a gap's name in the lenient parse and resolve it to the stand-in in the host, in files with the tag; list each gap as a change that the app needs, in the panel and in the status file. Verify with Go tests: a draft with a gap fills its field with the stand-in on a hand-made page; the strict parse refuses it, so **Write guide** is away; a personal value as a stand-in is refused; a name that the app provides closes the gap; an interface test of the values for a recipe that names two; and the tests that a changed test value reaches the open page without a navigation and that a preset whose value none of its field's options has is named, which stay.
- 8.5 Propose a new step's label and by-hand sentence from the page and its parts. Verify with Go tests for a step with two fields, a step with only a button, and a token step.
- 8.6 Move a step before or after another, remove a step, and remove a part, in the panel's flow: a removed fill takes its reading, its Done condition, and its preset along, and a moved step and each step it passed become unverified. Verify with Go tests of each edit on a draft and with interface tests.
- 8.7 In `docs/reference.md`, describe building a guide page by page, what the draft's file is for, and gaps. Verify with `node tools/check-doc-links.mjs`.

### 9. Situations and offline checks (R13, R14)

- 9.1 Give the guide window, in files with the tag, a saved page in place of a live one: the saved text as the page at its recorded address, with every request blocked. Verify with a page test behind a recording proxy that a fixture which links a stylesheet and an image on another host loads with no request leaving, that the page script sees the recorded origin and route, and that the saved page's names are among those that the signed-build test searches for. If the simulated load cannot meet this, use the local server and proxy of the page tests, as design.md says.
- 9.2 Let a capture name its situation and its expected outcome, which is what the guide shows on it: a named step, a named step's by-hand sentence, a named interruption, or no step. Check a guide against a capture or a fixture: the step that the guide sees, each part's verdict, which fields it would fill, and the outcome against the expected one; give each fill a verdict of its own, apart from the outcome: set, failed where the saved page shows that it cannot work, and inconclusive where the saved page cannot tell. Mark each verdict as from a saved page and verify no step by it. After a capture is scrubbed again, run the check on it, and keep its step verified, with the capture's new digest, only when the check still shows the step. Verify with Go and page tests on fixtures made from the hand-made pages: a step, a by-hand, a waiting, and a no-step outcome; an outcome that changed after a marker was edited; a fill on the menus page reported as inconclusive while that page's outcome stays as expected; a fill on a saved native menu without its option reported as failed; a capture whose scrub took a login out of the heading that marks a step unverifies that step, and one whose scrub left the heading keeps its step verified under the new digest; no other step's verified state changes.
- 9.3 Run the same comparison as a page test over every manifest entry in `testdata/guides/`, record each expected outcome with its step or interruption, and make the write of a changed profile wait until each fixture of each guide of the site still has its expected outcome with it and until a live page has shown each new or changed interruption. Verify by changing a test recipe so that a fixture expected to show a step's by-hand sentence shows that step with a fill offered, and seeing the test fail; with Go tests that an interruption whose new marker is also found on another guide's fixture keeps **Write guide** away and names that fixture, that an interruption changed in the profile's file keeps it away while every fixture passes, until a hand-made live page shows it, and that a fixture expected to show a step's by-hand sentence fails the comparison when the guide shows no step there.
- 9.4 In `docs/reference.md`, describe situations and the offline check, and that only a live page verifies. Verify with `node tools/check-doc-links.mjs`.

### 10. The opening address (R17)

- 10.1 Offer the opening address only when the draft's steps pass without one. Take one example address, load the page without parameters and with each parameter alone, digest in the page what each fill's control shows, with the live values of the controls inside it and a state for an absent one, map each parameter to the one field whose digest changes, propose what it carries for the author to confirm, build the opening address, report a parameter that changes no field or several as not mapped, say how many loads it takes before it starts, mark the mapped fields as preset, and keep the action that loads the opening address in the window. Remove the preset editor. Verify with page tests on the hand-made form (name and expiry mapped, with an example name that is not the test value; a parameter the form ignores left out; no message to Go holds a field's text or the example's value) and on the menus page (`expires_in=60`, which the page shows as a date in a field inside the expiry's element, mapped to the expiry and carried by the expiry in days; `expires_in=30`, which the page shows anyway, reported as not mapped; two permissions with the same value mapped apart), with a page test that the opening address loads with the test values, and with Go tests of the built address.

### 11. The GitHub recipes

These recipes are stage 23 of the roadmap.

- 11.1 With the owner's agreement, explore GitHub from its settings page and capture the pages of the new-token and the review flows, with the situations that the owner's account can show. Verify with **Check for a value** for the author's own login and name: no capture holds either.
- 11.2 With the owner's agreement, draft and verify `guides/github-new-token.json` per `add-token-guide` design.md: the steps **Name and expiry** and **Permissions** as verify steps, **Repository access**, **Generate token**, **Confirm**, and **Use the token**. Walk the form opened without parameters first, so that each fill is proven from the plain page and the `unprefilled` captures show the page before the fill; then the form from the opening address, where the verify steps are done without a fill; and cross the click that creates the token once, in one full run, with a test expiry of 3 days, so that the token of this run is one that task 11.3 can regenerate. Write the guide. Keep the test token for task 11.3; the reminder shows until it is deleted. Verify with the fixture test and the page test of group 9, and that the `unprefilled` fixtures of the verify steps need the fill.
- 11.3 With the owner's agreement, draft and verify `guides/github-review-token.json` the same way: **Pick the token**, **Expiry**, **Repository access**, **Permissions**, **Update**, the regenerate page, and **Use the token**. Open only the test token of task 11.2 for it, which is why that token is deleted after this task and not before: **Update** changes the token that is open, and **Regenerate** gives it a new value. The guide offers **Update** only after a fill and **Regenerate** only near expiry, so first remove one of the token's permissions by hand on GitHub's page, which gives the fill work, and rely on the 3-day expiry of task 11.2 for **Regenerate**. Write the guide. Delete the test token at GitHub and say so in the studio; the reminder shows until then. Verify with the fixture test and the page test of group 9.
