# Design

## Context

See proposal.md, Why. `add-token-guide` defines a guide as a recipe file, `guides/NAME.json`, that its Go package `internal/guide` parses and checks, and that the configuration app embeds. It runs a recipe in a guide window of `app/webkit`: a strip, and a page view with a non-persistent data store, into which the host injects the page script only on the recipe's origin and routes. Its design.md, "A recipe file drives everything", describes the recipe's fields. `add-config-app` provides `app/webkit` and the message router in `app`.

An earlier attempt drove a headed Playwright WebKit browser from a Node script with a capture recipe per service. It could save and scrub pages, but it ran neither the guide's engine nor its matchers, so a developer still wrote each matcher by reading the saved HTML and found out only in tests whether it matched.

## Goals / Non-Goals

**Goals:**

- A developer writes and repairs a recipe on the provider's live page, in the same view and with the same engine as the user's guide, and sees at once whether each matcher finds exactly one element.
- Each step's fixture comes from the page on which the step was authored, with nothing personal or secret in it.
- The signed configuration app gains no authoring code.

**Non-Goals:**

- Recipes for providers other than GitHub. Bitbucket's is next and needs no new studio feature.
- A signed, installed, or distributed studio.

## Decisions

### A separate program, never in the signed bundle

The studio is `cmd/guide-studio`, a Go program that links `app/webkit`, `app`, and `internal/guide`, plus its own package `internal/guidestudio` and its interface embedded from `cmd/guide-studio/ui`. A developer runs it with `go run ./cmd/guide-studio` from a clone. `tools/build.mjs` and `tools/install.mjs` never build or install it, and a test checks that `go list -deps ./cmd/config-app` names no studio package.

Alternatives:

- **An authoring mode inside the configuration app.** Lost: the pick script and the whole-page serializer would ship in the signed app, where a flag is the only thing between them and a user's provider page.
- **The earlier Playwright capture script.** Lost: it runs a different host from the guide's, so a matcher that works there may not work in the guide, and it cannot run the engine to show the current step.

### The studio works on recipe files; the app ships embedded recipes

The two programs get recipes from different places, and that is the line between authoring and shipping:

- **The studio** reads, runs, and writes the recipe files in the clone's `guides/` directory at run time. It runs a recipe that it is still building, including a brand-new one, from its working copy in memory, and it reloads live: each change made in the studio applies to the running guide at once, and a change to the open recipe's file on disk, such as a hand edit or a branch switch, is parsed and applied without a restart. A file that fails the check leaves the last valid version running and shows each failure at its path. A reload re-reads the current page; it does not navigate.
- **The configuration app** runs only the recipes embedded in its binary when it was built, from the `guides` package of `add-token-guide`. It has no code that reads a recipe file, and a recipe file on disk, beside the app or in a clone, changes nothing in it.

So a new or changed recipe reaches users only by committing it and rebuilding and signing the app. The disk loader and the file watcher live in `internal/guidestudio`, which the configuration app does not link.

The guide window and the host take a parsed recipe from their caller, and the page script takes the recipe's tables as data, so a live reload re-injects the tables with the same page script. The studio writes a recipe file only when it passes the full check, so a build or `go test` never sees a half-written recipe; until then, a new recipe and an incomplete step live in the studio's working copy.

### The studio runs the guide, and the developer makes every submitting click

Opening a recipe starts the guide window with the recipe, as the configuration app does, so recognition, the current step, reads, Done, and **Fill this step** behave as the user's guide does. A fill sets fields and presses nothing, as `add-token-guide` requires.

One difference is deliberate. Where the guide's strip shows a next action, such as **Generate token**, the studio highlights the one page element that the relay would click and shows its match count, but it relays no click. The developer clicks the page's own button. So the studio submits nothing on the provider: every create, update, or regenerate is a click the developer makes on the page, outside pick mode. Fixture tests in `add-token-guide` cover the relay itself.

The studio never reads the token field's value into Go. On a token step it checks only that the token field matches exactly one element.

