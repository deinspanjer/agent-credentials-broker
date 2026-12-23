# Design

## Context

See proposal.md, Why. As stage 9 left the studio:

- **Where a recipe opens.** `recipeFile.work` in `internal/studio/recipe.go` builds the recipe that runs. It sets `Open` to the site root for every draft, and for a guide whose `open` fails the check. `Host.OpenAddress` puts the test values into `Open`, and the window loads the result once, when it opens. `checkOpen` in `internal/guide/check.go` already requires an HTTPS address of the recipe's origin, on one of its routes, without a fragment and without a user name.
- **The play.** `setPlay` in `internal/studio/play_studio.go` replaces the play's state and calls `Host.TrackPlay`. That call keeps the host's current reading as the play's first evidence. Each later accepted read reaches the play as a `guide.PlayRead`, with the document's identity and the steps whose markers were found. Navigations between two polls lose none.
- **The page's address.** `studio.work` sends the live, unscrubbed address to the left column as `address`. The interface shows it in **Capture and mark** and uses it to tell one page from the next. `pageView.PagePath` sends the scrubbed path, which heads the report.
- **The window.** `StudioWindow` lays out the 400-point column, a separator, and the right side. `StudioGuideWindow` puts the shared `GuideWindow`'s strip and page in the right side. `GuideWindow` keeps the committed document's address apart from WebKit's `URL`, which can name a load that has not arrived. It reports a document through `pageDocumentDidActivate`.

### What WebKit does

Checked on macOS 27.2 with small programs that load pages from a local server, without a provider. The design depends on each:

| Observation | Consequence |
| --- | --- |
| After `loadRequest:`, `URL` names the new address at once. `didStartProvisionalNavigation` comes only after a later turn of the main queue. | `pageAddressDidChange:` waits one turn and then takes the new `URL` for a change within the page. For a load that the app starts, the new address would become the address of the old document. A link that opens a new window has this fault today. |
| When a second load replaces a first, the first fails with `NSURLErrorCancelled` while `URL` already names the second. | The failure must not restore a document or show a message. |
| `loadRequest:` with an address that differs from the page's only in its fragment gives no start, no commit, and no failure, and it cancels a load that has not arrived. The same address again, and the same address without its fragment, give a start and a commit. | A load must not be marked as pending in the first case, and it must end a pending one, or the page stays pending. The other two are real loads. |
| A failed load restores `URL` to the document still shown before the failure callback. A redirect changes `URL` before the commit. | The bar takes its address when a document becomes active, not when `URL` changes. |
| A page that calls `element.focus()` makes its `WKWebView` the first responder. Keys typed after that went to the page, not to a native text field or a second `WKWebView` in the same window. | A page that focuses its own field can interrupt the author's typing (see "The bar is separate from the page"). |

## Goals / Non-Goals

**Goals:**

- A draft opens, and each play starts, on the page that the recipe names.
- During a play, one press opens the page of the expected step, wherever the recipe says where that is.
- The author sees and sets the page's address where a browser has it.
- A sign-in, a redirect, and a slow load read as normal.

**Non-Goals:**

- A browser. The bar has no back, forward, reload, history, search, or completion.
- An address for a step other than those on the opening page (see Decisions).
- Writing the opening address in the studio.

## Decisions

### Stage 9 is archived first

Task 1.1 archives `add-studio-repair` after its owner demo (its task 5.3), because this change's delta modifies requirements that stage 9 adds or changes. Its design has two candidate ADRs: "Locate a recipe's parts by what the page submits, chosen on the live page" and "A studio edit changes the draft's file in place". The task judges each by what was built, writes those that clear the bar under "Decision records" in `AGENTS.md`, and names a declined one with its reason in the pull request.

### A draft opens where its recipe says

`recipeFile.work` sets `Open` to the site root when the recipe has no `open` or its `open` has a failure, for a draft and a guide alike. It sets a new `Work.opensAtStep` to true in the other case, and then always sets the test values. Today a draft without steps gets none, so `{tokenName}` would load as nothing. The work window keeps that value from `show` and from each `replaceRecipe`. `false` means that the root is only a stand-in, so the button is not offered.

A recipe without routes always fails `checkOpen`, so its address with placeholders is never loaded as written. A draft that **Explore a site** started has no `open` and loads the root.

### One method starts a load

