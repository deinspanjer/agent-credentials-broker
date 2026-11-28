# Spec Delta

## Purpose

Lets a user read and change the broker's configuration in a side panel, from the first store to a saved `config.json`, without writing the file by hand and without entering a secret.

## ADDED Requirements

### Requirement: The configuration is edited in a narrow side panel
The extension SHALL provide a side panel that shows the stores, the isles of each store, and the routes of `config.json`. Every control SHALL be usable at a panel width of 360 px and at 480 px, without horizontal scrolling of the panel.

#### Scenario: A configured broker
- **WHEN** a user opens the panel and `config.json` holds the isles `keeper/personal` and `keeper/work` and a `githubIdentity` route
- **THEN** the panel lists the store Keeper with both isles and the number of credentials in each
- **AND** the panel lists the route

#### Scenario: The narrowest width
- **WHEN** the panel is 360 px wide
- **THEN** a user can reach and operate every field and button of each screen

### Requirement: The first run lists stores and tools in a fixed order
When no `config.json` exists, the panel SHALL list stores and tools in three groups, in this order: what every Mac has (macOS Keychain, Git), what the panel found on this Mac, and everything else that the schema or the panel knows of. Each entry SHALL state whether it is a store, a tool, or a route, and what the panel found.

#### Scenario: Keeper Commander and gh are installed
- **WHEN** a user opens the panel with no `config.json`, and Keeper Commander and `gh` are in a directory that the broker searches
- **THEN** macOS Keychain and Git come first, then Keeper and GitHub CLI with their paths
- **AND** KeePass and Encrypted file come last, each marked as not available, with no way to add an isle

#### Scenario: A tool is outside the directories that the broker searches
- **WHEN** `bkt` is on `PATH` only in another directory
- **THEN** the entry states the path and that the broker does not search that directory
- **AND** the entry offers to set `tools.bkt` to that path in the draft

#### Scenario: The Keychain store is unavailable
- **WHEN** the installed build is not signed
- **THEN** the macOS Keychain entry states that the store needs the signed build and offers no isle

### Requirement: A store is found only when what it needs at run time is present
The panel SHALL list a supported store as found only when the program or application that the store uses to unlock on the Mac is present. Otherwise the panel SHALL list the store in the last group, name what the store needs, and still let the user add an isle.

#### Scenario: The 1Password app is installed
- **WHEN** `1Password.app` is in `/Applications` or in the user's `Applications` folder
- **THEN** 1Password is in the found group
- **AND** the entry states that the app's setting to integrate with other apps must be on

#### Scenario: The 1Password app is not installed
- **WHEN** neither folder holds `1Password.app`
- **THEN** 1Password is in the last group
- **AND** the entry states that the store needs the 1Password app with its setting to integrate with other apps on, or a service account token

#### Scenario: Keeper Commander is not installed
- **WHEN** Keeper Commander is in no directory that the broker searches and `tools.keeper` is not set
- **THEN** Keeper is in the last group
- **AND** the entry states that the store needs Keeper Commander to unlock on the Mac, or a One-Time Share link

### Requirement: Discovery reads the Mac and runs nothing that it finds
To build the first-run list, the extension SHALL look only for files: the tools in the directories that the broker searches and on `PATH`, the signed build, and application bundles in the two `Applications` folders. It SHALL NOT run a tool that it finds, open a store, contact the daemon, or contact a provider.

#### Scenario: A vault CLI that would prompt
- **WHEN** Keeper Commander is installed and a user opens the panel for the first time
- **THEN** the panel lists Keeper with the path of Keeper Commander
- **AND** Keeper Commander has not been started

### Requirement: A store type appears from its schema
The panel SHALL list every store type that the broker's schema describes and SHALL build the form for an isle from that store type's part of the schema.

#### Scenario: The broker gains a store type
- **WHEN** an installed broker publishes a schema with a store type that the panel has not seen before
- **THEN** the panel lists that store with its title in the last group of the first-run list
- **AND** a user can add an isle of that type with every setting that the schema describes

### Requirement: A user adds an isle to a store
The panel SHALL let a user add, change, and remove an isle of a store and its mapping of credential names to locators. The panel SHALL keep each locator exactly as the user enters it and SHALL point out a locator that starts or ends with a space.

#### Scenario: A Keeper isle
- **WHEN** a user adds the isle `work` to Keeper with a record UID and the credential `work.github` mapped to the label `Placeholder work token`
- **THEN** the draft holds `stores.keeper.isles.work` with that record and that mapping

#### Scenario: A label ends with a space
- **WHEN** a user enters a field label that ends with a space
- **THEN** the panel states that the label ends with a space and that the store matches labels exactly
- **AND** the draft keeps the space unless the user removes it

### Requirement: The panel takes locators, never secrets
The panel SHALL refuse a locator that has the form of a secret: a GitHub token, a 1Password service account token, a PEM private key, a Keeper One-Time Share link, or a Bitbucket credential in raw Atlassian API token or base64-encoded Basic form. The refusal SHALL say what the value looks like and what to enter instead. The refused value SHALL NOT enter the draft or leave the page.

#### Scenario: A token is pasted as a field label
- **WHEN** a user pastes a value that starts with `ghp_` as a Keeper field label
- **THEN** the panel states that the value has the form of a GitHub token and asks for the label of the field that holds the token
- **AND** the draft does not hold the value

#### Scenario: A Bitbucket credential is pasted as a field label
- **WHEN** a user pastes an Atlassian API token or a base64-encoded Bitbucket Basic credential as a locator
- **THEN** the panel asks for the locator of the field that holds the credential
- **AND** the value does not enter the draft or leave the page