The studio has no route or store, so it fills with app values that the developer sets in its interface, on the home screen or the recipe screen, starting from the configuration app's defaults, such as the 90-day expiry and the dated token name, and with the repositories that a route would grant, as `OWNER/REPO`. They live in memory for the session. A change applies to the open page at once, without a navigation, so that a fill or a Done condition on them, such as one on the repositories, can be tried without a new sign-in; the guide's host takes the values with each reload of the recipe. The interface calls them **Values the app fills in** and says in one line what they are: the values that the configuration app types into the form when the guide fills a step, which the studio uses to test **Fill this step** and to build the opening address.

### Home and new recipes

The studio opens on a home screen that lists each `guides/*.json` with its name, service, version, step count, and the oldest capture date in its manifest. The studio finds the repository as its working directory and refuses to start where `go.mod` does not name this module. It creates `guides/` at the first write when it is missing.

**New recipe** asks for a starting HTTPS address and a name. The starting address is only where the developer starts: any page of the provider's site, such as its settings page. The recipe's origin is that address's origin, its first route is the address's path, and its opening address is the address as given until the developer marks a preset field (Pick mode). The name, lowercase letters, digits, and hyphens that no recipe has, is the recipe's file name under `guides/` and the name by which the configuration app finds the guide; the interface says so in one line. As the developer types the address, the studio prefills the name with the site's label and a hyphen, for the developer to finish: the host's label before its domain suffix, such as `.com` or `.co.uk`, so `github` for `github.com` and `bitbucket` for `api.bitbucket.org`, or `recipe` for a host without one, such as an IP address. A name that the developer changed stays. The recipe's service is named the same way. The studio opens the address in the guide window, and the developer signs in on the page. The new recipe runs from the studio's working copy and is written to disk at the first saved step, because a recipe without a complete step fails the check.

### Authoring controls beside the strip

Beside the strip, the studio shows the recipe's steps and states in order. For the current page it shows, for each control of each step, how many elements its matcher finds, so a changed page shows at once which matcher broke. The developer can add a step after any step, remove a step, move a step up or down, and change or remove any of a step's controls or fields. Removing a step removes its fixtures and their manifest entries in the same save.

Every save writes the recipe through `internal/guide`, which formats it and runs the same check as the build. A recipe that fails the check is not written, and the studio shows each failure at its path. Each save that changes the recipe raises its `version` by one.

The interface redraws its screen from the Go side's state after each action and when that state changes, and the Go side holds nothing that the developer has typed but not yet sent. So the interface keeps each field's draft, by a key that names the field (a step's fields by the step's id, which a reorder keeps), in the page's memory only, and shows it again after every redraw: after an action elsewhere on the screen, after a refusal such as a name that fails the rule, and after a change that the poll picks up. An action that succeeds forgets the drafts that it sent; a recipe's drafts are forgotten when the screen shows another recipe or none, and a step's when the step is removed. A list that the developer edits whole, such as the typed personal values, keeps its draft rows and adds each value that the studio added since, such as a value marked on the page. Nothing writes a draft to storage, a cookie, or a file.

The studio's controls are in its own window, beside the provider's window. On a page where no step of the recipe shows, the guide's strip, in the studio's mode only, names the studio's next action there: on a recipe without steps, to add the first step and pick the page's heading as its Recognize marker; otherwise, to add a step or pick one's marker. A step that the page shows with only its Recognize marker, or whose Done condition holds, is named with what to pick next. A recipe without steps reads the page as any other: the host gives the page script empty lists, not null ones. The configuration app's strip and its checks of origin and routes do not change.

What the developer types into the studio is matchers, labels, names, and addresses, so no text field of its interface capitalizes, corrects, or checks spelling: each has `autocapitalize="off"`, `autocorrect="off"`, and `spellcheck="false"`. The interface has no native text field.

### Pick mode

