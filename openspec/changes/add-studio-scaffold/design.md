# Design

## Context

See proposal.md, Why, and `design/guide-studio/roadmap.md` for the stages. Today `cmd/guide-studio` is one program with one interface, `cmd/guide-studio/ui`, whose Go side is `internal/guidestudio`. The configuration app links neither; a test checks its dependencies, and the signed-build test searches its executable for the studio's markers. No recipe has been written with the studio: `guides/` and `testdata/guides/` do not exist.

The later stages add studio-only code to packages that the configuration app links, first the panel in the guide window in stage 3. The roadmap's decision D10 is that such code is compiled only with a build tag. The tag must exist, and the app's build must be proof against it, before that code is written.

## Goals / Non-Goals

**Goals:**

- A new studio that starts, has a place for each later stage, and can be tested.
- A tree without the old studio, and a way to read its code while the stages rebuild its parts.
- A build tag for the studio that the configuration app's build cannot pick up by accident.

**Non-Goals:**

- Any behavior of the new studio beyond its window. The roadmap's stage 2 adds the first.
- Any change in `internal/guide` or `app/webkit`. This stage edits no file there but the test file that it deletes.

## Decisions

### The old studio is deleted, and kept on a temporary branch

This change deletes the old studio's own code from the tree:

| Deleted | What it was |
| --- | --- |
| `cmd/guide-studio/ui/` as it is | The old interface. The new interface takes the directory. |
| `internal/guidestudio/` | The old studio's Go side, its pick script, its scrub rules for GitHub, and its tests. |
| `app/webkit/studio_test.go` | The page tests of the old studio in guide windows. |
| `test/guide-studio.test.js` | The old interface's tests. |
| `/.studio-snapshots/` in `.gitignore` | The rule for the old studio's snapshots. |
| The old studio's parts of `docs/reference.md` and `docs/design.md` | See tasks, group 3. |

Nothing of it stays, unreachable or behind a build tag. Two tests of `internal/guidestudio` guard things that outlast it and move to the new studio's package: that the program starts only in a clone of this project, and that the configuration app links no studio package.

What the configuration app uses stays untouched: `internal/guide`, `app/webkit`, and the hand-made pages in `testdata/guide-pages/`, also the pages there that only the old studio's tests loaded, because the stages that rebuild those parts test against them. `internal/guide` and `app/webkit` hold a few parts that only a studio calls: page calls for the studio, start scripts, the reload of a running recipe, the next-action question, and the mode that relays no click. After this change no program calls them, until the stages that open a page do. They are engine code, with their own tests there, and the roadmap's stage 5 moves them out of the app's build.

**The branch.** When this change is applied, its first task creates the branch `archive/guide-studio-classic` at the commit of `main` that the change's own branch starts from, and pushes it. A later stage reads the old code from it, for example `git show archive/guide-studio-classic:internal/guidestudio/pick.js`, and writes its own; nothing is merged from it. `design/guide-studio/roadmap.md` says where the branch is and which stage each old part is of use to. The roadmap's stage 14 rebuilds the last part, and its change deletes the branch.

Alternatives:

- **Keep the old studio beside the new one**, behind an option, until the new one can do what it does. Lost: two studios to explain and to keep working, for a tool that has written no recipe yet.
- **Leave the old Go code in the tree, unlinked**, for later stages to move. Lost: code that nothing runs still has to be built, read, and kept passing, and it invites reuse without a look.
- **A tag in place of a branch.** Lost: a branch is deleted when its use ends, and a tag tends to stay.
- **Rely on history alone.** Lost: a commit hash has to be found again by everyone who needs it; a branch has a name.

### The tag is on the program; the app's build names an empty tag list

`cmd/guide-studio` has two `main` files: one with `//go:build studio`, which is the studio, and one with `//go:build !studio`, which prints `guide-studio: run it with go run -tags studio ./cmd/guide-studio` to standard error and exits with status 2. So `go build ./...`, `go vet ./...`, and `go test ./...` work without the tag, and nobody gets a studio that silently lacks its studio-only parts.

