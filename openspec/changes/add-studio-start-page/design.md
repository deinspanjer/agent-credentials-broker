# Design

## Context

See proposal.md, Why. This change starts from stage 9 as merged at `5ab9934`: selecting on the page, the panel in three tabs, and the shared strip's texts and fill-stop feedback.

- **Where a recipe opens.** `recipeFile.work` in `internal/studio/recipe.go` builds the recipe that runs. It sets `Open` to the site root for every draft, and for a guide whose `open` fails the check. `Host.OpenAddress` puts the values into `Open`, and the window loads the result once, when it opens. `checkOpen` in `internal/guide/check.go` already requires an HTTPS address of the recipe's origin, on one of its routes, without a fragment and without a user name.
- **The strip.** `Host.guideStrip` in `internal/guide/host.go` decides its text and its one button, for the configuration app and the studio alike. On a page of the site off the routes it says "Open the token page." and offers nothing, although the host knows that page's address. `Host.updateSteps` keeps the step list on such a page. On a page of the routes that shows no step, it sets every step back to open.
- **The configuration app** has no caller of the guide window yet. `add-token-guide` holds its spec, and adds the caller.
- **The play.** `setPlay` in `internal/studio/play_studio.go` replaces the play's state and calls `Host.TrackPlay`. That call keeps the host's current reading as the play's first evidence. The play decides the step that it expects from its own progress. That differs from the host's step list when the author goes back to an earlier page, or repairs a step.
- **The page's address.** `studio.work` sends the live, unscrubbed address to the left column as `address`, and a scrubbed path as `pagePath`.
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
- A reader who is on another page than the guide needs gets there with one press, in the studio and in the configuration app.
- No text only tells the reader to go to a page whose address the guide knows.
- The author sees and sets the page's address where a browser has it.
- A sign-in, a redirect, and a slow load read as normal.

**Non-Goals:**

- A browser. The bar has no back, forward, reload, history, search, or completion.
- An address for a step other than those on the opening page (see Decisions).
- Writing the opening address in the studio.
- Starting the guide from the configuration app, which `add-token-guide` adds.

## Decisions

### Stage 9 is archived first

Task 1.1 archives `add-studio-repair` after its last pull request merges, because this change's delta modifies requirements that stage 9 adds or changes. The owner decided on 2026-12-23 that the demo after the third stage 9a pull request covers the stage 9 panel and all of stage 9a. Its design has two candidate ADRs: "Locate a recipe's parts by what the page submits, chosen on the live page" and "A studio edit changes the draft's file in place". The task judges each by what was built, writes those that clear the bar under "Decision records" in `AGENTS.md`, and names a declined one with its reason in the pull request.

### A draft opens where its recipe says

`recipeFile.work` keeps `open` when it passes the check, for a draft and a guide alike, and then always sets the test values. Today a draft without steps gets none, so `{tokenName}` would load as nothing. When `open` is missing or fails, `work` leaves it empty, and the tagged `studioOpenAddress` in `internal/guide/host_studio.go` answers with the site root. So an empty `Open` has one meaning everywhere: the guide knows no address, and the strip offers no page.

A recipe without routes always fails `checkOpen`, so its address with placeholders is never loaded as written. A draft that **Explore a site** started has no `open` and loads the root.

### One method starts a load

`GuideWindow` gains `loadPage:`, in the shared file, for each load that the app starts itself: the first one, a link that opens a new window, the strip's button, and the studio's loads. It:

1. asks whether the load stays within the page: the new address has a fragment, is not the document's address, and equals it apart from the fragment. If so, it clears any pending load, calls `loadRequest:`, and leaves the rest to the path for changes within the page. Otherwise it marks the page as provisional;
2. calls `loadRequest:` and keeps the returned navigation as the current one, so the end of a replaced load is ignored;
3. tells the host that a load began, as `didStartProvisionalNavigation` does, so the host drops its reading and any call in flight at once.

`pageDocumentDidActivate` gains the document's address as its argument, or nil when there is none. Both names say nothing about the studio, and no page check moves.

Loads preserve their `NSURLRequest`, so opening a link targeted at a new window keeps the link's request semantics. The native window associates an opening load with its `WKNavigation`; only that navigation can report an opening arrival or failure. A superseded navigation reports neither. The host uses the same committed document identifier in both builds.

