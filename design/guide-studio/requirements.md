# Requirements kept for the studio's stages

This is not a spec. It keeps the wording of each behavior that the planning of the studio's rebuild settled, grouped by the stage of [roadmap.md](roadmap.md) that is to propose it. A stage's OpenSpec change lifts its requirements from here and adapts them to the code that exists by then. Nothing that was agreed is dropped: each requirement sits under exactly one stage.

A heading says what the stage does with the requirement:

- **New**: the capability gains it.
- **Returns**: stage 1 removed it, because the new studio could not do it yet, and this stage brings it back, as it was or with the wording given.
- **Changes a requirement that exists then**: an earlier stage added or returned it, or it never left.
- **Removes**: the stage replaces it.

Stage 1 is the change `add-studio-scaffold` and has its requirements there. Stage 23, the GitHub guides, adds none.

## What stage 1 does with the requirements of `add-guide-studio`

The new studio replaces the old one in stage 1 and does almost nothing yet. So stage 1 removes each requirement of `add-guide-studio` that would no longer be true, and says here where it goes.

| Requirement of `add-guide-studio` | In stage 1 | Afterwards |
| --- | --- | --- |
| The studio is a developer program outside the signed app | stays | Stage 5 changes it. |
| The studio runs the same guide as the configuration app | removed | Returns in stage 3, as it was. |
| The studio runs recipes from the clone's files and reloads them live | removed | Returns in stage 7, with changed wording. |
| A hand edit never drops unsaved work | removed | Does not return. Stages 2 and 7 replace it, and stage 17 after them. |
| The studio submits nothing on the provider | replaced | Stage 1 replaces it with "The scaffold submits nothing on the provider". Stage 8 returns the outline of the next action, and stage 16 narrows the rule. |
| The home screen lists recipes and starts new ones | removed | Returns in stage 2, with changed wording. |
| New recipe proposes a name from the starting address | removed | Does not return. Stages 2 and 4 replace it. |
| The developer edits steps while the recipe runs | removed | Does not return. Stages 8, 9, and 10 replace it. |
| Pick mode keeps the click from the page and proposes a matcher | removed | Returns in stage 9, with changed wording. Stage 4 already keeps a click from the page when a value is marked. |
| Pick mode asks what the element is | removed | Returns in stage 11, with changed wording. |
| Pick mode answers for a provider's own controls | removed | Does not return. Stage 7 lets the draft's file hold these, and stage 8 shows them. |
| The studio builds the opening address | removed | Returns in stage 11, as it was. Stage 21 changes it. |
| The developer marks personal values on the page | removed | Returns in stage 4, with changed wording. Stage 13 changes it. |
| A recipe on a site that the studio knows starts with its scrub rules | removed | Returns in stage 4, with changed wording. Stage 13 replaces it with site profiles. |
| The studio keeps what the developer typed | removed | Returns in stage 2, with changed wording. |
| The strip names the studio's next action | removed | Does not return. Stages 3 and 10 replace it. |
| The studio's text fields take text as typed | removed | Returns in stage 2, as it was. |
| A step is saved only when it is complete and exact | removed | Does not return. Stages 12 and 14 replace it. |
| Each saved step saves a scrubbed fixture | removed | Does not return. Stages 12 and 14 replace it. |
| The studio refuses to write a fixture that still holds a secret or a personal value | removed | Returns in stage 4, with changed wording. |
| The studio saves scrubbed snapshots of any page | removed | Does not return. Stage 4 replaces it. |
| No write replaces a file unseen | removed | Returns in stage 14, with changed wording. |
| Snapshots stay out of the repository | removed | Does not return. Stage 2 replaces it. |
| A page state can be saved before the first step | removed | Does not return. Stage 10 replaces it. |
| The studio edits scrub rules and a next action's condition | removed | Does not return. Stage 7 lets the draft's file hold these, and stage 13 proposes rules. |
| The values the app fills in apply to the open page | removed | Returns in stage 11, with changed wording. |


## Stage 2: Open or start a guide

Stage 2 is the change `add-studio-open-guide`. It carries the requirements below with the parts that need a later stage moved to that stage, where an entry holds their wording:

| Part | Moves to |
| --- | --- |
| **Explore a site** opens the address in the window; the scenario "Exploring a site" | Stage 3. Stage 2 starts a draft from the address and opens no page. |
| A draft is there after the provider's session ends | Stage 3, the first stage with a provider's page. |
| A site is listed with its captures; captures are kept only in the store | Stage 4, which makes captures. |
| The work area that Git ignores; the scenario "A clone without the project's rule" | Stage 7, the first stage that writes a file out. Stage 2 writes no file into the clone. |
| The scenario "A written guide that is changed" | Stage 9, the first stage that changes a step of a written guide. |
| How much of a draft is left; the scenario "Quitting in the middle" | Stage 10, which defines what is left and adds markers and interruptions. |
| The scenario "Another section's action" | Stage 11, which adds by-hand sentences and test values. |
| What was verified is kept; the scenario "What the clone holds" | Stage 12, which adds verification. |
| When a guide was last verified; the scenario "A guide with a draft" | Stage 14, which records verification on a written guide. |

Stage 2 also builds the name that **Explore a site** proposes, such as `example-`, and the refusal of a name in use, which stage 4's "The studio captures a site's pages without a recipe" names. Stage 4 keeps both and moves the start of a guide to a later action on the explored site.

### Returns, with this wording: The home screen lists recipes and starts new ones
The studio SHALL open on a home screen that lists each guide with its service, version, and step count, whether it has a draft and how much of that is left, and when it was last verified. It SHALL list each site with its captures. **Explore a site** SHALL ask for an HTTPS address and open it in the window for the author to sign in.

- Scenario: Exploring a site
  - **WHEN** the author explores `https://example.com/settings`
  - **THEN** the window opens that address with the panel beside it

- Scenario: An address that is not HTTPS
  - **WHEN** the author enters `http://example.com/tokens`
  - **THEN** the studio says that the address must be HTTPS and opens nothing

- Scenario: A guide with a draft
  - **WHEN** a written guide has a draft with one unverified step
  - **THEN** the home screen lists the guide with its version, the date it was last verified, and one thing left

### New: A draft is kept outside the recipe directory as it is made
A guide in progress SHALL be a draft in the studio's store for the user, outside the clone. Each change SHALL be saved to the draft as the author makes it, with no separate save, and the draft and what was verified SHALL be there after the studio quits, the window closes, or the provider's session ends. A draft MAY be incomplete. The studio SHALL NOT write a draft into `guides/` or `testdata/guides/`.

- Scenario: Quitting in the middle
  - **WHEN** the author marks an interruption and one step's marker, quits the studio, and starts it again
  - **THEN** the draft opens with both, and `guides/` holds no file of it

- Scenario: A written guide that is changed
  - **WHEN** the author changes a step of a guide that `guides/` holds
  - **THEN** the change is in the draft, and the file in `guides/` is as it was

### New: The work area stays out of the repository
The studio SHALL keep drafts and captures only in its store for the user, outside the clone. In the clone it SHALL keep only the files that the author wrote out, in a work area that Git ignores by the project's rule and by the directory's own. It SHALL run no Git command.

- Scenario: A clone without the project's rule
  - **WHEN** the studio saves a draft and a capture in a clone whose `.gitignore` lacks the rule
  - **THEN** `git status` shows no file of the work area, of the draft, or of the capture

- Scenario: What the clone holds
  - **WHEN** the author captured pages and verified steps, and has written no guide
  - **THEN** the clone holds, of the studio's, nothing but what the author wrote out to its work area

### Returns, with this wording: The studio keeps what the developer typed
The studio SHALL keep the text, choices, and rows that the author entered into a field of the panel and that no action has taken yet, across every redraw of its screen: after another action, after a refused action, and after a change of the studio's state. It SHALL forget such input once the action that takes it succeeds, and SHALL keep it in the panel's memory only. This input is apart from the guide's draft, which the studio saves to its store.

- Scenario: A name that fails the rule
  - **WHEN** the author starts a guide from a site, leaves the name as proposed, and confirms
  - **THEN** the studio says that the name breaks the rule
  - **AND** the name field still holds what the author entered

- Scenario: Another section's action
  - **WHEN** the author types a by-hand sentence without leaving the field, and changes a test value
  - **THEN** the typed sentence is still in its field, and no file holds it yet

### Returns, as it was: The studio's text fields take text as typed
No text field of the studio's interface SHALL capitalize, correct, or check the spelling of what the developer types.

- Scenario: Typing a matcher
  - **WHEN** the developer types `token name` into a field of the studio
  - **THEN** the field holds `token name`


## Stage 3: Open the site

### New: The provider's page and the studio's panel share one window
The studio SHALL show the provider's page, the guide's strip as the guide's user sees it, and the studio's panel beside the page in one window. Each result, question, and refusal of an action SHALL show in the panel while the page stays in view. The provider's page SHALL NOT be able to call any action of the studio.

