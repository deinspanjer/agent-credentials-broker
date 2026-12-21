# Proposal

## Why

An author who repairs or writes a guide works with an agent: the author plays the guide on the live site, and the agent drafts and changes the recipe file. Today the agent has nothing to work on. A draft in the studio's store holds only a name, a site, and step labels. Nothing goes out to the checkout, and nothing comes back in. A recipe file that fails the recipe check cannot be opened at all, although an unfinished recipe is exactly what an author and an agent pass back and forth. A written guide's file that an editor or a branch switch changes is not applied until the author opens it again. And two studios in two worktrees share one store with nothing to keep them from writing over each other's drafts.

Stage 7 of the [Guide studio roadmap](../../../design/guide-studio/roadmap.md#stage-7-drafts-that-last) adds that: the draft becomes a recipe file, which may be incomplete; the author writes it out to the checkout and takes it back in, checked; the site's captures go out too, each checked as it goes out, as an optional aid for an agent; a recipe that fails the check still opens and runs its complete steps; the open guide's file is applied when it changes on disk; and one studio at a time changes a site.

## What Changes

- **A draft is a recipe file.** A draft's file in the store holds a recipe as `guides/NAME.json` would hold it, and it may be incomplete. The studio reads it with a lenient parse that only the studio's build compiles: text that is not a recipe, an unknown key, a repeated key, or a wrong type is refused as the strict parse refuses it; a missing value and a broken rule are kept as failures at their place. A draft that stages 2 to 4 made reads as a recipe with no steps.
- **A recipe that fails the check still opens.** A draft, or a guide in `guides/`, that fails the recipe check opens. The work screen lists each failure in words with the step or interruption it belongs to, and the guide runs the steps and interruptions that have none. The home screen lists such a guide or draft with its number of failures. A file that is not a recipe is listed by its name and does not open.
- **Write out and Take in.** With a draft or a written guide open, **Write out** writes its recipe to `.studio/handoff/SITE/NAME/recipe.json` in the checkout, after the check with the session's personal values. For a written guide, **Write out** also records the version and digest of the file that went out. **Take in** reads the recipe file back, checks it as a recipe and for token forms, email addresses, credential-bearing text, and the session's personal values, and makes it the draft. Taking in a written guide's file starts its draft, under the guide's name, and records as its base the file that went out. A file that fails is not taken in; the draft stays as it was, and the panel names each failure or each kind and line.
- **Captures out.** **Write captures out** writes the site's captures to `.studio/handoff/SITE/_captures/`, each after the check with the session's personal values at that moment. A capture that fails is not written and is named with its kind and line. Each write replaces the whole directory, so a copy that would now fail does not stay behind. No action of the studio reads the copies back.
- **The work area.** The studio writes into the checkout only under `.studio/`, which Git ignores by the project's `.gitignore` and by a `.gitignore` of `*` that the studio writes into `.studio/` first. It runs no Git command.
- **What a draft started from.** A draft of a written guide records the version and a digest of the guide's file that went out on **Write out**. Where the checkout's `guides/NAME.json` is another file, the work screen says which version each has.
- **One studio per site.** The studio that opens a site, a draft, or a guide holds a lock for that site in the store while it is open. A second studio that opens the same site, in any checkout, says in which checkout it is open and changes nothing of it until the first lets go.
- **The open guide's file is applied live.** While a written guide is open, the studio reads `guides/NAME.json` twice a second. A changed file that is a recipe is applied without a restart and without reloading the page, its complete steps when a step fails. A file that is not a recipe leaves the guide running as it was, and the panel names the failure.
- **The recipe file's check.** A recipe file is checked string by string: each key and value of the JSON, with its line, for token forms, email addresses, credential-bearing text, and the session's personal values. The capture's rule that a JSON member named like a credential holds a secret does not apply to a recipe's own keys, such as `credential`, `tokenForm`, and `token`, which the schema fixes.

Not in this change: verification and what unverifies a step (stage 12), so nothing here marks a step verified; **Write guide** and its wait for the author's choice when the base differs (stage 14); a step built from the page (stage 10); the watched copy and the status file for another program (stage 17).

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `guide-studio`: drafts as recipe files that outlive their checkout, the lenient open of a recipe that fails the check, writing out and taking in, captures written out, the work area, the base of a draft, one studio per site, the live apply of the open guide's file, and the check of a recipe file. The home screen lists a recipe that fails the check with its failures.

## Rules this change touches

- **No secret at rest** (`AGENTS.md`). Kept. Every file that goes out to the work area and every file that comes in passes the check with the session's personal values; a capture went through the page's scrub and the check when it was taken, and again when it goes out. Personal values stay in memory. The work area is in the author's own checkout, and Git ignores it twice.
- **Fixed error text** (`AGENTS.md`). Kept. Each refusal is a constant string. The checkout in which another studio has the site open reaches the panel as state, beside the refusal, and never inside an error.
- **The signed app links no studio code** ([ADR 4](../../../docs/architecture/0004-compile-development-isolation-in-with-a-build-tag-not-a-runtime-switch.md), [ADR 7](../../../docs/architecture/0007-host-the-guide-studio-and-a-fresh-guide-for-each-open-in-one-window.md)). Kept. The lenient parse is a tagged file of `internal/guide`, and the hook that tells the left column of a change is a tagged part of `app/webkit`. The signed-build test gains their names as markers.
- **Drafts live in a per-user store outside checkouts** ([ADR 6](../../../docs/architecture/0006-keep-guide-drafts-in-a-per-user-store-outside-checkouts.md)). Kept. The store still holds every draft and capture. The checkout gains only copies, written on the author's action, which Git ignores; a copy becomes a draft only through **Take in** and its check.
- **Every write is checked in Go and refused whole** ([ADR 8](../../../docs/architecture/0008-scrub-captured-pages-before-they-leave-webkit.md)). Kept and extended to files that go out and come in. For a recipe file the check is narrower than for a capture: it reads each JSON string with its line, and does not take the recipe's own keys for credential-bearing fields. ADR 8's decision holds unchanged, as design.md's "The recipe file's check" records. A capture is checked as before.
- **A refused action creates no store.** Kept. The site's lock is taken at open only when the store exists, and otherwise at the first write.
- **The studio submits nothing on the provider.** Kept. Nothing of this change touches the page but **Reload**, which already runs a changed recipe on the loaded page without a navigation.

## Depends on

- `compile-studio-parts-out-of-app` (stage 5), whose tasks are done. Task 1.1 archives it.
- `add-studio-capture-pages` (stage 4), archived.

## Impact

- **Program:** `internal/guide` gains the lenient parse in a tagged file; its untagged `decode` returns the recipe it built beside its problems, which `Parse` still discards. `internal/studio` reads drafts and guides with it, runs their complete steps, lists failures, writes out, takes in, writes captures out, keeps the site's lock and the draft's base, and polls the open guide's file. Its `Window` gains `PanelChanged`. `app/webkit` gains, in tagged files, the call that tells the left column of a change. `cmd/guide-studio`'s interface gains the failures list, **Write out**, **Take in**, **Write captures out**, and the notices of another studio and of the base.
- **Configuration app:** the shared guide strip says "Open the token page" on a page outside the guide's routes. Its executable holds none of the studio-only names.
- **Files:** in the store, a draft's `recipe.json` as a recipe, `drafts/SITE/NAME/base.json` for a draft of a written guide, and `sites/SITE/open`. In the checkout, `.studio/.gitignore` and `.studio/handoff/`. The project's `.gitignore` gains `/.studio/`.
- **Credentials:** none of the broker's. The studio reads no token, and a token form in a file that goes out or comes in is refused.
- **Who can trigger it:** a developer who runs the studio from a clone. Another program on the developer's Mac can write a file into the work area; it reaches the store only through **Take in**, on the author's action, after the check.
- **Documentation:** `docs/reference.md` (`cmd/guide-studio`), `docs/design.md` (the guide studio section), `design/guide-studio/requirements.md`, `design/guide-studio/roadmap.md`, `design/guide-studio/design-notes.md`, and the LikeC4 model.
- **Review:** two pull requests, as design.md describes.
