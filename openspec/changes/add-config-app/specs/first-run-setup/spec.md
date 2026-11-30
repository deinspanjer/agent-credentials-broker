## Purpose

Defines the first run: the three steps that take a new user from nothing to one unlocked credential that agents can use, and the screen that follows.

## ADDED Requirements

### Requirement: The first run has three steps
The first run SHALL consist of the steps **Store**, **Token**, and **Unlock**, in that order. Each step after the first SHALL offer a way back to the step before it. The first run SHALL ask for no repository.

#### Scenario: Going back
- **WHEN** the user is on the Token step and chooses Back
- **THEN** the Store step shows

### Requirement: The Store step lists every supported store
The Store step SHALL list Keeper, 1Password, and macOS Keychain in every first run, each with its name and one state from detection. A row SHALL show a line of text under the name only for an each-time state, which says how the store unlocks, or for **Unavailable**, which gives the reason.

#### Scenario: A Mac with no password manager
- **WHEN** detection finds no Keeper Commander and no 1Password app, and the Keychain is usable
- **THEN** the step shows three rows: Keeper with **Link each time**, 1Password with **Token each time**, and macOS Keychain with **Built in**
- **AND** each row offers **Use**

### Requirement: A row's state says how the store unlocks on this Mac
Keeper's state SHALL be **One step on this Mac** when Keeper Commander is found and **Link each time** otherwise. 1Password's state SHALL be **One step through the app** when the desktop app is installed and **Token each time** otherwise. The Keychain's state SHALL be **Built in** when usable and **Unavailable** otherwise. Keeper's **Link each time** row SHALL offer **Set up**, whose steps end with **Check again**, which runs detection and redraws the row.

#### Scenario: Keeper without Keeper Commander
- **WHEN** detection does not find Keeper Commander
- **THEN** Keeper's row says that it unlocks with a One-Time Share link each time and that Keeper Commander makes it one step
- **AND** the row offers **Use** and **Set up**

#### Scenario: Finishing Keeper's setup
- **WHEN** the user opens **Set up**, installs Keeper Commander, and presses **Check again**
- **THEN** Keeper's row shows **One step on this Mac** and the steps close

### Requirement: The Store step suggests a store only when one stands out
When exactly one of Keeper and 1Password has its one-step program present, that store's **Use** SHALL be the primary action. Otherwise, when exactly one store is usable, that store's **Use** SHALL be the primary action. In every other case no row SHALL be primary.

#### Scenario: One one-step manager beside the Keychain
- **WHEN** Keeper Commander is found, the 1Password app is not installed, and the Keychain is usable
- **THEN** Keeper's **Use** is the primary action and the Keychain's is not

#### Scenario: Two one-step managers
- **WHEN** Keeper Commander is found and the 1Password app is installed
- **THEN** no **Use** button is primary

### Requirement: Use runs the store's ready check
**Use** on a store with its one-step program SHALL run that store's ready check, which MAY raise the store's own prompt. A passed check SHALL continue to the Token step. A failed check SHALL keep the user on the Store step, name its cause in fixed text, show the store's setup steps, and offer to continue with the store's each-time method. **Use** on an each-time store or the Keychain SHALL continue without a check.

#### Scenario: 1Password integration is off
- **WHEN** the 1Password app is installed, its integration with other apps is off, and the user presses **Use** on 1Password
- **THEN** the step says that 1Password did not allow the connection, shows 1Password's setup steps, and offers to continue with a service account token

#### Scenario: The user declines the prompt
- **WHEN** the user declines 1Password's approval prompt during the ready check
- **THEN** the step stays on the Store step and tries no other method by itself

### Requirement: An unavailable Keychain explains itself
An unavailable Keychain SHALL stay in the list with **Unavailable**, the reason from detection, and no action.

#### Scenario: A build that cannot use the Keychain
- **WHEN** the app is not signed for the broker's Keychain access group
- **THEN** the Keychain's row shows **Unavailable**, the reason, and no **Use** or **Check again**

### Requirement: The Store step shows what detection found
The Store step SHALL offer a closed disclosure that lists what was checked on this Mac: Git with its version and path, and each provider CLI with its path or as not found.

