# Spec Delta

## ADDED Requirements

### Requirement: The provider's page and the studio's panel share one window
The studio SHALL show the provider's page, the guide's strip as the guide's user sees it, and the studio's panel beside the page in one window. Each result, question, and refusal of an action SHALL show in the panel while the page stays in view. The provider's page SHALL NOT be able to call any action of the studio.

#### Scenario: A refused action
- **WHEN** the author's action on a step is refused
- **THEN** the refusal shows in the panel, beside the page, without scrolling

#### Scenario: The provider's page
- **WHEN** a script of the provider's page looks for the studio's message handler
- **THEN** it finds none

### Requirement: The panel reports the current page in the page's words
For the page in the window, the panel SHALL name the step that the guide sees there and SHALL say, for each part of that step, whether the guide finds it, what the guide reads from it, and whether its value is as the guide wants. It SHALL name each part by what the page shows, such as a field's label or a button's text, and SHALL NOT require the author to read a matcher.

#### Scenario: A step that passes
- **WHEN** the page shows the name step with the name that the guide wants
- **THEN** the panel lists the field labelled Token name as found and as wanted

#### Scenario: A field that differs
- **WHEN** the page shows another expiry than the guide wants
- **THEN** the panel lists the expiry as found and says that it differs

### Requirement: A step on another page is told apart from a broken step
The panel SHALL list a step whose page is not the one in the window as on another page, without a failure. It SHALL report a step as broken only when the page in the window is one that should show the step, by the saved pages of that same page, whose record names the step's marker as shown, and the guide does not find it there.

#### Scenario: A wizard's second page
- **WHEN** the window shows a wizard's first page, both pages are saved, and one route of the recipe covers both
- **THEN** the panel lists the second page's step as on another page and reports no failure for it

#### Scenario: A later step of a form
- **WHEN** a form shows four steps' markers at once, the guide offers the first, and the provider renames the marker of the third
- **THEN** the panel reports the third step as broken, because every saved page of the form shows its marker

#### Scenario: A renamed heading
- **WHEN** the provider renames the heading that marks a step, and the window shows that step's page
- **THEN** the panel says that this page should show the step and that its marker was not found

#### Scenario: A step that shows only after a click
- **WHEN** the window shows a form whose confirmation dialog, a step of its own, is not open
- **THEN** the panel lists the dialog's step as not showing yet, without a failure

### Requirement: A failure says what is missing and offers candidates
For a part that the guide does not find, or finds more than once, the panel SHALL say what the guide looked for, SHALL show where the part was on the step's saved page, and SHALL offer the elements of the page in the window that could take its place, each outlined on the page when the author points at its entry. When the guide discards the page's reply, the panel SHALL say which rule the reply broke.

#### Scenario: A renamed label
- **WHEN** the provider renames the label Token name to Name
- **THEN** the panel says that no field labelled Token name was found and offers the field labelled Name

#### Scenario: Two matches
- **WHEN** a part's matcher finds two buttons
- **THEN** the panel says that two were found and offers each, with what tells them apart

### Requirement: A repair re-points one part and keeps what it means
The author SHALL be able to point at an element of the page as the new place of a part. The part SHALL keep its kind, its value, its options, and its place in the step's Done condition, and the panel SHALL show at once whether the step passes. A repair of one part SHALL NOT make another step unverified.

#### Scenario: Re-pointing a field
- **WHEN** the author points at the field labelled Name as the place of the token name
- **THEN** the step fills that field with the token name as before, and the panel shows the part as found

#### Scenario: The other steps
- **WHEN** the author repairs a part of the first step of a written guide
- **THEN** only the first step is unverified

### Requirement: The author types no recipe syntax
The studio SHALL derive each matcher, route, step id, fixture name, option map, pattern of a scrub rule, and query of the opening address from what the author points at and answers. Where a choice on the page stands for a value of the app, the studio SHALL ask which of the page's options means each value, offering the options that the page shows. The recipe's text SHALL stay available to read.

#### Scenario: A menu of levels
- **WHEN** the author marks a menu as set from a permission's level
- **THEN** the panel asks which of the menu's options means read and which means write, as a choice among the options that the page shows

#### Scenario: A page on a new path
- **WHEN** the author answers that a page whose path no route of the draft covers is one the guide works on
- **THEN** the draft gains a route for it, with each all-digit segment as `*`, before the step runs there, and the author types no route

#### Scenario: A step of a draft on a page that no route covers
- **WHEN** another program's draft has a step whose marker the studio finds on a page that no route of the draft covers
- **THEN** the panel offers to add that page to the guide with one action, and the step runs there after it

### Requirement: The author reorders and removes steps and parts
In the panel's flow, the author SHALL be able to move a step before or after another, remove a step, and remove a part of a step. A removed fill SHALL take its reading, its Done condition, and its preset along. A moved step and each step that it passed SHALL be unverified, because the guide offers the first step that is not done. The fixtures of a removed step SHALL be listed as removed by the next write.

#### Scenario: Reordering steps
- **WHEN** the author moves a step up and writes the guide
- **THEN** both steps had to be verified again first, and the recipe file lists the step before the one it passed

#### Scenario: Removing a step
- **WHEN** the author removes a step of a written guide
- **THEN** the write's list names that step's fixtures as removed

### Requirement: The panel shows and verifies what it does not edit
A draft MAY hold constructs that the panel has no control for: a matcher scoped to another element or written as a CSS selector, a fill that prepares another, a next action offered under a condition or only after a fill, what the page adds by itself, a Done condition other than the page showing the app's value, and a scrub rule's pattern. The panel SHALL describe each in words, SHALL verify it as any other part, and SHALL say that it is edited in the draft's file.

#### Scenario: A conditional action
- **WHEN** a draft's step offers Regenerate only when the expiry is within 7 days
- **THEN** the panel says so in words and shows whether the condition holds on the page

### Requirement: The panel asks what an unknown page is
On a page of the site where the guide sees no step and no interruption, the panel SHALL ask whether the page is one that the guide works on, one that interrupts, such as a sign-in, a two-factor, or a confirm-access page, or neither. A page that the guide works on SHALL gain a step, and a page that interrupts SHALL gain an interruption in the site's profile with the route of that page, each with a marker that the studio proposes from the page.

