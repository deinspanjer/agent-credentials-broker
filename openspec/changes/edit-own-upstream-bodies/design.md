# Design

## Context

The upstream route keeps the classic token inside the daemon and verifies the actor, scopes, and public base repository before a write. See [the proposal](proposal.md) for the need.

## Goals / Non-Goals

Replace a body with the exact text reviewed in the shell permission prompt. The command does not edit titles, labels, or other metadata, or accept file input. It does not merge text into an existing body.

## Decisions

- **Reuse the upstream write route.** The existing credential and repository checks apply to all three verbs. Sending the edit through routed `gh` would either refuse the ungranted repository or require handing out the classic token.
- **Check authorship before writing.** GitHub can permit edits to other authors' items, so success is not an ownership check. Read the numbered item with the same upstream token. Match its number, URL, and author. Use the [pull request endpoint](https://docs.github.com/en/rest/pulls/pulls#get-a-pull-request) for pull requests. The [issue endpoint](https://docs.github.com/en/rest/issues/issues#get-an-issue) can return a pull request, so require an issue URL and no `pull_request` marker for `issue edit`.
- **Use the PATCH response to confirm the edit.** Require HTTP `200`, the expected item and author, and the exact replacement body. A follow-up read could see a separate edit and would not confirm what this request did.

## Risks / Trade-offs

This replaces the entire body. If another editor changes it between the caller's read and the write, the approved replacement can overwrite that change. The shell prompt shows the full replacement, and the broker does not retry an unconfirmed edit.

## Migration Plan

No configuration migration is needed. The `gh-agent upstream *` permission rule already covers both edit forms.
