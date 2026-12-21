# Design

## Context

See proposal.md, Why. As stages 4 and 5 left the studio:

- **Drafts.** `STUDIO/drafts/SITE/NAME/recipe.json` holds `{"name", "origin", "steps": [{"label"}]}`, read with `json.Unmarshal` into the `draft` type of `internal/studio/catalog.go`, which keeps only step labels. `studio.draft.start` writes one with no steps, after `Leaks` with the session's values, under the store's `flock`, staged and linked in with `RENAME_EXCL`. Nothing else writes a draft. `draftWork` builds the running recipe from the draft's name and origin alone, with no routes, so a draft opens on the root of its site and shows "This guide has no steps yet."
- **Written guides.** `readGuide` parses `guides/NAME.json` with the strict `guide.Parse`. A file that fails is listed on the home screen as failing the recipe check, and **Open** refuses it. Nothing reads the file again while it is open.
- **The check.** `Leaks(where, text, personal)` checks a whole text as a document, with the page's credential-key vocabulary. Run on any recipe of `testdata/guide-pages/`, it reports a "credential JSON field" at the recipe's own `credential`, `tokenForm`, and `token` keys, so it refuses every ordinary recipe. Drafts pass today only because they hold no such key.
- **The work window.** `internal/studio` sees the open work as a `Window` with `Run`, `Reload`, `DocumentRevision`, `Address`, `Closed`, and `Close`. `Reload` runs another recipe on the loaded page without a navigation. The left column learns of a navigation when `StudioGuideWindow` evaluates `window.guidePanel?.navigated()` in the left view, and of the work's close by `guidePanel?.closed()`. Nothing tells it of any other change.
- **Two checkouts.** Every studio uses the same store. The store's `flock` serializes single writes; nothing keeps two studios from capturing on the same site or starting drafts there at once. The store is created only by the first write: a refused capture or start leaves no store on disk, and the tests of `actions_test.go` and `start_test.go` assert it.
- **The clone.** The studio writes nothing into it. The spec says so, and a test compares `git status --porcelain --ignored` before and after.
- **Build tags.** Studio-only parts of `internal/guide` and `app/webkit` are in files that only the `studio` tag compiles. `TestStudioFilesAreOnlyInTheStudioBuild` finds each such file by its first line, and `test/signed-build.bun.js` checks that the app's executable holds none of the studio's markers.

The old studio on `archive/guide-studio-classic` has a file watcher, `internal/guidestudio/watch.go`, that polls one file and compares its whole content. Read it with `git show archive/guide-studio-classic:internal/guidestudio/watch.go`; this change writes its own.

## Goals / Non-Goals

**Goals:**

- A draft that is a recipe file, as complete or incomplete as the author and the agent made it, in the store, found from any checkout.
- A recipe that fails the check opens, says in words what fails, and runs what is complete.
- An agent's half of pair authoring in its simplest form: the author writes the recipe out to the checkout, the agent changes it, and the author takes it in, checked.
- Captures out to the checkout as an optional aid for the agent, each checked with the session's values as it goes out.
- One studio at a time changes a site, whatever checkout it runs in.
- The open guide's file applied when it changes on disk.

**Non-Goals:**

- Verification. No step is verified before stage 12, so nothing here records or clears a verified state. Stage 12 keeps what was verified in the store, where this change keeps the draft.
- **Write guide**. Stage 14 writes `guides/`, and makes it wait for the author's choice where the draft's base is not the checkout's file. This change only says that the base differs.
- Changing a step in the panel. Stages 9 to 11.
- The watched copy, the exchange that keeps both changes, and the status file. Stage 17. Here another program's file is taken in only on the author's action.
- A site profile's digest in the base. Stage 13 adds profiles.

## Decisions

### Two pull requests under one change

