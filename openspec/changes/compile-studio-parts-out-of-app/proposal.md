# Proposal

## Why

The configuration app links two packages that the guide studio also uses: `app/webkit`, the guide window, and `internal/guide`, the recipe engine and its host. Stages 1 and 3 compiled the studio's program, its window, and its left column only with the `studio` build tag. Five parts that only the studio uses are still in the app's build. The app never calls them, but it ships them:

- **Page calls for the studio.** `GuideWindow.Run` runs any function in the guide's content world on the provider's page. Its native entry point `guide_run` and its callback `goGuideRun` are linked into the signed executable.
- **Start scripts.** `Guide.StartScripts`, and the native code that injects them into each document at its start, before the page's own scripts.
- **The reload of a running recipe.** `GuideWindow.Reload` and `Host.Reload` run another recipe on the loaded page without a navigation.
- **The next-action question.** `Host.NextAction` answers which step's next action the guide would relay now.
- **The mode that relays no click.** `Guide.NoRelay`, `Host.NoRelay`, and the strip's two texts for the studio, "The studio relays no click." and "The studio reads no token. …"

[ADR 4](../../../docs/architecture/0004-compile-development-isolation-in-with-a-build-tag-not-a-runtime-switch.md) requires that behavior that only a developer may reach is compiled in with a tag, not left inert in the build that ships. Decision D10 of the [Guide studio roadmap](../../../design/guide-studio/roadmap.md#stage-5-old-studio-parts-leave-the-apps-build) applies that rule to these two packages. Stage 4 left these parts untagged for this stage, as its design says. This change is stage 5. It completes D10 before later stages add more studio parts to the engine.

## What Changes

- **The parts move behind the tag.** Each part moves into files that carry `//go:build studio`, in Go and in Objective-C. Untagged code reaches them only through small extension points that name no studio feature.
- **A studio guide is a type of its own.** `webkit.Guide` loses `NoRelay` and `StartScripts`. The studio opens a `webkit.StudioGuide`, defined only in the tagged build, which carries the start scripts. A guide opened in the studio is always in the studio's mode, as every studio guide is today.
- **The host's mode has two definitions.** The no-relay state, `NoRelay`, `Reload`, `NextAction`, the strip's studio texts, and a new origin check for page calls are defined only in the tagged build. The untagged build defines the same hooks as no-ops.
- **Tests prove the split.**
  - A test asks the Go tool which source files each build selects from both packages: the app's build selects no studio file, and a studio build selects each one.
  - The signed-build test searches the app's executable, built with the tag in `GOFLAGS`, for the new parts' names. It finds none, and it finds each name in a studio build.
  - Tests of the studio's mode move to tagged test files. Each mixed test is split so that the guide's own assertions still run without the tag.
- **No behavior changes** for the configuration app or for the studio. The existing tests of both, in both builds, are the evidence.

Not in this change: new studio behavior; code that neither program calls; test hooks that ship in the app's build but are not studio parts. See design.md, "What stays untagged".

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `guide-studio`: the requirement that the configuration app does not contain the studio's code is extended to every part of the guide window and the guide's host that only the studio uses. The configuration app's tests of the guide run on the build that ships.

## Rules this change touches

- **The signed app links no studio code** ([ADR 4](../../../docs/architecture/0004-compile-development-isolation-in-with-a-build-tag-not-a-runtime-switch.md), [ADR 7](../../../docs/architecture/0007-host-the-guide-studio-and-a-fresh-guide-for-each-open-in-one-window.md)). Strengthened. After this change no studio-only part of the guide window or the host is compiled into the app.
  - Three recipe and script helpers of `internal/guide` that no app code calls stay untagged, and the Go linker leaves them out of the app. One returns the app's own page script, and the other two have no caller outside tests. design.md says why.
  - The guide window gains one untagged extension point, `pageUserScripts`. It gets no page configuration and only returns scripts to add to the page, before the base class sets the page's data store and preferences. The tagged subclass can still reach the live page view through the inherited `page` property, as it can today. design.md says what keeps the page checks in the studio. This extends the hooks that ADR 7 lists without changing its decision. As the lead decided, `docs/design.md` names the hooks (task 4.1), and ADR 7 stays as written.
  - ADR 7's page checks stay in the guide window's own class. The studio's page call still goes through them.
- **The provider's page can call nothing of the studio.** Kept. Page calls and start scripts still run only in the guide's content world.
- **The studio submits nothing on the provider.** Kept. Every studio guide is in the mode that relays no click. That mode is now part of the type that the studio opens, so a studio guide without it cannot be built.
- **Invariants in `AGENTS.md`.** None is touched. The change handles no credential, writes no file, and changes no error text.

## Depends on

- Stage 1, `add-studio-scaffold`, which added the build tag and pinned the configuration app's build to `-tags=`.
- Stage 4, `add-studio-capture-pages`, in two ways:
  - Its design leaves `Run`, `Reload`, and the start scripts to this stage.
  - Its tasks archive it as the first task of the next stage, once its second pull request has merged and its owner demo has been reported.

  As the lead decided, this change is built after stage 4's second pull request merges and its owner demo (its task 6.3) is reported. Task 1.1 archives stage 4.

## Impact

- **Program.**
  - `app/webkit`: `Guide` loses two fields. A new tagged file holds `StudioGuide`, `Run`, `Reload`, `DocumentRevision`, and the native page call. `GuideWindow` loses its `origin` field. The base window class gains one untagged extension point, `pageUserScripts`, and declares two existing members in its header for the tagged subclass.
  - `internal/guide`: `host.go` moves the studio's mode, `Reload`, `NextAction`, and two texts into `host_studio.go`. `host_unstudio.go` defines the untagged no-ops.
  - `internal/studio` and `cmd/guide-studio` open a `StudioGuide`.
- **Configuration app.** No behavior changes. Its executable no longer contains the parts listed above.
- **Tests.** The file-selection test covers both packages. The signed-build test gains markers. Three host tests move to the tagged suite, and one of them is split. A small tagged page test covers `Reload`, and a tagged Go test covers the host's origin check.
- **Files, credentials, who can trigger it.** None changed.
- **Documentation.** `docs/design.md` (the guide studio section), and `design/guide-studio/requirements.md` (stage 5's wording). No change to `docs/reference.md` or to the LikeC4 model: no system, container, component, or relationship changes.
- **Review.** One implementation pull request.