- Scenario: A refused action
  - **WHEN** the author's action on a step is refused
  - **THEN** the refusal shows in the panel, beside the page, without scrolling

- Scenario: The provider's page
  - **WHEN** a script of the provider's page looks for the studio's message handler
  - **THEN** it finds none

### Returns, as it was: The studio runs the same guide as the configuration app
The studio SHALL show a recipe in the same guide window as the configuration app, with the same non-persistent data store, page script, step engine, and host checks. Opening a recipe SHALL show the current step that the user's guide would show on the same page, and **Fill this step** SHALL set the same fields.

- Scenario: Opening a recipe on its first page
  - **WHEN** the developer opens the new-token recipe and signs in on the page
  - **THEN** the strip shows the step that the configuration app's guide shows for that page

- Scenario: A new session
  - **WHEN** the developer closes the studio after signing in and opens it again
  - **THEN** the page asks for a sign-in

### Changes a requirement that exists then: The home screen lists recipes and starts new ones
**Explore a site** SHALL open the address in the window for the author to sign in. Stage 2 keeps only a draft's origin, not the explored address, so this stage also decides which address a draft opens on.

- Scenario: Exploring a site
  - **WHEN** the author explores `https://example.com/settings`
  - **THEN** the window opens that address with the panel beside it

### Changes a requirement that exists then: A draft is kept outside the recipe directory as it is made
The draft SHALL also be there after the provider's session ends.


## Stage 4: Capture pages

### New: The studio captures a site's pages without a recipe
**Explore a site** SHALL ask only for an HTTPS address and open it. The author SHALL be able to capture the page in the window with one action, on any page of the site, with no recipe, name, or route. Each capture SHALL be scrubbed in the page as a fixture is, SHALL be named from the page, and SHALL join the site's flow in the order in which the pages were visited. A guide SHALL be started later from the site, with a name that the studio proposes.

- Scenario: Three pages of a new site
  - **WHEN** the author explores `https://example.com`, signs in, and captures the settings page and the token form
  - **THEN** the site's flow lists the two captures in that order, and no recipe exists

- Scenario: A guide from the pages
  - **WHEN** the author starts a guide from that site
  - **THEN** the studio proposes the name `example-` for the author to finish, and the draft opens on the page in the window

- Scenario: A name in use
  - **WHEN** the author gives the new guide the name of an existing guide or draft
  - **THEN** the studio says that the name is in use and starts no draft

### Returns, with this wording: The studio refuses to write a fixture that still holds a secret or a personal value
Before it writes a capture, a draft, a file that goes out to the checkout, a recipe, or a fixture, the studio SHALL check it for every token form, every email address, and every personal value of the session. If any remains, it SHALL name each kind and line, SHALL write nothing of that file, and SHALL offer no way to write anyway.

- Scenario: A token on the page
  - **WHEN** the page shows a new token and its value survives the scrub in an attribute
  - **THEN** the studio names a token value at its line and writes no capture of the page

- Scenario: A personal value in a sentence
  - **WHEN** the author types their login into a step's by-hand sentence
  - **THEN** the studio names a personal value in the draft and does not save that sentence

### Returns, with this wording: The developer marks personal values on the page
A pick SHALL be able to mark the element's text, or a part of its text or an attribute that the author clicks, as a personal value with its kind, which then serves as a typed value does, with or without a draft. The values that the scrub rules of the draft, or of the studio for the site, find on a page SHALL join the session's personal values when the page loads in the studio, shown as collected. No personal value SHALL be written to a file, and none SHALL need to be typed before the author starts.

- Scenario: Marking the login
  - **WHEN** the author picks their login on the page, answers that it is a personal value of kind login, and captures the page
  - **THEN** the capture holds `login-placeholder` where the page showed the login
  - **AND** no file that the studio writes holds the login

- Scenario: A collected login
  - **WHEN** a page that the recipe's scrub rule names the login on loads in the studio
  - **THEN** the personal values list the login as collected

- Scenario: Part of a sentence
  - **WHEN** the author picks the line "Signed in as LOGIN · LOGIN/dotfiles" and takes LOGIN from its parts
  - **THEN** LOGIN joins the personal values, and every place on the page that shows it is scrubbed, while "/dotfiles" stays

- Scenario: A value in an attribute only
  - **WHEN** the author picks an avatar whose login is only in its alt text
  - **THEN** the studio offers the alt text and its parts to take the login from

- Scenario: A pick while exploring
  - **WHEN** the author, on a site without a guide, marks their name on the page
  - **THEN** the name joins the personal values, and the next capture holds its placeholder

### Returns, with this wording: The studio applies its own scrub rules on a site it knows
The studio SHALL keep its own scrub rules for the sites whose pages it knows, GitHub first, which name the signed-in login, name, and user ID, organizations, and the IDs, names, and descriptions of tokens and repositories, by elements and patterns and never by value. The studio SHALL apply them to every page and every capture of such a site, with or without a guide, alongside any rules of the open guide. A new draft SHALL NOT copy the site rules.

- Scenario: A new GitHub recipe
  - **WHEN** the author explores `https://github.com/settings/credentials`, signs in, and opens the list of fine-grained tokens, with no guide and having typed no personal value
  - **THEN** the personal values list the login, the user ID, and each token's ID and name as collected

- Scenario: A capture while exploring
  - **WHEN** the author captures that list
  - **THEN** the capture holds a placeholder for the login and for each token's ID and name

### Changes a requirement that exists then: The home screen lists recipes and starts new ones
The home screen SHALL list each site with its captures.

### Changes a requirement that exists then: The work area stays out of the repository
The studio SHALL keep captures, too, only in its store for the user, outside the clone.


## Stage 5: Old studio parts leave the app's build

Stage 3, the change `add-studio-open-site`, carries D10 for the panel. It adds the panel to this requirement's text and the scenario "The panel's code". This stage adds the rest.

### Changes a requirement that exists then: The studio is a developer program outside the signed app
The project SHALL provide the guide studio as a program that a developer builds and runs from a clone. The build that signs and installs the configuration app SHALL NOT build or install the studio. The configuration app SHALL NOT contain the studio's code, its pick script, or any part of the guide window or the guide's host that only the studio uses. Such parts include the studio's window, which hosts the guide's views beside the studio's own, the studio's calls into the provider's page, the scripts that it starts in each page, the reload of a running recipe, and the mode in which the strip relays no click and reads no token. The tests of the guide that the configuration app runs SHALL run on the build that ships in the app.

- Scenario: A signed build
  - **WHEN** the configuration app is built and signed
  - **THEN** the build output holds no guide studio
  - **AND** the configuration app contains none of the studio's packages

- Scenario: The panel's code
  - **WHEN** the configuration app's executable is searched for the names of the studio-only parts, and a studio build is searched for the same names
  - **AND** those names cover the code of the studio's window, its left column, the guide's views that it hosts, the studio's page calls and start scripts, and the strip's texts for the studio's mode
  - **THEN** the app's executable holds none of them, and the studio build holds each

- Scenario: A build environment that asks for studio parts
  - **WHEN** the configuration app is built in an environment whose Go settings name the studio's tag
  - **THEN** the app's executable still holds none of the studio-only parts' names

- Scenario: The app's own tests
  - **WHEN** the project's tests run without the studio's tag
  - **THEN** the tests of the guide's engine, host, page script, and window run and pass with no studio part compiled in
  - **AND** the same tests pass again when the tests run with the tag


## Stage 6: Privacy evidence

### New: A capture shows what it holds
For each capture, the studio SHALL show what the scrub replaced, SHALL show the capture as it was saved with nothing loaded from the network, and SHALL let the author search the saved text of every capture and fixture of the site, attributes included, for a value. A value that the author searches for SHALL be kept as a personal value of the session and SHALL NOT be written to a file.

- Scenario: Looking for a name
  - **WHEN** the author searches the site's captures for their own name
  - **THEN** the studio names each capture that holds it and how often, or says that none does

### New: A personal value learned later is looked for in earlier captures
When the session gains a personal value, the studio SHALL look for it in every capture and fixture of the site, in the site's drafts, and in the files that it wrote out to the checkout. A capture that holds the value SHALL be scrubbed of it, in place, and marked; a file in the checkout that holds it SHALL be removed; a fixture in `testdata/guides/` or a draft that holds it SHALL be named as a privacy finding.

- Scenario: A rule added after the first captures
  - **WHEN** the author captured three pages and then marks their login on a fourth
  - **THEN** the three captures hold a placeholder where they held the login, and the panel says so

- Scenario: A draft that holds the value
  - **WHEN** a draft's by-hand sentence holds a name that the session learns afterwards
  - **THEN** the panel names the draft and the line as a privacy finding