1. **A draft opens whatever it holds.** Task groups 1 to 4: the archive of stage 5, the lenient parse, the draft as a recipe file, a recipe that fails the check opening with its failures, and the live apply of the open guide's file, with the interface for each. It changes nothing in the clone.
2. **Drafts go out and come back.** Task groups 5 to 8: the recipe file's check, the site's lock, the work area, **Write out**, **Take in** and the base, captures out, the interface, the documentation, the model, and the owner's demo.

Each pull request leaves the studio working end to end. The change is archived after the second merges, as the first task of the next stage.

Alternative: the engine first and the interface second, as stage 4 split. Lost: here the parts that a fault would leak through are the check and the work area, and they land together in the second pull request, beside the actions that use them; the first pull request writes nothing new.

### Stage 5 is archived first

`compile-studio-parts-out-of-app` has every task done. Task 1.1 archives it before anything else, as stage 5 archived stage 4: it settles that change's candidate ADRs by the bar in `AGENTS.md`, runs `openspec archive compile-studio-parts-out-of-app --yes`, and commits; a following commit deletes the archived directory, as the project does with every archived change. This change's spec deltas do not touch the requirement that stage 5 changed.

### A draft is a recipe file, parsed leniently only in the studio's build

A draft's `recipe.json` holds a recipe as `guides/NAME.json` would hold it. It may lack any value. A draft that stages 2 to 4 made, `{"name", "origin", "steps": []}`, is such a file.

`internal/guide/parse_studio.go`, tagged `studio`, adds:

```go
// ParseDraft decodes and checks a recipe that may be incomplete.
// ok is false for text that is not a recipe; then recipe is nil and
// failures say why.
func ParseDraft(data []byte) (recipe *Recipe, failures []Failure, ok bool)
```

- It decodes as `decode` does, and refuses with `ok == false` where `decode` finds text that is not one JSON object, a repeated key, an unknown key, or a value of the wrong type, including a step or a state that is not an object. These are the failures that make the text something other than a recipe.
- A required value that is missing or empty is kept as a failure at its path, and the step, state, or field that lacks it is kept. So is an empty option label, which `decode` reports as a wrong type: `ParseDraft` keeps it as a failure, not as text that is not a recipe.
- `decode` already records such a failure and goes on, but returns nil when it found any. It changes, in the untagged `decode.go` that both builds compile, to return the recipe it built beside its problems; `Parse` still returns nil on any problem, so the configuration app's behavior and every failure it reports stay as they are.
- It then runs `check` on that recipe and adds its failures. `check` already tolerates a nil matcher; the tests remove each required value in turn and prove that nothing panics.
- `Parse` is unchanged. The configuration app has only the strict parse.

`internal/studio` reads every draft with `ParseDraft`, and checks that its `name` is the draft's directory name and its usable origin is `https://SITE`. A draft that is not a recipe, whose name differs, or that names another HTTPS site is listed as unreadable and does not open. A draft with no usable origin opens for inspection, as described below.

Alternatives:

- **Keep the studio's own draft type** and convert it to a recipe when a guide is written. Lost: an agent would have to learn a second format, and every construct that the panel does not edit would need a place in it.
- **Loosen the strict parse.** Lost: the configuration app embeds only recipes that pass the strict parse, and its build must not hold a way around it ([ADR 4](../../../docs/architecture/0004-compile-development-isolation-in-with-a-build-tag-not-a-runtime-switch.md)).

### What a recipe that fails the check runs

From a parsed recipe and its failures, `internal/studio` builds the recipe that the guide runs:

- A failure whose path starts with `steps.N` belongs to step N, one with `states.N` to interruption N, one with `scrub.collect.N` to that scrub rule. Every other failure belongs to the recipe.
- The guide runs every step, interruption, and scrub rule that has no failure, in the file's order. A scrub rule that fails is left out of every page call, so a broken pattern never reaches the page script.
- A failure at `origin`, `routes`, or `languages` keeps every step from running: the host cannot place a page without the origin and the routes, and it reads a page whose language the recipe does not list as unsupported. The work screen then says that no step runs until those pass. A fresh draft has its origin, lacks routes and languages, and has no steps, so it shows "This guide has no steps yet" as today.
- Failures at the recipe's other values, such as `title`, `version`, `service`, `credential`, `open`, and `tokenForm`, keep nothing from running: the studio runs the guide with its own opening address, shows the name where the title is missing, and reads no token.
- A draft opens on the root of its site, as today. A written guide opens on its opening address, with the studio's test values, when `open` has no failure, and on the root of its site when it has one.
- A draft or written guide with no usable HTTPS origin opens its outline and failures, with the origin failure first. The right side has no page, and the open work has no site key. It takes no site lock and changes nothing in the store.

