## ADDED Requirements

### Requirement: Edits in the studio apply live
A change that the author makes in the studio SHALL apply to the running guide at once, without a restart and without a page load.

#### Scenario: A repaired field
- **WHEN** the author re-points the token name field on the form
- **THEN** the strip shows the step with the repaired field, and the page was not loaded again

### Requirement: A repair re-points one part and keeps what it means
**Select on page** SHALL let the author repair a part that needs a different locator. The selected control SHALL serve every job of the part. A repair SHALL replace the locator wherever that step used it and keep each part's kind, value, options, and Done condition. A repaired part SHALL keep **Select again** while its draft is open in the same window, including after **Play again**.

#### Scenario: Re-pointing a field
- **WHEN** the author points at the renamed token name field as the place of the token name
- **THEN** the step fills that field with the token name as before, and the panel shows the part as found

#### Scenario: An element that cannot serve the part
- **WHEN** the author points at a heading as the place of the token name field
- **THEN** the draft does not change, selection stays active, and the panel says to select a text field

#### Scenario: Selecting again after restarting a play
- **WHEN** the author repairs Token name and presses **Play again**
- **THEN** the Token name row retains **Select again** without a warning that compares its page label to the recipe name

#### Scenario: A field that is also the marker
- **WHEN** one locator is both a step's marker and its token name field, the provider renames the field, and the author points at it from the play's marker
- **THEN** the studio locates it as a field, the step fills it, and the step shows by it

#### Scenario: A button that the step counts
- **WHEN** a step's Done condition counts the **Next** link that is its next action, and the author points at the renamed link
- **THEN** the next action and the count both use the new locator, and the step stays open until the link is gone

### Requirement: The author says that this page should show a step
On a page of the guide's routes, the author SHALL be able to point at the marker of the step that the play expects and the page does not show, and at the marker of each step that the play passed over there. The play SHALL then expect that step. The panel SHALL offer no pointing for a marker off the routes, on a written guide that has a draft, or for the expected step's marker where it finds nothing while an earlier step on the page is unfinished.

#### Scenario: Re-pointing a marker
- **WHEN** the play expects a step whose heading the provider renamed, and the author says that this page should show it and points at an element of the step's page
- **THEN** the guide shows the step on the page, and the play lists its parts

#### Scenario: The next step on the same page
- **WHEN** the page still shows a finished step, the play expects the next step, and the provider renamed the heading that marks it on the same page
- **THEN** the next step's block offers **Select on page**, and selecting an element of that step makes the guide show it

#### Scenario: An edit that broke an earlier marker
- **WHEN** the author takes in a file that breaks the marker of a step that passed, and the page shows a later step
- **THEN** the play expects the edited step and offers **Select on page**

#### Scenario: Two broken markers on one page
- **WHEN** the play passed over two steps on a page, and the author repairs the marker of the first
- **THEN** the panel still names the second as passed over and offers **Select on page** for it

#### Scenario: A file taken in after a step was passed over
- **WHEN** the play passed over a step on a page, and the author takes in a file that changes only another step
- **THEN** the panel still names the step as passed over and offers **Select on page** for it

#### Scenario: A step passed over on a one-page form
- **WHEN** the provider renamed the heading that marks a form's first step, the guide shows the second step, and the author points at the marker of the first
- **THEN** the play expects the first step again, and the guide shows it on the page

#### Scenario: A page off the routes
- **WHEN** the play expects a step whose marker shows on a page that none of the guide's routes matches
- **THEN** the panel offers no pointing for the marker and says to check the guide's routes in the recipe file, then press **Take in**

### Requirement: A repair changes only locators
After a repair, the draft's file SHALL differ from before only in the locators that the repair replaced, and the recipe SHALL keep only the locators of the parts that its steps use. A repair SHALL reopen in the play only the step that it changed.

#### Scenario: Only the locator changes
- **WHEN** the author re-points a field of a draft's first step, whose next action has a condition, and the draft's second step has no by-hand sentence
- **THEN** the draft's file differs from before only in that field's locator, the first step keeps its condition, and the second still lacks its by-hand sentence

