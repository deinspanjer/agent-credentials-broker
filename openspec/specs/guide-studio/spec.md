# guide-studio Specification

## Purpose

Defines how a developer authors and repairs a guide's recipe on the provider's live page, and saves a scrubbed fixture for each step.

## Requirements

### Requirement: The studio is a developer program outside the signed app
The project SHALL provide the guide studio as a program that a developer builds and runs from a clone. The build that signs and installs the configuration app SHALL NOT build or install the studio. The configuration app SHALL NOT contain the studio's code, its pick script, or any part of the guide window or the guide's host that only the studio uses. The tests of the guide that the configuration app runs SHALL run on the build that ships in the app.

#### Scenario: A signed build
- **WHEN** the configuration app is built and signed
- **THEN** the build output holds no guide studio
- **AND** the configuration app contains none of the studio's packages

#### Scenario: The panel's code
- **WHEN** the configuration app's executable is searched for the names of the studio-only parts, and a studio build is searched for the same names
- **AND** those names cover the studio's window and left column, the guide's views that it hosts, the studio's page calls and start scripts, the reload of a running recipe, and the strip's texts for the mode that relays no click and reads no token
- **THEN** the app's executable holds none of them, and the studio build holds each

#### Scenario: A build environment that asks for studio parts
- **WHEN** the configuration app is built in an environment whose Go settings name the studio's tag
- **THEN** the app's executable still holds none of the studio-only parts' names

#### Scenario: The app's own tests
- **WHEN** the project's tests run without the studio's tag
- **THEN** the tests of the guide's engine, host, page script, and window run and pass with no studio part compiled in
- **AND** the same tests pass again when the tests run with the tag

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
The studio SHALL NOT relay a next action, press a submitting control, or submit a form. **Fill this step** MAY press non-submitting controls as the configuration app's guide does. Only the developer's click on the page, outside marking, SHALL move the page on. Where the guide would relay a next action, the studio SHALL show and outline its target and report the match count. Finding, counting, and outlining parts SHALL NOT click or change controls.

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

### Requirement: The home screen lists recipes and starts new ones
With nothing open, Home SHALL list `guides/` guides by service, version, and step count; stored drafts by site and step count; and sites with guides, drafts, or captures, with capture counts. Home SHALL count recipe failures and list non-recipes by name as such. **Explore a site** SHALL ask only for an HTTPS address and open it on the right for sign-in. The left column SHALL propose a name from the site and start a draft with the confirmed name on the open page.

#### Scenario: Exploring a site
- **WHEN** the author explores `https://example.com/settings`
- **THEN** the right side loads that address, and the left column shows that `example.com` is being explored
- **AND** the left column proposes the name `example-` for the author to finish

#### Scenario: Starting a draft
- **WHEN** the author, while exploring `example.com`, finishes the proposed name as `example-new-token` and confirms, and then goes back to Home
- **THEN** the site stayed open as the draft until the author went back to Home, and the home screen lists the draft `example-new-token` with the site `example.com` and no steps, and lists the site `example.com`

#### Scenario: An address that is not HTTPS
- **WHEN** the author enters `http://example.com/tokens`
- **THEN** the studio says that the address must be HTTPS, loads nothing, proposes no name, and starts no draft

#### Scenario: A guide in the clone
- **WHEN** the clone's `guides/` holds a guide at version 7 with six steps
- **THEN** the home screen lists the guide with its service, version 7, and six steps

#### Scenario: A guide file that fails the check
- **WHEN** a file in `guides/` is a recipe with two failures of the recipe check
- **THEN** the home screen lists the guide with its site and two failures, and offers to open it

#### Scenario: A file that is not a recipe
- **WHEN** a file in `guides/` holds half a recipe
- **THEN** the home screen lists it by its name as not a recipe, and offers no **Open** for it

#### Scenario: A site with captures
- **WHEN** the store holds two captures of `example.org`, which has no guide and no draft
- **THEN** the home screen lists `example.org` with two captures
- **AND** **Explore** on its row loads `https://example.org/` and shows the site's flow

