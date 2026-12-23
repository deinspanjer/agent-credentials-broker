## Purpose

Defines how the configuration app guides the user through a provider's token pages, to create a token or review an existing one, what it may do on those pages, and how a new token reaches the store.

## ADDED Requirements

### Requirement: The guide shows the provider's own page under a strip
The guide SHALL open a window that shows the provider's token page and, above it, a strip. The window's title SHALL name the host of the page that is loaded. The strip SHALL show the current step's number and name, its status, and one button in a fixed place. The app's step list SHALL mark each step as done, current, or open, with the values the guide will set.

#### Scenario: The guide opens
- **WHEN** the user sets a token name and an expiry and opens the new-token guide
- **THEN** a window shows GitHub's page with the name, the expiry, and the permissions preset
- **AND** the step list marks **Name and expiry** and **Permissions** as done, and the strip shows **Repository access** with **Fill this step**

#### Scenario: A step is done
- **WHEN** the page shows the name and the expiry as set
- **THEN** the step list marks **Name and expiry** as done and the strip shows the next step

### Requirement: One recipe file drives every part of a guide
Each guide SHALL be defined once, as a recipe file in the repository: an ordered list of steps for one provider and one kind of credential. A step SHALL state how it is recognized, what is read, what a fill sets and from which app value, when it is done, the page's next action, and the by-hand sentence. A one-page form and a wizard SHALL use the same recipe format, and the page script, the host's checks, the strip, and the step list SHALL follow the recipe.

#### Scenario: A step is renamed
- **WHEN** a step's label changes in the guide's recipe file and the app is rebuilt
- **THEN** the strip and the app's step list both show the new label

#### Scenario: A reply for the wrong step
- **WHEN** the page returns a field that the recipe does not allow in the current step
- **THEN** the host discards the reply and the strip treats the page as not matching

### Requirement: A step without a fill can stay open while the page shows it
A step without a fill MAY have no Done condition. Such a step SHALL stay open while the page shows it, offering its next action or saying what to do by hand. A step that the recipe marks as an instruction SHALL also offer **Next**, and **Next** SHALL count that step as done until the page loads again, so that the guide offers the step after it on the same page.

#### Scenario: A step that the user finishes by hand
- **WHEN** the review guide shows GitHub's list of tokens, whose step has no fill and no Done condition
- **THEN** the strip shows that step and its by-hand sentence until the user opens a token

#### Scenario: An instruction on a one-page form
- **WHEN** a one-page form shows an instruction step and, after it, a step with a field to fill, and the user follows the instruction and presses **Next**
- **THEN** the strip offers the step with the field, on the same page

### Requirement: Recipes are checked at build and embedded in the app
Every recipe file SHALL pass the recipe check at build and test time, which accepts a fill only with a value that the host provides or a fixed option label, and a build SHALL NOT produce the configuration app when a recipe fails it. The configuration app SHALL run only the recipes embedded in it at build time and SHALL NOT read a recipe from disk or any other source at run time. A new or changed recipe SHALL reach the app only through a new build.

#### Scenario: A recipe without a by-hand sentence
- **WHEN** a recipe file has a step with no by-hand sentence and the app is built
- **THEN** the build fails and names the step's place in the recipe
- **AND** no configuration app is built

#### Scenario: A recipe file changed after the build
- **WHEN** the app is built, and then a recipe file in the repository or beside the app changes a step's label
- **THEN** the app's guide still shows the label it was built with

#### Scenario: A recipe that names an unknown app value
- **WHEN** a recipe's fill names a value that the app does not provide
- **THEN** the recipe check fails and names the fill's place in the recipe

### Requirement: The current step is read from the page
The guide SHALL decide the current step from what the page shows, and SHALL NOT assume it from the last action, with one exception: an instruction step that the user marked done with **Next** SHALL stay done until the page loads again. A step that the user completes on the page SHALL count as done. A sign-in page, a password confirmation, and any page other than the guide's pages SHALL be shown as states of their own, in which the strip offers no fill.

#### Scenario: The user sets a field by hand
- **WHEN** the user types the token name on the page and sets the expiry there
- **THEN** the strip moves to the next step without a fill

