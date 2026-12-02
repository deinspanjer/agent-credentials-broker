# Design

## Context

See proposal.md, Why. As stage 3 left it:

- `cmd/guide-studio` runs `webkit.Run`. That is the configuration app's `BrokerApp`: one window with one `WKWebView` that loads `broker-app://app/index.html`, the home screen. It answers `broker` messages through the router of the home screen's actions.
- **Open** and **Explore** call the studio's `Opener`, which calls `webkit.OpenGuideWithPanel`. That opens a `GuidePanelWindow`, a tagged subclass of the guide window's `GuideWindow` class. It has its own `NSWindow` with three views: the strip, the page, and a 400-point panel on the right. The panel loads `broker-panel://panel/panel.html` and answers `broker` messages through a second router, which serves only `studio.work`.
- Everything that guards the provider's page belongs to the `GuideWindow` object, in `app/webkit/guide_darwin.m` and `guide_darwin.go`: the page's configuration and its non-persistent data store from `guide_data_store`, the navigation policy (HTTPS only, `about:` in subframes only), the response policy, the new-window policy, the test certificate anchor, the strip's scheme handler and its `guide` handler with their checks, the tick timer, and the Go `GuideWindow` with its host, its route checks, and `Address()`. The `NSWindow` itself only creates the views, lays them out on resize, and starts the teardown in `windowWillClose:`.

Stage 3's design rejected "the page inside the studio's home window" because those checks and the data store "would need a second home". The last item above answers that: the checks never belonged to the window. Only two things are tied to the `NSWindow`: where the views appear, and what starts their teardown. This change turns those two into extension points and hosts the same `GuideWindow` object inside the studio's window.

## Goals / Non-Goals

**Goals:**

- One studio window: a left column with the home screen or the work panel, and a right side with the provider's page and the strip, or a note when nothing is open.
- For each open, the exact page view, data store, and checks of `webkit.Guide`, built inside that window and torn down on close.
- Every boundary of stage 3 kept, each with a test.
- A home screen that a new reader understands, starting with the checkout's label.

**Non-Goals:**

- Capturing pages, starting a guide from the explored site without **Start draft**, and any tool on the page. Stage 4 adds them.
- A resizable divider between the left column and the page. The column has a fixed width, as the panel did.
- Moving the studio-only parts of `app/webkit` and `internal/guide` that predate stage 3 behind the tag. Stage 5 does that.

## Decisions

### Two pull requests under one change

1. **The native window.** Task groups 1 and 2: the untagged extension points, the studio's window with its left view and right side, and the guide's views hosted in it, with the page tests of every boundary. The program still runs stage 3's two windows, and `GuidePanelWindow` stays until the second pull request. A reviewer reads the native boundary on its own.
2. **The studio in one window.** Task groups 3 to 6: the studio's actions, the program, the merged interface, the removal of the stage 3 panel, the documentation, and the demo.

Alternative: one pull request. Lost for the same reason as in stage 3. The native boundary is the part where a fault matters most, and it should not be read beside interface changes.

### The guide's views open in the studio's window; their checks stay in `GuideWindow`

**Untagged extension points** in `guide_darwin.m` and `guide_darwin.h`. Neither names a studio feature:

- `- (void)presentContent:(NSView *)content visible:(BOOL)visible`. `openURL:start:visible:proxyPort:` builds both configurations and both views as it does today, lays them out in a content view, and passes that view to this method. The base class does what `openURL:` does today: it creates the `NSWindow`, makes itself the window's delegate, sets the sizes and the title, installs the content, and shows the window when `visible`.
- `- (void)dismiss`. `guide_close` calls it instead of `[guide.window close]`. The base class closes its `NSWindow`, so `windowWillClose:` runs as today.
- The body of `windowWillClose:` moves to `- (void)finishClosing`, which sets `closed`, calls `closeViews`, removes the object from the registry, and calls `goGuideClosed`, once. A subclass that has no window calls it from `dismiss`. A second call does nothing.
- **`finishClosing` also releases the views.** Today nothing frees a closed guide's views. The strip's configuration keeps its scheme handler, the `GuideWindow` itself, and the `GuideWindow` keeps `strip` and `page`. So a closed page stays in memory, and its scripts can keep running. Stage 3 hid this because the page's window went away from view, and it applies to the configuration app's guide window too. After `closeViews`, `finishClosing` removes both views from their superview, clears their navigation and UI delegates, and sets `page` and `strip` to `nil`. That breaks the cycle, so the page view, its web content process, and its data store end. The configuration app gains the same release, and an untagged test proves it.
- `initialContentSize` and `minimumContentSize` stay on the base class, and nothing overrides them once `GuidePanelWindow` is removed. The second pull request folds them back into the base implementation of `presentContent:visible:`.

