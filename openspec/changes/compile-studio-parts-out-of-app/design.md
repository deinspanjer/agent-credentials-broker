# Design

## Context

See proposal.md, Why. As stage 4's first pull request left the code on `origin/main`:

- **Already tagged.**
  - `app/webkit/studio_window_darwin.{go,h,m}`: the studio's window, its left column, `StudioGuideWindow`, `OpenGuideInStudio`, `DocumentRevision`, and `goStudioDocumentActivated`.
  - `app/webkit/studio_window_testing_darwin.{go,m}`: the test hooks of the studio's window.
  - `internal/guide/host_studio.go`: `studioOpenAddress` and `studioEmptyStrip`. `host_unstudio.go`, `//go:build !studio`, defines both as no-ops.
  - `cmd/guide-studio` (`main_untagged.go` is the untagged program) and `internal/studio/opener.go`.
- **Already proven.**
  - `TestTheStudioWindowIsOnlyInTheStudioBuild` (`app/webkit/studio_window_build_test.go`, untagged) asks `go list`, without and with the tag, which cgo, Objective-C, and header files the package selects, for the five studio window files only.
  - `test/signed-build.bun.js` builds and signs the app with `GOFLAGS=-tags=studio`. It searches the app's executable and a studio build for a list of markers, and checks the app's `-tags=` setting.
  - `TestTheConfigurationAppLinksNoStudioCode` (`internal/studio/studio_test.go`) checks that the app links no studio package, with its control.
  - `tools/build.mjs` already builds the app with `-tags=`.
- **Untagged, used only by the studio.** These are what this change moves:

| Part | Where today | Who calls it |
| --- | --- | --- |
| `Guide.NoRelay`, set in `openGuide` to call `Host.NoRelay` | `app/webkit/guide_darwin.go` | `internal/studio/opener.go`; tagged tests |
| `Guide.StartScripts`, joined into `guide_open_options.start` | `guide_darwin.go`, `guide_darwin.h` | `opener.go`; tagged capture tests |
| The start script's injection: `openURL:start:visible:proxyPort:` adds a `WKUserScript` at document start, main frame only, in the guide's world | `guide_darwin.m` | `StudioGuideWindow`, through `guide_open_window` |
| `GuideWindow.Run`, the `runs` table, `//export goGuideRun`, and the window's `origin` field that `Run` checks and `Reload` sets | `guide_darwin.go` | `internal/studio/actions.go`, `goStudioDocumentActivated` |
| `guide_run`, declared in the header, defined in Objective-C | `guide_darwin.h`, `guide_darwin.m` | `Run` |
| `GuideWindow.Reload` | `guide_darwin.go` | `studio.Window` (stage 4's second pull request calls it) |
| `Host.noRelay`, `Host.NoRelay`, the strip's branch for the mode, `textNoRelay`, `textNoToken` | `internal/guide/host.go` | `openGuide` when `NoRelay` is set |
| `Host.Reload` | `host.go` | `GuideWindow.Reload` |
| `Host.NextAction` | `host.go` | No caller in either program; the old studio called it to name the next action, and stage 10 names it again |
| Tests of these parts: `TestANoRelayHostRelaysNoClickAndReadsNoToken`, `TestTheStudiosStripShowsTheGuidesTexts`, `TestReloadReadsTheSamePageWithTheNewRecipe` | `internal/guide/host_test.go`, untagged | The untagged suite |

In the app's build today:

- The Objective-C injection, `guide_run`, and the export `goGuideRun` are linked whole.
- `Host.NoRelay` and the strip's texts are reachable from the app's code. Only the unset flag keeps them from acting.
- The Go linker drops what no app code reaches, such as `Host.NextAction`. Those parts are still compiled into the app's build and its tests.

## Goals / Non-Goals

**Goals:**

- Neither the app's build nor its tests compile any part of `app/webkit` or `internal/guide` that only the studio uses.
- Untagged code reaches the tagged parts only through extension points that name no studio feature, or through hooks whose untagged definitions do nothing, as `host_unstudio.go` already does.
- No behavior changes, for the configuration app or for the studio.
- The untagged suite still runs every test of the guide's engine, host, page script, and window. The tagged suite runs them again, with the studio's tests.

**Non-Goals:**

- **New studio behavior.**
- **Code that neither program calls**, such as `Host.Steps`, `Host.Discard`, and `Recipe.Step`. Removing dead code is a separate cleanup.
- **Test hooks that ship untagged** in `guide_testing_darwin.go` and `guide_darwin.m` (`guide_test_*`) and the test-only fields of `Guide`. They serve the guide's own tests, not the studio. Moving them would need a third build mode.
- **The recipe's `scrub` key.** See "What stays untagged".

## Decisions

### Where each part goes

| Part | Moves to | Untagged side |
| --- | --- | --- |
| `NoRelay` and `StartScripts` of `Guide` | A tagged type `StudioGuide { Guide; StartScripts []string }` in a new `app/webkit/guide_studio_darwin.go` | `Guide` has neither field |
| Opening a guide in the studio's mode | `openStudioGuide(g StudioGuide, open func(C.guide_open_options, *C.char)) *GuideWindow` in `guide_studio_darwin.go`. It makes the host, calls `NoRelay` on it, and passes the joined start scripts, or `NULL` when there are none. `OpenGuideInStudio` and `openTestStudioGuide` take a `StudioGuide` and call it. | `openGuide(g Guide, host *guide.Host, open func(C.guide_open_options))` takes the host that it runs. `OpenGuide` passes `guide.NewHost(g.Recipe, g.Values)`. |
| The start script's injection | `StudioGuideWindow` in `studio_window_darwin.m` gains `@property(copy) NSString *startScript` and overrides `configurePage:` to add the `WKUserScript` exactly as today: document start, main frame only, `self.world`. `studio_open_guide`, `OpenGuideInStudio`, and `studio_test_guide` take `const char *start`, copied into an `NSString` before `guide_open_window` returns, and set it in the configure block. | `guide_open_options` loses `start`. `openURL:start:visible:proxyPort:` becomes `openURL:visible:proxyPort:`, and calls the new extension point `- (void)configurePage:(WKWebViewConfiguration *)configuration` after it sets `self.world` and before it creates the page view, which copies its configuration. The base class implements it as nothing. |
| `Run`, `runs`, `goGuideRun` | `guide_studio_darwin.go`. `Run` checks the address with `w.host.OnOrigin(address)` in place of the window's `origin` field. | `GuideWindow` loses `origin`. |
| `guide_run` | Declared in `studio_window_darwin.h` and defined in `studio_window_darwin.m`, with its body unchanged. | `guide_darwin.h` declares `@property(readonly) uint64_t pageRevision` and `- (void)evaluatePage:(NSString *)body input:(NSString *)input completion:(void (^)(NSString *))completion` on `GuideWindow`, for the tagged file. The class extension in `guide_darwin.m` keeps `pageRevision` read-write. The page checks stay in `evaluatePage:` and `canEvaluatePage`, in the base class. |
| `GuideWindow.Reload` | `guide_studio_darwin.go`, as `w.apply(w.host.Reload(recipe, values))`. | None. |
| `DocumentRevision`, `goStudioDocumentActivated` | Move from `studio_window_darwin.go` to `guide_studio_darwin.go`, so that one file holds what the studio adds to a guide window. They are tagged already. | None. |
| The host's no-relay state | `host_studio.go`: `type studioMode struct{ noRelay bool }`, `NoRelay()`, and `studioRelayStrip(s Strip, offer int) Strip`, which holds today's branch of `strip()` and the constants `textNoRelay` and `textNoToken`. | `Host` embeds `studioMode`. `host_unstudio.go` defines `type studioMode struct{}` and a `studioRelayStrip` that returns `s`. `strip()` ends with `return h.studioRelayStrip(h.guideStrip())`. |
| `Host.Reload` | `host_studio.go`, unchanged. | `setRecipe`, `placeOf`, `call`, and `address` stay shared. The comment on `address` names `CanCall` as its reader, beside a reload. |
| `Host.NextAction` | `host_studio.go`, unchanged. | None. |
| The host's origin check for page calls | New in `host_studio.go`: `OnOrigin(address string) bool`, under the host's lock, true when `placeOf(address)` is not `placeOutside`. | None. |
| Tests of the studio's mode | `internal/guide/host_studio_test.go`. See "The tests that move". | The guide's own assertions stay untagged. |

**Run's origin check does not change.**

- **Today.** `Run` parses the window's `origin`, set from `recipe.Origin` when the window opens and on each `Reload`. It refuses when the address does not parse, has no HTTPS origin, or has an origin other than the recipe's, or when the recipe's origin does not parse.
- **After the change.** `placeOf` refuses the same cases against `h.origin`. `h.origin` is `HTTPSOrigin` of the parsed `recipe.Origin`, and `""` when that does not parse, which no page's origin equals. `setRecipe` sets it on `NewHost` and on `Reload`, so it follows a reload as the field did.
- **What does change.** The field changed before the host reloaded. Now the origin and the recipe change together under the host's lock. No caller can see the difference, because `Run` and `Reload` are both called from the studio's one-action-at-a-time actions.

**Why `StudioGuide`, and why the mode is not a field of it.**

- Every studio guide today sets `NoRelay`: the opener, and each tagged test that opens a guide in a studio window. No caller opens a studio guide that relays, or a no-relay guide outside the studio. So the type that the studio opens implies the mode, and a studio guide that relays a click cannot be built.
- Stage 16 adds **Submit for real**, which sends one held click. It changes the mode on purpose, in tagged code.

Alternatives for `Guide`:

- **Keep the fields and leave them unset in the app.** Lost: this is the status quo that D10 removes. The injection and the mode's branch still ship.
- **A zero-size embedded field in `Guide` with tagged setters.** Lost: the app's `Guide` would still carry a studio hook that every caller of `OpenGuide` sees. A separate tagged type keeps `Guide` the app's description alone.

Alternatives for the start script:

- **Keep `start` in `guide_open_options` and inject in the base class.** Lost: the injection is the studio part. Leaving it would leave a path that runs a script before the page's own in the app's executable.
- **Have the subclass build its own page configuration.** Lost: ADR 7 keeps every page check in one class. A second place that builds the page view's configuration would let the two drift.

`configurePage:` is the stage's one new untagged extension point. It follows `pageDocumentDidActivate` from stage 4. It names no studio feature, does nothing in the base class, and runs before the page view exists, so it cannot touch a loaded page.

### The host's mode lives in a type with two definitions

A struct field cannot carry a build constraint. `Host` therefore embeds `studioMode`, which `host_studio.go` defines with the `noRelay` flag and `host_unstudio.go` defines as empty. Tagged code reads `h.noRelay` as it does today, and untagged code cannot name it. The hooks follow `studioOpenAddress` and `studioEmptyStrip`, which stage 1 added: a method of `Host` with a no-op untagged definition.

Alternative: keep `noRelay` as a field and move only the methods. Lost: the app would still hold the mode's state and branch. Only an unset flag would stand between the app's strip and the studio's texts.

**Residue.** `guideStrip` still returns which kind of offer its button makes, a next action or a token, and only the studio reads that value. The value comes from three assignments inside the strip's shared logic. Splitting them out would duplicate the logic that both programs must share.

### `NextAction` moves; it is not deleted

No code of either program calls `Host.NextAction`. The old studio used it to name the next action in its panel, and stage 10's requirement "The panel names the next action and what is left" is the likely caller. It moves with its test, as the roadmap lists it.

Alternative: delete it, and let stage 10 add what it needs. Lost, narrowly: both choices are behavior-neutral, and the roadmap names the part as moving. The owner can choose deletion without changing the rest of this design.

### What stays untagged

| Part | Why it stays |
| --- | --- |
| ADR 7's extension points: `guide_open_window`, `presentContent:`, `layoutViewsInRect:`, `pageAddressDidChange:`, `dismiss`, `finishClosing`, `closeViews` | The base class uses each one itself. They name no studio feature. |
| Stage 4's `pageDocumentDidActivate`, this change's `configurePage:`, and `openGuide`'s host parameter | Extension points that name no studio feature. |
| `guideFor`, `guide_data_store`, `guide_serve_asset`, `readGuideAsset`, `guide_test_eval_view` | The base class and its tests use them too. |
| `pageRevision` and `evaluatePage:` in the header | Declarations of the base class's own members. The page checks stay in their one place. |
| `Recipe.Scrub`, `Collect`, their check, and `ValidPattern` | They are part of the recipe format. The app's strict parse must accept and check the same files as the studio's. Tagging them would make the app refuse a recipe with a `scrub` key. |
| `guide.MatcherScript`, `guide.Format`, `guide.Check` | Package helpers, not parts of the window or the host. No app code calls them, so the Go linker leaves them out of the app's executable. `internal/studio/page.go`, which is untagged as most of `internal/studio` is, calls `MatcherScript`; tagging it would make all of `internal/studio` tagged, and its tests would leave the untagged suite. The signed-build test proves that the app's executable does not hold `guide.MatcherScript`. Open Question 1 asks the owner to confirm this reading of D10. |

### The tests that move

- `TestANoRelayHostRelaysNoClickAndReadsNoToken` and `TestReloadReadsTheSamePageWithTheNewRecipe` test only studio parts. They move whole to `host_studio_test.go`.
- `TestTheStudiosStripShowsTheGuidesTexts` mixes both kinds and is split:
  - An untagged table test keeps its rows and asserts the app's strip for each: the button, and that the status is not `textMismatch`.
  - The tagged test keeps the comparison of the studio's strip with the app's.
- No test of the guide's engine, host, page script, or window gains the tag for any other reason.
- In the tagged tests of `app/webkit`, `internal/studio`, and `cmd/guide-studio`, a studio guide is a `StudioGuide`:
  - `studioWindow`, `pageWindow`, and the studio fixture's `start` build one, in place of setting `NoRelay`.
  - `TestStudio.Open` and `openTestStudioGuide` take one.
  - In `cmd/guide-studio/work_test.go`, the description check asserts the recipe, the values, `Scripts`, and `StartScripts` of the `StudioGuide`. The no-relay mode needs no assertion there: the type implies it.

### The stage is proven by tests

| Claim | Proof |
| --- | --- |
| The app's build selects no studio file from the two packages, and a studio build selects each. | `studio_window_build_test.go` becomes `TestStudioFilesAreOnlyInTheStudioBuild`. It runs `go list` for `.` and `../../internal/guide`, with `-tags=` and with `-tags=studio`, and reads `GoFiles`, `CgoFiles`, `MFiles`, and `HFiles`. Two checks: (1) an explicit list of the studio files, the five of today plus `guide_studio_darwin.go` and `host_studio.go`, is selected only with the tag, and `host_unstudio.go` only without it; (2) every non-test source file of the two directories whose first line is `//go:build studio` is selected only with the tag. The list catches a file whose constraint was removed. The rule catches a new studio file left off the list. |
| The app's executable holds none of the moved parts, even with the tag in `GOFLAGS`; a studio build holds each. | `test/signed-build.bun.js` gains the markers `The studio relays no click.`, `The studio reads no token.`, `goGuideRun`, `initWithSource:injectionTime:forMainFrameOnly:inContentWorld:`, `guide.(*Host).NoRelay`, `webkit.(*GuideWindow).Run`, and `guide.MatcherScript`. A name is a marker only if a studio build holds it. The linker drops what the studio does not reach, such as `NextAction` and, until a caller exists, `Reload`. The file test covers those. |
| The markers can fail. | The implementer runs the new signed-build assertions and the new file-test list against `origin/main`'s code and reports which fail there. At least the two texts, `goGuideRun`, and the selector must fail on the baseline. They then pass after the change. |
| The app's guide still runs no script but the page script, with no start script. | `TestTheConfigurationAppsWindowInjectsOnlyThePageScript` (untagged) passes unchanged: `userScripts=0`, and only the page script is called. |
| The studio's start script still runs first, and its page calls still work. | Stage 4's tagged page tests pass unchanged in assertions: `TestAMarkKeepsTheClickFromThePage` on `cases/shared`, the capture tests through `Run`, and `TestTheStudioOpensAGuideWithAnExplicitDefaultPort`. |
| `Run`'s origin check is unchanged. | A tagged Go test of `Host.OnOrigin`: the recipe's origin with and without `:443`, another host, `http`, an address with user info, an unparsable address, a recipe whose origin does not parse, and a check after `Reload` to a recipe of another origin. |
| The studio still relays no click and reads no token. | `TestTheWorkWindowRelaysNoClick` (tagged) and the moved host tests, in assertions unchanged. |
| `Reload` still reads the loaded page with the new recipe, without a navigation. | The moved host test, and a tagged page test in a hidden studio window: after `Reload` with a recipe whose second step has a new label, the strip shows the new label and `Address()` is unchanged. If stage 4's task 4.1 has already added a page test of `Reload`, that test is the proof and no new test is added. |
| Both builds pass. | `go build`, `go vet`, and `go test -race` of `./...`, without and with `-tags studio`; `bun run test`. |

**Owner demo: none.** Every claim of this stage is a fact about builds, executables, and the tests of both programs, and an agent can check each one. The roadmap's demo shows the file test, the two suites, and a tagged page test. The implementing agent runs them and reports their output in the pull request. No step needs a live provider, the owner's account, or a judgment of look and feel.

### Architecture model and documentation

- **Architecture model.** No system, container, component, or relationship changes, so `docs/architecture/broker.c4` does not change.
- **`docs/design.md`.** The bullet "A separate program, never in the signed bundle" gains a statement that the studio-only parts of the guide window and its host also compile only with the tag, and that tests prove it by the files that each build selects and by searching the executable. ADR 4 already records the rule, so no ADR is added.
- **`design/guide-studio/requirements.md`.** Stage 5's requirement text is updated to the spec's wording. See "The spec's wording".
- **`docs/reference.md`.** No change. Nothing that a developer runs or sees changes.

### The spec's wording

Stage 5 in `design/guide-studio/requirements.md` restates "the build of the app SHALL choose its own build settings, whatever the environment it runs in sets". The requirement "The studio is built only with its own build tag" already states that, with its scenario. The modified requirement does not repeat it. Its scenario "A build environment that asks for studio parts" applies the existing rule to the new parts. The scenario "The panel's code" keeps its name, which OpenSpec matches against the current spec, and its text now covers every studio-only part.

## Risks / Trade-offs

- **The start script stops running in the studio.** For example, the hook could run after the page view has copied its configuration. → `TestAMarkKeepsTheClickFromThePage` on `cases/shared` fails, because the page's own capture listeners would then run first. The design places the hook before the page view is created, and says why.
- **A `const char *start` freed before the main queue reads it.** → `studio_open_guide` copies it into an `NSString` before it returns, as `guide_open_window` already does for the title and the address.
- **A shared test that passes only with the tag.** → The untagged suite must pass on its own. The split keeps the guide's assertions untagged.
- **A later stage adds a studio part without the tag.** → The file test's rule and the signed-build markers. Each later stage that adds a part adds its marker, as stages 3 and 4 did.
- **Conflicts with stage 4's second pull request.** Both edit `internal/studio`'s opener, `cmd/guide-studio/work_test.go`, and tagged tests of `app/webkit`. → Open Question 2.

## Migration Plan

None. No file, store, or configuration changes.

## Open Questions

1. **Does D10 cover package helpers that the app never calls?** `guide.MatcherScript`, `guide.Format`, and `guide.Check` are used only by the studio or its tests. D10 says "all studio-only code … is compiled out of the app with a build tag".
   - **(a) Recommended.** Keep them untagged, as "What stays untagged" says. The linker already leaves them out of the app's executable, and the signed-build test proves that for `MatcherScript`. `internal/studio`'s tests stay in the untagged suite.
   - **(b)** Tag them, and give the tag to every file of `internal/studio` and to its untagged tests. Those tests would then run only in the tagged suite. The protection is no stronger, because the executable already lacks the code.
2. **Is stage 5 built before or after stage 4's second pull request merges?**
   - **(a) Recommended: after.** Stage 4's task 6.3 asks that its demo is reported before stage 5 starts. Its design archives it as the first task of the next stage. The two pull requests also edit the same opener and tests. Task 1.1 then archives `add-studio-capture-pages`.
   - **(b) Before.** The roadmap allows moving stage 5 earlier. The archive then moves to stage 6's first task, and whichever pull request merges second resolves the conflicts.

## Candidate ADRs

None. [ADR 4](../../../docs/architecture/0004-compile-development-isolation-in-with-a-build-tag-not-a-runtime-switch.md) already records that developer-only behavior is compiled in with a tag and that later developer modes follow the same rule. [ADR 7](../../../docs/architecture/0007-host-the-guide-studio-and-a-fresh-guide-for-each-open-in-one-window.md) already records the extension points of the guide window.