## Stage 7: Drafts that last

### New: A draft outlives its checkout
A draft and the captures of its site SHALL belong to the site and the guide's name, not to a checkout, and the studio SHALL find them from any clone or worktree of the project. Only the studio SHALL write them. A step that was verified SHALL still be verified in another checkout.

- Scenario: A removed worktree
  - **WHEN** the author verifies two steps of a draft in one worktree, removes that worktree, and starts the studio in another
  - **THEN** the home screen lists the draft, and it opens with both steps verified and their captures to show

- Scenario: A site explored in a worktree that is gone
  - **WHEN** the author captured five pages of a site in a worktree that was removed
  - **THEN** the site's flow lists the five captures in the next checkout

### New: Two checkouts do not write over each other's work
One studio at a time SHALL change the drafts and the captures of a site: a second studio SHALL say in which checkout that site is open and SHALL change nothing of it. Where the checkout's written guide is not the one that the draft started from, the studio SHALL say so, and **Write guide** SHALL wait until the author chooses to write over that checkout's files.

- Scenario: Two studios on one site
  - **WHEN** a studio in a second clone opens a guide of a site that a running studio has open
  - **THEN** the second says in which checkout the site is open and changes neither that site's drafts nor its captures

- Scenario: A checkout with another version
  - **WHEN** a draft started from version 7 of a guide opens in a checkout whose `guides/` holds version 6
  - **THEN** the panel says so, and **Write guide** is not available until the author chooses to write over that checkout's file

### New: A draft goes out to a file and comes back in on the author's action
The author SHALL be able to write the open draft, and the site's captures, out to the checkout's work area, and to take a draft back in from that file. Each capture SHALL be checked with the session's personal values as it goes out. A file that comes in SHALL be checked as the studio checks its own writes; where it is not a recipe, or holds a token form, an email address, or a personal value, the draft SHALL stay as it was. The steps that a taken-in file changes SHALL be unverified.

- Scenario: A construct that the panel does not edit
  - **WHEN** the author writes the draft out, adds a condition to a next action in the file with an editor, and takes the file in
  - **THEN** the draft has the condition, the panel describes it in words, and that step is unverified

- Scenario: A file with a login
  - **WHEN** the file that the author takes in holds the author's login in a by-hand sentence
  - **THEN** the draft is as it was, and the panel names a personal value at its line in the file

- Scenario: Half a file
  - **WHEN** the file that the author takes in is not a recipe
  - **THEN** the draft is as it was, and the panel names the failure

### New: A draft that fails the recipe check still opens
The studio SHALL open a draft, and a guide in `guides/`, that fails the recipe check, SHALL list each failure in words with the step it belongs to, and SHALL run the steps that are complete.

- Scenario: A step without a by-hand sentence
  - **WHEN** a draft's second step has no by-hand sentence
  - **THEN** the draft opens, the list of what is left names the missing sentence, and the first step runs on its page

- Scenario: A guide file that fails the check
  - **WHEN** a file in `guides/` has a step without a Done condition
  - **THEN** the home screen lists the guide with that failure, and opening it shows the failure in the list of what is left

### Returns, with this wording: The studio runs recipes from the clone's files and reloads them live
The studio SHALL read and run, at run time, the guides in the clone's `guides/` directory and the drafts in its store, and SHALL run a draft before the guide is first written. A change that the author makes in the studio SHALL apply to the running guide at once. A change of the open guide's file on disk SHALL apply without a restart and without reloading the page. A changed file that is not a recipe SHALL leave the guide running as it was, and one that is a recipe with a failing step SHALL run its complete steps.

- Scenario: A hand edit of the open guide
  - **WHEN** the author changes a step's label in the open guide's file in `guides/` with an editor and saves the file
  - **THEN** the strip shows the new label without a restart and without reloading the page

- Scenario: A broken edit
  - **WHEN** an editor saves the open guide's file as text that is not a recipe, such as half a file
  - **THEN** the studio names the failure and keeps running the guide as it was

- Scenario: A draft built from scratch
  - **WHEN** the author starts a guide and answers that the page in the window is one the guide works on
  - **THEN** the studio shows the step as found on the page, before anything is written to `guides/`

### Changes a requirement that exists then: The work area stays out of the repository
In the clone the studio SHALL keep only the files that the author wrote out, in a work area that Git ignores by the project's rule and by the directory's own.

- Scenario: A clone without the project's rule
  - **WHEN** the studio saves a draft and a capture in a clone whose `.gitignore` lacks the rule
  - **THEN** `git status` shows no file of the work area, of the draft, or of the capture


## Stage 8: What the page shows

### New: The panel reports the current page in the page's words
For the page in the window, the panel SHALL name the step that the guide sees there and SHALL say, for each part of that step, whether the guide finds it, what the guide reads from it, and whether its value is as the guide wants. It SHALL name each part by what the page shows, such as a field's label or a button's text, and SHALL NOT require the author to read a matcher.

- Scenario: A step that passes
  - **WHEN** the page shows the name step with the name that the guide wants
  - **THEN** the panel lists the field labelled Token name as found and as wanted

- Scenario: A field that differs
  - **WHEN** the page shows another expiry than the guide wants
  - **THEN** the panel lists the expiry as found and says that it differs

### New: A step on another page is told apart from a broken step
The panel SHALL list a step whose page is not the one in the window as on another page, without a failure. It SHALL report a step as broken only when the page in the window is one that should show the step, by the saved pages of that same page, whose record names the step's marker as shown, and the guide does not find it there.

- Scenario: A wizard's second page
  - **WHEN** the window shows a wizard's first page, both pages are saved, and one route of the recipe covers both
  - **THEN** the panel lists the second page's step as on another page and reports no failure for it

- Scenario: A later step of a form
  - **WHEN** a form shows four steps' markers at once, the guide offers the first, and the provider renames the marker of the third
  - **THEN** the panel reports the third step as broken, because every saved page of the form shows its marker

- Scenario: A renamed heading
  - **WHEN** the provider renames the heading that marks a step, and the window shows that step's page
  - **THEN** the panel says that this page should show the step and that its marker was not found

- Scenario: A step that shows only after a click
  - **WHEN** the window shows a form whose confirmation dialog, a step of its own, is not open
  - **THEN** the panel lists the dialog's step as not showing yet, without a failure

### New: A failure says what is missing and offers candidates
For a part that the guide does not find, or finds more than once, the panel SHALL say what the guide looked for, SHALL show where the part was on the step's saved page, and SHALL offer the elements of the page in the window that could take its place, each outlined on the page when the author points at its entry. When the guide discards the page's reply, the panel SHALL say which rule the reply broke.

- Scenario: A renamed label
  - **WHEN** the provider renames the label Token name to Name
  - **THEN** the panel says that no field labelled Token name was found and offers the field labelled Name

- Scenario: Two matches
  - **WHEN** a part's matcher finds two buttons
  - **THEN** the panel says that two were found and offers each, with what tells them apart

### New: The panel shows and verifies what it does not edit
A draft MAY hold constructs that the panel has no control for: a matcher scoped to another element or written as a CSS selector, a fill that prepares another, a next action offered under a condition or only after a fill, what the page adds by itself, a Done condition other than the page showing the app's value, and a scrub rule's pattern. The panel SHALL describe each in words, SHALL verify it as any other part, and SHALL say that it is edited in the draft's file.

- Scenario: A conditional action
  - **WHEN** a draft's step offers Regenerate only when the expiry is within 7 days
  - **THEN** the panel says so in words and shows whether the condition holds on the page

### New: A capture records which steps its page showed
Each capture taken with a guide open SHALL record that guide and every step and interruption of it whose marker the page showed, whichever step the strip offered. A capture taken without a guide SHALL record that no guide looked at it. The record SHALL be written with the capture's fixture.

- Scenario: A form with four steps
  - **WHEN** the author captures a form that shows four steps' markers while the guide offers the second
  - **THEN** the capture records all four steps

- Scenario: A capture while exploring
  - **WHEN** the author captures a page of a site that has no guide yet
  - **THEN** the capture records that no guide looked at it, and no step is judged by it

### Changes a requirement that exists then: The scaffold submits nothing on the provider
The studio SHALL NOT press any page button, submit a form, or relay a next action. Only a click that the developer makes on the page outside pick mode SHALL move the page on. Where the guide would relay a next action, the studio SHALL show the one element that the relay would click and how many elements match it.

- Scenario: The studio's window
  - **WHEN** the studio is started and its window is open
  - **THEN** it has loaded no provider's page and has sent nothing to one

- Scenario: A next action
  - **WHEN** the current step's fields are done and its next action is **Generate token**
  - **THEN** the studio outlines the page's **Generate token** button with a match count of one
  - **AND** the button receives no click until the developer clicks it on the page


## Stage 9: Repair by pointing