`tools/build.mjs` builds the configuration app with `-tags=`. A flag on the command line takes precedence over `GOFLAGS` ([go command, environment variables](https://pkg.go.dev/cmd/go#hdr-Environment_variables)), so a developer who has `GOFLAGS=-tags=studio` in the environment still builds an app without the tag. The signed-build test runs the build once with that environment and searches the executable as it does now.

In this stage the tag changes nothing inside `app/webkit` and `internal/guide`: no file there carries it yet.

Alternative: no tag until stage 3 needs it. Lost: the stage that adds the first studio-only window code would also have to change how the program and the app are built, and would be two stages in one.

### The new studio's shape

The new studio's Go side is a new package, `internal/studio`. It is linked only by `cmd/guide-studio`, so it needs no tag, and its tests run in both builds. It starts with one action, `studio.state`, which answers with the clone's directory.

The interface is built from small parts:

- It draws from the Go side's state and sends each action through the router of `app`; the Go side does every check and every write.
- One module per screen, under `ui/screens/`, and small shared modules for the call to the Go side, the state, and the building of elements. Stage 1 has one screen, the home screen.
- A refusal of an action shows where the action was taken. No text field capitalizes, corrects, or checks spelling.
- Its looks take the tokens of `design/README.md`.

Its tests have three forms: Go tests of the package; interface tests in Playwright's WebKit with a stub router; and the self-check, which is the only one that runs the real window.

### The stage is proven without anyone looking at a window

This stage has no demo, so each thing it claims has a check that passes or fails by itself.

That the window opens and shows the clone cannot be seen from a Go test of the state or from an interface test with a stub: neither runs the real window. So the program has a self-check. Started with `GUIDE_STUDIO_SELF_CHECK=1`, it opens its window as always. When the interface has drawn the home screen, it sends one action that carries the text of the element that shows the clone; the Go side prints that text to standard output and exits with status 0. If the action has not come within 20 seconds, the program prints that the window showed nothing and exits with status 1. A test builds the program with the tag, runs the self-check in a scratch clone, and compares the output with that clone's directory. The check goes the whole way: the Go side's state, the window, the interface's files, what the interface drew, and back. It needs nothing of `app/webkit` that is not there, because the Go side ends the program itself.

The self-check is an environment variable and not an option, so that the rule that the studio takes no option stays simple.

That the old studio is on its branch is checked by commands when the change is applied, not by a test of the suite: the branch is temporary, and a test that needs it would fail on the day it is deleted.

### Architecture model

No change. The studio is a developer tool that the C4 model in `docs/architecture` does not show.

## Risks / Trade-offs

- **No tool authors a recipe from this stage to stage 14.** → No recipe exists yet, the configuration app starts no guide without one, and the stages in between are small. The branch keeps the old studio's code readable; checking the branch out gives the old studio back if it is ever needed.
- **The branch outlives its use.** → The roadmap names the stage that deletes it, and that stage's change has the task.
- **A developer runs the old command and gets status 2.** → The message is the new command, and `docs/reference.md`, `AGENTS.md`, and the project action name it.
- **The self-check shows a window for a moment when the tests run.** → The program's window layer has no hidden mode, and adding one would change `app/webkit`, which this stage does not touch. The window closes with the program within the check's time limit.
- **The second test run with the tag is forgotten.** → `AGENTS.md` names both, and a studio-only test cannot run without the tag, so its absence shows as a test that never ran, not as a pass.

## Migration Plan

The command to run the studio changes from `go run ./cmd/guide-studio` to `go run -tags studio ./cmd/guide-studio`, and the project action **Guide studio** runs the new command. A clone that has a `.studio-snapshots/` directory can delete it.

## Candidate ADRs

- **Code that only a developer tool uses, in a package that the signed app links, is compiled only with a build tag, and the app's build names its own tags.** This stage starts it and the roadmap's stage 5 completes it; the record is written when stage 5's change is archived.
