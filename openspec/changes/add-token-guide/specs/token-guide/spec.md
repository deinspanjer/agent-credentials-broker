# Spec Delta

## Purpose

Defines how the configuration app guides the owner through a provider's token page, what it may do on that page, and how the new token reaches the store.

## ADDED Requirements

### Requirement: The guide shows the provider's own page under a strip
The guide SHALL open a window that shows the provider's token page and, above it, a strip. The window's title SHALL name the host of the page that is loaded. The strip SHALL show the current step's number and name, that step's actions, and its status. The app's step list SHALL mark each step as done, current, or open, with the values the guide will set.

#### Scenario: The guide opens
- **WHEN** the owner sets a token name and an expiry and opens the guide
- **THEN** a window shows the provider's page, and the strip shows the first step with a **Fill this step** action

#### Scenario: A step is done
- **WHEN** the page shows the name and the expiry as set
- **THEN** the step list marks **Name and expiry** as done and the strip shows the next step

### Requirement: One definition drives every part of a step
Each guide SHALL be defined once, as an ordered list of steps for one provider and one kind of credential. A step's definition SHALL state how the step is recognized on the page, what is read from the page, what a fill sets, when the step is done, and the sentence for doing it by hand. The page script, the host's checks of each reply, the strip, the app's step list, and the step's test fixtures SHALL follow that definition, so that a change to a step is made in one place.

#### Scenario: A step is renamed
- **WHEN** a step's label changes in the guide's definition
- **THEN** the strip and the app's step list both show the new label

#### Scenario: A reply for the wrong step
- **WHEN** the page returns a field that the definition does not allow in the current step
- **THEN** the host discards the reply and the strip treats the page as not matching

### Requirement: The current step is read from the page
The guide SHALL decide the current step from what the page shows, and SHALL NOT assume it from the last action. A step that the owner completes on the page SHALL count as done. A sign-in page and any page other than the token page SHALL be shown as states of their own, in which the strip offers no fill.

#### Scenario: The owner sets a field by hand
- **WHEN** the owner types the token name on the page and sets the expiry there
- **THEN** the strip moves to the next step without a fill

#### Scenario: The provider asks for a sign-in
- **WHEN** the page shows a sign-in form
- **THEN** the strip says to sign in on the page and offers no fill

#### Scenario: The owner goes elsewhere
- **WHEN** the owner follows a link to another page of the provider
- **THEN** the strip says to go back to the token page and offers no fill

### Requirement: A fill sets values and never moves the page on
**Fill this step** SHALL set only the fields of the current step, with the values the owner set in the app. The values SHALL come from the host, and the strip SHALL NOT be able to choose what is typed into the page. A fill SHALL NOT press a button that submits the form, creates, copies, or revokes a credential, or goes to another step. A running fill SHALL offer **Stop**, which sends no further action.

#### Scenario: Filling permissions
- **WHEN** the owner presses **Fill this step** on the permissions step
- **THEN** each permission is set to its level, one at a time, with a count of how many are set
- **AND** the page's **Generate token** button is not pressed

#### Scenario: Stop
- **WHEN** the owner presses **Stop** while the second of three permissions is being set
- **THEN** the third permission is not touched

### Requirement: A button that moves the page on is the owner's click
A step whose action submits the form or creates the credential SHALL show a strip button with the exact label of the page's button. Pressing it SHALL relay one click to that page button. Before it, the strip SHALL show how the values on the page compare with the values set in the app.

#### Scenario: Generate
- **WHEN** every field matches and the owner presses **Generate token** in the strip
- **THEN** the page's **Generate token** button receives one click

#### Scenario: A difference before generating
- **WHEN** the expiry on the page differs from the expiry set in the app
- **THEN** the strip shows the difference before the owner presses **Generate token**

### Requirement: A step acts only on exactly one match
A fill or a relayed click SHALL act only when the page shows exactly one control that matches the step's definition, in the state the definition expects. With no match, more than one match, a disabled control, or a page that changed during the action, the step SHALL stop and SHALL NOT try a looser match.

