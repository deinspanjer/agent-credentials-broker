# Spec Delta

## ADDED Requirements

### Requirement: The provider's page and the studio's panel share one window
The studio SHALL show the provider's page, the guide's strip as the guide's user sees it, and the studio's panel beside the page in one window. Each result, question, and refusal of an action of the work window SHALL show in the panel while the page stays in view. An action of the home screen, such as **Open**, **Explore**, or **Start draft**, SHALL show its refusal on the home screen, beside the action. The provider's page SHALL NOT be able to call any action of the studio.

#### Scenario: A refused action
- **WHEN** an action of the panel is refused while the panel shows a guide's outline that is taller than the panel
- **THEN** the refusal shows at the top of the panel, beside the page, without scrolling

#### Scenario: A refused action of the home screen
- **WHEN** a work window is open and the author presses **Open** on another draft
- **THEN** the refusal shows on the home screen beside that draft, and the panel of the open work window does not change

#### Scenario: The provider's page
- **WHEN** a script of the provider's page looks for the studio's message handler
- **THEN** it finds none

#### Scenario: Another page
- **WHEN** the page in a work window goes to another address
- **THEN** the panel shows that address

#### Scenario: A resized window
- **WHEN** the author makes a work window wider or narrower
- **THEN** the panel keeps its width, and the page takes the change

#### Scenario: A draft without steps
- **WHEN** the author opens a draft that has no steps, and its window shows a page of the draft's site
- **THEN** the strip says that the guide has no steps yet and names no action of the studio

### Requirement: The studio runs the same guide as the configuration app
The studio SHALL show a recipe in the same guide window as the configuration app, with the same non-persistent data store, page script, step engine, and host checks. Opening a recipe SHALL show the current step that the user's guide would show on the same page, and **Fill this step** SHALL set the same fields.

#### Scenario: Opening a recipe on its first page
- **WHEN** the developer opens a guide in a work window on a page that shows one of the guide's steps
- **THEN** the strip shows the step that the configuration app's guide shows for that page

#### Scenario: A new session
- **WHEN** the developer signs in on the page, closes the work window or the studio, and opens the guide again
- **THEN** the page asks for a sign-in

## MODIFIED Requirements

### Requirement: The home screen lists recipes and starts new ones
The studio SHALL open on a home screen that lists each guide in the clone's `guides/` with its service, version, and step count, and each draft in the studio's store with its site and step count. It SHALL list each site that a guide or a draft is on. **Explore a site** SHALL ask for an HTTPS address, open it in a work window for the author to sign in, and propose a guide name from the address's site for the author to finish. The studio SHALL start a draft of that name for that site when the author confirms.

#### Scenario: Exploring a site
- **WHEN** the author explores `https://example.com/settings`
- **THEN** a work window opens that address with the panel beside it
- **AND** the studio proposes the name `example-` for the author to finish

#### Scenario: Starting a draft
- **WHEN** the author finishes the proposed name as `example-new-token` and confirms
- **THEN** the home screen lists the draft `example-new-token` with the site `example.com` and no steps, and lists the site `example.com`

#### Scenario: An address that is not HTTPS
- **WHEN** the author enters `http://example.com/tokens`
- **THEN** the studio says that the address must be HTTPS, opens nothing, proposes no name, and starts no draft

#### Scenario: A guide in the clone
- **WHEN** the clone's `guides/` holds a guide at version 7 with six steps
- **THEN** the home screen lists the guide with its service, version 7, and six steps

#### Scenario: A guide file that fails the check
- **WHEN** a file in `guides/` does not pass the recipe check
- **THEN** the home screen lists it by its name as a guide that does not pass the recipe check

### Requirement: A draft is kept outside the recipe directory as it is made
A guide in progress SHALL be a draft in the studio's store for the user, outside the clone. Each change SHALL be saved to the draft as the author makes it, with no separate save, and the draft SHALL be there after the studio quits, its window closes, or the provider's session ends. A draft MAY be incomplete. The studio SHALL NOT write a draft into `guides/` or `testdata/guides/`.

#### Scenario: Starting again
- **WHEN** the author starts a draft, quits the studio, and starts it again
- **THEN** the home screen lists the draft, it opens with its name, its site, and no steps, and `guides/` holds no file of it