#### Scenario: An instruction step after the page loads again
- **WHEN** the user pressed **Next** on an instruction step and the page then loads again and still shows that step
- **THEN** the strip shows the instruction step as current again, with its by-hand sentence and **Next**

#### Scenario: A wizard's next page
- **WHEN** the user finishes a wizard's first page and the provider shows its second page
- **THEN** the strip shows the second page's step, and the step list marks the first page's step as done

#### Scenario: The provider asks for a sign-in
- **WHEN** the page shows a sign-in form
- **THEN** the strip says to sign in on the page and offers no fill

#### Scenario: The user goes elsewhere
- **WHEN** the user follows a link from an unfinished token form to the provider's settings, and the next step is on the opening page
- **THEN** the strip names the next step, offers **Open the token page**, and offers no fill

#### Scenario: The page shows none of the guide's steps
- **WHEN** a page within the guide's routes shows neither a step nor an interruption
- **THEN** the strip says it cannot find the next step and does not claim completion
- **AND** offers navigation or tells the user when to stay as specified below

#### Scenario: The page shows only completed steps
- **WHEN** the page shows a completed step and no current step
- **THEN** the strip says every step is done only if the guide has observed every step done
- **AND** if it has reached the done last step without seeing an earlier step pass, the strip says only that the last step is done
- **AND** if a later step is open, the strip names the completed step and the next open step and says to continue on the page

### Requirement: The strip's one button follows the step
The button SHALL offer **Fill this step** for open fields, **Stop** during a fill, **Retry** after a stop that needs recovery, **Next** on an instruction, or the page's exact next-action label after the fields are set. A page action SHALL relay one click, except **Use this token**, which reads the token once. Before relaying a submit, the strip SHALL compare the page's values with the app's. Where the opening address is offered as a button, it SHALL read **Open the token page**.

#### Scenario: Generate
- **WHEN** every field matches and the user presses **Generate token** in the strip
- **THEN** the page's **Generate token** button receives one click

#### Scenario: A difference before generating
- **WHEN** the expiry on the page differs from the expiry set in the app
- **THEN** the strip shows the difference before the user presses **Generate token**

#### Scenario: The same place
- **WHEN** a fill of the permissions step ends
- **THEN** the button in the same place reads **Generate token**

### Requirement: The strip opens the token page
When the page shows no step of the guide and the next step is on the page at the guide's opening address, the strip SHALL offer **Open the token page**, which loads that address in the guide's session and sends nothing else to the page. That holds for the first step, and for a step that the guide has found there. For any other step, the strip SHALL name it and, unless a form may have been sent, what to look for. It SHALL NOT only send the user to a page whose address the guide holds.

#### Scenario: The settings page
- **WHEN** the token form was open with a field still to set, and the user follows a link to the provider's settings
- **THEN** the strip names the next step and its button reads **Open the token page**
- **AND** pressing it loads the form, still signed in, and the page receives no click

#### Scenario: A wizard's second page
- **WHEN** the user goes to the settings page from a wizard's second page, which has a field still to set and is not at the opening address
- **THEN** the strip names that step and the fields to look for, and offers no page

#### Scenario: The page is already there before sign-in
- **WHEN** the page at the opening address shows none of the guide's steps and the guide has not seen a step there since it last loaded that address
- **THEN** the strip says so, says to do a sign-in first if the page asks for one, and does not offer to open it

#### Scenario: A step cannot be found on the page after a visit
- **WHEN** the guide has seen a step at the opening address and cannot find the next step there now, or cannot choose it from multiple matches
- **THEN** the strip names the step and shows its by-hand sentence, if it has one, without offering the page again

#### Scenario: The token page does not open
- **WHEN** the user presses **Open the token page** without a network connection
- **THEN** the page that was there stays, and the strip says that the token page didn't open and offers it again in the same way, as a button or as a link

### Requirement: The strip never hurries the user off a page that may matter
Where the user may have to finish something on the page, the strip SHALL first say when to stay, and SHALL offer **Open the token page** only as a link under that sentence, never in its button's place: before the guide saw a step on the token page since it last loaded it, on another site, and after a form may have been sent. A sent form is one that was submitted or relayed, had no field open or a stopped fill, or is followed by a page of the guide's routes.