#### Scenario: A sign-in page first
- **WHEN** a new draft's first page is the provider's sign-in page and the author answers that it interrupts
- **THEN** the site's profile gains an interruption with the page's heading as its marker, and the draft needs no step for it

#### Scenario: A page the guide works on
- **WHEN** the author answers that the page is one the guide works on
- **THEN** the draft gains a step that the page shows, with a marker that finds exactly one element

### Requirement: The panel names the next action and what is left
While a draft is open, the panel SHALL name one next action for the author on the page in the window and SHALL list everything that keeps the guide from being written: each failure of the recipe check, each step and each changed interruption that is not verified, each failing part, each gap, and each capture with a privacy finding.

#### Scenario: A blank draft
- **WHEN** a draft without steps opens on a page of the site
- **THEN** the panel asks what the page is

#### Scenario: One step left
- **WHEN** every step but the last is verified
- **THEN** the list names the last step and the page on which to verify it

### Requirement: A draft is kept outside the recipe directory as it is made
A guide in progress SHALL be a draft in the studio's store for the user, outside the clone. Each change SHALL be saved to the draft as the author makes it, with no separate save, and the draft and what was verified SHALL be there after the studio quits, the window closes, or the provider's session ends. A draft MAY be incomplete. The studio SHALL NOT write a draft into `guides/` or `testdata/guides/`.

#### Scenario: Quitting in the middle
- **WHEN** the author marks an interruption and one step's marker, quits the studio, and starts it again
- **THEN** the draft opens with both, and `guides/` holds no file of it

#### Scenario: A written guide that is changed
- **WHEN** the author changes a step of a guide that `guides/` holds
- **THEN** the change is in the draft, and the file in `guides/` is as it was

### Requirement: A draft outlives its checkout
A draft and the captures of its site SHALL belong to the site and the guide's name, not to a checkout, and the studio SHALL find them from any clone or worktree of the project. Only the studio SHALL write them. A step that was verified SHALL still be verified in another checkout.

#### Scenario: A removed worktree
- **WHEN** the author verifies two steps of a draft in one worktree, removes that worktree, and starts the studio in another
- **THEN** the home screen lists the draft, and it opens with both steps verified and their captures to show

#### Scenario: A site explored in a worktree that is gone
- **WHEN** the author captured five pages of a site in a worktree that was removed
- **THEN** the site's flow lists the five captures in the next checkout

### Requirement: Two checkouts do not write over each other's work
One studio at a time SHALL change the drafts and the profile of a site: a second studio SHALL say in which checkout that site is open and SHALL change nothing of it. Where the checkout's written guide or profile is not the one that the draft started from, the studio SHALL say so, and **Write guide** SHALL wait until the author chooses to write over that checkout's files.

#### Scenario: Two studios on one site
- **WHEN** a studio in a second clone opens a guide of a site that a running studio has open
- **THEN** the second says in which checkout the site is open and changes neither that site's drafts nor its profile

#### Scenario: A checkout with another version
- **WHEN** a draft started from version 7 of a guide opens in a checkout whose `guides/` holds version 6
- **THEN** the panel says so, and **Write guide** is not available until the author chooses to write over that checkout's file

### Requirement: A draft that another program writes is run and reported
The studio SHALL keep, in the checkout's work area, a copy of the open draft and of the site's profile for another program to read and change, with a status file that says, per step, whether it is verified and each failing part with what was looked for. It SHALL run a change of that copy without a restart, except where the copies are for reading only.

#### Scenario: A draft from an agent
- **WHEN** another program writes a draft with four steps as the copy in the work area while the studio shows that site
- **THEN** the panel lists four unverified steps, and the author enters none of them again

#### Scenario: A failing part
- **WHEN** a step of that draft names a field that the page does not show
- **THEN** the status file names the step, the part, and what was looked for

### Requirement: A change of the author's and one of another program are both kept
The studio SHALL keep a change of the copy that another program finished, even when a change of the author's comes at the same moment. Where the two do not fit, the other program's change SHALL stay, and the author's action SHALL be refused with the reason. Where the checkout's file system cannot give this, the copies SHALL be for reading only, and the studio SHALL say so.

#### Scenario: Two changes at once
- **WHEN** another program saves a new step into the copy while the studio applies the author's change of another step's label
- **THEN** the draft and the copy hold both the new step and the new label

#### Scenario: Two changes that do not fit
- **WHEN** another program saves the copy without a step while the studio applies the author's change of that step's label
- **THEN** the draft and the copy are without the step, and the panel says that the label was not changed because the step is gone

#### Scenario: A file system that cannot exchange two files
- **WHEN** the checkout is on a file system that cannot exchange two files in one step
- **THEN** the studio takes no change from the copies of the draft and the profile, runs none, and the panel and the status file say that they are for reading only

### Requirement: A change from another program is checked before it becomes the draft
The studio SHALL take a change of the copy into the draft only when it holds no token form, no email address, and no personal value of the session. Otherwise the draft SHALL stay as it was, and the panel SHALL name each kind and line in the copy. The status file SHALL hold no personal value.

#### Scenario: A login in a by-hand sentence
- **WHEN** another program writes the author's login into a by-hand sentence of the copy
- **THEN** the draft outside the clone is as it was, and the panel names a personal value at its line in the copy

### Requirement: A draft that fails the recipe check still opens
The studio SHALL open a draft, and a guide in `guides/`, that fails the recipe check, SHALL list each failure in words with the step it belongs to, and SHALL run the steps that are complete.

#### Scenario: A step without a by-hand sentence
- **WHEN** a draft's second step has no by-hand sentence
- **THEN** the draft opens, the list of what is left names the missing sentence, and the first step runs on its page

#### Scenario: A guide file that fails the check
- **WHEN** a file in `guides/` has a step without a Done condition
- **THEN** the home screen lists the guide with that failure, and opening it shows the failure in the list of what is left

### Requirement: A step is verified on its live page
A step SHALL count as verified only when the studio has seen it pass on a live page of the provider: the guide shows it there, finds its parts, reads its readings, and, where it has fields to set, each of its fills ran because the guide called for it and set its field, and the guide then called for no further fill of the step. The studio SHALL record the date.

#### Scenario: A fill that works
- **WHEN** the guide calls for a step's fills on the live page, the studio's fill runs each, each sets its field, and the guide then calls for none
- **THEN** the step is verified