The work screen lists each failure in words:

- Its owner: "Step 2 “Name the token”", "Interruption 1 “Sign in”", "Scrub rule 3", or "The recipe". Numbers count from 1. A step or interruption without a label shows "(no label)".
- Its place inside that owner, with each key in words: `recognize` is "marker", `byHand` is "by-hand sentence", `done` is "Done condition", `fill` is "fill", `read` is "reading", `next` is "next action", `token` is "token field", `preset` is "preset", `added` is "added item", `open` is "opening address", `tokenForm` is "token form", `routes` is "routes", and `languages` is "languages". A key without words shows as written. An index counts from 1.
- The failure's fixed text from `internal/guide`, such as "a required value is missing".

For a step without its by-hand sentence, the step's row under **Outline** says "Add instructions for doing this step by hand." **What is left** points to step details and lists failures that belong to other parts of the recipe.

Alternative: run nothing until the recipe passes. Lost: R4 asks that a failing recipe still opens, and an author repairs one step on its page while the others run.

### A written guide that fails the check

The home screen lists a guide or a draft that fails the check with its site, version, and step count as far as the file has them, and its number of failures. A file in `guides/` that is not a recipe is listed by its name as not a recipe, with no **Open**. **Open** on a guide that fails the check loads it as the previous section says.

### The open guide's file is applied when it changes

While a written guide is open, `internal/studio` reads `guides/NAME.json` from the checkout every 500 milliseconds, through the clone's `os.Root`, a regular file only, and compares the whole content with the content it last applied. Reading the content catches an editor's save by rename, a save in place, and a branch switch alike; a recipe is a few kilobytes. The poll waits on the `after` function that `NewControls` already takes, so tests drive it with their own clock.

- A content that is a recipe, with the guide's name and origin, is applied: its runnable recipe goes to `Window.Reload` with the studio's test values, and the outline and the failures follow it. The page does not load again.
- A content that is not a recipe, or that names another guide or origin, leaves the guide running as it was. The work screen says that `guides/NAME.json` changed and is not applied, with the parse's failure.
- A file that is gone leaves the guide running as it was, and the work screen says so.
- The poll stops when the work closes.

After each change the studio tells the left column. `StudioGuideWindow` gains `panelChanged`, which evaluates `window.guidePanel?.changed()` in the left view, as `navigated()` is evaluated today; `GuideWindow.PanelChanged()` calls it from Go. Both are in the tagged files of `app/webkit`. `studio.Window` gains `PanelChanged()`. The column answers `changed()` by asking `studio.work` again and redrawing.

With a draft open, the same poll reads the checkout's `guides/NAME.json` only to compare it with the draft's base (see below). It never changes the draft.

Alternatives:

- **File system events** (`FSEvents` or `kqueue`). Lost: an editor's rename replaces the watched file, and a branch switch rewrites many; a poll of one small file is simpler and sees each case the same way. The old studio polled for the same reason.
- **The column polls `studio.work`.** Lost: it would ask every half second for nothing, and a change would show late.

### The recipe file's check

`internal/studio` gains `RecipeLeaks(text string, personal []Personal) []Finding`. It reads the file as a stream of JSON tokens and checks each one apart, with the line on which it starts:

- each string, key or value, decoded from its JSON escapes, with `inspectText` in its field mode: token forms, email addresses, credential-bearing text such as a query parameter named like a credential or a bearer value, the session's personal values, and every decoded layer that the check already reads;
- each number, as its literal text, for the session's personal values, such as a user ID.

