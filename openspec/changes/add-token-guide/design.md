# Design

## Context

See proposal.md, Why. `add-config-app` provides the app, its Objective-C WebKit layer in `app/webkit`, and the Token step where a guide starts. `add-store-item-access` provides the save into each store. `add-guide-studio` and the stages of the studio's roadmap, [design/guide-studio/roadmap.md](../../../design/guide-studio/roadmap.md), provide the developer app that authors and repairs recipes by playing them on the provider's live pages; it saves no fixtures. No recipe for GitHub's token pages exists yet, so the step order below is a design that authoring the recipes confirms or corrects.

## Goals / Non-Goals

**Goals:**

- The user creates or repairs a token on the provider's own page, with the broker's values filled in and every page-moving click the user's own.
- The token travels from the page to the store once, through the app's memory only.
- One step engine serves GitHub's single form and a wizard such as Bitbucket's.

**Non-Goals:**

- A kept provider sign-in.
- A canary that loads the live page.
- Guides for other providers or credential kinds.

## Decisions

### A recipe file drives everything

A guide is a recipe: one JSON file per guide in the repository, `guides/NAME.json`. It holds its name, a `version` that rises with each change, the service, the credential kind, the origin and the routes of its pages (paths in which `*` stands for one segment), the languages it supports, the opening address, the token form (`github_pat_` for a GitHub fine-grained token), its page states, and an ordered list of steps. Each step has:

- **Recognize:** what on the page identifies the step, such as a form section on GitHub's one page or a heading on a wizard page.
- **Read:** the states that the page script may return for the step, each named and of one kind: whether a field is set, a count, a date, an option's selection, or a match. A match compares a field's text, or a list such as the selected repositories, with an app value that the host passes in, and returns only whether it is equal or, for a list, which of the host's items are missing. Never a field's text, except the one token field of **Use this token**.
- **Fill:** the fields to set, how each is set (typed text, a chosen option, or a checked box), and its value: one of the app values that the host provides, or a fixed option label such as **All repositories**.
- **Preset:** the fields that the opening address already sets, each with its query parameter, which make the step a verify step.
- **Done:** the condition on the read states: each reading compared with an app value or a fixed value by one of a few operators: is set, equals, includes all, at least, and before a date a number of days ahead.
- **Next action:** the label of the page's button that moves on, if the step has one, whether it submits, and, for an action such as **Regenerate**, the condition under which it is offered.
- **By hand:** the sentence that says how to finish the step on the page.
- **Instruction:** `"instruction": true` marks a step that the user does on the page by following its by-hand sentence, where no fill fits, such as a provider's own widget. Such a step has no fill, preset, Done condition, next action, or token field, and the strip offers **Next** for it; see "The current step is read from the page".

A page state, such as a sign-in or GitHub's password confirmation, has only Recognize and By hand. A `scrub` section names the personal values on the service's pages that the guide studio collects and replaces in the pages that it captures; the configuration app ignores it.

An instruction is a field of its own, not a rule derived from a step's shape. A derived rule, such as "a step without a fill, Done condition, or next action", lost: it would also mark the review guide's **Pick the token**, whose step stays open on the list until the user opens a token, and **Next** there would count it done on a page that the guide cannot move on from. The field says what the author meant, and the check can hold it to its shape.

Each control is found by a matcher of one kind, in this order of preference: the text of a form control's label; an accessible role and name; a `name` attribute; or a CSS selector. A matcher may be scoped to the one element that another matcher finds, such as a permission's row. Matcher texts are in the language that the recipe lists. This change's recipes list English only; a second language would need texts per language, which no recipe needs yet.

**The app values are a fixed list in Go**, such as the token name, the expiry in days, each permission's level, and the route's repositories. A recipe can name only these. A recipe that needs another value needs a code change, so the host, not the recipe or the page, still decides what can be typed.