**Pick** injects the studio's pick script into the page. Only the studio injects it. The pick script carries the page script's matcher code, and the studio injects it on any HTTPS page of the recipe's origin, not only on the recipe's routes, so the developer can author a step on a path that no route covers yet, such as a wizard's next page. While pick mode is on, the script takes pointer, mouse, and click events in the capture phase on the window, stops their propagation, and prevents their default, so no click reaches the page's own handlers or follows a link. It outlines the element under the pointer. A click ends pick mode and selects that element. **Esc** or the studio's **Cancel pick** ends pick mode with nothing selected.

For the selected element, the script proposes matchers of the kinds in `add-token-guide`'s recipe format, in this order of preference, and keeps those that find exactly one element:

1. the text of the element's label, for a form control;
2. its accessible role and name;
3. its `name` attribute;
4. a CSS path from the nearest ancestor with an `id`, as a last resort.

Where no matcher finds exactly one, the script tries each again scoped to the one match of a step's Recognize marker or of a picked container, such as a permission's row. A CSS path starts at an id that the page did not generate: not a UUID, a framework's id such as `_r_6_`, or one with four digits in a row, which also keeps a token's ID out of a matcher. **Pick a container** stops at the nearest element with a container's role or tag, or with an id of its own, such as GitHub's `#token-expiration` around its expiry menu and date field, so that the matcher holds whatever the control shows. The studio shows the proposal and its live match count, computed by the page script's own matcher code, which applies the engine's exactly-one-match rule. The developer may pick another proposal or edit the matcher; the count updates as they type. **Save step** stays disabled while any of the step's matchers finds other than exactly one element.

Then the studio asks what the element is:

| Answer | What the studio also asks |
| --- | --- |
| The step's **Recognize** marker | Nothing. A step has one. |
| A field to **Fill** | How it is set: typed text, a chosen option, a checked box, or a typed date with the option that shows the date field; the app value that fills it, from the fixed list of app values in `internal/guide`, or a fixed option label; and, for a fill that prepares another, the other's reading, which puts it first. |
| A state to **Read** | Its kind: set, count, date, selection, or a match against an app value, and a name for the reading. |
| The step's **Next action** | Its label as the strip shows it, whether it submits, and whether it is offered only after a fill on the page. |
| Something that the page **adds** by itself | A name for its count and the line that the strip lists while the page shows it, such as `Metadata: Read-only, added by GitHub`. |
| The **Token field** | Nothing. Allowed only on the recipe's last step. |
| A **personal value** of the developer, on a step or a page state | Its kind: login, name, org, token name (`tokenname`), or other, and what to take: the element's text with its children's, or a control's value, or one of its attributes (`alt`, `title`, `aria-label`, `href`, `src`, `value`, `content`, `datetime`), whole or one of its parts by a click, such as LOGIN in "Signed in as LOGIN" or in `LOGIN/repo`. The page reads these only for this answer, never with an ordinary pick, leaves out a password's or a hidden or session input's value and every attribute that the scrub treats as a session value, and scrubs each as a fixture is scrubbed, so that a personal value the session already knows comes back only as its placeholder. The page confirms that the element holds the part, and it joins the session's personal values, as if the developer typed it (Fixtures). It adds nothing to the recipe. Marking a whole sentence lost: the scrub would replace only that sentence, and the login wherever else it shows would stay. |
| A **scrub rule**, on a step or a page state | Its kind, the attribute that holds the value or none for the element's text, and a pattern or none: a regular expression with one group that takes the value out of part of it, such as a token's ID in a link. The recipe gains a `scrub.collect` rule with the matcher. |

A personal value and a scrub rule belong to the session and the recipe, not to a step: **Pick on the page**, under the personal values and the scrub rules, picks one with no step or page state, and offers only these two answers. A pattern must read the same in Go, which checks it, and in the page, which runs it: no flags, named groups, or escapes that only one of them has.

For the step itself, the studio asks for the **By hand** sentence, the **Done** condition built from the step's readings and app values with the operators of the recipe format, for a step with a next action the conditions under which it is offered (`next.when`), and which of the step's fields the opening address presets. The recipe's scrub rules have an editor of their own, where each rule takes a kind, a matcher, and an attribute or none, so a rule can name elements that no pick reaches, such as a meta tag, or more than one, such as each token in a list.

