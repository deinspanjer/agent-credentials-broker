# 10. Judge a page with the guide's own host and matcher

Date: 2026-12-22

## Status

Accepted

## Context

An author needs to see why a guide shows a step, accepts a field, or offers its next action. Those answers must agree with the guide the configuration app runs. The author also needs details the guide does not keep, such as how many elements a failed locator found and what the page calls them.

## Decision

The studio takes step recognition, readings, and condition results from the open guide's host. It uses those results to show the current step and track progress during a play. A separate call in the guide's isolated content world uses the guide's matcher to count and name elements. The call scrubs names before returning them, as [ADR 8](0008-scrub-captured-pages-before-they-leave-webkit.md) requires, and Go checks the names again before display.

## Alternatives considered

**Give the studio its own recipe reader.** A separate reader could return counts and verdicts in one call, but it would duplicate recognition and completion rules. A change in one reader could make the panel report a result that disagrees with the guide above the page.

## Consequences

Repair, verification, and test runs build on the guide's own judgments. The count and name call can see a page change after the host's last read. The host remains authoritative for verdicts, and the studio refreshes the counts and names on the next read.
