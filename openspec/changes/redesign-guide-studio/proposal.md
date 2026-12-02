# Proposal

## Why

The guide studio of `add-guide-studio` is an editor for the recipe file, field by field. The two things an author comes to it for are not edits of a file. One is to find out whether a guide still works on the provider's pages, see what broke, and repair that one thing. The other is to build a guide for pages nobody has mapped yet. For both, the author has to know the recipe format, type matchers as JSON, routes, option keys, and query parameters, keep two windows in step, and carry each change through Apply, Save step, and Write, one step at a time. The studio cannot say whether a guide works, cannot tell a step that belongs to another page from a broken one, loses unfinished work when it quits, and shows what its scrub replaced but never what it left behind.

Authoring is also shared work. A person can sign in and click on the provider's page; an agent can read saved pages and write a recipe. The studio has no way to hand pages to the one and take a draft from the other.

## What Changes

- **One window.** The provider's page, the strip as the guide's user sees it, and the studio's panel beside the page are one window. Results, questions, and errors show in the panel, next to the page they are about.
- **The panel reports the page, in the page's words.** For the page in the window it says which step the guide sees and, for each part of that step, whether the guide finds it, reads it, and can set it. It tells a step that belongs to another page from a step that this page should show and does not. A failure names what is missing, shows where it was on the saved page, and offers the elements on the page that could take its place.
- **A repair is one pointing.** The author points at the right element; the part keeps what it means, and the panel shows at once whether the step passes.
- **No recipe syntax to type.** The studio derives matchers, routes, ids, option maps, patterns, and the opening address's query. The constructs that few guides need stay in the recipe file, where an agent or a person writes them; the panel shows them in words and verifies them like any other part.
- **Pages and interruptions replace steps and page states as what the author chooses.** On a page that the guide does not know, the panel asks one question: is this a page the guide works on, a page that interrupts, such as a sign-in, or neither.
- **BREAKING for authors: a draft, verified step by step, written once.** A guide in progress is a draft in a store for the user, outside the clone, with the captures of its site, saved as it is made and kept, with what was verified, across restarts and the removal of a worktree. Each step is marked verified when the studio sees it pass on its live page. **Write guide** writes the recipe, its fixtures, and its manifest in one write, only when every step is verified. This replaces **Apply**, **Save step**, **Save recipe**, **Write**, and page states held in memory.
- **Runs.** A test run walks the guide on the live site, gives a verdict per step, and stops before any click that submits. On a page that shows a step, a click or a submission that the studio can see is held back, and the panel says so and why, with **Submit for real** beside it. A full run submits for real, which may create or change a token, and the studio reminds the author of what it made until they say it is deleted or undone.
- **Capture a site without a recipe.** **Explore a site** asks for an address and nothing else. Each page that the author captures joins an ordered flow of that site, scrubbed in the page as before. A guide is started later, from those pages.
- **Site profiles.** The pages that interrupt on a site, such as its sign-in, two-factor, and confirm-access pages, and the rules that find personal values there, are one profile that every guide of the site shares.
- **Privacy evidence.** Each capture can be shown as it was saved, with nothing loaded from the network, and searched for any value the author worries about. A personal value that the studio learns later is looked for in every earlier capture and fixture of the site.
- **Situations and offline checks.** A capture can name its situation, such as a form opened without presets or an account under an organization's policy, and what the guide should do there. The studio checks a guide against saved pages without a sign-in, as a quick check; only a live page verifies a step.
- **Gaps.** A field that needs a value the app does not provide is recorded as a gap with a stand-in to test with. The studio lists the gaps as the code changes that the guide needs, and a guide with a gap is not written.
- **Hand-off with an agent.** The studio keeps, in the clone, copies of the site's captures for another program to read, each put there only after a check with the running session's personal values, and a copy of the open draft for that program to change. A change is checked for personal values, taken in, and run at once, each changed step unverified until its page shows it passing, and a status file gives each step's verdict for that program to read.
- **The GitHub recipes are authored with this studio.** Group 6 of `add-guide-studio` moves here.

Not in this change:

- Alternatives inside one step of a recipe, such as two markers for one step. A situation that a guide cannot handle with a step of its own goes by hand, until two real situations need more.
- Guessing a provider's prefill parameters. The author gives one example address.
- A capture brought in from outside the studio as raw HTML.
- A guide for another provider. The Bitbucket guide is the next caller, and it needs app values that this change only records as gaps.

## Rules this change touches

The owner approved these on 2026-12-01.