`GuideWindow` gains `loadPage:`, in the shared file, for each load that the app starts itself: the first one, a link that opens a new window, and the studio's loads. It:

1. asks whether the load stays within the page: the new address has a fragment, is not the document's address, and equals it apart from the fragment. If so, it clears any pending load, calls `loadRequest:`, and leaves the rest to the path for changes within the page. Otherwise it marks the page as provisional;
2. calls `loadRequest:` and keeps the returned navigation as the current one, so the end of a replaced load is ignored;
3. tells the host that a load began, as `didStartProvisionalNavigation` does, so the host drops its reading and any call in flight at once.

`pageDocumentDidActivate` gains the document's address as its argument, or nil when there is none. Both names say nothing about the studio, and no page check moves.

Alternative: keep this in the studio's subclass. Lost: the provisional flag and the current navigation are private to the shared class, and the shared path for new windows needs the same rule.

### Play loads first and then starts

`studio.play.start` does this, with no lock held during step 2:

1. It checks, as today, that a recipe with runnable steps is open.
2. It calls the window's new tagged `LoadOpening`. That takes the address from `Host.OpenAddress`, checks that it is HTTPS and of the recipe's origin, and runs `loadPage:` on the main queue. It returns once the load has begun, or false when the window is gone.
3. It takes the locks, checks that the same work is still open, and sets a new play.

After step 2 the host holds no reading, so `TrackPlay` finds nothing of the old page to keep. Without that order, **Play** on a page that shows a finished first step would count it and expect the second. The wait holds no lock because AppKit takes `workWindows.mu` on the main queue to validate the Window menu.

If the load fails, WebKit keeps the old page, the bar says so, and the guide reads the old page again. The play then judges it as it judges any page that the author reaches.

`LoadOpening` hands the address to no other code of the studio. A false answer refuses with stage 4's "The page changed. Try again." **Play** gets the tooltip "Loads the page where the guide starts.", because the page now moves when the author presses it.

Alternatives:

- **Start the play, then load.** Lost: the old page's reading reaches the new play first.
- **Clear the site's cookies on Play again.** Lost: the requirement keeps the session, and each start would need a new sign-in.

### Which steps get the button

`playView` gains `open`, with a `label` and an optional `advice`, when all of these hold:

- the window shows a document that the studio has read, on any site;
- the guide recognizes no marker of the expected step on it;
- `opensAtStep` is true;
- the expected step is the first step of the recipe's file, or the play found its marker on the page at the opening address.

"First" means first in the file, not first of those that run. When the first step fails the check, the opening address is still that step's page, so the second step needs evidence like any other.

**The page at the opening address** is a document of the same origin and path, whose fragment is empty and whose query holds no parameter that the opening address lacks or gives another value. Three cases decide this:

- A form reached through the site's settings has no preset parameters. It is the same page.
- A wizard that keeps its path and adds `?step=2` is not. Loading the opening address would send the author back to its first page.
- A site that adds a parameter of its own is not. The author loses the button for a later step there, and nothing goes wrong.

The host knows the address of each reading, so `guide.PlayRead` gains `AtOpening`, set in the tagged `keepPlayRead`, and `Seen` gains the same for the current page. No address leaves the host for this. The play keeps the IDs of the steps found that way. **Play again** clears them. A recipe change removes a step whose marker changed, and all of them when `open` changed.

A wizard that changes nothing in the address, not even its query, cannot be told from a one-page form. The button is then offered for its second step and loads its first page. The requirement's wording has the same result, and the play still says which step it expects.

`studio.play.open` checks the offer again under the lock, loads as **Play** does, and leaves the play's progress alone. It refuses with "The page changed. Try again." when there is no offer any more.

### What the panel says

The button comes directly below the play's line, before **If this page should show it**. The line keeps stage 9's words.

| The author is | The panel shows |
| --- | --- |
| on a page that does not show the step | The play expects step 1 “Token name”. Go on to the page that shows it. If this page asks you to sign in or confirm your identity, do that first. **Open this step's page** |
| on an interruption that the recipe names, or on another site | the page's own line of stage 9, then the same sentence and button |
| on the page at the opening address, which does not show the step | The play expects step 1 “Token name”. The guide starts on this page, but does not see the step yet. If this page asks you to sign in or confirm your identity, do that first. **Load this page again** |
| on any of these, after the play saw the expected step, if that step has a next action | The play expects step 3 “Generate token”. If this page comes after that step, or asks you to sign in or confirm your identity, stay on it. Otherwise, go on to the page that shows the step. **Open this step's page** (On the opening page, the line of the row above stays, and the last sentence is left out.) |

