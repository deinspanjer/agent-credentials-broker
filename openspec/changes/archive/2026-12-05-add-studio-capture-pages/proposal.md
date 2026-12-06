# Proposal

## Why

An author who maps a provider's site for a new guide needs clean copies of its pages before any guide exists: the sign-in, the settings, the token list, the token form. The pages are signed in, so each holds the author's login, name, user ID, organizations, and tokens. Today the studio opens the site and shows nothing but its address. It cannot save a page, it knows no personal value, and a guide can be started only from a separate form, not on the page the author is looking at.

Stage 4 of the [Guide studio roadmap](../../../design/guide-studio/roadmap.md#stage-4-capture-pages) adds that: capture a page with one action, scrubbed in the page and checked before anything is written; mark a personal value by pointing at it on the page; apply the studio's own scrub rules for a site it knows, GitHub first; and start a guide on the page that is open.

## What Changes

- **Capture this page.** The work screen of any open site, draft, or guide gains **Capture this page** under **This page**. The studio's page script serializes the page as rendered and scrubs it inside the page's process: token forms, email addresses, session values, IP addresses, and the session's personal values. Go checks the result again and writes it into the studio's store as the next capture of the site's flow, with a report of what was replaced, as kinds, placeholders, and counts. A capture that still holds a token form, a credential in a query or form field, an email address, or a personal value is refused, with each kind and line, and nothing is written.
- **The flow.** The work screen lists the site's captures in the order they were taken, each with what the scrub replaced. The home screen lists each site with its number of captures. Captures outlive the studio, the page's session, and the checkout.
- **Personal values.** The studio keeps the session's personal values in memory for the whole run, applies them on every site, and writes none. The author adds one with **Mark a personal value**: the next click on the page picks an element without reaching the page, and the author takes its text, an attribute, or a part of either, and names its kind. The studio's own scrub rules for a known site, and a written guide's rules, collect values from each page as it loads; the work screen lists them as collected. The author can forget a value that was marked by mistake.
- **The studio's rules for GitHub.** The studio carries scrub rules for `github.com` that name the signed-in login, name, and user ID, organizations, and the IDs and names of tokens, by elements and patterns, never by value. They apply to every page and capture of the site, with or without a draft, and are not copied into a draft. This departs from `design/guide-studio/requirements.md`, which had a new draft start with them: stage 13 moves the rules into the site's profile, and copies in drafts would have to be removed then. The author can ignore a collected value, such as a repository whose name is a common word.
- **Start a guide on the open page.** For an explored site, **Start a guide** in the work screen now starts the draft in place: the guide reloads on the page that is open, without a navigation, so the page stays signed in. The home screen's **Explore a site** asks only for an address; it no longer keeps a proposal after the author leaves the site.
- **A draft is checked before it is written.** Starting a draft refuses a name that holds a personal value of the session.

Not in this change: showing a capture, searching captures, and a second look at earlier captures when a value is learned (stage 6); copies of captures for other programs (stage 18); which steps a page showed (stage 8); site profiles (stage 13).

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `guide-studio`: captures, the flow, personal values marked on the page or collected by rules, the studio's rules for a known site, the check before every write, and a guide started on the open page. The home screen lists sites with their captures and asks only for an address under **Explore a site**.

## Rules this change touches

- **No secret at rest** (`AGENTS.md`). Kept. An unscrubbed page never leaves the page's process: the page script returns only the scrubbed text. Personal values live in the studio's memory and in calls to the page script, never in a file. A capture, its entry in the flow, and a draft are each checked in Go for token forms, credential-bearing fields, email addresses, and every personal value of the session before they are written, and refused whole when one remains.
- **The provider's page can call nothing of the studio.** Kept. The page script runs in the guide's content world, which the page's own scripts cannot reach. The page view still has no message handler.
- **The signed app links no studio code** (ADR 4, ADR 7). Kept. The page script and the rules live in `internal/studio`, which the configuration app does not link. The signed-build test gains the page script's names as markers. The guide window's `Run`, `Reload`, and start scripts, which the studio uses, are still untagged; stage 5 moves them behind the tag, as the roadmap plans. The guide window gains one untagged extension point, called when a document becomes active, which names no studio feature and does nothing in the configuration app.
- **The studio submits nothing on the provider.** Kept. A click that marks a value is kept from the page. Capturing reads the page and changes nothing that the page can see but a temporary outline.

## Depends on

- `add-studio-one-window`, archived on 2026-12-02 in the same pull request as this proposal.

## Impact

- **Program:** `app/webkit` gains the extension point `pageDocumentDidActivate`, which the studio's tagged guide subclass uses to tell the column. `internal/studio` gains the page script, the check, the capture store, the session's personal values, the GitHub rules, and actions for capturing, collecting, marking, and starting a guide in place. Its `Window` gains `Run` and `Reload`. `cmd/guide-studio` passes the page script's start script to each guide and wires the new methods. Its interface gains the work screen's tools, the flow, and the values list, and the home screen's sites gain their capture counts.
- **Configuration app:** unchanged. Its executable holds none of the new names.
- **Files:** `STUDIO/sites/SITE/captures.json` and `STUDIO/sites/SITE/NNN-NAME.html` in the store, readable by the user alone. Nothing in the clone.
- **Credentials:** none of the broker's. The author signs in on the provider's page, as in stage 3. The studio reads no token; a token on a captured page is scrubbed, and a capture that still holds one is refused.
- **Who can trigger it:** a developer who runs the studio from a clone.
- **Documentation:** `docs/reference.md` (`cmd/guide-studio`), `docs/design.md` (the guide studio section), and the LikeC4 model's studio container.
- **Review:** two pull requests, as design.md describes.