#### Scenario: The provider's session ends
- **WHEN** the author opens a draft, signs in on the page, goes to another page, and closes the work window
- **THEN** the draft's file is byte for byte as it was, no file of the store or of the clone holds an address that the page showed, and the home screen still lists the draft

### Requirement: The author opens a draft or a guide
The studio SHALL open a draft or a guide in `guides/` that passes the recipe check in a work window. A draft SHALL open on the root of its site, and a guide on its opening address with the studio's test values. The panel SHALL show, for a draft, its name, its site, and the labels of its steps, or that it has no steps yet; for a guide, its title, service, version, site, interruptions, and the labels of its steps in order. The panel SHALL offer no action that changes the draft or the guide. The studio SHALL keep at most one work window open, and SHALL refuse to open another while one is open.

#### Scenario: Opening a new draft
- **WHEN** the author opens the draft `example-new-token` of the site `example.com`
- **THEN** a work window opens `https://example.com/`, and its panel shows `example-new-token`, the site `example.com`, and that the draft has no steps yet

#### Scenario: Opening a written guide
- **WHEN** the author opens a guide in `guides/` with a sign-in page state and three steps
- **THEN** a work window opens the guide's opening address, and its panel shows the guide's title, service, version, and site, the sign-in as an interruption, and the three steps' labels in order, and offers no action that changes the guide

#### Scenario: A second work window
- **WHEN** a work window is open and the author opens another draft
- **THEN** the studio says that a work window is open, beside that draft, and opens no other window

#### Scenario: A guide that fails the check
- **WHEN** the author opens a guide in `guides/` that does not pass the recipe check
- **THEN** the studio says that the guide does not pass the recipe check and opens no window

### Requirement: The studio keeps what the developer typed
The studio SHALL keep the text, choices, and rows that the author entered into a field of the studio's interface and that no action has taken yet, across every redraw of its screen: after another action, after a refused action, and after a change of the studio's state. It SHALL forget such input once the action that takes it succeeds, and SHALL keep it in the interface's memory only. This input is apart from the guide's draft, which the studio saves to its store.

#### Scenario: A name that fails the rule
- **WHEN** the author starts a guide from a site, leaves the name as proposed, and confirms
- **THEN** the studio says that the name breaks the rule
- **AND** the name field still holds what the author entered

#### Scenario: An address typed before opening a guide
- **WHEN** the author types an address under **Explore a site** without confirming it, and presses **Open** on a guide, once when the guide's work window opens and once when the studio refuses because a work window is open
- **THEN** after each, the address field still holds the typed address, and no draft was started from it

### Requirement: The scaffold submits nothing on the provider
The studio SHALL NOT relay a next action, press a submitting control, or submit a form. **Fill this step** MAY press menu buttons, choices, and other non-submitting controls needed to fill the step, as the configuration app's guide does. The developer takes the next action on the provider's page.

#### Scenario: The studio's window
- **WHEN** the studio is started and its window is open
- **THEN** it has loaded no provider's page and has sent nothing to one

#### Scenario: A next action in a work window
- **WHEN** a work window shows a step of a guide whose next action the configuration app's guide would offer to press
- **THEN** the strip offers no button for it and says to press it on the page
- **AND** the page receives no click from the studio

#### Scenario: A fill uses a custom menu
- **WHEN** the developer presses **Fill this step** on a step that sets a value through a custom menu
- **THEN** the guide can open the menu and select its choice without pressing a submitting control or submitting the form

### Requirement: The studio is a developer program outside the signed app
The project SHALL provide the guide studio as a program that a developer builds and runs from a clone. The build that signs and installs the configuration app SHALL NOT build or install the studio, and the configuration app SHALL NOT contain the studio's code, its pick script, or the panel that the studio's work window adds to the guide window.

#### Scenario: A signed build
- **WHEN** the configuration app is built and signed
- **THEN** the build output holds no guide studio
- **AND** the configuration app contains none of the studio's packages

#### Scenario: The panel's code
- **WHEN** the configuration app's executable is searched for the names of the panel's code, and a studio build is searched for the same names
- **THEN** the app's executable holds none of them, and the studio build holds each
