# config-api Specification

## Purpose
Defines how a program reads, checks, and saves the broker's configuration with the broker's own rules, and what detection reports about the Mac.

## Requirements

### Requirement: A program reads the configuration as data
The configuration package SHALL return the contents of `config.json` together with the SHA-256 of the file when the file passes the check. When the file fails the check, it SHALL return the failures and SHALL NOT return the contents. When no file exists, it SHALL report that no configuration exists.

#### Scenario: A valid file
- **WHEN** `config.json` holds one valid isle and one valid route and a program reads the configuration
- **THEN** the result holds that isle, that route, and the file's hash

#### Scenario: An invalid file
- **WHEN** `config.json` holds an unknown key `EXAMPLE_KEY` with the value `EXAMPLE-PRIVATE-TEXT` and a program reads the configuration
- **THEN** the result holds the `unknown-setting` failure with the path `EXAMPLE_KEY`
- **AND** the result holds no value from the file

#### Scenario: No file
- **WHEN** no `config.json` exists and a program reads the configuration
- **THEN** the result says that no configuration exists

### Requirement: A check stops at a parse failure
A check SHALL first parse the draft. When the bytes are not one JSON value, including a value followed by trailing text, the check SHALL report one `invalid-config` failure and stop. Otherwise it SHALL report every repeated key at any depth as `duplicate-key`, and SHALL stop when it reports one.

#### Scenario: Text after the JSON value
- **WHEN** a draft is a valid JSON object followed by `}`
- **THEN** the check reports one `invalid-config` failure and nothing else

#### Scenario: Two repeated keys
- **WHEN** a draft repeats `leaseHours` at the top level and `record` in one Keeper isle, and also has an unknown key
- **THEN** the check reports two `duplicate-key` failures, one per repeated key, and no `unknown-setting` failure

### Requirement: A check reports every schema failure, then every relation failure
After the parse, a check SHALL report every failure of shape, type, range, name, and per-store setting. Only when there is none SHALL it check relations, and it SHALL then report every failure of cross-reference, uniqueness, overlap, credential role, and signing pair.

#### Scenario: A schema failure and a relation failure
- **WHEN** a draft has `leaseHours` `0` and a route whose credential no isle maps
- **THEN** the check reports the `lease-hours` failure only

#### Scenario: Two relation failures
- **WHEN** a draft passes the schema, a route's credential is mapped by no isle, and two routes grant `EXAMPLE-ORG/REPO`
- **THEN** the check reports an `unmapped-credential` failure and a `github-identity-overlap` failure

#### Scenario: A valid draft
- **WHEN** a program checks a draft that the broker would accept as `config.json`
- **THEN** the check reports no failure

### Requirement: A failure names its rule and place and holds no value
Each failure SHALL hold a stable rule identifier, a path, and the rule's fixed text. A path SHALL hold keys from the file, including unknown keys, and SHALL NOT hold a value from the file. A check SHALL NOT change a file, open a store, or contact a provider.

#### Scenario: A private value under an unknown key
- **WHEN** a draft holds the text `EXAMPLE-PRIVATE-TEXT` under the unknown key `EXAMPLE_KEY`
- **THEN** the failure has the rule `unknown-setting` and the path `EXAMPLE_KEY`
- **AND** `EXAMPLE-PRIVATE-TEXT` appears in no failure

### Requirement: A failure's path is the keys to the setting
A failure's path SHALL be the keys from the top of the file to the setting, joined with `.`. A list entry's segment SHALL be its index, from 0. A segment that holds a character other than an ASCII letter, a digit, `_`, or `-` SHALL be written as a JSON string. A failure of the whole file SHALL have the path `.`.

#### Scenario: A lease length in an isle
- **WHEN** `stores.keeper.isles.work.leaseHours` is `0`
- **THEN** the failure has the rule `lease-hours` and the path `stores.keeper.isles.work.leaseHours`

#### Scenario: A credential name with a dot
- **WHEN** an isle `work` in `stores.keychain` maps the credential `github.daily` to an empty item name
- **THEN** the failure's path is `stores.keychain.isles.work.fields."github.daily"`

### Requirement: One rule covers each kind of failure across routes
A credential name that no isle maps SHALL fail the one rule `unmapped-credential`, whichever route or signing setting names it. A GitHub App's repositories of more than one owner SHALL fail the one rule `grant-owner`. The failure's path SHALL name the route.

