# secret-stores Specification

## Purpose
Defines how the broker obtains its credentials from secret stores: how stores and their isles are configured, how an isle maps the credential names that routes use, and how each isle unlocks, expires, and locks on its own.

## Requirements

### Requirement: Stores are configured by type
`config.json` SHALL hold a `stores` object. Each key is a supported store type, and its value holds that store's isles. The supported types are `keeper`, `keychain`, and `onepassword`. The broker SHALL reject a `config.json` that names an unsupported store type or an unknown setting. While `config.json` is rejected, the broker SHALL offer no unlock method and SHALL keep every unlocked isle.

#### Scenario: A supported store is configured
- **WHEN** `config.json` holds `stores.keeper` with one valid isle
- **THEN** the broker offers the unlock methods of that isle

#### Scenario: Two store types are configured
- **WHEN** `config.json` holds `stores.keeper` with one valid isle and `stores.keychain` with one valid isle
- **THEN** the broker offers the unlock methods of both isles

#### Scenario: Keeper and 1Password are configured
- **WHEN** `config.json` holds `stores.keeper` with the isle `work` and `stores.onepassword` with the isle `personal`
- **THEN** the broker offers the unlock methods of `keeper/work` and `onepassword/personal`

#### Scenario: An unsupported store type is configured
- **WHEN** an isle is unlocked and `config.json` is changed to hold `stores.example`
- **THEN** Work Status offers no unlock method
- **AND** the unlocked isle and its deadline are unchanged

#### Scenario: A setting of the removed 1Password route
- **WHEN** `config.json` holds a top-level `account`, `bootstrap`, or `own`
- **THEN** the broker rejects `config.json` and offers no unlock method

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
- **WHEN** `githubIdentities.LOGIN.credential` is `github.daily`, it is the only route, the isle that maps it is unlocked, and a user runs `agent-credentials-broker identity`
- **THEN** the broker uses the value that the isle supplied for `github.daily`

#### Scenario: The credential's isle is locked
- **WHEN** `githubIdentities.LOGIN.credential` is `github.daily`, it is the only route, the isle `keeper/personal` that maps it is locked, another isle is unlocked, and a user runs `agent-credentials-broker identity`
- **THEN** the command exits with code 75

#### Scenario: A route names a credential that no isle maps
- **WHEN** `githubIdentities.LOGIN.signingCredential` is `git.signing` and no isle maps `git.signing`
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
An isle SHALL lock when its deadline passes, and a user SHALL be able to lock one isle without changing another. `agent-credentials-broker lock` and **Lock now** SHALL lock every isle. A named lock SHALL succeed for a configured isle that is already locked and exit 77 for an unknown isle in valid configuration. An active or pending isle SHALL remain lockable after the owner changes the file.

#### Scenario: One isle expires
- **WHEN** `keeper/work` expires while `keeper/personal` is unlocked
- **THEN** operations that use `keeper/personal` credentials keep working
- **AND** operations that use `keeper/work` credentials exit with code 75

#### Scenario: Lock everything
- **WHEN** two isles are unlocked and a user runs `agent-credentials-broker lock`
- **THEN** `agent-credentials-broker status` prints `"state":"locked"`

#### Scenario: The isle name is mistyped
- **WHEN** the configuration is valid and the user runs `lock keeper/typo` for a nonexistent isle
- **THEN** the command exits with code 77 and says the isle is unknown
- **AND** every lease and pending unlock remains unchanged

#### Scenario: The owner locks after a bad edit
- **WHEN** `keeper/work` is unlocked and `config.json` becomes invalid
- **THEN** `lock keeper/work` still succeeds and ends the lease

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
The Work Status page SHALL encrypt an unlock input for the running daemon before the input leaves the page, and SHALL clear the input field on submit. Every input method SHALL carry an input of 1 to 4,096 bytes of UTF-8. The daemon SHALL reject an input that does not have the form that the method defines, before it contacts the store.

#### Scenario: An input is submitted
- **WHEN** a user submits an input for an input method in Work Status
- **THEN** the request that leaves the page contains ciphertext and no part of the input in plain text
- **AND** the input field is empty

#### Scenario: An input has the wrong form
- **WHEN** a user submits text that does not have the form that the method defines
- **THEN** the unlock fails without a request to the store

#### Scenario: A long input
- **WHEN** a user submits an input of 1,000 bytes for an input method
- **THEN** the store receives the same 1,000 bytes