The studio cannot tell a sign-in, a two-factor page, or a page that follows a submission from any other page, unless the recipe names it. So the sentence about signing in comes with every offer, and the button never has the primary style: it is right on a settings page and wrong on a confirmation, and both can look the same to the studio.

The last row protects a page that cannot be opened twice, so its line does not begin with an instruction to leave. It needs a next action because only pressing one leads from the step to another page; for any other step the sentence would be noise on a settings page. A one-page form's last step stays expected after the author presses **Generate token**, until the guide sees what follows. If the marker of what follows is wrong, the page in the window can be the one that shows the token once.

The new sentence on the opening page takes the place of "Go on to the page that shows it." only where stage 9 would show that one. "Continue until the next step appears." and "Finish the earlier step on this page first." stay. While a pick is pending, the interface hides the sentence as it hides the other two. The disclosure stays closed, because a site can show its sign-in at the same address.

Pressing the button moves the focus to the section's heading, because the button goes while the page loads.

**While a page is on its way**, the panel says "Reading the page…". Today it checks the origin of the requested address first and says "This page is on another site." while the old page is still in view. It now checks whether a document is there first, in `reportAt` and in `inspectPage`.

When the first load failed, no document is there. The report and the strip both say "No page has loaded yet." Today the report says "Reading the page…" for good, and the strip says that the guide continues when the page returns to the site. The strip's text is a studio state in the tagged `host_studio.go`; the configuration app keeps its own.

Alternatives:

- **The primary style, or no sentence, once a step has shown since the load.** Lost: a site can ask for the password again at any time, also after the form was sent.
- **No button until the sign-in is over.** Lost: the requirement offers it on every page that does not show the step, and a site that ends its sign-in on its start page needs it at once.
- **"Open the token page" as the label.** Lost: the button can open any step's page, and the strip uses these words for a page off the routes.
- **The step's number in the label.** Lost: the line above names the step.

### The address bar is a native view

`StudioAddressBar`, in a new tagged file of `app/webkit`, is an `NSView` with an `NSTextField`, a **Loading…** label, and a message line. `StudioWindow` places it at the top of the right side and gives the strip and the page the rest. `presentContent:` adds it, and `dismiss` removes it. A recipe without a usable site loads no page and has no bar.

The bar is 44 points high, with a field of 28 points. The message line adds 24 points while it shows, and the page gets that much shorter. The field cuts a long address at its end, so the host stays in view. It has the accessibility label "Page address", and VoiceOver announces the messages. The colors are the system's, so it follows dark mode.

Alternatives:

- **HTML in the strip's view.** Lost: the strip is part of the guide that the configuration app ships.
- **A third web view.** Lost: it needs its own message handler and scheme to do what one text field does, and D10 would have more to keep out of the app.
- **The bar above the whole window.** Lost: the address belongs to the page, not to the left column, and the owner asked for it above the page.

### What the bar shows

| State | Field | Beside or below it |
| --- | --- | --- |
| A page is there | the document's address | nothing |
| A load runs that the page, **Play**, or the button started | the address of the document still shown | **Loading…** |
| A load runs that the bar started | the typed address, with `https://` if it had no scheme | **Loading…** |
| The first load runs | the address that the studio asked for | **Loading…** |
| A redirect ended on another page | that page's address | nothing |
| The page changed its address without a load | the new address | nothing |
| A load failed, and a page is still there | that page's address | The address did not open. The page below is the one from before. |
| The first load failed | the address that did not open | The address did not open. Press Return to try again. |
| The author is typing | the typed text, until the field loses the keyboard | nothing |
| Return on text that is no HTTPS address | the typed text, still being edited | The studio opens only HTTPS addresses, such as https://example.com/settings. |

- **Loading…** ends when a document arrives, not when its last image does. Until then the author still sees the old page.
- Keeping the old address during a load is what the requirement asks: the bar never names a site whose page is not there. A typed address stays because going back to the old one on Return would look like a refusal. **Loading…** marks it as not there yet.
- A load that another replaces gives no message. Every other failure does, a download that the page view does not show included.
- A user name and a password in an address are not shown, because they would come before the host's name.
- After the first load failed, no page is there to take the keyboard, so the bar takes it.
- A message goes when the author edits the text, presses **Esc**, or a document arrives.