#### Scenario: Two routes name unmapped credentials
- **WHEN** `githubIdentities.work.credential` and `bitbucketGit.credential` name credentials that no isle maps
- **THEN** the check reports two `unmapped-credential` failures with the paths `githubIdentities.work.credential` and `bitbucketGit.credential`

### Requirement: The check refuses what the daemon's load refuses
A whole-number setting, `leaseHours`, `appId`, or `installationId`, SHALL be decoded as a plain integer, as the daemon's load decodes it. A number written with a fraction or an exponent SHALL fail the check under the setting's own rule, `lease-hours` or `github-app`, with the setting's path and the rule's fixed text. The failure SHALL hold no part of the number. The check and the daemon's load SHALL accept the same files.

#### Scenario: A lease length written with a fraction
- **WHEN** `stores.keeper.isles.work.leaseHours` is `8.0`
- **THEN** the check reports `lease-hours` at `stores.keeper.isles.work.leaseHours` with the text `leaseHours must be a whole number from 1 to 2562047`
- **AND** the daemon offers no unlock method while the file holds it

#### Scenario: An App ID with an exponent
- **WHEN** `githubApps.bot.appId` is `1e5`
- **THEN** the check reports `github-app` at `githubApps.bot.appId`

#### Scenario: A fractional lease length
- **WHEN** `leaseHours` is `8.5`
- **THEN** the check reports a `lease-hours` failure

### Requirement: A save replaces the file only after a check and only if it is unchanged
A save SHALL take a draft and the hash that the program last read. The configuration package SHALL replace `config.json` only when the draft passes the check and the file's current hash equals the given hash. The replacement SHALL be atomic, and the file SHALL be readable and writable by the owner only. A refused save SHALL leave the file as it was. A first save, with no hash, SHALL create the file only when none exists.

#### Scenario: An accepted save
- **WHEN** a program saves a valid draft with the hash of the current file
- **THEN** `config.json` holds the draft
- **AND** the result holds the new hash

#### Scenario: The draft fails the check
- **WHEN** a program saves a draft with a failure
- **THEN** `config.json` is unchanged
- **AND** the result holds the failures

#### Scenario: The file changed since the program read it
- **WHEN** another program changes `config.json` after a program read it, and the program then saves a valid draft with the old hash
- **THEN** `config.json` keeps the other program's contents
- **AND** the result says that the file changed

#### Scenario: The first save
- **WHEN** no `config.json` exists and a program saves a valid draft with no hash
- **THEN** the file exists, holds the draft, and only the owner can read it

### Requirement: Detection reports facts on disk
Detection SHALL report: the path of Keeper Commander or that it was not found; whether the 1Password desktop app is installed; whether the Keychain store is usable by the running program, or unavailable with a reason; the path and version of Git or that it was not found; the path of each provider CLI or that it was not found; and whether Touch ID is available now.

#### Scenario: A Mac with no password manager
- **WHEN** neither Keeper Commander nor the 1Password desktop app is installed and the running program is signed for the broker's Keychain access group
- **THEN** detection reports Keeper Commander as not found, the 1Password app as not installed, and the Keychain as usable

#### Scenario: A program that cannot use the Keychain
- **WHEN** the running program is not signed for the broker's Keychain access group
- **THEN** detection reports the Keychain as unavailable, with that reason

#### Scenario: A provider CLI is absent
- **WHEN** `git` and `gh` are installed and `bkt` is not
- **THEN** detection reports the paths of `git` and `gh`, the version of `git`, and `bkt` as not found

#### Scenario: Touch ID not available now
- **WHEN** the Mac has no Touch ID sensor, or its sensor is not available now
- **THEN** detection reports that Touch ID is not available now

### Requirement: Detection changes nothing and raises no prompt
Detection SHALL NOT change a file, run Keeper Commander or the 1Password app, open a store, read a lease value, or raise a prompt of a store or of macOS.

#### Scenario: Detection with a password manager installed
- **WHEN** the 1Password desktop app and Keeper Commander are installed and a program runs detection
- **THEN** neither shows a prompt, and Keeper Commander does not run
- **AND** no file under the broker's state directory changes