#### Scenario: A sign-in that the guide does not name
- **WHEN** the provider answers the opening address with a page to confirm the sign-in that the recipe does not name
- **THEN** the strip says to do that first, and offers the link after it

#### Scenario: A page after Generate token
- **WHEN** the user presses **Generate token** in the strip, and a page follows that the guide does not know, such as a changed page that shows the token once
- **THEN** the strip says to stay on the page if it shows the new token or asks to confirm something
- **AND** a second press in the same place of the strip does nothing

#### Scenario: A form sent by hand with other values
- **WHEN** the user changes a field, presses the page's own **Generate token**, and a page follows that the guide does not know
- **THEN** the strip says to stay on the page if it shows the new token, and offers the token page only as a link

#### Scenario: A page left too early
- **WHEN** the user leaves the page with the new token before pressing **Use this token**, and is on the provider's settings page
- **THEN** the strip offers the token page as a link, to start again with a new form

#### Scenario: A named sign-in page
- **WHEN** the page shows the sign-in form that the recipe names
- **THEN** the strip says to sign in on the page, and offers neither the button nor the link

### Requirement: Next on an instruction step sends nothing to the page
Pressing **Next** on an instruction step SHALL send nothing to the page and SHALL only count the step as done until the page loads again. A page's own next action that has the label Next SHALL still be relayed as any other next action.

#### Scenario: Next on an instruction step
- **WHEN** the strip shows an instruction step and the user presses **Next**
- **THEN** no control on the page receives a click, and the step list marks the instruction step as done

#### Scenario: A wizard's own Next
- **WHEN** a wizard step's next action is the page's link labelled Next and the user presses **Next** in the strip
- **THEN** the page's link receives one click

### Requirement: A fill sets values and never moves the page on
**Fill this step** SHALL set only the fields of the current step, with the values that the user set in the app. The values SHALL come from the host, and the strip SHALL NOT be able to choose what is typed into the page. A fill SHALL NOT press a button that submits the form, creates, regenerates, copies, or revokes a credential, or goes to another step. **Stop** SHALL send no further action.

#### Scenario: Filling permissions
- **WHEN** three permissions differ from the app's values and the user presses **Fill this step** on the permissions step
- **THEN** each permission is set to its level, one at a time, with a count of how many are set
- **AND** the page's **Generate token** button is not pressed

#### Scenario: Stop
- **WHEN** the user presses **Stop** while the second of three permissions is being set
- **THEN** the third permission is not touched

### Requirement: A step acts only on exactly one match
A fill or a relayed click SHALL act only when the page shows exactly one control that matches the step's recipe, in the state the recipe expects. While a modal dialog is open, only the controls inside it SHALL count, as they are the only ones the user can reach. With no match, more than one match, a disabled control, or a page that changed during the action, the step SHALL stop and SHALL NOT try a looser match.

#### Scenario: The page changed
- **WHEN** the page shows two controls that match a step's field
- **THEN** the fill stops and sets neither

#### Scenario: A dialog repeats a button
- **WHEN** the page's **Generate token** opens a modal dialog that has a **Generate token** button of its own
- **THEN** the guide's matcher for **Generate token** finds only the dialog's button, and the step of the dialog relays its click

### Requirement: A fill chooses in the provider's own menus
A fill that chooses an option SHALL also choose in a menu or list that a button opens, and SHALL NOT click a choice that is already chosen, which in a list of several choices would unchoose it. A reading of a choice SHALL also read the choice that such a button shows.

#### Scenario: A permission level in a menu
- **WHEN** a permission's row shows Read-only in its level menu and the app wants read and write
- **THEN** **Fill this step** opens the row's menu and chooses **Read and write**, and the permission reads as write

#### Scenario: A permission that the form does not list
- **WHEN** the form opened without presets lists no Issues permission
- **THEN** **Fill this step** chooses **Issues** under **Add permissions**, closes the list, and sets the new row's level
- **AND** for a permission that the form lists, it opens **Add permissions** and chooses nothing

### Requirement: A fill types a date behind the option that shows it
A fill of a date SHALL type it into the date field that its control shows, choosing first, when the control shows no date field, the option that shows one. A reading of a date SHALL read the date field that its control shows, or else the first date in its text.