The document check's rule for credential-named JSON members exempts only keys fixed by the recipe schema in that object. For example, `credential`, `tokenForm`, and `token` name parts of the guide in the objects that declare them. Author-supplied keys in maps such as `options` still follow the credential-member rule. The recipe name also gets the hyphen-delimited personal-value check used at **Start guide**, because that name becomes a directory. A string that itself holds JSON or HTML is still checked as such, member names included. A finding names the kind and the file's line, never the value; its `where` is the file's name in the work area.

Decided: check a recipe file one JSON token at a time, with its place in the recipe schema. It keeps every kind of finding: token forms, email addresses, credential-bearing text, and the session's personal values. [ADR 8](../../../docs/architecture/0008-scrub-captured-pages-before-they-leave-webkit.md)'s decision holds unchanged: Go checks each draft independently against the session's values and refuses the whole write. So no ADR is needed for this. Stage 14's write reuses the same check.

Every file of this change that holds a recipe goes through it: a draft that goes out, a guide that goes out, and a file that comes in. `studio.draft.start` keeps its check. Captures keep the document check.

Alternatives:

- **The document check, with an exception for three key names.** Lost: it would still read the recipe as one text and judge its values by their keys, which is the capture's question, not the recipe's.
- **No check of a file in `guides/` that goes out.** Lost: the rule is that every file that leaves the store or comes in is checked with the session's values, and a guide file can hold a value that this session knows.

### The work area

The studio writes into the checkout only under `.studio/`:

| Path in the checkout | What it is |
| --- | --- |
| `.studio/.gitignore` | `*`, so that Git ignores the work area in a clone whose `.gitignore` lacks the rule. |
| `.studio/handoff/SITE/NAME/recipe.json` | The recipe of the open draft or guide, written out on **Write out**, and read back on **Take in**. |
| `.studio/handoff/SITE/NAME/base.json` | For a written guide that goes out: its version and the digest of the file that went out, which **Take in** records as the draft's base. |
| `.studio/handoff/SITE/_captures/` | The site's captures and their `captures.json`, written on **Write captures out**. The leading underscore cannot occur in a guide name, so replacing this directory cannot remove a guide's recipe file. |

- Before it writes anything else there, the studio writes `.studio/.gitignore` with the content `*` and a line end, when it is missing or holds anything else.
- The project's `.gitignore` gains `/.studio/`.
- Every write goes through the clone's `os.Root`. No part of the path may be a link: `.studio`, `handoff`, `SITE`, `NAME`, and `_captures` are each opened as directories without following links. A link or a file in their place refuses the write with "The work area holds something that the studio did not write. Remove .studio/ and try again." A file is staged beside its place and renamed into it.
- Directories are made `0700` and files `0600`.
- The studio runs no Git command. The tests run Git to prove what it ignores.

`SITE` is the site's key, as in the store, so `example.com:8443` is a directory of that name.

### Write out

**Write out** works with a draft or a written guide open, in any studio, also one that does not hold the site's lock: it changes nothing in the store.

1. It reads the recipe as bytes: the draft's `recipe.json` from the store, or the guide's `guides/NAME.json` from the checkout. It applies `ParseDraft` to those exact bytes. If the file is not a recipe, it names the failures and writes nothing. If the recipe's name or origin differs from the open work's, it refuses the write. The check, base, and write use the same bytes, even if the file on disk changes again.
2. It runs `RecipeLeaks` with the session's personal values for the site. A finding refuses the write; the panel lists each kind and line. Where a value that the session learned since makes a draft fail, the author can forget a marked value or ignore a collected one, as stage 4 allows, and write out again.
3. When the file in the work area exists and differs from the bytes to write, and the request does not ask to replace it, nothing is written. The answer says that the file differs, and the panel offers **Take in** and **Replace the file**. The file in the work area may hold an agent's work that nothing else holds.
4. Otherwise it writes the bytes, staged and renamed into place, and answers the path. For a written guide, it first writes `base.json` beside them, with the guide's version and the SHA-256 of the bytes that go out.

