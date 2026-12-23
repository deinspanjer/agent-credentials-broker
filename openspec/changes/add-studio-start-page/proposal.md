# Proposal

## Why

A guide starts on one page of the provider's site, and its recipe names that page: the opening address. The configuration app opens it. The studio does not, for a draft. It opens a draft at its site root, so before each play the author walks from the site's start page through the settings to the form that the guide is for. **Play** and **Play again** load nothing, so a second play starts wherever the first one ended. When the author strays during a play, the panel says to go on to the page that shows the expected step, and leaves the way there to the author.

The author also cannot see or set the page's address as in a browser. The address is a line in **Capture and mark**, below the report, the outline, and the recipe file, and there is no field to type one into.

Stage 9a of the [Guide studio roadmap](../../../design/guide-studio/roadmap.md#stage-9a-start-where-the-recipe-starts) starts the author where the recipe starts, and puts an address bar above the page. The owner added it on 2026-12-22, after the demo of stage 8 (D23).

## What Changes

- **A draft opens at its opening address**, with test values, as a written guide does. It opens at its site root only when it has no opening address or that address fails the check. A draft that **Explore a site** starts has none, so it still opens at the root.
- **Play and Play again load that address** in the open session, so the author stays signed in. What the guide read on the page before does not count in the new play.
- **Open this step's page.** While a play expects a step that the page does not show, a button loads the opening address, if that is where the step is: the step is the guide's first, or the play found its marker on the page at the opening address, as on a one-page form. For any other step there is no button, because the recipe names no other page.
- **A sign-in on the way is part of the walk.** When the site answers the opening address with its sign-in page, the panel keeps the expected step and says to sign in first. Nothing reads as a failure.
- **An address bar above the guide and the page.** It shows the address of the page's document, follows each load, redirect, and change within the page, and says when a load runs or fails. An HTTPS address typed into it loads. Any other address loads nothing, and the bar says why.
- **The page's address leaves the left column.** The line in **Capture and mark** goes, and so does the path at the top of **What the guide sees on this page**, which repeated a part of it.
- **An address needs no scheme.** `example.com/settings` loads as `https://example.com/settings`, in the address bar and under **Explore a site**, which refuses it today. An address with another scheme, such as `http://`, is still refused.

Not in this change: a page of its own for any other step, which needs a new key in the recipe format (see design.md); setting the opening address in the studio (stage 10, and stage 11 for preset fields); starting a play at the first signed-in page (stage 13); back, forward, and reload buttons; an address bar in the configuration app.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `guide-studio`: **Explore a site** takes an address without a scheme; a draft opens, and a play starts, at the recipe's opening address; the panel opens the expected step's page; an address bar shows and takes the page's address. "The home screen lists recipes and starts new ones", "The author opens a draft or a guide", "The provider's page and the studio's panel share one window", "The scaffold submits nothing on the provider", "The studio keeps what the developer typed", "The panel reports the current page in the page's words", and "The panel's report holds no value of the page's fields" change accordingly.

## Rules this change touches

- **Every studio control is in the left column** ([ADR 7](../../../docs/architecture/0007-host-the-guide-studio-and-a-fresh-guide-for-each-open-in-one-window.md)). Changed for the address bar, as the owner decided on 2026-12-22. The rest of ADR 7 holds. A new ADR supersedes it when this change is archived; design.md holds the candidate. Until then ADR 7 stays as it is.
- **The signed app links no studio code** ([ADR 4](../../../docs/architecture/0004-compile-development-isolation-in-with-a-build-tag-not-a-runtime-switch.md)). Kept. The bar and the calls that load an address are in files with the `studio` tag. The shared guide window gains one method for starting a load, which names no studio feature.
- **The studio submits nothing on the provider.** Kept, and its wording is widened: besides the author's click, the author's own loads move the page on. Each loads one address and sends nothing else.
- **No secret at rest** (`AGENTS.md`). Kept. The bar shows the live address, which can hold a login or a token's number, on screen only. A typed address goes from the bar to the page view and nowhere else. The left column no longer receives the live address at all.
- **Fixed error text** (`AGENTS.md`). Kept. The bar has three fixed messages. None holds WebKit's error or an address.

## Depends on

- `add-studio-repair` (stage 9). Task 1.1 archives it.

## Impact

- **Program:** `app/webkit` gains a tagged file for the bar, and a tagged call that loads the recipe's opening address. `internal/studio` gains the rule for typed addresses, which **Explore a site** uses too, and changes where a draft opens, what **Play** does, and which steps offer the button, and gains the action `studio.play.open`. `internal/guide` marks, in its tagged file, which reads happened on the page at the opening address. `cmd/guide-studio/ui` gains the button and loses the address and the path.
- **Configuration app:** no address bar. One shared path changes: a link that opens a new window loads through the new shared method, which keeps the old document as the current one until the new page arrives.
- **Files:** none new.
- **Credentials:** none of the broker's.
- **Who can trigger it:** a developer who runs the studio from a clone. The provider's page can start loads of its own, as today, and has no handle on the bar.
- **Documentation:** `docs/reference.md` (`cmd/guide-studio`), `docs/design.md` (the guide studio section), `design/guide-studio/requirements.md`, `design/guide-studio/roadmap.md`, `testdata/guide-pages/README.md`, and the LikeC4 model's description of the studio window.
- **Review:** three pull requests, as design.md describes.
