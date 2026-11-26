# external-programs Specification

## Purpose
Defines how the broker finds the external programs that it runs: the GitHub CLI, which receives a credential, and Keeper Commander, which reads a store.

## Requirements

### Requirement: The broker finds a program in a standard location or at a configured path
For each of `gh`, `bkt`, and `keeper`, the broker SHALL run the absolute path in `tools.gh`, `tools.bkt`, or `tools.keeper` in `config.json` when the key is present. Without the key, the broker SHALL run the first that exists of `/opt/homebrew/bin/NAME` and `/usr/local/bin/NAME`. The broker SHALL NOT search the `PATH` of the calling shell. A change to `tools` SHALL take effect at the next unlock or renewal.

#### Scenario: Homebrew on an Intel Mac
- **WHEN** `gh` exists only at `/usr/local/bin/gh`, `config.json` has no `tools` key, and an agent runs `gh api user --jq .login` during a lease in a routed checkout of `YOUR_LOGIN/REPO`
- **THEN** the command prints `YOUR_LOGIN`

#### Scenario: A configured path
- **WHEN** `tools.keeper` is `/Users/EXAMPLE/.local/bin/keeper`, that file is Keeper Commander, and a user selects **Unlock w/ Keeper**
- **THEN** the broker reads the record through that program

#### Scenario: A configured Bitbucket CLI
- **WHEN** `tools.bkt` is `/Users/EXAMPLE/.local/bin/bkt`, that file is the Bitbucket CLI, and an agent runs `bkt pr list` during a lease in a routed checkout of `WORKSPACE/REPO`
- **THEN** the broker runs that program

#### Scenario: A path that is not absolute
- **WHEN** `tools.gh` or `tools.bkt` is a bare name such as `gh` and a user starts an unlock
- **THEN** the unlock fails
- **AND** the active lease and its deadline are unchanged

### Requirement: A missing program fails the operation that needs it
When the program for an operation exists at neither the configured path nor a standard location, the operation SHALL fail with a message that names the `tools` key. `gh` and `bkt` in a routed agent shell SHALL exit with code 69. An unlock through Keeper Commander SHALL fail and leave the active lease unchanged. Operations that do not need the program SHALL work.

#### Scenario: gh is not installed
- **WHEN** no GitHub CLI exists at a standard location, `config.json` has no `tools.gh`, and an agent runs `gh pr list` during a lease in a routed checkout
- **THEN** the command exits with code 69
- **AND** the message on standard error names `tools.gh`

#### Scenario: bkt is not installed
- **WHEN** no Bitbucket CLI exists at a standard location, `config.json` has no `tools.bkt`, and an agent runs `bkt pr list` during a lease in a routed checkout
- **THEN** the command exits with code 69
- **AND** the message on standard error names `tools.bkt`

#### Scenario: gh is not installed and Git is used
- **WHEN** no GitHub CLI exists and a user runs `git push` in a routed checkout during a lease
- **THEN** the push uses the broker's credential helper as usual