### Requirement: A new guide's name follows the rule and is not in use
The studio SHALL start a draft only under a name of lowercase letters and digits, in parts joined by single hyphens, that no guide in `guides/` and no other draft has, on any site. It SHALL refuse any other name, say why, and start no draft. The one exception is the draft of a written guide, which starts when the author takes that guide's file in: it has the guide's name, and no other draft on any site may have that name.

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

#### Scenario: A first capture
- **WHEN** the author captures the first page of a site
- **THEN** the site's directory, the capture, and the site's flow give no permission to group or others

#### Scenario: A store that others can read
- **WHEN** the studio starts and the store's directory exists with read permission for others
- **THEN** the studio says that the store can be read by other users, opens no window, and changes nothing in the store

#### Scenario: A relative store
- **WHEN** the studio starts with `GUIDE_STUDIO_STATE` set to a relative path
- **THEN** it says that the variable must be an absolute path and opens no window

### Requirement: The work area stays out of the repository
The studio SHALL keep drafts and captures only in its store for the user, outside the clone. In the clone, it SHALL write only the files that the author writes out, in the work area `.studio/`, which Git ignores by the project's rule and by the work area's own `.gitignore`, and SHALL write nothing through a link. It SHALL run no Git command.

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

### Requirement: The author opens a draft or a guide
At most one draft, `guides/` recipe, or site SHALL be open. The right side SHALL load a draft at its site root and a guide at its opening address with test values, or at its root if that address fails the check. The left column SHALL show the draft's name, site, and step labels (or that it has none), or the guide's title, service, version, site, interruptions, and ordered step labels. The panel SHALL offer no step edits. A draft SHALL change only on **Take in**.

#### Scenario: Opening a new draft
- **WHEN** the author opens the draft `example-new-token` of the site `example.com`
- **THEN** the right side loads `https://example.com/`, and the left column shows `example-new-token`, the site `example.com`, and that the draft has no steps yet

#### Scenario: Opening a written guide
- **WHEN** the author opens a guide in `guides/` with a sign-in page state and three steps
- **THEN** the right side loads the guide's opening address, and the left column shows the guide's title, service, version, and site, the sign-in as an interruption, and the three steps' labels in order, and offers no action that changes a step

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
- **WHEN** the author explores a site, changes the proposed name without confirming it, goes back to Home, and explores the same site again
- **THEN** the home screen showed no proposal, and the work screen's name field holds the changed name

#### Scenario: A value being marked
- **WHEN** the author picks an element to mark, chooses a part and a kind without taking the value, and a capture's result redraws the column
- **THEN** the chosen part and kind are still chosen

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

### Requirement: The studio captures a site's pages without a recipe
The author SHALL be able to capture the page on the right side with one action, on any page of the open site, with no recipe, name, or route. Each capture SHALL be scrubbed in the page, named from its scrubbed address, and added to the site's flow in the order taken, with what the scrub replaced as kinds, placeholders, and counts. A guide SHALL start from an explored site on the open page, with a proposed name.

#### Scenario: Three pages of a new site
- **WHEN** the author explores `https://example.com`, signs in, and captures the settings page and the token form
- **THEN** the site's flow lists the two captures in that order, each with what the scrub replaced, and no recipe exists

#### Scenario: A guide from the pages
- **WHEN** the author, exploring that site on its token form, finishes the proposed name `example-` as `example-new-token` and starts the guide
- **THEN** the left column shows the draft `example-new-token` with no steps, the page stays where it was without loading again, and the page's session is still signed in

#### Scenario: A name in use
- **WHEN** the author gives the new guide the name of an existing guide or draft
- **THEN** the studio says that the name is in use and starts no draft

#### Scenario: Two captures of one page
- **WHEN** the author captures the same page twice
- **THEN** the flow lists two captures, and neither replaced the other

#### Scenario: A page off the site
- **WHEN** the page on the right side is on another origin, such as an identity provider's sign-in, and the author presses **Capture this page**
- **THEN** the studio says that the page is not on the site and writes nothing

