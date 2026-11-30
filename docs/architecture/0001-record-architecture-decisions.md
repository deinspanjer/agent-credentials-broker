# 1. Record architecture decisions

Date: 2026-11-29

## Status

Accepted

## Context

[About the design](../design.md) is edited in place, so it shows only the decision that is current. An OpenSpec change's `design.md` records the alternatives it weighed, but the change leaves the tree after it is archived. Once a decision changes, the reasons behind the earlier one survive only in Git history.

## Decision

Record each durable decision as a numbered ADR in `docs/architecture`, created with [adr-tools](https://github.com/npryce/adr-tools). Write the ADR when the OpenSpec change that made the decision is archived, and judge it by what was built. An accepted ADR keeps its text. A later decision supersedes it with a new ADR. About the design stays the explanation of the current design and links to the ADRs behind it.

## Alternatives considered

- **Rationale only in About the design.** It is easy to read, but it loses the alternatives once a decision changes.
- **ADRs written while the change is designed.** A decision can still change during implementation, so the record would be superseded before the approach settles.
- **One ADR per change.** Most changes make no durable decision, and a record set that grows with every change is one that nobody reads.

## Consequences

Most changes add no ADR. A reader can learn why a decision was made without the change history.