Alternative: always replace. Lost: one press would drop an agent's unsaved-in work without a word. The watched copy of stage 17 replaces this with an exchange that keeps both.

### Take in, and what a draft started from

**Take in** works with a draft or a written guide open, in the studio that holds the site's lock (see "One studio per site"):

1. It reads `.studio/handoff/SITE/NAME/recipe.json` from this checkout: a regular file, through no link, of at most 1 MiB. A missing file answers "No file to take in. Write the recipe out first."; a larger one answers "The file is larger than a recipe can be."
2. `ParseDraft`. Text that is not a recipe is refused, and the answer lists the parse's failures; the draft stays as it was. A file whose `name` is not the open work's name, or whose `origin` is not the site's, is refused with "The file names another guide or site."
3. `RecipeLeaks` with the session's personal values for the site. A finding refuses the file; the answer lists each kind and line. The file stays in the work area as the other program left it, for that program to fix.
4. Under the store's lock:
   - **A draft is open.** When the bytes equal the draft's, the store stays as it was and the answer says so. If the running draft still shows an earlier copy, such as after taking over from another studio, the studio applies the stored recipe. Otherwise, when the bytes differ, the studio stages and renames them over the draft's `recipe.json`.
   - **A written guide is open, and it has no draft.** The studio reads `base.json` from the work area: a regular file, through no link, with a whole `version` from 1 or `null` and a `digest` of the form `sha256:` and 64 hex digits; when it is missing or malformed, the file is refused with "Write the guide out first, then take the file in." It refuses the name when a draft of any site has it, in any case, as `studio.draft.start` does; a written guide's own name is allowed (see the spec's name requirement), so this path does not call `checkWrittenName`. It then stages a draft directory with the bytes as `recipe.json` and that base as `base.json`, and links it in with `RENAME_EXCL`. The work becomes that draft.
   - **A written guide is open, and it has a draft.** Refused with "This guide has a draft. Open the draft to take a file in."
5. The runnable recipe goes to `Window.Reload` with the studio's test values, and the answer carries the new outline and failures.

The draft keeps the file's bytes as they are, so a line that the panel names is the line in the file, and the agent's formatting survives a round trip.

**The base.** `STUDIO/drafts/SITE/NAME/base.json` records what a draft of a written guide started from:

```json
{ "version": 7, "digest": "sha256:…" }
```

`version` is the guide's version, or `null` when the exported recipe has no valid version. `digest` is the SHA-256 of the exact `guides/NAME.json` bytes that went out on **Write out**. When the checkout's file changes before **Take in**, the base still identifies the file the agent worked on. An unversioned base still shows a notice when the digest differs or the checkout's file is gone. A draft without `base.json` started from nothing.

The base comes back from the work area, so another program could change it. Only the parsed version and digest enter the store. The base decides which notice the author sees, and stage 14 compares it with the checkout's file again before it writes. While such a draft is open, the work screen compares the base with this checkout's `guides/NAME.json`, at open and after each change that the poll sees:

- the same digest: nothing to say;
- another file: "The draft started from version 7 of guides/NAME.json. This checkout has version 6." with the version as the file has it, or "another file" where it has none;
- no file: "The draft started from version 7 of guides/NAME.json. This checkout has no such file."

Stage 13 adds the profile's digest, and stage 14 makes **Write guide** wait for the author's choice when the base differs.

Alternatives:

- **Take in on its own, whenever the file changes.** Stage 17 does that, with the exchange that keeps a change of the author's and one of another program. Until the panel can change a draft, the author's action is enough.
- **Take in a written guide's file into `guides/`.** Lost: `guides/` is written only by **Write guide**, after every step is verified (D3).

### Captures out

**Write captures out** works whenever a site, a draft, or a guide is open, in any studio: it changes nothing in the store.