The studio builds the opening address; the developer does not write its query. To mark a field as preset, the developer names the query parameter that sets it and what the parameter carries: an app value with a text form, the fill's own by default, or fixed text, such as `write`. The studio then sets that parameter in the opening address, `{NAME}` for an app value and the text query-encoded otherwise. The opening address's page is the page on which the developer marked the preset: when the window shows another page of the recipe's origin than the opening address, the address moves to that page and keeps only the presets' parameters. Removing a preset, its field, or its step removes its parameter. The recipe check still requires each preset's parameter in the opening address, so a hand-edited file stays checked.

The studio shows the opening address with the current values the app fills in, as the guide would open it, and **Open with presets** loads it in the window. Where a preset of a field set by choosing an option carries a value that none of the field's options names, such as `expires_in=1` for an expiry menu of 7, 30, 60, and 90 days, the studio says so beside the address and the preset: the page then shows a value that **Fill this step** cannot choose and Done cannot confirm. GitHub's real expiry is such a menu, and opened with any `expires_in` it shows **Custom** and the date, so its recipe fills a date instead: the fill types `expiryDate` behind the **Custom** option, and its reading is the date that the expiry's element shows, which no option list limits. The pick script loads it, on a page of the recipe's origin, so the window and its sign-in stay; the configuration app's window gains no way to navigate.

A step can also be a page state of the recipe, such as a sign-in or a password confirmation, which has a Recognize marker and a By hand sentence and nothing else. The provider often shows these first, before the recipe has a step, and a recipe without a step fails the check. So on a recipe that has no written step, **Save the state** checks the state and the recipe's own fields, not the steps, scrubs and checks the page as for any fixture, and **Write** holds the fixture in the studio's memory with any route the save added; the first saved step writes the recipe with it. A held state that changed since its save waits for its own save, as any step does, and closing the recipe drops what is held. Two alternatives lost: a recipe check that accepts a recipe without steps would let the build embed a guide that does nothing, and writing the state's fixture before its recipe would fail the fixture test with fixtures that no recipe has.

A route is added to the recipe when a step is saved on a path that no route covers. The studio proposes the path with each all-digit segment replaced by `*`, and the developer confirms or edits it.

### The studio's own scrub rules

The owner types no personal value before authoring. A recipe's `scrub.collect` rules collect the values on each page, but a new recipe has none, and the first pages, a sign-in and the settings, already show the login. So the studio keeps rules of its own for the sites it knows, in `internal/guidestudio/rules.json`, GitHub first: the signed-in login, name, and user ID from meta tags, the settings header, and avatars; organizations; and the IDs, names, and descriptions of tokens and of repositories in the repository picker, an ID taken by a pattern out of a link, an id, a form's action, or an avatar's address. A new recipe on such a site starts with them, and **Add the studio's rules** adds those that a recipe lacks. They name elements and patterns, never a value, and pass the recipe check as any rule does. A rule on a form control reads its live value as well as its text or `value` attribute, because the fixture's serializer writes the live value: a description edited on the page is collected as it shows. Typing the values lost, because the owner ruled it out; a rule per recipe written by hand lost, because the first recipe of a site would still start without one.

### No write replaces a file unseen

Two snapshots of the new-token form, one without presets and one with its expiry menu open, had the same default name, and the second replaced the first. Each write of the studio now names what it replaces:

- **Snapshots.** A proposed name never replaces a snapshot: a second snapshot of the same page gets `NAME-2`, and each later one the number above every snapshot of that name, counting the directory's files in any case and the manifest's entries, so that the newest has the highest number; the manifest lists them by number. A typed name that a snapshot has is marked in the panel, and only **Replace the snapshot** writes over it. A snapshot that appears between the snapshot and its write stops the write, which links the file into place so that it cannot replace one.
- **Fixtures and recipes.** Each save lists the fixtures that its write replaces, such as the step's own fixture saved again or a further state of the same name, or held in memory, and those that it removes, such as the fixtures of a removed step or a file that the manifest does not list. A save of the recipe alone that removes fixtures waits for **Write** too. The write button then reads **Write and replace**, and the write goes ahead only when the list still matches the disk; otherwise it writes nothing and shows the new list.

