# Spec Delta

## Purpose

Defines how the broker obtains its credentials from secret stores: how stores and their isles are configured, how an isle maps the credential names that routes use, and how each isle unlocks, expires, and locks on its own.

## ADDED Requirements

### Requirement: Stores are configured by type
`config.json` SHALL hold a `stores` object. Each key is a supported store type, and its value holds that store's isles. The supported type is `keeper`. The broker SHALL reject a `config.json` that names an unsupported store type or an unknown setting. While `config.json` is rejected, the broker SHALL offer no unlock method and SHALL keep every unlocked isle.

#### Scenario: A supported store is configured
- **WHEN** `config.json` holds `stores.keeper` with one valid isle
- **THEN** the broker offers the unlock methods of that isle

#### Scenario: An unsupported store type is configured
- **WHEN** an isle is unlocked and `config.json` is changed to hold `stores.example`
- **THEN** Work Status offers no unlock method
- **AND** the unlocked isle and its deadline are unchanged

### Requirement: A store holds named isles
Each store SHALL hold an `isles` object with at least one entry. Each key is an isle name that the user chooses, and its value holds the isle's settings in the form that the store type defines. The broker SHALL identify an isle as `TYPE/NAME`.

#### Scenario: One isle
- **WHEN** `config.json` holds `stores.keeper.isles.default` and nothing else under `stores`
- **THEN** `agent-credentials-broker status` names the isle `keeper/default` once it is unlocked

#### Scenario: A store with no isle
- **WHEN** `stores.keeper.isles` is empty or absent
- **THEN** the broker rejects `config.json` and offers no unlock method

### Requirement: An isle maps credential names to locators
Each isle SHALL hold a `fields` object with at least one entry. Each key is a credential name that the user chooses. Each value is the locator of one secret in that store, in the form that the store type defines. A credential name SHALL be mapped by one isle only, across all stores.

#### Scenario: An isle maps several credentials
- **WHEN** an isle maps `github.daily` and `git.signing` and a user unlocks that isle
- **THEN** the lease holds a value for `github.daily` and a value for `git.signing`
- **AND** the lease holds no other secret from the store

#### Scenario: Two isles map the same credential name
- **WHEN** two isles in `config.json`, in the same store or in different stores, both map `github.daily`
- **THEN** the broker rejects `config.json` and offers no unlock method

### Requirement: Routes select credentials by name
A route in `config.json` SHALL name its credential by credential name. The broker SHALL reject a `config.json` in which a route names a credential that no isle maps. An operation SHALL behave the same whichever store supplied its credential. An operation whose credential is in a locked isle SHALL exit with code 75.

#### Scenario: A route uses a credential from an unlocked isle
- **WHEN** `githubIdentity.credential` is `github.daily`, the isle that maps it is unlocked, and a user runs `agent-credentials-broker identity`
- **THEN** the broker uses the value that the isle supplied for `github.daily`

#### Scenario: The credential's isle is locked
- **WHEN** `githubIdentity.credential` is `github.daily`, the isle `keeper/personal` that maps it is locked, another isle is unlocked, and a user runs `agent-credentials-broker identity`
- **THEN** the command exits with code 75

#### Scenario: A route names a credential that no isle maps
- **WHEN** `gitSigningCredential` is `git.signing` and no isle maps `git.signing`
- **THEN** the broker rejects `config.json` and offers no unlock method

### Requirement: Each isle unlocks on its own
An unlock or a renewal SHALL read exactly one isle, through one of that isle's unlock methods. Success SHALL replace that isle's values and set its deadline to the time of the unlock plus the isle's lease length. A failure SHALL leave that isle's values and deadline unchanged. An unlock or a renewal of one isle SHALL NOT change another isle.

#### Scenario: Two isles unlock at different times
- **WHEN** the lease length is 8 hours, a user unlocks `keeper/work` at 09:00, and unlocks `keeper/personal` at 10:00
- **THEN** `keeper/work` expires at 17:00 and `keeper/personal` expires at 18:00

#### Scenario: A failed renewal
- **WHEN** `keeper/work` and `keeper/personal` are unlocked and a renewal of `keeper/personal` cannot read its record
- **THEN** both isles keep the values and the deadlines that they had before the renewal

### Requirement: Lease length is configurable
`leaseHours` at the top level of `config.json` SHALL set the lease length of every isle, as a whole number of hours of at least 1. Without it, the lease length SHALL be 8 hours. `leaseHours` in an isle's settings SHALL override the top-level value for that isle.

#### Scenario: The default
- **WHEN** `config.json` has no `leaseHours` and a user unlocks an isle at 09:00
- **THEN** the isle expires at 17:00

#### Scenario: An isle overrides the default
- **WHEN** `leaseHours` is 8, `stores.keeper.isles.work.leaseHours` is 2, and a user unlocks `keeper/work` at 09:00
- **THEN** `keeper/work` expires at 11:00

#### Scenario: An invalid length
- **WHEN** `leaseHours` is 0, negative, or not a whole number
- **THEN** the broker rejects `config.json`