### New: A repair re-points one part and keeps what it means
The author SHALL be able to point at an element of the page as the new place of a part. The part SHALL keep its kind, its value, its options, and its place in the step's Done condition, and the panel SHALL show at once whether the step passes. A repair of one part SHALL NOT make another step unverified.

- Scenario: Re-pointing a field
  - **WHEN** the author points at the field labelled Name as the place of the token name
  - **THEN** the step fills that field with the token name as before, and the panel shows the part as found

- Scenario: The other steps
  - **WHEN** the author repairs a part of the first step of a written guide
  - **THEN** only the first step is unverified

### Returns, with this wording: Pick mode keeps the click from the page and proposes a matcher
In pick mode, a click on the page SHALL select an element for the studio and SHALL NOT reach the page or follow a link. The studio SHALL choose a matcher for the element that finds exactly one element by the guide's rule, preferring its label, its accessible name, or its `name` attribute over a CSS path, and SHALL describe the choice in the page's words. Where the element's own text is the value it shows, the studio SHALL choose the element around it that holds whatever value the control shows.

- Scenario: Picking a button
  - **WHEN** the author picks the page's **Generate token** button in pick mode
  - **THEN** the page does not submit
  - **AND** the panel names the pick as the button Generate token

- Scenario: A label that two controls share
  - **WHEN** the author picks a control whose label text names two controls on the page
  - **THEN** the studio chooses a matcher that finds one, and the panel names the pick with what tells it apart, such as the section it is in

- Scenario: Leaving pick mode
  - **WHEN** the author presses **Esc** in pick mode
  - **THEN** pick mode ends with nothing selected and the next click reaches the page

- Scenario: A container around a menu
  - **WHEN** the author picks GitHub's expiry menu button, whose text is the chosen expiry and whose id the page generates on each load
  - **THEN** the studio chooses the element around the menu and its date field by its own id, `#token-expiration`, which finds exactly one element

### Changes a requirement that exists then: A draft is kept outside the recipe directory as it is made
- Scenario: A written guide that is changed
  - **WHEN** the author changes a step of a guide that `guides/` holds
  - **THEN** the change is in the draft, and the file in `guides/` is as it was


## Stage 10: Build: pages

### New: The panel asks what an unknown page is
On a page of the site where the guide sees no step and no interruption, the panel SHALL ask whether the page is one that the guide works on, one that interrupts, such as a sign-in, a two-factor, or a confirm-access page, or neither. A page that the guide works on SHALL gain a step, and a page that interrupts SHALL gain an interruption, a page state of the draft, with the route of that page, each with a marker that the studio proposes from the page.

- Scenario: A sign-in page first
  - **WHEN** a new draft's first page is the provider's sign-in page and the author answers that it interrupts
  - **THEN** the draft gains an interruption with the page's heading as its marker, and needs no step for it

- Scenario: A page the guide works on
  - **WHEN** the author answers that the page is one the guide works on
  - **THEN** the draft gains a step that the page shows, with a marker that finds exactly one element

### New: The panel names the next action and what is left
While a draft is open, the panel SHALL name one next action for the author on the page in the window and SHALL list everything that keeps the guide from being written: each failure of the recipe check, each step that is not verified, and each failing part.

- Scenario: A blank draft
  - **WHEN** a draft without steps opens on a page of the site
  - **THEN** the panel asks what the page is

- Scenario: One step left
  - **WHEN** every step but the last is verified
  - **THEN** the list names the last step and the page on which to verify it

### New: The author reorders and removes steps and parts
In the panel's flow, the author SHALL be able to move a step before or after another, remove a step, and remove a part of a step. A removed fill SHALL take its reading, its Done condition, and its preset along. A moved step and each step that it passed SHALL be unverified, because the guide offers the first step that is not done. The fixtures of a removed step SHALL be listed as removed by the next write.

- Scenario: Reordering steps
  - **WHEN** the author moves a step up and writes the guide
  - **THEN** both steps had to be verified again first, and the recipe file lists the step before the one it passed

- Scenario: Removing a step
  - **WHEN** the author removes a step of a written guide
  - **THEN** the write's list names that step's fixtures as removed

### Changes a requirement that exists then: The home screen lists recipes and starts new ones
The home screen SHALL list, for each guide, whether it has a draft and how much of that is left.

### Changes a requirement that exists then: A draft is kept outside the recipe directory as it is made
- Scenario: Quitting in the middle
  - **WHEN** the author marks an interruption and one step's marker, quits the studio, and starts it again
  - **THEN** the draft opens with both, and `guides/` holds no file of it


## Stage 11: Build: parts

### Returns, with this wording: Pick mode asks what the element is
After a pick, the studio SHALL ask what the guide does with the element, offering what fits its kind: mark the page, type an app value, choose an option for an app value or a fixed option, check a box, press it to move on, read the new token from it, or only check that it shows. It SHALL derive the reading and the Done condition of a field that the guide fills. A fill SHALL take its value only from the app's fixed list of values or a fixed option label.

- Scenario: A field to fill
  - **WHEN** the author picks the token name field and answers that the guide types the token name there
  - **THEN** the step's fill sets that field from the app's token name, and the step is done when the page shows that name

- Scenario: A button
  - **WHEN** the author picks a button
  - **THEN** the panel offers to press it to move on and does not offer to type a value

### New: The author types no recipe syntax
The studio SHALL derive each matcher, route, step id, fixture name, and option map from what the author points at and answers. Where a choice on the page stands for a value of the app, the studio SHALL ask which of the page's options means each value, offering the options that the page shows. The recipe's text SHALL stay available to read.

- Scenario: A menu of levels
  - **WHEN** the author marks a menu as set from a permission's level
  - **THEN** the panel asks which of the menu's options means read and which means write, as a choice among the options that the page shows

- Scenario: A page on a new path
  - **WHEN** the author answers that a page whose path no route of the draft covers is one the guide works on
  - **THEN** the draft gains a route for it, with each all-digit segment as `*`, before the step runs there, and the author types no route

- Scenario: A step of a draft on a page that no route covers
  - **WHEN** a draft that the author took in from a file has a step whose marker the studio finds on a page that no route of the draft covers
  - **THEN** the panel offers to add that page to the guide with one action, and the step runs there after it

### Returns, with this wording: The values the app fills in apply to the open page
The panel SHALL show the test values for the app values that the open guide uses, and no other, each with the configuration app's default. A change of a test value SHALL apply to the page in the window without a navigation. The studio SHALL name each preset whose value, with the current test values, none of its field's options has.

- Scenario: A guide that fills two values
  - **WHEN** the open guide fills only a token name and an expiry
  - **THEN** the panel shows those two test values and no permission level

- Scenario: A Done condition on repositories
  - **WHEN** the review guide shows its repository step and the author sets the repositories to ones that the page lists
  - **THEN** the step's Done condition holds and the strip moves to the next step without reloading the page

- Scenario: An expiry that no option has
  - **WHEN** the expiry field's options are 7, 30, 90, and 366 days and the author sets the expiry to 1 day
  - **THEN** the studio says that `expires_in=1` is none of the field's options and that the guide cannot choose or confirm it

### New: The studio proposes a step's words
For a new step, the studio SHALL propose its label and its by-hand sentence from the page, for the author to change.

- Scenario: A step with two fields
  - **WHEN** a step fills the fields labelled Token name and Expiration
  - **THEN** the panel proposes a by-hand sentence that names both fields

### Returns, as it was: The studio builds the opening address
The studio SHALL build the recipe's opening address from its preset fields: the page on which the developer marked a preset, with one query parameter per preset, which carries an app value or fixed text that the developer chose. It SHALL show the opening address with the current values the app fills in, and **Open with presets** SHALL load it in the guide window without closing the window.

- Scenario: Opening with presets
  - **WHEN** the developer, who started the recipe on the site's settings page, marks the token name field on the form as preset by `name` and presses **Open with presets**
  - **THEN** the window loads the form's address with `name` set to the token name that the app fills in
  - **AND** the form shows that name

### Changes a requirement that exists then: The studio keeps what the developer typed
- Scenario: Another section's action
  - **WHEN** the author types a by-hand sentence without leaving the field, and changes a test value
  - **THEN** the typed sentence is still in its field, and no file holds it yet


## Stage 12: Verify a step

### New: A step is verified on its live page
A step SHALL count as verified only when the studio has seen it pass on a live page of the provider: the guide shows it there, finds its parts, reads its readings, and, where it has fields to set, each of its fills ran because the guide called for it and set its field, and the guide then called for no further fill of the step. The studio SHALL record the date.

- Scenario: A fill that works
  - **WHEN** the guide calls for a step's fills on the live page, the studio's fill runs each, each sets its field, and the guide then calls for none
  - **THEN** the step is verified