**The tagged subclass `StudioGuideWindow`**, in `studio_window_darwin.m`, has no `NSWindow` of its own. Its `window` property stays `nil`, so the base class's title update is a no-op.

- `presentContent:visible:` adds the content view to the studio window's right side, sizes it to the right side's bounds, and calls `layoutViewsInRect:` at once. It hides the note that nothing is open and ignores `visible`, because the studio window decides what is shown. On each resize, the studio window's handler sizes the content view again and calls the guide's `layoutViewsInRect:`.
- `dismiss` returns at once if `closed` is set. Otherwise it removes the content view, shows the note again, sets the studio window's title back to the studio's title, and calls `finishClosing`. `closeViews` stops the page, removes the URL observer and the strip's handler, and invalidates the timer, as today. `finishClosing` then releases the views.
- `guide_test_page` reads the views and the title through `window`, which is `nil` here. The studio's page tests therefore use helpers of their own, which read the studio window's right side and title.
- `pageAddressDidChange:` calls `super`, sets the studio window's title to `Guide studio · TITLE · HOST`, and evaluates `window.guidePanel?.navigated()` in the left view, as `GuidePanelWindow` does now.
- After `finishClosing`, it evaluates `window.guidePanel?.closed()` in the left view.

**Each open is a new `GuideWindow` object.** `openURL:` calls `guide_data_store`, which returns `WKWebsiteDataStore.nonPersistentDataStore`, a new store on each call. So each **Open** and **Explore** starts signed out, whatever the previous open left behind, even if WebKit releases the old store late. Closing ends the session because `finishClosing` releases the store's only view. The next open does not depend on that release.

Alternatives:

- **Keep two windows**, as stage 3 built. Lost: the owner decided on one window after the stage 3 demo.
- **The provider's page in an `iframe` of the left view.** Lost: the page would share the studio's view, its data store, and its scheme, and the studio's script could reach the page. Every check of `GuideWindow` would need a second home, which was stage 3's objection.
- **Re-create the page's checks in a studio window class.** Lost: two copies of the checks that guard a provider's page, free to drift.
- **Keep one page view for the studio's lifetime and hide it on close.** Lost: the session would survive **Back to Home**, and the next open would not start signed out.

### The left view is the stage 3 panel's view, in a window of its own

The tagged class `StudioWindow` in `studio_window_darwin.m` owns:

- The `NSWindow`, as the delegate of its resize and close events.
- **The left view**, configured exactly as `GuidePanelWindow`'s panel is today. It has its own non-persistent data store and the scheme `broker-panel` with the host `panel`, served from the caller's files by a scheme handler on this configuration only. It has one message handler with a reply, `broker`, which accepts a string message only from the left view's main frame on `broker-panel://panel` without a port. Its navigation policy allows only `broker-panel://panel/` addresses. The code moves from `guide_panel_darwin.m`, and its tests carry over.
- **The right side.** This plain `NSView` holds either the open guide's content view or the note that nothing is open.

Go's side, in `studio_window_darwin.go`, is tagged:

```go
// Studio describes the studio's window. Its left view loads Page from
// Files, and Handle answers each message that the left view posts to
// window.webkit.messageHandlers.broker.
type Studio struct {
    Title  string
    Files  fs.FS
    Page   string
    Handle func(message []byte) []byte
}

// RunStudio opens the studio's window and runs the app until the window
// closes. Call it once, from the main goroutine.
func RunStudio(s Studio)

// OpenGuideInStudio shows g on the right side of the studio's window.
// The app's event loop must be running.
func OpenGuideInStudio(g Guide) *GuideWindow
```

`RunStudio` runs `NSApp` as `webkit_run` does, with the same main menu. `mainMenu` in `webkit_darwin.m` becomes an untagged exported function with its contents unchanged, so the Edit menu that copy and paste need is the configuration app's. The app quits when its last window closes. The test helpers that need cgo go in a tagged file outside the tests, as in stage 3. They open a hidden studio window inside the test loop and open a guide into a given studio window.

Alternatives:

