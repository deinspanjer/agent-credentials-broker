# Proposal

## Why

After `add-studio-open-guide`, the guide studio lists guides and drafts and starts a draft, but it opens no provider page. Every later authoring stage works on the provider's live page, with the studio's results beside it, so the studio first needs a window that shows the page, the guide's strip, and a panel of its own, without giving the provider's page any way to reach the studio. This is stage 3 of `design/guide-studio/roadmap.md`, "Open the site", and the first stage with a demo.

## What Changes

- **The guide window can carry a panel.** In a build with the `studio` tag, the guide window of `app/webkit` takes a panel from its caller: files and a message handler. The panel sits at the window's right edge at a fixed width; the strip and the provider's page take the rest. Only the panel's view has a message handler for the panel, and the configuration app's build compiles none of the panel's code.
- **Work windows.** The studio opens one work window at a time: the guide window with the studio's panel. **Open** on a draft opens it on the root of the draft's site. **Open** on a written guide opens it on the guide's opening address, filled with fixed test values. **Explore a site** opens the address that the author typed, with no guide, and still proposes a name for a draft.
- **The panel shows where the page is and what the guide holds.** It names the draft, guide, or site; shows the page's current address; and shows the outline that the home screen showed in stage 2. It has a place at its top for results and refusals. It has no tools for the page.
- **The strip shows what the guide's user sees.** In the studio's mode, the strip stops naming actions of the old studio. It shows the guide's own texts, still relays no click and reads no token, and says that a draft has no steps yet or that a site has no guide yet.
- **The outline moves into the panel.** The home screen's outline screen is removed.

Not in this change, per the roadmap: the panel has no tools for the page, and nothing is captured. Stage 4 adds captures.

## Requirements carried from `design/guide-studio/requirements.md`

Stage 3 files four entries there. This change carries them as follows.

| Requirement | Carried | Changed, and why |
| --- | --- | --- |
| New: The provider's page and the studio's panel share one window | Text scoped to the work window; one scenario reworded; four added | "Each result, question, and refusal of an action" now names actions of the work window. The home screen keeps actions of its own, **Open**, **Explore**, and **Start draft**, which can be refused while a work window is open or while none is, so their refusals show on the home screen beside the action, and a scenario proves that a refused **Open** leaves the open panel as it was. The scenario "A refused action" speaks of an action on a step, and no step action exists before stage 9. It becomes a refused action of the panel, which proves the same place. Three scenarios come from the roadmap's demo: the panel keeps its width, the panel follows the page's address, and a draft without steps has a strip that names no studio action. |
| Returns: The studio runs the same guide as the configuration app | Text as it was; both scenarios reworded | "The new-token recipe" does not exist until stage 23, so the first scenario names a guide in `guides/`, and the tests use the hand-made recipes. Stage 3 has a work window that closes apart from the studio, so the second scenario covers closing either. |
| Changes: The home screen lists recipes and starts new ones | With the stage 2 parts kept | **Explore a site** opens the address in a work window and still proposes a name, because stage 4 moves the start of a guide into the explored site and the author needs a way to start a draft until then. |
| Changes: A draft is kept outside the recipe directory as it is made | As filed, plus a scenario | The scenario proves that a draft and the store are as they were after the provider's session ends, and that no file holds the page's address. |

The entry's note that "this stage also decides which address a draft opens on" is settled in design.md: the root of the draft's site.

This change also modifies four requirements that the roadmap's stage 3 reaches and requirements.md does not file under it:

- **The author opens a draft or a guide** (stage 2): **Open** now opens a work window, and the outline shows in its panel.
- **The studio keeps what the developer typed** (stage 2): its scenario "An address typed before opening a guide" relies on the outline screen and its **Home** button, which this change removes. The scenario now has the typed address survive an **Open** that opens a work window and an **Open** that the studio refuses.
- **The scaffold submits nothing on the provider** (stage 1): the first provider page opens in this stage, so a scenario proves that the work window relays no next action. Stage 8 still rewords the requirement.
- **The studio is a developer program outside the signed app** (stage 1): the roadmap's stage 3 carries D10 for the panel. The scenario "The panel's code", which requirements.md files under stage 5, comes forward to this stage. Stage 5 keeps the rest of that entry. This change notes the move in requirements.md.

## Rules this change touches

- **The signed app links no studio code.** Unchanged. The panel lives in `app/webkit`, which the configuration app links, so every panel file carries the `studio` build tag, as ADR 4 requires for behavior that only a developer should reach. The signed-build test searches the app's executable for the panel's names.
- **The provider's page can call nothing of the app.** Unchanged. The page view still has no message handler, and the panel's handler exists only in the panel's view.
- **No secret at rest** (`AGENTS.md`). Unchanged. The studio writes no file when it opens or closes a work window. The page's address is held in memory only, and the draft still keeps only its origin.
- **The studio submits nothing on the provider.** The work window relays no next action, presses no submitting control, and reads no token. **Fill this step** may press the non-submitting controls it needs to set fields, as the configuration app's guide does.

## Depends on

- `add-studio-open-guide`, merged and not yet archived. The first task archives it, because this change modifies requirements that it adds.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `guide-studio`: a work window with the provider's page, the strip, and the panel; the same guide as the configuration app; **Explore a site** and **Open** open work windows; a draft survives the provider's session; the panel's code is outside the signed app; the work window relays no click.

## Impact

- **Program:** `app/webkit` gains the panel in files with the `studio` tag, behind extension points in the untagged window code that name no studio feature. `internal/guide` changes the strip's texts in the studio's mode. `internal/studio` opens work windows through a window opener that `cmd/guide-studio` supplies, and answers the panel. `cmd/guide-studio/ui` gains the panel's interface and loses the outline screen.
- **Configuration app:** its guide window is unchanged. Its executable holds none of the panel's code, which the signed-build test checks.
- **Files:** the studio writes nothing new. Opening or closing a work window changes no file of the store or the clone.
- **Credentials:** none of the broker's. The author signs in on the provider's page in a data store that ends with the work window.
- **Who can trigger it:** a developer who runs the studio from a clone.
- **Failure:** opening a second work window, or a guide that fails the recipe check, is refused with fixed text beside the action. The panel shows a refusal at its top.
- **Documentation:** `docs/reference.md`, section `cmd/guide-studio`, describes work windows, the panel, and the test values. `docs/design.md` records the one window with the panel compiled only into the studio's build.
- **Review:** two pull requests, as design.md describes: the panel in `app/webkit` first, then the studio's work windows.