#### Scenario: An input over the limit
- **WHEN** a user submits an input of more than 4,096 bytes
- **THEN** Work Status shows **This input is too long.**
- **AND** nothing is sent to the daemon

### Requirement: A failed unlock names its cause
When an unlock fails, Work Status SHALL show the fixed configuration or store diagnostic for the cause, when available. For other causes it SHALL show the method's failure text. No failure text SHALL include provider output or a configuration value.

#### Scenario: A cause that the store names
- **WHEN** a store type defines the text **EXAMPLE CAUSE TEXT** for a cause and an unlock fails with that cause
- **THEN** Work Status shows **EXAMPLE CAUSE TEXT**

#### Scenario: The file becomes invalid before unlock
- **WHEN** a user selects an unlock method and the daemon rereads newly invalid configuration
- **THEN** the unlock is refused with the fixed configuration diagnostic, without reading the store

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

### Requirement: A locked operation names the isle to unlock
When an operation stops because the isle that maps its credential is locked or expired, the broker SHALL print one line on standard error that names that isle as `TYPE/NAME` and says to unlock it in Work Status. This SHALL hold for Git through the broker's credential helper, a commit through the broker's signer, routed `gh`, `gh-agent`, `remote-head`, and `identity`; the last four SHALL exit with code 75. The line SHALL hold no provider output and no credential value.

#### Scenario: A push while the work isle is locked
- **WHEN** `keeper/work` maps the Bitbucket credential, `keeper/work` is locked, `keeper/personal` is unlocked, and an agent runs `git push` in a checkout routed to `WORKSPACE/REPO`
- **THEN** the push fails, and Git's output includes a line that names `keeper/work` and Work Status
- **AND** Git receives no token from the broker, and no other credential helper or SSH key is asked

#### Scenario: A commit while the signing isle is locked
- **WHEN** `keeper/work` maps `work.signing`, `keeper/work` is locked, and an agent commits in a checkout routed through `bitbucketGit` with `signingCredential` `work.signing`
- **THEN** `git commit` fails, creates no commit, and its output includes a line that names `keeper/work`

#### Scenario: Routed gh while the personal isle is locked
- **WHEN** `keeper/personal` maps `githubIdentities.LOGIN.credential`, `keeper/personal` is locked, and an agent runs `gh api user` in a checkout that `githubIdentities.LOGIN.gitCredentialRepositories` grants
- **THEN** the command exits with code 75
- **AND** standard error names `keeper/personal`

### Requirement: An unreachable broker is not reported as locked
When an operation cannot reach the broker daemon, it SHALL print one line on standard error that says the broker is not running, and SHALL NOT say to unlock an isle. Routed `gh`, `gh-agent`, `remote-head`, and `identity` SHALL exit with code 69. Git through the broker's credential helper SHALL fail without asking another helper, an SSH key, or a terminal prompt.

#### Scenario: The daemon is stopped
- **WHEN** no `agent-credentials-broker serve` process runs and an agent runs `git fetch` in a routed checkout
- **THEN** the fetch fails, and Git's output includes a line that says the broker is not running
- **AND** no SSH connection is made

#### Scenario: Routed gh with the daemon stopped
- **WHEN** no `agent-credentials-broker serve` process runs and an agent runs `gh api user` in a routed checkout
- **THEN** the command exits with code 69, and standard error names no isle

### Requirement: Work Status requires a private broker socket directory
Before connecting to the broker socket, the Work Status service SHALL require its containing directory to be a real directory owned by the current user with mode `0700`. It SHALL not connect through a symbolic link. On rejection, Work Status SHALL show **The broker socket directory must be owned by this user with mode 0700 and must not be a symbolic link.**

#### Scenario: The socket directory fails the check
- **WHEN** the socket directory has the wrong owner or mode, is not a directory, or is a symbolic link
- **THEN** Work Status shows the fixed diagnostic, requests no input key, and submits no unlock to that socket

#### Scenario: A first start has no state directory
- **WHEN** Work Status checks status with the default socket before the daemon has created its state directory
- **THEN** the service can start the daemon and connects only after the directory passes the check

### Requirement: Each lease value is bound to the configuration that loaded it
A value loaded for an isle, locator, and credential purpose SHALL only serve that binding. If the active configuration changes the binding, operations selecting it SHALL stop with code 75 and name the owning isle until it renews. Unchanged bindings SHALL retain their existing lease.

#### Scenario: A different isle renews first
- **WHEN** a credential name is repurposed or its locator changes and another isle renews
- **THEN** operations for the changed credential stop until its isle renews
- **AND** unchanged credentials remain usable