- **The studio's window is `webkit.Run`'s `BrokerApp` window with a right side added.** Lost: the extension points would sit in the class of the configuration app's main window, which runs in the signed app. `BrokerApp` also keeps its configuration in process globals, so a test cannot open two of its windows. The panel's handler, by contrast, is per window and checks the port too.
- **`GuidePanelWindow` stays the one window, with an empty page while nothing is open.** Lost: a `GuideWindow` is one guide's lifetime, with its host, recipe, and registry entry. The studio's window has to outlive each guide.

### Window sizes and the empty right side

The owner fixed the left column at 400 points on 2026-12-02.

| | Width | Height |
| --- | --- | --- |
| Left column | 400 points, fixed | the window's |
| Window content, when the studio opens | 1500 points (the left column and 1100 for the page), or the screen's visible width if that is less | 820 points, or the screen's visible height if that is less |
| Smallest window content | 1160 points (the left column and 760 for the page), or the screen's visible width if that is less | 480 points |

A one-point separator divides the column from the right side. The window keeps its size whether something is open or not, so opening and closing never move it.

When nothing is open, the right side shows a native note, centered, in the system's secondary label color:

> **Nothing is open**
> Open a guide or a draft, or explore a site. Its page loads here in a new session, signed out.

The note is native text, not a web view, so the empty side has no configuration, handler, or scheme to check. The window's title is "Guide studio" when nothing is open, and `Guide studio · TITLE · HOST` while a page is open.

Alternative: the window shrinks to the left column when nothing is open and grows on **Open**. Lost: the window would move under the pointer on each open and close, and the author's chosen size would be lost.

### Leaving a site, and quitting

The owner decided on 2026-12-02: "Clicking the studio's red x or using cmd-q should quit the whole thing. There should be a separate control or path for the user to leave a currently open site and come back to the main studio to either inspect or start exploring a new recipe."

**Quitting.** The window's close button and **Quit Guide studio** (⌘Q) quit the studio, whether a site is open or not. Neither asks first.

**Leaving the open site.** Three paths leave the open draft, guide, or site, close its page, and bring back the home screen. The studio stays open after each:

- **Back to Home**, a button at the right of the work panel's header. It is labelled as a way back to the studio's home screen, not as a window's close. Its accessible name is "Leave NAME and go back to Home", or "Leave SITE and go back to Home" for an explored site. Under the header, a muted line says "Going back to Home ends this page's session. Drafts are saved as you work."
- **Back to Home** in the Window menu, ⌘W. `RunStudio` changes the shared menu's ⌘W item: while a site is open, its title is **Back to Home** and it calls `dismiss` on the open guide. While nothing is open, it is **Close**, and it closes the window and so quits the studio, as ⌘W does on any single-window app.
- A close that the guide itself asks for. In the studio's mode, the strip can still send `copied`, and `Host.Copied` answers with `Close`. `apply` then calls `GuideWindow.Close()`, which reaches `dismiss`.

Leaving never asks for confirmation. Drafts are saved as they are made, and only the sign-in is lost. In code, the action stays `studio.work.close` and the native call stays `dismiss`. Only the author-facing words say "Back to Home".

**Every close takes one path:** `dismiss`, then `finishClosing`, then `window.guidePanel?.closed()` in the left view. `finishClosing` calls `goGuideClosed` on the main thread, which marks the Go `GuideWindow` closed before the left view's script can run. The studio's `closed` callback runs later, on its own goroutine. So `internal/studio` treats a work whose window reports `Closed()` as no work, and does not wait for the callback. Without that, a quick **Open** right after a close could be refused by mistake. A work whose opener has not yet returned its window, so that its `ready` channel is still open, counts as open. No code calls `Closed()` or `Close()` on that work before `ready` closes.

**Focus.** On each open, the page view becomes the window's first responder, because the author's next step is on the page, such as signing in. In the left view, the work screen focuses its heading, which has `tabindex="-1"`, so the next Tab in the column starts at **Back to Home**. On each close, the left view becomes the first responder. The home screen focuses the **Open** button of the draft or guide that was just closed, or the address field of **Explore a site** after an explored site. Tab does not move between the left view and the page. The author clicks to move between them, as in stage 3's two views.

Alternatives:

- **The window's close button leaves the site first, and quits only when nothing is open.** Lost: the owner wants the window's close button to quit the whole studio.
- **A button labelled Close.** Lost: next to a page, "Close" reads as closing a window. The owner asked for a control that leaves the site and comes back to the studio.

### The studio's actions: one router for the one studio view