- **Authoring on disk, shipping by build** (`docs/design.md`). The studio wrote a step into `guides/` as soon as its page verified it. Now it writes nothing into `guides/` or `testdata/guides/` until every step of the guide is verified, and keeps the draft in a store for the user, outside the clone. What the rule protects stays: a build never sees a half-written recipe, and no step reaches `guides/` untried or with a stale fixture.
- **One recipe file drives every part of a guide** (`add-token-guide`). A guide becomes its recipe file plus its site's profile file. Both are data in the repository, checked at build, and embedded in the app.
- **The developer reviews each replacement before a write** (`docs/design.md`, "The scrub runs in the page"). A capture is now saved to the store, outside the clone, as soon as its scrub and the check pass, and its report is read afterwards. Nothing reaches `guides/` or `testdata/guides/` before the summary of **Write guide** has shown each fixture's report.
- **Snapshots outside the fixtures** (`docs/design.md`). Saved pages stayed in the clone, so that a program working there could read them. They now live in the store for the user, outside the clone, so that verified work survives a removed worktree, and a program in the clone reads copies that the studio puts there after its check.
- **The studio relays no click** (`docs/design.md`). Narrowed by one case: **Submit for real** sends, once, what the studio had just held back of the author's in a test run: a click to that very element, or that submission of that form. The studio still presses nothing by itself.
- **A hand edit never drops unsaved work** (`docs/design.md`). Replaced. The studio holds no unsaved work, and another program no longer edits the file that the studio runs: it edits a copy, whose change the studio checks, takes in, and keeps beside the author's own, where the file system lets the studio do that safely, and reads the copy only where it does not.
- **The guide acts only on the provider's token pages** (`add-token-guide`). Widened for reading only. The guide also runs its page script on the routes of its site's profile, such as a sign-in page, where it looks for page states and shows no step, fills nothing, and relays nothing.
- **The signed app links no studio code.** Made stricter. The guide window and the guide's host hold parts that only the studio uses: today the studio's page calls, start scripts, and the mode that relays no click, as options that the app leaves unset; with this change also the panel and a saved page shown in place of a live one. All of them are now compiled only with a build tag that the app's build does not set, so the app's executable does not contain them. The tests of the guide that the app runs are run on that build.

Unchanged: the scrub runs in the page, no unscrubbed page and no personal value is written to a file, and the studio reads no token.

## Depends on

- `add-guide-studio`, groups 1 to 5 and 7 to 9: the studio that this change reshapes. This change modifies and removes requirements of its `guide-studio` capability, so `add-guide-studio` is archived first. Its group 6, the GitHub recipes, is withdrawn there and done here.
- `add-token-guide`, groups 1 to 3a: the recipe package, the page script, the host, and the guide window. This change modifies three requirements of its `token-guide` capability, so `add-token-guide` is archived before this change.

The work goes in this order: this change's task groups 1 to 11, then groups 4 to 7 of `add-token-guide`, which need the GitHub recipes. The archives go in this order: `add-guide-studio`, then `add-token-guide` once its groups are done, then this change. So this change stays open, with its tasks done, until `add-token-guide` is archived.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `guide-studio`: how an author checks, repairs, and builds a guide: one window, verdicts in the page's words, a draft outside `guides/`, verification per step, one write, captures of a site without a recipe, site profiles, privacy evidence, situations, offline checks, gaps, and the hand-off with another program.
- `token-guide`: a guide's page states, their routes, and scrub rules can come from its site's profile, which the build checks and embeds with the recipes; on a route that only the profile has, the guide looks for page states and does nothing else.

## Impact

- **Studio:** `cmd/guide-studio/ui` is replaced by the panel's interface. `internal/guidestudio` gains the store and the work area, drafts and their status, runs, captures and their evidence, site profiles, offline checks, and gaps, and loses per-step saves, held page states, and the watcher's conflict choice. The studio is built and run with the build tag `studio`.
- **Guide window and host:** `app/webkit` gains the panel view and the saved page, and `internal/guide` a lenient parse for drafts, stand-ins for gaps, and the rule that a discarded reply broke; all of these, and the studio-only parts the two packages have today, are compiled only with the tag. `internal/guide` loads a site profile with a recipe in every build, and its page script and host let a guide look for page states, and nothing else, on the profile's routes.
- **Tests and build:** the project's tests run twice, without the tag and with it. `AGENTS.md` and the project action for the studio name the new commands. `tools/build.mjs` builds the app with an explicit, empty list of build tags, so the build environment cannot add one.
- **Project files:** `guides/sites/SITE.json`, a profile per site. `testdata/guides/sites/SITE/`, the fixtures of a site's interruptions. The manifest gains a situation and an expected outcome per fixture. `.studio/`, the work area for the copies that another program reads and changes, replaces `.studio-snapshots/`; Git ignores it.
- **Files outside the clone:** drafts, captures, what was verified, and the reminders of test tokens, in `~/.local/state/agent-credentials-broker-studio`, apart from the broker's state directory and readable by the user alone. Only the studio writes them; another program works on copies in the clone's work area.
- **Credentials:** none of the broker's. The author signs in to the provider with their own account, in a session that ends with the window. A full run submits at the provider, by the author's click on the page or on **Submit for real**, and may create a token or change the one that the author opened; the studio reads none and reminds the author of what the run made until they say it is deleted or undone.
- **Who can trigger it:** a developer who runs the studio from a clone. The provider's page can call nothing of the studio: the panel's handler exists only in the panel's view.
- **Failure:** a step that does not pass stays unverified, and **Write guide** stays unavailable with the reason listed. A capture or a guide file that still holds a token form, an email address, or a known personal value is not written, with no override. An offline check never marks a step verified.
- **Documentation:** `docs/reference.md`, `cmd/guide-studio`, is rewritten for the new flow. `docs/design.md`, "The guide studio authors recipes on the live page", records the changed and the new decisions.
