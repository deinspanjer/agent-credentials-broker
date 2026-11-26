# GitHub Apps delta

## ADDED Requirements

### Requirement: Direct App Git checks original arguments and attached option values
The Direct App Git launch check SHALL cover the URL Git resolves for a complete destination argument, including one containing `=`. When the broker also checks a value extracted from an argument, both forms SHALL be covered. A password-bearing HTTP URL in either form SHALL cause exit 64 without displaying the URL.

#### Scenario: A positional shortcut contains an equals sign
- **WHEN** the complete `project=group/repo` argument rewrites to a password-bearing HTTP URL but `group/repo` does not
- **THEN** the command is refused before Git runs the requested subcommand

#### Scenario: An option carries its value in the same argument
- **WHEN** a Git option's attached value is a password-bearing HTTP URL or rewrites to one
- **THEN** the command is refused before Git runs the requested subcommand