`studio.Handlers` returns one set of actions, and `cmd/guide-studio` serves it to the left view through one `app.Router`. The `Window` interface becomes:

```go
type Window interface {
    Address() string
    Closed() bool
    Close()
}
```

`webkit.GuideWindow` gains `Closed()`, which reads the flag that `goGuideClosed` sets. The flag is untagged and generic.

| Action | Body | Answer | Changed |
| --- | --- | --- | --- |
| `studio.state` | none | the checkout, the guides, the drafts, the sites | none |
| `studio.explore` | `address` | the proposal: `site`, `name` | none: it loads the address on the right side, then answers |
| `studio.draft.start` | `address`, `name` | the new state | It is also allowed while a site is open, as in stage 3 |
| `studio.draft.open`, `studio.guide.open` | `site` and `name`, or `name` | `null` | none: each loads the page on the right side |
| `studio.work` | none | the kind, the site, the address, and the outline; or `null` when nothing is open | `null` replaces the refusal "No work window is open." |
| `studio.work.close` | none | `null` once the page is closed | new: it waits for the work's `ready`, calls `Close()`, and waits for `Closed()`. After 10 seconds it refuses with "The page did not close." With nothing open, it answers `null`. |
| `studio.shown` | the checkout's path | `null` | self-check only, as today |

The refusal of a second open becomes "A site is open. Go back to Home before you open another." The left column never offers **Open** or **Explore** while something is open, so only an action sent outside the interface meets this refusal. The check stays in `internal/studio`, so the interface is not the only gate.

**Why one router is safe.** Stage 3 split the routers because the panel was a second studio view inside the guide window, beside the provider's page. It was kept to the one action that it needed. The boundary that protects the studio is which view holds a `broker` handler, not how many actions a handler answers:

- The page view has no message handler and no scheme handler. The strip has only `guide`, whose commands are `ready`, `press`, and `copied`. The left view is the only view with `broker`, and it accepts only its own main frame on its own origin. It loads only the studio's embedded files under a Content Security Policy of `default-src 'none'; script-src 'self'`, as the home window and the panel did.
- The home screen's actions were already answered for exactly this interface, from the same embedded files. Merging the screens into one view joins two studio views of equal trust, and it adds no new path from the page or the strip.
- What a merged router adds is `studio.work` and `studio.work.close`. They read the open address and close the page, and they need no secret.

A page test proves the first point. Go tests prove that the page's and the strip's messages cannot reach the router.

### The left column's interface

`cmd/guide-studio/ui/index.html` is the only entry page. `panel.html` and `panel.js` go. The screen that `main.js` draws depends on `studio.work`:

- **The home screen**, when `studio.work` answers `null`. It is as in stage 3, styled for a 400-point column: one column, and paths that wrap.
- **The work screen**, from `panel.js` and `screens/outline.js`. It shows, from the top:
  1. A header with the name, or the site for an explored site, and "draft · SITE", "guide · SITE", or "exploring · SITE", with **Back to Home** to its right.
  2. The line about going back to Home.
  3. The message area, fixed at the top of the scroll area, as in stage 3.
  4. **This page**, with the current address, or "Loading" before the first.
  5. The outline, as in stage 3.
  6. For an explored site with a proposal, **Start a guide**: the site, **Guide name** with the proposal, and **Start draft**. On success the message area says "Draft NAME saved. Go back to Home to open it." and the form goes. Stage 4 replaces this with starting the guide in place.

`window.guidePanel.navigated()` calls `studio.work` again, as in stage 3. `window.guidePanel.closed()` and a successful **Back to Home** both draw the home screen, after `studio.state` is read again so that a draft started while exploring is listed. Both are idempotent.

**Typed input survives.** The left view never reloads, so the memory in `state.js` holds the home screen's typed fields while the work screen is shown. The home screen comes back with the address and name as the author left them, unless an action took them. A proposal from **Explore** that **Start draft** has not used yet shows in the work screen while the site is open, and on the home screen's **Explore a site** after the author goes back to Home, with the same name field. So the stage 3 demo's path, which leaves the site and then presses **Start draft**, still works.

**A refusal shows where its action was taken**, as in stage 3: a refusal of **Open**, **Explore**, or **Start draft** shows beside that action on the screen that offered it. The work screen's actions refuse in its message area.

### The checkout's label

The owner approved this label and help line on 2026-12-02.

The home screen's first section changes from **Clone** to:

