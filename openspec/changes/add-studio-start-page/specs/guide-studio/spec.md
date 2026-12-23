## ADDED Requirements

### Requirement: A play starts at the opening address
**Play** and **Play again** SHALL load the address at which the open draft or guide opens, in the open session, and the play SHALL then expect the guide's first step. They SHALL send nothing else to the page. What the guide read on the page before the load SHALL NOT count in the play.

#### Scenario: Play again from another page
- **WHEN** the author is signed in on the site's settings page during a play and presses **Play again**
- **THEN** the window loads the opening address, the session is still signed in, and the play expects the first step

#### Scenario: Play on a later page
- **WHEN** the page shows the guide's second step and the author presses **Play**
- **THEN** the window loads the opening address, and the play expects the first step and names no step as passed or passed over

#### Scenario: A guide that opens at its site root
- **WHEN** the opening address of the open draft fails the check, its steps run, and the author presses **Play**
- **THEN** the window loads the draft's site root, and the play expects the first step

#### Scenario: The load fails
- **WHEN** the author presses **Play** and the opening address cannot be reached
- **THEN** the page stays and the play expects the first step
- **AND** on a page without a step the strip says that the token page didn't open

### Requirement: The strip opens the page of the step that comes next
In the studio, the strip SHALL offer **Open the token page** by the token guide's rules (requirement "The strip opens the token page"). During a play, the next step SHALL be the one that the play expects. When the recipe has no opening address that passes the check, the strip SHALL offer no page and SHALL say what to look for. The left column SHALL NOT repeat the offer or tell the author to go to a page whose address the recipe holds.

#### Scenario: A page in between
- **WHEN** a play expects the token form's first step, the guide has seen that step on the form, and the author is on the site's settings page, off the routes
- **THEN** the strip names that step and offers **Open the token page**, and pressing it loads the opening address, where the panel lists the step's parts
- **AND** before the press, the panel says that the step is on another page, and neither repeats the button nor tells the author to go on

#### Scenario: A draft whose first marker is broken
- **WHEN** a play expects the first step, whose marker finds nothing on the form, and the author goes from the form to the site's settings page
- **THEN** the strip says to do a sign-in first if the page asks for one, and offers **Open the token page** as a link

#### Scenario: A play that is ahead of the page
- **WHEN** a one-page form's play expects the third step, the page at the opening address showed that step's marker, and the author goes back in the guide and then to the settings page
- **THEN** the strip names the third step, as the panel does, and pressing the button keeps the play's progress

#### Scenario: A repair on another page
- **WHEN** the author takes in a file that changes the second step's marker, while the play expects that step and the settings page is in the window
- **THEN** the strip offers no page for that step until the guide has found the new marker on the page at the opening address

#### Scenario: A draft without an opening address
- **WHEN** the author plays a draft that has no opening address, or one that fails the check, and is on a page that shows no step
- **THEN** the strip names the next step and the fields to look for, and offers no button and no link

### Requirement: A sign-in on the way to the opening address is part of the walk
When the site answers the opening address with a sign-in, at that address or another, the play SHALL keep the step that it expects. The strip SHALL say to do a sign-in first, before it offers the token page. The panel SHALL offer selection at that address only for the case that the author has signed in and is on the right page. When a page then shows the step, the play SHALL go on with it.

#### Scenario: Signed out
- **WHEN** the author opens a draft, signed out, and presses **Play**, and the site redirects the opening address to a sign-in page that the recipe does not name
- **THEN** the panel names the expected first step, the strip says to sign in first and then offers **Open the token page** as a link, and nothing reads as a failure

#### Scenario: The site returns to the form
- **WHEN** the author signs in and the site returns to the opening address
- **THEN** the panel lists the first step's parts, with no other action of the author

#### Scenario: The site goes somewhere else
- **WHEN** the author signs in and the site shows its start page instead
- **THEN** the link in the strip loads the opening address in the signed-in session

#### Scenario: A sign-in at the opening address itself
- **WHEN** the site answers the opening address with a page to confirm the sign-in, without a redirect
- **THEN** the strip says to do that first and offers no page, and the panel's selection advice applies after sign-in

#### Scenario: A missing or ambiguous step on the form after a visit
- **WHEN** the guide has seen a step at the opening address and cannot find the expected step there now, or cannot choose it from multiple matches
- **THEN** the strip names the step and directs the author to repair it in the panel if the panel offers selection there
- **AND** otherwise the strip shows the step's by-hand sentence, if it has one