Alternative: keep this in the studio's subclass. Lost: the provisional flag and the current navigation are private to the shared class, and the shared path for new windows needs the same rule.

### The strip opens the next step's page

The strip offers the page itself: a button in the strip's fixed place, or a link under its text, both reading **Open the token page**. Both load the opening address. The owner chose the strip over the panel on 2026-12-23: the reader looks there for the next thing to press, and the text "Open the token page." already stands there without a way to do it.

**It belongs in the configuration app too.** That reader gets lost the same way, has never seen the provider's settings, and has no address bar. The app already loads this address when the guide opens. So the rules below are in the shared `host.go`, and `add-token-guide` specifies them for the app: its requirement "The strip opens the token page" is new, and "The current step is read from the page" and "The strip's one button follows the step" change. That change is not archived, so its files are edited in place. Only two things are the studio's own: a draft without a usable opening address, and a play that names the step.

**The next step** is the first step that the step list does not show as done. A page of the routes that shows no step now leaves the list as it was, as any other page does. While a play runs, the studio tells the host which step the play expects, through the tagged `Host.Expect`, so the strip and the panel name one step. Without a play the strip uses its own list.

**The address of the next step is known** when the recipe has an opening address and the step is the first one that runs, or the guide has found its marker on the page at the opening address. The host keeps the IDs of the steps found that way. A new version of the recipe removes a step whose marker changed, and all of them when `open` changed.

**The page at the opening address** is a document of the same origin and path, whose fragment is empty and whose query holds no parameter that the opening address lacks or gives another value. Three cases decide this:

- A form reached through the site's settings has no preset parameters. It is the same page.
- A wizard that keeps its path and adds `?step=2` is not. Loading the opening address would send the reader back to its first page.
- A site that adds a parameter of its own is not. The reader loses the button for a later step there, and nothing goes wrong.

A wizard that changes nothing in the address cannot be told from a one-page form. The button then loads its first page.

Path escapes that spell the same segment compare equal. An escaped slash stays within its segment, so it does not make a different path the opening page.

**What the strip shows.** The first row that applies wins. NEXT stands for "step 2, “Repository access”". STAY stands for "If this page shows your new token or asks you to confirm something, stay on it."

| The page | Text, when the step's address is known | Offer | Text, when it is not |
| --- | --- | --- | --- |
| Loading; a discarded reply; an interruption that the recipe names; another language; a step; a held token | as today | the step's own | as today |
| Every step is done | Every step of this guide is done. | none | the same |
| The form may have been sent | STAY To start again with a new form, open the token page: | link | Next is NEXT. STAY To start again with a new form, open the token page: (with the link; a recipe without an opening address ends after STAY) |
| Another site | The guide does nothing on this site. If you are asked to sign in or confirm that it's you, do that first. If the token page doesn't open after that, open it here: | link | The guide does nothing on this site. It goes on when you are back on github.com. |
| The page at the opening address, without a step, before the guide saw a step there | The guide sees none of its steps on this page. If you are asked to sign in or confirm that it's you, do that first. | none | the same |
| The page at the opening address, without a step, after the guide saw one there | The guide can't find NEXT on this page. In the studio, if the panel offers selection for the step: Repair it in the panel. Otherwise, the step's by-hand sentence, if it has one. | none | the same |
| Nothing loaded | The token page didn't open. Check your connection, then try again. | button | The page didn't open. Check your connection. |
| A page of the provider, before the opening page was reached | If this page asks you to sign in or confirm that it's you, do that first. If the token page doesn't open after that, open it here: | link | as in the next row |
| A page of the provider, after it was reached | Next is NEXT, on the token page. | button | Next is NEXT. Go on to the page that has All repositories. |