#### Scenario: A step that is done only when the page moves on
- **WHEN** a wizard's step fills a name and is done only once its Next link is gone, and the studio's fill set the name while the link still shows
- **THEN** the step is verified: its fill ran and set the name, and its next action is found

#### Scenario: A fill that the guide does not call for
- **WHEN** a step chooses All repositories, the page shows another choice that the step's Done condition also accepts, and the guide therefore calls for no fill
- **THEN** that fill is not proven, and the panel says to set the field on the page to a state that the guide would change

#### Scenario: A page that already shows what the guide wants
- **WHEN** a step's field shows the wanted value as the page opens, so that the guide has nothing to fill
- **THEN** the step is not verified, and the panel says to change the test value, or the field on the page, so that the fill has work to do

### Requirement: A change unverifies only the steps it touches
A change of a step, of its place among the steps, of the route of its page, or, for a step with preset fields, of the opening address SHALL make that step unverified. So SHALL a later scrub of the capture that the step was verified on, unless a check of the scrubbed capture still shows the step. No other change SHALL make a step unverified.

#### Scenario: A route that is removed
- **WHEN** another program removes the route of a verified step's page from the draft
- **THEN** that step is unverified, and the steps of other pages stay verified

#### Scenario: A sentence of another step
- **WHEN** the author changes the by-hand sentence of the third step
- **THEN** the first two steps stay verified

#### Scenario: A scrub that takes away a step's marker
- **WHEN** a later look scrubs a login out of the heading that marks a step on the capture that the step was verified on
- **THEN** the step is unverified, and the panel gives that reason

### Requirement: A verified step's saved pages show it before and after its fill
For a step with a fill, the studio SHALL capture the page as the fill finds it, which is the step's fixture and the page on which a test runs the fill, and again when its fills have finished. For a step with preset fields, the page as the opening address shows it SHALL be the step's fixture, and the page before the fill, opened without the presets, SHALL be its situation `unprefilled`. For a step without a fill, the studio SHALL capture the page that shows it.

#### Scenario: A fill step
- **WHEN** the studio verifies a step that fills a name
- **THEN** the step's capture shows the name field as the page opened, before the fill

#### Scenario: A preset step
- **WHEN** the studio verifies a preset step from the opening address and from the page without presets
- **THEN** its captures are the prefilled page and, as `unprefilled`, the plain page before the fill

### Requirement: A step with preset fields is verified both ways
A step with preset fields SHALL be verified only when the guide called for no fill of them on the page that the opening address opened, and the studio's fill set them on the page opened without the presets.

#### Scenario: Only ever prefilled
- **WHEN** a step with preset fields showed the wanted values as the page opened, and was never filled from a page opened without presets
- **THEN** the step is not verified, and the list of what is left says to open the page without presets

### Requirement: Verification follows what each part is
The studio SHALL judge each part as the guide uses it. A marker, a field that the guide fills, a single reading, a next action, and a token field SHALL each be found exactly once. A reading that counts or reads a list MAY find any number, and a part that an earlier fill of the same step brings up MAY be absent before that fill. A step without a fill SHALL pass when the guide shows it and finds its next action or token field, if it has one.

#### Scenario: A step that only says what to do by hand
- **WHEN** a step has a marker and a by-hand sentence and no fill, next action, or token field, and the live page shows it
- **THEN** the step is verified

#### Scenario: A count
- **WHEN** a step counts the rows of a list and the page shows three rows
- **THEN** the count's part passes

#### Scenario: A row that a fill adds
- **WHEN** a step's second fill sets a row that its first fill adds, and the page opens without the row
- **THEN** the step is not failing before the fill; the first fill is proven when the row is there after it, and the step is verified once both fills ran and the guide calls for no further fill

### Requirement: A test run stops before any click that submits
A test run SHALL walk the guide on the live site in step order, fill each step with a token name that marks a test, and record a verdict per step. The author SHALL make each click that moves the page on. A test run SHALL stop at the first next action that the recipe marks as submitting and SHALL name the steps that it did not reach. It SHALL stay open there, with submitting guarded, until the author ends it, runs it again, or submits for real.

#### Scenario: A form that submits
- **WHEN** a test run reaches the step whose next action is Generate token, which the recipe marks as submitting
- **THEN** the run stops there, and the steps after it are listed as not reached

### Requirement: A run's verdicts are kept
The verdicts of a guide's last run, with each failing part and each step that was not reached, SHALL be there after the studio restarts, in another checkout, and after the guide is written, until the next run of that guide.

#### Scenario: A failed run in a worktree that is gone
- **WHEN** a test run of a written guide found the second step failing, and the author removes that worktree and starts the studio in another
- **THEN** the home screen lists the guide with that run's date and one failing step, and opening it names the part

#### Scenario: After the write
- **WHEN** every step of a draft passed a run, and the author writes the guide and opens it again
- **THEN** the home screen still lists that run's date and that every step passed

### Requirement: A held click is explained
While a test run is open, on a page that shows a step of the guide and no interruption, the studio SHALL keep from the page every click on a control that submits a form, every submission of a form, and every click on an element that a submitting next action of the recipe names, whichever step the guide offers at that moment. The panel SHALL say at once that the studio held it back, why, and what was held, and SHALL offer **Submit for real** and a way to stay in the test run.

#### Scenario: A click on Generate token in a test run
- **WHEN** the author clicks the page's Generate token button during a test run
- **THEN** the page does not submit, and the panel says that the studio held the click back because a test run stops before a click that submits

#### Scenario: A click before the guide reaches that step
- **WHEN** the guide still offers the first step of a form, and the author clicks Generate token, the submitting next action of a later step
- **THEN** the click is held and explained

#### Scenario: A submit button that the recipe does not name
- **WHEN** a page has two Update buttons that submit, the recipe names one, and the author clicks the other during a test run
- **THEN** the page does not submit, and the panel says that the click on Update was held back

#### Scenario: The Enter key in a field
- **WHEN** the author presses the Enter key in a field of the guide's form during a test run
- **THEN** the page receives no submission, and the panel says that a submission of the form was held back

### Requirement: The guard holds only what a guide's page submits
On a page that shows an interruption or no step, the studio SHALL hold nothing. The panel SHALL say, before a draft's first run, that the guard cannot see a button that submits by script and that the recipe does not name.

