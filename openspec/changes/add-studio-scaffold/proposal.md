# Proposal

## Why

The guide studio of `add-guide-studio` is one long form over the recipe file, and an author cannot tell from it whether a guide works, what broke, or what to do next. It is rebuilt in small stages, each its own change that can be shown when it is done; `design/guide-studio/roadmap.md` lists them. This is the first: an empty, well-ordered studio in the old one's place, for the later stages to fill.

## What Changes

- **BREAKING for authors: the new studio replaces the old one.** The old studio's interface, its Go package, its tests, and its documentation are deleted from the tree. Until the roadmap's stage 14 the studio cannot author a guide. No recipe has been written with the old studio, so no guide loses its tool.
- **The old studio's code is kept on a branch for reference.** `archive/guide-studio-classic` points at the last commit of `main` before this change. Later stages read it there. The roadmap's stage 14 deletes the branch.
- **The studio has its own build tag.** The program is built with `-tags studio`. Built without the tag, it prints how to run the studio and exits with status 2, so that building and testing the whole repository works either way.
- **The new studio's window.** Started with its tag, the program opens one window that names the studio and the clone it runs in. It lists and edits nothing yet. A self-check, `GUIDE_STUDIO_SELF_CHECK=1`, opens the window, prints what it shows, and exits, so that a test can prove the window without anyone looking at it.
- **The configuration app's build chooses its own tags.** Its build sets an empty list of build tags, so that a build environment which sets the studio's tag brings nothing of the studio into the app.

Not in this change:

- Anything that the new studio does for an author: guides, sites, pages, captures. Stage 2 of the roadmap is next.
- Any change of the guide's engine in `internal/guide` or of its window in `app/webkit`. The parts there that only a studio calls stay as they are, without a caller, until the stages that use them; the roadmap's stage 5 moves them out of the app's build.

## Rules this change touches

- **The guide studio authors recipes on the live page** (`docs/design.md`). For the stages from this one to the roadmap's stage 14, the project has no tool that authors a recipe. The requirements of `add-guide-studio` that the new studio does not meet are removed here, each with the stage that returns or replaces it. The owner approved this on 2026-12-01.
- **The signed app links no studio code.** Unchanged, and now also true when the build environment asks for the studio's tag.

## Depends on

- `add-guide-studio`, groups 1 to 5 and 7 to 9: the studio that this change replaces. This change removes and adds requirements of its `guide-studio` capability, so `add-guide-studio` is archived first.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `guide-studio`: the studio is built with its own tag and opens a new, empty window; the requirements of the old studio's interface are removed until the stages that return or replace them.

## Impact

- **Program:** `cmd/guide-studio` gains the tag, a build without it that only explains itself, and the new studio's interface in place of the old one. A new package holds the new studio's Go side. `internal/guidestudio` and the old interface are deleted, with their tests and the page tests in `app/webkit` that exist only for them.
- **Build and tests:** `tools/build.mjs` builds the configuration app with an empty list of build tags. The project's Go commands are run without and with the tag; `AGENTS.md` and the project action for the studio name the commands.
- **Git:** one branch, `archive/guide-studio-classic`, is created when this change is applied and deleted by a later one.
- **Credentials:** none. The new window opens no provider page.
- **Who can trigger it:** a developer who runs the studio from a clone.
- **Failure:** the program refuses to start outside a clone of this project, as before, and exits with status 2 when it is given an option. A self-check whose window does not show the clone exits with status 1.
- **Documentation:** `docs/reference.md`, `cmd/guide-studio`, is rewritten for what the studio now does. `docs/design.md` keeps the decisions that still hold and says that the studio is being rebuilt by the roadmap.