> **Broker checkout**
> `/path/to/agent-credentials-broker`
> The agent-credentials-broker checkout that the studio runs in. Written guides come from its `guides/` folder. The studio writes nothing here. Drafts stay in your studio store.

The label names what the directory is, and the line says what the studio does with it. Neither "clone" nor "worktree" helps a reader who does not know that the studio edits this project's own guides. The path stays the element that the self-check reads. `docs/reference.md` uses the same words.

Alternatives: **Guides folder**, showing `…/guides`. Lost: the studio checks the whole checkout's `go.mod`, and later stages write fixtures under `testdata/`. **Repository**. Lost: it suggests a remote.

### How stage 4 fits

Stage 4's **Capture this page**, its flow list, and **Mark a personal value** go in the work screen of an explored site, under **This page**. They run on the open guide through the same `GuideWindow`, and its `Run` works unchanged on the hosted views. Starting a guide in place replaces item 6 of the work screen, using `GuideWindow.Reload` on the open page. Nothing in this change constrains the capture store.

### The stage is proven by tests and a demo

| Boundary or claim | Proof |
| --- | --- |
| The page finds no studio handler. The strip finds only `guide`. The left view finds only `broker`. | A tagged page test evaluates in each view's page world with a guide open. It also evaluates in the left view with nothing open. Ported from `TestThePageFindsNoHandlerOfTheStudio`. |
| The left view's files reach only it. | A tagged page test: a fetch of `broker-panel://panel/` in the strip fails. A page navigation to it leaves the page where it was. The left view cannot navigate to `https://guide.test/`. The scheme is registered on the left view's configuration only. Ported. |
| The left view answers only its main frame. | A tagged page test with a recording handler: a frame inside the left view is refused and the handler records nothing. Ported. |
| The left column follows the page's address. | A tagged page test: after the page changes path, `guidePanel.navigated` has run and `Address()` has the new address. Ported. |
| The left column keeps its width. The page takes the change. | A tagged page test resizes the hidden studio window, with a guide open and with nothing open. |
| A fresh session for each open. | A tagged page test sets a cookie on `guide.test`, closes, and opens again in the same studio window: the cookie is gone. |
| **Back to Home** tears the guide down. | A tagged page test: after `Close()`, the right side holds no web view and shows the note, `guidePanel.closed` has run, `Closed()` is true, `OnClose` ran once, and the left view is first responder. A strip `copied` command on a hosted guide passes the same checks. The ⌘W item leaves the site and keeps the window, and closes the window once nothing is open. The window's close button quits with a site open. An untagged test holds a weak reference to a closed guide window's page view and finds it `nil`. |
| Focus moves with the work. | A tagged page test: after an open, the page view is first responder. After a close, the left view is first responder. Interface tests: the focused element after each screen switch. |
| One open at a time. | Go tests of `internal/studio`: each open is refused while something is open. A window that reports `Closed()` frees the place before its callback runs. Interface tests: the work screen has no **Open** or **Explore**. |
| The checkout and the store are unchanged. | `TestWorkWindowsWriteNothing`, renamed `TestOpeningAndClosingWriteNothing`, adds `studio.work.close`. |
| The signed app holds no studio window. | The `go list` test selects the new tagged files only with the tag. The signed-build test's markers are `broker-panel`, `StudioWindow`, `StudioGuideWindow`, and `OpenGuideInStudio`. An untagged page test still finds the configuration app's guide window with two views. |
| The configuration app's guide window is unchanged. | The untagged page tests of `app/webkit` run unchanged. |
| The same guide as the configuration app. | `TestTheStudioShowsTheSameStepAsTheApp`, `TestTheWorkWindowRelaysNoClick`, and `TestTheStudioFillUsesOnlyNonSubmittingMenus` open the studio's guide in a studio window. |
| The program wires it. | A tagged Go test of `cmd/guide-studio`: the opener hands `OpenGuideInStudio` the configuration app's guide with `NoRelay`, and the one router answers the home screen's actions and `studio.work`. A tagged page test runs the real interface and router in a hidden studio window. |

**The owner's demo** runs after the second pull request's checks pass. It uses GitHub with the owner's account and creates no token. It keeps stage 3's checks: sign in by dragging from 1Password, copy and paste, resize, and reopen signed out.

