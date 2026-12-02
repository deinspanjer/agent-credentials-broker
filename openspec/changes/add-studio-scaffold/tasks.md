# Tasks

Run `bun install --frozen-lockfile` once before the first test. Each task ends with `go build ./...`, `go vet ./...`, and `go test -race ./...`, each without and with `-tags studio`, and `bun run test` passing. No test loads a live provider page.

## 1. The tag and the two studios

- [ ] 1.1 Give `cmd/guide-studio` its two `main` files: the studio with `//go:build studio`, and a build without the tag that prints how to run the studio to standard error and exits with status 2. Verify with a Go test that builds the program without the tag in a scratch directory, runs it, and finds the message and the status; and that the whole repository builds, vets, and tests in both builds.
- [ ] 1.2 Move the classic studio's interface, unchanged, to `cmd/guide-studio/classic`, and start it, with `internal/guidestudio`, when the program is given `-classic`. Exit with status 2 and the list of options for an option that the program does not have. Verify with a Go test of the options (none, `-classic`, an unknown one), and that the classic studio's interface tests pass from the new path with no change but the path.
- [ ] 1.3 Make `tools/build.mjs` build the configuration app with an empty list of build tags. Verify by extending the signed-build test: built with `GOFLAGS=-tags=studio` in the environment, the app's executable holds none of the markers of either studio, and a studio build holds each; and extend the test that the configuration app links no studio package to the new studio's package, with the tag for its control.

## 2. The new studio's window

- [ ] 2.1 Add the new studio's Go side as its own package with one action, the state, which names the clone, and start it when the program has no option. Refuse to start outside a clone of this project. Verify with Go tests of the state and of the refusal in a scratch directory.
- [ ] 2.2 Add the new interface in `cmd/guide-studio/ui`: a module for the call to the Go side, one for the state, one for building elements, and the home screen, which names the studio and the clone and says how to open the classic studio. Verify with interface tests against a stub router: the home screen shows the clone that the stub names and the classic hint; a call that the Go side refuses shows its text on the screen; and no element of the interface loads from another origin.

## 3. Documentation

- [ ] 3.1 In `docs/reference.md`, `cmd/guide-studio`, give the command with the tag, the option `-classic`, and the exit status 2 with what causes it, and say that the section's description is of the classic studio until the roadmap's stages replace it. In `AGENTS.md`, name the Go commands without and with the tag. In `.openchamber/project.json`, change the studio's action to the new command and add one for the classic studio. In `docs/design.md`, record the studio's tag, the configuration app's empty tag list, and that the classic studio stays until it is replaced, with a link to the roadmap. Verify with `node tools/check-doc-links.mjs` and by running each documented command as written.
