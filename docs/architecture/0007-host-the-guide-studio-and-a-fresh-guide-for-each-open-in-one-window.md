# 7. Host the guide studio and a fresh guide for each open in one window

Date: 2026-12-02

## Status

Accepted

## Context

The guide studio is a developer tool for authoring the guides that the configuration app runs on a provider's pages. The author works on the provider's live page and reads the studio's results beside it. The configuration app's guide view carries every check that guards that page: HTTPS only, the recipe's origin and routes, a non-persistent data store, a page with no message handler, and a strip with one narrow handler. The studio must run the same guide with the same checks, and its own controls must stay out of the page's reach and out of the signed app.

## Decision

The studio has one window. A fixed-width left column holds the studio's interface: the home screen, or the work panel of the open draft, guide, or site. Only the left view loads the studio's files, and only its own main frame can reach its one message handler. The right side shows the configuration app's guide views, the strip and the page. The studio builds them on each open, with a new non-persistent data store, and releases them when the author leaves the site. The guide window's own class keeps every page check. Two untagged extension points of that class decide where the views appear and how they close, and name no studio feature. The studio's window and the subclass that places the guide in it are compiled only with the `studio` build tag, as [ADR 4](0004-compile-development-isolation-in-with-a-build-tag-not-a-runtime-switch.md) requires of developer-only behavior. Every later authoring tool puts its controls in the left column and acts on the page through the open guide.

## Alternatives considered

- **Two windows: a home window, and a guide window with a panel beside the page.** Built and demonstrated. The author's eyes and pointer crossed windows for every result, and the two windows drifted apart when one moved.
- **The provider's page in a frame of the studio's own view.** The page would share the studio's data store and scheme, the studio's scripts could reach it, and every check of the guide view would need a second home.
- **A studio window class that re-creates the guide view's checks.** Two copies of the checks that guard a provider's page would be free to drift.
- **One page view for the studio's lifetime, hidden when the author leaves the site.** The provider's session would survive leaving the site, so the next open would not start signed out.

## Consequences

The studio runs exactly the guide that the configuration app runs, and a change to the guide's checks reaches both. Each open starts signed out. A closed guide releases its page, in the configuration app's guide window too. The left column is the only place for studio controls, so its fixed width limits each later tool; a tool that needs more width asks for a change of the column. Tools on the page, such as capture and picking, run in the guide's content world of the hosted page view and never in the left view. Moving to another window layout later means moving every stage's interface and the native host.
