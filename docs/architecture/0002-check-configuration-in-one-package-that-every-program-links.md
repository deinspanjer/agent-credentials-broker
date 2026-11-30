# 2. Check configuration in one package that every program links

Date: 2026-11-30

## Status

Accepted

## Context

The daemon, the CLI, and a setup program all read `config.json`. A setup program must also check a draft against the broker's rules, save a change without losing another program's edit, and learn what the Mac has to work with. The rules lived in the daemon's package and stopped at the first failure. If each program carried its own copy of the rules, the copies would drift, and a file that one program accepts could fail in another.

## Decision

The configuration types, the check, reading, and saving live in one Go package, `internal/config`, that every program links and calls in its own process. Detection of what the Mac has is a separate package, `internal/detect`, because it reads the Mac rather than the file and only the setup program needs it. The check runs three tiers, parse, schema, and relations, and a tier runs only when the tiers before it pass. The schema stays internal to the check. The daemon's load and `config-check` call the same check, and its schema tier ends with the daemon's own typed decode, so the two accept the same files. A save checks the draft and replaces the file only if its hash still matches the one the program read, under a lock that writers using the package share.

## Alternatives considered

- **A socket action or JSON-printing commands.** Other programs would ask the daemon or the CLI. The setup program can link the package directly, so neither had a caller, and each would add a contract to keep stable.
- **One package for configuration and detection.** Detection would sit beside rules it does not use, and the daemon would link code it never calls.
- **A published JSON Schema that each program applies itself.** A schema cannot express the relations between settings, so each program would still need the relation rules.
- **One pass that reports schema and relation failures together.** A relation rule on a malformed value reports noise, such as an overlap between two invalid grants.

## Consequences

A rule changes in one place for every program. Adding a store type takes one schema file in the package and one constructor in the daemon, and a test fails when the two sets differ. A program that is not written in Go cannot link the package; a transport for one would be a new decision. A file with two whole numbers written as `8.0` reports only the first, because Go's decoder stops at the first type mismatch.
