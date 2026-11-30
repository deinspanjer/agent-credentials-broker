# 3. Diagnostics name configuration keys and never values

Date: 2026-11-30

## Status

Accepted

## Context

The broker's errors and diagnostics were constant strings, so no input, SDK payload, or value from a file could reach the output. A configuration diagnostic therefore could not say where a problem was, and a user who fixed one failure found the next only on the next run. An unknown key was withheld because a user may write private text as a key.

## Decision

A configuration failure is a rule identifier, a path, and the rule's fixed text. The path is the keys from the top of `config.json` to the setting, and it may hold any key from the file, including an unknown or misspelled one. It never holds a value. A key that is not plain ASCII letters, digits, `_`, or `-` is written as a JSON string with spaces and control characters escaped, so the path is one field of an output line. The owner approved this narrowing of the fixed-text rule on 2026-11-30.

## Alternatives considered

- **Constant text only.** The output stays free of anything the user wrote, but a failure cannot name its place, and reporting every failure in one run would leave the user to guess which line belongs to which setting.
- **Paths that withhold unknown keys.** A misspelled key is the commonest unknown key, and the user needs to see which one it is.
- **Values in the output.** A value can be a secret, such as a token pasted into the wrong field.

## Consequences

A user sees every failure with its place in one run. A user who writes a secret as a key sees it in the output, on their own terminal or in their own Work Status. Code that builds a diagnostic must take keys only from a path and never format a value into it.