#### Scenario: Captures after a restart
- **WHEN** the author captures three pages of `example.com`, quits the studio, and starts it again in another clone
- **THEN** the home screen lists `example.com` with three captures, and the work screen of the site lists them in their order

#### Scenario: The page's own scripts
- **WHEN** the author captures a page and marks a value on it
- **THEN** a script of the provider's page still finds no handler, function, or value of the studio

### Requirement: The studio refuses to write a file that still holds a secret or a personal value
Before writing captures, flow entries, drafts, or work-area files, or taking files in, the studio SHALL independently check raw and decoded text for token forms, credential fields, emails, and session personal values. Page and writer SHALL share credential keys. Check each recipe key and value, exempting schema-fixed keys from the credential-field rule. A finding SHALL refuse the whole write or file without override and report only kind and location. Unscrubbed pages SHALL stay in their process.

#### Scenario: A signed feed or credential field
- **WHEN** a page includes a private feed URL with a `token` parameter, a hidden input named `atl_token`, or a GitHub raw-content token
- **THEN** the page replaces the credential before it returns the capture
- **AND** if any credential survives in the page text or the flow entry, the independent check refuses both files even when the session has never seen that credential

#### Scenario: A callback inside another field
- **WHEN** a return URL inside an attribute or the address contains an encoded fragment with an `access_token` parameter
- **THEN** the page replaces its value and the writer refuses a capture that still contains it

#### Scenario: Source or diff with many independently encoded fields
- **WHEN** the author captures a large page containing ordinary code examples, escaped URLs, and word breaks
- **THEN** encoding in one field does not consume another field's inspection budget
- **AND** if a single field is too deeply encoded to inspect, neither file is published

#### Scenario: Encoded boundaries in a page and its filename
- **WHEN** an escape precedes a known login or numeric ID, or a known multi-word name is displayed with a line break or nonbreaking space
- **THEN** the page replaces the value without rewriting unrelated URL delimiters
- **AND** the check covers nested HTML entities, percent encoding and JSON escapes, and matches names across whitespace runs, including nonbreaking spaces
- **AND** if the value survives in the HTML, address, generated filename or other flow field, the studio writes neither capture nor entry
- **AND** a known login joined to another word by a literal hyphen or underscore remains part of that identifier when the studio names the file

#### Scenario: A token on the page
- **WHEN** the page shows a new token and its value survives the scrub in an attribute
- **THEN** the studio names a token value at its line and writes no capture of the page and no entry in the flow

#### Scenario: A personal value in a guide's name
- **WHEN** the author's login is a personal value of the session, and the author names a new guide with the login in it
- **THEN** the studio names a personal value in the draft and starts no draft

#### Scenario: A login in the page's address
- **WHEN** the author captures a page whose path holds the author's login, which the session knows
- **THEN** neither the capture's file name nor its entry in the flow holds the login

#### Scenario: A recipe's own keys
- **WHEN** the author writes out a draft whose recipe has a `credential`, a `tokenForm`, and a step with a `token` field, and holds no token form, email address, or personal value
- **THEN** the file goes out

#### Scenario: A credential in a file that comes in
- **WHEN** the file that the author takes in has an opening address with an `access_token` parameter, or a matcher whose text is a token
- **THEN** the draft is as it was, and the panel names each finding's kind at its line in the file

#### Scenario: A draft that holds a value learned later
- **WHEN** the session learns a value that a draft holds, and the author writes the draft out
- **THEN** nothing is written, and the panel names a personal value at its line

### Requirement: The developer marks personal values on the page
A pick SHALL mark an element's text, or a part of its text or of an attribute, as a personal value of the session with its kind, with or without a draft. The click that picks SHALL NOT reach the page. Values that the site's scrub rules find on a page SHALL join the session's values when the page loads, shown as collected. The values SHALL apply on every site for the whole run and stay in memory: none SHALL be written to a file or need to be typed.

