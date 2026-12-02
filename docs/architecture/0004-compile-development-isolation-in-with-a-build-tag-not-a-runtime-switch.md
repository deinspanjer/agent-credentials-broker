# 4. Compile development isolation in with a build tag, not a runtime switch

Date: 2026-12-01

## Status

Accepted

## Context

A developer who changes the configuration app needs to run it, with a daemon, end to end. Every program takes its state directory from the account's home, so a program run from a clone would read and write the installed broker's `config.json` and talk to its running daemon, and a build that carries the signed bundle's values could also write the launch agent and save Keychain items. The developer needs a mode that cannot reach any of those. The programs that ship are signed and hold credentials, and processes that the owner does not fully control, such as harnesses and agent shells, can set their environment. Whatever turns the mode on must not be something such a process can set on a shipped program.

## Decision

The development mode exists only in a build made with the Go build tag `brokerdev`. One small package holds the switch: a tagged file and an untagged file that define the same names. In the tagged build the mode is on, the state directory comes only from one environment variable, and the program exits with a fixed code at its first use of the state directory when that variable is not an absolute path, instead of falling back to the account's directory. In the untagged build the mode is the constant false, and nothing reads the variable. The shared function that resolves the state directory, and each Keychain entry point, consult the switch, so every program follows it without a switch of its own. A runner in the repository makes the tagged builds; the build that ships passes no tag.

## Alternatives considered

- **An environment variable that every build honors.** Simplest to use, but any process that can set a signed program's environment could point it at another `config.json` and socket. The state directory of a shipped build stays a constant of the account.
- **A path set at link time with `-ldflags -X`.** Only a build can set it, but the variable and the branch that reads it would ship in every binary, inert only while the value stays empty.
- **Separate development entry points**, such as a second `main` for the daemon and the app. The daemon's `main` would be copied, and the Keychain guard would cover only the programs that remember to call it.

## Consequences

A shipped binary contains none of the development mode's code, and no environment or bundle value can turn the mode on in it. A later developer mode, or any other behavior that only a developer should be able to reach, follows the same rule: compiled in with a tag that the shipped build does not set, behind names that the untagged build defines as inert.

The tagged code is outside `go test ./...`, so its tests must build and run it with the tag on purpose. A tag can also reach a build through `GOFLAGS` in the build's environment; the shipped build stays untagged only while its build environment sets none, unless the build pins an empty tag list. In a development build, the app and the daemon's `serve` stop when their standard input closes, so run by hand from a terminal they wait on that terminal's input.
