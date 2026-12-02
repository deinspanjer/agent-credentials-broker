# guide-studio Specification

## Purpose

Defines how a developer authors and repairs a guide's recipe on the provider's live page, and saves a scrubbed fixture for each step.

## Requirements

### Requirement: The studio is a developer program outside the signed app
The project SHALL provide the guide studio as a program that a developer builds and runs from a clone. The build that signs and installs the configuration app SHALL NOT build or install the studio, and the configuration app SHALL NOT contain the studio's code, its pick script, or the studio's window, which hosts the guide's views beside the studio's own.

#### Scenario: A signed build
- **WHEN** the configuration app is built and signed
- **THEN** the build output holds no guide studio
- **AND** the configuration app contains none of the studio's packages

#### Scenario: The panel's code
- **WHEN** the configuration app's executable is searched for the names of the code of the studio's window, its left column, and the guide's views that it hosts, and a studio build is searched for the same names
- **THEN** the app's executable holds none of them, and the studio build holds each

### Requirement: The studio is built only with its own build tag
The studio's program SHALL be built only with a build tag that the configuration app's build does not set. Built without the tag, the program SHALL print how to run the studio and exit with status 2. The build of the configuration app SHALL choose its own build tags, whatever the environment that it runs in sets.

#### Scenario: Run without the tag
- **WHEN** a developer runs the executable built with `go build ./cmd/guide-studio` without the `studio` tag
- **THEN** it prints that the studio is run with `go run -tags studio ./cmd/guide-studio`, opens no window, and exits with status 2

#### Scenario: Building the whole repository
- **WHEN** a developer builds and tests every package of the repository without the tag, and again with it
- **THEN** both pass

#### Scenario: A build environment that sets the studio's tag
- **WHEN** the configuration app is built and signed in an environment whose Go settings name the studio's tag
- **THEN** the app's executable holds none of the studio's packages and nothing of its interface

### Requirement: The studio opens its window
Started with its tag, the studio SHALL open one window with a left column and a right side. The left column SHALL show the home screen, which names the studio and the clone that it runs in and says what the studio does with the clone. With nothing open, the right side SHALL say so and load no page. The studio SHALL refuse to start outside a clone of this project, and SHALL exit with status 2 for an option that it does not have.

#### Scenario: Starting the studio
- **WHEN** a developer runs `go run -tags studio ./cmd/guide-studio` in a clone
- **THEN** one window opens, and its left column names the studio and that clone's directory as the broker checkout from whose `guides/` the studio reads written guides
- **AND** its right side says that nothing is open and has loaded no page

#### Scenario: The self-check
- **WHEN** the program is started with its tag and `GUIDE_STUDIO_SELF_CHECK=1` in a clone
- **THEN** it opens its window, prints the clone's directory as the window shows it, and exits with status 0, without anyone closing the window

#### Scenario: A self-check whose window shows nothing
- **WHEN** the self-check's window has not shown the clone within 20 seconds
- **THEN** the program says so and exits with status 1

#### Scenario: Outside a clone
- **WHEN** the program is started in a directory whose `go.mod` names another module
- **THEN** it opens no window and says that it runs only in a clone of this project

#### Scenario: An option
- **WHEN** the program is started with an option
- **THEN** it prints that it takes none and exits with status 2

### Requirement: The scaffold submits nothing on the provider
The studio SHALL NOT relay a next action, press a submitting control, or submit a form. **Fill this step** MAY press menu buttons, choices, and other non-submitting controls needed to fill the step, as the configuration app's guide does. The developer takes the next action on the provider's page.

#### Scenario: The studio's window
- **WHEN** the studio is started and nothing is open
- **THEN** it has loaded no provider's page and has sent nothing to one

#### Scenario: A next action in a work window
- **WHEN** the right side shows a step of a guide whose next action the configuration app's guide would offer to press
- **THEN** the strip offers no button for it and says to press it on the page
- **AND** the page receives no click from the studio

#### Scenario: A fill uses a custom menu
- **WHEN** the developer presses **Fill this step** on a step that sets a value through a custom menu
- **THEN** the guide can open the menu and select its choice without pressing a submitting control or submitting the form

### Requirement: The home screen lists recipes and starts new ones
The studio SHALL show, when nothing is open, a home screen that lists each guide in the clone's `guides/` with its service, version, and step count, each draft in the studio's store with its site and step count, and each site that a guide or a draft is on. **Explore a site** SHALL ask for an HTTPS address, load it on the right side for the author to sign in, and propose a guide name from the address's site. The studio SHALL start a draft of that name for that site when the author confirms.

#### Scenario: Exploring a site
- **WHEN** the author explores `https://example.com/settings`
- **THEN** the right side loads that address, and the left column shows that `example.com` is being explored
- **AND** the left column proposes the name `example-` for the author to finish

