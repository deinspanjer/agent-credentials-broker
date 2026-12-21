## ADDED Requirements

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

#### Scenario: A taken-in draft with something left
- **WHEN** the author takes in a recipe with two steps and one recipe-check failure
- **THEN** the action result names `recipe.json`, two steps, and one thing left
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

## MODIFIED Requirements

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


### Requirement: The home screen lists recipes and starts new ones
When nothing is open, the home screen SHALL list guides in `guides/` with service, version, and step count, drafts in the store with site and step count, and sites with guides, drafts, or captures, with capture counts. A guide or a draft that fails the recipe check SHALL be listed with its number of failures, and a file that is not a recipe SHALL be listed by its name as not a recipe. **Explore a site** SHALL ask only for an HTTPS address and load it on the right for sign-in. While exploring, the left column SHALL propose a name based on the site and start a draft with the confirmed name on the open page.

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
The studio SHALL load a draft, or a guide in `guides/` that is a recipe, on the right side: a draft on the root of its site, and a guide on its opening address with the studio's test values, or on the root of its site when its opening address fails the recipe check. The left column SHALL show a draft's name, site, and step labels, or that it has none; or a guide's title, service, version, site, interruptions, and step labels in order. It SHALL offer no action that changes a step: a draft changes only when the author takes a file in. At most one draft, guide, or site SHALL be open.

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

### Requirement: The studio refuses to write a file that still holds a secret or a personal value
Before writing a capture, a flow entry, a draft, or a file that goes out to the work area, and before taking a file in, the studio SHALL independently check raw and decoded text for known token forms, credential-bearing fields, email addresses, and session personal values. The page and writer SHALL use the same credential keys. A recipe file SHALL be checked key by key and value by value, so that a key that the recipe's schema fixes, such as `credential`, `tokenForm`, or `token`, is not taken for a credential-bearing field. Any finding SHALL refuse the whole write or the whole file, without override, and report only its kind and location. An unscrubbed page SHALL NOT leave the page's process.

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