#### Scenario: An identity provider's page
- **WHEN** the sign-in goes through a page on another origin
- **THEN** the strip says that the guide does nothing on this site and that a sign-in comes first, and the panel says that the guide reads nothing there

### Requirement: The address bar follows the page
Apart from text that the author types, the address bar SHALL show only the address of the page's own document, and SHALL follow each load and each change of that address within the page. While a load runs, the bar SHALL say so and keep the address of the document that is still shown. Before the first document, it SHALL show the address that the studio asked for. After a load that fails, it SHALL say that the address did not open.

#### Scenario: A link
- **WHEN** the author clicks a link on the page and the next page takes a while
- **THEN** the bar shows **Loading…** beside the address of the page still in view, and shows the next page's address once that page is there

#### Scenario: A redirect
- **WHEN** the opening address redirects to the site's sign-in page
- **THEN** the bar shows the sign-in page's address, and no message

#### Scenario: A change within the page
- **WHEN** the page changes its address without a load, as a script or a link to a part of the page does
- **THEN** the bar shows the new address

#### Scenario: A load that fails
- **WHEN** the author follows a link to a host that does not answer
- **THEN** the page stays, the bar shows that page's address, and says that the address did not open and that the page is the one from before

#### Scenario: Every region while a page is on its way
- **WHEN** a load to another site has not finished
- **THEN** the bar says **Loading…**, and the guide and the panel say that the page is being read, and neither describes the page to come

#### Scenario: A load that another replaces
- **WHEN** a load has not finished and the author starts another
- **THEN** the bar reports no failure for the first

#### Scenario: The first load fails
- **WHEN** the author opens a draft without a network connection
- **THEN** the bar shows the address that did not open and says to press Return to try again
- **AND** the strip says that the page didn't open, and the panel says that no page has loaded yet

#### Scenario: An address with a login in it
- **WHEN** the page's address holds the author's login
- **THEN** the bar shows the address as it is, and no file, no log, and nothing in the left column holds it

### Requirement: An address typed into the bar loads in the page
An HTTPS address that the author types into the bar SHALL load in the page on Return, and SHALL change neither the play's progress nor the draft. An address without a scheme SHALL load with `https://` in front of it. Other text SHALL load nothing, and the bar SHALL keep it and say that the studio opens only HTTPS addresses. The bar SHALL keep an address that is loading until a document or a failure answers it. Text that the author leaves without Return SHALL give way to the page's address.

#### Scenario: A typed address
- **WHEN** the author types `https://example.com/settings` into the bar and presses Return
- **THEN** the page loads that address

#### Scenario: An address that is not HTTPS
- **WHEN** the author types `http://example.com/` into the bar and presses Return
- **THEN** the page does not change, the bar says that the studio opens only HTTPS addresses, and the typed text stays for the author to correct

#### Scenario: An address without a scheme
- **WHEN** the author types `example.com/settings` into the bar and presses Return
- **THEN** the page loads `https://example.com/settings`, and the bar shows that address

#### Scenario: A host with a port
- **WHEN** the author types `example.com:8443/settings` into the bar and presses Return
- **THEN** the page loads `https://example.com:8443/settings`

#### Scenario: Typing during a load
- **WHEN** the author is typing in the bar and the page goes to another address without taking the keyboard
- **THEN** the typed text stays

#### Scenario: Leaving the bar
- **WHEN** the author types into the bar and presses **Esc**, or clicks elsewhere
- **THEN** the bar shows the page's address again, and nothing loads

#### Scenario: A typed address during a play
- **WHEN** a play expects the second step and the author types the address of the site's settings page
- **THEN** the play still expects the second step, and the first keeps **passed earlier**

### Requirement: The address bar is separate from the page
The address bar SHALL be part of the studio's window only, compiled only into the studio's build. It SHALL NOT be in the document of the provider's page, and the page SHALL have no handle on it: no message handler, no function, and no object of the studio. The bar SHALL hand no address to a file, a log, or the left column.

#### Scenario: A script of the page looks for the bar
- **WHEN** a script of the provider's page searches its own document and its global objects while the bar shows an address
- **THEN** it finds no element, handler, function, or value of the bar

#### Scenario: The configuration app
- **WHEN** the configuration app opens its guide window
- **THEN** the window shows no address bar

### Requirement: The author's own loads open one address each
**Play**, **Play again**, the strip's **Open the token page**, and an address typed into the bar are the author's own loads. Each SHALL load one address in the open session and send nothing else to the page: no click, no field's value, and no submission. The studio SHALL start no other load after the one that opens the draft, the guide, or the site.