1. It reads the site's flow and, for each capture in its order, the capture's file from the store.
2. It checks each capture and its entry as the capture writer does, with the session's personal values for the site at that moment.
3. It stages a directory beside `.studio/handoff/SITE/_captures/` with each capture that passed and a `captures.json` that lists only those entries.
4. It puts the staged directory in place of `_captures/`, exchanging the two with `renameatx_np` and `RENAME_SWAP` relative to the opened parent directory when `_captures/` exists. It then removes the old one. The parent directory's lock serializes exports to the same checkout and site. Each export cleans the same staging path before use, so a later successful export also removes any copy left by an interrupted swap.
5. It answers how many went out, and each capture that did not, with its file name and each kind and line, or that its file could not be read.

No action of the studio reads the copies. They are for another program, which reads them in the author's checkout; what that program writes back reaches the store only through **Take in**.

Alternative: write each capture over its earlier copy and leave the others. Lost: a capture that now holds a value that the session learned since would keep its earlier copy in the work area.

### One studio per site

When the open work has a site key, the site's lock is the file `STUDIO/sites/SITE/open`. A studio opens that file through the store's `os.Root`, with no link, mode `0600`, and takes `flock` with `LOCK_EX | LOCK_NB`:

- **When.** At each open of a site, a draft, or a guide, when the store already exists; otherwise before the first action that writes to the store for the site, which creates the store anyway. So opening a site never creates the store, and a refused capture or start still leaves none. A studio that opened before any store existed learns of another studio at its first write, which is refused if the other took the lock first.
- **It gets the lock.** It writes the clone's path and its process ID into the file and keeps the descriptor while the work is open. Closing stops admission of new store writes for that work. The studio keeps the lock until every admitted store write finishes or is cancelled. The window can close without waiting for those writes. The system releases the lock when the process ends in any way, so a lock never outlives its studio.
- **Another studio holds it.** The open goes ahead, and the work screen says that the site is open in another studio, in the checkout that the file names, and that nothing of the site changes here. **Capture this page**, **Start guide**, and **Take in** are refused with "This site is open in another studio. Go back to Home there, or quit it, first." Each of them first tries the lock again, so once the other studio lets go, the next action takes the lock and goes ahead. Marking a personal value, **Write out**, and **Write captures out** change nothing of the site and stay available.
- **The store has changed.** Before writing, the studio verifies that the store still holds the same `open` file as the retained lock. If the store was replaced, the author returns to Home and opens the work to acquire its new lock.

The lock is per site because a site's guides share its captures, and from stage 13 its profile. `flowCounts` lists a site only for its captures, so the lock file alone lists no site. The checkout's path reaches the panel in `studio.work`, never inside an error.

Alternatives:

- **A file with the process ID, taken over when that process is gone.** Lost: a process ID is reused, and the check of a live process races its end. `flock` ends with the descriptor.
- **One lock for the whole store.** Lost: two worktrees on two sites do not conflict, and the author often has both open.

### The work screen

The work screen of stage 4 gains, for a draft or a written guide:

1. Below the title, the last action's result occupies its own space above the scrolling content. **Take in** names `recipe.json`, the step count, and the number of things left, then brings the outline into view. The result never covers a section heading.
2. At the top of the scrollable content, the notices: that another studio has the site open, and in which checkout; that the draft's base differs; that `guides/NAME.json` changed and was or was not applied.
3. **What is left**: failures outside steps and a pointer to marked steps. It is absent when the recipe passes. When no step runs, its first line says so. A longer list folds under a count so the outline stays in view. Missing recipe fields share one line in the expanded list.
4. **Outline**: the steps, with each step's own failures shown on its row. It sits below **What is left** and before **Recipe file**.
5. **Recipe file**: the path `.studio/handoff/SITE/NAME/recipe.json`, **Write out**, and **Take in**. When **Write out** finds that the file differs, the section says "The file in the work area differs from this recipe." with **Take in**, **Replace the file**, and **Cancel**.