A recipe file needs no such list: each save replaces it by design, and the watcher already stops a write over a change on disk.

### Fixtures are scrubbed in the page

**Save step** saves the recipe and a fixture of the page as it shows now. The developer can also save the current page as a further fixture of the current step with a short state name, such as `unprefilled`.

The pick script builds the fixture inside the page, so an unscrubbed page never leaves the page's process:

1. **Serialize.** It clones the document, copies each control's live value, checked state, and selection into attributes, and removes every `script` element, inline event handler attribute, and `iframe`. A fixture is a static picture of the rendered page; page tests load it with every network request blocked.
2. **Scrub.** It replaces, in the serialized text and in the page address: token forms, such as `github_pat_`, `ghp_`, other `gh?_` tokens, and Atlassian token forms, with `TOKEN_PLACEHOLDER`; email addresses, including encoded `@` forms, with `email-placeholder`; CSRF, nonce, session, and analytics values in attributes, meta tags, hidden inputs, and inline JSON with `SCRUBBED`; IPv4 addresses with `192.0.2.1`; and personal values with their placeholders. Personal values come from the studio session and from the recipe. The session's values are held in memory and never saved: the values that the developer types, each with a kind such as login or name; the values that the developer marks on the page in pick mode; and the values that the recipe's `scrub.collect` rules find. Those rules name elements and attributes whose values are personal on that service, such as the signed-in login in a meta tag or the names and IDs of other tokens in a list. The studio runs them each time it counts the matchers on a page, so a page that loads adds what they find to the session's values, where the interface lists them as collected; the fixture's scrub runs them again on its own page. A personal value is replaced in its HTML, URL, and JSON escaped forms, and only as a whole word or number, by a placeholder named for its kind, such as `login-placeholder`.
3. **Report.** It returns the scrubbed text, the scrubbed address, and a report of each replacement: its kind, its placeholder, and how many times it occurred. A personal value appears in the report as the developer entered or the rule collected it. A token or session value appears only by kind and count.

Personal values travel between the page and Go only into the studio's memory. A value that the developer types goes to the page's scrub and comes back in the report by its index in the session's list, not by value. A value that the developer marks or a rule collects travels from the page into the studio's memory, where it joins that list; the pick script sends none that holds a token form, and the Go side drops one again. No personal value is written to a file or a log.

The studio's Go side then checks the scrubbed text again for every token form, every email address, and every personal value of the session, in all their escaped forms. If any remains, it shows each kind and line, writes nothing, and offers no override. Otherwise it shows the report and the fixture's size, and writes only when the developer presses **Write**. **Write** runs the check again with the session's personal values at that moment, so a value marked or collected after the save also stops the write.

The writer refuses before touching anything, then replaces two things, each whole: first the fixture directory `testdata/guides/NAME/`, staged beside it and swapped in by renames that restore the previous directory if the swap fails; then the recipe file, written beside it and renamed over it. If the recipe's rename fails after the fixtures were replaced, the studio says which was written, and the fixture test fails on a manifest entry whose recipe version is above the recipe's until a save succeeds. Fixtures are `testdata/guides/NAME/STEP.html` and `testdata/guides/NAME/STEP--STATE.html`. The manifest `testdata/guides/NAME/manifest.json` lists, per fixture, its file, the step's id, the service, the recipe version at capture, the capture date as `YYYY-MM-DD`, and the scrubbed page address. A test checks that each manifest entry has its file, each fixture has its entry, no entry's recipe version is above its recipe's, each step of the recipe has a fixture, and no fixture under `testdata/guides/` holds a token form or an email address.

A recipe file goes through the same Go-side check before each save, so a personal value typed into a label or a By hand sentence is refused as well.

### Snapshots of the provider's pages