#### Scenario: A step passes
- **WHEN** the page shows the expected step as done and the next step is on another page
- **THEN** the studio loads nothing until the author clicks on the page or starts a load

#### Scenario: A file taken in
- **WHEN** the author takes in a file with another opening address during a play
- **THEN** the page stays, and the next **Play again** loads the new opening address

## MODIFIED Requirements

### Requirement: The home screen lists recipes and starts new ones
With nothing open, Home SHALL list `guides/` guides by service, version, and step count; stored drafts by site and step count; and sites with guides, drafts, or captures, with capture counts. Home SHALL count recipe failures and list non-recipes by name as such. **Explore a site** SHALL ask only for an HTTPS address and open it on the right for sign-in. The left column SHALL propose a name from the site and start a draft with the confirmed name on the open page.

#### Scenario: Exploring a site
- **WHEN** the author explores `https://example.com/settings`
- **THEN** the right side loads that address, and the left column shows that `example.com` is being explored
- **AND** the left column proposes the name `example-` for the author to finish

#### Scenario: Exploring an address without a scheme
- **WHEN** the author explores `example.com/settings`
- **THEN** the right side loads `https://example.com/settings`, and the left column shows that `example.com` is being explored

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

### Requirement: The author opens a draft or a guide
At most one draft, `guides/` recipe, or site SHALL be open. The right side SHALL load a draft or a guide at its opening address with test values, or at its site root if it has none or that address fails the check. The left column SHALL show the recipe's title and site and put states and ordered step labels on **Recipe**. Its only step edit SHALL be a repair by selecting on the page. A draft SHALL change only on **Take in** or a repair.

#### Scenario: Opening a new draft
- **WHEN** the author opens the draft `example-new-token` of the site `example.com`, which **Explore a site** started and which has no opening address
- **THEN** the right side loads `https://example.com/`, and the left column shows `example-new-token`, the site `example.com`, and that the draft has no steps yet

#### Scenario: A draft with an opening address
- **WHEN** the author takes in a file whose opening address is `https://example.com/settings/tokens/new`, goes back to Home, and opens the draft
- **THEN** the right side loads `https://example.com/settings/tokens/new`

#### Scenario: A draft whose opening address has preset fields
- **WHEN** the author opens a draft whose opening address holds the token name in its query
- **THEN** the right side loads that address with the test token name

#### Scenario: A draft with an opening address and no steps
- **WHEN** the author opens a draft that has no steps yet and whose opening address holds the token name in its query
- **THEN** the right side loads that address with the test token name

#### Scenario: A draft whose opening address fails the check
- **WHEN** the author opens a draft whose opening address is on none of its routes
- **THEN** the right side loads the draft's site root, and the left column lists the opening address in what is left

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

### Requirement: The provider's page and the studio's panel share one window
The studio SHALL show its controls in a fixed-width left column. While something is open, the right side SHALL show an address bar, the guide's strip, and the provider's page, from top to bottom. Each result, question, and refusal of the left column SHALL show there, beside its action, while the page stays in view. The left column SHALL NOT show the page's address. Going back to Home SHALL clear the right side and show Home. The provider's page SHALL NOT be able to call any action of the studio.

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
- **THEN** the bar above the page shows that address, and the left column does not

#### Scenario: A resized window
- **WHEN** the author makes the window wider or narrower, with something open or nothing open
- **THEN** the left column keeps its width, and the right side, its address bar included, takes the change

#### Scenario: A draft without steps
- **WHEN** the author opens a draft that has no steps, and the right side shows a page of the draft's site
- **THEN** the strip says that the guide has no steps yet and names no action of the studio

#### Scenario: Going back to Home
- **WHEN** a draft is open and the author presses **Back to Home** in the left column, or ⌘W
- **THEN** the right side shows no page and no address bar and says that nothing is open, the left column shows the home screen, and the studio stays open

#### Scenario: Quitting
- **WHEN** the author presses the window's close button or ⌘Q, with a draft open or nothing open
- **THEN** the studio quits

#### Scenario: The page closes itself
- **WHEN** the open guide closes itself, as it does when its strip says that the token was copied by hand
- **THEN** the right side says that nothing is open, and the left column shows the home screen

### Requirement: A play names the step it expects
The panel SHALL name the expected step and mark steps in the outline as **passed earlier**, **passed over**, or **expected**. If the guide shows the expected step, the panel SHALL list its parts. Off the routes, it SHALL say that the step is on another page. Where the guide cannot find the expected step on its routes, the panel SHALL offer **Select on page** when that step can be repaired there. No saved page SHALL determine which step is expected or missing.

