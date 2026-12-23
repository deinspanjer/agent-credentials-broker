# 11. Select recipe elements by stable identifiers on the live page

Date: 2026-12-23

## Status

Accepted

## Context

An author repairing a guide needs the recipe to find the same control on future visits and across accounts. A label can change and an attribute can carry an account number or a personal value. Only the live page can show whether a selector finds the control the author selected.

## Decision

Prefer stable identifiers that the provider uses, such as the field name within its form, a choice's name and value, or the form's action. Use a stable ID or test ID for controls without those attributes, and use a label or visible text last. The live page uses the guide's matcher to check that each candidate finds just the selected element. The studio takes the first candidate that also passes its privacy and recipe checks.

## Alternatives considered

Choosing by uniqueness on saved pages cannot prove that a selector still identifies the intended control. Making the author choose among candidates asks them to understand the recipe's matching rules. Sending raw attributes to Go exposes personal values that can stay in the page.

## Consequences

Repair and new recipe authoring use the same selection rules. An identifier proven on one account can still differ on another; verification across accounts remains useful.
