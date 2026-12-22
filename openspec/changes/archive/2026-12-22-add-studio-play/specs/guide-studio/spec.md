## ADDED Requirements

### Requirement: The panel reports the current page in the page's words
While a draft or a guide whose steps run is open, **What the guide sees on this page** SHALL identify the current page by its scrubbed path and say which step is open in the guide above the page, or why none is open. For each part of the shown step, the panel SHALL name the part by its job and by what the page shows, such as a field's label or a button's text. It SHALL report the match and reading together without repeating a missing match as a reading. Each judgment SHALL be the guide's own.

#### Scenario: A step that passes
- **WHEN** the page shows the name step with the token name that the guide wants
- **THEN** the panel says that the step is done on this page, and lists the field labelled Token name as found and as wanted

#### Scenario: A field that differs
- **WHEN** the page shows another expiry than the guide wants
- **THEN** the panel lists the expiry as found, says what it shows and what the guide wants, and says that it differs

#### Scenario: A page with no step
- **WHEN** the window shows a page of the guide's routes on which no step's marker is found
- **THEN** the panel says that the guide shows no step on this page

#### Scenario: A page off the guide's routes
- **WHEN** the window shows a page of the guide's site that none of its routes matches
- **THEN** the panel says that this page is not on the guide's routes

#### Scenario: An interruption
- **WHEN** the page shows the guide's sign-in interruption
- **THEN** the panel names that interruption and reports no failure

### Requirement: The panel's report holds no value of the page's fields
No text field's value and no token SHALL reach the panel. A name that the panel takes from the page SHALL be scrubbed in the page and checked with the session's personal values before it reaches the panel, and a name with a finding SHALL be hidden. The page path SHALL omit the query and fragment and SHALL be hidden if it contains sensitive text or a known personal value. Nothing of the report SHALL be written to a file.

#### Scenario: A text field's value
- **WHEN** the token name field holds a name other than the one that the guide wants
- **THEN** the panel says that the field is blank or holds a different value, and does not show the field's text

#### Scenario: The token field
- **WHEN** the page shows the step that holds the new token
- **THEN** the panel lists the token field with its count and says that the studio reads no token, and nothing of the field's text or name reaches the panel

#### Scenario: A name that holds a personal value
- **WHEN** a button's text holds the login that the author marked
- **THEN** the panel shows that button's name hidden

### Requirement: The author plays a guide on the live site
The author SHALL be able to start, restart, or end a play for a draft or guide with runnable steps. The play SHALL keep the steps that passed and the expected step for the open site. It SHALL advance as the guide shows steps on the pages the author reaches. It SHALL last until the author ends it, starts it again, or leaves the site. The author SHALL make each click that moves the page on.

#### Scenario: Starting a play
- **WHEN** the author opens a draft with three steps and presses **Play**
- **THEN** the panel says that the play expects the first step

#### Scenario: A page that moves on
- **WHEN** a play expects a step, the page shows it, and the author clicks the page's button that leads to the next step's page
- **THEN** the play counts the first step as passed and expects the next

#### Scenario: Leaving the site
- **WHEN** the author goes back to Home during a play and opens the draft again
- **THEN** no play runs until the author presses **Play**

### Requirement: Taking in a change reopens a passed step for re-checking
The play SHALL keep progress for unchanged steps when the recipe changes. On **Take in**, it SHALL re-check a passed step whose marker, fills, readings, Done conditions, or next action changed.

#### Scenario: Taking a file in during a play
- **WHEN** a play expects the second step and the author takes in a file that changes only the first step's label or by-hand sentence
- **THEN** the play still expects the second step, and the outline still marks the first as **passed earlier**

#### Scenario: Taking in a changed locator after the step passed
- **WHEN** the first step passed and the author takes in a file that changes its fill and reading locators
- **THEN** the first step loses **passed earlier** and the play expects it again
- **AND** a read of the later step's page does not pass it over before it is seen again

### Requirement: A play names the step it expects
The panel SHALL name the step the play expects and mark steps in the outline as **passed earlier**, **passed over**, or **expected**. If the guide shows the expected step, the panel SHALL list its parts. Between steps with no marker match or ambiguity, the panel SHALL tell the author to go on to the page that shows the expected step. No saved page SHALL determine which step is expected or missing.

#### Scenario: A page in between
- **WHEN** a play expects the token form's first step and the author passes through the site's settings page
- **THEN** the panel names the expected step and tells the author to go on to the page that shows it, without visible failure or repair text

#### Scenario: A wizard's second page
- **WHEN** a play has seen a wizard's first step pass and the author clicks the page's Next
- **THEN** the panel expects the second step and lists its parts where the guide shows it

### Requirement: Marker diagnostics are under a disclosure
**If this page should show it** SHALL describe the expected step's marker and its match count and tell the author where to fix it. When the marker or a container matches multiple elements, or the page is off the routes, the disclosure SHALL start open and the panel SHALL omit the instruction to go on. Otherwise the disclosure SHALL start closed.

#### Scenario: A renamed heading
- **WHEN** the provider renames the heading that marks the step that the play expects, and the window shows that step's page
- **THEN** the panel names the expected step, and opening **If this page should show it** shows the old heading text and the zero match count
- **AND** the disclosure tells the author to change the locator in the recipe file, then press **Take in**