#### Scenario: Marking the login
- **WHEN** the author picks their login on the page, takes it as a personal value of kind login, and captures the page
- **THEN** the capture holds `login-placeholder` where the page showed the login
- **AND** no file that the studio writes holds the login

#### Scenario: A collected login
- **WHEN** a page on which the site's rules name the login loads in the studio
- **THEN** the personal values list the login as collected

#### Scenario: Part of a sentence
- **WHEN** the author picks the line "Signed in as LOGIN · LOGIN/dotfiles" and takes LOGIN from its parts
- **THEN** LOGIN joins the personal values, and the next capture holds its placeholder in both places, while "/dotfiles" stays

#### Scenario: A value in an attribute only
- **WHEN** the author picks an avatar whose login is only in its alt text
- **THEN** the studio offers the alt text and its parts to take the login from

#### Scenario: A pick while exploring
- **WHEN** the author, on a site without a guide, marks their name on the page
- **THEN** the name joins the personal values, and the next capture holds its placeholder

#### Scenario: A click that marks
- **WHEN** the author picks the text of a link or of a button that submits a form
- **THEN** the page does not navigate, receives no click, and submits nothing

#### Scenario: A value from another site
- **WHEN** the author marks their name on `github.com`, then explores `example.org` and captures a page that shows the name
- **THEN** the capture holds the name's placeholder where the page showed the name

#### Scenario: A value that is part of the site's address
- **WHEN** the author takes `example` as a personal value on `example.com`
- **THEN** the studio says that it cannot scrub a part of the site's address and adds no value

#### Scenario: Forgetting a marked value
- **WHEN** the author marks a word by mistake and forgets it
- **THEN** the personal values no longer list it, the next capture keeps the word, and an earlier capture keeps its placeholder

### Requirement: The studio applies its own scrub rules on a site it knows
The studio SHALL keep its own scrub rules for sites it knows, GitHub first, naming the signed-in login, name, and user ID, organizations, and the IDs, names, and descriptions of tokens and repositories, by elements and patterns, never by value. It SHALL apply them to every page and capture of such a site, with or without a draft, without copying them into a draft. The author SHALL be able to ignore a collected value for the session.

#### Scenario: Capturing public-profile settings
- **WHEN** the author captures GitHub’s public-profile settings form
- **THEN** the capture replaces the contents of its free-text controls, including newly added fields, and keeps GitHub’s fixed choices

#### Scenario: A new GitHub recipe
- **WHEN** the author explores `https://github.com/settings/credentials`, signs in, and opens the list of fine-grained tokens, with no guide and having typed no personal value
- **THEN** the personal values list the login, the user ID, and each token's ID and name as collected

#### Scenario: A capture while exploring
- **WHEN** the author captures that list
- **THEN** the capture holds a placeholder for the login and for each token's ID and name
- **AND** the report uses `id` for collected numeric account, token, and repository IDs

#### Scenario: A draft of the site
- **WHEN** the author starts a guide while exploring GitHub
- **THEN** the draft's file holds no scrub rule, and the next capture is scrubbed with the studio's rules

#### Scenario: Ignoring a collected value
- **WHEN** the rules collect a repository named `docs`, and the author ignores it
- **THEN** the next capture keeps the word `docs` where GitHub shows it, and the personal values no longer count it

### Requirement: A draft outlives its checkout
A draft and the captures of its site SHALL belong to the site and the guide's name, not to a checkout, and the studio SHALL find them from any clone or worktree of the project. Only the studio SHALL write them.

#### Scenario: A removed worktree
- **WHEN** the author takes a file with two steps into a draft in one worktree, removes that worktree, and starts the studio in another
- **THEN** the home screen lists the draft, and it opens with both steps

#### Scenario: A site explored in a worktree that is gone
- **WHEN** the author captured five pages of a site in a worktree that was removed
- **THEN** the site's flow lists the five captures in the next checkout

