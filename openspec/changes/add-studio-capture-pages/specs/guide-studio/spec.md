# Spec Delta

## ADDED Requirements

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
Before writing a capture, flow entry or draft, the studio SHALL independently check raw and decoded text for known token forms, credential-bearing fields, email addresses, and session personal values. The page and writer SHALL use the same credential keys. Any finding SHALL refuse the whole write, without override, and report only its kind and location. An unscrubbed page SHALL NOT leave the page's process.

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

## MODIFIED Requirements

### Requirement: The home screen lists recipes and starts new ones
The studio SHALL show, when nothing is open, a home screen that lists each guide in the clone's `guides/` with its service, version, and step count, each draft in the studio's store with its site and step count, and each site that a guide, a draft, or a capture is on, with its number of captures. **Explore a site** SHALL ask only for an HTTPS address and load it on the right side for the author to sign in. While a site is explored, the left column SHALL propose a guide name from the site and start a draft of that name on the open page when the author confirms.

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
- **WHEN** a file in `guides/` does not pass the recipe check
- **THEN** the home screen lists it by its name as a guide that does not pass the recipe check

#### Scenario: A site with captures
- **WHEN** the store holds two captures of `example.org`, which has no guide and no draft
- **THEN** the home screen lists `example.org` with two captures
- **AND** **Explore** on its row loads `https://example.org/` and shows the site's flow

### Requirement: The work area stays out of the repository
The studio SHALL keep drafts and captures only in its store for the user, outside the clone. It SHALL write no file into the clone and SHALL run no Git command.

#### Scenario: Starting a draft in a clone
- **WHEN** the studio starts a draft in a clone
- **THEN** no file or directory of the clone is added, changed, or removed, and `git status --porcelain --ignored` shows what it showed before

#### Scenario: Capturing in a clone
- **WHEN** the author captures pages of a site in a clone
- **THEN** no file or directory of the clone is added, changed, or removed, and `git status --porcelain --ignored` shows what it showed before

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
