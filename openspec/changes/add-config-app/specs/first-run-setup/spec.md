# Spec Delta

## Purpose

Defines the first run: the three steps that take a new user from nothing to one unlocked credential that agents can use, and the screen that follows.

## ADDED Requirements

### Requirement: The first run has three steps
The first run SHALL consist of the steps **Store**, **Token**, and **Unlock**, in that order. Each step after the first SHALL offer a way back to the step before it. The first run SHALL ask for no repository.

#### Scenario: Going back
- **WHEN** the owner is on the Token step and chooses Back
- **THEN** the Store step shows

### Requirement: The Store step lists the stores this Mac can use
The Store step SHALL list each store that detection reports as ready, partly set up, or unavailable. Each row SHALL show the store's name and one state: **Built in** for a usable Keychain, **Ready**, **Partly set up**, or **Unavailable**. A row SHALL show a line of text under the name only when the store is partly set up or unavailable.

#### Scenario: A ready password manager
- **WHEN** detection reports 1Password as ready
- **THEN** its row shows **Ready**, a **Use** button, and no text under the name

#### Scenario: The Keychain
- **WHEN** detection reports the Keychain as ready
- **THEN** its row shows **macOS Keychain** with **Built in** and a **Use** button

### Requirement: Stores that are not installed stay behind a disclosure
Stores that are not installed SHALL be listed under a closed disclosure titled **Other supported credential stores**, each marked **Not installed** and without an action. The disclosure SHALL be absent when every store is installed.

#### Scenario: A Mac with no password manager
- **WHEN** detection reports the Keychain as ready and Keeper and 1Password as not installed
- **THEN** the list shows one row, for the Keychain
- **AND** Keeper and 1Password appear only when the owner opens **Other supported credential stores**

#### Scenario: Every store is installed
- **WHEN** detection reports no store as not installed
- **THEN** the step shows no such disclosure

### Requirement: The Store step suggests a store only when one stands out
When exactly one password manager is ready, its **Use** button SHALL be the primary action. Otherwise, when exactly one store is usable, that store's **Use** button SHALL be the primary action. In every other case no row SHALL be primary.

#### Scenario: One ready manager beside the Keychain
- **WHEN** Keeper is ready, 1Password is not installed, and the Keychain is usable
- **THEN** Keeper's **Use** is the primary action and the Keychain's is not

#### Scenario: Two ready managers
- **WHEN** Keeper and 1Password are both ready
- **THEN** no **Use** button is primary

### Requirement: A partly set up store offers Use and Set up
A partly set up store's row SHALL say which method unlocks it now and what finishing setup adds. It SHALL offer **Use**, which continues with the store as it is, and **Set up**, which opens the store's setup steps with a **Check again** action. **Check again** SHALL run detection, and the row SHALL then show the store's new state.

#### Scenario: Keeper without Keeper Commander
- **WHEN** detection reports Keeper as partly set up, with the One-Time Share link as its working method
- **THEN** the row shows **Partly set up**, says that it unlocks with a One-Time Share link each time, and offers **Use** and **Set up**

#### Scenario: Finishing the setup
- **WHEN** the owner follows the steps and chooses **Check again**, and detection now reports the store as ready
- **THEN** the row shows **Ready** and the steps close

### Requirement: An unavailable store explains itself
An unavailable store SHALL stay in the list with **Unavailable**, the reason from detection, and no **Use** button. When no store is usable, the step SHALL say that setup needs one usable credential store and SHALL offer no way forward.

#### Scenario: A build that cannot use the Keychain
- **WHEN** the Keychain is unavailable because the build is not signed for Keychain access, and no password manager is installed
- **THEN** the Keychain's row shows **Unavailable** with that reason
- **AND** the step says that setup needs one usable credential store

### Requirement: The Store step shows what detection found
The Store step SHALL offer a closed disclosure that lists what was checked on this Mac: Git with its version and path, each provider CLI with its path or as not found, and the open project's remote when the app was opened from one.

#### Scenario: A missing provider CLI
- **WHEN** `bkt` is not installed and the owner opens the disclosure
- **THEN** the Bitbucket CLI row says that it was not found and that only Bitbucket needs it

### Requirement: The Token step offers the guide, the steps by hand, and an existing token
The Token step SHALL offer three ways to a GitHub fine-grained token for agents: the guide, a list of steps to follow by hand, and the use of a token that the owner already has. The by-hand list SHALL link to GitHub's token page and SHALL name the settings to choose: repository access **All repositories**, and the permissions Contents, Issues, and Pull requests, each read and write.

#### Scenario: The by-hand list
- **WHEN** the owner opens **Create it by hand**
- **THEN** the list links to GitHub's token page and names **All repositories** and the three permissions