- Scenario: A step that is done only when the page moves on
  - **WHEN** a wizard's step fills a name and is done only once its Next link is gone, and the studio's fill set the name while the link still shows
  - **THEN** the step is verified: its fill ran and set the name, and its next action is found

- Scenario: A fill that the guide does not call for
  - **WHEN** a step chooses All repositories, the page shows another choice that the step's Done condition also accepts, and the guide therefore calls for no fill
  - **THEN** that fill is not proven, and the panel says to set the field on the page to a state that the guide would change

- Scenario: A page that already shows what the guide wants
  - **WHEN** a step's field shows the wanted value as the page opens, so that the guide has nothing to fill
  - **THEN** the step is not verified, and the panel says to change the test value, or the field on the page, so that the fill has work to do

### New: The author verifies a step with one action on its page
On a page that shows a step, the panel SHALL offer to verify that step. The action SHALL run the guide's own fill for the step, which presses nothing on the page that submits, judge the step, and say what passed and what did not. The author SHALL make every click that moves the page on.

- Scenario: Verifying one step
  - **WHEN** the author presses the action on the page that shows the name step
  - **THEN** the studio fills the name, the panel lists each part with its verdict, and the step is verified or names what failed

- Scenario: A step with a submitting next action
  - **WHEN** the author verifies the step whose next action is Generate token
  - **THEN** the panel lists that button as found, and the button receives no click from the studio

### New: A change unverifies only the steps it touches
A change of a step, of its place among the steps, of the route of its page, or, for a step with preset fields, of the opening address SHALL make that step unverified. No other change SHALL make a step unverified.

- Scenario: A route that is removed
  - **WHEN** another program removes the route of a verified step's page from the draft
  - **THEN** that step is unverified, and the steps of other pages stay verified

- Scenario: A sentence of another step
  - **WHEN** the author changes the by-hand sentence of the third step
  - **THEN** the first two steps stay verified

### New: A verified step's saved pages show it before and after its fill
For a step with a fill, the studio SHALL capture the page as the fill finds it, which is the step's fixture and the page on which a test runs the fill, and again when its fills have finished. For a step with preset fields, the page as the opening address shows it SHALL be the step's fixture, and the page before the fill, opened without the presets, SHALL be its situation `unprefilled`. For a step without a fill, the studio SHALL capture the page that shows it.

- Scenario: A fill step
  - **WHEN** the studio verifies a step that fills a name
  - **THEN** the step's capture shows the name field as the page opened, before the fill

- Scenario: A preset step
  - **WHEN** the studio verifies a preset step from the opening address and from the page without presets
  - **THEN** its captures are the prefilled page and, as `unprefilled`, the plain page before the fill

### New: A step with preset fields is verified both ways
A step with preset fields SHALL be verified only when the guide called for no fill of them on the page that the opening address opened, and the studio's fill set them on the page opened without the presets.

- Scenario: Only ever prefilled
  - **WHEN** a step with preset fields showed the wanted values as the page opened, and was never filled from a page opened without presets
  - **THEN** the step is not verified, and the list of what is left says to open the page without presets

### New: Verification follows what each part is
The studio SHALL judge each part as the guide uses it. A marker, a field that the guide fills, a single reading, a next action, and a token field SHALL each be found exactly once. A reading that counts or reads a list MAY find any number, and a part that an earlier fill of the same step brings up MAY be absent before that fill. A step without a fill SHALL pass when the guide shows it and finds its next action or token field, if it has one.

- Scenario: A step that only says what to do by hand
  - **WHEN** a step has a marker and a by-hand sentence and no fill, next action, or token field, and the live page shows it
  - **THEN** the step is verified

- Scenario: A count
  - **WHEN** a step counts the rows of a list and the page shows three rows
  - **THEN** the count's part passes

- Scenario: A row that a fill adds
  - **WHEN** a step's second fill sets a row that its first fill adds, and the page opens without the row
  - **THEN** the step is not failing before the fill; the first fill is proven when the row is there after it, and the step is verified once both fills ran and the guide calls for no further fill

### New: A capture that is scrubbed again unverifies its step
A step SHALL be unverified when a later look scrubs the capture that it was verified on, and the panel SHALL give that reason.

- Scenario: A scrub that takes away a step's marker
  - **WHEN** a later look scrubs a login out of the heading that marks a step on the capture that the step was verified on
  - **THEN** the step is unverified, and the panel gives that reason

### Changes a requirement that exists then: A draft is kept outside the recipe directory as it is made
What was verified SHALL be there, as the draft is, after the studio quits, the window closes, or the provider's session ends.

### Changes a requirement that exists then: The work area stays out of the repository
- Scenario: What the clone holds
  - **WHEN** the author captured pages and verified steps, and has written no guide
  - **THEN** the clone holds, of the studio's, nothing but what the author wrote out to its work area


## Stage 13: Site profiles

### New: A site's guides share one site profile
The pages that interrupt on a site, the routes of those pages, and the rules that find personal values on the site's pages SHALL be one profile of the site, which every guide of that site uses and none copies. A new draft on a site that has a profile SHALL start with it. A new or changed interruption SHALL be unverified until the studio finds it on a live page.

- Scenario: A second guide of a site
  - **WHEN** the author starts a second guide on a site whose profile has a sign-in interruption and a rule for the login
  - **THEN** the draft recognizes the sign-in page and collects the login, and its own file holds neither

- Scenario: A sign-in page on a path of its own
  - **WHEN** a guide whose own routes cover only `/tokens/*` is sent to the site's sign-in page at `/login`, which the profile's interruption is on
  - **THEN** the strip shows the sign-in interruption there

### Changes a requirement that exists then: The developer marks personal values on the page
A pick SHALL be able to mark the element's text, or a part of its text or an attribute that the author clicks, as a personal value with its kind, with or without a draft. The studio SHALL then propose a rule for the site's profile that finds that value on every page, for the author to accept. The values that the profile's rules find on a page SHALL join the session's personal values when the page loads. No personal value SHALL be written to a file, and none SHALL need to be typed before the author starts.

- Scenario: Marking the login
  - **WHEN** the author picks their login on the page, answers that it is a personal value of kind login, and captures the page
  - **THEN** the capture holds `login-placeholder` where the page showed the login
  - **AND** no file that the studio writes holds the login

- Scenario: A collected login
  - **WHEN** a page that the profile's rule names the login on loads in the studio
  - **THEN** the personal values list the login as collected

- Scenario: Part of a sentence
  - **WHEN** the author picks the line "Signed in as LOGIN · LOGIN/dotfiles" and takes LOGIN from its parts
  - **THEN** LOGIN joins the personal values, and every place on the page that shows it is scrubbed, while "/dotfiles" stays

- Scenario: A value in an attribute only
  - **WHEN** the author picks an avatar whose login is only in its alt text
  - **THEN** the studio offers the alt text and its parts to take the login from

- Scenario: A rule from a marked value
  - **WHEN** the author marks their login in the page's header, and the page also holds it in a meta tag
  - **THEN** the studio proposes a rule that reads the login from the meta tag on every page of the site

### Changes a requirement that exists then: The panel asks what an unknown page is
On a page of the site where the guide sees no step and no interruption, the panel SHALL ask whether the page is one that the guide works on, one that interrupts, such as a sign-in, a two-factor, or a confirm-access page, or neither. A page that the guide works on SHALL gain a step, and a page that interrupts SHALL gain an interruption in the site's profile with the route of that page, each with a marker that the studio proposes from the page.

- Scenario: A sign-in page first
  - **WHEN** a new draft's first page is the provider's sign-in page and the author answers that it interrupts
  - **THEN** the site's profile gains an interruption with the page's heading as its marker, and the draft needs no step for it

- Scenario: A page the guide works on
  - **WHEN** the author answers that the page is one the guide works on
  - **THEN** the draft gains a step that the page shows, with a marker that finds exactly one element

### Removes: The studio applies its own scrub rules on a site it knows
**Reason**: The studio owns the site rules. A shared site profile makes the rules and interruptions available to every guide on the site.
**Migration**: "A site's guides share one site profile" replaces it. GitHub's rules move from the studio's own file into GitHub's profile, and the page states that the GitHub guides share move from their recipes into it.

### Changes a requirement of `token-guide`: One recipe file drives every part of a guide
Each guide SHALL be defined once, as a recipe file in the repository: an ordered list of steps for one provider and one kind of credential. A step SHALL state how it is recognized, what is read, what a fill sets and from which app value, when it is done, the page's next action, and the by-hand sentence. A one-page form and a wizard SHALL use the same recipe format, and the page script, the host's checks, the strip, the step list, and the fixtures SHALL follow the recipe. The page states that every guide of a site shares, such as its sign-in page, the routes of those pages, and the site's scrub rules SHALL be defined once, in the site's profile file in the repository, and a guide SHALL use the profile of its origin together with its recipe: it SHALL recognize the profile's page states on the profile's routes as on its own, and SHALL show no step and fill nothing on a route that only the profile has.