- **What to look for.** The last text names up to three labels of the fields that the step fills. A step without fills names its next action: "the page that has the Generate token button". A step with neither: "Go on to the page that shows it."
- **The opening page was reached** when the guide has seen one of its steps on the page at the opening address since it last loaded that address. A sign-in can appear at the opening address itself, so a document there proves nothing. A draft whose first marker is broken never counts as there. Its author gets the link on the settings page, and the button once the marker is repaired.
- **The form may have been sent** when one of these is true of the last page that showed a step. A page whose steps have no field, no next action, and no token, such as an instruction, never counts. Whether the action is marked `submits` does not matter, because that key is optional.
  - The strip relayed the next action there.
  - WebKit reported a form's submission from that page. `decidePolicyForNavigationAction:` tells the host when the main frame's navigation is of the type form submitted or form resubmitted.
  - No field of that page's steps was open at the last reading, or a fill had stopped there. In the second case the provider changed its form, and the reader finishes by hand.
  - A field was open, and the page now in view is on the guide's routes. The reader may have sent the form with other values, or before the next reading, which runs once a second.

  So the reader who leaves an unfinished form for the settings, which are off the routes, gets the button. A step in view, or the arrival of a document that the guide loaded, ends this state.
  The guide checks the document and address before inferring that the reader left the last form. Losing a match while editing a recipe on that same document is not navigation. A reported submission is associated with the last form's address, since WebKit can announce the destination before delivering the submission callback.
- **A link, not a button, wherever leaving can lose something.** The button is where the reader has just pressed **Generate token**. A second press of an impatient reader must not hit **Open the token page** on the page that shows a token once. The link stands under the sentence that says when to stay.
- **After a failed load** WebKit keeps the page that was there. The host sees that a load it asked for ended on the same document. Until the next navigation, the row that applies then says so first. With the button, the text is "The token page didn't open. Check your connection, then try again." With the link or without an offer, "The token page didn't open. Check your connection." stands before the row's text, and the offer stays what it was. A failure never turns a link into a button. A step in view keeps its own text and button. The configuration app's reader has no address bar to tell them.
- **No "Load this page again".** On the opening page itself the reader is where the button would lead. In the studio, **Play again** loads it afresh.

`Host.Press` and the new command `open` of the strip both check the offer again and answer with an effect that opens the page. The window then loads `Host.OpenAddress` with `loadPage:`. The strip sends no address, and the provider's page can send neither command. Only a load that arrives resets "reached" and "sent". The step list, and a play's progress, stay.

Alternatives:

- **The button in the studio's panel.** The first version of this change. Lost to the owner's decision, and it left the configuration app's reader with an instruction only.
- **Only in the studio.** Lost: the shared strip would need a second set of texts, and the reader who knows least would have the least help.
- **A name for the page in the recipe.** "Open the token page" also covers GitHub's list of tokens, which the review guide opens, and today's text says the same. Lost for now: a new key for one label.
- **A filled button everywhere.** Lost: on a sign-in, on another site, and after a submission it would be the brightest thing on a page that the reader must finish first.
- **No way out after a submission.** Lost: a reader who only went to the settings from a filled form, or who left the token page too early, would have no way to start again.
- **Count a form as sent only when its next action is marked `submits`.** Lost: a recipe without the optional key would put the button on a page that shows a token once. `testdata/guide-pages/review.json` is such a recipe.

### What the panel says

The panel does not repeat the strip's button or its sentence. It says only what the strip cannot: what the play knows, and what can be repaired. The first row that applies wins.

| During a play, the page | The panel shows |
| --- | --- |
| never loaded | No page has loaded yet. |
| is on its way | Reading the page… |
| may follow a form that was sent, and the expected step was on the last page that showed a step | The form may have been sent. The last step on it was “Generate token”. On the routes, when a later step was not on that page: If this is the page for “Use the new token”, select that step on this page. **Select on page** |
| is off the guide's routes | the step's name, "This step is on another page.", and the closed **Already on the step's page?** |
| is the page at the opening address, before the guide saw a step there | The guide can't find “Fine-grained token form” on this page. If you've signed in and this is the right page, select the step on it. **Select on page** |
| is on the routes, and the step's marker finds nothing | The guide can't find “Fine-grained token form” on this page. If this is the right page, select the step on it. **Select on page** |

