# 9. Use the guide recipe format for studio drafts

Date: 2026-12-21

## Status

Accepted

## Context

A draft must hold the parts of a guide that the author has written, even when other parts are missing. The studio needs to describe what is missing and run complete steps, while the configuration app must keep rejecting incomplete recipes.

## Decision

Store drafts in the same JSON format as published guides. The studio build parses incomplete recipes, keeps their failures, and runs the parts that pass the check. It still rejects malformed JSON, unknown keys, and values of the wrong type. The configuration app keeps the strict parser and does not compile the draft parser.

## Alternatives considered

- **Use a separate draft format.** Authors and their tools would need two formats, with a conversion that preserves every recipe construct when a draft becomes a guide.
- **Loosen the published recipe parser.** That would let incomplete recipes into the configuration app and weaken the build boundary in [ADR 4](0004-compile-development-isolation-in-with-a-build-tag-not-a-runtime-switch.md).

## Consequences

Later editing and verification features work directly on recipe files, including constructs available only in a text editor. A change to the format must account for both published guides and drafts saved in the studio store.