### What typing does

On Return, the bar asks one Go function, `TypedAddress` in `internal/studio`, for the address that the text means:

1. It trims the text.
2. Text that begins with a scheme has to begin with `https:`, in any case. What stands before the first colon is a scheme if it has the form of one and no port number follows the colon. So `example.com:8443/settings` has no scheme.
3. Text without a scheme gets `https://` in front.
4. The result needs a host, and has to parse as a URL.

If there is a result, the page view loads it, the bar shows it, and the page takes the keyboard. Otherwise the bar shows its message. Any site is allowed, as for a link: the guide reads nothing off its origin, and says so. **Esc**, and leaving the field, show the page's address again. A half-typed address left in the bar would name a page that is not there. So the bar is not covered by the rule that the studio keeps what the author typed, which now names the left column.

**Explore a site** has the same problem today: `addressSite` refuses `example.com/settings`. `studio.explore` now takes the address from `TypedAddress` as well, and then checks the site as before. Both fields take the same text. Each keeps its own refusal: **Explore a site** says "The address must be an HTTPS address."

`webkit.Studio` gains a function for this, beside `BackToHome`, and `cmd/guide-studio` passes `TypedAddress` in, because `app/webkit` cannot import `internal/studio`. Alternative: write the rule in Objective-C too. Lost: two copies could differ, and only one would have the Go table test.

The field turns off spelling correction, substitutions, and completion, as the studio's other fields do.

**During a play**, a typed address is one more way to reach a page. The play keeps its progress and its expected step and reads the page that arrives. A fill in progress stops, and a pick ends, as with any navigation. A new play would throw away progress because the author looked at another page.

### The bar is separate from the page

- **No handle.** The bar is not a web view and is not in the page's document. The page view gains no message handler, script, or data for it.
- **Nothing at rest.** A typed address goes from the field through `TypedAddress` to the page view, in the same process. Go holds the live address in memory, as today. `studio.work` no longer has `address` or `pagePath`. It has `document`, the number of the page's revision, which the interface uses to tell pages apart. The window's `restorable` is off, because AppKit can save the text of a window's fields to disk.

**The keyboard is not guarded.** A page that focuses a field of its own, for example when it finishes loading, takes the keyboard from the bar or the left column. What the author types next goes to the page, and the bar goes back to the page's address. The left column behaves this way today. The author clicks the field and types again. The owner accepted this on 2026-12-23: the visited pages are trusted, and nobody types a secret in the bar or the panel.

Alternative: let the window refuse the page view as first responder unless the author's last event was a mouse-down or a Tab. Tried in a small local program, it kept the typed text whole in both places. It needs about 20 lines: an `NSWindow` subclass, the app's first, with that rule, and the studio's code to turn it on and off. It also needs a native test with synthetic keys. It lost because the owner accepts a fix only if it is a few lines without a new mechanism, and this one is a mechanism:

- It guesses from the last event who asked. A first form, which looked only at key-down events, broke Tab from the left column, because WebKit passes that Tab on after the key is up.
- Assistive software that moves the keyboard to the page sends no such event, so the window would probably refuse it.
- A hidden test window does not carry a click to the page, so no test would show that a click still works.

The path goes from the report because the requirement takes the page's address out of the left column, and the path is that address without its query. The bar names the page in full, next to it.

### No page for the other steps

The roadmap leaves to this design whether the recipe should name a page for any step. It should not, now. A wizard's later page often has no address that works by itself. The configuration app reads the same format and has no use for the key. No play has shown a need for it yet. A step whose page the author reaches by clicking keeps stage 9's instruction to go on. A later stage can add the key without undoing anything here.

### One candidate ADR

"Show the page's address in a native bar above the hosted guide", for the archive of this change. It would supersede ADR 7 with `VISUAL=true adr new -s 7 TITLE`. Because a superseding record replaces the whole of the old one, it restates what holds: one window, a fresh guide on each open, the left column for the studio's interface, and tools that act through the open guide. It then changes one rule: the address bar is a studio control on the right side, native, and outside the page's document.