- "Go on to the page that shows this step." and "Its address is …" go. For a step without a known address, the strip says what to look for.
- **After a form was sent** the play still expects the step that sent it. To offer that step for repair on the next page would move its marker to the wrong page. So the panel offers the first later step that was not on that page, and nothing when there is none. The step after the expected one is not enough: a form sent with a field open leaves the play at that field's step, and the steps after it were on the form too. The studio's repair already takes any step's number. The host tells the play that the form may have been sent, through a tagged method.
- **A sign-in at the opening address** cannot be told from a form whose marker is broken. The strip tells the reader to sign in first if asked. The panel offers selection for after the sign-in, if this is the right page.
- "Step 1 is done. Continue on the page until this step appears." stays. It is about the page in view.
- **While a page is on its way**, today's panel checks the origin of the requested address first and says that the page is on another site, while the old page is still in view. `reportAt` and `inspectPage` now check first whether a document is there.

### Play loads first and then starts

`studio.play.start` does this, with no lock held during step 2:

1. It checks, as today, that a recipe with runnable steps is open.
2. It calls the window's new tagged `LoadOpening`. That takes the address from `Host.OpenAddress`, checks that it is HTTPS and of the recipe's origin, and runs `loadPage:` on the main queue. It returns once the load has begun, or false when the window is gone.
3. It takes the locks, checks that the same work is still open, sets a new play, and tells the host that the play expects the first step.

After step 2 the host holds no reading, so `TrackPlay` finds nothing of the old page to keep. Without that order, **Play** on a page that shows a finished first step would count it and expect the second. The wait holds no lock because AppKit takes `workWindows.mu` on the main queue to validate the Window menu.

If the load fails, the strip says so, and the guide reads the old page again. The play then judges it as it judges any page that the author reaches. A false answer refuses with stage 4's "The page changed. Try again." **Play** gets the tooltip "Loads the page where the guide starts.", because the page now moves when the author presses it.

Before a play, a named sign-in gets the same panel introduction as other pages without a step: "Press Play to load the page where the guide starts and test the steps." The strip describes the sign-in that is there now. During a play the panel says that the play keeps its place during that sign-in.

Alternatives:

- **Start the play, then load.** Lost: the old page's reading reaches the new play first.
- **Clear the site's cookies on Play again.** Lost: the requirement keeps the session, and each start would need a new sign-in.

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
| A load runs that the page, **Play**, or the strip's button started | the address of the document still shown | **Loading…** |
| A load runs that the bar started | the typed address, with `https://` if it had no scheme | **Loading…** |
| The first load runs | the address that the studio asked for | **Loading…** |
| A redirect ended on another page | that page's address | nothing |
| The page changed its address without a load | the new address | nothing |
| A load failed, and a page is still there | that page's address | The address didn't open. The page below is the one from before. |
| The first load failed | the address that did not open | The address didn't open. Press Return to try again. |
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

The path goes because the requirement takes the page's address out of the left column, and the path is that address without its query. In stage 9's panel it is in **Already on the step's page?**, which then begins "This page is not on the guide's routes", and beside **Capture this page**. The bar names the page in full, next to both.

### No page for the other steps

The roadmap leaves to this design whether the recipe should name a page for any step. It should not, now. A wizard's later page often has no address that works by itself. The configuration app reads the same format and has no use for the key. No play has shown a need for it yet. For a step whose page the reader reaches by clicking, the strip names what to look for. A later stage can add the key without undoing anything here.

### One candidate ADR

"Show the page's address in a native bar above the hosted guide", for the archive of this change. It would supersede ADR 7 with `VISUAL=true adr new -s 7 TITLE`. Because a superseding record replaces the whole of the old one, it restates what holds: one window, a fresh guide on each open, the left column for the studio's interface, and tools that act through the open guide. It then changes one rule: the address bar is a studio control on the right side, native, and outside the page's document.

It is expected to clear the bar. Reversing it changes the window's layout and every stage's screens. Real alternatives lost, which are those above and ADR 7's own. It limits later stages: a control on the right side has to be native and must not depend on the page. ADR 7 stays as it is until the archive. The archive also changes the bullet "One window hosts a fresh guide on each open" in `docs/design.md` to link the new record.

### Architecture model

No system, component, or relationship is added. The studio window's description in `docs/architecture/broker.c4` becomes "Hosts Home and the work panel in the trusted left column, and on the right the address bar and a fresh guide for each open."

### The stage is proven by tests and a demo