#### Scenario: Signing in during a test run
- **WHEN** the provider shows its sign-in page during a test run and the author submits the sign-in form
- **THEN** the page receives the submission as without a run

### Requirement: Submit for real sends the held click once
**Submit for real** SHALL say that it submits to the provider and what may follow, such as a real token. On one click it SHALL send what was held, once: a click to the very element whose click was held, or the held submission of that form with the control that caused it, and the run SHALL go on as a full run. If the page no longer shows that element or form in the same document, it SHALL send nothing and say so. Without something held, the studio SHALL offer no such action.

#### Scenario: Submit for real
- **WHEN** the author presses **Submit for real** after a held click on Generate token
- **THEN** the page's Generate token button receives one click, and the run goes on as a full run

#### Scenario: The button that was clicked
- **WHEN** the author's held click was on the second of two Update buttons, and the author presses **Submit for real**
- **THEN** that second button receives the click

#### Scenario: A held submission
- **WHEN** the held thing was a submission by the Enter key, and the author presses **Submit for real**
- **THEN** the form is submitted once as the Enter key would have, with the page's own checks and handlers

#### Scenario: A page that changed in between
- **WHEN** the page draws its form again after the held click, and the author then presses **Submit for real**
- **THEN** no element receives a click, and the panel says that the page changed and to click the button on the page again

#### Scenario: Pressed twice
- **WHEN** the author presses **Submit for real** twice
- **THEN** the held button receives one click

### Requirement: A full run ends with the test token's deletion
A full run SHALL start only when the author asks for it by name or presses **Submit for real**, after the panel says that it submits to the provider and what may follow. It SHALL go on as a test run does, with nothing held back, and SHALL end by saying which actions it submitted at the provider, with the test token's name where it filled one, and asking the author to delete or undo what they made.

#### Scenario: Asking for a full run
- **WHEN** the author asks for a full run by name and confirms
- **THEN** a click on Generate token reaches the page, and when the run ends, the panel names the test token to delete

#### Scenario: A run that changes a token
- **WHEN** a full run of a guide that updates an existing token ends after the author pressed Update
- **THEN** the panel says that Update was submitted on the token that the author opened, and names no new token

### Requirement: The studio reminds of a test token until it is deleted
From the start of a full run, the studio SHALL keep a reminder of what the run may have made or changed at the provider: each submitting action that it was about to send or saw sent, with the test token's name where it filled one, on the home screen and in the panel, also after a restart and after the guide is written, until the author says that it is deleted or undone, or that nothing was made. The reminder SHALL NOT keep the guide from being written.

#### Scenario: A quit right after the click
- **WHEN** the author presses **Submit for real** and quits the studio before the page answers
- **THEN** the studio's next start names the token that may exist and says to delete it at the provider

#### Scenario: Writing before the deletion
- **WHEN** a full run created a token and the author writes the guide without saying that the token is deleted
- **THEN** the guide is written, and the reminder still shows

#### Scenario: Nothing was made
- **WHEN** the author says that nothing was made
- **THEN** the reminder goes

### Requirement: A guide is written once, when every step is verified
**Write guide** SHALL be available only when the draft passes the recipe check, every step and every new or changed interruption is verified on a live page, no gap is open, and neither the draft, the profile, nor a capture that it uses has a privacy finding. The panel SHALL name each condition that is not met.

#### Scenario: One unverified step
- **WHEN** one step of a draft is not verified
- **THEN** **Write guide** is not available, and the panel names the step

#### Scenario: An interruption changed in the profile's file
- **WHEN** another program changes the marker of the site's sign-in interruption, and every fixture still has its expected outcome with it
- **THEN** **Write guide** is not available until a live page has shown that interruption, and the panel says so

### Requirement: One write writes the recipe, the profile, the fixtures, and the manifest
**Write guide** SHALL write, in one write, the recipe, the site's profile when it changed, the fixtures from the captures of the verified steps, of their situations, and of the verified interruptions, and the manifest. It SHALL remove the fixtures of a removed step, SHALL raise the recipe's version by one when the recipe changed, and SHALL leave the version as it is when only fixtures changed.

#### Scenario: A repaired guide
- **WHEN** the author repairs and verifies one step of a written guide and presses **Write guide**
- **THEN** the panel lists the recipe and that step's fixture as replaced, and after the author confirms, the recipe's version is one higher

#### Scenario: A run that changed nothing
- **WHEN** every step of a written guide passes a full run and the author writes the guide
- **THEN** the fixtures and the manifest's dates are new, and the recipe and its version are as before

### Requirement: The write shows what each fixture holds before it writes
Before **Write guide** writes, the studio SHALL show, for each fixture that the write adds or replaces, each kind of value that the scrub replaced and how often, and SHALL offer the saved page to look at. The manifest SHALL record, for each fixture, its file, the step or interruption, the service, the recipe version, the date of the capture, the page's scrubbed address, the steps and interruptions whose markers the page showed, and its situation and expected outcome when it has them.

#### Scenario: What was replaced
- **WHEN** the scrub replaced the login twice and one session value in a step's capture
- **THEN** the write's summary shows a login with a count of two and a session value with a count of one for that fixture, before anything is written to `testdata/`

#### Scenario: The manifest
- **WHEN** the author writes a guide whose name step was verified on a page signed in as `example-user`
- **THEN** the manifest lists that step's fixture with the service, the recipe version, the date, and the address, and the fixture holds `login-placeholder` where the page showed `example-user`

### Requirement: A write that fails part-way is put back
When **Write guide** cannot replace one of its files, the studio SHALL put back each file that the same write already replaced and SHALL say that nothing was written. Where it cannot put a file back, it SHALL name each file that was written and each that was not.

#### Scenario: The recipe cannot be replaced
- **WHEN** the fixtures and the profile were replaced and the recipe file cannot be
- **THEN** the fixtures and the profile are as before the write, and the panel says that nothing was written

### Requirement: The studio captures a site's pages without a recipe
**Explore a site** SHALL ask only for an HTTPS address and open it. The author SHALL be able to capture the page in the window with one action, on any page of the site, with no recipe, name, or route. Each capture SHALL be scrubbed in the page as a fixture is, SHALL be named from the page, and SHALL join the site's flow in the order in which the pages were visited. A guide SHALL be started later from the site, with a name that the studio proposes.