### Requirement: A route selects its credential from the draft's isles
For each route, the panel SHALL offer the credential names that the isles of the draft map, each with its isle. A name that the credential roles forbid for that route SHALL be shown as unavailable with the reason. A name mapped earlier in the same draft SHALL be offered before any save.

#### Scenario: A credential that another provider's route uses
- **WHEN** a user edits a named GitHub identity and `bitbucketGit` uses the credential `work.bitbucket`
- **THEN** `work.bitbucket` is unavailable and the panel states that GitHub and Bitbucket routes cannot share a credential

#### Scenario: A credential mapped in the same draft
- **WHEN** a user maps `github.upstream` in an isle and then edits `githubUpstream` without saving
- **THEN** the picker offers `github.upstream` with its isle

### Requirement: A route shows a plain title with its config key
The panel SHALL label each route with a plain title and show the route's `config.json` key beneath the title.

#### Scenario: The personal GitHub route
- **WHEN** the panel lists the route that `githubIdentity` configures
- **THEN** the entry shows a title in plain words and `githubIdentity` beneath it

### Requirement: The panel suggests repositories from the open project
While a project is open, the panel SHALL suggest the repositories of that project's Git remotes on the routes whose provider and owner match. A suggested repository SHALL enter the draft only when the user accepts it.

#### Scenario: A remote that matches the route's login
- **WHEN** the open project has a remote at `github.com/placeholder-user/project` and a user edits `githubIdentity` with the login `placeholder-user`
- **THEN** the panel suggests `placeholder-user/project`
- **AND** the draft gains the repository only after the user accepts the suggestion

#### Scenario: A remote of another owner
- **WHEN** the open project's only remote belongs to an owner that no route names
- **THEN** the panel suggests no repository for the existing routes

### Requirement: The user reviews every change before a save
Before a save, the panel SHALL list each change in the draft with its earlier and its new value. The review SHALL name, as an isle to renew, each isle whose settings or credential mappings changed. The panel SHALL write nothing until the user confirms the review.

#### Scenario: A changed field label
- **WHEN** a user changes the label of `work.github` in `keeper/work` and opens the review
- **THEN** the review shows the earlier and the new label and states that `keeper/work` must renew to read the new field

#### Scenario: A repository grant is added
- **WHEN** a user adds a repository to `githubIdentity` and opens the review
- **THEN** the review lists the added repository under `githubIdentity`
- **AND** the review names no isle to renew
- **AND** `config.json` is unchanged until the user confirms

### Requirement: A save runs the broker's check before it replaces the file
On a confirmed review, the extension SHALL run the broker's `config-check` on the draft and SHALL replace `config.json` only if the check accepts it. A save SHALL NOT lock, unlock, or renew an isle. After a save, the panel SHALL name each isle that must renew.

#### Scenario: A valid draft
- **WHEN** a user confirms a review of a valid draft
- **THEN** `config.json` holds the draft
- **AND** the panel names the isles to renew in Work Status

#### Scenario: A save during a lease
- **WHEN** an isle is unlocked and a user saves a draft that adds a repository grant
- **THEN** the isle stays unlocked with the same deadline
- **AND** the broker grants the repository after the next successful unlock or renewal

### Requirement: A rejected save states the diagnostic and an action
When the broker rejects a draft, the panel SHALL state that `config.json` is unchanged, show the broker's diagnostic as the broker wrote it, and offer an action that leads to the setting to change. The panel SHALL choose that action from the diagnostic's rule identifier. The draft SHALL stay in the panel.

#### Scenario: Two routes share a credential
- **WHEN** a draft gives `githubUpstream` and `githubIdentity` the credential `github.daily` and the user saves
- **THEN** the panel shows `a credential name cannot be shared between these routes or signing roles`
- **AND** the panel names both routes and offers to edit `githubUpstream`
- **AND** `config.json` is unchanged and the draft is still open

### Requirement: A save stops when the file changed on disk
The panel SHALL refuse to replace a `config.json` that changed after the panel read it. The panel SHALL state that the file changed outside the panel and offer to load the file and discard the draft.

#### Scenario: An agent edits the file while a draft is open
- **WHEN** another program changes `config.json` after the panel read it and the user saves a draft
- **THEN** the file keeps the other program's change
- **AND** the panel offers to load the file and discard the draft

### Requirement: An invalid file is reported, not shown
When the broker rejects the `config.json` on disk, the panel SHALL show the broker's diagnostic and the path of the file, and SHALL NOT show the file's contents. The panel SHALL offer to check the file again and to replace the file with a new configuration.

#### Scenario: A hand edit left an unknown setting
- **WHEN** a user opens the panel and `config.json` holds an unknown setting
- **THEN** the panel shows `config.json has an unknown setting` and the path of the file
- **AND** no setting or value from the file appears in the panel

### Requirement: Each message states what happened and what to do
Every error and warning in the panel SHALL state what happened and SHALL offer or name the next action. A message SHALL use the words store, isle, credential, and route as the broker's documentation defines them.

#### Scenario: The broker program does not run
- **WHEN** the extension service cannot run the installed broker program
- **THEN** the panel states that the broker did not answer and that the draft is still in the panel
- **AND** the panel offers to try again and to copy the draft as JSON

### Requirement: The form runs in any host that provides four operations
The configuration form SHALL depend on its host only for four operations: load the schema and the configuration, check a draft, save a draft, and scan the Mac. A host that provides them SHALL be able to show the form without OpenChamber.

#### Scenario: A host other than OpenChamber
- **WHEN** a page provides the four operations from a stub and mounts the form
- **THEN** a user can edit a route, review the change, and save it through the stub