#### Scenario: The other steps
- **WHEN** a play has seen the first two steps pass, and the author repairs a part of the first step
- **THEN** only the first step loses **passed earlier**, and the second keeps it

### Requirement: Pick mode keeps the click from the page and proposes a matcher
During selection, clicks SHALL reach only the studio. The studio SHALL choose a locator that finds exactly the intended element on the live page and SHALL report it and the skipped candidates in **Technical details**. A click that cannot repair the part SHALL keep selection active and say what the author can do. When none of the page's controls can repair the part, selection SHALL stay off and the panel SHALL explain why.

#### Scenario: Picking a field
- **WHEN** the author points at the token name field, whose `name` is unique in its form
- **THEN** the studio locates it by that `name` within the form and reports the selector in **Technical details**

#### Scenario: Picking a button
- **WHEN** the author points at the page's **Generate token** button
- **THEN** the page does not submit, and the button receives no click
- **AND** the panel reports the selector for Generate token in **Technical details**

#### Scenario: Leaving pick mode
- **WHEN** the author presses **Esc** in either pane while selecting or marking a personal value
- **THEN** the interaction ends with nothing selected, the draft does not change, and the next click reaches the page

#### Scenario: No locator finds one element
- **WHEN** the author points at one of two identical unnamed buttons with no link target, form, or test id
- **THEN** the draft does not change, and the panel says that it cannot find a selector that identifies just that control

### Requirement: The page previews the control that selection will use
The page SHALL mark only usable controls and place the hover highlight on the visible control. Its own area, label, hint, and wrappers SHALL select the same control while they contain only that control and remain within its zone. No shared space between competing controls SHALL select either one. The studio SHALL distinguish an unusable control from space outside the zone and display only fixed words and recipe names that contain no personal value.

#### Scenario: A menu inside nearly identical wrappers
- **WHEN** the author selects an expiry menu from its label, its button, or blank space in a wrapper that belongs only to that menu
- **THEN** the same button is highlighted and the same locator is chosen, even if only one wrapper has a usable ID

#### Scenario: Several controls in one region
- **WHEN** the pointer is in blank space shared by two menus
- **THEN** neither menu is highlighted, and clicking keeps selection active

#### Scenario: A form that belongs to another step
- **WHEN** a marker selection considers a form whose action already marks another step
- **THEN** the form is not marked unless another safe selector can identify it, and an unusable click keeps selection active and explains why

#### Scenario: Too many controls to mark
- **WHEN** more than twelve controls can be used
- **THEN** the page omits its marks and highlights a usable control when the author moves over its zone

#### Scenario: Selection starts
- **WHEN** the author starts selection or **Mark a personal value**
- **THEN** “Esc to exit selection” appears at the top of the page area without taking pointer events and disappears after about two seconds, without fading when reduced motion is set

### Requirement: The panel puts results beside their actions
The work panel SHALL put the current step on **This page**, recipe checks and files on **Recipe**, and capture tools on **Captures**. An action's prompt, progress, refusal, and result SHALL appear beside that action. Whole-work notices SHALL stay above the tabs. Changing tabs SHALL cancel selection. A draft without a runnable step SHALL open on **Recipe** with the outstanding count in the tab label.

#### Scenario: Repairing a row
- **WHEN** the author starts and completes a selection from Expiration
- **THEN** its row shows the prompt and then the repair result, and the other rows keep their own state

#### Scenario: A fill stops at one field
- **WHEN** a fill stops because the selected menu lacks the configured option
- **THEN** that field's row names the missing option and offers **Select again** if the menu may be wrong
- **AND** a cleared stop leaves no failure in the row

#### Scenario: Taking a file in
- **WHEN** the author presses **Take in** and the file is refused
- **THEN** the refusal and its reasons appear under **Recipe file**

### Requirement: The pick prefers what the page submits
The studio SHALL prefer: for a single-value field, its `name` within its form; for a choice of a group, its `name` and value, or the group's container; for a widget, a stable id or test id of its container; for a button or a link, its target, its form's action, or a test id; for a marker, its form's action, a test id, or a field `name`. Text or a label SHALL come last.