**The check is in Go.** `internal/guide` holds the recipe types and the check: it decodes strictly, rejecting unknown keys, and requires that every step has Recognize and By hand, and a Done condition when it has a fill; that an instruction step has no fill, preset, Done condition, next action, or token field; that every reading, fill, and condition names a known app value or a reading of its own step; that every preset field's parameter is in the opening address; that the opening address and every route are on the recipe's origin over HTTPS; and that only the last step has a token field. Each failure is fixed text at a path in the recipe, as `config.json`'s check reports. The `guides` package, `guides/guides.go`, embeds its directory's recipes with `//go:embed *.json`, and its test runs the check on each file, so `go test ./...` fails on a bad recipe. `tools/build.mjs` runs `go test ./guides` before it compiles the configuration app and stops on a failure. Because `go:embed` fails on a pattern that matches no file, the package arrives with the first shipped recipe (tasks, group 5); until then, the engine and its tests use the test recipes in `testdata/guide-pages/`, and the configuration app starts no guide.

**The first version runs only embedded recipes.** In this change, the configuration app gets its recipes from the `guides` package, parsed once at start, and has no code that reads a recipe file. A recipe file on disk, beside the app or in a clone, changes nothing in it. A new or changed recipe ships only by committing it and rebuilding and signing the app, so what the page script may do on a provider's page is a constant of the signed build. This is the first version, not a permanent rule: the owner decided on 2026-12-05 (D22 of the studio's roadmap) that the app may later load a recipe from outside its bundle, so that a user who authored one can keep it for their own users. That is a change of its own, `load-outside-recipes`, with its own ADR; it decides where such a recipe comes from, how the app trusts and checks it, and how the user tells it from a built-in one ([Outside recipes](../../../design/guide-studio/roadmap.md#outside-recipes)). The guide studio is the other side of the line: it reads, runs, and writes recipe files on disk, reloads them live, and is never part of the signed app.

The page script is one fixed script. The host passes it the current recipe's tables as data, built from the parsed recipe, so the same script serves every recipe and the studio's live reload. The host's checks of each reply, the strip, the app's step list, and the tests of the guide are generated from or tested against the recipe, so a step changes in one place.

Alternatives:

- **Go values compiled into the app**, as an earlier draft had. Lost: the studio would have to write Go source, and a recipe would be code where it is only data.
- **Recipes loaded at run time** from a file or a server, in this change. Lost for the first version: what the app does on a provider's page would change without a new signature, and the trust rules that an outside recipe needs, such as which routes it may name and how its text is told from the app's, are not settled. `load-outside-recipes` settles them and adds it.
- **A JSON Schema document beside a Go check.** Lost: two copies of the rules; the Go check already runs in the build, the tests, and the studio.

### The current step is read from the page

After every navigation and every action, the strip reads the page. Only the steps whose Recognize marker the page shows can be read there. Among those, the current step is the first whose Done condition is false. A step before it in the recipe that the page does not show counts as passed: on a wizard's second page, the first page's step is done. When the user goes back, the earlier page's step is recognized and read again. A step the user did by hand counts as done. A sign-in page, GitHub's password confirmation before a sensitive action, and any page outside the guide's routes are states of their own, with no fill.

One exception, which the owner chose on 2026-12-05 (D18 of the studio's roadmap): an instruction step that the user marked done with **Next** counts as done until the page loads again, although the page still shows it. The page cannot say that the user followed an instruction, and without **Next** such a step on a one-page form would stay current and hide every step after it. So the engine's rule is: the current step is the first recognized step whose Done is false and that is not an instruction marked with **Next** since the page last loaded. The host keeps the marks and clears them on the same navigation events that discard an action in flight and the fill that `next.afterFill` waits for. The page script is not told: **Next** sends nothing to the page. For that reason the studio's mode that relays no click still offers **Next** on an instruction step, and the studio's live reload of a recipe clears the marks with the rest of what the host read.

### One button in a fixed place

The strip's button is always in the same place and changes its label:

| State | Label | Effect |
| --- | --- | --- |
| The step has fields left to fill | **Fill this step** | Sets the step's fields, one at a time, with a count. |
| A fill is running | **Stop** | Sends no further action. |
| A fill stopped with fields open, or the guide could not press the next action | **Retry** | Starts again from what the page shows. |
| The step's fields are done and it has a next action | The page button's label, such as **Generate token**, **Use this token**, **Update**, or **Regenerate** | Relays one click to that page button, or, for **Use this token**, reads the token field once. |
| The step is an instruction | **Next** | Marks the step done until the page loads again; sends nothing to the page. |
| The page shows no step, and the next one is on the page that the guide opens | **Open the token page** | Loads the opening address in the guide's session. Where the user may have to finish something on the page first, it is a link under the strip's text instead. [`add-studio-start-page`](../add-studio-start-page/design.md) builds it and gives every state. |

The host acts on what it offered, not on the label that the button shows, so a wizard's own **Next** link, a page action with the same label, is still relayed. Before a relayed click that submits the form, the strip shows how the page's values compare with the app's. The page moves on only on the user's click: either the relayed one or one the user makes on the page.

### A fill acts on exactly one match

A fill or a relayed click acts only when the page shows exactly one control that matches the step's recipe, in the state the recipe expects. With none, several, a disabled control, or a page that changed during the action, the step stops and does not try a looser match. Values come from the host; the strip cannot choose what is typed.

### The strip says why a fill stopped and what is left

When fields are still open, the strip reports how many fields this run set, out of those open when it started, why it stopped, and what to do next. It leaves out a zero count unless the user pressed **Stop**, when it says who stopped it. The field list shows what the page currently shows. Only a page reading can confirm a field; the fill's reply alone cannot. If the page does not show the value, the guide stops. When an earlier fill prepares a control for a later fill that shares its check, the later fill can run before that check has to pass.

The host uses fixed text, the field's label and, for a choice, the intended value. It distinguishes no control, several controls, no matching choice, multiple matching choices, a disabled control, an action it could not complete, and a page that changed. It also identifies a missing mapping for an app value without asking the page to choose. The strip stops naming a field failure as soon as the page shows the field set, and clears the fill stop when no fields are open or the step is no longer current. **Retry** reads the page and sets only what is still open.

In the configuration app the recovery sentence names setting the open fields on the page or pressing **Retry**. In the studio, for a missing or ambiguous control, the wrong kind of control, or a menu missing the choice, it says **Repair it in the panel** and shows a quiet **Retry**. The studio's `Seen.FillStop` supplies the current failure's step and field IDs, reason and intended choice label to the panel; the panel need not interpret strip text. A live reload clears the stop and reads again. A failed next action keeps its by-hand sentence preceded by the name of the button the guide couldn't press. Other by-hand instructions, such as sign-in and unsupported languages, still apply.

### The strip distinguishes completion from a page with no recognized step

When a page within the guide's routes shows no step, the strip says it can't find its next step. When the page shows only completed steps, the strip says all steps are done only if the guide has observed each step pass, or says the last step is done if the guide hasn't observed the others. Otherwise it names the completed step and the next one to reach. A step inferred to be passed in the step list doesn't count as observed completion. The guide updates its evidence when a step is seen open again. The studio starts with fresh evidence when it reloads the recipe or the author starts a new play.

The shared strip in [`add-studio-start-page`](../add-studio-start-page/design.md) offers **Open the token page** when it knows where the next step is. Before a sign-in or after a possible submission, it gives the reader a link below advice about when to stay. The app uses the same guide window and rules as the studio. If the guide has already seen a step at the opening address but cannot identify the next step there now, the strip names the step and gives its by-hand instructions.

While a modal dialog is open, a matcher finds only the elements inside it: a `dialog` shown with `showModal`, or a shown dialog marked `aria-modal`. That is what the user can reach, as a screen reader sees the page. GitHub's **Generate token** opens a confirmation dialog with a **Generate token** of its own, so the page's button and the dialog's stay one match each, and the step of the page and the step of the dialog are recognized in turn. A recipe can still scope a matcher to the dialog with `within`. Scoping by hand alone lost: every matcher of the page would need a scope that excludes each dialog the provider might open. The studio's scrub rules look behind a dialog, so a page captured while one is open loses no personal value.

### The provider's own controls

GitHub's pages, as the owner's snapshots of 2026-12-01 show them, use few native controls: the expiry is a menu whose button shows the chosen item, such as `30 days (Dec 31, 2026)`, and whose **Custom** item shows a native date field; each permission is a row whose level is a menu that the page draws only when its button is pressed; **Add permissions** opens a list that chooses several permissions and stays open; repository access is native radio buttons. Opened with `expires_in=30`, the form shows **Custom** and the date, not the 30-day item, so a fill that only chooses menu items could neither confirm a preset expiry nor set one outside the menu.

- **A popup button is a control.** A fill that chooses an option, on a button with `aria-haspopup` or on an element that holds one such button, presses it, waits for its menu or list, and clicks the one item that the option's label names: alike, or followed by a bracket, as in `90 days (Mar 01, 2027)`. It never clicks a submit button or a link, and never clicks an item that is already chosen, which in GitHub's Add permissions would remove the permission. A list that stays open is closed by its button, as a person would. A reading of a choice reads the button's text the same way, and also a label that follows a colon, as in `Access: Read and write`. A reading of GitHub's hidden form inputs lost: they are not rendered, and the guide reads only what the user sees.
- **A date is filled where the page shows it.** A fill of kind `date` types `expiryDate` into the date field that its control shows, after choosing the option that shows one, such as **Custom**, when it shows none. A date reading reads that date field, or else the first date in the control's text, so one reading of GitHub's expiry element covers the menu's items and the custom date.
- **A fill can prepare another.** A fill may name another fill's reading, and comes before it: choosing Issues under Add permissions runs while Issues' level is not as the app wants, before the level is set, so the form opened without presets is filled too.
- **What the page adds is listed as added.** A step's `added` entries name a reading and the line the strip shows while it holds, such as `Metadata: Read-only, added by GitHub`. They are never a difference. Dropping the Metadata scenario from the spec lost: the page lists Metadata beside the three permissions, and an unexplained fourth permission is what a user asks about.
- **A step without a fill can stay open.** A step that has no fill may have no Done condition: it stays open while the page shows it and offers its next action or its by-hand sentence. GitHub's confirmation dialog, the token list on which the user opens a token, and **Update** are such steps. A Done condition that counts its own button to be false was the earlier way, and it is still valid. A step that the user finishes by an instruction on a page that does not move on, such as a one-page form, is marked as an instruction and offers **Next**.
- **A next action after a fill.** GitHub's token page edits in place: it looks the same before and after **Update**. `next.afterFill` offers the action only after a fill set a field since the page last loaded, so the guide offers **Update** once, after it filled, and otherwise says to press it on the page after a change by hand. **Update** as the next action of the permissions step lost: a step's next action is offered only while the step is current, and the step is done once its fills are.

### A non-persistent data store per guide

Each guide window's web view uses `WKWebsiteDataStore.nonPersistentDataStore`, available since macOS 10.11 ([WKWebsiteDataStore](https://developer.apple.com/documentation/webkit/wkwebsitedatastore)), so its cookies and storage live in memory, apart from the app's other view and the user's browser, and end when the window closes. The earlier draft's kept sign-in needed a persistent per-identifier store, available from macOS 14, and a protected place for its cookies. Without it, the guide opens on every macOS that the app supports, and no provider sign-in is written to disk. The user signs in once per guide.

### The guide acts only on the provider's token pages

The host injects the page script only when the page's origin and route match the guide's recipe, and the script checks again in the page. The view loads only HTTPS. The page can call no app command; the strip can call only the guide's. A navigation cancels an action in flight and discards its result. A federated sign-in on another HTTPS origin loads, and the guide runs nothing there.

The guide window in `app/webkit` and the host in `internal/guide` take the parsed recipe and the scripts to inject from their caller. The configuration app passes an embedded recipe and the page script only; the guide studio adds its own pick script, which the configuration app never contains.

### Use this token reads once into the app's memory

**Use this token** reads the one token field once, and the host accepts the value only if it has the provider's token form, `github_pat_` for a GitHub fine-grained token. The host holds it in a type that cannot be printed or serialized, and the interface learns only that a token is held. No clipboard, file, or log holds it. The user then saves it to the store, as a new item or into a picked field, or presses **Discard token**, which clears it and says that the token stays valid at GitHub until the user deletes it there. When the field cannot be read, the strip says to press Copy on the page and then **I copied it myself**, and the app offers a field to enter the token.

### The new-token guide opens GitHub's prefill URL

GitHub documents query parameters that open the new fine-grained token form with fields already set ([pre-filling fine-grained token details using URL parameters](https://docs.github.com/en/authentication/keeping-your-account-and-data-secure/managing-your-personal-access-tokens#pre-filling-fine-grained-personal-access-token-details-using-url-parameters)): `name` (at most 40 characters), `description`, `target_name` (the resource owner, by default the signed-in user), `expires_in` (1 to 366 days, or `none`), and one parameter per permission, such as `contents=write`. No parameter sets repository access. The guide opens

`https://github.com/settings/personal-access-tokens/new?name=NAME&expires_in=DAYS&contents=write&issues=write&pull_requests=write`

with `NAME` URL-encoded and no `target_name`, so the token's owner is the signed-in user.

A step whose fields the URL presets is a **verify step**: its recipe marks those fields as preset. The guide reads the page and compares each preset field with the app's value. When all match, the step is done without a fill. When one differs, because GitHub dropped a parameter or the user changed the field, the strip shows the difference and **Fill this step** sets only the differing fields. A verify step is a property of one step in the recipe, so the same engine drives a wizard step with no preset, such as Bitbucket's.

Steps on GitHub's one form: **Name and expiry** (verify), **Repository access**, **Permissions** (verify), **Generate token**, **Confirm** in GitHub's confirmation dialog, **Use the token**. The strip compares the values before the relayed **Generate token** of the form, because the dialog then hides the form. Defaults in the app: expiry 90 days, and the name `agent-credentials-broker YYYY-MM-DD` with the local date, because GitHub requires each token's name to be unique for the user. The user can change both before the guide opens; the name is at most 40 characters and the expiry at most 366 days. Repository access is **All repositories**; if the user picks specific repositories on the page, the step counts as done and the guide keeps that choice. The permissions are Contents, Issues, and Pull requests, each read and write. GitHub adds Metadata read by itself, and the strip lists it as added by GitHub, from the permissions step's `added` entry.

### The review guide for an existing GitHub token

Steps: **Pick the token** on GitHub's list of fine-grained tokens, where the user opens the token by its name; then, on the token's page, which edits the token in place, **Expiry**, **Repository access**, **Permissions**, and **Update**.

- The guide reads the token's repository access, permissions, and expiry from its page and compares them with what the broker needs: the repositories that the route grants, or **All repositories** for a route that grants `LOGIN/*`, and the three permissions above. The strip lists each difference.
- **Fill this step** sets missing permissions, through the permission rows and Add permissions as on the new-token form. **Update** is a step of its own, offered after a fill, and the relayed **Update** saves them. The token's value does not change, so the store needs no save.
- A missing repository is listed for the user to add on the page, for now. GitHub's repository picker is a select panel whose Filter field asks the server for results on each `input` event and keeps the chosen repositories as hidden `repository_ids[]` fields and a list on the form, so a fill can add one the way another guide adds Jira scopes: type `OWNER/REPO` into Filter, wait for the server's row, choose that exact row unless it is chosen, and confirm it in the form's list. What the engine lacks is a fill of a list value: the host would run it once per missing item of `repositories`, as the list match reading names them. That fill belongs with the work on the repository list.
- GitHub cannot change an existing token's expiry. When the token has expired or expires within 7 days, a threshold the owner approved, the strip offers **Regenerate**, which relays the click to GitHub's regenerate link. Its page has the new-token form's expiry menu and **Regenerate token**: the guide sets the expiry as the new-token guide does and offers **Regenerate token** as a relayed click. GitHub then shows a new value; the guide continues to **Use this token**, and the user saves it in place of the old one.

The review never reads the old token's value.

### Hand-made pages, the recipe check, and a live test run

The engine, the page script, the host's checks, and the guide window are built and tested first against hand-made pages in `testdata/guide-pages/`: a one-page form and a two-page wizard with their test recipes, and pages for the cases the tests need, such as two matching controls, a disabled control, a token page, a sign-in page, and a page in another language. Page tests serve them at a test HTTPS origin in a headless WebKit view and block every other request. Tests parse these recipes from `testdata`; only `guides/` is embedded.

The GitHub guides are tested the same way, on hand-made pages modelled on GitHub's, as the owner chose on 2026-12-05 (D21 of the studio's roadmap). `testdata/guide-pages/` gains pages at the routes that the GitHub recipes name, built like GitHub's new-token form, its list of tokens, and a token's page, as `cases/menus`, `cases/tokens`, and `cases/token` already are, with scripts that give them their behavior. The page tests serve them as `github.com` through the test proxy, which still refuses every other host, so the recipes in `guides/` run as they ship, with their own origin, routes, and opening address, and no request reaches GitHub. A state that cannot be produced on demand, such as an expired token or a preset that GitHub dropped, is a parameter of the hand-made page or a test-side edit of it, named in the test. A token page builds its synthetic token at run time, so no file holds a token form. A test copy of each recipe with its origin rewritten to the test host lost: the tests would run a recipe that does not ship.

A hand-made page shows what its author built, not what GitHub serves. So the recipes are also proven on GitHub's live pages, where they are authored (task 4.1): each passes the recipe check with its site's profile, and a test run in the studio on GitHub's live pages passes every step. No test reads a saved GitHub page, and the studio writes no fixtures: a saved provider page proves nothing about the live site.

No canary loads the live page: when GitHub changes a page, a user sees why the guide stopped and how to continue. The fix is a recipe repaired by playing it in the studio, and a new build.

### Unsupported languages go by hand

Each guide lists the page languages it supports, English first. On a page in another language, the strip says that it cannot fill this page in that language and shows each step's by-hand sentence in place of **Fill this step**.

## Risks / Trade-offs

- **GitHub changes its page.** → A fill stops and names the cause and the fields still open; the user can set them on the page or retry. The studio directs the author to the panel when pointing can help, and the repaired recipe ships in a new build, without new fixtures.
- **In this first version, a recipe change needs a signed build.** → The cost of keeping what the app does on a provider's page a constant of the signed build until `load-outside-recipes` (D22) settles how the app trusts a recipe from outside its bundle.
- **A by-hand step's Next is the user's word.** → **Next** counts an instruction step as done although the page still shows it, so a user who presses it without following the instruction meets the next step on a page that lacks the instruction's result. The by-hand sentence stays on that page's steps, a reload shows the instruction again, and **Next** never moves the page on or sends anything to it.
- **A sign-in per guide.** → The cost of keeping no provider session on disk.
- **The token exists in the page.** → The page is the provider's own and closes with the guide; the non-persistent store holds nothing afterwards.

## Migration Plan

None.

## Open Questions

None. The owner approved the prefill URL and the 7-day near-expiry threshold on 2026-11-30.

## Architecture model

The configuration app gains a relationship to GitHub: `broker.configApp -> github`, "Shows GitHub's token pages in a guide window", over HTTPS in WebKit. No element is added; the guide studio is a developer tool and is not modelled.

## Candidate ADRs

- **Guide recipes are data, checked by one Go check; the first version embeds them at build.** Go values lost, and the choice binds every later guide and the authoring tool to recipes as data that the one check accepts. That the app loads no recipe at run time is recorded as the first version only, which `load-outside-recipes` extends (D22 of the studio's roadmap) with an ADR of its own, so archiving this change writes no permanent rule for that change to supersede.
