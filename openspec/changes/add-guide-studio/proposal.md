# Proposal

## Why

The token guide of `add-token-guide` acts on a provider's real pages, so each of its steps names controls on those pages and is tested against copies of them. Writing those matchers by reading a page's HTML, and copying pages by hand while keeping personal values and tokens out of the repository, is slow and easy to get wrong. Providers change their pages and add permissions, so this work repeats: a developer needs to see which step a changed page broke, fix the step on the live page, and save a clean copy of the page in one sitting.

## What Changes

- **A developer app, `cmd/guide-studio`.** It is built and run from a clone, unsigned. The build that signs and installs the configuration app never builds it, and the configuration app links none of its code.
- **The same guide, plus authoring controls.** The studio links the guide window of `add-token-guide`, a strip and a page view with a non-persistent data store, with the same page script, step engine, and host checks. It adds its own controls beside the strip.
- **Authoring on disk, shipping by build.** The studio creates, edits, and runs recipes from the clone's files at run time, including a brand-new recipe built from scratch, and reloads a recipe live while it is edited. The configuration app runs only the recipes embedded when it was built: a new or changed recipe ships by committing it and rebuilding the signed app.
- **Home: the saved recipes.** The home screen lists each recipe in the repository and offers **New recipe**, which asks for a name and a starting HTTPS address and opens it. The developer signs in on the page.
- **An existing recipe walks as the guide does.** Opening a recipe runs it with the real guide's engine. The authoring controls add, remove, reorder, and change steps and their controls, for when a page changes or a recipe needs another permission.
- **Pick mode.** The developer clicks an element on the page, and the click does not reach the page. The studio proposes a matcher, preferring a label, an accessible name, or a `name` attribute over a CSS path, shows how many elements on the page match it, and asks what the element is: a step's Recognize marker, a field to fill and the app value that fills it, a state to read, the step's next action, or the token field. It asks for the step's By hand sentence, its Done condition, and which of its fields the opening address presets.
- **Each saved step saves a scrubbed fixture.** Saving a step also saves the page as rendered, with personal values, tokens, and session values replaced by placeholders, as a fixture for that step. The studio shows what it replaced before it writes. It refuses to write while a token form, an email address, or a known personal value remains. No unscrubbed page is written anywhere. A manifest records, for each fixture, the service, the recipe version, the capture date, and the address.
- **The studio submits nothing.** Only a click that the developer makes on the page, outside pick mode, moves the page on or submits a form.
- **The GitHub recipes.** The new-token and review recipes of `add-token-guide` and their fixtures are authored in a later change, the last stage of the studio's roadmap, `design/guide-studio/roadmap.md`, with the studio as the roadmap's stages rebuild it, and not in this change. This replaces `add-token-guide`'s capture task.

Not in this change:

- A guide or recipe for another provider. The Bitbucket API token recipe is the next one, authored with this studio.
- A plugin system, a recipe from outside the repository, or a recipe loaded by the configuration app at run time.
- A signed or installed build of the studio.

## Rules this change touches

None. The studio reads the page only inside the page's own process to scrub it, so an unscrubbed page, and any token it shows, never reaches the studio's Go side, a file, or a log. A token shown on the page exists there as it does in the configuration app's guide, under the rule that `add-token-guide` records.

## Depends on

- `add-token-guide`, task groups 1 to 3: the recipe format, the step engine, the page script, the host checks, and the guide window. The studio links them.
- `add-config-app`: the Objective-C WebKit layer in `app/webkit` and the message router in `app`.

`add-token-guide` task groups 5 to 7 depend on that later change for the GitHub recipes and fixtures.

## Capabilities

### New Capabilities

- `guide-studio`: How a developer authors and repairs a guide's recipe on the provider's live page, and saves a scrubbed fixture for each step.

### Modified Capabilities

None.

## Impact

- **New program:** `cmd/guide-studio`, its interface, and a pick script that only the studio injects.
- **Project files:** the studio writes `guides/NAME.json` and `testdata/guides/NAME/`, a fixture per saved step and a `manifest.json`.
- **Credentials:** none of the broker's. The developer signs in to the provider with their own account in a session that ends when the window closes. Authoring a new-token recipe means creating a token by the developer's own clicks; the developer deletes it at the provider afterwards.
- **Who can trigger it:** a developer who runs the studio from a clone. The provider's page can call no command of the studio.
- **Failure:** a matcher with no match or several matches shows its count, and the studio does not save the step until it matches exactly one. A scrub that leaves a token form, an email address, or a personal value writes nothing.
- **Documentation:** `docs/reference.md` describes the studio under Tools. `docs/design.md` records why recipes are authored this way.