Designing a recipe needs the provider's real pages, and a fixture exists only for a saved step. **Snapshot this page** saves the page in the window as a snapshot, with or without a step and on any path of the recipe's origin: the pick script serializes and scrubs it as a fixture, the Go side checks it again with the session's personal values, together with its name and service as the manifest records them, the studio shows the report and the size, and **Write the snapshot** writes it, checked again with the personal values at that moment. A snapshot is `.studio-snapshots/RECIPE/NAME.html`, named for the scrubbed address's path by default, with the next free name when a snapshot has that one, so that a login in the path names no file, beside a manifest of each snapshot's service, date, and scrubbed address. No test reads it. The project's `.gitignore` ignores the directory, and the studio writes a `.gitignore` of `*` into it, so a clone without that rule commits none either. The studio runs no Git command.

Two alternatives lost: snapshots under `testdata/` would meet the fixture test's rule that every file there is a listed fixture of a recipe, and a directory outside the clone, such as the temporary directory, would hide them from the agents that design the recipe in the same worktree.

### A hand edit during unsaved work

A change of the open recipe's file applies at once while the working copy holds nothing that the file does not. While it holds an unsaved change of a step, a page state, or the recipe's fields, a fixture that waits for **Write**, or a held page state, a valid change on disk would silently drop that work, so the studio keeps running the working copy, refuses to save, and asks. **Reload from disk** runs the file's version and drops the work. **Keep mine** keeps it: saves still compare each step with the version the studio last saved, so each step's own change still waits for its own **Save step**, and the next write replaces the file whole with a version above the file's. A file put back as the studio last saved it needs no choice. A file that fails the check, often an edit half done, also waits: the studio keeps running the last valid version, as before, and offers only **Keep mine**, so that no save writes over the edit by accident. The watcher polls the file, so a save could come before its next poll: each write therefore reads the file first, under the same lock as the poll, and stops with the choice when the file changed. The studio watches a new recipe's file from the start, so that a file that another program creates before the first write is not written over either. A three-way merge of the working copy and the file lost: it would write a step that no page verified, combined from two versions.

### Reuse from the earlier attempt

The earlier attempt's files, `tools/scrub-pages.mjs`, `tools/capture-pages.mjs`, and `tools/capture-recipes/github-token.mjs` on branch `feat/token-guide-capture`, are a source to port, not to merge:

- the token and email patterns, with the encoded `@` forms and the asset-name exclusion, and `findLeaks`, for the in-page scrub and the Go-side check;
- `scrubPage` and `scrubTag`, the session attribute, meta, hidden input, inline JSON, and `csrf_tokens` rules, for the in-page scrub;
- `patternFor` and its escaped forms and whole-word rule, for personal values;
- the GitHub collector in `github-token.mjs`, rewritten as the `scrub.collect` rules of the GitHub recipes;
- `writeFixtures`, the refuse-then-stage-then-rename writer, for the Go writer;
- the manifest shape, with the recipe version added.

The Node capture runner, its Playwright browser, and its capture recipe format are not reused.

### Architecture model

No change. The C4 model in `docs/architecture` shows what the broker runs and installs. The studio is a developer tool that neither installs nor talks to the broker.

## Risks / Trade-offs

- **A scrub rule misses a personal value.** → The Go-side check refuses any token form, email address, or session personal value, and the developer reviews each replacement before writing. A value that no rule and no session entry names can still pass, which is why the developer types or marks their own identifying values each session.
- **A static fixture differs from the live page.** → A fill against a fixture sets controls that no page script reacts to. Steps that depend on the provider's script, such as a menu that loads its options, need a fixture saved after the developer opened the menu.
- **The developer creates real tokens while authoring.** → The studio says so on the token step and reminds the developer to delete the token at the provider when the recipe is saved.

## Migration Plan

None.

## Open Questions

None.

## Candidate ADRs

- **Author guide recipes and fixtures with an unsigned developer app that runs the real guide.** The alternatives, an authoring mode in the signed app and a separate capture script, both lost, and the choice constrains how every later recipe is written and verified.