#### Scenario: A custom expiry
- **WHEN** GitHub's form shows its expiry menu at 30 days and the app's expiry is 45 days
- **THEN** **Fill this step** chooses **Custom** in the menu and types the date 45 days ahead into the date field, and the expiry reads as that date

### Requirement: A stopped fill explains why and how to continue
While fields are still open after a fill stops, the strip SHALL explain why, name the affected field or choice, and count the fields it set out of those open at the start. It SHALL offer **Retry** and say to set the open fields on the page in place of the whole step's by-hand sentence. The step list SHALL mark the stopped step and name the fields still open.

#### Scenario: A permission cannot be set
- **WHEN** a fill sets the first permission and stops on the second
- **THEN** the strip counts the first permission, explains why it stopped on the second, says to set the open permissions on the page, and offers **Retry**
- **AND** the step list names the permissions that are still open

#### Scenario: Retry after a fix
- **WHEN** the user sets the second permission by hand and presses **Retry**
- **THEN** the failure for the second permission disappears when the page shows it set, and the fill sets only the third permission

#### Scenario: The studio can repair the control
- **WHEN** a fill in the studio stops for a cause that pointing at the right control can repair
- **THEN** the strip tells the author to repair it in the panel and shows a quiet **Retry**
- **AND** the panel can read which field was missing and why the fill stopped

#### Scenario: The user stops a fill
- **WHEN** the user presses **Stop** and some fields remain open
- **THEN** the strip says the user stopped the guide, with how many fields it set or that it set none

#### Scenario: A next action cannot be pressed
- **WHEN** the guide cannot press the step's next action
- **THEN** the strip names the action it could not press, shows the step's by-hand sentence, and offers **Retry**

### Requirement: The guide confirms a fill from the page
The guide SHALL only count a field as set when the page shows the value after the fill. If the page does not show the value, the fill SHALL stop. A fill that prepares a control for a later fill may wait for that later fill to set the value.

#### Scenario: The page does not keep the value
- **WHEN** the guide sets an expiry and the next read still does not show that value
- **THEN** the strip offers **Retry**, names the expiry as still open, and does not count it as set

### Requirement: The token is read once, on the user's click, and never shown
The guide SHALL read a new token only when the page shows it and the user presses **Use this token**, and SHALL read that one field once into the app's memory. Every other reading of the page SHALL return states, counts, and dates, and never the text of a field. The host SHALL accept the value only if it has the provider's token form.

#### Scenario: A reading before the token step
- **WHEN** the strip reads the page during the name and expiry step
- **THEN** the reply says whether the name is filled and gives the expiry date
- **AND** the reply holds no text of any field

#### Scenario: The token cannot be read
- **WHEN** the user presses **Use this token** and the page does not show exactly one token field
- **THEN** the strip says to press Copy on the page and then **I copied it myself**
- **AND** the app then offers a field to enter the token

#### Scenario: A value that is not a token
- **WHEN** the field's value does not have the provider's token form
- **THEN** the host holds nothing and the strip reports that the token could not be read

### Requirement: Only the host holds the token
The host SHALL hold the token in a type that cannot be printed or serialized. The strip and the app's interface SHALL learn only that a token is held. The token SHALL NOT be placed on the clipboard, in a log, or in a file.

#### Scenario: Use this token
- **WHEN** the page shows the new token and the user presses **Use this token**
- **THEN** the strip shows that a token is held
- **AND** no view of the app receives the token's text

#### Scenario: The clipboard
- **WHEN** the user presses **Use this token** with other text on the clipboard
- **THEN** the clipboard still holds that other text

### Requirement: Each guide runs in a session that ends with it
The page SHALL use a non-persistent web data store of its own: its cookies and storage SHALL be separate from the app's other views and from the user's browser, SHALL NOT be written to disk, and SHALL end when the guide window closes.

#### Scenario: The user's browser is signed in
- **WHEN** the user's browser is signed in to the provider and the guide opens
- **THEN** the page asks for a sign-in

#### Scenario: A second run
- **WHEN** the user signed in during one guide, closed it, and opens a guide again
- **THEN** the page asks for a sign-in

