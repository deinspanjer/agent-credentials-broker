# Design

## Context

See proposal.md, Why. After `add-studio-open-guide`, `cmd/guide-studio` runs one window through `webkit.Run`: the home screen, whose interface in `cmd/guide-studio/ui` sends every action through `app.NewRouter` to the handlers of `internal/studio`. **Open** shows a read-only outline in that window. No provider page opens.

The configuration app's guide window is `webkit.OpenGuide` in `app/webkit`: an AppKit window with two `WKWebView`s. The strip, above, loads `broker-guide://strip/` from Go's embedded files and posts to one handler, `guide`. The page, below, loads only HTTPS in a non-persistent data store and has no message handler at all. `guide.Host` decides which calls of the page script to make, and only on the recipe's routes. The host's mode for the studio, `NoRelay`, relays no next action and reads no token, and still names actions of the old studio in the strip, such as "press Add the first step", which no longer exist.

`app/webkit` is linked by the configuration app. ADR 4 requires behavior that only a developer should reach to be compiled in with a tag that the shipped build does not set. Go applies a file's build constraint to the Objective-C files of a cgo package too ([go command, build constraints](https://pkg.go.dev/cmd/go#hdr-Build_constraints)).

`design/guide-studio/design-notes.md`, "One window: the guide window takes a panel from its caller", sketches the window. Where this design and the notes disagree, this design holds for this stage.

## Goals / Non-Goals

**Goals:**

- One work window per draft, guide, or explored site: the provider's page, the strip, and the studio's panel.
- A panel that the provider's page and the strip cannot reach, and that the configuration app's executable does not hold.
- A strip in the studio's mode that shows the guide's own texts.

**Non-Goals:**

- Tools on the page: picking, capturing, marking, verifying. Stages 4, 8, 9, and later add them.
- Moving the existing studio-only parts of `app/webkit` and `internal/guide`, such as `Run`, `StartScripts`, `Reload`, and `NoRelay`, behind the tag. Stage 5 does that.
- Showing, choosing, or changing test values in the panel. Stage 11 adds that.
- Starting a guide from an explored site in its window. Stage 4 adds that.

## Decisions

### Two pull requests under one change

The change is too large for one reading: the panel is new Objective-C and a new boundary between web content and Go, and the studio's side adds actions, an interface, and a host change. It lands as two pull requests, each with its own tests passing:

1. **The panel.** Task groups 1 and 2: the archive of `add-studio-open-guide`, and the panel in `app/webkit`, with its page tests and the build test of its files. Nothing calls the panel yet. A reviewer reads the window and its boundary alone.
2. **Work windows.** Task groups 3 to 6: the strip's texts, the studio's work windows, the panel's interface, the home screen, the signed-build markers, the documentation, and the demo.

The change is archived after the second pull request merges, as the first task of the next stage.

Alternative: one pull request of about two thousand lines, a third of it Objective-C. Lost: the boundary that keeps the provider's page away from the studio would be read alongside the interface and the actions, and a fault in it is the one that matters most.

### The panel is a part of the guide window, compiled only with the tag

`webkit.OpenGuideWithPanel(g Guide, p Panel)` opens the guide window of `OpenGuide` with a third view. It exists only in a build with the `studio` tag:

```go
type Panel struct {
    Files  fs.FS                      // the panel's interface
    Page   string                     // the file that the panel loads first, such as "panel.html"
    Handle func(message []byte) []byte // answers each message, as webkit.Config.Handle does
}
```

**Layout.** The panel is 400 points wide, full height, at the window's right edge. The strip and the page keep their layout in the rest and follow a resize; the panel keeps its width. The window opens with its content 1500 points wide, a page of 1100 beside the panel, or as wide as the screen's visible frame if that is less. Its smallest content width is 1160, a page of 760 beside the panel, or the screen's width if that is less. The height stays as it is.

**Isolation.** The panel's view has its own configuration:

- A non-persistent data store of its own.
- The scheme `broker-panel`, host `panel`, served from `Panel.Files` by a scheme handler that only this configuration registers. The strip's and the page's configurations have no handler for it, so neither can load a panel file.
- One message handler with a reply, `broker`, in the page world, on this configuration's user content controller only. It accepts a message only from the panel view's main frame whose origin is `broker-panel://panel` and whose body is a string. It refuses any other with a fixed text. Accepted messages reach `Panel.Handle` on their own goroutine, and the handler's return value is the reply, as `webkit.Run` does for the app's window.
- A navigation policy that lets the panel load only `broker-panel://panel/` addresses.

The page view gains nothing: it still has no message handler, and the strip keeps only `guide`. A message handler belongs to one view's user content controller ([WKUserContentController](https://developer.apple.com/documentation/webkit/wkusercontentcontroller)), so the provider's page cannot reach the panel's.

**The page's address.** After each change of the page's address, once the Go window has recorded it, the panel's code calls `window.guidePanel?.navigated()` in the panel view's page world. The panel then asks its caller for what to show. The address itself goes through the caller, which reads `GuideWindow.Address()`, so the panel and Go agree on one value.

**What stays in the untagged files.** The untagged window code gains small extension points that name no studio feature: the window's interface moves from `guide_darwin.m` into a header so that a tagged file can subclass it; the window is made through a function that takes the class to make; and the class has methods for its initial and smallest content size, for laying out its views, for a change of the page's address, and for closing, which the base class implements as today. The configuration app's window has the same two views, sizes, and behavior as before.

**The tagged files.** `guide_panel_darwin.go` and `guide_panel_darwin.m` carry `//go:build studio`. The Objective-C subclass is `GuidePanelWindow`. The test helpers that cgo needs outside test files go in a tagged file of their own. The names `broker-panel`, `GuidePanelWindow`, and `OpenGuideWithPanel` are the markers that the signed-build test searches for.

Alternatives:

- **Two windows side by side**, the home window and the guide window. Lost: the author's eyes and pointer cross windows for every result, and the windows drift apart when one moves. It stays the fallback if the panel does not hold up in a visible window.
- **The panel in the untagged window, unused by the app.** Lost: the signed app would carry a view with a message handler beside a provider's page, kept apart only by the absence of a caller. ADR 4 rules it out.
- **The page inside the studio's home window.** Lost: the guide window's checks of origin, routes, and HTTPS, and its data store that ends with the window, would need a second home.
- **The panel pushes the address into the panel's script.** Lost: two sources of the address, the window's and the panel's, which could disagree after a quick second navigation.

### One work window at a time, opened through the program

`internal/studio` decides what a work window shows. `cmd/guide-studio` opens it. The two meet in a function type, so `internal/studio` stays testable without WebKit:

```go
type Work struct {
    Kind   string        // "site", "draft", or "guide"
    Site   string
    Name   string        // "" for a site
    Recipe *guide.Recipe // the guide's, or one without steps for a draft or a site
    Values guide.Values
}

type Window interface{ Address() string }

// Opener opens the work window. closed runs once, after the window closed.
type Opener func(work Work, closed func()) Window
```

`studio.Handlers` takes the opener. The studio keeps at most one work window. An action that would open a second is refused with "A work window is open. Close it before you open another." The window's `closed` callback frees the place.

`cmd/guide-studio` opens a work window as `app.GuideWindow(recipe, values, onClose)` with `NoRelay` set, through `webkit.OpenGuideWithPanel`. So the page view, its data store, the page script, the host, and its checks are those of the configuration app's guide window. `onClose` clears the outcome's token, which the studio's mode never holds, and calls `closed`. The panel is the interface's `panel.html`, served from the embedded `ui` files, with a router of its own.

The program's opener builds the `webkit.Guide` and the `webkit.Panel` first and then hands both to an open function, which is `webkit.OpenGuideWithPanel` in the program and a recorder in the wiring test. The window that the open function returns is the `Window` that `studio.work` reads. If the panel asks before the opener returns, the handler waits for that window before reading its address.