#### Scenario: A radio of a group
- **WHEN** the author points at the All repositories radio as the box that a step checks, and the group's other radios share its `name`
- **THEN** the studio locates it by its `name` and its value, which find exactly one element

#### Scenario: A marker by its form
- **WHEN** the author points at a field of the token form as the place of the step's marker, and the form posts to `/settings/tokens`
- **THEN** the studio locates the marker as the form that posts to “/settings/tokens”

### Requirement: A locator holds no value of the session and names no one account
The studio SHALL NOT use a locator that holds a personal value of the session, an email address, or a token form, nor, for a marker, one that another step or interruption uses as its marker. Where a link target or a form's action holds an all-digit segment or a value that the session collected, the locator SHALL match the part before that segment, or the studio SHALL NOT use it.

#### Scenario: A form that posts to one token
- **WHEN** the author points at the marker of a step on an edit form whose action ends in the token's number
- **THEN** the studio locates the form by the part of its action before the number, and says so

#### Scenario: A locator that held the login
- **WHEN** the author repairs a part whose old locator held the author's login
- **THEN** neither the result nor any reason that the panel shows holds the login

#### Scenario: A link that holds the login
- **WHEN** the author points at a link whose target holds the author's login
- **THEN** the studio does not locate it by its target, chooses the next locator in the order that finds exactly one, and says why it skipped the target

### Requirement: A control that shows its value is located by the element around it
Where the control's own text is its displayed value, the studio SHALL choose the first usable ID or test ID starting at the control and moving outward while the element contains just that control. When a date is set through an option, its selector SHALL identify the option control with the date field the option reveals.

#### Scenario: A date field that an option shows
- **WHEN** a step chooses Custom and then types the date, and the author points at the date field
- **THEN** the studio locates the element that holds both the menu and the date field, and the step still finds it on a fresh page, where the date field is hidden

#### Scenario: A container around a menu
- **WHEN** the author points at an expiry menu button whose text is the chosen expiry, inside an element with the id `token-expiration` that also holds the date field
- **THEN** the studio locates the element by `#token-expiration`, which finds exactly one element, and the step's fill still chooses the expiry

### Requirement: A written guide is repaired in its draft
A repair of a written guide that has no draft SHALL start the guide's draft from its file and record that file as the draft's base, as **Take in** does, and SHALL leave `guides/` as it was. A written guide that has a draft SHALL refuse a repair and say to open the draft.

#### Scenario: A written guide that is changed
- **WHEN** the author repairs a step of a guide at version 7 that `guides/` holds and that has no draft
- **THEN** the work screen shows the guide's draft with the repair, the draft records that it started from version 7, and the file in `guides/` is as it was

#### Scenario: A written guide that has a draft
- **WHEN** the author opens a written guide that has a draft, and a part of the shown step does not match
- **THEN** the panel says to open the draft to repair it, and offers no pointing

### Requirement: The work area's copy follows a repair
A repair SHALL also write the repaired recipe to the work area's recipe file of the open guide when that file holds the draft as it was before the repair, after the same check as **Write out**. When another program changed that file, the repair SHALL leave it, and the panel SHALL say that the file differs from the draft. Without such a file, a repair SHALL write nothing into the clone.

#### Scenario: A repair after Write out
- **WHEN** the author writes a draft out, repairs a field by pointing, and then presses **Take in**
- **THEN** the work area's file holds the repair, and the draft keeps it

#### Scenario: A repair after another program's change
- **WHEN** another program changes the work area's file after **Write out**, and the author then repairs a field by pointing
- **THEN** the work area's file stays as the other program left it, and the panel says that it differs from the draft

#### Scenario: A repair without a written-out file
- **WHEN** the author repairs a field of a draft that was never written out
- **THEN** no file or directory of the clone is added, changed, or removed

## MODIFIED Requirements

### Requirement: The author opens a draft or a guide
At most one draft, `guides/` recipe, or site SHALL be open. The right side SHALL load a draft at its site root and a guide at its opening address with test values, or at its root if that address fails the check. The left column SHALL show the recipe's title and site and put states and ordered step labels on **Recipe**. Its only step edit SHALL be a repair by selecting on the page. A draft SHALL change only on **Take in** or a repair.