### Requirement: The guide acts only on the provider's token pages
The guide SHALL run its page script only when the page's address has the exact origin and a route of the guide's recipe, checked by the host before the script runs and again inside the page. The page SHALL be able to load only HTTPS addresses. The page SHALL NOT be able to call any command of the app, and the strip SHALL be able to call only the guide's commands. A navigation SHALL cancel any action in flight.

#### Scenario: A federated sign-in
- **WHEN** the provider sends the user to an identity provider on another HTTPS origin
- **THEN** the page loads it and the guide runs no script there

#### Scenario: A navigation during a fill
- **WHEN** the page navigates while a fill's action is in flight
- **THEN** the action's result is discarded and the fill stops

### Requirement: A page in an unsupported language is guided by hand
Each guide SHALL list the page languages it supports. When the page is in another language, the guide SHALL say so and SHALL show each step's by-hand sentence in place of a fill.

#### Scenario: A page in another language
- **WHEN** the guide supports English and the provider's page shows in another language
- **THEN** the strip says that the guide cannot fill this page in that language and shows the by-hand sentence for the step

### Requirement: The user can leave the guide at any step
While the guide is open, the app SHALL offer **Cancel**, **I have a token**, and a link to the provider's page for the user's own browser. **Cancel** SHALL close the window and return to the token step with nothing held. **I have a token** SHALL close the window and offer a field to enter a token.

#### Scenario: Cancel during a fill
- **WHEN** the user presses **Cancel** while a fill runs
- **THEN** the window closes, no further action reaches the page, and no token is held

### Requirement: A held token is saved to the store or discarded
After the guide, the app SHALL offer to save the held token to the chosen store, as a new item or in place of an existing field, and SHALL offer **Discard token**. A save SHALL show where the token was saved and its expiry date. **Discard token** SHALL clear the held value and SHALL say that the token stays valid at the provider until the user deletes it there.

#### Scenario: Save as a new item
- **WHEN** a token is held and the user saves it as a new item
- **THEN** the app shows the saved location and the expiry date
- **AND** the app no longer holds the token

#### Scenario: Discard
- **WHEN** a token is held and the user presses **Discard token**
- **THEN** the app holds nothing, says that the token stays valid at the provider until deleted there, and the token step starts again

### Requirement: The GitHub fine-grained token guide
The first guide SHALL create a GitHub fine-grained personal access token on GitHub's own page, in the steps **Name and expiry**, **Repository access**, **Permissions**, **Generate token**, **Confirm** for GitHub's confirmation dialog, and **Use the token**. The permissions step SHALL set Contents, Issues, and Pull requests to read and write. The held value SHALL begin with `github_pat_`.

#### Scenario: A permission that GitHub adds
- **WHEN** GitHub adds read access to Metadata after the first permission is set
- **THEN** the strip lists Metadata as added by GitHub and does not report a difference

### Requirement: The GitHub guide compares the values before its confirmation dialog
The strip SHALL compare the page's values with the app's before the relayed **Generate token** that opens GitHub's confirmation dialog, because the dialog hides the form.

#### Scenario: Generate token opens the dialog
- **WHEN** every field matches and the user presses **Generate token** in the strip
- **THEN** the strip has listed each value as the same, and after GitHub's dialog opens, the strip offers the dialog's **Generate token**

### Requirement: The GitHub guide opens GitHub's prefill URL
The new-token guide SHALL open GitHub's new fine-grained token address with the documented query parameters `name`, `expires_in`, `contents=write`, `issues=write`, and `pull_requests=write`, set from the app's values. The **Name and expiry** and **Permissions** steps SHALL be verify steps: the guide SHALL read the page, confirm the preset values, and fill only a field whose value differs. **Repository access** and **Generate token** SHALL remain steps as for any page.

#### Scenario: GitHub keeps every preset value
- **WHEN** the page opens with the name, the expiry, and the three permissions as the URL set them
- **THEN** no fill runs for **Name and expiry** or **Permissions**

#### Scenario: A preset value is missing
- **WHEN** the page opens with Issues at no access although the URL set `issues=write`
- **THEN** the strip shows the difference on **Permissions** and **Fill this step** sets only Issues