1. In a clean checkout, run `git status --porcelain` and confirm that it prints nothing. Run `go run -tags studio ./cmd/guide-studio`.
2. One window opens. The left column shows **Broker checkout** with the path and its help line. The right side says "Nothing is open". Drag the window's edge narrower and wider: the column keeps its width.
3. Under **Explore a site**, enter `https://github.com/settings` and press **Explore**. GitHub's page loads on the right side, and the left column shows "exploring · github.com", **This page**, and **Start a guide** with the proposed name. Finish the name as `github-demo`, or as another unused `github-` name if that one is taken, and press **Start draft**. The message says “Draft NAME saved. Go back to Home to open it.” with the name you chose. The form disappears.
4. Press **Back to Home**. The right side says "Nothing is open", and the home screen lists the draft.
5. Type `https://example.com/typed` under **Explore a site** and do not press **Explore**. Press **Open** on the draft. GitHub's root loads on the right side. The strip shows the draft's name and "This guide has no steps yet." The left column shows the name, "draft · github.com", the address, and "No steps yet", and has no **Open** or **Explore**.
6. Sign in on the page: drag your login and password from 1Password into the fields, and enter the code. Check that **This page** follows the sign-in pages.
7. Go to **Settings**. Check that **This page** shows the new address. Copy a word on the page and paste it into GitHub's search field.
8. Drag the window's edge narrower, then wider. Check that the column keeps its width and the page takes the change.
9. Press ⌘W, which the Window menu names **Back to Home**. The page closes, the studio stays open, and Home focuses the draft’s **Open** button. The address field still holds `https://example.com/typed`. Click the address field, select its contents, and paste the copied word into it, then restore the address.
10. Press **Open** on the draft again. Check that the page is signed out. With the site still open, press the window's close button: the studio quits.
11. Start the studio again and press ⌘Q: it quits.
12. Run `go test -race -tags studio -run TestThePageFindsNoHandlerOfTheStudio -v ./app/webkit`. Run `git status --porcelain` and confirm that it still prints nothing.

If the window misbehaves in a visible run, such as focus that stays in the column while the author types on the page, report it with the step to the owner before stage 4.

### Architecture model

The C4 model in `docs/architecture` shows the studio window, left column, and hosted guide. The second pull request removes the separate stage 3 entry point.

## Risks / Trade-offs

- **Two web views of different trust side by side in one window.** Focus or the Edit menu could act on the wrong view. → Each view keeps its own configuration. The demo checks typing on the page, and copy and paste in both views.
- **A torn-down view lingers.** A pending `callAsyncJavaScript` completion or the KVO observer could hold the page view after **Back to Home**. → `closed` checks stay in every completion, as today. `closeViews` removes the observer. The fresh-session test does not depend on release timing, because each open gets a new store.
- **A mistake in the untagged extension points changes the configuration app's guide window.** → The untagged page tests run unchanged, and one counts the window's views. The base class's `presentContent:visible:` and `dismiss` hold today's code.
- **The window's close button quits the studio with a site open**, which ends the sign-in and loses typed input. → The owner chose this. **Back to Home** and ⌘W leave only the site.
- **A page released late keeps running.** → `finishClosing` breaks the retain cycle, and an untagged test proves the page view is released.
- **400 points is narrow for the home screen.** → Paths wrap, and rows stack their details. The interface tests load the home screen at 400 by 600 points. The owner chose 400 points. A stage whose tools need more width proposes the change to the owner.

## Migration Plan

None. The store and the drafts are as stage 3 left them.

## Open Questions

None. The owner decided each question on 2026-12-02:

- **Quitting and leaving a site.** The window's close button and ⌘Q quit the studio. **Back to Home** and ⌘W leave the open site. See "Leaving a site, and quitting".
- **The checkout's label.** **Broker checkout**, with the help line of "The checkout's label".
- **The left column's width.** A fixed 400 points, as in "Window sizes and the empty right side".

## Candidate ADRs

- **The studio shows its controls and the provider's page in one window, and hosts the guide's own views, built for each open, compiled only into the studio's build.** This is carried from `add-studio-open-site`. Two windows lost twice, and every later stage puts its tools in the left column. The alternative of re-creating the page's checks in the studio lost too. Settle it at this change's archive, by what was built.
  - Settled at archive, 2026-12-02: [ADR 7](../../../../docs/architecture/0007-host-the-guide-studio-and-a-fresh-guide-for-each-open-in-one-window.md). As built, all four conditions hold. Reversing it means moving the native host and every later stage's interface. Two windows were built and lost, and the iframe and the copied checks lost. Stage 4 and every later stage put their tools in the left column. ADRs 4 and 6 record the build tag and the store, not the window.
