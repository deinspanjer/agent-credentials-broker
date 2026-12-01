## Purpose

Defines how a developer authors and repairs a guide's recipe on the provider's live page, and saves a scrubbed fixture for each step.

## ADDED Requirements

### Requirement: The studio is a developer program outside the signed app
The project SHALL provide the guide studio as a program that a developer builds and runs from a clone. The build that signs and installs the configuration app SHALL NOT build or install the studio, and the configuration app SHALL NOT contain the studio's code or its pick script.

#### Scenario: A signed build
- **WHEN** the configuration app is built and signed
- **THEN** the build output holds no guide studio
- **AND** the configuration app contains none of the studio's packages

### Requirement: The studio runs the same guide as the configuration app
The studio SHALL show a recipe in the same guide window as the configuration app, with the same non-persistent data store, page script, step engine, and host checks. Opening a recipe SHALL show the current step that the user's guide would show on the same page, and **Fill this step** SHALL set the same fields.

#### Scenario: Opening a recipe on its first page
- **WHEN** the developer opens the new-token recipe and signs in on the page
- **THEN** the strip shows the step that the configuration app's guide shows for that page

#### Scenario: A new session
- **WHEN** the developer closes the studio after signing in and opens it again
- **THEN** the page asks for a sign-in

### Requirement: The studio runs recipes from the clone's files and reloads them live
The studio SHALL read and run recipes from the recipe files of the clone it runs in, at run time, and SHALL run a new recipe from its working copy before the recipe is first written. A change that the developer makes in the studio SHALL apply to the running guide at once. A change to the open recipe's file on disk SHALL apply without a restart when the changed file passes the recipe check; when it fails, the studio SHALL keep running the last valid version and show each failure.

#### Scenario: A hand edit of the open recipe
- **WHEN** the developer changes a step's label in the open recipe's file with an editor and saves the file
- **THEN** the studio's strip shows the new label without a restart and without reloading the page

#### Scenario: A broken edit
- **WHEN** the developer saves the open recipe's file with a step that has no By hand sentence
- **THEN** the studio names the missing sentence and keeps running the previous version

#### Scenario: A recipe built from scratch
- **WHEN** the developer creates a new recipe and adds a Recognize marker to its first step before saving
- **THEN** the studio shows the step as recognized on the page

### Requirement: The studio submits nothing on the provider
The studio SHALL NOT press any page button, submit a form, or relay a next action. Only a click that the developer makes on the page outside pick mode SHALL move the page on. Where the guide would relay a next action, the studio SHALL show the one element that the relay would click and how many elements match it.

#### Scenario: A next action
- **WHEN** the current step's fields are done and its next action is **Generate token**
- **THEN** the studio outlines the page's **Generate token** button with a match count of one
- **AND** the button receives no click until the developer clicks it on the page

### Requirement: The home screen lists recipes and starts new ones
The studio SHALL open on a home screen that lists each recipe in the repository with its name, service, version, and step count. **New recipe** SHALL ask for a starting HTTPS address, any page of the provider's site, and a name, and SHALL then open that address in the guide window for the developer to sign in.

#### Scenario: A new recipe
- **WHEN** the developer creates the recipe `example-token` with the address `https://example.com/settings/tokens/new`
- **THEN** the guide window opens that address

#### Scenario: A name in use
- **WHEN** the developer enters the name of an existing recipe
- **THEN** the studio says that the name is in use and opens nothing

#### Scenario: An address that is not HTTPS
- **WHEN** the developer enters `http://example.com/tokens`
- **THEN** the studio says that the address must be HTTPS and opens nothing

### Requirement: New recipe proposes a name from the starting address
**New recipe** SHALL say that the name is the recipe's file name under `guides/` and the name by which the configuration app finds the guide. It SHALL prefill the name from the starting address's site for the developer to finish, and SHALL keep a name that the developer changed.

#### Scenario: A name from the starting address
- **WHEN** the developer enters the starting address `https://github.com/settings/tokens`
- **THEN** the name holds `github-`, with the caret after it, for the developer to finish

### Requirement: The developer edits steps while the recipe runs
While a recipe runs, the studio SHALL let the developer add, remove, and reorder steps and add, change, and remove each step's controls. It SHALL show, for each matcher of the recipe, how many elements it finds on the current page.

#### Scenario: A page that changed
- **WHEN** the provider renames a field's label so that the step's matcher finds nothing
- **THEN** the studio shows a count of zero for that matcher

#### Scenario: Reordering steps
- **WHEN** the developer moves a step up and saves
- **THEN** the recipe file lists the step before the one it passed

### Requirement: Pick mode keeps the click from the page and proposes a matcher
In pick mode, a click on the page SHALL select an element for the studio and SHALL NOT reach the page or follow a link. The studio SHALL propose a matcher for the element, preferring its label, its accessible name, or its `name` attribute over a CSS path, and SHALL show how many elements on the page the matcher finds, by the guide's exactly-one-match rule.

#### Scenario: Picking a button
- **WHEN** the developer picks the page's **Generate token** button in pick mode
- **THEN** the page does not submit
- **AND** the studio proposes a matcher by the button's role and name with a count of one

#### Scenario: A label that two controls share
- **WHEN** the developer picks a control whose label text names two controls on the page
- **THEN** the studio shows a count of two for the label matcher and proposes another matcher that finds one

#### Scenario: Leaving pick mode
- **WHEN** the developer presses **Esc** in pick mode
- **THEN** pick mode ends with nothing selected and the next click reaches the page

