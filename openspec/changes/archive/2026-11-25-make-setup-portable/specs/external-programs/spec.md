# Spec Delta

## Purpose

Defines how the broker finds the external programs that it runs: the GitHub CLI, which receives a credential, and Keeper Commander, which reads a store.

## ADDED Requirements

### Requirement: The broker finds a program in a standard location or at a configured path
For each of `gh` and `keeper`, the broker SHALL run the absolute path in `tools.gh` or `tools.keeper` in `config.json` when the key is present. Without the key, the broker SHALL run the first that exists of `/opt/homebrew/bin/NAME` and `/usr/local/bin/NAME`. The broker SHALL NOT search the `PATH` of the calling shell. A change to `tools` SHALL take effect at the next unlock or renewal.

#### Scenario: Homebrew on an Intel Mac
- **WHEN** `gh` exists only at `/usr/local/bin/gh`, `config.json` has no `tools` key, and a user runs `gh-agent own api user --jq .login` during a lease
- **THEN** the command prints the configured login

#### Scenario: A configured path
- **WHEN** `tools.keeper` is `/Users/EXAMPLE/.local/bin/keeper`, that file is Keeper Commander, and a user selects **Unlock w/ Keeper**
- **THEN** the broker reads the record through that program

#### Scenario: A path that is not absolute
- **WHEN** `tools.gh` is `gh` and a user starts an unlock
- **THEN** the unlock fails
- **AND** the active lease and its deadline are unchanged

### Requirement: A missing program fails the operation that needs it
When the program for an operation exists at neither the configured path nor a standard location, the operation SHALL fail with a message that names the `tools` key. `gh-agent own api` SHALL exit with code 69. An unlock through Keeper Commander SHALL fail and leave the active lease unchanged. Operations that do not need the program SHALL work.

#### Scenario: gh is not installed
- **WHEN** no `gh` exists at a standard location, `config.json` has no `tools.gh`, and a user runs `gh-agent own api user` during a lease
- **THEN** the command exits with code 69
- **AND** the message on standard error names `tools.gh`

#### Scenario: gh is not installed and Git is used
- **WHEN** no `gh` exists and a user runs `git push` in a routed checkout during a lease
- **THEN** the push uses the broker's credential helper as usual