#### Scenario: The page changed
- **WHEN** the page shows two controls that match a step's field
- **THEN** the fill stops and sets neither

### Requirement: Every stop ends in a by-hand sentence
A stopped step SHALL show the sentence from its definition that says how to finish it on the page, and SHALL offer **Retry**. A retry SHALL start from what the page shows and SHALL NOT redo what is already set. The app's step list SHALL mark the stopped step and name what is left to do by hand.

#### Scenario: A permission cannot be set
- **WHEN** a fill sets the first permission and stops on the second
- **THEN** the strip says to set the open permissions on the page and offers **Retry**
- **AND** the step list names the permissions that are still open

#### Scenario: Retry after a fix
- **WHEN** the owner sets the second permission by hand and presses **Retry**
- **THEN** the fill sets only the third permission

### Requirement: The token is read once, on the owner's click, and never shown
The guide SHALL read the new token only when the page shows it and the owner presses **Use this token**, and SHALL read that one field once. Every other reading of the page SHALL return states, counts, and dates, and never the text of a field. The host SHALL accept the value only if it has the provider's token form.

#### Scenario: A reading before the token step
- **WHEN** the strip reads the page during the name and expiry step
- **THEN** the reply says whether the name is filled and gives the expiry date
- **AND** the reply holds no text of any field

#### Scenario: The token cannot be read
- **WHEN** the owner presses **Use this token** and the page does not show exactly one token field
- **THEN** the strip says to press Copy on the page and then **I copied it myself**
- **AND** the app then offers a field to enter the token

#### Scenario: A value that is not a token
- **WHEN** the field's value does not have the provider's token form
- **THEN** the host holds nothing and the strip reports that the token could not be read

### Requirement: Only the host holds the token
The host SHALL hold the token in a type that cannot be printed or serialized. The strip and the app's interface SHALL learn only that a token is held. The token SHALL NOT be placed on the clipboard, in a log, or in a file.

#### Scenario: Use this token
- **WHEN** the page shows the new token and the owner presses **Use this token**
- **THEN** the strip shows that a token is held
- **AND** no view of the app receives the token's text

#### Scenario: The clipboard
- **WHEN** the owner presses **Use this token** with other text on the clipboard
- **THEN** the clipboard still holds that other text

### Requirement: The page runs in its own session, or the guide does not open
The page SHALL use a session of its own: its cookies and storage SHALL be separate from the app's other views and from the owner's browser. When the Mac cannot give the page such a session, the guide SHALL NOT open the page. The app SHALL then say which macOS version the guide needs and SHALL list the token's settings and values to enter on the provider's page in the owner's browser.

#### Scenario: macOS older than 14
- **WHEN** the Mac runs a macOS version older than 14 and the owner reaches the token step
- **THEN** the app says that the guide needs macOS 14
- **AND** lists the token name, the expiry date, the repository access, and the permissions to set by hand, with a link to the provider's page

#### Scenario: The owner's browser is signed in
- **WHEN** the owner's browser is signed in to the provider and the guide opens for the first time
- **THEN** the page asks for a sign-in

### Requirement: The sign-in is kept only when the owner chooses
The page's session SHALL end when the guide closes, unless the owner chose to keep the sign-in between runs. A kept sign-in SHALL be held where another program that runs as the owner cannot read it as a plain file. The owner SHALL be able to turn the choice off, which SHALL remove the kept sign-in.

#### Scenario: The default
- **WHEN** the owner has not chosen to keep the sign-in, signs in, finishes the guide, and opens it again
- **THEN** the page asks for a sign-in

#### Scenario: The owner keeps the sign-in
- **WHEN** the owner chose to keep the sign-in, signs in, finishes the guide, and opens it again
- **THEN** the page shows the token page without a sign-in