#### Scenario: A marker with multiple matches
- **WHEN** the expected step's marker finds two headings on a page on the routes
- **THEN** the disclosure starts open and reports that the marker found two

#### Scenario: A marker in an ambiguous container
- **WHEN** the marker's container finds two elements, even if the marker itself finds none or one
- **THEN** the disclosure starts open, reports the marker and container counts, and says to narrow the container

#### Scenario: A marker on a page off the routes
- **WHEN** the play expects a step whose marker finds one element on a page that none of the guide's routes matches
- **THEN** the disclosure starts open and says that this page shows the step's marker but is not on the guide's routes

### Requirement: A play names each step that the guide passed over
Where the guide shows a step later than the one that the play expects, the panel SHALL name each step that the guide passed over to reach it because the play never found its marker, without reporting a failure, and the play SHALL then expect the shown step.

#### Scenario: A later step of a form
- **WHEN** a form shows four steps' markers at once, the play has seen the first two pass, and the provider renamed the marker of the third
- **THEN** the guide shows the fourth step, and the panel says that the guide passed over the third because its marker was not found

### Requirement: A failure says what is missing
For a part of a shown step that must match exactly once but finds none or more than one, the panel SHALL say what the guide looked for and how many elements it found. It SHALL outline the matches and tell the author to change the locator in the recipe file, then press **Take in**.

#### Scenario: A renamed field
- **WHEN** the provider renames the token name field's `name` in its form
- **THEN** the panel says that it found no field of that name in the form and tells the author how to repair the locator

#### Scenario: Two matches
- **WHEN** a part's locator finds two buttons
- **THEN** the panel says that two were found and outlines both on the page

#### Scenario: A list that finds several items
- **WHEN** a step reads a list of repositories whose locator finds three items, and its Done condition holds
- **THEN** the panel lists the reading as as wanted, outlines nothing, and reports no failure

### Requirement: The panel describes a locator by what it names
The panel SHALL describe a locator in words: a field by its `name` within its form, a choice by its group's `name` and its value, an element by its id or test id, a link by its target, a form by its action, a label or text as such, and any other CSS selector as written by hand. Where a locator holds an account's or a token's number, such as an all-digit segment of a link target or a form action that a prefix does not stop before, the panel SHALL say that the locator names one account or token.

#### Scenario: A field by its name
- **WHEN** a fill's locator is the field named `token_name` within the form that posts to `/settings/tokens`
- **THEN** the panel describes it as the field named “token_name” in the form that posts to “/settings/tokens”

#### Scenario: A locator that names one token
- **WHEN** a step's marker is a form whose action is matched exactly and ends in a token's number
- **THEN** the panel says that the locator names one account or token by its number

### Requirement: A discarded reply names the rule it broke
When the guide discards the page's reply, the panel SHALL say which rule the reply broke, in a fixed text that names at most the step's number and the reading's name.

#### Scenario: A failed page script
- **WHEN** the page script fails on the page, and the guide discards its reply
- **THEN** the panel says that the guide discarded the page's reply because the page script failed on this page

### Requirement: The panel shows and verifies what it does not edit
A draft MAY hold constructs that the panel has no control for: a scoped or hand-written locator, a fill that prepares another, a next action under a condition or after a fill, what the page adds by itself, a Done condition other than the app's value, a preset, and a scrub rule's pattern. The panel SHALL describe each in words, SHALL verify it on the page as any other part where the page can show it, and SHALL direct the author to edit the recipe file, then press **Take in**.

#### Scenario: A conditional action
- **WHEN** a draft's step offers Regenerate only when the expiry is within 7 days
- **THEN** the panel says so in words and shows whether the condition holds on the page

#### Scenario: A construct that the panel does not edit
- **WHEN** the author writes the draft out, adds a condition to a next action in the file with an editor, and takes the file in
- **THEN** the draft has the condition, and the panel describes it in words and directs the author to edit the recipe file, then press **Take in**

## MODIFIED Requirements

### Requirement: The scaffold submits nothing on the provider
The studio SHALL NOT relay a next action, press a submitting control, or submit a form. **Fill this step** MAY press menu buttons, choices, and other non-submitting controls needed to fill the step, as the configuration app's guide does. Only a click that the developer makes on the page, outside marking, SHALL move the page on. Where the guide would relay a next action, the studio SHALL show the element that the relay would click, outline it on the page, and say how many elements match it. Finding, counting, and outlining parts SHALL NOT click or change any control of the page.

#### Scenario: The studio's window
- **WHEN** the studio is started and nothing is open
- **THEN** it has loaded no provider's page and has sent nothing to one

#### Scenario: A next action in a work window
- **WHEN** the right side shows a step of a guide whose next action the configuration app's guide would offer to press
- **THEN** the strip offers no button for it and says to press it on the page
- **AND** the page receives no click from the studio

#### Scenario: The next action outlined
- **WHEN** the current step's fields are done and its next action is **Generate token**
- **THEN** the panel names the page's **Generate token** button with a match count of one, and the page outlines it, also when the button is inside an open modal dialog
- **AND** the button receives no click until the developer clicks it on the page, and that click reaches the button through the outline

#### Scenario: A fill uses a custom menu
- **WHEN** the developer presses **Fill this step** on a step that sets a value through a custom menu
- **THEN** the guide can open the menu and select its choice without pressing a submitting control or submitting the form