**Flow** gains **Write captures out** for any open work and sums each capture's replacements by kind in plain language. On a page outside the guide's routes but on its site, the shared strip says "Open the token page." The Studio window shows the host once when it is also the guide's title. The home screen's text about the checkout says that the studio writes only into the work area `.studio/`, which Git ignores; the guide and draft rows show their failures as "fails the recipe check: N failures", and a file that is not a recipe as "not a recipe".

| Action | Body | Answer |
| --- | --- | --- |
| `studio.state` | none | as in stage 4; each guide and draft entry gains `failureCount`, and an entry that is not a recipe has the problem "This file is not a recipe." |
| `studio.work` | none | as in stage 4, plus `failures` (each with `owner`, `place`, and `text`, and `step` from 1 for a step's failure), `runs` (false when no step runs), `openElsewhere` (`checkout`, `pid`) when another studio holds the site, `base` (`started`, `checkout`, `same`) for a draft of a written guide, `fileChange` (`applied` or the parse's failures, or `gone`) after the poll sees a change, and `handoff`, the recipe file's path in the work area |
| `studio.handoff.write` | `replace` (optional, true) | `path`; or `differs: true`; or `failures` when the file is not a recipe; or `findings` |
| `studio.handoff.take` | none | the new `studio.work`; or `unchanged: true`; or `failures` when the file is not a recipe; or `findings` |
| `studio.captures.write` | none | `written` (a count), `path`, and `refused` (each with `file` and its `findings`, or `unreadable: true`) |

A refusal is fixed text. The new texts:

| Refusal | Text |
| --- | --- |
| No file to take in | No file to take in. Write the recipe out first. |
| A file over 1 MiB | The file is larger than a recipe can be. |
| Another name or origin | The file names another guide or site. |
| A guide with a draft | This guide has a draft. Open the draft to take a file in. |
| Another studio has the site | This site is open in another studio. Go back to Home there, or quit it, first. |
| The site's lock belongs to a replaced store | The studio's store changed. Go back to Home, then open the site again. |
| A guide's file without its base | Write the guide out first, then take the file in. |
| A link or a file in the work area's path | The work area holds something that the studio did not write. Remove .studio/ and try again. |
| A write in the work area failed | The studio could not write into the work area. |
| Nothing open that has a recipe | Open a draft or a guide first. |

### The stage is proven by tests and a demo

| Claim | Proof |
| --- | --- |
| The lenient parse keeps what is missing and refuses what is not a recipe. | Tagged Go tests of `ParseDraft`: each recipe of `testdata/guide-pages/` gives the same recipe as `Parse` and no failure; removing each required value in turn gives one failure at its path and no panic; an unknown key, a repeated key, a wrong type, a step that is a string, and half a file are not a recipe. |
| A failing recipe opens and runs its complete steps. | Go tests with the fake window: the recipe that the opener and `Reload` get holds the steps without failures, in order; a failure at `routes` or `languages` runs no step; the failures read in words. A tagged page test: on `testdata/guide-pages/`, a copy of `form.json` whose second step lacks its by-hand sentence shows the first step on its page. |
| A written guide's file is applied live. | Go tests with the fake window and a test clock: a save by rename and a save in place are each applied once; half a file and another name are not applied and are named; a removed file is named. A tagged page test: a changed label reaches the strip, the address is unchanged, a cookie is kept, and `guidePanel.changed` runs. |
| The recipe check finds what it must and passes recipes. | Go tests of `RecipeLeaks`: the recipes of `testdata/guide-pages/` pass; a login in a by-hand sentence, an email address in a label, a token form in a matcher's text, `access_token=…` in the opening address, a user ID as a number, and a credential member inside a string that holds JSON are each found at their line, without the value. |
| The work area stays out of Git. | Go tests in a temporary clone that Git initialised: after **Write out** and **Write captures out**, `git status --porcelain --ignored` lists only `.studio/` as ignored, with and without the project's rule; a link at each part of the path refuses the write and writes nothing. |
| Write out, Take in, and the base. | Go tests: a round trip changes nothing; a file with one more step becomes the draft byte for byte and the outline shows it; a login in a sentence, half a file, and another name leave the draft byte for byte; a written guide's file starts its draft with its base; a second take-in for that guide is refused; a file that differs is not replaced without `replace`; the base notice for the same file, another version, and no file. |
| Captures out. | Go tests: each capture that passes has its copy and its entry; one that holds a value marked after it was taken is not written and is named with its kind and line, and its earlier copy is gone; after the copies are replaced with other text, every action answers as before. |
| One studio per site. | Go tests with two `Controls` on one store, which take separate descriptors of the lock file: the second names the first's checkout, refuses each changing action, and changes no file of the store; marks and both writes out still work; after the first closes its work, the second's next capture goes ahead. A Go test with a helper process that holds the lock and is killed: the lock is taken at once. A test that the lock file lists no site. The existing tests that a refusal creates no store pass unchanged. |
| A draft outlives its checkout. | A Go test: a draft taken in from one clone opens from a second clone after the first is deleted, with its steps and its base. |
| The interface. | Interface tests in Playwright's WebKit with a stub router. |
| The signed app holds none of it. | The signed-build test's markers gain `guide.ParseDraft` and `guidePanel?.changed`. |