#### Scenario: A missing provider CLI
- **WHEN** `bkt` is not installed and the user opens the disclosure
- **THEN** the Bitbucket CLI row says that it was not found and that only Bitbucket needs it

### Requirement: The Token step asks for the GitHub username
The Token step SHALL ask for the GitHub username of the account that the token is for. The first run SHALL use it as the route's `login` and as the route's name.

#### Scenario: The username sets the route
- **WHEN** the user enters `LOGIN` and finishes the first run
- **THEN** `config.json` holds `githubIdentities.LOGIN` with `login` `LOGIN`

### Requirement: The Token step offers the guide, the steps by hand, and an existing token
The Token step SHALL offer three ways to a GitHub fine-grained token for agents: the guide, a list of settings to set by hand, and a token that the user already has. The by-hand list SHALL link to GitHub's token page and SHALL name the settings to choose: repository access **All repositories**, and the permissions Contents, Issues, and Pull requests, each read and write. The first credential SHALL be a GitHub fine-grained token.

#### Scenario: The by-hand list
- **WHEN** the user opens **Create it by hand**
- **THEN** the list links to GitHub's token page and names **All repositories** and the three permissions

#### Scenario: The user already has a token
- **WHEN** the user has a token and does not use the guide
- **THEN** the step lets the user enter or pick that token and continue

### Requirement: With the Keychain, the Token step takes the token and an isle password
When the store is the Keychain, the Token step SHALL take the token and a new isle password, and SHALL say what an isle is. **Continue** SHALL save the token as a Keychain item of the new isle, and the isle's password behind the user-presence check when the Touch ID option is on.

#### Scenario: Touch ID available
- **WHEN** Touch ID is available and the user enters a token and a password and leaves the Touch ID option on
- **THEN** **Continue** saves the item and the isle can unlock with Touch ID or the password

### Requirement: The Touch ID option is always offered
With the Keychain, the Token step SHALL offer **Unlock with Touch ID on this Mac**, on by default and never disabled. When Touch ID is not available now, one line under the option SHALL say so and that macOS asks for the Mac login password or Apple Watch until it is.

#### Scenario: Touch ID not available now
- **WHEN** Touch ID is not available now
- **THEN** the option is on and enabled, and the line under it says that macOS asks for the Mac login password or Apple Watch until Touch ID is available

### Requirement: With a password manager, the Token step saves or picks a field
With Keeper Commander, the 1Password desktop app, or a 1Password service account token that the user enters, the Token step SHALL save a held token as a new item or into a picked field, or let the user pick the field that holds the token. With Keeper and no Commander, the user SHALL type a label and its kind. **Continue** SHALL stay disabled until a field is picked or typed. For Keeper, the step SHALL say that a share link for the record exposes every field in it.

#### Scenario: A Keeper record and field
- **WHEN** the user picks the record `EXAMPLE-RECORD` and its field `EXAMPLE LABEL`
- **THEN** the step shows that location and the line about share links, and **Continue** is enabled

#### Scenario: 1Password without the desktop app
- **WHEN** the store is 1Password, the desktop app is not installed, and the user enters a service account token
- **THEN** the step lists the vaults granted to the service account and lets the user save or pick a field

#### Scenario: Nothing picked
- **WHEN** the user has picked a 1Password vault and no item
- **THEN** **Continue** is disabled

### Requirement: Continue saves a valid configuration before the unlock
**Continue** on the Token step SHALL save the store item when there is one to save, then save `config.json` with the isle `agents`, the credential `github-LOGIN`, and the route `githubIdentities.LOGIN`, which grants `LOGIN/*`. A Keychain item SHALL be named after the credential. A check failure SHALL show each failure's fixed text and save no configuration.

#### Scenario: The saved configuration
- **WHEN** the user chose the Keychain, entered `LOGIN`, and pressed **Continue**
- **THEN** `config.json` maps `github-LOGIN` to the item `github-LOGIN` in `keychain/agents`
- **AND** `githubIdentities.LOGIN` grants `LOGIN/*` with `github-LOGIN`

### Requirement: The Unlock step offers the chosen store's method
The Unlock step SHALL offer the unlock method of the chosen store: Touch ID or the isle password for the Keychain, the one-step method for Keeper or 1Password when its program is present, and the each-time input otherwise.