#### Scenario: An expiry that GitHub's menu does not offer
- **WHEN** the guide opens the form with `expires_in=1`, and GitHub shows **Custom** with tomorrow's date
- **THEN** no fill runs for **Name and expiry**

### Requirement: The GitHub guide's name and expiry have defaults
The app SHALL offer an expiry of 90 days and the name `agent-credentials-broker YYYY-MM-DD` with the local date, which the user can change before the guide opens. The name SHALL have at most 40 characters and the expiry at most 366 days.

#### Scenario: The defaults
- **WHEN** the user opens the guide on 2026-12-01 without changing the defaults
- **THEN** the guide opens GitHub's new-token address with `name=agent-credentials-broker%202026-12-01` and `expires_in=90`

#### Scenario: A name that is too long
- **WHEN** the user enters a token name of 41 characters
- **THEN** the app does not open the guide and says that the name can have at most 40 characters

### Requirement: The GitHub guide grants all repositories and picks none
The repository access step SHALL choose **All repositories** and SHALL NOT pick repositories. The step SHALL count as done when the user picked specific repositories on the page, and the guide SHALL keep that choice.

#### Scenario: Repository access
- **WHEN** the user presses **Fill this step** on the repository access step
- **THEN** the page's **All repositories** option is chosen and no repository is picked

#### Scenario: The user narrows access
- **WHEN** the user picks specific repositories on the page
- **THEN** the repository access step is done and the guide does not change the choice

### Requirement: The review guide compares an existing token with what the broker needs
The review guide SHALL open GitHub's list of fine-grained tokens, let the user open one token by its name, and read its repository access, permissions, and expiry from its page. It SHALL compare them with what the route needs: its granted repositories, or **All repositories** for a route that grants every repository of its login, and Contents, Issues, and Pull requests with read and write. The strip SHALL list each difference. The review SHALL NOT read the token's value.

#### Scenario: A missing permission
- **WHEN** the token page shows Contents and Pull requests with read and write and no Issues access
- **THEN** the strip lists Issues read and write as missing
- **AND** no reading of the page holds the token's value

### Requirement: The review guide's steps follow GitHub's pages
The review guide SHALL have the steps **Pick the token** on the list, then, on the token's page, which edits the token in place, **Expiry**, **Repository access**, **Permissions**, and **Update**.

#### Scenario: Opening a token
- **WHEN** the user opens a token by its name on the list
- **THEN** the strip shows the token page's first open step, and the step list marks **Pick the token** as done

### Requirement: The review guide fills what is missing and the user saves it
**Fill this step** in the review guide SHALL set the missing permissions on the token's page and SHALL NOT remove an existing one. The page's **Update** SHALL be offered in a step of its own, only after a fill on the page since it last loaded, and pressed only as the user's relayed click. The store SHALL need no save after an update.

#### Scenario: Update
- **WHEN** the strip lists Issues as missing, the user presses **Fill this step** and then **Update**
- **THEN** the page's **Update** button receives one click, and the token keeps its value

#### Scenario: Nothing to update
- **WHEN** the token page shows every permission that the route needs, or loads again after an update
- **THEN** the strip offers no **Update** and says to press it on the page only after a change by hand

### Requirement: Missing repositories are added by hand
The review guide SHALL list each repository that the route grants and the token lacks, for the user to add on the page, and SHALL NOT fill one until a fill can add each item of a list.

#### Scenario: A missing repository
- **WHEN** the token's page lacks a repository that the route grants
- **THEN** the strip lists it as missing, and **Fill this step** adds no repository

### Requirement: An expiring token is regenerated
When the reviewed token has expired or expires within 7 days, the strip SHALL offer **Regenerate**, which relays one click to GitHub's regenerate link. On GitHub's regenerate page, the guide SHALL set the new expiry as the new-token guide does and offer **Regenerate token** as the user's relayed click. When GitHub then shows the new value, the guide SHALL continue to **Use this token**, and the app SHALL offer to save it in place of the old value.

#### Scenario: An expired token
- **WHEN** the token page shows that the token expired
- **THEN** the strip's button reads **Regenerate**
- **AND** after GitHub shows the new token, the button reads **Use this token**
