# Design

## Context

See proposal.md, Why, and `design/guide-studio/roadmap.md` for the stages. Today `cmd/guide-studio` is one program with one interface, `cmd/guide-studio/ui`, whose Go side is `internal/guidestudio`. The configuration app links neither; a test checks its dependencies, and the signed-build test searches its executable for the studio's markers.

The later stages add studio-only code to packages that the configuration app links, first the panel in the guide window in stage 3. The roadmap's decision D10 is that such code is compiled only with a build tag. The tag must exist, and the app's build must be proof against it, before that code is written.

## Goals / Non-Goals

**Goals:**

- A new studio that starts, has a place for each later stage, and can be tested, while the studio that exists keeps working.
- A build tag for the studio that the configuration app's build cannot pick up by accident.

**Non-Goals:**

- Any behavior of the new studio beyond its window. The roadmap's stage 2 adds the first.
- Moving `Run`, the start scripts, the reload, the next-action question, and the mode that relays no click behind the tag. They are in the app's build today, unused by the app; the roadmap's stage 5 moves them.

## Decisions

### The tag is on the program; the app's build names an empty tag list

`cmd/guide-studio` has two `main` files: one with `//go:build studio`, which is the studio, and one with `//go:build !studio`, which prints `guide-studio: run it with go run -tags studio ./cmd/guide-studio` to standard error and exits with status 2. So `go build ./...`, `go vet ./...`, and `go test ./...` work without the tag, and nobody gets a studio that silently lacks its studio-only parts.

`tools/build.mjs` builds the configuration app with `-tags=`. A flag on the command line takes precedence over `GOFLAGS` ([go command, environment variables](https://pkg.go.dev/cmd/go#hdr-Environment_variables)), so a developer who has `GOFLAGS=-tags=studio` in the environment still builds an app without the tag. The signed-build test runs the build once with that environment and searches the executable as it does now.

In this stage the tag changes nothing inside `app/webkit` and `internal/guide`: no file there carries it yet.

Alternative: no tag until stage 3 needs it. Lost: the stage that adds the first studio-only window code would also have to change how the program and the app are built, and would be two stages in one.

### Two interfaces side by side, chosen by an option

The classic studio's interface moves, unchanged, from `cmd/guide-studio/ui` to `cmd/guide-studio/classic`; its tests follow the path. `-classic` starts the program as it starts today: `internal/guidestudio` with the classic interface. Without the option the program starts the new studio from `cmd/guide-studio/ui`.

Until a stage replaces it, a requirement of `add-guide-studio` describes the classic studio. Each stage's change removes or modifies the old requirements that it replaces, and the roadmap's stage 15 removes the classic studio and the option.

Alternatives:

- **Replace the interface now**, and bring each behavior back stage by stage. Lost: most requirements of `add-guide-studio` would be removed at once and returned one at a time, and no studio could author a recipe for many stages.
- **A second program** for the new studio. Lost: two commands, two project actions, and a rename at the end.

### The new studio's shape

The new studio's Go side is a new package, `internal/studio`. It is linked only by `cmd/guide-studio`, so it needs no tag, and its tests run in both builds. It starts with one action, `studio.state`, which answers with the clone's directory. `internal/guidestudio` stays the classic studio's; a later stage takes from it what it needs, such as the pick script, the scrub's check, and the writer, when it needs it.

The interface keeps the rules that worked in the classic one and drops its one-file shape:

- It draws from the Go side's state and sends each action through the router of `app`; the Go side does every check and every write.
- One module per screen, under `ui/screens/`, and small shared modules for the call to the Go side, the state, and the building of elements. Stage 1 has one screen, the home screen.
- A refusal of an action shows where the action was taken. No text field capitalizes, corrects, or checks spelling.
- Its looks take the tokens of `design/README.md`.

Its tests have the classic studio's forms: Go tests of the package, and interface tests in Playwright's WebKit with a stub router, in a file of their own.

### Architecture model

No change. The studio is a developer tool that the C4 model in `docs/architecture` does not show.

## Risks / Trade-offs

- **Two studios in one program for many stages.** → They share no state and no interface file; the option chooses one at start. Stage 15 has a date only when stage 14 is built.
- **A developer runs the old command and gets status 2.** → The message is the new command, and `docs/reference.md`, `AGENTS.md`, and the project action name it.
- **The second test run with the tag is forgotten.** → `AGENTS.md` names both, and a studio-only test cannot run without the tag, so its absence shows as a test that never ran, not as a pass.

## Migration Plan

The command to run the studio changes from `go run ./cmd/guide-studio` to `go run -tags studio ./cmd/guide-studio`. The project action **Guide studio** runs the new command, and a second action, **Guide studio (classic)**, adds `-classic`.

## Candidate ADRs

- **Code that only a developer tool uses, in a package that the signed app links, is compiled only with a build tag, and the app's build names its own tags.** This stage starts it and the roadmap's stage 5 completes it; the record is written when stage 5's change is archived.