#### Scenario: A page in between
- **WHEN** a play expects the token form's first step and the author passes through the site's settings page outside the recipe's routes
- **THEN** the panel names the expected step and says that it is on another page, without visible failure or repair text, and the strip offers the token page

#### Scenario: A wizard's second page
- **WHEN** a play has seen a wizard's first step pass and the author clicks the page's Next
- **THEN** the panel expects the second step and lists its parts where the guide shows it

#### Scenario: The page where the guide starts
- **WHEN** the page at the opening address is there, and the marker of the expected first step, “Fine-grained token form”, finds nothing on it
- **THEN** the panel says that the guide can't find “Fine-grained token form” on this page, says to select the step if this is the right page, and offers **Select on page**

#### Scenario: A page after the form was sent
- **WHEN** the author has sent the form, the play expects **Generate token**, and the page that follows is on the routes and matches no marker
- **THEN** the panel says that the form may have been sent after **Generate token**, the last step on the form, and offers **Select on page** for the step after it

#### Scenario: A form sent with a field open
- **WHEN** the author sends the one-page form while the play still expects its permissions step, and the page that follows is on the routes and matches no marker
- **THEN** the panel offers **Select on page** for the token step, which was not on the form, and for no step that was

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
- **THEN** the disclosure starts closed and the panel says that the step is on another page
- **AND** opening the disclosure shows the route diagnosis and match count but no selection

### Requirement: The studio keeps what the developer typed
The studio SHALL keep the text, choices, and rows that the author entered into a field of the left column and that no action has taken yet, across every redraw of its screen: after another action, after a refused action, after a change of the studio's state, and after something is opened and closed. It SHALL forget such input once the action that takes it succeeds, and SHALL keep it in the interface's memory only, apart from the draft in the store.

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
- **THEN** during a play, the panel names the expected step and offers **Select on page** if this is the step's page and a repair is allowed

#### Scenario: A page off the guide's routes
- **WHEN** no play is active and the window shows a page of the guide's site that none of its routes matches
- **THEN** the panel offers **Play** without showing route failure or repair advice, and the strip offers the token page when it knows where the next step is

#### Scenario: A page on its way to another site
- **WHEN** a load to another origin has begun and the old page is still in view
- **THEN** the panel says that it reads the page, and does not yet say that the page is on another site

#### Scenario: A page on another origin
- **WHEN** the window shows a page on another origin, such as an account sign-in redirect
- **THEN** the panel says that the guide reads nothing on this site, without showing a failure or repair advice

#### Scenario: An interruption
- **WHEN** the page shows the guide's sign-in interruption
- **THEN** the strip names the sign-in state
- **AND** the panel explains that **Play** loads the opening page, or, during a play, says the play keeps its place during the sign-in; it shows no marker diagnosis or failure

### Requirement: The panel's report holds no value of the page's fields
No text field's value, no token, and no address of the current page SHALL reach the panel. A name that the panel takes from the page SHALL be scrubbed in the page and checked with the session's personal values before it reaches the panel, and a name with a finding SHALL be hidden. Nothing of the report SHALL be written to a file.

#### Scenario: A text field's value
- **WHEN** the token name field holds a name other than the one that the guide wants
- **THEN** the panel says that the field is blank or holds a different value, and does not show the field's text

#### Scenario: The token field
- **WHEN** the page shows the step that holds the new token
- **THEN** the panel lists the token field with its count and says that the studio reads no token, and nothing of the field's text or name reaches the panel

#### Scenario: A name that holds a personal value
- **WHEN** a button's text holds the login that the author marked
- **THEN** the panel shows that button's name hidden

#### Scenario: The page's address
- **WHEN** the page's address holds the login that the author marked
- **THEN** nothing that the panel receives holds the address or a part of it

### Requirement: The scaffold submits nothing on the provider
The studio SHALL NOT relay a next action, press a submitting control, or submit a form. **Fill this step** MAY press menu buttons, choices, and other non-submitting controls to set fields. Only the developer's click on the page, outside marking and selection, and the developer's own loads SHALL move the page on. Where the guide would relay a next action, the studio SHALL outline its target and say how many match. Inspection and selection SHALL NOT click or change controls.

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

#### Scenario: Play again on a form
- **WHEN** the token form shows a filled name and the author presses **Play again**
- **THEN** the window loads the opening address, and the form receives no click and no submission