| Claim | Proof |
| --- | --- |
| A draft and a guide open at the same address for the same recipe, and at the root for the same failures. | Go tests of `recipeFile.work` with `Host.OpenAddress`. |
| The strip shows each row of its table, in both builds. | Go table tests of the host, and page tests that press the button and the link. |
| A page that may show a token once has no button in the strip's fixed place. | Page tests that send a form in each way of the list above, to a page that the guide does not know, in both builds. |
| **Play** counts nothing from the page before, sends one request, and keeps the session. | A tagged page test that records requests, clicks, and cookies. |
| A load that the app starts never gives the old document the new address. | A page test in both builds, with a server that holds its answer. |
| The bar follows loads, redirects, failures, and changes within the page. | Tagged native tests, one for each row of the table above. |
| The page has no handle on the bar. | A tagged page test that searches the page's document and global objects while the bar shows an address. |
| The bar and **Explore a site** take the same text. | One Go table test of `TypedAddress`, and one test for each field. |
| The app holds no address bar and no studio code. | The markers of `test/signed-build.bun.js` and `TestStudioFilesAreOnlyInTheStudioBuild`. |
| A first-time reader understands the strip and the panel. | The visual walks, checked against `docs/ui-review.md`, before the demo. |

**The visual review** renders the whole window for each state: each row of the strip's table, with a known and an unknown address, and the panel beside it; each row that a failed load changes; a sign-in at the opening address itself; a page of the routes after a submission; **Play** redirected to a sign-in that the recipe names, and to one that it does not; a slow load to another site; and the bar's states: a page, loading, refused, failed with and without a page, and a long address at the smallest window size. The strip's rows are also rendered in the configuration app's guide window at its smallest size, 640 by 480 points.

**The demo** is the owner's, on GitHub, after the last pull request. An agent prepares a draft whose first marker is intact and whose opening address is GitHub's new fine-grained token form, and says how to open it. No token is created.

1. **Open the draft and press Play.** GitHub asks for a sign-in and then returns to the form. *This needs the owner because only GitHub's live site, with the owner's account, shows its sign-in and its return to the address that the studio opened.*
2. **Go to Settings.** The strip offers **Open the token page**. Press it. Then press **Play again** from another page. The form loads each time, still signed in. *This needs the owner because whether the button is easy to find and reads as the next thing to do is a judgment in a real play.*
3. **Watch the address bar on the way.** *This needs the owner because whether it feels like a browser's is a judgment of look and feel.*

### Delivery

Three pull requests, each complete by itself, with its part of `docs/reference.md` and its images:

1. **The strip opens the token page:** the archive of stage 9, `loadPage:`, the draft's opening address, the strip's texts, button and link in both builds, and the panel's lines beside them.
2. **Play starts where the recipe starts.**
3. **The address bar:** the bar, addresses without a scheme in it and in **Explore a site**, and the address out of the left column; then the roadmap's documents and the owner's demo.

The strip's button comes first because the owner asked for it first, and because it helps in the configuration app too. Until the third pull request the strip's "Reading the page…" is what shows that a load runs.

## Risks / Trade-offs

- **[Play again loses what the author typed on the page]** → It is a new start, and the requirement says so. The tooltip says that a page loads.
- **[A page takes the keyboard while the author types]** → Accepted, as above. If the author does not notice and presses Return, the page's form can receive that Return. On a create-token form this could submit the form. The left column has the same exposure today. After a typed address loads, the page has the keyboard anyway, so only typing during a load is affected.
- **[A confirmation on another page, after the guide saw a step on the token page and nothing was sent]** → The strip offers the button there. Pressing it asks the site for the form again, and the site asks for the same confirmation again. Nothing but typed text is lost.
- **[The reader sends an unfinished form by hand, the page sends it by script, and the page that follows is unknown and off the routes]** → All four must hold. WebKit then reports no submission, and the page looks like the settings page. The strip offers the button, away from the page's own button that the reader pressed. Task 2.6 renders this state for the review.
- **[A marker that matches on a page that is not the form]** → The button loads the opening address, and the guide goes on from what is there. Stage 9 repairs the marker.
- **[Two changes edit the token guide's strip]** → Stage 9's third pull request changes its texts first. Task 1.2 compares them.

## Migration Plan

No data changes. A draft keeps its file and opens at another address. A stored draft whose opening address fails the check opens at its root, as before.

## Open Questions

None.