#### Scenario: A Keychain isle with Touch ID
- **WHEN** the store is the Keychain and the user left the Touch ID option on
- **THEN** the step offers **Unlock with Touch ID**

#### Scenario: Keeper without Keeper Commander
- **WHEN** the store is Keeper and Keeper Commander was not found
- **THEN** the step asks for a One-Time Share link

### Requirement: A service-account-only first run reuses the held token for the first unlock
When the store is 1Password without the desktop app, the Unlock step SHALL submit the service account token that the app holds from the Token step, sealed, as the isle's first unlock input, and SHALL NOT ask for it again. The app SHALL clear the held token once that unlock ends, whether it succeeds or fails, and when the user leaves the first run. A later unlock SHALL ask for the token.

#### Scenario: The first unlock
- **WHEN** the user entered a service account token in the Token step and presses Unlock
- **THEN** the isle unlocks with that token, and the step shows no input field
- **AND** after the unlock the app no longer holds the token

#### Scenario: The first unlock fails
- **WHEN** the unlock with the held token fails
- **THEN** the app no longer holds the token, and the step asks for a service account token to retry

### Requirement: The Unlock step confirms the account and the expiry
After a successful unlock, the Unlock step SHALL run the identity check and show the store that the token was read from, the GitHub account, the token's expiry, and the time at which the isle locks. **Finish** SHALL stay disabled until those show. A failed unlock or check SHALL name its cause in fixed text, leave the isle locked, use no other credential, and show no provider text.

#### Scenario: A successful unlock
- **WHEN** the user unlocks and GitHub confirms the token for the account `LOGIN`, with an expiry
- **THEN** the step shows the store the token was read from, **GitHub account: LOGIN**, the expiry date, and the lock time
- **AND** **Finish** is enabled

#### Scenario: GitHub rejects the token
- **WHEN** the user unlocks and GitHub rejects the token
- **THEN** the step states that GitHub rejected the token
- **AND** **Finish** stays disabled and the isle is locked

### Requirement: A token for another account sends the user back
When the identity check finds that the token belongs to another account than the username entered, the Unlock step SHALL show the fixed text **This token belongs to a different GitHub account than the one you entered.**, lock the isle, and offer **Back** to the Token step.

#### Scenario: The token belongs to another account
- **WHEN** the user entered `LOGIN` and the token belongs to `OTHER_LOGIN`
- **THEN** the step shows **This token belongs to a different GitHub account than the one you entered.** and offers **Back**
- **AND** **Finish** stays disabled and the isle is locked

### Requirement: The first route grants every repository of the account
Finishing the first run SHALL leave a configuration in which agents can use the token for every repository owned by the account that the user entered and the Unlock step confirmed. The first run SHALL NOT ask the user to choose repositories.

#### Scenario: After the first run
- **WHEN** the first run finishes for the account `LOGIN`
- **THEN** a Git fetch in an agent shell in a checkout of `LOGIN/REPO` uses the broker's credential
- **AND** the same holds for a checkout of `LOGIN/OTHER-REPO`

### Requirement: The done screen gives a check
After the first run, the app SHALL show which repositories agents can use, the account, and the lock time, and SHALL give one command to run in a new agent shell as a check. The screen SHALL also offer to go to the home screen and to run setup again.

#### Scenario: The check
- **WHEN** the first run finishes
- **THEN** the screen shows `git fetch` as the command to run in a new agent shell

### Requirement: The done screen lists what can be added
Under **Add when needed**, the done screen SHALL list the optional additions, each closed until the user opens it, and each with one sentence and one action. The additions SHALL be: limit credentials to specific projects, sign agent commits, add another isle, issues and pull requests in other owners' repositories, Bitbucket Cloud, work as a GitHub App bot, unlock when away from this Mac, and change the lock deadline.

#### Scenario: An addition
- **WHEN** the user opens **Limit credentials to specific projects**
- **THEN** the row says that the token now serves every repository of the account and offers one action to choose projects
- **AND** the other rows stay closed

#### Scenario: Another isle
- **WHEN** the user opens **Add another isle**
- **THEN** the row describes an isle as a separate set of credentials that unlocks and locks on its own, without naming a purpose such as work
