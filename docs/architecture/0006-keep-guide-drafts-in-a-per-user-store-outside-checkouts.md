# 6. Keep guide drafts in a per-user store outside checkouts

Date: 2026-12-01

## Status

Accepted

## Context

Guide authors work across clones and short-lived worktrees. A draft can be incomplete, so it has to survive checkout removal without entering the repository's published recipes or sharing the broker's state.

## Decision

The studio keeps drafts in a per-user store outside the checkout and separate from the broker's state. It keys each draft by the provider's site and the guide name. Only the user can read the store. The checkout holds the published recipes.

## Alternatives considered

- **Keep drafts in the checkout or key the store by checkout path.** Removing or replacing a worktree would remove its drafts or leave them tied to an old path.
- **Keep drafts in the broker's state directory.** Sharing the directory couples authoring to the broker's credential and lease state.

## Consequences

Authors can resume a draft from another checkout. Later authoring stages can keep captures and verification records beside the drafts. Changing the store's location or keys would require migrating that work.