### Requirement: Isles lock on their own or together
An isle SHALL lock when its deadline passes, and a user SHALL be able to lock one isle. Locking one isle SHALL NOT change another isle. `agent-credentials-broker lock` and **Lock now** in Work Status SHALL lock every isle.

#### Scenario: One isle expires
- **WHEN** `keeper/work` expires while `keeper/personal` is unlocked
- **THEN** operations that use `keeper/personal` credentials keep working
- **AND** operations that use `keeper/work` credentials exit with code 75

#### Scenario: Lock everything
- **WHEN** two isles are unlocked and a user runs `agent-credentials-broker lock`
- **THEN** `agent-credentials-broker status` prints `"state":"locked"`

### Requirement: Status reports each unlocked isle
`agent-credentials-broker status` SHALL print `"state":"unlocked"` while at least one isle is unlocked, and `"state":"locked"` otherwise. While unlocked, it SHALL print `expires`, the soonest deadline among the unlocked isles, and `isles`, a list with the name and the deadline of each unlocked isle.

#### Scenario: Two unlocked isles
- **WHEN** `keeper/work` is unlocked until 17:00 and `keeper/personal` until 18:00
- **THEN** `status` prints `"state":"unlocked"`, an `expires` of 17:00, and both isles with their deadlines in `isles`

### Requirement: Each locator resolves to exactly one value
An unlock SHALL fail when a mapped locator matches no secret, matches more than one secret, or matches a secret that is empty or has more than one value. The broker SHALL NOT use another secret in its place.

#### Scenario: A locator matches nothing
- **WHEN** an isle maps `github.daily` to a locator that matches no secret and a user unlocks that isle
- **THEN** the unlock fails
- **AND** no credential from that read enters the lease

### Requirement: An isle unlocks through local and input methods
Each store type SHALL define the unlock methods of its isles. A local method needs no input: the daemon reads the store on the Mac. An input method takes one secret that the user submits in Work Status.

#### Scenario: A local method
- **WHEN** a user unlocks an isle through its local method
- **THEN** Work Status asks for no input

#### Scenario: An input method
- **WHEN** a user selects an input method in Work Status
- **THEN** Work Status shows one input field for that method

### Requirement: An unlock input travels sealed
The Work Status page SHALL encrypt an unlock input for the running daemon before the input leaves the page, and SHALL clear the input field on submit. The daemon SHALL reject an input that does not have the form that the method defines, before it contacts the store.

#### Scenario: An input is submitted
- **WHEN** a user submits an input for an input method in Work Status
- **THEN** the request that leaves the page contains ciphertext and no part of the input in plain text
- **AND** the input field is empty

#### Scenario: An input has the wrong form
- **WHEN** a user submits text that does not have the form that the method defines
- **THEN** the unlock fails without a request to the store

### Requirement: A failed unlock names its cause
When an unlock fails, Work Status SHALL show the failure text that the store type defines for the cause, such as a wrong password or a missing secret. For a cause that the store type does not name, Work Status SHALL show the method's failure text. Every failure text SHALL be fixed: it SHALL NOT include provider output.

#### Scenario: A cause that the store names
- **WHEN** a store type defines the text **EXAMPLE CAUSE TEXT** for a cause and an unlock fails with that cause
- **THEN** Work Status shows **EXAMPLE CAUSE TEXT**

### Requirement: Work Status with one isle
With one configured isle, Work Status SHALL show **Locked** or **Unlocked until** and a time. The main button SHALL be **Unlock w/** and the label of the isle's first local method while locked, or of its first input method when it has no local method, and **Lock now** while unlocked. The other methods SHALL be under the arrow beside it, as **Unlock w/ LABEL** or **Renew w/ LABEL**.

#### Scenario: One isle, broker locked
- **WHEN** `config.json` holds one isle with a local method and an input method, and the isle is locked
- **THEN** the main button unlocks through the local method
- **AND** the input method is under the arrow beside the main button

#### Scenario: No store is configured
- **WHEN** `config.json` holds no store
- **THEN** Work Status shows **Locked** and the message **No store in config.json.**
- **AND** Work Status offers no unlock method

### Requirement: Work Status with several isles
With more than one configured isle, Work Status SHALL show how many isles are unlocked and the soonest deadline. The main button SHALL be **Unlock all on this Mac** when every locked isle has a local method, **Lock now** when every isle is unlocked, and **Unlock…** otherwise, which opens the menu. The menu SHALL offer, per isle, its methods as **NAME: Unlock w/ LABEL** or **NAME: Renew w/ LABEL**, and **NAME: Lock** for an unlocked isle.

#### Scenario: Unlock all on this Mac
- **WHEN** two Keeper isles are locked and a user selects **Unlock all on this Mac**
- **THEN** the broker unlocks each isle through its local method
- **AND** an isle that fails stays locked while the other unlocks

#### Scenario: Partly unlocked
- **WHEN** `keeper/work` is unlocked until 17:00 and `keeper/personal` is locked
- **THEN** Work Status shows **1 of 2 isles unlocked** and 17:00
