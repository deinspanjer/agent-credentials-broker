# Proposal

## Why

A guide starts on one page of the provider's site, and its recipe names that page: the opening address. The configuration app opens it. The studio does not, for a draft. It opens a draft at its site root, so before each play the author walks from the site's start page through the settings to the form that the guide is for. **Play** and **Play again** load nothing, so a second play starts wherever the first one ended. When the author strays during a play, the panel and the strip above the page tell them to go to the page that shows the step, and leave the way there to them, although the recipe names that page. The configuration app shares the strip, and its reader is told the same.

The author also cannot see or set the page's address as in a browser. The address is a line in **Capture and mark**, below the report, the outline, and the recipe file, and there is no field to type one into.

Stage 9a of the [Guide studio roadmap](../../../design/guide-studio/roadmap.md#stage-9a-start-where-the-recipe-starts) starts the author where the recipe starts, and puts an address bar above the page. The owner added it on 2026-12-22, after the demo of stage 8 (D23).

## What Changes

- **A draft opens at its opening address**, with test values, as a written guide does. It opens at its site root only when it has no opening address or that address fails the check. A draft that **Explore a site** starts has none, so it still opens at the root.
- **Play and Play again load that address** in the open session, so the author stays signed in. What the guide read on the page before does not count in the new play.
- **The strip opens the token page.** When the page shows no step of the guide and the next step is on the page at the opening address, the strip's button reads **Open the token page** and loads it. The next step is there when it is the guide's first, or when the guide has found it there, as on a one-page form. For any other step the strip says which fields to look for, because the recipe names no other page. The configuration app's guide gets the same button.
- **The strip says first when to stay.** On a page before the guide has seen its form, such as a sign-in, on another site, and after a form may have been sent, the strip says what to finish on the page. Then it offers the token page as a link, away from the place of its button. Nothing reads as a failure.
- **The panel does not repeat it.** During a play it says that the step is on another page, or that the guide can't find the step on this one. After a form was sent, it offers the next step that was not on the form for repair.
- **An address bar above the guide and the page.** It shows the address of the page's document, follows each load, redirect, and change within the page, and says when a load runs or fails. An HTTPS address typed into it loads. Any other address loads nothing, and the bar says why.
- **The page's address leaves the left column.** The line in **Capture and mark** goes, and so does the path at the top of **What the guide sees on this page**, which repeated a part of it.
- **An address needs no scheme.** `example.com/settings` loads as `https://example.com/settings`, in the address bar and under **Explore a site**, which refuses it today. An address with another scheme, such as `http://`, is still refused.

Not in this change: a page of its own for any other step, which needs a new key in the recipe format (see design.md); setting the opening address in the studio (stage 10, and stage 11 for preset fields); starting a play at the first signed-in page (stage 13); back, forward, and reload buttons; an address bar in the configuration app.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `guide-studio`: **Explore a site** takes an address without a scheme; a draft opens, and a play starts, at the recipe's opening address; the strip opens the page of the step that comes next; an address bar shows and takes the page's address. "The home screen lists recipes and starts new ones", "The author opens a draft or a guide", "The provider's page and the studio's panel share one window", "The scaffold submits nothing on the provider", "The studio keeps what the developer typed", "A play names the step it expects", "The panel reports the current page in the page's words", and "The panel's report holds no value of the page's fields" change accordingly.

## Rules this change touches

- **Every studio control is in the left column** ([ADR 7](../../../docs/architecture/0007-host-the-guide-studio-and-a-fresh-guide-for-each-open-in-one-window.md)). Changed for the address bar, as the owner decided on 2026-12-22. The rest of ADR 7 holds. A new ADR supersedes it when this change is archived; design.md holds the candidate. Until then ADR 7 stays as it is.
- **The signed app links no studio code** ([ADR 4](../../../docs/architecture/0004-compile-development-isolation-in-with-a-build-tag-not-a-runtime-switch.md)). Kept. The bar, **Play**'s load, and the play's step in the strip are in files with the `studio` tag. The strip's button is a feature of the guide in both programs.
- **The studio submits nothing on the provider.** Kept, and its wording is widened: besides the author's click, the author's own loads move the page on. Each loads one address and sends nothing else.
- **No secret at rest** (`AGENTS.md`). Kept. The bar shows the live address, which can hold a login or a token's number, on screen only. A typed address goes from the bar to the page view and nowhere else. The left column no longer receives the live address at all.
- **Fixed error text** (`AGENTS.md`). Kept. The bar has three fixed messages, and the strip's new texts are fixed words around the recipe's labels. None holds WebKit's error or an address.

## Depends on

- `add-studio-repair` (stage 9), with its three pull requests that are agreed and not built: selecting on the page, the panel in three tabs, and the strip's texts. Task 1.1 archives it.
- `add-token-guide`, which is open, specifies the strip for the configuration app. This change edits its spec, design, and tasks in place, and builds the button in the shared strip.

## Impact

- **Program:** `internal/guide` decides when the strip offers the token page, and `app/webkit` loads it; both are shared with the configuration app. `app/webkit` gains a tagged file for the address bar, and a tagged call for **Play**. `internal/studio` gains the rule for typed addresses, which **Explore a site** uses too, and changes where a draft opens and what **Play** does. `cmd/guide-studio/ui` changes the panel's lines beside the strip and loses the address and the path.
- **Configuration app:** the strip's button and link, and its texts for pages without a step. A link that opens a new window loads through the new shared method, which keeps the old document as the current one until the new page arrives. No address bar. The app does not open the guide window yet, so its users see this once `add-token-guide` starts the guide.
- **Files:** none new.
- **Credentials:** none of the broker's.
- **Who can trigger it:** a developer who runs the studio from a clone and, for the strip's button, later the user of the configuration app's guide. The provider's page can send neither of the strip's commands. The provider's page can start loads of its own, as today, and has no handle on the bar.
- **Documentation:** `docs/reference.md` (`cmd/guide-studio`), `docs/design.md` (the guide studio section), `design/guide-studio/requirements.md`, `design/guide-studio/roadmap.md`, `testdata/guide-pages/README.md`, and the LikeC4 model's description of the studio window.
- **Review:** three pull requests, as design.md describes.
