# 12. Patch only the edited parts of a draft recipe

Date: 2026-12-23

## Status

Accepted

## Context

A draft is also an editable recipe file. It can be incomplete and can contain layout and fields that the studio cannot yet edit. Repairing a part must leave those details intact.

## Decision

Update only the values changed by a studio edit in the draft's source bytes. A repair updates every use of the selected element's selector in that step. Check the result as a recipe and verify it has only the intended changes before saving.

## Alternatives considered

Re-encoding the whole recipe would change formatting and could turn absent fields into explicit empty values. Editing through the work area would require every repair to write a file into the checkout, even when the author had never written the draft out.

## Consequences

The author's untouched content survives the edit byte for byte. New studio edits need to identify the parts of the source they change and validate the resulting recipe.
