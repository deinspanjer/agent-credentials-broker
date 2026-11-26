## MODIFIED Requirements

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

### Requirement: A failed unlock names its cause
When an unlock fails, Work Status SHALL show the fixed configuration or store diagnostic for the cause, when available. For other causes it SHALL show the method's failure text. No failure text SHALL include provider output or a configuration value.

#### Scenario: A cause that the store names
- **WHEN** a store type defines the text **EXAMPLE CAUSE TEXT** for a cause and an unlock fails with that cause
- **THEN** Work Status shows **EXAMPLE CAUSE TEXT**

#### Scenario: The file becomes invalid before unlock
- **WHEN** a user selects an unlock method and the daemon rereads newly invalid configuration
- **THEN** the unlock is refused with the fixed configuration diagnostic, without reading the store