- Scenario: A step is renamed
  - **WHEN** a step's label changes in the guide's recipe file and the app is rebuilt
  - **THEN** the strip and the app's step list both show the new label

- Scenario: A reply for the wrong step
  - **WHEN** the page returns a field that the recipe does not allow in the current step
  - **THEN** the host discards the reply and the strip treats the page as not matching

- Scenario: A sign-in page from the site's profile
  - **WHEN** two guides of one site run, the site's profile has a sign-in page state on a route of its own, and neither recipe file has that state or that route
  - **THEN** each guide's strip shows the profile's sign-in label and by-hand sentence on the sign-in page

### Changes a requirement of `token-guide`: Recipes are checked at build and embedded in the app
Every recipe file, together with its site's profile, SHALL pass the recipe check at build and test time, which accepts a fill only with a value that the host provides or a fixed option label, and a build SHALL NOT produce the configuration app when a recipe or a profile fails it. The configuration app SHALL run only the recipes and profiles embedded in it at build time and SHALL NOT read a recipe or a profile from disk or any other source at run time. A new or changed recipe or profile SHALL reach the app only through a new build.

- Scenario: A recipe without a by-hand sentence
  - **WHEN** a recipe file has a step with no by-hand sentence and the app is built
  - **THEN** the build fails and names the step's place in the recipe
  - **AND** no configuration app is built

- Scenario: A recipe file changed after the build
  - **WHEN** the app is built, and then a recipe file in the repository or beside the app changes a step's label
  - **THEN** the app's guide still shows the label it was built with

- Scenario: A recipe that names an unknown app value
  - **WHEN** a recipe's fill names a value that the app does not provide
  - **THEN** the recipe check fails and names the fill's place in the recipe

- Scenario: A profile and a recipe that share a page state's id
  - **WHEN** a recipe has a page state whose id its site's profile also has, and the app is built
  - **THEN** the build fails and names the page state's place in the recipe

### Changes a requirement of `token-guide`: The guide acts only on the provider's token pages
The guide SHALL run its page script only when the page's address has the exact origin and a route of the guide's recipe or of its site's profile, checked by the host before the script runs and again inside the page. On a route that only the profile has, the script SHALL look for page states only: the guide SHALL show no step, fill nothing, and relay no click there. The page SHALL be able to load only HTTPS addresses. The page SHALL NOT be able to call any command of the app, and the strip SHALL be able to call only the guide's commands. A navigation SHALL cancel any action in flight.

- Scenario: A federated sign-in
  - **WHEN** the provider sends the user to an identity provider on another HTTPS origin
  - **THEN** the page loads it and the guide runs no script there

- Scenario: A navigation during a fill
  - **WHEN** the page navigates while a fill's action is in flight
  - **THEN** the action's result is discarded and the fill stops

- Scenario: A step's marker on a profile's route
  - **WHEN** a page on a route that only the site's profile has shows no page state of the profile, and shows an element that a step's marker of the recipe would find
  - **THEN** the strip shows no step, and the guide offers no fill and no next action there

- Scenario: Another language on a profile's route
  - **WHEN** a page on a route that only the site's profile has is in a language that the recipe does not list
  - **THEN** the strip names no step of the recipe and shows no by-hand sentence of one


## Stage 14: Write guide

### New: A guide is written once, when every step is verified
**Write guide** SHALL be available only when the draft passes the recipe check and every step is verified on a live page. The panel SHALL name each condition that is not met.

- Scenario: One unverified step
  - **WHEN** one step of a draft is not verified
  - **THEN** **Write guide** is not available, and the panel names the step

### New: One write writes the recipe, the fixtures, and the manifest
**Write guide** SHALL write, in one write, the recipe, the fixtures from the captures of the verified steps, of their situations, and of the interruptions, and the manifest. It SHALL remove the fixtures of a removed step, SHALL raise the recipe's version by one when the recipe changed, and SHALL leave the version as it is when only fixtures changed.

- Scenario: A repaired guide
  - **WHEN** the author repairs and verifies one step of a written guide and presses **Write guide**
  - **THEN** the panel lists the recipe and that step's fixture as replaced, and after the author confirms, the recipe's version is one higher

- Scenario: A run that changed nothing
  - **WHEN** the author verifies every step of a written guide again, without a change, and writes the guide
  - **THEN** the fixtures and the manifest's dates are new, and the recipe and its version are as before

### New: The write shows what each fixture holds before it writes
Before **Write guide** writes, the studio SHALL show, for each fixture that the write adds or replaces, each kind of value that the scrub replaced and how often, and SHALL offer the saved page to look at. The manifest SHALL record, for each fixture, its file, the step or interruption, the service, the recipe version, the date of the capture, the page's scrubbed address, the steps and interruptions whose markers the page showed, and its situation when it has one.

- Scenario: What was replaced
  - **WHEN** the scrub replaced the login twice and one session value in a step's capture
  - **THEN** the write's summary shows a login with a count of two and a session value with a count of one for that fixture, before anything is written to `testdata/`

- Scenario: The manifest
  - **WHEN** the author writes a guide whose name step was verified on a page signed in as `example-user`
  - **THEN** the manifest lists that step's fixture with the service, the recipe version, the date, and the address, and the fixture holds `login-placeholder` where the page showed `example-user`

### New: A write that fails part-way is put back
When **Write guide** cannot replace one of its files, the studio SHALL put back each file that the same write already replaced and SHALL say that nothing was written. Where it cannot put a file back, it SHALL name each file that was written and each that was not.

- Scenario: The recipe cannot be replaced
  - **WHEN** the fixtures were replaced and the recipe file cannot be
  - **THEN** the fixtures are as before the write, and the panel says that nothing was written

### Returns, with this wording: No write replaces a file unseen
The studio SHALL NOT replace or remove a file of the repository that the author was not shown. A capture SHALL never replace a capture: a further capture of a page gets the next number. Before **Write guide** writes, the studio SHALL list each file that the write adds, replaces, or removes and SHALL write only on the author's confirmation of that list as it still stands on disk.

- Scenario: Two captures of one page
  - **WHEN** the author captures the new-token form and then captures it again with its expiry menu open
  - **THEN** both captures are kept, the second with the next number

- Scenario: A file that appears before the write
  - **WHEN** a fixture of the same name appears on disk after the list was shown and before the author confirms
  - **THEN** the studio writes nothing and shows the list again

### New: The write includes the site's profile
**Write guide** SHALL write the site's profile when it changed, with the fixtures of its interruptions, in the same write as the guide, SHALL list those files before it writes, and SHALL put them back with the others when the write fails part-way. It SHALL be available only when every new or changed interruption was found on a live page.

- Scenario: An interruption changed in the profile's file
  - **WHEN** the marker of the site's sign-in interruption is changed in the profile's file, and no live page has shown that interruption since
  - **THEN** **Write guide** is not available until a live page has shown it, and the panel says so

- Scenario: A guide and its profile
  - **WHEN** the author writes the first guide of a site whose profile has a verified sign-in interruption
  - **THEN** the list names the profile and the interruption's fixture as added, and one write writes them with the guide

### New: A privacy finding holds the write
**Write guide** SHALL NOT be available while the draft, or a capture or fixture that the write uses, has a privacy finding, and the list of what is left SHALL name each finding.

- Scenario: A fixture with a value learned later
  - **WHEN** a fixture in `testdata/guides/` holds a name that the session learned after it was written
  - **THEN** **Write guide** is not available until that fixture is replaced, and the panel names the file and the line

### Changes a requirement that exists then: The home screen lists recipes and starts new ones
The home screen SHALL list each guide with when it was last verified.

- Scenario: A guide with a draft
  - **WHEN** a written guide has a draft with one unverified step
  - **THEN** the home screen lists the guide with its version, the date it was last verified, and one thing left


## Stage 15: Test runs

### New: A test run stops before any click that submits
A test run SHALL walk the guide on the live site in step order, fill each step with a token name that marks a test, and record a verdict per step. The author SHALL make each click that moves the page on. A test run SHALL stop at the first next action that the recipe marks as submitting and SHALL name the steps that it did not reach. It SHALL stay open there, with submitting guarded, until the author ends it, runs it again, or submits for real.

- Scenario: A form that submits
  - **WHEN** a test run reaches the step whose next action is Generate token, which the recipe marks as submitting
  - **THEN** the run stops there, and the steps after it are listed as not reached

### New: A run's verdicts are kept
The verdicts of a guide's last run, with each failing part and each step that was not reached, SHALL be there after the studio restarts, in another checkout, and after the guide is written, until the next run of that guide.

- Scenario: A failed run in a worktree that is gone
  - **WHEN** a test run of a written guide found the second step failing, and the author removes that worktree and starts the studio in another
  - **THEN** the home screen lists the guide with that run's date and one failing step, and opening it names the part

