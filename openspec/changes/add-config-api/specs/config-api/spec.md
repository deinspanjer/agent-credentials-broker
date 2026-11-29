# Spec Delta

## Purpose

Defines the operations through which a program reads, checks, and saves the broker's configuration, learns what the Mac offers for setup, and gets a summary to display.

## ADDED Requirements

### Requirement: The broker returns the configuration as data
The broker SHALL return the contents of `config.json` together with a hash of the file when the file passes the broker's check. When the file fails the check, the broker SHALL return the failed rules and SHALL NOT return the contents. When no file exists, the broker SHALL report that no configuration exists.

#### Scenario: A valid file
- **WHEN** `config.json` holds one valid isle and one valid route and a client reads the configuration
- **THEN** the reply holds that isle, that route, and the file's hash

#### Scenario: An invalid file
- **WHEN** `config.json` holds an unknown key and a client reads the configuration
- **THEN** the reply names the failed rule
- **AND** the reply holds neither the key nor any value from the file

#### Scenario: No file
- **WHEN** no `config.json` exists and a client reads the configuration
- **THEN** the reply says that no configuration exists

### Requirement: A draft check reports every failed rule
The broker SHALL check a draft with the rules it applies to `config.json` and SHALL return every failed rule. Each failed rule SHALL carry a stable identifier, the setting it concerns, and fixed text. A reply SHALL NOT repeat a value from the draft. A check SHALL NOT change `config.json`, open a store, or contact a provider.

#### Scenario: Two problems in one draft
- **WHEN** a draft has a route whose credential no isle maps and a `leaseHours` of `0`
- **THEN** the reply holds two failed rules, one for the route's credential and one for the lease length
- **AND** each names its setting

#### Scenario: A valid draft
- **WHEN** a client checks a draft that the broker would accept as `config.json`
- **THEN** the reply holds no failed rule

#### Scenario: A draft with a private value in a wrong place
- **WHEN** a draft holds the text `EXAMPLE-PRIVATE-TEXT` under an unknown key
- **THEN** the reply reports an unknown setting
- **AND** `EXAMPLE-PRIVATE-TEXT` does not appear in the reply

### Requirement: A save replaces the file only after a check and only if it is unchanged
A save SHALL take a draft and the hash that the client last read. The broker SHALL replace `config.json` only when the draft passes the check and the file's current hash equals the given hash. The replacement SHALL be atomic, and the file SHALL be readable and writable by the owner only. A refused save SHALL leave the file as it was. A first save, when no file exists, SHALL create the file.

#### Scenario: An accepted save
- **WHEN** a client saves a valid draft with the hash of the current file
- **THEN** `config.json` holds the draft
- **AND** the reply holds the new hash

#### Scenario: The draft fails the check
- **WHEN** a client saves a draft with a failed rule
- **THEN** `config.json` is unchanged
- **AND** the reply holds the failed rules

#### Scenario: The file changed since the client read it
- **WHEN** another program changes `config.json` after a client read it, and the client then saves a valid draft with the old hash
- **THEN** `config.json` keeps the other program's contents
- **AND** the reply says that the file changed

#### Scenario: The first save
- **WHEN** no `config.json` exists and a client saves a valid draft
- **THEN** the file exists, holds the draft, and only the owner can read it

### Requirement: Detection reports each supported store with a state
Detection SHALL report every store type that the broker supports with one state: *ready* when the store's one-step unlock method works on this Mac, *partly set up* when the store is present and only an input method works, *not installed* when the store's program is absent, and *unavailable* when a built-in store cannot be used. An unavailable store SHALL carry a reason. A partly set up store SHALL name the method that works now.

#### Scenario: A Mac with no password manager
- **WHEN** neither Keeper Commander nor the 1Password desktop app is installed and the build is signed for Keychain access
- **THEN** detection reports `keychain` as ready and `keeper` and `onepassword` as not installed

#### Scenario: A password manager without its one-step method
- **WHEN** the 1Password desktop app is installed and its app integration is off
- **THEN** detection reports `onepassword` as partly set up and names the service account token as the method that works

#### Scenario: A build that cannot use the Keychain
- **WHEN** the broker's build is not signed for Keychain access
- **THEN** detection reports `keychain` as unavailable, with that reason

### Requirement: Detection reports tools and Mac capabilities
Detection SHALL report the path and version of Git, the paths of the provider CLIs that it finds, whether the Mac has Touch ID, and the macOS version. A tool that is absent SHALL be reported as not found.

#### Scenario: A provider CLI is absent
- **WHEN** `git` and `gh` are installed and `bkt` is not
- **THEN** detection reports the paths of `git` and `gh` and reports `bkt` as not found

#### Scenario: A Mac without Touch ID
- **WHEN** the Mac has no Touch ID sensor
- **THEN** detection reports that Touch ID is absent

### Requirement: Detection changes nothing and uses no credential
Detection SHALL NOT change a file, open a store, read a lease value, or raise an approval prompt of a store or of macOS.

#### Scenario: Detection with a password manager installed
- **WHEN** the 1Password desktop app is installed and a client runs detection
- **THEN** 1Password shows no approval prompt
- **AND** no file under the broker's state directory changes

### Requirement: The summary describes isles and routes without locators
The broker SHALL return a summary for display: each isle with its store type, name, lease state, and deadline when unlocked, and each route with its kind, account, repository grants, credential name, and isle. The summary SHALL hold no store locator and no credential value. With an invalid `config.json`, the summary SHALL hold the failed rules in place of isles and routes.

#### Scenario: One unlocked isle with one route
- **WHEN** the isle `keychain/default` is unlocked and `githubIdentity` grants `LOGIN/*` with the credential `github.daily`
- **THEN** the summary shows `keychain/default` as unlocked with its deadline
- **AND** shows a GitHub route for `LOGIN` that grants `LOGIN/*` with `github.daily` from `keychain/default`

#### Scenario: A Keeper isle
- **WHEN** a Keeper isle maps `github.daily` to the field label `EXAMPLE LABEL` in the record `RECORD-UID`
- **THEN** the summary holds neither `EXAMPLE LABEL` nor `RECORD-UID`