#### Scenario: Three pages of a new site
- **WHEN** the author explores `https://example.com`, signs in, and captures the settings page and the token form
- **THEN** the site's flow lists the two captures in that order, and no recipe exists

#### Scenario: A guide from the pages
- **WHEN** the author starts a guide from that site
- **THEN** the studio proposes the name `example-` for the author to finish, and the draft opens on the page in the window

#### Scenario: A name in use
- **WHEN** the author gives the new guide the name of an existing guide or draft
- **THEN** the studio says that the name is in use and starts no draft

### Requirement: A capture shows what it holds
For each capture, the studio SHALL show what the scrub replaced, SHALL show the capture as it was saved with nothing loaded from the network, and SHALL let the author search the saved text of every capture and fixture of the site, attributes included, for a value. A value that the author searches for SHALL be kept as a personal value of the session and SHALL NOT be written to a file.

#### Scenario: Looking for a name
- **WHEN** the author searches the site's captures for their own name
- **THEN** the studio names each capture that holds it and how often, or says that none does

### Requirement: A personal value learned later is looked for in earlier captures
When the session gains a personal value, the studio SHALL look for it in every capture and fixture of the site and in the site's drafts, profile, and copies for another program. A capture that holds the value SHALL be scrubbed of it and marked, its copies with it; a fixture in `testdata/guides/`, a draft, or a profile that holds it SHALL be named as a privacy finding.

#### Scenario: A rule added after the first captures
- **WHEN** the author captured three pages and then marks their login on a fourth
- **THEN** the three captures and their copies hold a placeholder where they held the login, and the panel says so

#### Scenario: A capture that verified a step
- **WHEN** the look scrubs a login out of the capture on which a step was verified, and the guide still shows that step on the scrubbed capture
- **THEN** the step stays verified, with the scrubbed capture as its saved page

#### Scenario: A draft that holds the value
- **WHEN** a draft's by-hand sentence holds a name that the session learns afterwards
- **THEN** the panel names the draft and the line as a privacy finding, and **Write guide** is not available

### Requirement: Another program reads captures only as checked copies
The studio SHALL put a copy of a capture into the checkout's work area only after the capture passed the check with the personal values of the running session. When it opens a site in a checkout, it SHALL take away the copies of that site's captures there, and SHALL put them back only once the session has its personal values: the site's rules found at least one on a loaded page, or the author said that the site shows none.

#### Scenario: A new session in the same checkout
- **WHEN** the studio starts again in a checkout whose work area holds ten copies from the last session, and no page of the site has loaded
- **THEN** the work area holds no copy of them, and the panel says that ten captures wait until the session has its personal values

#### Scenario: A sign-in page first
- **WHEN** the first page that loads is the site's sign-in page, on which the rules find no value
- **THEN** the ten captures still wait

#### Scenario: After the first signed-in page
- **WHEN** a page loads on which the site's rules collect the login, and none of the ten captures holds it
- **THEN** the work area holds the ten copies

#### Scenario: A site that shows nothing personal
- **WHEN** the rules find nothing on any page, and the author says that the site shows no personal value
- **THEN** the work area holds the copies

### Requirement: A copy follows its capture in every checkout
When a later look changes a capture or finds in it what it cannot remove, the studio SHALL replace or remove its copy in every checkout that holds one.

#### Scenario: A copy in another checkout
- **WHEN** a second look scrubs a login out of a capture whose copy a second checkout also holds
- **THEN** both copies hold the placeholder

### Requirement: A capture put in by hand is checked before it is used
A capture that another person's studio made SHALL come in through a place in the work area for incoming captures. The studio SHALL look through it for the session's personal values before it uses it, SHALL keep it as a capture from elsewhere, and SHALL refuse a file that is not a page as the studio saves one.

#### Scenario: A capture from a colleague
- **WHEN** a capture file that another studio made is put into the incoming place of the site
- **THEN** the studio lists it as from elsewhere and looks through it before any check uses it

#### Scenario: A page saved by a browser
- **WHEN** a page with script elements is put into the incoming place by hand
- **THEN** the studio refuses it and uses none of it

### Requirement: A site's guides share one site profile
The pages that interrupt on a site, the routes of those pages, and the rules that find personal values on the site's pages SHALL be one profile of the site, which every guide of that site uses and none copies. A new draft on a site that has a profile SHALL start with it. A new or changed interruption SHALL be unverified until the studio finds it on a live page, and a changed profile SHALL be written only when each fixture of each guide of the site still has its expected outcome with it.

#### Scenario: A second guide of a site
- **WHEN** the author starts a second guide on a site whose profile has a sign-in interruption and a rule for the login
- **THEN** the draft recognizes the sign-in page and collects the login, and its own file holds neither

#### Scenario: A sign-in page on a path of its own
- **WHEN** a guide whose own routes cover only `/tokens/*` is sent to the site's sign-in page at `/login`, which the profile's interruption is on
- **THEN** the strip shows the sign-in interruption there

#### Scenario: An interruption that would hide another guide's step
- **WHEN** the author changes an interruption's marker so that it is also found on a page of another guide of the site
- **THEN** **Write guide** is not available, and the panel names that guide's fixture whose outcome changed

### Requirement: A capture records its situation and what the guide should do there
A capture MAY name its situation, such as a form opened without presets or an account under an organization's policy, and what the guide should show on it: a named step, a named step's by-hand sentence, a named interruption, or no step. The situation and the expected outcome SHALL be written with the capture's fixture.

#### Scenario: An account under a policy
- **WHEN** the author captures a form that an organization's policy changed and marks it as by hand in its name step
- **THEN** the written manifest lists that fixture with its situation, and the name step's by-hand sentence as its expected outcome

### Requirement: A capture records which steps its page showed
Each capture taken with a guide open SHALL record that guide and every step and interruption of it whose marker the page showed, whichever step the strip offered. A capture taken without a guide SHALL record that no guide looked at it. The record SHALL be written with the capture's fixture.

#### Scenario: A form with four steps
- **WHEN** the author captures a form that shows four steps' markers while the guide offers the second
- **THEN** the capture records all four steps

#### Scenario: A capture while exploring
- **WHEN** the author captures a page of a site that has no guide yet
- **THEN** the capture records that no guide looked at it, and no step is judged by it