#### Scenario: The owner turns the choice off
- **WHEN** the owner turns off keeping the sign-in
- **THEN** the next guide run asks for a sign-in

### Requirement: The guide acts only on the provider's token page
The guide SHALL run its page script only when the page's address has the exact origin and route of the guide's definition, checked by the host before the script runs and again inside the page. The page SHALL be able to load only HTTPS addresses. The page SHALL NOT be able to call any command of the app, and the strip SHALL be able to call only the guide's commands. A navigation SHALL cancel any action in flight.

#### Scenario: A federated sign-in
- **WHEN** the provider sends the owner to an identity provider on another HTTPS origin
- **THEN** the page loads it and the guide runs no script there

#### Scenario: A navigation during a fill
- **WHEN** the page navigates while a fill's action is in flight
- **THEN** the action's result is discarded and the fill stops

### Requirement: A page in an unsupported language is guided by hand
Each guide SHALL list the page languages it supports. When the page is in another language, the guide SHALL say so and SHALL show each step's by-hand sentence in place of a fill.

#### Scenario: A page in another language
- **WHEN** the guide supports English and the provider's page shows in another language
- **THEN** the strip says that the guide cannot fill this page in that language and shows the by-hand sentence for the step

### Requirement: The owner can leave the guide at any step
While the guide is open, the app SHALL offer **Cancel**, **I have a token**, and a link to the provider's page for the owner's own browser. **Cancel** SHALL close the window and return to the token step with nothing held. **I have a token** SHALL close the window and offer a field to enter a token.

#### Scenario: Cancel during a fill
- **WHEN** the owner presses **Cancel** while a fill runs
- **THEN** the window closes, no further action reaches the page, and no token is held

### Requirement: A held token is saved to the store or discarded
After the guide, the app SHALL offer to save the held token to the chosen store, as a new item or in place of an existing field, and SHALL offer **Discard token**. A save SHALL show where the token was saved and its expiry date. **Discard token** SHALL clear the held value. After a save with a kept sign-in, the app SHALL say that the guide's window stays signed in to the provider and SHALL offer to sign out there.

#### Scenario: Save as a new item
- **WHEN** a token is held and the owner saves it as a new item
- **THEN** the app shows the saved location and the expiry date
- **AND** the host no longer holds the token

#### Scenario: Discard
- **WHEN** a token is held and the owner presses **Discard token**
- **THEN** the host holds nothing and the token step starts again

#### Scenario: Sign out
- **WHEN** the owner keeps the sign-in and chooses to sign out after a save
- **THEN** the next guide run shows the provider's sign-in page

### Requirement: The GitHub fine-grained token guide
The first guide SHALL create a GitHub fine-grained personal access token on GitHub's own page, in the steps **Name and expiry**, **Repository access**, **Permissions**, **Generate token**, and **Use the token**. The owner SHALL set the token's name, of at most 40 characters, and its expiry, of at most 366 days, in the app before the guide opens. The permissions step SHALL set Contents, Issues, and Pull requests to read and write. The held value SHALL begin with `github_pat_`.

#### Scenario: A name that is too long
- **WHEN** the owner enters a token name of 41 characters
- **THEN** the app does not open the guide and says that the name can have at most 40 characters

#### Scenario: A permission that GitHub adds
- **WHEN** GitHub adds read access to Metadata after the first permission is set
- **THEN** the strip lists Metadata as added by GitHub and does not report a difference

### Requirement: The GitHub guide grants all repositories and picks none
The repository access step SHALL choose **All repositories** and SHALL NOT pick repositories. The step SHALL count as done when the owner picked specific repositories on the page, and the guide SHALL keep that choice.

#### Scenario: Repository access
- **WHEN** the owner presses **Fill this step** on the repository access step
- **THEN** the page's **All repositories** option is chosen and no repository is picked

#### Scenario: The owner narrows access
- **WHEN** the owner picks specific repositories on the page
- **THEN** the repository access step is done and the guide does not change the choice
