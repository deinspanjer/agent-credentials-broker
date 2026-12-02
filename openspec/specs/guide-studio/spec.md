# guide-studio Specification

## Purpose

Defines how a developer authors and repairs a guide's recipe on the provider's live page, and saves a scrubbed fixture for each step.

## Requirements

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

### Requirement: A hand edit never drops unsaved work
A valid change of the recipe's file on disk SHALL NOT replace a working copy that holds work the file does not, and no save SHALL write over a change on disk, or a file that fails the check, until the developer chooses **Reload from disk**, which runs the valid file and drops that work, or **Keep mine**, after which the next write replaces the file with a higher version.

#### Scenario: A hand edit during unsaved work
- **WHEN** the developer has changed a step in the studio without saving it and edits the recipe's file in an editor
- **THEN** the studio keeps running the changed step, writes nothing, and asks whether to reload from disk or keep the working copy

#### Scenario: A save before the watcher looks
- **WHEN** the developer edits the recipe's file and presses **Write** before the studio has read the change
- **THEN** the studio writes nothing and asks whether to reload from disk or keep the working copy

#### Scenario: Keeping the working copy
- **WHEN** the developer presses **Keep mine** and then writes a step
- **THEN** the recipe file holds the working copy with a version above the edited file's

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

#### Scenario: A container around a menu
- **WHEN** the developer picks a container on GitHub's expiry menu button, whose id the page generates on each load
- **THEN** the studio proposes the element around the menu and its date field by its own id, `#token-expiration`, with a count of one

### Requirement: Pick mode asks what the element is
After a pick, the studio SHALL ask whether the element is the step's Recognize marker, a field to fill with its app value, a state to read with its kind, the step's next action, the token field, something that the page adds by itself, or a personal value with its kind. For the step, it SHALL ask for the By hand sentence, the Done condition, and the fields that the opening address presets. A fill SHALL take its value only from the app's fixed list of values or a fixed option label.

#### Scenario: A field to fill
- **WHEN** the developer picks the token name field and answers that it is filled with the token name
- **THEN** the step's fill sets that field from the app's token name

#### Scenario: A preset field
- **WHEN** the developer marks the expiry field as preset by the `expires_in` parameter with the expiry in days
- **THEN** the step becomes a verify step for that field
- **AND** the opening address carries `expires_in={expiryDays}`

### Requirement: Pick mode answers for a provider's own controls
A fill answer SHALL be able to type a date, choosing first the option that shows the date field, and to follow another fill's reading, so that it runs before that fill. A next action SHALL be able to be offered only after a fill on the page. Something that the page adds by itself SHALL take the line that the strip shows for it.

#### Scenario: A date behind a menu choice
- **WHEN** the developer picks the container of GitHub's expiry and answers a field to fill by typing a date from `expiryDate`, shown by the option **Custom**
- **THEN** the step's fill types that date, after choosing **Custom** when the page shows no date field, and its reading is the date that the container shows

#### Scenario: Something that the page adds
- **WHEN** the developer picks GitHub's Metadata row and answers that the page adds it, with the line `Metadata: Read-only, added by GitHub`
- **THEN** the strip lists that line as added while the page shows the row

### Requirement: The studio builds the opening address
The studio SHALL build the recipe's opening address from its preset fields: the page on which the developer marked a preset, with one query parameter per preset, which carries an app value or fixed text that the developer chose. It SHALL show the opening address with the current values the app fills in, and **Open with presets** SHALL load it in the guide window without closing the window.

#### Scenario: Opening with presets
- **WHEN** the developer, who started the recipe on the site's settings page, marks the token name field on the form as preset by `name` and presses **Open with presets**
- **THEN** the window loads the form's address with `name` set to the token name that the app fills in
- **AND** the form shows that name

### Requirement: The developer marks personal values on the page
A pick SHALL be able to mark the element's text, or a part of its text or an attribute that the developer clicks, as a personal value with its kind, which then serves as a typed value does, also with no step or page state. The values that the recipe's scrub rules find on a page SHALL join the session's personal values when the page loads in the studio, shown as collected. No personal value SHALL be written to a file, and none SHALL need to be typed before the developer starts.

#### Scenario: Marking the login
- **WHEN** the developer picks their login on the page, answers that it is a personal value of kind login, and saves a step
- **THEN** the step's fixture holds `login-placeholder` where the page showed the login
- **AND** no file that the studio writes holds the login

#### Scenario: A collected login
- **WHEN** a page that the recipe's scrub rule names the login on loads in the studio
- **THEN** the personal values list the login as collected

#### Scenario: Part of a sentence
- **WHEN** the developer picks the line "Signed in as LOGIN · LOGIN/dotfiles" and takes LOGIN from its parts
- **THEN** LOGIN joins the personal values, and every place on the page that shows it is scrubbed, while "/dotfiles" stays

#### Scenario: A value in an attribute only
- **WHEN** the developer picks an avatar whose login is only in its alt text
- **THEN** the studio offers the alt text and its parts to take the login from

#### Scenario: A pick for the recipe
- **WHEN** the developer, on a recipe without steps, presses **Pick on the page** and picks their name
- **THEN** the studio offers only a personal value and a scrub rule, and the name joins the personal values

