# Proposal

## Why

Stage 3, `add-studio-open-site`, gave the studio two windows: the home window, and a work window for the open draft, guide, or site. The work window holds the provider's page, the guide's strip, and a 400-point panel on the right. The home window stays open behind it. The owner ran the stage 3 demo and decided on 2026-12-02 that the studio becomes **one window**:

- A left column holds the studio's controls. With nothing open, it holds the home screen: the checkout, guides, sites, and **Explore a site**. With a draft, guide, or site open, it holds the work panel: the name, the kind, the site, **This page**, and the outline.
- The right side holds the provider's page with the guide's strip above it. **Open** and **Explore** load the site there instead of opening a work window. **Back to Home** leaves the open site: it clears the right side and brings back the home screen in the left column, with the author's typed input kept. The window's close button and ⌘Q quit the whole studio.
- Each **Open** and **Explore** still starts a fresh, non-persistent web session, so the page starts signed out, as the separate work window did.

Stage 3's design rejected "the page inside the studio's home window": the guide window's checks of origin, routes, and HTTPS, and its data store that ends with the window, would need a second home. This change answers that objection. The checks belong to the guide's views, not to their window. Each **Open** builds the guide's views and their data store inside the one window, and **Back to Home** tears them down. Each check of `webkit.Guide` runs unchanged.

The change lands before stage 4, because stage 4 puts its first tools in the work panel.

## What Changes

- **One window.** `cmd/guide-studio` opens one window with a 400-point left column and a right side. The left column is the stage 3 panel's view, moved out of the guide window. It has its own scheme, `broker` handler, and checks, and it loads the studio's whole interface. When nothing is open, the right side shows a short native note that says how to open something. The studio no longer uses `webkit.Run`.
- **The guide's views open inside the studio's window.** A new tagged subclass of the guide window places the strip and the page on the right side, not in a window of their own. Each open makes new views, configurations, and a new non-persistent data store. **Back to Home** removes the views and releases the store. Two untagged extension points let a subclass do this: where the guide's views appear, and how they close. Neither names a studio feature. The configuration app's guide window is unchanged.
- **The work panel and the home screen share the left column.** Stage 3's `panel.html` is merged into the studio's interface as a second screen. The work screen gains **Back to Home**. While exploring, it also shows the proposed name and **Start draft**, because the home screen is hidden then. With something open, the left column offers no **Open** and no **Explore**.
- **Leaving a site, and quitting.** As the owner decided on 2026-12-02, the window's close button and ⌘Q quit the whole studio. A separate control, **Back to Home** in the work panel and in the Window menu (⌘W), leaves the open site and returns to the home screen, and the studio stays open. A close that the guide asks for does the same. The button is labelled as a way back to Home, not as a window's close.
- **The closed page is released.** A closed guide's views are freed now. Before this change, a retain cycle kept a closed page in memory, in the configuration app's guide window too.
- **One router for the left view.** The left view's router answers the home screen's actions, `studio.work`, and a new `studio.work.close`. `studio.work` answers `null` when nothing is open.
- **A clearer label for the checkout.** The home screen's **Clone** heading becomes **Broker checkout**, with one line of help: the studio reads written guides from this checkout's `guides/` folder, writes nothing to it, and keeps drafts in the studio's own store.
- **Removed.** `webkit.OpenGuideWithPanel`, `webkit.Panel`, the `GuidePanelWindow` class, the panel's separate entry page, and the separate router for the panel.

Not in this change: capturing pages, starting a guide from the explored site without **Start draft**, and any other tool on the page. Stage 4 adds them in the work panel.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `guide-studio`: one window with a left column and a right side. **Open** and **Explore** load the page on the right side. **Back to Home** leaves the site and returns to the home screen, and the window's close button quits. A fresh session starts for each open. The checkout has a clearer label. The work-window wording of stage 3's requirements is replaced. OpenSpec does not let a modified requirement drop a scenario's name. So three stage 3 names stay, "The panel's code", "A next action in a work window", and "A second work window", and their steps now describe the one window.

## Rules this change touches

- **The signed app links no studio code** (ADR 4). Unchanged. The studio's window, its left view, and the subclass that hosts the guide's views live in files with `//go:build studio`. The untagged extension points name no studio feature. The signed-build test's markers change to the new names.
- **The provider's page can call nothing of the app.** Unchanged. The page view still has no message handler and no scheme handler. The strip keeps only `guide`. Only the left view has `broker`.
- **No secret at rest** (`AGENTS.md`). Unchanged. Opening and closing write no file. The page's address is held in memory only.
- **The studio submits nothing on the provider.** Unchanged.

## Depends on

- `add-studio-open-site`, archived on 2026-12-02 in the same pull request as this proposal.

## Impact

- **Program:** `app/webkit` gains `studio_window_darwin.{go,m,h}`, tagged, and loses `guide_panel_darwin.*`. It also gains the two extension points in `guide_darwin.m`, and `webkit_darwin.m` exports its main menu for the studio. `internal/studio` merges its two handler sets, answers `studio.work` with `null` when nothing is open, and adds `studio.work.close`. `cmd/guide-studio` runs `webkit.RunStudio`, and its `ui` merges the panel into the home interface.
- **Configuration app:** its window and guide window behave as before. The untagged page tests and the view-count test show this. Its executable holds none of the new names.
- **Files:** none written. Opening and closing change no file of the store or the clone.
- **Credentials:** none of the broker's. The author signs in on the provider's page in a session that ends at **Back to Home** or when the studio quits.
- **Who can trigger it:** a developer who runs the studio from a clone.
- **Documentation:** `docs/reference.md` (`cmd/guide-studio`), `docs/design.md` (the guide studio section), and, at archive, `design/guide-studio/design-notes.md` ("One window") and the roadmap's stage 3 entry.
- **Review:** two pull requests, as design.md describes. The first holds the native window and its boundary tests. The second holds the studio's actions, interface, documentation, and demo.