It is expected to clear the bar. Reversing it changes the window's layout and every stage's screens. Real alternatives lost, which are those above and ADR 7's own. It limits later stages: a control on the right side has to be native and must not depend on the page. ADR 7 stays as it is until the archive. The archive also changes the bullet "One window hosts a fresh guide on each open" in `docs/design.md` to link the new record.

### Architecture model

No system, component, or relationship is added. The studio window's description in `docs/architecture/broker.c4` becomes "Hosts Home and the work panel in the trusted left column, and on the right the address bar and a fresh guide for each open."

### The stage is proven by tests and a demo

| Claim | Proof |
| --- | --- |
| A draft and a guide open at the same address for the same recipe, and at the root for the same failures. | Go tests of `recipeFile.work`. |
| **Play** counts nothing from the page before, sends one request, and keeps the session. | A tagged page test that records requests, clicks, and cookies. |
| The button is offered for exactly the steps that the rules name. | Go table tests, with the wizard that keeps its path and the form without presets. |
| A load that the app starts never gives the old document the new address. | A page test in both builds, with a server that holds its answer. |
| The bar follows loads, redirects, failures, and changes within the page. | Tagged native tests, one for each row of the table above. |
| The page has no handle on the bar. | A tagged page test that searches the page's document and global objects while the bar shows an address. |
| The bar and **Explore a site** take the same text. | One Go table test of `TypedAddress`, and one test for each field. |
| The app holds none of it. | The markers of `test/signed-build.bun.js` and `TestStudioFilesAreOnlyInTheStudioBuild`. |
| A first-time author understands the panel. | The visual walks, checked against `docs/ui-review.md`, before the demo. |

**The visual review** renders the whole window for each state: signed out on open; **Play** redirected to a sign-in that the recipe names, and to one that it does not; the identity provider's page; the form; the settings page with the button; the same for a later step of the form; a page after the form was submitted; the opening page without the step; a slow load to another site; a wizard's second step without a button; and the bar's states: a page, loading, refused, failed with and without a page, and a long address at the smallest window size.

**The demo** is the owner's, on GitHub, after the last pull request. An agent prepares a draft whose opening address is GitHub's new fine-grained token form, and says how to open it. No token is created.

1. **Open the draft and press Play.** GitHub asks for a sign-in and then returns to the form. *This needs the owner because only GitHub's live site, with the owner's account, shows its sign-in and its return to the address that the studio opened.*
2. **Go to Settings.** The panel offers **Open this step's page**. Press it. Then press **Play again** from another page. The form loads each time, still signed in. *This needs the owner because whether the button reads as the next thing to do is a judgment of the panel in a real play.*
3. **Watch the address bar on the way.** *This needs the owner because whether it feels like a browser's is a judgment of look and feel.*

### Delivery

Three pull requests, each complete by itself, with its part of `docs/reference.md` and its images:

1. **Start where the recipe starts:** the archive of stage 9, `loadPage:`, the draft's opening address, and **Play**.
2. **The address bar:** the bar, addresses without a scheme in it and in **Explore a site**, and the address out of the left column.
3. **Open the expected step's page:** the button and the words for a sign-in on the way; then the roadmap's documents and the owner's demo.

The bar comes before the button, so that every load that the panel starts already has a visible **Loading…**. The wording of stage 9's panel that this change builds on can change with that stage's demo. The delta is taken again from the merged text before the first pull request.

## Risks / Trade-offs

- **[Play again loses what the author typed on the page]** → It is a new start, and the requirement says so. The tooltip says that a page loads.
- **[A page takes the keyboard while the author types]** → Accepted, as above. If the author does not notice and presses Return, the page's form can receive that Return. On a create-token form this could submit the form. The left column has the same exposure today. After a typed address loads, the page has the keyboard anyway, so only typing during a load is affected.
- **[A site shows its sign-in at the opening address itself]** → The button reads **Load this page again**, below the sentence about signing in first.
- **[A marker that matches on a page that is not the form]** → The button loads the opening address, and the play goes on from what is there. Stage 9 repairs the marker.
- **[The strip still says "Open the token page." off the routes]** → That text is the guide's, in every build. It fits the button's meaning.

## Migration Plan

No data changes. A draft keeps its file and opens at another address. A stored draft whose opening address fails the check opens at its root, as before.

## Open Questions

None.