### Requirement: A recipe on a site that the studio knows starts with its scrub rules
The studio SHALL keep its own scrub rules for the sites whose pages it knows, GitHub first, which name the signed-in login, name, and user ID, organizations, and the IDs, names, and descriptions of tokens and repositories, by elements and patterns and never by value. A new recipe on such a site SHALL start with them, and the studio SHALL offer to add those that a recipe lacks.

#### Scenario: A new GitHub recipe
- **WHEN** the developer creates a recipe that starts at `https://github.com/settings/credentials`, signs in, and opens the list of fine-grained tokens, having typed no personal value
- **THEN** the personal values list the login, the user ID, and each token's ID and name as collected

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

### Requirement: The studio saves scrubbed snapshots of any page
The studio SHALL save the page that its window shows, on any path of the recipe's origin and with or without a step, as a snapshot, scrubbed in the page as a fixture is and checked again in Go. It SHALL show what the scrub replaced, write the snapshot only on **Write the snapshot**, and refuse one that still holds a token form, an email address, or a personal value of the session.

#### Scenario: A snapshot of a page outside the routes
- **WHEN** the developer, on a recipe without steps, opens a page that no route covers and presses **Snapshot this page** and **Write the snapshot**
- **THEN** `.studio-snapshots/RECIPE/` holds the scrubbed page and its scrubbed address
- **AND** no file under `guides/` or `testdata/` is written

#### Scenario: A snapshot that still holds a token
- **WHEN** a snapshot's page still holds a token form after the scrub
- **THEN** the studio names a token value at its line and writes nothing

### Requirement: No write replaces a file unseen
The studio SHALL NOT replace or remove a fixture or a snapshot that the developer was not shown. A proposed snapshot name SHALL never replace a snapshot; a typed one SHALL replace one only on **Replace the snapshot**. Before a save writes, the studio SHALL list each fixture that the write replaces or removes and write only on the developer's confirmation of that list as it still stands on disk.

#### Scenario: Two snapshots of one page
- **WHEN** the developer snapshots the new-token form without presets and then with its expiry menu open, leaving the name empty both times
- **THEN** both snapshots are written, the second with the next number, and an eleventh with `-11`, each above every snapshot of that name, and the manifest lists them by number

#### Scenario: A step saved again
- **WHEN** the developer saves a step whose fixture is written
- **THEN** the panel names the fixture that **Write and replace** replaces, and **Write** alone writes nothing

#### Scenario: A file that appears before the write
- **WHEN** a fixture or snapshot of the same name appears on disk after the save and before the write
- **THEN** the studio writes nothing and names it

### Requirement: Snapshots stay out of the repository
The studio SHALL write a snapshot only under `.studio-snapshots/RECIPE/`, which Git ignores by the project's rule and by the directory's own, never under `guides/` or `testdata/`, and SHALL run no Git command.

#### Scenario: A clone without the project's rule
- **WHEN** the studio writes a snapshot in a clone whose `.gitignore` lacks the rule
- **THEN** `git status` shows no file of `.studio-snapshots/`

### Requirement: A page state can be saved before the first step
On a recipe that has no written step, saving a page state on its page SHALL hold the state's checked, scrubbed fixture in the studio's memory, and the first saved step SHALL write it with the recipe. A held state that changed since its save SHALL wait for its own save; closing the recipe SHALL drop what is held.

#### Scenario: A sign-in page before the first step
- **WHEN** the provider shows its sign-in page on a new recipe, and the developer adds a page state there, saves it, and later saves the first step
- **THEN** nothing is written until the first step's **Write**
- **AND** that write writes the recipe with the page state and both fixtures

### Requirement: The studio edits scrub rules and a next action's condition
The studio SHALL add a recipe's `scrub.collect` rule from a pick, with its kind, an attribute or the element's text, and a pattern whose one group takes the value out of part of it, and SHALL let the developer add, change, and remove rules with a matcher. It SHALL let the developer set and remove the conditions under which a step's next action is offered.

#### Scenario: A rule from a pick
- **WHEN** the developer picks the signed-in login on the page and answers that it is a scrub rule of kind login
- **THEN** the recipe gains the rule, and the personal values list the login as collected

#### Scenario: Part of an attribute
- **WHEN** a rule names each link to a token with its `href` and the pattern `/settings/personal-access-tokens/(\d+)`
- **THEN** the personal values list each token's ID, and no fixture or snapshot holds one

#### Scenario: A next action's condition
- **WHEN** the developer sets the Regenerate action to be offered when the expiry is before 7 days
- **THEN** the studio outlines Regenerate on a page whose token expires in 3 days, and not after the condition becomes 1 day

### Requirement: The values the app fills in apply to the open page
The values that the app fills in SHALL include the repositories, as `OWNER/REPO`, and a change of the values SHALL apply to the page that the window shows without a navigation. The studio SHALL name each preset whose value, with the current values, none of its field's options has.

#### Scenario: A Done condition on repositories
- **WHEN** the review recipe shows its repository step and the developer sets the repositories to ones that the page lists
- **THEN** the step's Done condition holds and the strip moves to the next step without reloading the page

#### Scenario: An expiry that no option has
- **WHEN** the expiry field's options are 7, 30, 90, and 366 days and the developer sets the expiry to 1 day
- **THEN** the studio says that `expires_in=1` is none of the field's options and that the guide cannot choose or confirm it