#### Scenario: Opening a new draft
- **WHEN** the author opens the draft `example-new-token` of the site `example.com`
- **THEN** the right side loads `https://example.com/`, and the left column shows `example-new-token`, the site `example.com`, and that the draft has no steps yet

#### Scenario: Opening a written guide
- **WHEN** the author opens a guide in `guides/` with a sign-in page state and three steps
- **THEN** the right side loads the guide's opening address, and the left column shows the guide's title and site, with the sign-in state and three ordered step labels on **Recipe**

#### Scenario: A second work window
- **WHEN** a draft is open
- **THEN** the left column offers no **Open** and no **Explore**
- **AND** an open of another draft that reaches the studio is refused and leaves the right side as it was

#### Scenario: A guide that fails the check
- **WHEN** the author opens a guide in `guides/` that is a recipe but does not pass the recipe check
- **THEN** the right side loads the guide, and the left column lists each failure beside the outline

#### Scenario: A guide that is not a recipe
- **WHEN** an open of a guide whose file in `guides/` is not a recipe reaches the studio
- **THEN** the studio says beside the guide that its file is not a recipe, and loads nothing

### Requirement: A new guide's name follows the rule and is not in use
The studio SHALL start a draft only under a name of lowercase letters and digits, in parts joined by single hyphens, that no guide in `guides/` and no other draft has, on any site. It SHALL refuse any other name, say why, and start no draft. The one exception is the draft of a written guide, which starts when the author takes that guide's file in or repairs the guide: it has the guide's name, and no other draft on any site may have that name.

#### Scenario: A name as proposed
- **WHEN** the author confirms the proposed name `example-` without finishing it
- **THEN** the studio says that the name breaks the rule and starts no draft

#### Scenario: A written guide's name
- **WHEN** the author gives a new guide the name of a file in `guides/`
- **THEN** the studio says that the name is in use and starts no draft

#### Scenario: A draft's name on another site
- **WHEN** a draft named `example-new-token` exists for `example.com`, and the author starts a guide of that name for `example.org`
- **THEN** the studio says that the name is in use and starts no draft

#### Scenario: A written guide's own draft
- **WHEN** the author takes in the file of the written guide `example-token`, which has no draft
- **THEN** the draft `example-token` starts for the guide's site

#### Scenario: A written guide whose name another site's draft has
- **WHEN** a draft named `example-token` exists for `example.org`, and the author takes in the file of the written guide `example-token` of `example.com`
- **THEN** the studio says that the name is in use and starts no draft

#### Scenario: A repair of a written guide whose name another site's draft has
- **WHEN** a draft named `example-token` exists for `example.org`, and the author repairs a part of the written guide `example-token` of `example.com`
- **THEN** the studio says that the name is in use, starts no draft, and changes nothing

### Requirement: The work area stays out of the repository
The studio SHALL keep drafts and captures only in its store for the user, outside the clone. In the clone, it SHALL write only the files that the author writes out and the copy that a repair keeps in step, in the work area `.studio/`, which Git ignores by the project's rule and by the work area's own `.gitignore`, and SHALL write nothing through a link. It SHALL run no Git command.

#### Scenario: Starting a draft in a clone
- **WHEN** the studio starts a draft in a clone
- **THEN** no file or directory of the clone is added, changed, or removed, and `git status --porcelain --ignored` shows what it showed before

#### Scenario: Capturing in a clone
- **WHEN** the author captures pages of a site in a clone
- **THEN** no file or directory of the clone is added, changed, or removed, and `git status --porcelain --ignored` shows what it showed before

#### Scenario: A clone without the project's rule
- **WHEN** the author writes a draft and the site's captures out in a clone whose `.gitignore` lacks the rule
- **THEN** `git status --porcelain` shows no file of the work area, and `git status --porcelain --ignored` shows `.studio/` as ignored

#### Scenario: A link in the work area
- **WHEN** `.studio/handoff` is a link to the clone's `guides/` directory, and the author presses **Write out**
- **THEN** the studio says that the work area holds something that it did not write, and no file of the clone changes