#### Scenario: Starting a draft
- **WHEN** the author, while exploring `example.com`, finishes the proposed name as `example-new-token` and confirms, and then goes back to Home
- **THEN** the site stayed open until the author went back to Home, and the home screen lists the draft `example-new-token` with the site `example.com` and no steps, and lists the site `example.com`

#### Scenario: An address that is not HTTPS
- **WHEN** the author enters `http://example.com/tokens`
- **THEN** the studio says that the address must be HTTPS, loads nothing, proposes no name, and starts no draft

#### Scenario: A guide in the clone
- **WHEN** the clone's `guides/` holds a guide at version 7 with six steps
- **THEN** the home screen lists the guide with its service, version 7, and six steps

#### Scenario: A guide file that fails the check
- **WHEN** a file in `guides/` does not pass the recipe check
- **THEN** the home screen lists it by its name as a guide that does not pass the recipe check

### Requirement: A new guide's name follows the rule and is not in use
The studio SHALL start a draft only under a name of lowercase letters and digits, in parts joined by single hyphens, that no guide in `guides/` and no other draft has, on any site. It SHALL refuse any other name, say why, and start no draft.

#### Scenario: A name as proposed
- **WHEN** the author confirms the proposed name `example-` without finishing it
- **THEN** the studio says that the name breaks the rule and starts no draft

#### Scenario: A written guide's name
- **WHEN** the author gives a new guide the name of a file in `guides/`
- **THEN** the studio says that the name is in use and starts no draft

#### Scenario: A draft's name on another site
- **WHEN** a draft named `example-new-token` exists for `example.com`, and the author starts a guide of that name for `example.org`
- **THEN** the studio says that the name is in use and starts no draft

### Requirement: A draft is kept outside the recipe directory as it is made
A guide in progress SHALL be a draft in the studio's store for the user, outside the clone. Each change SHALL be saved to the draft as the author makes it, with no separate save, and the draft SHALL be there after the studio quits, the author goes back to Home, or the provider's session ends. A draft MAY be incomplete. The studio SHALL NOT write a draft into `guides/` or `testdata/guides/`.

#### Scenario: Starting again
- **WHEN** the author starts a draft, quits the studio, and starts it again
- **THEN** the home screen lists the draft, it opens with its name, its site, and no steps, and `guides/` holds no file of it

#### Scenario: The provider's session ends
- **WHEN** the author opens a draft, signs in on the page, goes to another page, and goes back to Home
- **THEN** the draft's file is byte for byte as it was, no file of the store or of the clone holds an address that the page showed, and the home screen lists the draft

### Requirement: The studio's store is readable by the user alone
The studio SHALL keep its store in `~/.local/state/agent-credentials-broker-studio`, or in the directory that `GUIDE_STUDIO_STATE` names, which SHALL be an absolute path. Each directory and each file that the studio makes in the store SHALL be readable by the user alone. The studio SHALL refuse to start, and SHALL refuse to write, when the store's directory belongs to another user or gives any permission to other users.

#### Scenario: A new store
- **WHEN** the author starts the first draft and the store does not exist yet
- **THEN** the store's directory, the draft's directories, and its file give no permission to group or others

#### Scenario: A store that others can read
- **WHEN** the studio starts and the store's directory exists with read permission for others
- **THEN** the studio says that the store can be read by other users, opens no window, and changes nothing in the store

#### Scenario: A relative store
- **WHEN** the studio starts with `GUIDE_STUDIO_STATE` set to a relative path
- **THEN** it says that the variable must be an absolute path and opens no window

### Requirement: The work area stays out of the repository
The studio SHALL keep drafts only in its store for the user, outside the clone. It SHALL write no file into the clone and SHALL run no Git command.

#### Scenario: Starting a draft in a clone
- **WHEN** the studio starts a draft in a clone
- **THEN** no file or directory of the clone is added, changed, or removed, and `git status --porcelain --ignored` shows what it showed before

### Requirement: The author opens a draft or a guide
The studio SHALL load a draft, or a guide in `guides/` that passes the recipe check, on the right side: a draft on the root of its site, and a guide on its opening address with the studio's test values. The left column SHALL show a draft's name, site, and step labels, or that it has none; or a guide's title, service, version, site, interruptions, and step labels in order; and offer no action that changes either. At most one draft, guide, or site SHALL be open.

#### Scenario: Opening a new draft
- **WHEN** the author opens the draft `example-new-token` of the site `example.com`
- **THEN** the right side loads `https://example.com/`, and the left column shows `example-new-token`, the site `example.com`, and that the draft has no steps yet