- Scenario: After the write
  - **WHEN** every step of a draft passed a run, and the author writes the guide and opens it again
  - **THEN** the home screen still lists that run's date and that every step passed


## Stage 16: The submit guard

### New: A held click is explained
While a test run is open, on a page that shows a step of the guide and no interruption, the studio SHALL keep from the page every click on a control that submits a form, every submission of a form, and every click on an element that a submitting next action of the recipe names, whichever step the guide offers at that moment. The panel SHALL say at once that the studio held it back, why, and what was held, and SHALL offer **Submit for real** and a way to stay in the test run.

- Scenario: A click on Generate token in a test run
  - **WHEN** the author clicks the page's Generate token button during a test run
  - **THEN** the page does not submit, and the panel says that the studio held the click back because a test run stops before a click that submits

- Scenario: A click before the guide reaches that step
  - **WHEN** the guide still offers the first step of a form, and the author clicks Generate token, the submitting next action of a later step
  - **THEN** the click is held and explained

- Scenario: A submit button that the recipe does not name
  - **WHEN** a page has two Update buttons that submit, the recipe names one, and the author clicks the other during a test run
  - **THEN** the page does not submit, and the panel says that the click on Update was held back

- Scenario: The Enter key in a field
  - **WHEN** the author presses the Enter key in a field of the guide's form during a test run
  - **THEN** the page receives no submission, and the panel says that a submission of the form was held back

### New: The guard holds only what a guide's page submits
On a page that shows an interruption or no step, the studio SHALL hold nothing. The panel SHALL say, before a draft's first run, that the guard cannot see a button that submits by script and that the recipe does not name.

- Scenario: Signing in during a test run
  - **WHEN** the provider shows its sign-in page during a test run and the author submits the sign-in form
  - **THEN** the page receives the submission as without a run

### New: Submit for real sends the held click once
**Submit for real** SHALL say that it submits to the provider and what may follow, such as a real token. On one click it SHALL send what was held, once: a click to the very element whose click was held, or the held submission of that form with the control that caused it, and the run SHALL go on as a full run. If the page no longer shows that element or form in the same document, it SHALL send nothing and say so. Without something held, the studio SHALL offer no such action.

- Scenario: Submit for real
  - **WHEN** the author presses **Submit for real** after a held click on Generate token
  - **THEN** the page's Generate token button receives one click, and the run goes on as a full run

- Scenario: The button that was clicked
  - **WHEN** the author's held click was on the second of two Update buttons, and the author presses **Submit for real**
  - **THEN** that second button receives the click

- Scenario: A held submission
  - **WHEN** the held thing was a submission by the Enter key, and the author presses **Submit for real**
  - **THEN** the form is submitted once as the Enter key would have, with the page's own checks and handlers

- Scenario: A page that changed in between
  - **WHEN** the page draws its form again after the held click, and the author then presses **Submit for real**
  - **THEN** no element receives a click, and the panel says that the page changed and to click the button on the page again

- Scenario: Pressed twice
  - **WHEN** the author presses **Submit for real** twice
  - **THEN** the held button receives one click

### Changes a requirement that exists then: The scaffold submits nothing on the provider
The studio SHALL NOT press any page button, submit a form, or relay a next action by itself. A click that the author makes on the page outside pick mode SHALL move the page on. The one thing that the studio sends SHALL be the author's own click on **Submit for real**: one click to the very element whose click the studio held back, or the one form submission that it held back. Where the guide would relay a next action, the studio SHALL show the one element that the relay would click and whether the guide finds it exactly once.

- Scenario: The studio's window
  - **WHEN** the studio is started and its window is open
  - **THEN** it has loaded no provider's page and has sent nothing to one

- Scenario: A next action
  - **WHEN** the current step's fields are done and its next action is **Generate token**
  - **THEN** the studio outlines the page's **Generate token** button and the panel lists it as found
  - **AND** the button receives no click until the author clicks it on the page or presses **Submit for real**

### New: A full run ends with the test token's deletion
A full run SHALL start only when the author asks for it by name or presses **Submit for real**, after the panel says that it submits to the provider and what may follow. It SHALL go on as a test run does, with nothing held back, and SHALL end by saying which actions it submitted at the provider, with the test token's name where it filled one, and asking the author to delete or undo what they made.

- Scenario: Asking for a full run
  - **WHEN** the author asks for a full run by name and confirms
  - **THEN** a click on Generate token reaches the page, and when the run ends, the panel names the test token to delete

- Scenario: A run that changes a token
  - **WHEN** a full run of a guide that updates an existing token ends after the author pressed Update
  - **THEN** the panel says that Update was submitted on the token that the author opened, and names no new token

### New: The studio reminds of a test token until it is deleted
From the start of a full run, the studio SHALL keep a reminder of what the run may have made or changed at the provider: each submitting action that it was about to send or saw sent, with the test token's name where it filled one, on the home screen and in the panel, also after a restart and after the guide is written, until the author says that it is deleted or undone, or that nothing was made. The reminder SHALL NOT keep the guide from being written.

- Scenario: A quit right after the click
  - **WHEN** the author presses **Submit for real** and quits the studio before the page answers
  - **THEN** the studio's next start names the token that may exist and says to delete it at the provider

- Scenario: Writing before the deletion
  - **WHEN** a full run created a token and the author writes the guide without saying that the token is deleted
  - **THEN** the guide is written, and the reminder still shows

- Scenario: Nothing was made
  - **WHEN** the author says that nothing was made
  - **THEN** the reminder goes


## Stage 17: Hand-off: the draft

### New: A draft that another program writes is run and reported
The studio SHALL keep, in the checkout's work area, a copy of the open draft for another program to read and change, with a status file that says, per step, whether it is verified and each failing part with what was looked for. It SHALL run a change of that copy without a restart, except where the copies are for reading only.

- Scenario: A draft from an agent
  - **WHEN** another program writes a draft with four steps as the copy in the work area while the studio shows that site
  - **THEN** the panel lists four unverified steps, and the author enters none of them again

- Scenario: A failing part
  - **WHEN** a step of that draft names a field that the page does not show
  - **THEN** the status file names the step, the part, and what was looked for

### New: A change of the author's and one of another program are both kept
The studio SHALL keep a change of the copy that another program finished, even when a change of the author's comes at the same moment. Where the two do not fit, the other program's change SHALL stay, and the author's action SHALL be refused with the reason. Where the checkout's file system cannot give this, the copies SHALL be for reading only, and the studio SHALL say so.

- Scenario: Two changes at once
  - **WHEN** another program saves a new step into the copy while the studio applies the author's change of another step's label
  - **THEN** the draft and the copy hold both the new step and the new label

- Scenario: Two changes that do not fit
  - **WHEN** another program saves the copy without a step while the studio applies the author's change of that step's label
  - **THEN** the draft and the copy are without the step, and the panel says that the label was not changed because the step is gone

- Scenario: A file system that cannot exchange two files
  - **WHEN** the checkout is on a file system that cannot exchange two files in one step
  - **THEN** the studio takes no change from the copy of the draft, runs none, and the panel and the status file say that it is for reading only; the author's action still takes a file in

### New: A change from another program is checked before it becomes the draft
The studio SHALL take a change of the copy into the draft only when it holds no token form, no email address, and no personal value of the session. Otherwise the draft SHALL stay as it was, and the panel SHALL name each kind and line in the copy. The status file SHALL hold no personal value.

- Scenario: A login in a by-hand sentence
  - **WHEN** another program writes the author's login into a by-hand sentence of the copy
  - **THEN** the draft outside the clone is as it was, and the panel names a personal value at its line in the copy


## Stage 18: Hand-off: captures

### New: Another program reads captures only as checked copies
The studio SHALL put a copy of a capture into the checkout's work area only after the capture passed the check with the personal values of the running session. When it opens a site in a checkout, it SHALL take away the copies of that site's captures there, and SHALL put them back only once the session has its personal values: the site's rules found at least one on a loaded page, or the author said that the site shows none.

- Scenario: A new session in the same checkout
  - **WHEN** the studio starts again in a checkout whose work area holds ten copies from the last session, and no page of the site has loaded
  - **THEN** the work area holds no copy of them, and the panel says that ten captures wait until the session has its personal values

- Scenario: A sign-in page first
  - **WHEN** the first page that loads is the site's sign-in page, on which the rules find no value
  - **THEN** the ten captures still wait

- Scenario: After the first signed-in page
  - **WHEN** a page loads on which the site's rules collect the login, and none of the ten captures holds it
  - **THEN** the work area holds the ten copies

- Scenario: A site that shows nothing personal
  - **WHEN** the rules find nothing on any page, and the author says that the site shows no personal value
  - **THEN** the work area holds the copies