### Requirement: Pick mode asks what the element is
After a pick, the studio SHALL ask whether the element is the step's Recognize marker, a field to fill with the app value that fills it, a state to read with its kind, the step's next action, the token field, or a personal value of the developer with its kind. For the step, it SHALL ask for the By hand sentence, the Done condition, and which fields the opening address presets. A fill SHALL take its value only from the app's fixed list of values or a fixed option label.

#### Scenario: A field to fill
- **WHEN** the developer picks the token name field and answers that it is filled with the token name
- **THEN** the step's fill sets that field from the app's token name

#### Scenario: A preset field
- **WHEN** the developer marks the expiry field as preset by the `expires_in` parameter with the expiry in days
- **THEN** the step becomes a verify step for that field
- **AND** the opening address carries `expires_in={expiryDays}`

### Requirement: The studio builds the opening address
The studio SHALL build the recipe's opening address from its preset fields: the page on which the developer marked a preset, with one query parameter per preset, which carries an app value or fixed text that the developer chose. It SHALL show the opening address with the current values the app fills in, and **Open with presets** SHALL load it in the guide window without closing the window.

#### Scenario: Opening with presets
- **WHEN** the developer, who started the recipe on the site's settings page, marks the token name field on the form as preset by `name` and presses **Open with presets**
- **THEN** the window loads the form's address with `name` set to the token name that the app fills in
- **AND** the form shows that name

### Requirement: The developer marks personal values on the page
A pick SHALL be able to mark the element's text as a personal value of the developer, with its kind, which then serves the session as a typed value does. The values that the recipe's scrub rules find on a page SHALL join the session's personal values when the page loads in the studio, shown as collected. No personal value SHALL be written to a file.

#### Scenario: Marking the login
- **WHEN** the developer picks their login on the page, answers that it is a personal value of kind login, and saves a step
- **THEN** the step's fixture holds `login-placeholder` where the page showed the login
- **AND** no file that the studio writes holds the login

#### Scenario: A collected login
- **WHEN** a page that the recipe's scrub rule names the login on loads in the studio
- **THEN** the personal values list the login as collected

### Requirement: The studio keeps what the developer typed
The studio SHALL keep the text, choices, and rows that the developer entered but has not applied, across every redraw of its screen: after another action, after a refused action, and after a change of the studio's state. It SHALL forget a draft once the action that applies it succeeds, and SHALL NOT store a draft outside the page's memory.

#### Scenario: A name that fails the rule
- **WHEN** the developer enters a starting address, leaves the name as prefilled, and presses **New recipe**
- **THEN** the studio says that the name breaks the rule
- **AND** the starting address and the name still hold what the developer entered

#### Scenario: Another section's action
- **WHEN** the developer types a starting address and a personal value, and presses **Use these values** for the values the app fills in
- **THEN** the starting address and the personal value are still there, unsaved

### Requirement: The strip names the studio's next action
In the studio, on a page of the recipe where no open step shows, the strip SHALL name what to do next in the studio's window. The configuration app's strip SHALL NOT change.

#### Scenario: A recipe without steps
- **WHEN** a new recipe without steps opens on a page of its route
- **THEN** the strip says to add the first step in the studio's window and pick the page's heading as its Recognize marker

#### Scenario: A recognized step
- **WHEN** the developer adds a step and picks the page's heading as its Recognize marker
- **THEN** the strip shows that step and says what to pick next

### Requirement: The studio's text fields take text as typed
No text field of the studio's interface SHALL capitalize, correct, or check the spelling of what the developer types.

#### Scenario: Typing a matcher
- **WHEN** the developer types `token name` into a field of the studio
- **THEN** the field holds `token name`

### Requirement: A step is saved only when it is complete and exact
The studio SHALL save a step only when each of its matchers finds exactly one element on the page and the whole recipe passes the same check as the build. It SHALL show each failure of the check at its place in the recipe and SHALL write nothing until the recipe passes.

#### Scenario: A step without a By hand sentence
- **WHEN** the developer saves a step that has no By hand sentence
- **THEN** the studio names the missing sentence and writes nothing

#### Scenario: Two matches
- **WHEN** a step's fill matcher finds two elements on the page
- **THEN** **Save step** is not available

### Requirement: Each saved step saves a scrubbed fixture
Saving a step SHALL also save the page as rendered as that step's fixture, with token values, email addresses, session values, and personal values replaced by placeholders. The scrub SHALL run inside the page, and no unscrubbed page SHALL be written to any file. Before writing, the studio SHALL show each kind of value replaced and how often. A manifest SHALL record, for each fixture, the service, the recipe version, the capture date, and the page's scrubbed address.

#### Scenario: Saving the name step
- **WHEN** the developer, signed in as `example-user`, saves the name and expiry step and presses **Write**
- **THEN** the step's fixture holds `login-placeholder` where the page showed `example-user`
- **AND** the manifest lists the fixture with the service, the recipe version, the date, and the address

#### Scenario: What was replaced
- **WHEN** the scrub replaced the login twice and one CSRF value
- **THEN** the studio shows the login with a count of two and a session value with a count of one, before anything is written

### Requirement: The studio refuses to write a fixture that still holds a secret or a personal value
After the scrub, the studio SHALL check the fixture for every token form, every email address, and every personal value of the session. If any remains, it SHALL name each kind and line, SHALL write nothing, and SHALL offer no way to write anyway. A recipe file SHALL pass the same check before it is written.

#### Scenario: A token on the page
- **WHEN** the page shows a new token and its value survives the scrub in an attribute
- **THEN** the studio names a token value at its line and writes neither the fixture nor the recipe

#### Scenario: A personal value in a sentence
- **WHEN** the developer types their login into a step's By hand sentence and saves
- **THEN** the studio names a personal value in the recipe and writes nothing