### Requirement: Two checkouts do not write over each other's work
One studio at a time SHALL change the drafts and the captures of a site. A studio that opens a site, or a draft or a guide of it, while another running studio has that site open SHALL say in which checkout the site is open, and SHALL change nothing of the site until the other studio has left it. Where a draft started from a written guide, and the checkout's file of that guide is not the file the draft started from, the work screen SHALL say which version each has.

#### Scenario: Two studios on one site
- **WHEN** a studio in a second clone opens a guide of a site that a running studio has open, and the author presses **Capture this page** or **Take in** there
- **THEN** the second studio says in which checkout the site is open, refuses both, and changes neither that site's drafts nor its captures

#### Scenario: The first studio leaves
- **WHEN** the first studio goes back to Home, quits, or is killed, and the author then captures a page in the second
- **THEN** the second studio writes the capture

#### Scenario: A checkout with another version
- **WHEN** a draft started from version 7 of a guide opens in a checkout whose `guides/` holds version 6
- **THEN** the work screen says that the draft started from version 7 and that this checkout has version 6

### Requirement: The author writes a recipe out to the work area
The author SHALL be able to write the recipe of the open draft or written guide out to `.studio/handoff/SITE/NAME/recipe.json` in the checkout. The file SHALL go out only after it passes the check with the session's personal values. Writing out SHALL NOT replace a file there that differs from the recipe, unless the author asks for it.

#### Scenario: A file that another program changed
- **WHEN** another program changed the file in the work area since the author wrote it out, and the author presses **Write out**
- **THEN** the file stays as the other program left it, and the panel offers to take it in or to replace it

#### Scenario: Asking to replace it
- **WHEN** the panel says that the file differs, and the author presses **Replace the file**
- **THEN** the file holds the recipe

### Requirement: The author takes a file in as the draft
The author SHALL be able to take `.studio/handoff/SITE/NAME/recipe.json` in as the open guide's draft. It SHALL come in only as a recipe of the open guide's name and site, which may fail the recipe check, that passes the check with the session's personal values. Otherwise the draft SHALL stay byte for byte as it was, and the panel SHALL name the failure, or each kind and line. Another program's change SHALL reach the store only this way.

#### Scenario: A step added in an editor
- **WHEN** the author writes a draft out, adds a step to the file with an editor, and takes the file in
- **THEN** the draft's outline shows the step, and the draft holds the file byte for byte

#### Scenario: A taken-in draft with a recipe problem
- **WHEN** the author takes in a recipe with two steps and one recipe-check failure
- **THEN** the action result confirms the draft was updated from `recipe.json` and reports two steps and one recipe problem
- **AND** the result stays visible while scrolling without covering content

#### Scenario: Several missing recipe fields
- **WHEN** the author takes in a recipe with several missing fields outside its steps
- **THEN** **What is left** offers a counted list the author can expand, and the refreshed **Outline** receives focus

#### Scenario: A construct that the panel does not edit
- **WHEN** the author writes the draft out, adds a condition to a next action in the file with an editor, and takes the file in
- **THEN** the draft holds the condition, and the guide runs that step with it

#### Scenario: A file with a login
- **WHEN** the file that the author takes in holds the author's login in a by-hand sentence
- **THEN** the draft is as it was, and the panel names a personal value at its line in the file

#### Scenario: Half a file
- **WHEN** the file that the author takes in is not a recipe
- **THEN** the draft is as it was, and the panel names the failure

#### Scenario: Another guide's file
- **WHEN** the file that the author takes in names another guide or another site
- **THEN** the draft is as it was, and the panel says that the file names another guide or site

### Requirement: Taking in a written guide's file starts its draft
With a written guide open that has no draft, taking its file in SHALL start the guide's draft, under the guide's name, from the file. The draft SHALL record as its base the version, or `null` for an unversioned recipe, and the digest of the exact `guides/` file that the author wrote out. A changed digest SHALL show a notice even when the base has no version. The file in `guides/` SHALL stay as it was. With a written guide open that has a draft, taking a file in SHALL be refused.