**The owner's demo** holds only what tests cannot prove, as `AGENTS.md` asks. Every other check above is run by an agent, including `git status --porcelain` before and after the demo. The demo creates no token and needs no sign-in.

1. Run `go run -tags studio ./cmd/guide-studio`. Explore `https://github.com/`, start a guide named `demo-drafts`, and press **Write out**. An agent adds two steps to `.studio/handoff/github.com/demo-drafts/recipe.json`, the second without its by-hand sentence. Press **Take in**, then **Write captures out**. Judge whether the work screen's notices, **What is left**, **Recipe file**, and the results read clearly and sit where you expect them. *Needs the owner: a judgment of look and feel in the visible window.* Afterwards an agent removes `STUDIO/drafts/github.com/demo-drafts/` once the owner agrees.

### Architecture model

The model gains one relationship: `codingAgent -> broker.studio`, "Reads the recipe files and captures that the author writes out, and changes a recipe for the author to take in", over "Files in the checkout's .studio/ work area". No element is added. Task 8.2 updates `docs/architecture/broker.c4`.

## Risks / Trade-offs

- **A copy in the work area keeps a value that the session learned after it went out.** → The work area is in the author's own checkout, and Git ignores it twice. Writing out again replaces the recipe after its check, and replaces the captures' directory whole. What comes back is checked before it becomes a draft.
- **Another program writes the file while the author presses Take in.** → The studio reads the file once and checks those bytes; a write that lands after the read waits for the next **Take in**. Nothing in this change writes the file while another program might, except **Write out**, which refuses to replace a file that differs unless the author asks.
- **The recipe check reads each string apart.** A value split across two strings is not found. → A recipe's strings are labels, sentences, matchers, and an address, each of which a locator or a sentence holds whole; the capture keeps the document check, where a value can be split by markup.
- **A recipe that fails the check runs fewer steps than the file has.** → The work screen lists what does not run and why, in words.
- **The poll costs a read of one file twice a second.** → Only while a written guide or a draft of one is open, and a recipe is a few kilobytes.
- **A second studio opens a site that it cannot change.** → It says where the site is open from the start, and takes over at its next changing action once the other lets go.

## Migration Plan

None. Drafts that stages 2 to 4 wrote read as recipes with no steps, and need no rewrite. The project's `.gitignore` gains `/.studio/`.

## Open Questions

None.

## Candidate ADRs

- **A draft is a recipe file that only the studio's build parses leniently.** A studio-only draft format lost, and so did a loosened strict parse; every later stage edits this file.
- **The checkout gets checked copies in a Git-ignored work area, written and taken in on the author's action.** A link into the store and drafts in the checkout lost; stage 17 builds the watched copy on it.