### Requirement: A failure says what is missing
For a part that must match once but does not, the row SHALL describe the problem and next action in the recipe's terms. It SHALL outline multiple matches of a shown step and offer **Select on page** when the repair is allowed. A count or list SHALL direct the author to the recipe file. The selector and checks SHALL be in **Technical details**, not repeated on the row.

#### Scenario: A renamed field
- **WHEN** the provider renames the token name field's `name` in its form
- **THEN** the row names the field, says that the guide cannot find it, and offers **Select on page**

#### Scenario: Two matches
- **WHEN** a part's locator finds two buttons
- **THEN** the panel says that two match, outlines both on the page, and offers **Select on page**

#### Scenario: A located field still needs its expected value
- **WHEN** a part is found exactly once and the guide has read only that its expected value is not set
- **THEN** the row says “ready” without the warning color used for missing or multiple matches
- **AND** it does not claim that a text field is blank or holds another value

#### Scenario: A list that finds several items
- **WHEN** a step reads a list of repositories whose locator finds three items, and its Done condition holds
- **THEN** the panel lists the reading as as wanted, outlines nothing, reports no failure, and offers no pointing

### Requirement: The panel reports the current page in the page's words
**This page** SHALL show one actionable step: the unfinished step the guide shows, otherwise the step the play expects. A part's row SHALL use its recipe name and say whether it is ready, repaired, correctly set, or needs action. The report SHALL rely on the guide's own readings. It SHALL show no diagnosis when a no-play page is off the routes.

#### Scenario: A step that passes
- **WHEN** the page shows the name step with the token name that the guide wants
- **THEN** the panel says that the step's fields are set correctly and lists Token name as set correctly

#### Scenario: A field that differs
- **WHEN** the page shows another expiry than the guide wants
- **THEN** the panel lists the expiry as ready and names the current choice only if the guide reads a recognized option

#### Scenario: A page with no step
- **WHEN** the window shows a page of the guide's routes on which no step's marker is found
- **THEN** during a play, the panel names the expected step and offers **Select on page** if this is the step's page

#### Scenario: A page off the guide's routes
- **WHEN** no play is active and the window shows a page of the guide's site that none of its routes matches
- **THEN** the panel offers **Play** without showing route failure or repair advice

#### Scenario: A page on another origin
- **WHEN** the window shows a page on another origin, such as an account sign-in redirect
- **THEN** the panel says that the guide reads nothing on this site, without showing a failure or repair advice

#### Scenario: An interruption
- **WHEN** the page shows the guide's sign-in interruption
- **THEN** the panel names the sign-in state and shows no marker diagnosis or failure

### Requirement: A play names the step it expects
The panel SHALL name the step the play expects and mark steps in the outline as **passed earlier**, **passed over**, or **expected**. If the guide shows the expected step, the panel SHALL list its parts. Between steps with no marker match or ambiguity, the panel SHALL tell the author to go on to the page that shows the expected step. On the guide's origin but off its routes, the panel SHALL give that instruction regardless of the marker's match count. No saved page SHALL determine which step is expected or missing.

#### Scenario: A page in between
- **WHEN** a play expects the token form's first step and the author passes through the site's settings page outside the recipe's routes
- **THEN** the panel names the expected step and tells the author to go on to the page that shows it, without visible failure or repair text

#### Scenario: A wizard's second page
- **WHEN** a play has seen a wizard's first step pass and the author clicks the page's Next
- **THEN** the panel expects the second step and lists its parts where the guide shows it

### Requirement: Marker diagnostics are under a disclosure
On a page that the guide checks for steps, the block SHALL name a missing expected step or say why its matches are ambiguous. It SHALL offer **Select on page** when allowed. **Technical details** SHALL hold the marker selector and match evidence. Off the routes, **Already on the step’s page?** SHALL start closed and explain how to check the routes when opened. It SHALL offer no selection there.

#### Scenario: A renamed heading
- **WHEN** the provider renames the heading that marks the step that the play expects, and the window shows that step's page
- **THEN** the panel says it cannot find the named expected step and shows **Select on page** with advice if this is the right page

#### Scenario: A marker with multiple matches
- **WHEN** the expected step's marker finds two headings on a page on the routes
- **THEN** the block says that two places match the step and offers **Select on page**