### Requirement: A guide is checked against saved pages without a sign-in
The studio SHALL check a guide against a capture or a fixture, shown as the page at its recorded address with every network request blocked, and SHALL report per step what the guide finds and reads there. It SHALL compare what the guide shows there with the expected outcome of the capture's situation. A check against a saved page SHALL NOT make a step verified.

#### Scenario: A quick check
- **WHEN** the author checks a written guide against its fixtures without signing in
- **THEN** the panel gives a verdict per fixture, marked as from a saved page, and no step changes its verified state

#### Scenario: A situation that changed
- **WHEN** a step's marker changes so that the guide shows no step on a fixture whose expected outcome is that step's by-hand sentence
- **THEN** the check reports that fixture's outcome as other than expected

### Requirement: A fill on a saved page has a verdict of its own
Whether a fill works on a saved page SHALL be a verdict apart from the page's outcome: set, where the saved page shows the fill's effect; failed, where the saved page shows that the fill cannot work, as for a menu without the option that the fill would choose; and inconclusive where the saved page cannot tell, as for a menu that the provider's script draws. An inconclusive fill SHALL NOT change the page's outcome.

#### Scenario: A menu that a script draws
- **WHEN** the author checks a step that chooses in a menu against a saved page, which has no scripts
- **THEN** the page's outcome is the step, as expected, and the fill is reported as inconclusive

#### Scenario: A menu without the option
- **WHEN** a saved page's own menu lacks the option that a step's fill would choose
- **THEN** the fill is reported as failed

### Requirement: A missing app value is recorded as a gap
Where a field needs a value that the app does not provide, the author SHALL be able to name the value and give a stand-in to test with. The draft SHALL record it as a gap, and the guide SHALL fill and verify with the stand-in. The studio SHALL list each gap as a change that the app needs, with the value's name, its kind, and where the guide uses it. A draft with a gap SHALL NOT be written as a guide.

#### Scenario: A scope the app does not have
- **WHEN** the author marks a provider's scope field as set from a value that the app lacks and gives a stand-in
- **THEN** the step fills the field with the stand-in, the gap is listed with its name and kind, and **Write guide** is not available

### Requirement: The work area stays out of the repository
The studio SHALL keep drafts, captures, working copies of site profiles, and the reminders of test tokens only in its store for the user, outside the clone. In the clone it SHALL keep only the copies for another program, in a work area that Git ignores by the project's rule and by the directory's own. It SHALL run no Git command.

#### Scenario: A clone without the project's rule
- **WHEN** the studio saves a draft and a capture in a clone whose `.gitignore` lacks the rule
- **THEN** `git status` shows no file of the work area, of the draft, or of the capture

#### Scenario: What the clone holds
- **WHEN** the author captured pages and verified steps, and has written no guide
- **THEN** the clone holds, of the studio's, only the copies in its work area

### Requirement: The studio proposes a step's words
For a new step, the studio SHALL propose its label and its by-hand sentence from the page, for the author to change.

#### Scenario: A step with two fields
- **WHEN** a step fills the fields labelled Token name and Expiration
- **THEN** the panel proposes a by-hand sentence that names both fields

## MODIFIED Requirements

### Requirement: The studio is a developer program outside the signed app
The project SHALL provide the guide studio as a program that a developer builds and runs from a clone. The build that signs and installs the configuration app SHALL NOT build or install the studio, and the configuration app SHALL NOT contain the studio's code, its pick script, or any part of the guide window or the guide's host that only the studio uses, such as the panel. The tests of the guide that the configuration app runs SHALL run on the build that ships in the app, and the build of the app SHALL choose its own build settings, whatever the environment it runs in sets.

#### Scenario: A signed build
- **WHEN** the configuration app is built and signed
- **THEN** the build output holds no guide studio
- **AND** the configuration app contains none of the studio's packages

#### Scenario: The panel's code
- **WHEN** the configuration app's executable is searched for the names of the panel's code, and a studio build is searched for the same names
- **THEN** the app's executable holds none of them, and the studio build holds each

#### Scenario: A build environment that asks for studio parts
- **WHEN** the configuration app is built in an environment whose Go settings ask for the studio's parts
- **THEN** the app's executable still holds none of them

#### Scenario: The app's own tests
- **WHEN** the project's tests run as the configuration app is built
- **THEN** the tests of the guide's engine, host, and window pass without any studio part compiled in

### Requirement: The studio submits nothing on the provider
The studio SHALL NOT press any page button, submit a form, or relay a next action by itself. A click that the author makes on the page outside pick mode SHALL move the page on. The one thing that the studio sends SHALL be the author's own click on **Submit for real**: one click to the very element whose click the studio held back, or the one form submission that it held back. Where the guide would relay a next action, the studio SHALL show the one element that the relay would click and whether the guide finds it exactly once.

#### Scenario: A next action
- **WHEN** the current step's fields are done and its next action is **Generate token**
- **THEN** the studio outlines the page's **Generate token** button and the panel lists it as found
- **AND** the button receives no click until the author clicks it on the page or presses **Submit for real**

### Requirement: The studio runs recipes from the clone's files and reloads them live
The studio SHALL read and run, at run time, the guides in the clone's `guides/` directory with their site profiles and the drafts in its store, and SHALL run a draft before the guide is first written. A change that the author makes in the studio SHALL apply to the running guide at once. A change of the open draft's copy in the work area, where the studio takes changes of it, or of the open guide's files on disk SHALL apply without a restart and without reloading the page. A changed file that is not a recipe SHALL leave the guide running as it was, and one that is a recipe with a failing step SHALL run its complete steps.

#### Scenario: A hand edit of the open draft
- **WHEN** the author changes a step's label in the open draft's copy in the work area with an editor and saves the file
- **THEN** the strip shows the new label without a restart and without reloading the page

#### Scenario: A broken edit
- **WHEN** another program saves the copy of the open draft as text that is not a recipe, such as half a file
- **THEN** the studio names the failure and keeps running the draft as it was

#### Scenario: A draft built from scratch
- **WHEN** the author starts a guide and answers that the page in the window is one the guide works on
- **THEN** the studio shows the step as found on the page, before anything is written to `guides/`