#### Scenario: A written guide's file
- **WHEN** the author opens a written guide at version 7, writes it out, adds a step to the file, and takes it in
- **THEN** the work screen shows a draft of the guide with the new step, the draft records that it started from version 7, and `guides/` is as it was

#### Scenario: The guide's file changes before the take-in
- **WHEN** the author writes out a written guide at version 7, `guides/` then changes to version 8 on a branch switch, and the author takes the file in
- **THEN** the draft records that it started from version 7, and the work screen says that this checkout has version 8

#### Scenario: A guide that has a draft
- **WHEN** the author opens a written guide that has a draft and presses **Take in**
- **THEN** the studio says to open the draft to take a file in, and changes nothing

### Requirement: The site's captures go out to the work area on the author's action
The author SHALL be able to write the site's captures out to `.studio/handoff/SITE/_captures/`, with an index of those that go out. Each capture SHALL be checked with the session's personal values as it goes out. A capture that fails SHALL NOT go out, and the panel SHALL name it with each kind and line. After each write, the directory SHALL hold only the captures that passed that write. No action of the studio SHALL read the copies.

#### Scenario: A capture that holds a value marked since
- **WHEN** the author captured a page, then marked a value that the capture holds, and writes the site's captures out
- **THEN** that capture does not go out, the panel names it with the kind and line, and the other captures go out

#### Scenario: An earlier copy
- **WHEN** a capture went out, the author then marks a value that it holds, and writes the site's captures out again
- **THEN** the work area holds no copy of that capture

#### Scenario: A capture replaced values of the same kind
- **WHEN** a capture replaced two distinct token names, once each
- **THEN** **Flow** shows “token names ×2” on the capture's row

### Requirement: A draft that fails the recipe check still opens
The studio SHALL open a draft, and a guide in `guides/`, that is a recipe but fails the recipe check. It SHALL list each failure in words, with the step, interruption, or scrub rule that it belongs to, and SHALL run the steps and interruptions that have none. Where the recipe's origin, routes, or page languages fail the check, the studio SHALL run no step and say so. Text that is not a recipe SHALL NOT open.

#### Scenario: A step without a by-hand sentence
- **WHEN** a draft's second step has no by-hand sentence
- **THEN** the draft opens, the second step's row in **Outline** names its missing by-hand sentence, and the first step runs on its page
- **AND** **What is left** points to the marked step in **Outline**, which follows it and precedes **Recipe file**

#### Scenario: A guide file that fails the check
- **WHEN** a file in `guides/` has a step without its marker
- **THEN** the home screen lists the guide with one failure, and opening it shows the missing marker on the step's row in **Outline**

#### Scenario: A draft without routes
- **WHEN** a draft has steps and no routes
- **THEN** the draft opens, the work screen says that no step runs until its routes and languages pass the check, and the strip shows no step

### Requirement: The studio runs recipes from the clone's files and reloads them live
The studio SHALL run, at run time, the guides in the clone's `guides/` and the drafts in its store, a draft also before its guide is first written. A file taken in SHALL apply to the running guide at once. A change of the open guide's file on disk SHALL apply without a restart or a page load. A changed file that is not a recipe SHALL leave the guide running as it was; a recipe with a failing step SHALL run its complete steps.

#### Scenario: A hand edit of the open guide
- **WHEN** the author changes a step's label in the open guide's file in `guides/` with an editor and saves the file
- **THEN** the strip shows the new label without a restart and without reloading the page

#### Scenario: A broken edit
- **WHEN** an editor saves the open guide's file as text that is not a recipe, such as half a file
- **THEN** the studio names the failure and keeps running the guide as it was

#### Scenario: An edit that breaks one step
- **WHEN** an editor saves the open guide's file with one step's by-hand sentence removed
- **THEN** the list of what is left names that step's by-hand sentence, and the guide runs the other steps without reloading the page

#### Scenario: A draft before any write
- **WHEN** the author takes in a file with steps for a draft whose guide has never been written
- **THEN** the strip shows the step that the page shows, and `guides/` holds no file of the guide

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