#### Scenario: A marker in an ambiguous container
- **WHEN** the marker's container finds two elements on a page on the routes, even if the marker itself finds none or one
- **THEN** the block says that the studio cannot tell which part of the page to look in and offers **Select on page**

#### Scenario: A marker on a page off the routes
- **WHEN** the play expects a step and the author visits a page of the guide's origin that none of its routes matches, even if the marker or its container finds several elements
- **THEN** the disclosure starts closed and the panel says to go on to the page that shows the expected step
- **AND** opening the disclosure shows the route diagnosis and match count but no pointing

### Requirement: The panel describes a locator by what it names
The panel SHALL describe a locator in words: a field by its `name` within its form, a choice by its group's `name` and value, an element by its id or test id, a link by its target, a form by its action, a form's submit button by that action, a label or text as such, and any other CSS selector as written by hand. Where a locator holds an account's or a token's number, such as an all-digit path segment, that a prefix does not stop before, the panel SHALL say that it names one account or token.

#### Scenario: A field by its name
- **WHEN** a fill's locator is the field named `token_name` within the form that posts to `/settings/tokens`
- **THEN** the panel describes it as the field named “token_name” in the form that posts to “/settings/tokens”

#### Scenario: A locator that names one token
- **WHEN** a step's marker is a form whose action is matched exactly and ends in a token's number
- **THEN** the panel says that the locator names one account or token by its number

#### Scenario: A submit button by its form
- **WHEN** a next action's locator is the submit button within the form that posts to `/settings/tokens`
- **THEN** the panel describes it as the submit button inside the form that posts to “/settings/tokens”

### Requirement: The panel shows and verifies what it does not edit
A draft MAY hold constructs that the panel has no control for: a hand-written locator, a locator scoped otherwise than by its form's action, a fill that prepares another, a next action under a condition or after a fill, what the page adds by itself, a Done condition other than the app's value, a preset, and a scrub rule's pattern. The panel SHALL describe each in words, verify it where the page can show it, and direct the author to edit the recipe file, then press **Take in**.

#### Scenario: A conditional action
- **WHEN** a draft's step offers Regenerate only when the expiry is within 7 days
- **THEN** the panel says so in words and shows whether the condition holds on the page

#### Scenario: A construct that the panel does not edit
- **WHEN** the author writes the draft out, adds a condition to a next action in the file with an editor, and takes the file in
- **THEN** the draft has the condition, and the panel describes it in words and directs the author to edit the recipe file, then press **Take in**

#### Scenario: A locator that pointing wrote
- **WHEN** the author repaired a field by pointing, and the studio located it by its `name` within its form
- **THEN** the panel lists the field as found and does not send the author to the recipe file

### Requirement: The scaffold submits nothing on the provider
The studio SHALL NOT relay a next action, press a submitting control, or submit a form. **Fill this step** MAY press menu buttons, choices, and other non-submitting controls to set fields. Only the developer's click on the page, outside marking and pointing, SHALL move the page on. Where the guide would relay a next action, the studio SHALL outline the element that the relay would click and say how many match. Finding, counting, outlining, and pointing SHALL NOT click or change any control.

#### Scenario: The studio's window
- **WHEN** the studio is started and nothing is open
- **THEN** it has loaded no provider's page and has sent nothing to one

#### Scenario: A next action in a work window
- **WHEN** the right side shows a step of a guide whose next action the configuration app's guide would offer to press
- **THEN** the strip offers no button for it and says to press it on the page
- **AND** the page receives no click from the studio

#### Scenario: The next action outlined
- **WHEN** the current step's fields are done and its next action is **Generate token**
- **THEN** the panel names the page's **Generate token** button, and the page outlines it, also when the button is inside an open modal dialog
- **AND** the button receives no click until the developer clicks it on the page, and that click reaches the button through the outline

#### Scenario: A fill uses a custom menu
- **WHEN** the developer presses **Fill this step** on a step that sets a value through a custom menu
- **THEN** the guide can open the menu and select its choice without pressing a submitting control or submitting the form

#### Scenario: A click in pick mode
- **WHEN** the author points at a link or at a button that submits a form
- **THEN** the page does not navigate, receives no click, and submits nothing