### New: A copy follows its capture in every checkout
When a later look changes a capture or finds in it what it cannot remove, the studio SHALL replace or remove its copy in every checkout that holds one.

- Scenario: A copy in another checkout
  - **WHEN** a second look scrubs a login out of a capture whose copy a second checkout also holds
  - **THEN** both copies hold the placeholder

### New: A capture put in by hand is checked before it is used
A capture that another person's studio made SHALL come in through a place in the work area for incoming captures. The studio SHALL look through it for the session's personal values before it uses it, SHALL keep it as a capture from elsewhere, and SHALL refuse a file that is not a page as the studio saves one.

- Scenario: A capture from a colleague
  - **WHEN** a capture file that another studio made is put into the incoming place of the site
  - **THEN** the studio lists it as from elsewhere and looks through it before any check uses it

- Scenario: A page saved by a browser
  - **WHEN** a page with script elements is put into the incoming place by hand
  - **THEN** the studio refuses it and uses none of it


## Stage 19: Offline checks

### New: A guide is checked against saved pages without a sign-in
The studio SHALL check a guide against a capture or a fixture, shown as the page at its recorded address with every network request blocked, and SHALL report per step what the guide finds and reads there. It SHALL compare what the guide shows there with the expected outcome of the capture's situation. A check against a saved page SHALL NOT make a step verified.

- Scenario: A quick check
  - **WHEN** the author checks a written guide against its fixtures without signing in
  - **THEN** the panel gives a verdict per fixture, marked as from a saved page, and no step changes its verified state

- Scenario: A situation that changed
  - **WHEN** a step's marker changes so that the guide shows no step on a fixture whose expected outcome is that step's by-hand sentence
  - **THEN** the check reports that fixture's outcome as other than expected

### New: A fill on a saved page has a verdict of its own
Whether a fill works on a saved page SHALL be a verdict apart from the page's outcome: set, where the saved page shows the fill's effect; failed, where the saved page shows that the fill cannot work, as for a menu without the option that the fill would choose; and inconclusive where the saved page cannot tell, as for a menu that the provider's script draws. An inconclusive fill SHALL NOT change the page's outcome.

- Scenario: A menu that a script draws
  - **WHEN** the author checks a step that chooses in a menu against a saved page, which has no scripts
  - **THEN** the page's outcome is the step, as expected, and the fill is reported as inconclusive

- Scenario: A menu without the option
  - **WHEN** a saved page's own menu lacks the option that a step's fill would choose
  - **THEN** the fill is reported as failed

### New: A scrubbed capture keeps its step verified when the check still shows the step
Where a later look scrubs the capture that a step was verified on, the step SHALL stay verified, with the scrubbed capture as its saved page, when a check of the scrubbed capture still shows the step, and SHALL be unverified otherwise.

- Scenario: A capture that verified a step
  - **WHEN** the look scrubs a login out of the capture on which a step was verified, and the guide still shows that step on the scrubbed capture
  - **THEN** the step stays verified, with the scrubbed capture as its saved page


## Stage 20: Situations

### New: A capture records its situation and what the guide should do there
A capture MAY name its situation, such as a form opened without presets or an account under an organization's policy, and what the guide should show on it: a named step, a named step's by-hand sentence, a named interruption, or no step. The situation and the expected outcome SHALL be written with the capture's fixture.

- Scenario: An account under a policy
  - **WHEN** the author captures a form that an organization's policy changed and marks it as by hand in its name step
  - **THEN** the written manifest lists that fixture with its situation, and the name step's by-hand sentence as its expected outcome

### New: The manifest carries a fixture's expected outcome
The manifest SHALL record, for each fixture that has them, its situation's expected outcome with the step or interruption that it names, and the home screen SHALL say in which situations a guide was last verified.

- Scenario: A fixture marked as by hand
  - **WHEN** the author writes a guide with a capture whose expected outcome is a named step's by-hand sentence
  - **THEN** the manifest lists that fixture with that outcome and that step

### New: A changed site profile is written only when every guide's saved pages still agree
Where a site has a profile, a changed profile SHALL be written only when each fixture of each guide of the site still has its expected outcome with it, and the panel SHALL name each fixture whose outcome changed.

- Scenario: An interruption that would hide another guide's step
  - **WHEN** the author changes an interruption's marker so that it is also found on a page of another guide of the site
  - **THEN** **Write guide** is not available, and the panel names that guide's fixture whose outcome changed


## Stage 21: Prefill mapping

### Changes a requirement that exists then: The studio builds the opening address
The studio SHALL offer a prefilled opening address only for a guide whose steps pass without one. The author SHALL give one example address with the provider's parameters. The studio SHALL load the page with each parameter alone and map a parameter to the one field of the guide whose shown value it changes, without a field's text leaving the page, SHALL propose what each parameter carries, an app value or the example's fixed text, for the author to confirm, and SHALL build the opening address from those. It SHALL show the opening address with the current test values and load it in the window on the author's action.

- Scenario: An example from the provider's documentation
  - **WHEN** the author gives `https://example.com/tokens/new?name=demo&expires_in=60` for a guide that fills a name and an expiry, and confirms the token name and the expiry in days as what the parameters carry
  - **THEN** the opening address carries `name={tokenName}` and `expires_in={expiryDays}`, and both steps become verify steps for those fields

- Scenario: A parameter whose value the page shows in another form
  - **WHEN** the page shows a date for `expires_in=60`
  - **THEN** the studio maps the parameter to the expiry field, because what the field shows changed, and asks what the parameter carries

- Scenario: An example value that is not the test value
  - **WHEN** the example has `name=demo` and the token name's test value is another name
  - **THEN** the studio maps `name` to the token name field, and no message from the page holds `demo` or any field's text

- Scenario: Two parameters with the same value
  - **WHEN** the example has `contents=write` and `issues=write`
  - **THEN** each is mapped to its own field, because each was loaded alone

- Scenario: A parameter that changes nothing
  - **WHEN** a parameter of the example changes what no field of the guide shows, because it sets nothing or because it sets what the page shows anyway, such as `expires_in=30` on a form that opens with 30 days
  - **THEN** the opening address leaves it out, and the panel says that it could not be mapped and to try another value for it

- Scenario: A parameter that changes two fields
  - **WHEN** a parameter changes what two fields of the guide show
  - **THEN** the studio maps it to neither and says so

- Scenario: Opening with presets
  - **WHEN** the opening address carries `name={tokenName}` and the author opens it from the panel
  - **THEN** the window loads the form's address with `name` set to the token name's test value, and the form shows that name


## Stage 22: Value gaps

### New: A missing app value is recorded as a gap
Where a field needs a value that the app does not provide, the author SHALL be able to name the value and give a stand-in to test with. The draft SHALL record it as a gap, and the guide SHALL fill and verify with the stand-in. The studio SHALL list each gap as a change that the app needs, with the value's name, its kind, and where the guide uses it. A draft with a gap SHALL NOT be written as a guide.

- Scenario: A scope the app does not have
  - **WHEN** the author marks a provider's scope field as set from a value that the app lacks and gives a stand-in
  - **THEN** the step fills the field with the stand-in, the gap is listed with its name and kind, and **Write guide** is not available

### Changes a requirement that exists then: Pick mode asks what the element is
After a pick, the studio SHALL ask what the guide does with the element, offering what fits its kind: mark the page, type an app value, choose an option for an app value or a fixed option, check a box, press it to move on, read the new token from it, or only check that it shows. It SHALL derive the reading and the Done condition of a field that the guide fills. A fill SHALL take its value only from the app's fixed list of values, a fixed option label, or a gap of the draft.

- Scenario: A field to fill
  - **WHEN** the author picks the token name field and answers that the guide types the token name there
  - **THEN** the step's fill sets that field from the app's token name, and the step is done when the page shows that name

- Scenario: A button
  - **WHEN** the author picks a button
  - **THEN** the panel offers to press it to move on and does not offer to type a value

### Changes a requirement that exists then: The values the app fills in apply to the open page
The panel SHALL show the test values for the app values that the open guide uses, and no other, each with the configuration app's default, and each gap with its stand-in. A change of a test value SHALL apply to the page in the window without a navigation. The studio SHALL name each preset whose value, with the current test values, none of its field's options has.

- Scenario: A guide that fills two values
  - **WHEN** the open guide fills only a token name and an expiry
  - **THEN** the panel shows those two test values and no permission level

- Scenario: A Done condition on repositories
  - **WHEN** the review guide shows its repository step and the author sets the repositories to ones that the page lists
  - **THEN** the step's Done condition holds and the strip moves to the next step without reloading the page

- Scenario: An expiry that no option has
  - **WHEN** the expiry field's options are 7, 30, 90, and 366 days and the author sets the expiry to 1 day
  - **THEN** the studio says that `expires_in=1` is none of the field's options and that the guide cannot choose or confirm it