#### Scenario: Opening a written guide
- **WHEN** the author opens a guide in `guides/` with a sign-in page state and three steps
- **THEN** the right side loads the guide's opening address, and the left column shows the guide's title, service, version, and site, the sign-in as an interruption, and the three steps' labels in order, and offers no action that changes the guide

#### Scenario: A second work window
- **WHEN** a draft is open
- **THEN** the left column offers no **Open** and no **Explore**
- **AND** an open of another draft that reaches the studio is refused and leaves the right side as it was

#### Scenario: A guide that fails the check
- **WHEN** the author opens a guide in `guides/` that does not pass the recipe check
- **THEN** the studio says beside the guide that it does not pass the recipe check, and loads nothing

### Requirement: The studio keeps what the developer typed
The studio SHALL keep the text, choices, and rows that the author entered into a field of the studio's interface and that no action has taken yet, across every redraw of its screen: after another action, after a refused action, after a change of the studio's state, and after something is opened and closed. It SHALL forget such input once the action that takes it succeeds, and SHALL keep it in the interface's memory only, apart from the draft in the store.

#### Scenario: A name that fails the rule
- **WHEN** the author starts a guide from a site, leaves the name as proposed, and confirms
- **THEN** the studio says that the name breaks the rule
- **AND** the name field still holds what the author entered

#### Scenario: An address typed before opening a guide
- **WHEN** the author types an address under **Explore a site** without confirming it, opens a guide, and goes back to Home
- **THEN** the home screen's address field holds the typed address, and no draft was started from it

#### Scenario: A refused open
- **WHEN** the author types an address under **Explore a site** without confirming it, and the studio refuses an **Open**
- **THEN** the refusal shows beside that row, and the address field still holds the typed address

#### Scenario: A proposed name after closing the site
- **WHEN** the author explores a site, changes the proposed name without confirming it, and goes back to Home
- **THEN** the home screen's **Explore a site** shows the proposal, and the name field holds the changed name

### Requirement: The studio's text fields take text as typed
No text field of the studio's interface SHALL capitalize, correct, or check the spelling of what the developer types.

#### Scenario: Typing a matcher
- **WHEN** the developer types `token name` into a field of the studio
- **THEN** the field holds `token name`

### Requirement: The provider's page and the studio's panel share one window
The studio SHALL show its controls in a fixed-width left column and, while something is open, the provider's page with the guide's strip on the right, in one window. Each result, question, and refusal SHALL show in the left column, beside its action, while the page stays in view. Going back to Home SHALL clear the right side and show the home screen. The provider's page SHALL NOT be able to call any action of the studio.

#### Scenario: A refused action
- **WHEN** an action of the work panel is refused while the left column shows a guide's outline that is taller than the column
- **THEN** the refusal shows at the top of the column, beside the page, without scrolling

#### Scenario: A refused action of the home screen
- **WHEN** nothing is open and the studio refuses **Open** on a guide
- **THEN** the refusal shows on the home screen beside that guide, and the right side still says that nothing is open

#### Scenario: The provider's page
- **WHEN** a script of the provider's page looks for the studio's message handler
- **THEN** it finds none

#### Scenario: Another page
- **WHEN** the page on the right side goes to another address
- **THEN** the left column shows that address

#### Scenario: A resized window
- **WHEN** the author makes the window wider or narrower, with something open or nothing open
- **THEN** the left column keeps its width, and the right side takes the change

#### Scenario: A draft without steps
- **WHEN** the author opens a draft that has no steps, and the right side shows a page of the draft's site
- **THEN** the strip says that the guide has no steps yet and names no action of the studio

#### Scenario: Going back to Home
- **WHEN** a draft is open and the author presses **Back to Home** in the left column, or ⌘W
- **THEN** the right side shows no page and says that nothing is open, the left column shows the home screen, and the studio stays open

#### Scenario: Quitting
- **WHEN** the author presses the window's close button or ⌘Q, with a draft open or nothing open
- **THEN** the studio quits

#### Scenario: The page closes itself
- **WHEN** the open guide closes itself, as it does when its strip says that the token was copied by hand
- **THEN** the right side says that nothing is open, and the left column shows the home screen

### Requirement: The studio runs the same guide as the configuration app
The studio SHALL show a recipe with the configuration app's guide: the same page view, page script, step engine, and host checks, and a non-persistent data store of its own for each open. Opening a recipe SHALL show the current step that the user's guide would show on the same page, and **Fill this step** SHALL set the same fields.

#### Scenario: Opening a recipe on its first page
- **WHEN** the developer opens a guide on a page that shows one of the guide's steps
- **THEN** the strip shows the step that the configuration app's guide shows for that page

#### Scenario: A new session
- **WHEN** the developer signs in on the page, goes back to Home or quits the studio, and opens the guide again
- **THEN** the page asks for a sign-in
