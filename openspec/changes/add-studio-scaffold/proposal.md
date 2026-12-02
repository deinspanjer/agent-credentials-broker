# Proposal

## Why

The guide studio of `add-guide-studio` is one long form over the recipe file, and an author cannot tell from it whether a guide works, what broke, or what to do next. It is rebuilt in small stages, each its own change that can be shown when it is done; `design/guide-studio/roadmap.md` lists them. This is the first: a place for the new studio to grow in, beside the studio that exists, without a day on which neither works.

## What Changes

- **The studio has its own build tag.** The program is built with `-tags studio`. Built without the tag, it prints how to run the studio and exits with status 2, so that building and testing the whole repository works either way.
- **A new studio's window.** Started with its tag, the program opens the new studio: one window that names the studio and the clone it runs in. It lists and edits nothing yet.
- **The studio as it is, behind `-classic`.** Its interface and behavior do not change. It stays until the new studio can do what it does; the roadmap's stage 15 retires it.
- **The configuration app's build chooses its own tags.** Its build sets an empty list of build tags, so that a build environment which sets the studio's tag brings nothing of the studio into the app.

Not in this change:

- Anything that the new studio does for an author: guides, sites, pages, captures. Stage 2 of the roadmap is next.
- Moving the studio-only parts that `app/webkit` and `internal/guide` already have out of the app's build. That is stage 5.

## Rules this change touches

- **The signed app links no studio code.** Unchanged, and now also true when the build environment asks for the studio's tag.

## Depends on

- `add-guide-studio`, groups 1 to 5 and 7 to 9: the studio that becomes the classic studio. This change adds requirements to its `guide-studio` capability, so `add-guide-studio` is archived first.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `guide-studio`: the studio is built with its own tag, opens a new window by default, and keeps the studio as it was behind an option.

## Impact

- **Program:** `cmd/guide-studio` gains the tag, a build without it that only explains itself, the option `-classic`, and the new studio's interface beside the classic one. A new package holds the new studio's Go side.
- **Build and tests:** `tools/build.mjs` builds the configuration app with an empty list of build tags. The project's Go commands are run without and with the tag; `AGENTS.md` and the project action for the studio name the commands.
- **Credentials:** none. The new window opens no provider page.
- **Who can trigger it:** a developer who runs the studio from a clone.
- **Failure:** the program refuses to start outside a clone of this project, as before, and exits with status 2 for an option that it does not have.
- **Documentation:** `docs/reference.md`, `cmd/guide-studio`, gains the tag, the option, and the exit status. `docs/design.md` records the tag and that the classic studio stays until it is replaced.