### Requirement: The home screen lists recipes and starts new ones
The studio SHALL open on a home screen that lists each guide with its service, version, and step count, whether it has a draft and how much of that is left, and when and in which situations it was last verified. It SHALL list each site with its captures. **Explore a site** SHALL ask for an HTTPS address and open it in the window for the author to sign in.

#### Scenario: Exploring a site
- **WHEN** the author explores `https://example.com/settings`
- **THEN** the window opens that address with the panel beside it

#### Scenario: An address that is not HTTPS
- **WHEN** the author enters `http://example.com/tokens`
- **THEN** the studio says that the address must be HTTPS and opens nothing

#### Scenario: A guide with a draft
- **WHEN** a written guide has a draft with one unverified step
- **THEN** the home screen lists the guide with its version, the date it was last verified, and one thing left

### Requirement: The studio keeps what the developer typed
The studio SHALL keep the text, choices, and rows that the author entered into a field of the panel and that no action has taken yet, across every redraw of its screen: after another action, after a refused action, and after a change of the studio's state. It SHALL forget such input once the action that takes it succeeds, and SHALL keep it in the panel's memory only. This input is apart from the guide's draft, which the studio saves to its store.

#### Scenario: A name that fails the rule
- **WHEN** the author starts a guide from a site, leaves the name as proposed, and confirms
- **THEN** the studio says that the name breaks the rule
- **AND** the name field still holds what the author entered

#### Scenario: Another section's action
- **WHEN** the author types into **Check for a value** without confirming, and changes a test value
- **THEN** the typed value is still in its field, and no file holds it

### Requirement: Pick mode keeps the click from the page and proposes a matcher
In pick mode, a click on the page SHALL select an element for the studio and SHALL NOT reach the page or follow a link. The studio SHALL choose a matcher for the element that finds exactly one element by the guide's rule, preferring its label, its accessible name, or its `name` attribute over a CSS path, and SHALL describe the choice in the page's words. Where the element's own text is the value it shows, the studio SHALL choose the element around it that holds whatever value the control shows.

#### Scenario: Picking a button
- **WHEN** the author picks the page's **Generate token** button in pick mode
- **THEN** the page does not submit
- **AND** the panel names the pick as the button Generate token

#### Scenario: A label that two controls share
- **WHEN** the author picks a control whose label text names two controls on the page
- **THEN** the studio chooses a matcher that finds one, and the panel names the pick with what tells it apart, such as the section it is in

#### Scenario: Leaving pick mode
- **WHEN** the author presses **Esc** in pick mode
- **THEN** pick mode ends with nothing selected and the next click reaches the page

#### Scenario: A container around a menu
- **WHEN** the author picks GitHub's expiry menu button, whose text is the chosen expiry and whose id the page generates on each load
- **THEN** the studio chooses the element around the menu and its date field by its own id, `#token-expiration`, which finds exactly one element

### Requirement: Pick mode asks what the element is
After a pick, the studio SHALL ask what the guide does with the element, offering what fits its kind: mark the page, type an app value, choose an option for an app value or a fixed option, check a box, press it to move on, read the new token from it, or only check that it shows. It SHALL derive the reading and the Done condition of a field that the guide fills. A fill SHALL take its value only from the app's fixed list of values, a fixed option label, or a gap of the draft.

#### Scenario: A field to fill
- **WHEN** the author picks the token name field and answers that the guide types the token name there
- **THEN** the step's fill sets that field from the app's token name, and the step is done when the page shows that name

#### Scenario: A button
- **WHEN** the author picks a button
- **THEN** the panel offers to press it to move on and does not offer to type a value

### Requirement: The studio builds the opening address
The studio SHALL offer a prefilled opening address only for a guide whose steps pass without one. The author SHALL give one example address with the provider's parameters. The studio SHALL load the page with each parameter alone and map a parameter to the one field of the guide whose shown value it changes, without a field's text leaving the page, SHALL propose what each parameter carries, an app value or the example's fixed text, for the author to confirm, and SHALL build the opening address from those. It SHALL show the opening address with the current test values and load it in the window on the author's action.

#### Scenario: An example from the provider's documentation
- **WHEN** the author gives `https://example.com/tokens/new?name=demo&expires_in=60` for a guide that fills a name and an expiry, and confirms the token name and the expiry in days as what the parameters carry
- **THEN** the opening address carries `name={tokenName}` and `expires_in={expiryDays}`, and both steps become verify steps for those fields

#### Scenario: A parameter whose value the page shows in another form
- **WHEN** the page shows a date for `expires_in=60`
- **THEN** the studio maps the parameter to the expiry field, because what the field shows changed, and asks what the parameter carries

#### Scenario: An example value that is not the test value
- **WHEN** the example has `name=demo` and the token name's test value is another name
- **THEN** the studio maps `name` to the token name field, and no message from the page holds `demo` or any field's text

#### Scenario: Two parameters with the same value
- **WHEN** the example has `contents=write` and `issues=write`
- **THEN** each is mapped to its own field, because each was loaded alone

#### Scenario: A parameter that changes nothing
- **WHEN** a parameter of the example changes what no field of the guide shows, because it sets nothing or because it sets what the page shows anyway, such as `expires_in=30` on a form that opens with 30 days
- **THEN** the opening address leaves it out, and the panel says that it could not be mapped and to try another value for it

#### Scenario: A parameter that changes two fields
- **WHEN** a parameter changes what two fields of the guide show
- **THEN** the studio maps it to neither and says so

#### Scenario: Opening with presets
- **WHEN** the opening address carries `name={tokenName}` and the author opens it from the panel
- **THEN** the window loads the form's address with `name` set to the token name's test value, and the form shows that name

### Requirement: The developer marks personal values on the page
A pick SHALL be able to mark the element's text, or a part of its text or an attribute that the author clicks, as a personal value with its kind, with or without a draft. The studio SHALL then propose a rule for the site's profile that finds that value on every page, for the author to accept. The values that the profile's rules find on a page SHALL join the session's personal values when the page loads. No personal value SHALL be written to a file, and none SHALL need to be typed before the author starts.

#### Scenario: Marking the login
- **WHEN** the author picks their login on the page, answers that it is a personal value of kind login, and captures the page
- **THEN** the capture holds `login-placeholder` where the page showed the login
- **AND** no file that the studio writes holds the login

#### Scenario: A collected login
- **WHEN** a page that the profile's rule names the login on loads in the studio
- **THEN** the personal values list the login as collected