#### Scenario: The owner already has a token
- **WHEN** the owner has a token and does not use the guide
- **THEN** the step lets the owner enter or pick that token and continue

### Requirement: With the Keychain, the Token step takes the token and an isle password
When the store is the Keychain, the Token step SHALL take the token and a new isle password, and SHALL say what an isle is. It SHALL offer **Unlock with Touch ID on this Mac**. On a Mac without Touch ID, that option SHALL show disabled, with the reason available to the owner. Continue SHALL save the token as a Keychain item of the new isle.

#### Scenario: A Mac with Touch ID
- **WHEN** the Mac has Touch ID and the owner enters a token and a password and leaves the Touch ID option on
- **THEN** Continue saves the item and the isle can unlock with Touch ID or the password

#### Scenario: A Mac without Touch ID
- **WHEN** the Mac has no Touch ID sensor
- **THEN** the option shows disabled and states that this Mac has no Touch ID sensor
- **AND** the Unlock step offers the isle password

### Requirement: With a password manager, the Token step takes a picked field
When the store is a ready password manager, the Token step SHALL let the owner pick the field that holds the token: vault, item, and field in 1Password, and record and field in Keeper. Continue SHALL stay disabled until a field is picked. After a pick, the step SHALL show the reference that will be saved. For Keeper, it SHALL also say that a share link for the record exposes every field in it.

#### Scenario: A Keeper record and field
- **WHEN** the owner picks the record `EXAMPLE-RECORD` and its field `EXAMPLE LABEL`
- **THEN** the step shows that reference and the line about share links, and Continue is enabled

#### Scenario: Nothing picked
- **WHEN** the owner has picked a 1Password vault and no item
- **THEN** Continue is disabled

### Requirement: The Unlock step offers the chosen store's method
The Unlock step SHALL offer the unlock method of the chosen store: Touch ID or the isle password for the Keychain, the store's approval for a ready password manager, and the store's input method for a partly set up one.

#### Scenario: A Keychain isle with Touch ID
- **WHEN** the store is the Keychain and the owner left the Touch ID option on
- **THEN** the step offers **Unlock with Touch ID**

#### Scenario: A partly set up Keeper
- **WHEN** the store is Keeper and detection reported it as partly set up
- **THEN** the step asks for a One-Time Share link

### Requirement: The Unlock step unlocks and confirms the credential
After a successful unlock, the Unlock step SHALL show that the token was read from the store, the GitHub account that the token belongs to, and the time at which the isle locks. **Finish** SHALL stay disabled until those show. A failed unlock or a failed account check SHALL name its cause, leave the isle locked, and use no other credential.

#### Scenario: A successful unlock
- **WHEN** the owner unlocks and GitHub confirms the token for the account `LOGIN`
- **THEN** the step shows the store the token was read from, **GitHub account: LOGIN**, and the lock time
- **AND** **Finish** is enabled

#### Scenario: GitHub rejects the token
- **WHEN** the owner unlocks and GitHub rejects the token
- **THEN** the step states that GitHub rejected the token
- **AND** **Finish** stays disabled and the isle is locked

### Requirement: The first route grants every repository of the account
Finishing the first run SHALL leave a configuration in which agents can use the token for every repository owned by the account that the Unlock step confirmed. The first run SHALL NOT ask the owner to choose repositories.

#### Scenario: After the first run
- **WHEN** the first run finishes for the account `LOGIN`
- **THEN** a Git fetch in an agent shell in a checkout of `LOGIN/REPO` uses the broker's credential
- **AND** the same holds for a checkout of `LOGIN/OTHER-REPO`

### Requirement: The done screen gives a check
After the first run, the app SHALL show which repositories agents can use, the account, and the lock time, and SHALL give one command to run in a new agent shell as a check. The screen SHALL also offer to open configuration and to run setup again.

#### Scenario: The check
- **WHEN** the first run finishes
- **THEN** the screen shows `git fetch` as the command to run in a new agent shell

### Requirement: The done screen lists what can be added
Under **Add when needed**, the done screen SHALL list the optional additions, each closed until the owner opens it, and each with one sentence and one action. The additions SHALL be: limit credentials to specific projects, sign agent commits, add another isle, issues and pull requests in other owners' repositories, Bitbucket Cloud, work as a GitHub App bot, unlock when away from this Mac, and change the lock deadline.

#### Scenario: An addition
- **WHEN** the owner opens **Limit credentials to specific projects**
- **THEN** the row says that the token now serves every repository of the account and offers one action to choose projects
- **AND** the other rows stay closed

#### Scenario: Another isle
- **WHEN** the owner opens **Add another isle**
- **THEN** the row describes an isle as a separate set of credentials that unlocks and locks on its own, without naming a purpose such as work