**The panel's router serves one action**, and the home screen's router does not serve it:

| Action | Body | Answer |
| --- | --- | --- |
| `studio.work` | none | `kind`, `site`, `address` (the page's current address, or empty before the first), and the outline: `name` for a draft and a guide; `steps` for a draft and a guide; and `title`, `service`, `version`, and `interruptions` for a guide. |

With no work window open, it is refused with "No work window is open." The outline is the one that stage 2's `studio.draft.open` and `studio.guide.open` answered, taken when the window opened; a draft cannot change in this stage.

Alternatives:

- **Any number of work windows.** Lost: two windows on one site would each have a session of their own, and stage 7 makes one studio per site the rule. One window is the smaller promise to keep now.
- **Opening another closes the current window.** Lost: it would end a sign-in in progress without asking.
- **`internal/studio` imports `app/webkit`.** Lost: the store, the names, and the actions would need a WebKit window in every test.

### Where each work window opens

| Opened from | Recipe that the window runs | Address that it opens |
| --- | --- | --- |
| **Open** on a draft | Built in memory: the draft's name as name and title, its origin, no routes, no steps. | `https://SITE/`, the root of the draft's site. |
| **Open** on a written guide | `guide.Parse` of `guides/NAME.json`. A guide that fails the check is refused, as in stage 2. | The guide's opening address with the test values in place. |
| **Explore a site** | Built in memory: no name, the site as title, the address's origin, no routes, no steps. | The address that the author typed. |

**A draft opens on the root of its site.** Stage 2 keeps only a draft's origin, because a path or query can hold a personal value and nothing checks for one before stage 4. The root holds no personal value, and a provider's root leads to its sign-in and its settings. Alternatives:

- **Ask for the address again on each Open.** Lost: a field and a refusal on every open, for an address the author then navigates away from.
- **Keep the explored path in the draft.** Lost: it can hold a login, such as `https://example.com/alice/settings`, and stage 4's check does not exist yet.
- **Remember the explored address in memory and open the draft there.** Lost: it works only in the session that explored, and a draft opened after a restart would open elsewhere.

A recipe with no routes never places the page on a route, so the host makes no call of the page script, and the page view runs no script of the guide. The explored address lives only in the in-memory recipe and the page view, and no file holds it.

The studio uses a lowercase host and omits the default HTTPS port from site keys and origins. A non-default port still identifies a different site. Stage 2 kept an explicit `:443` in the draft directory and saved origin. Such drafts appear under the same site as new drafts and open on the canonical root. Opening a draft checks its saved origin against its stored key and does not rewrite the store.

**The test values** are fixed in `internal/studio` until stage 11 shows them: the token name `guide-studio test YYYY-MM-DD` with the local date, an expiry of 7 days, read for each permission level, and selected repositories with none listed. The guide uses those values where the recipe refers to them. Literal presets in the recipe's opening address apply as written on page load, before any fill. The test values do not cap permissions. Check the actual permissions and repository access on the provider's page before creating a token by hand.

**Explore a site** checks the address as stage 2 does, then refuses when a work window is open, then opens the window and answers with the proposed name. A refused explore proposes nothing.

### The strip shows the guide's own texts

In the studio's mode, `guide.Host.Strip` shows what the configuration app's strip shows, with two differences:

- Where the guide would offer its next action or read the token, the strip offers no button and says to press it on the page, or that the studio reads no token, as today.
- For a recipe without steps, on a page of its origin, the status is "This guide has no steps yet." for a draft, and "No guide yet." for a recipe without a name, which is an explored site. The title is the draft's name or the site. Off the origin the strip shows the guide's own text for a page outside the origin.

The texts and overrides that named actions of the old studio's window are removed. The new empty-outline texts and literal opening addresses for route-free work compile only with `-tags studio`. The untagged host uses inert implementations for both. The configuration app's strip does not change.

Alternative: leave the strip as the host shows a recipe without routes. Lost: it would say "Go back to the token page" on every page of a draft's site.

### The panel's interface

`cmd/guide-studio/ui/panel.html` loads `panel.js`, which uses the existing `bridge.js`, `elements.js`, and `studio.css`. From top to bottom the panel shows:

1. The name of what is open, the site, and its kind: "draft", "guide", or "exploring".
2. A message area, fixed at the top of the panel's scroll area. A refusal shows here. Later stages put results, questions, and the next action here.
3. **This page**: the page's current address, or "Loading" before the first.
4. The outline: for a guide, its service and version, its interruptions, and its steps in order; for a draft, its steps or "No steps yet."; for a site, "No guide yet."

The panel calls `studio.work` when it loads and on each `guidePanel.navigated()`. A refusal replaces the message area's content and leaves the rest as it was. The panel has no control that changes the draft, the guide, or the page. `ui/screens/outline.js` moves into the panel's use, and the home screen loses its outline screen and its **Home** button.

### The home screen

- **Open** on a row sends `studio.draft.open` or `studio.guide.open`, which now open a work window and answer with nothing. A refusal shows beside the row, as other refusals do.
- **Explore a site**: the button that sends the address is **Explore**. On success the work window opens, and the form shows the site, the name field with the proposal, and **Start draft**, as in stage 2.
- Typed input, the lists, and **Start draft** behave as in stage 2. An **Open** takes no typed input, so the text in the address and name fields stays after an **Open** that opens a work window and after one that is refused.

**Where a refusal shows.** A refusal shows where its action was taken. The actions of the home screen, **Open**, **Explore**, and **Start draft**, refuse on the home screen, beside the action, also while a work window is open; the panel shows the refusals of its own actions only. The home screen is where the author pressed, and the panel of an open window belongs to a different draft, guide, or site than the one a refused **Open** names.

The home window stays as it is while a work window is open. Whether it should hide or show only what is open is left to a later stage, when the panel has tools and the home screen less to do.

### The stage is proven by tests and a demo

| Claim | Proof |
| --- | --- |
| The page finds no studio handler; each view finds only its own. | A tagged page test evaluates in each view's page world: the page sees no `window.webkit`, the strip sees only `guide`, the panel sees only `broker`. |
| The panel's files reach only the panel. | A tagged page test: a fetch of `broker-panel://panel/panel.html` fails in the strip, and a page navigation to it is cancelled. The panel cannot navigate to `https://guide.test/`. |
| A panel message reaches the caller and is answered; others are refused. | A tagged page test with a recording handler: a message from the panel's main frame is answered; one from a frame inside the panel is refused and does not reach the handler. |
| The panel follows the page's address. | A tagged page test: after the page goes to another path, `guidePanel.navigated` has run, and `GuideWindow.Address()` is the new address. |
| The panel keeps its width. | A tagged page test resizes the hidden window and reads the views' frames. |
| A new session per window. | A tagged page test sets a cookie on `guide.test` in one panel window, closes it, and opens another: the cookie is gone. |
| The app's build has no panel. | A Go test asks `go list` for the files of `app/webkit` without and with the tag: the panel's files are selected only with it. An untagged page test finds two views in the configuration app's window. The signed-build test searches the app's executable and a studio build for the markers. |
| The same guide as the configuration app. | A tagged page test opens `form.json` through `app.GuideWindow` with and without `NoRelay` and a panel: both strips show the same step on the same page, and **Fill this step** sets the same fields. A tagged Go test of `cmd/guide-studio` checks the guide description and the panel's entry page, embedded files, and handler. A tagged page test runs the panel's interface and router with a native work window and checks that the panel reports that window's address before and after navigation. |
| No next action or submission from the studio. | A tagged page test on `form.json`'s token form checks that the strip offers no **Generate token** button and a press records no click. The `menus.json` page tests record the menu clicks needed to fill a field and verify that they submit nothing. |
| The strip's texts. | Go tests of the host: in the studio's mode each strip of the hand-made replies equals the app's but for the two replaced offers; a recipe without steps shows its text on the origin and the outside text off it. |
| One window, where each opens, nothing written. | Go tests of `internal/studio` with a recording opener: each work's kind, recipe, values, and address; a second open refused; a free place after `closed`; `studio.work` answers and refusals; a failing guide refused; the store and the clone byte for byte unchanged after opening, navigating, and closing. |
| The panel's interface and the home screen. | Interface tests in Playwright's WebKit with stub routers. |

**The owner demo** runs after the second pull request's checks pass. It uses GitHub and the owner's account and creates no token. Outside this demo, check the provider's permissions and repository access before creating a token by hand. A written guide can apply literal presets as soon as the page opens.

1. In a clean clone, run `git status --porcelain` and confirm it prints nothing. Run `go run -tags studio ./cmd/guide-studio`.
2. Under **Explore a site**, enter `https://github.com/settings` and press **Explore**. A work window requests that address. The panel says "exploring", and **This page** reports the current address if GitHub redirects to sign-in. Close the work window. If the home screen has no draft named `github-demo` on `github.com`, finish the proposed name as `github-demo` and press **Start draft**. If that name is taken on another site or by a written guide, use another unused `github-` name for the rest of the demo.
3. Press **Open** on the draft. The work window opens GitHub's page at `https://github.com/`. The strip shows the draft's name and "This guide has no steps yet." The panel shows the name, "draft", `github.com`, the current address, and "No steps yet."
4. Sign in on the page with your login, password, and code. Check that **This page** follows the sign-in pages.
5. Go to another page, such as **Settings**. Check that **This page** shows the new address. Copy a word on the page and paste it into GitHub's search field.
6. Drag the window's edge narrower, then wider. Check that the panel keeps its width and the page takes the change.
7. Close the work window and press **Open** on the draft again. Check that the page is signed out and the draft is still listed on the home screen. Close the studio.
8. Run `go test -race -tags studio -run TestThePageFindsNoHandlerOfTheStudio -v ./app/webkit`. The fixture page finds no studio handler. Run `git status --porcelain` again and confirm it still prints nothing.

If the window misbehaves in a visible run, such as a page that takes no typing or a panel that covers the page, the owner chooses between a repair and the fallback of two windows before stage 4.

### Architecture model

No change. The studio is a developer tool that the C4 model in `docs/architecture` does not show.

## Risks / Trade-offs

- **A visible window behaves differently from a hidden one**: focus between three views, the edit menu, a small screen. → The tests run hidden windows; the demo checks typing and copy and paste in a visible one. The fallback is two windows side by side, at the owner's choice.
- **A provider's sign-in may not work in an embedded web view**, such as a passkey that needs an entitlement the studio does not have. → The author signs in with a password and a code, as in the configuration app's guide window. The window is the configuration app's, so the studio meets the same limits that the guide's user meets.
- **A mistake in the untagged extension points changes the configuration app's guide window.** → The untagged page tests of the guide window run unchanged, and a test counts its views.
- **The panel's handler could be reached from the page.** → The handler exists only on the panel's configuration, the panel accepts only its main frame on its own origin, and page tests probe each view.
- **The studio builds a recipe in memory that the recipe check would refuse.** → It runs only with no routes, so the host never calls the page script; and it never reaches a file.
- **A written guide can prefill a real form.** → Its opening address can carry both test values and literal presets. **Fill this step** can set fields and press non-submitting controls. Neither operation submits the form. The author checks the actual permissions and repository access before creating a token by hand.

## Migration Plan

None. The store and the drafts are as stage 2 left them.

## Open Questions

None for this stage.

## Candidate ADRs

- **The provider's page and the authoring tool share one window: the guide window hosts a caller-supplied panel, compiled only into the studio's build.** Every later authoring stage puts its interface in the panel, two windows lost, and reversing it later means moving every stage's interface.
  - Settled at archive, 2026-12-02: no ADR yet. On the day of the archive the owner decided that the studio becomes one window, with the home screen and the work in a left column. `add-studio-one-window` reshapes which window hosts which view. The decision passes the ADR bar only once that shape is built, so that change carries this candidate.