#### Scenario: Part of a sentence
- **WHEN** the author picks the line "Signed in as LOGIN · LOGIN/dotfiles" and takes LOGIN from its parts
- **THEN** LOGIN joins the personal values, and every place on the page that shows it is scrubbed, while "/dotfiles" stays

#### Scenario: A value in an attribute only
- **WHEN** the author picks an avatar whose login is only in its alt text
- **THEN** the studio offers the alt text and its parts to take the login from

#### Scenario: A rule from a marked value
- **WHEN** the author marks their login in the page's header, and the page also holds it in a meta tag
- **THEN** the studio proposes a rule that reads the login from the meta tag on every page of the site

### Requirement: The studio refuses to write a fixture that still holds a secret or a personal value
Before it writes a capture, a draft, a status file, a run's verdicts, a reminder, a site profile, a recipe, or a fixture, the studio SHALL check it for every token form, every email address, and every personal value of the session. If any remains, it SHALL name each kind and line, SHALL write nothing of that file, and SHALL offer no way to write anyway.

#### Scenario: A token on the page
- **WHEN** the page shows a new token and its value survives the scrub in an attribute
- **THEN** the studio names a token value at its line and writes no capture of the page

#### Scenario: A personal value in a sentence
- **WHEN** the author types their login into a step's by-hand sentence
- **THEN** the studio names a personal value in the draft and does not save that sentence

### Requirement: No write replaces a file unseen
The studio SHALL NOT replace or remove a file of the repository that the author was not shown. A capture SHALL never replace a capture: a further capture of a page gets the next number, and only a later scrub of personal values changes a capture in place. Before **Write guide** writes, the studio SHALL list each file that the write adds, replaces, or removes and SHALL write only on the author's confirmation of that list as it still stands on disk.

#### Scenario: Two captures of one page
- **WHEN** the author captures the new-token form and then captures it again with its expiry menu open
- **THEN** both captures are kept, the second with the next number

#### Scenario: A file that appears before the write
- **WHEN** a fixture of the same name appears on disk after the list was shown and before the author confirms
- **THEN** the studio writes nothing and shows the list again

### Requirement: The values the app fills in apply to the open page
The panel SHALL show the test values for the app values that the open guide uses, and no other, each with the configuration app's default, and each gap with its stand-in. A change of a test value SHALL apply to the page in the window without a navigation. The studio SHALL name each preset whose value, with the current test values, none of its field's options has.

#### Scenario: A guide that fills two values
- **WHEN** the open guide fills only a token name and an expiry
- **THEN** the panel shows those two test values and no permission level

#### Scenario: A Done condition on repositories
- **WHEN** the review guide shows its repository step and the author sets the repositories to ones that the page lists
- **THEN** the step's Done condition holds and the strip moves to the next step without reloading the page

#### Scenario: An expiry that no option has
- **WHEN** the expiry field's options are 7, 30, 90, and 366 days and the author sets the expiry to 1 day
- **THEN** the studio says that `expires_in=1` is none of the field's options and that the guide cannot choose or confirm it

## REMOVED Requirements

### Requirement: A hand edit never drops unsaved work
**Reason**: The studio holds no unsaved work. Each change is saved to the draft as it is made, and a change of the draft's file by another program applies at once.
**Migration**: None. "A draft is kept outside the recipe directory as it is made" and "A draft that another program writes is run and reported" replace it.

### Requirement: New recipe proposes a name from the starting address
**Reason**: Work starts from a site, with no name. A name is proposed when a guide is started from the site's pages.
**Migration**: Use **Explore a site**, then start a guide. "The studio captures a site's pages without a recipe" covers the proposed name.

### Requirement: The developer edits steps while the recipe runs
**Reason**: A count per matcher did not tell a step on another page from a broken one, and it showed matchers, not the page's words.
**Migration**: "The panel reports the current page in the page's words", "A step on another page is told apart from a broken step", and "A repair re-points one part and keeps what it means" replace it. Steps are still added, removed, and reordered, in the panel's flow.

### Requirement: Pick mode answers for a provider's own controls
**Reason**: A date behind a menu choice, a fill that prepares another, an action offered only after a fill, and what the page adds are constructs that few guides need, and their answers crowded every pick.
**Migration**: Write them in the draft's file. "The panel shows and verifies what it does not edit" covers how the panel shows them.

### Requirement: A recipe on a site that the studio knows starts with its scrub rules
**Reason**: The rules were copied into each recipe of a site, and a site's interruptions had no shared place at all.
**Migration**: "A site's guides share one site profile" replaces it. GitHub's rules move from the studio's own file into GitHub's profile.

### Requirement: The strip names the studio's next action
**Reason**: The strip pointed into a second window. With the panel beside the page, the strip shows what the guide's user sees, and the panel names the next action.
**Migration**: "The panel names the next action and what is left" replaces it.

### Requirement: A step is saved only when it is complete and exact
**Reason**: Saving one step at a time into `guides/`, each with its own save and write, is replaced by a draft that is verified per step and written once.
**Migration**: "A step is verified on its live page" and "A guide is written once, when every step is verified" replace it.

### Requirement: Each saved step saves a scrubbed fixture
**Reason**: A fixture is now the capture taken when its step was verified, written with the guide.
**Migration**: "A step is verified on its live page" and "A guide is written once, when every step is verified" replace it. The scrub, its report, and the manifest's fields are as before.

### Requirement: The studio saves scrubbed snapshots of any page
**Reason**: A snapshot needed an open recipe and stood outside any order.
**Migration**: "The studio captures a site's pages without a recipe" replaces it. Snapshots under `.studio-snapshots/` are not carried over; capture the pages again.

### Requirement: Snapshots stay out of the repository
**Reason**: The work area replaces the snapshot directory.
**Migration**: "The work area stays out of the repository" replaces it.

### Requirement: A page state can be saved before the first step
**Reason**: A draft may be incomplete, so an interruption that comes before the first step needs no holding in memory.
**Migration**: None. "The panel asks what an unknown page is" covers a sign-in page that comes first.

### Requirement: The studio edits scrub rules and a next action's condition
**Reason**: A scrub rule is proposed from a marked value, and a next action's condition is one of the constructs that stay in the draft's file.
**Migration**: Mark the value on the page, or write the rule or the condition in the draft's or the profile's file.
