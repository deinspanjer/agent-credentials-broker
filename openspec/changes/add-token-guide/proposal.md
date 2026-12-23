# Proposal

## Why

A token for agents is only as narrow as the form the user filled in. A provider's token page has a dozen choices, and the instructions for it live in another window. A user who picks one wrong permission gets a token that fails later or allows too much, and a user who copies the token through the clipboard and a password manager's form has handled the secret three times. An existing token drifts too: it expires, or it lacks a permission that a new route needs, and GitHub's page does not say what the broker needs. The broker knows the name, the expiry, and the permissions the token needs, and where the token should end up.

## What Changes

- **A guide window.** The configuration app shows the provider's real token page in a native web view, with a strip of the broker's own above it. The strip names the current step and has one button in a fixed place.
- **One recipe file per guide, built into the app.** A guide is a recipe: an ordered list of steps for one provider and one kind of credential, in one JSON file in the repository, `guides/NAME.json`. Each step says how to recognize it on the page, what to read, what to fill, when it is done, and the sentence that tells the user how to do it by hand. GitHub's one form is several steps on one page; a wizard such as Bitbucket's reuses the same engine and recognizes its step from the page's heading. A check in Go validates every recipe at build and test time, and the signed app embeds the recipe files. In this first version the app reads no recipe from disk: a new or changed recipe ships by committing it and rebuilding the app. A later change, `load-outside-recipes` (D22 of the studio's roadmap), lets the app load a recipe from outside its bundle, so that a user can keep a recipe for their own users. Recipes are authored and repaired with the guide studio, which reads them from disk.
- **Next on a by-hand step.** A step that the recipe marks as an instruction tells the user what to do on the page, where no fill fits. The strip offers **Next** for it, which counts the step as done until the page loads again, so that the guide offers the next step on the same page. The owner chose this on 2026-12-05 (D18 of the studio's roadmap).
- **The user moves the page on.** The button reads **Fill this step** and sets the current step's fields. After the fill, the same button becomes the page's next action, such as **Generate token**, **Use this token**, or **Update**, and pressing it relays the user's click once. Nothing else moves the page on, and a step done by hand counts.
- **Stop at any doubt.** A step acts only when the page shows exactly one match for what it needs. If a fill stops, the strip explains why and offers **Retry** or setting only the open fields by hand. A failed next action still shows the by-hand sentence.
- **The token goes from the page to the store.** **Use this token** reads the token field once into the app's memory. The user then saves it to the store or discards it.
- **No kept sign-in.** Each guide runs in a non-persistent web data store, so the sign-in ends when the guide closes and nothing is written to disk.
- **The first guide: a new GitHub fine-grained token, opened prefilled.** The guide opens GitHub's documented prefill URL ([URL parameters](https://docs.github.com/en/authentication/keeping-your-account-and-data-secure/managing-your-personal-access-tokens#pre-filling-fine-grained-personal-access-token-details-using-url-parameters)) with the name, the expiry, and the permissions preset. The steps for those fields become verify steps: the guide reads the page, confirms the preset values, and fills only a value that differs. Repository access, which no URL parameter sets, and **Generate token** remain steps as before. The defaults are 90 days and the name `agent-credentials-broker YYYY-MM-DD`. Repository access is **All repositories**, and the user can narrow it on GitHub's page. The per-step engine stays for the review guide and for Bitbucket's wizard.
- **A review guide for an existing GitHub fine-grained token.** It opens GitHub's token list, the user picks the token by name, and the guide reads its repository access, permissions, and expiry from its page and compares them with what the broker needs. **Fill this step** sets what is missing, and the relayed **Update** saves it. An expired token, or one near expiry, gets **Regenerate**, which yields a new value that continues to **Use this token**. The review never needs the old token's value.

Verification is part of the change. The engine, the page script, the host's checks, and the guide window are built and tested first against hand-made local pages. Then the guide studio authors the GitHub recipes by playing them on GitHub's live pages. The GitHub guides are verified on hand-made pages modelled on GitHub's, with the recipe check, and with a test run in the studio on GitHub's live pages; no saved GitHub page is a test fixture (owner, 2026-12-05; D21 of the studio's roadmap). A test fails if any run presses a button that a fill must not press. No live canary runs.

Not in this change:

- Guides for a Bitbucket API token, a GitHub App private key, and a GitHub classic token. The recipe format is meant to fit them; the Bitbucket guide is the next caller. A route's one classic token holds `public_repo`, plus `gist` when the route has the gist grant, and serves both upstream writes and gist Git; its scopes come from GitHub's `X-OAuth-Scopes` response header, which the broker's upstream check already reads, not from a page.
- A page in a language the guide's recipe does not list. The guide then works by hand.

## Design reference

The mock of the guide is exported in [design/token-wizard](../../../design/token-wizard/README.md): one PNG and one description per artboard and state, the step file sheet, and the mock's source. The mock is https://claude.ai/artifact/VEmk7ivdPMn8N6kx1mQtAD (artifact id `e4ac2025-bf44-4985-8bb9-8be414eddeda`). The provider page in the mock is a labelled stand-in, not GitHub's page. Where the mock and this change disagree, this change wins: the strip has one button in a fixed place, and **Sign out there** and the kept sign-in are gone.

## Rules this change touches

The owner approved this on 2026-11-29 and 2026-11-30.

- **A credential outside the daemon, in memory.** `AGENTS.md` says that credentials stay in daemon memory. The new token is held in the app from **Use this token** until it is saved or discarded. It also exists in the page that shows it. No file, log, clipboard, or reply to the interface holds it.

The earlier draft's second rule, a provider sign-in kept at rest by the user's choice, is withdrawn: no guide keeps a sign-in.

## Depends on

- `add-config-app`: the app hosts the guide window and the step list.
- `add-store-item-access`: saving the held token into the store.
- `add-guide-studio` and the stages of the studio's roadmap, `design/guide-studio/roadmap.md`: the guide studio, and the GitHub recipes and GitHub's site profile that stage 23 authors with it, without fixtures. The studio in turn links this change's recipe package, page script, host checks, and guide window, so this change's task groups 1 to 3 come first.

## Capabilities

### New Capabilities

- `token-guide`: How the app guides the user through a provider's token pages, to create a token or review an existing one, what it may do on those pages, and how a new token reaches the store.

### Modified Capabilities

None.

## Impact

- **Configuration app:** the guide window with two views, the host that holds guide state and the token, the page script, and the embedded recipes.
- **Project files:** one recipe per guide in `guides/`, the recipe check in Go, and hand-made test pages, including pages modelled on GitHub's. No fixtures of GitHub's pages.
- **Credentials:** a guide creates or regenerates one token with the user's own sign-in to the provider, on the user's clicks. The broker presses nothing that creates, regenerates, copies, or revokes a credential by itself.
- **Who can trigger it:** the user, in the app. The provider's page can call no command of the app, and the strip can call only the guide's.
- **Failure:** a stopped fill changes nothing further on the page, reports what it set, and names the cause. A token that cannot be read is not guessed at: the user copies it on the page and enters it in the app. A discarded token is cleared from the app. It stays valid at the provider until the user deletes it there, and the app says so.
- **Documentation:** `docs/setup.md` describes both guides and their by-hand paths. `docs/design.md` records the decisions in design.md.
